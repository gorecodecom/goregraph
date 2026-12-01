package scan

import (
	"context"
	"os"
	"sync"
	"time"

	"github.com/gorecodecom/goregraph/internal/config"
)

// snapshotRacyWindow is how long after a file's modification time an
// observation must have happened before it can stand in for a re-read. A
// write inside the window may leave the timestamp unchanged on filesystems
// with coarse granularity, exactly as in git's index.
var snapshotRacyWindow = 2 * time.Second

// SnapshotCache lets a long-lived caller reuse content-derived results for
// files whose identity (same file, size, modification time and mode) did not
// change and whose observation was not racy. A nil cache disables reuse. It is
// safe for concurrent use.
type SnapshotCache struct {
	files entryTable[fileEntry]
	specs entryTable[specEntry]
}

// NewSnapshotCache returns an empty cache.
func NewSnapshotCache() *SnapshotCache { return &SnapshotCache{} }

// ProjectFiles is SnapshotProjectFiles that skips reading unchanged files.
func (c *SnapshotCache) ProjectFiles(ctx context.Context, root string, cfg config.Config) ([]FileRecord, FileWalkReport, error) {
	return snapshotProjectFilesCached(ctx, root, cfg, c)
}

// WorkspaceAPISpecificationFingerprint is the package function that skips
// reading unchanged specification candidates.
func (c *SnapshotCache) WorkspaceAPISpecificationFingerprint(ctx context.Context, root string, projectRoots ...string) (string, error) {
	_, fingerprint, err := snapshotWorkspaceAPISpecificationsCached(ctx, root, false, c, projectRoots...)
	return fingerprint, err
}

type fileIdentity struct {
	info     os.FileInfo
	observed time.Time
}

// matches reports whether info still describes the file observed before the
// content was read, and the observation was outside the racy window.
func (i fileIdentity) matches(info os.FileInfo) bool {
	return i.info != nil && info != nil && os.SameFile(i.info, info) &&
		i.info.Size() == info.Size() && i.info.ModTime().Equal(info.ModTime()) && i.info.Mode() == info.Mode() &&
		i.observed.Sub(i.info.ModTime()) >= snapshotRacyWindow
}

type fileEntry struct {
	fileIdentity
	record FileRecord
	kept   bool
}

type specEntry struct {
	fileIdentity
	header bool
	hash   string
}

// entryTable keeps one entry map per walked root. Stored maps are never
// mutated, so a loaded map stays valid while a later walk replaces it.
type entryTable[T any] struct {
	mu    sync.Mutex
	roots map[string]map[string]T
}

func (t *entryTable[T]) load(root string) map[string]T {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.roots[root]
}

// store replaces the root's entries with those visited by a complete walk.
// After a failed walk the old entries stay: an incomplete inventory is no
// evidence that a file was deleted.
func (t *entryTable[T]) store(root string, visited map[string]T, complete bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !complete {
		merged := make(map[string]T, len(t.roots[root])+len(visited))
		for key, entry := range t.roots[root] {
			merged[key] = entry
		}
		for key, entry := range visited {
			merged[key] = entry
		}
		visited = merged
	}
	if t.roots == nil {
		t.roots = map[string]map[string]T{}
	}
	t.roots[root] = visited
}
