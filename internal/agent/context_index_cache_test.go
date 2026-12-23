package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/gorecodecom/goregraph/internal/scan"
)

func contextCacheFixture(t *testing.T, name string) (ContextRequest, string) {
	t.Helper()
	root := writeContextIndexFixture(t, scan.AgentContextIndexRecord{
		SchemaVersion: scan.SchemaVersion,
		Facts: []scan.AgentContextFactRecord{{
			ID: "worker", Name: name, Kind: "symbol", File: "worker.go", Line: 2, EndLine: 2, Confidence: "EXACT",
		}},
	})
	writeContextSourceFile(t, root, "worker.go", "package worker\nfunc "+name+"() {}\n")
	setCacheGeneration(t, root, "first")
	return ContextRequest{Root: root, Query: name, ProtocolVersion: AdaptiveV2}, filepath.Join(root, "goregraph-out", "agent", "context-index.json")
}

func setCacheGeneration(t *testing.T, root, generation string) {
	t.Helper()
	var manifest scan.OutputManifest
	manifest.Schema, manifest.Tool, manifest.GenerationID = scan.SchemaVersion, scan.ToolName, generation
	manifest.Agent.Complete, manifest.Agent.GeneratedAt = true, "2026-01-01T12:00:00Z"
	body, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "goregraph-out", "manifest.json"), body, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestContextSessionCacheRefreshesGenerationAndContent(t *testing.T) {
	request, path := contextCacheFixture(t, "StartWorker")
	var session ContextSession
	defer session.Close()
	request.indexCache = &session.cache
	load := func() loadedContextIndex {
		t.Helper()
		value, err := loadContextIndex(request)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	initial := load()
	old := session.cache.entry
	if old == nil || &initial.Index.Facts[0] != &load().Index.Facts[0] {
		t.Fatal("validated generation was not reused")
	}
	setCacheGeneration(t, request.Root, "second")
	if got := load(); got.Health.GenerationID != "second" || session.cache.entry == old {
		t.Fatal("generation change did not invalidate the cache")
	}
	session.cache.clear(old)
	if session.cache.entry == nil {
		t.Fatal("old timer removed the new generation")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	replacement := initial.Index
	replacement.Facts = append([]scan.AgentContextFactRecord(nil), initial.Index.Facts...)
	replacement.Facts[0].Name = "OtherWorker"
	writeContextIndexAt(t, path, replacement)
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if load().Index.Facts[0].Name != "OtherWorker" {
		t.Fatal("same-size, same-time replacement was missed")
	}
	replacement.Facts = append(replacement.Facts, replacement.Facts[0])
	writeContextIndexAt(t, path, replacement)
	if _, err := loadContextIndex(request); err == nil {
		t.Fatal("cached projection concealed an invalid replacement")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := loadContextIndex(request); err == nil {
		t.Fatal("cached projection concealed a missing index")
	}
	session.Close()
	if session.cache.entry != nil {
		t.Fatal("closed stream retained an index")
	}
}

func TestContextSessionMatchesUncachedEvidenceAcrossRootsAndSourceEdits(t *testing.T) {
	first, _ := contextCacheFixture(t, "StartWorker")
	second, _ := contextCacheFixture(t, "OtherWorker")
	var session ContextSession
	defer session.Close()
	check := func(request ContextRequest) ContextPack {
		t.Helper()
		want, err := BuildContext(request)
		if err != nil {
			t.Fatal(err)
		}
		got, err := session.BuildContext(request)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("cached and fresh packs differ: %v\n%+v\n%+v", err, got, want)
		}
		return got
	}
	if pack := check(first); len(pack.SourceSections) != 1 {
		t.Fatalf("missing source in cache fixture: %+v", pack)
	}
	check(first)
	writeContextSourceFile(t, first.Root, "worker.go", "package worker\nfunc UpdatedNow() {}\n")
	if pack := check(first); len(pack.SourceSections) != 0 && pack.SourceSections[0].Content == "2\tfunc StartWorker() {}" {
		t.Fatal("old source was replayed")
	}
	check(second)
	check(first)
}

func TestContextSessionRechecksSourceBoundaryOnCacheHit(t *testing.T) {
	request, _ := contextCacheFixture(t, "StartWorker")
	var session ContextSession
	defer session.Close()
	if pack, err := session.BuildContext(request); err != nil || len(pack.SourceSections) != 1 || session.cache.entry == nil {
		t.Fatalf("failed to warm cache: %v", err)
	}
	outside := filepath.Join(t.TempDir(), "outside.go")
	if err := os.WriteFile(outside, []byte("package worker\nfunc StartWorker() { outsideMarker() }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(request.Root, "worker.go")
	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, source); err != nil {
		if os.IsPermission(err) {
			t.Skipf("symlinks unavailable: %v", err)
		}
		t.Fatal(err)
	}
	pack, err := session.BuildContext(request)
	if err != nil {
		if strings.Contains(err.Error(), "outsideMarker") {
			t.Fatal("external source appeared in an error")
		}
		return
	}
	body, err := json.Marshal(pack)
	if err != nil || len(pack.SourceSections) != 0 || strings.Contains(string(body), "outsideMarker") {
		t.Fatalf("source boundary bypassed on a cache hit: %v", err)
	}
}

func TestContextSessionRejectsUnverifiedGeneration(t *testing.T) {
	var cache contextIndexCache
	path := filepath.Join(t.TempDir(), "index.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, health := range []scan.ProjectionHealth{
		{Integrity: "valid"},
		{GenerationID: "first", Integrity: "invalid"},
		{GenerationID: "first", Integrity: "valid", Freshness: "stale"},
	} {
		if _, ok := cache.key(path, health, nil); ok {
			t.Fatalf("unverified generation accepted: %+v", health)
		}
	}
}

func TestContextSessionConcurrentReads(t *testing.T) {
	first, _ := contextCacheFixture(t, "StartWorker")
	second, _ := contextCacheFixture(t, "OtherWorker")
	var session ContextSession
	defer session.Close()
	var readers sync.WaitGroup
	for _, request := range []ContextRequest{first, second, first, second} {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for range 4 {
				pack, err := session.BuildContext(request)
				if err != nil || len(pack.SourceSections) != 1 || pack.SourceSections[0].Content != "2\tfunc "+request.Query+"() {}" {
					t.Errorf("unexpected response for %q: %+v %v", request.Query, pack.SourceSections, err)
					return
				}
			}
		}()
	}
	readers.Wait()
}
