package agent

import (
	"crypto/sha256"
	"path/filepath"
	"sync"
	"time"

	"github.com/gorecodecom/goregraph/internal/scan"
)

// ContextSession reuses one validated index across requests on one MCP stream.
// Its zero value is ready to use. It must not be copied after first use.
type ContextSession struct {
	cache contextIndexCache
}

// BuildContext checks current inputs and resolves sources on every request.
func (s *ContextSession) BuildContext(request ContextRequest) (ContextPack, error) {
	if s != nil {
		request.indexCache = &s.cache
	}
	return BuildContext(request)
}

// Close releases the decoded projection when its stream ends.
func (s *ContextSession) Close() {
	s.cache.clear(nil)
}

const maxCachedContextBytes = 160 << 20

type contextIndexKey struct {
	path, generation string
	digest           [sha256.Size]byte
}

type contextIndexCache struct {
	mu    sync.Mutex
	entry *cachedContextIndex
}

type cachedContextIndex struct {
	key   contextIndexKey
	index scan.AgentContextIndexRecord
	timer *time.Timer
}

// Reopening the file before hashing checks read access and detects even an
// in-place rewrite with unchanged size, timestamp and generation.
func (c *contextIndexCache) key(path string, health scan.ProjectionHealth, body []byte) (contextIndexKey, bool) {
	if c == nil || health.Integrity != "valid" || health.GenerationID == "" || health.Freshness == "stale" || len(body) > maxCachedContextBytes {
		return contextIndexKey{}, false
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return contextIndexKey{}, false
	}
	return contextIndexKey{path: resolved, generation: health.GenerationID, digest: sha256.Sum256(body)}, true
}

// The cached projection is immutable. Scoping and ranking build request-local views.
func (c *contextIndexCache) lookup(key contextIndexKey) (scan.AgentContextIndexRecord, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entry == nil || c.entry.key != key {
		return scan.AgentContextIndexRecord{}, false
	}
	return c.entry.index, true
}

func (c *contextIndexCache) store(key contextIndexKey, index scan.AgentContextIndexRecord) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entry != nil {
		c.entry.timer.Stop()
	}
	entry := &cachedContextIndex{key: key, index: index}
	entry.timer = time.AfterFunc(2*time.Minute, func() { c.clear(entry) })
	c.entry = entry
}

func (c *contextIndexCache) clear(expired *cachedContextIndex) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entry != nil && (expired == nil || expired == c.entry) {
		c.entry.timer.Stop()
		c.entry = nil
	}
}
