package scan

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	unityAnimationCacheName    = ".unity-animation-cache.json"
	unityAnimationCacheVersion = 2
	unityAnimationCacheLimit   = 8 << 20
)

// The cache retains only file-local parsing results. The analyzer resolves
// GUIDs, links and diagnostics against the current inventory on every build.
type unityAnimationCache struct {
	previous map[string]json.RawMessage
	current  map[string]json.RawMessage
	bytes    int
}

type unityAnimationCacheFile struct {
	Version   int
	Extractor string
	Entries   map[string]json.RawMessage
}

type unityAnimationCacheEntry struct {
	Checksum string
	Payload  json.RawMessage
}

type unityCachedAnimation struct {
	Hash         string
	Objects      []unityCachedObject
	InvalidAsset bool
}

type unityCachedObject struct {
	Node       AssetNodeRecord
	References []AssetReferenceRecord
	Keys       []unityCachedKey
	Callbacks  []unityCachedCallback
}

type unityCachedKey struct {
	Name string
	Line int
}

type unityCachedCallback struct {
	Prefix string
	Method string
	Mode   string
	Line   int
}

func readUnityAnimationCache(out string) *unityAnimationCache {
	cache := &unityAnimationCache{current: make(map[string]json.RawMessage)}
	name := filepath.Join(out, unityAnimationCacheName)
	root, err := os.Lstat(out)
	if err != nil || !root.IsDir() {
		return cache
	}
	info, err := os.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > unityAnimationCacheLimit {
		return cache
	}
	file, err := os.Open(name)
	if err != nil {
		return cache
	}
	defer file.Close()
	current, err := file.Stat()
	if err != nil || !os.SameFile(info, current) {
		return cache
	}
	body, err := io.ReadAll(io.LimitReader(file, unityAnimationCacheLimit+1))
	if err != nil || len(body) > unityAnimationCacheLimit {
		return cache
	}
	var persisted unityAnimationCacheFile
	if json.Unmarshal(body, &persisted) == nil &&
		persisted.Version == unityAnimationCacheVersion && persisted.Extractor == currentExtractorRevision {
		cache.previous = persisted.Entries
	}
	return cache
}

func (cache *unityAnimationCache) parse(ctx context.Context, record FileRecord, body string) (unityFile, error) {
	if err := ctx.Err(); err != nil {
		return unityFile{}, err
	}
	raw := cache.previous[record.Path]
	var entry unityAnimationCacheEntry
	var cached unityCachedAnimation
	if len(raw) != 0 && json.Unmarshal(raw, &entry) == nil &&
		entry.Checksum == unityAnimationChecksum(entry.Payload) &&
		json.Unmarshal(entry.Payload, &cached) == nil && cached.Hash == record.Hash {
		if source, valid := cached.source(record.Path); valid {
			cache.keep(record.Path, raw)
			return source, nil
		}
	}
	source, err := parseUnityFile(ctx, record, body)
	if err != nil {
		return source, err
	}
	if cache.bytes < unityAnimationCacheLimit {
		if payload, err := json.Marshal(cacheUnityAnimation(record.Hash, source)); err == nil {
			entry := unityAnimationCacheEntry{Checksum: unityAnimationChecksum(payload), Payload: payload}
			if raw, err := json.Marshal(entry); err == nil {
				cache.keep(record.Path, raw)
			}
		}
	}
	return source, nil
}

// unityAnimationChecksum detects damage even when an edited cache is still
// valid JSON. The source hash only validates the parser's original input.
func unityAnimationChecksum(payload []byte) string {
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:])
}

func (cache *unityAnimationCache) keep(path string, raw json.RawMessage) {
	// Reserve space for the envelope and escaped JSON key.
	size := len(raw) + 6*len(path) + 16
	if cache.bytes+size <= unityAnimationCacheLimit-256 {
		cache.current[path] = raw
		cache.bytes += size
	}
}

func cacheUnityAnimation(hash string, source unityFile) unityCachedAnimation {
	cached := unityCachedAnimation{Hash: hash, InvalidAsset: source.invalidAsset}
	for _, object := range source.objects {
		wire := unityCachedObject{Node: object.node, References: object.references}
		for _, key := range object.serialized.keys {
			wire.Keys = append(wire.Keys, unityCachedKey{Name: key.name, Line: key.line})
		}
		for _, callback := range object.serialized.callbacks {
			wire.Callbacks = append(wire.Callbacks, unityCachedCallback{
				Prefix: callback.prefix, Method: callback.method, Mode: callback.mode, Line: callback.line,
			})
		}
		cached.Objects = append(cached.Objects, wire)
	}
	return cached
}

func (cached unityCachedAnimation) source(path string) (unityFile, bool) {
	source := unityFile{path: path, invalidAsset: cached.InvalidAsset}
	for _, wire := range cached.Objects {
		if wire.Node.File != path || wire.Node.ID != stableID("unity-object", path, wire.Node.LocalID) || wire.Node.Language != "unity" || wire.Node.GUID != "" {
			return unityFile{}, false
		}
		if wire.Node.Properties == nil {
			wire.Node.Properties = map[string]any{}
		}
		for _, ref := range wire.References {
			if ref.From != wire.Node.ID || ref.File != path || ref.To != "" || ref.Resolution != "" || len(ref.Candidates) != 0 {
				return unityFile{}, false
			}
		}
		object := unityObject{node: wire.Node, references: wire.References}
		for _, key := range wire.Keys {
			object.serialized.keys = append(object.serialized.keys, unityKey{name: key.Name, line: key.Line})
		}
		for _, callback := range wire.Callbacks {
			object.serialized.callbacks = append(object.serialized.callbacks, unityCallback{
				prefix: callback.Prefix, method: callback.Method, mode: callback.Mode, line: callback.Line,
			})
		}
		source.objects = append(source.objects, object)
	}
	return source, true
}

func isUnityAnimation(path string) bool {
	return strings.EqualFold(filepath.Ext(path), ".anim")
}

func (cache *unityAnimationCache) persist(stage string) {
	if cache == nil || len(cache.current) == 0 {
		_ = os.Remove(filepath.Join(stage, unityAnimationCacheName))
		return
	}
	out, err := os.CreateTemp(stage, ".unity-animation-cache-*")
	if err != nil {
		return
	}
	defer os.Remove(out.Name())
	err = json.NewEncoder(out).Encode(unityAnimationCacheFile{
		Version: unityAnimationCacheVersion, Extractor: currentExtractorRevision, Entries: cache.current,
	})
	closeErr := out.Close()
	if err == nil && closeErr == nil {
		// The cache is optional and is published with the output generation.
		_ = os.Rename(out.Name(), filepath.Join(stage, unityAnimationCacheName))
	}
}
