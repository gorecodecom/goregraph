package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorecodecom/goregraph/internal/scan"
)

func benchmarkWorkspace(b *testing.B) (ContextRequest, []byte, scan.AgentContextIndexRecord) {
	b.Helper()
	root := b.TempDir()
	path := filepath.Join(root, ".goregraph-workspace")
	if err := os.MkdirAll(filepath.Join(path, "agent"), 0o755); err != nil {
		b.Fatal(err)
	}
	index := scan.AgentContextIndexRecord{SchemaVersion: scan.SchemaVersion, Root: root}
	var source strings.Builder
	source.WriteString("package watch\n")
	for i := 0; i < 20000; i++ {
		name := fmt.Sprintf("Worker%d", i)
		if i%10 == 0 {
			fmt.Fprintf(&source, "func %s() {}\n", name)
		}
		fact := scan.AgentContextFactRecord{
			ID: name, Kind: "symbol", Project: fmt.Sprintf("service%d", i%10),
			Name: name, Qualified: "workspace." + name, File: "internal/watch/watch.go",
			Line: i/10 + 2, EndLine: i/10 + 2, Search: "workspace watcher update " + name, Confidence: "EXACT",
		}
		index.Facts = append(index.Facts, fact)
		if i >= 10 {
			index.Edges = append(index.Edges, scan.AgentContextEdgeRecord{
				ID: "edge" + name, FromFactID: index.Facts[i-10].ID, ToFactID: name,
				Kind: "call", Project: fact.Project, Confidence: "EXACT",
			})
		}
	}
	dir := filepath.Join(root, "service0", "internal", "watch")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "watch.go"), []byte(source.String()), 0o600); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".goregraph-workspace.yml"), []byte("projects: []\n"), 0o600); err != nil {
		b.Fatal(err)
	}
	body, err := json.Marshal(index)
	if err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "agent", "context-index.json"), body, 0o600); err != nil {
		b.Fatal(err)
	}
	var manifest scan.OutputManifest
	manifest.Schema, manifest.Tool, manifest.GenerationID = scan.SchemaVersion, scan.ToolName, "bench"
	manifest.Agent.Complete, manifest.Agent.GeneratedAt = true, "2026-01-01T12:00:00Z"
	metadata, err := json.Marshal(manifest)
	if err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "manifest.json"), metadata, 0o600); err != nil {
		b.Fatal(err)
	}
	return ContextRequest{Root: filepath.Join(root, "service0"), Query: "Where is `Worker700` implemented?", ProtocolVersion: AdaptiveV2}, body, index
}

func BenchmarkContextIndexStages(b *testing.B) {
	request, body, index := benchmarkWorkspace(b)
	b.Run("load", func(b *testing.B) {
		for range b.N {
			if _, err := loadContextIndex(request); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("warm-load", func(b *testing.B) {
		warm := request
		warm.indexCache = new(contextIndexCache)
		defer warm.indexCache.clear(nil)
		if _, err := loadContextIndex(warm); err != nil {
			b.Fatal(err)
		}
		b.ResetTimer()
		for range b.N {
			if _, err := loadContextIndex(warm); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("decode", func(b *testing.B) {
		for range b.N {
			var decoded scan.AgentContextIndexRecord
			if err := json.Unmarshal(body, &decoded); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("validate", func(b *testing.B) {
		for range b.N {
			if err := validateContextIndex(index); err != nil {
				b.Fatal(err)
			}
		}
	})
	loaded, err := loadContextIndex(request)
	if err != nil {
		b.Fatal(err)
	}
	b.Run("scope", func(b *testing.B) {
		for range b.N {
			if _, err := scopeProductionIndex(loaded, request); err != nil {
				b.Fatal(err)
			}
		}
	})
	scoped, err := scopeProductionIndex(loaded, request)
	if err != nil {
		b.Fatal(err)
	}
	b.Run("rank-scoped", func(b *testing.B) {
		for range b.N {
			rankContextFacts(scoped.Index.Facts, request.Query)
		}
	})
	var session ContextSession
	defer session.Close()
	pack, err := session.BuildContext(request)
	if err != nil || len(pack.SourceSections) == 0 || !strings.Contains(pack.SourceSections[0].Content, "Worker700(") {
		b.Fatalf("missing benchmark evidence: %v", err)
	}
	b.Run("serialize", func(b *testing.B) {
		for range b.N {
			if _, err := json.Marshal(pack); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("warm-context", func(b *testing.B) {
		for range b.N {
			if _, err := session.BuildContext(request); err != nil {
				b.Fatal(err)
			}
		}
	})
}
