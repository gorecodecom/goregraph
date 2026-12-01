package scan

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/gorecodecom/goregraph/internal/config"
)

// ageTree backdates every file so observations are far outside the racy window.
func ageTree(t *testing.T, root string) {
	t.Helper()
	old := time.Now().Add(-time.Hour)
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err == nil && info.Mode().IsRegular() {
			err = os.Chtimes(path, old, old)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// rewriteKeepingTime changes content without changing size or modification time.
func rewriteKeepingTime(t *testing.T, path, body string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if int64(len(body)) != info.Size() {
		t.Fatalf("%s: replacement changes size", path)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
}

func snapshotCacheFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, "ProjectSettings/ProjectVersion.txt", "m_EditorVersion: 6000.0.1f1\n")
	writeFile(t, root, "Packages/manifest.json", "{}\n")
	writeFile(t, root, "main.go", "package main\n")
	writeFile(t, root, "data.bin", "\x00\x01\x02\x03")
	writeFile(t, root, "Assets/art.png", "\x89PNG\x00\x01\x02\x03")
	writeFile(t, root, "Assets/model.blend", "BLENDER\x00\x01\x02")
	ageTree(t, root)
	return root
}

func projectSnapshot(t *testing.T, cache *SnapshotCache, root string) ([]FileRecord, FileWalkReport) {
	t.Helper()
	var records []FileRecord
	var report FileWalkReport
	var err error
	if cache == nil {
		records, report, err = SnapshotProjectFiles(context.Background(), root, config.Defaults())
	} else {
		records, report, err = cache.ProjectFiles(context.Background(), root, config.Defaults())
	}
	if err != nil {
		t.Fatal(err)
	}
	return records, report
}

func TestSnapshotCacheMatchesUncachedSnapshot(t *testing.T) {
	root := snapshotCacheFixture(t)
	want, wantReport := projectSnapshot(t, nil, root)
	if len(want) == 0 {
		t.Fatal("fixture produced no records")
	}
	for _, record := range want {
		if record.Path == "data.bin" {
			t.Fatal("non-Unity binary must be omitted from the inventory")
		}
	}
	cache := NewSnapshotCache()
	for pass := 1; pass <= 2; pass++ {
		got, report := projectSnapshot(t, cache, root)
		if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(report, wantReport) {
			t.Fatalf("pass %d differs from uncached snapshot:\n%+v\n%+v", pass, got, want)
		}
	}
}

func TestSnapshotCacheDoesNotRereadUnchangedFiles(t *testing.T) {
	root := snapshotCacheFixture(t)
	cache := NewSnapshotCache()
	first, _ := projectSnapshot(t, cache, root)
	rewriteKeepingTime(t, filepath.Join(root, "main.go"), "package mian\n")
	rewriteKeepingTime(t, filepath.Join(root, "Assets/model.blend"), "BLENDER\x00\x03\x02")
	rewriteKeepingTime(t, filepath.Join(root, "data.bin"), "text")
	second, _ := projectSnapshot(t, cache, root)
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("unchanged identity was re-read:\n%+v\n%+v", first, second)
	}
	fresh, _ := projectSnapshot(t, nil, root)
	if reflect.DeepEqual(first, fresh) {
		t.Fatal("fixture rewrite is invisible to an uncached snapshot")
	}
}

func TestSnapshotCacheDetectsChangedModificationTimeAndSize(t *testing.T) {
	root := snapshotCacheFixture(t)
	cache := NewSnapshotCache()
	before, _ := projectSnapshot(t, cache, root)
	writeFile(t, root, "main.go", "package main\n\nconst changed = 1\n")
	writeFile(t, root, "Assets/model.blend", "BLENDER\x00\x03\x02")
	after, _ := projectSnapshot(t, cache, root)
	want, _ := projectSnapshot(t, nil, root)
	if !reflect.DeepEqual(after, want) || reflect.DeepEqual(before, after) {
		t.Fatalf("change not detected:\n%+v\n%+v", after, want)
	}
}

func TestSnapshotCacheRereadsRacyObservations(t *testing.T) {
	original := snapshotRacyWindow
	snapshotRacyWindow = 24 * time.Hour
	t.Cleanup(func() { snapshotRacyWindow = original })
	root := t.TempDir()
	writeFile(t, root, "main.go", "package main\n")
	recent := time.Now().Add(-time.Minute)
	if err := os.Chtimes(filepath.Join(root, "main.go"), recent, recent); err != nil {
		t.Fatal(err)
	}
	cache := NewSnapshotCache()
	before, _ := projectSnapshot(t, cache, root)
	rewriteKeepingTime(t, filepath.Join(root, "main.go"), "package mian\n")
	after, _ := projectSnapshot(t, cache, root)
	if reflect.DeepEqual(before, after) {
		t.Fatal("same-size rewrite with restored modification time inside the racy window went unnoticed")
	}
}

func TestSnapshotCacheDropsDeletedFilesOnlyAfterCompleteWalk(t *testing.T) {
	root := snapshotCacheFixture(t)
	writeFile(t, root, "extra.go", "package main\n")
	cache := NewSnapshotCache()
	projectSnapshot(t, cache, root)
	absolute, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	extra := filepath.Join(absolute, "extra.go")
	if err := os.Remove(extra); err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := cache.ProjectFiles(cancelled, root, config.Defaults()); err == nil {
		t.Fatal("cancelled walk succeeded")
	}
	if _, ok := cache.files.load(absolute)[extra]; !ok {
		t.Fatal("failed walk pruned an entry")
	}
	records, _ := projectSnapshot(t, cache, root)
	for _, record := range records {
		if record.Path == "extra.go" {
			t.Fatal("deleted file still reported")
		}
	}
	if _, ok := cache.files.load(absolute)[extra]; ok {
		t.Fatal("deleted file leaked in the cache")
	}
}

func TestSnapshotCacheSpecificationFingerprintMatchesUncached(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "services/orders/go.mod", "module orders\n")
	writeFile(t, root, "documentation/.git/HEAD", "ref: refs/heads/main\n")
	writeFile(t, root, "documentation/swagger.yaml", swaggerSpecificationFixture)
	writeFile(t, root, "documentation/notes.json", `{"application":"ordinary"}`)
	ageTree(t, root)
	uncached, err := WorkspaceAPISpecificationFingerprint(context.Background(), root)
	if err != nil || uncached == "" {
		t.Fatalf("uncached fingerprint %q %v", uncached, err)
	}
	cache := NewSnapshotCache()
	for pass := 1; pass <= 2; pass++ {
		got, err := cache.WorkspaceAPISpecificationFingerprint(context.Background(), root)
		if err != nil || got != uncached {
			t.Fatalf("pass %d fingerprint %q want %q (%v)", pass, got, uncached, err)
		}
	}
	spec := filepath.Join(root, "documentation/swagger.yaml")
	body, err := os.ReadFile(spec)
	if err != nil {
		t.Fatal(err)
	}
	changed := string(body) + "# changed\n"
	if err := os.WriteFile(spec, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := cache.WorkspaceAPISpecificationFingerprint(context.Background(), root)
	want, _ := WorkspaceAPISpecificationFingerprint(context.Background(), root)
	if err != nil || got == uncached || got != want {
		t.Fatalf("changed spec: cached %q uncached %q before %q (%v)", got, want, uncached, err)
	}
}

func TestSnapshotCacheSpecificationFingerprintDoesNotRereadUnchangedFiles(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "documentation/.git/HEAD", "ref: refs/heads/main\n")
	writeFile(t, root, "documentation/swagger.yaml", swaggerSpecificationFixture)
	ageTree(t, root)
	cache := NewSnapshotCache()
	first, err := cache.WorkspaceAPISpecificationFingerprint(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	spec := filepath.Join(root, "documentation/swagger.yaml")
	body, err := os.ReadFile(spec)
	if err != nil {
		t.Fatal(err)
	}
	rewriteKeepingTime(t, spec, string(body[:len(body)-1])+"#")
	second, err := cache.WorkspaceAPISpecificationFingerprint(context.Background(), root)
	if err != nil || second != first {
		t.Fatalf("unchanged identity was re-read: %q vs %q (%v)", second, first, err)
	}
	if fresh, _ := WorkspaceAPISpecificationFingerprint(context.Background(), root); fresh == first {
		t.Fatal("fixture rewrite is invisible to an uncached fingerprint")
	}
}
