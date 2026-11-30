package agent

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gorecodecom/goregraph/internal/scan"
)

func TestReviewContextDistributesEvidenceWithinProject(t *testing.T) {
	root := t.TempDir()
	index := scan.AgentContextIndexRecord{SchemaVersion: scan.SchemaVersion}
	for _, fixture := range []struct{ project, name string }{
		{"keeper", "RouteAuthorization"},
		{"keeper", "BranchCheckout"},
		{"neighbor", "NeighborWriteRoute"},
	} {
		file := fixture.name + ".java"
		writeContextSourceFile(t, root, filepath.Join(fixture.project, file), "class "+fixture.name+" { void execute() {} }\n")
		index.Facts = append(index.Facts, scan.AgentContextFactRecord{
			ID: fixture.name, Project: fixture.project, File: file,
			Kind: "symbol", Name: fixture.name, Qualified: fixture.name,
			Line: 1, EndLine: 1, Confidence: "EXACT",
		})
	}
	loaded := loadedContextIndex{Index: index, ScopeRoot: root, Workspace: true}
	request, err := normalizeContextRequest(ContextRequest{
		Root: filepath.Join(root, "keeper"), Mode: "review", ProtocolVersion: AdaptiveV2,
		Query: "RouteAuthorization; BranchCheckout; NeighborWriteRoute",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Partial topic coverage is not a fallback: the delivered sections are usable.
	for _, maxFiles := range []int{1, 2} {
		request.MaxFiles = maxFiles
		pack, err := buildReviewContext(loaded, request)
		if err != nil {
			t.Fatal(err)
		}
		if len(pack.Review) != 3 || len(pack.SourceSections) != maxFiles || pack.EstimatedTokens > request.BudgetTokens ||
			pack.FallbackRequired || pack.FallbackReason != "" || pack.Confidence != "LOW" ||
			pack.SourceCoverage != "partial" || len(pack.Entrypoints) != 0 {
			t.Fatalf("invalid review pack: %+v", pack)
		}
		for i, want := range []string{"RouteAuthorization.java", "BranchCheckout.java", ""} {
			topic := pack.Review[i]
			if i >= maxFiles {
				if len(topic.Sections) != 0 || topic.Gap == "" {
					t.Fatalf("missing gap for topic %d: %+v", i, topic)
				}
				continue
			}
			if len(topic.Sections) != 1 {
				t.Fatalf("topic %d does not reference one section: %+v", i, topic)
			}
			section := pack.SourceSections[topic.Sections[0]-1]
			if section.Project != "keeper" || section.Path != want || section.ReadReceipt == "" {
				t.Fatalf("topic %d has wrong evidence: %+v", i, section)
			}
		}
	}
}

func TestReviewContextConfidenceAndFallback(t *testing.T) {
	for _, tt := range []struct {
		name         string
		query        string
		maxFiles     int
		health       scan.ProjectionHealth
		fallback     bool
		reason       string
		confidence   string
		coverage     string
		wantSections int
	}{
		{name: "every topic covered", query: "RouteAuthorization; BranchCheckout", maxFiles: 2,
			confidence: "MEDIUM", coverage: "partial", wantSections: 2},
		{name: "some topics covered", query: "RouteAuthorization; BranchCheckout; NeighborWriteRoute", maxFiles: 1,
			confidence: "LOW", coverage: "partial", wantSections: 1},
		{name: "no topic covered", query: "UnknownTopicAlpha; UnknownTopicBeta", maxFiles: 2,
			fallback: true, reason: ContextFallbackInsufficientRelevance, confidence: "LOW", coverage: "none"},
		{name: "stale index", query: "RouteAuthorization; BranchCheckout", maxFiles: 2,
			health:   scan.ProjectionHealth{Integrity: "valid", Freshness: "stale", Coverage: "full"},
			fallback: true, reason: ContextFallbackIndexStale, confidence: "LOW", coverage: "none"},
		{name: "unsupported analysis", query: "RouteAuthorization; BranchCheckout", maxFiles: 2,
			health:   scan.ProjectionHealth{Integrity: "valid", Freshness: "current", Coverage: "unsupported"},
			fallback: true, reason: ContextFallbackUnsupportedAnalysis, confidence: "LOW", coverage: "partial", wantSections: 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			index := scan.AgentContextIndexRecord{SchemaVersion: scan.SchemaVersion}
			for _, fixture := range []struct{ project, name string }{
				{"keeper", "RouteAuthorization"},
				{"keeper", "BranchCheckout"},
				{"keeper", "NeighborWriteRoute"},
			} {
				file := fixture.name + ".java"
				writeContextSourceFile(t, root, filepath.Join(fixture.project, file), "class "+fixture.name+" { void execute() {} }\n")
				index.Facts = append(index.Facts, scan.AgentContextFactRecord{
					ID: fixture.name, Project: fixture.project, File: file,
					Kind: "symbol", Name: fixture.name, Qualified: fixture.name,
					Line: 1, EndLine: 1, Confidence: "EXACT",
				})
			}
			loaded := loadedContextIndex{Index: index, ScopeRoot: root, Workspace: true, Health: tt.health}
			request, err := normalizeContextRequest(ContextRequest{
				Root: filepath.Join(root, "keeper"), Mode: "review", ProtocolVersion: AdaptiveV2, Query: tt.query,
			})
			if err != nil {
				t.Fatal(err)
			}
			request.MaxFiles = tt.maxFiles
			pack, err := buildReviewContext(loaded, request)
			if err != nil {
				t.Fatal(err)
			}
			if pack.FallbackRequired != tt.fallback || pack.FallbackReason != tt.reason ||
				pack.Confidence != tt.confidence || pack.SourceCoverage != tt.coverage ||
				len(pack.SourceSections) != tt.wantSections {
				t.Fatalf("unexpected review outcome: %+v", pack)
			}
			for _, topic := range pack.Review {
				if topic.Gap == "" {
					t.Fatalf("topic without gap: %+v", topic)
				}
			}
		})
	}
}

func TestReviewContextAcceptsRelativeRoot(t *testing.T) {
	root := t.TempDir()
	writeContextSourceFile(t, root, filepath.Join("keeper", "RouteAuthorization.java"), "class RouteAuthorization { void execute() {} }\n")
	index := scan.AgentContextIndexRecord{SchemaVersion: scan.SchemaVersion, Facts: []scan.AgentContextFactRecord{{
		ID: "RouteAuthorization", Project: "keeper", File: "RouteAuthorization.java",
		Kind: "symbol", Name: "RouteAuthorization", Qualified: "RouteAuthorization",
		Line: 1, EndLine: 1, Confidence: "EXACT",
	}}}
	loaded := loadedContextIndex{Index: index, ScopeRoot: root, Workspace: true}
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(filepath.Join(root, "keeper")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(previous); err != nil {
			t.Fatal(err)
		}
	})
	request, err := normalizeContextRequest(ContextRequest{
		Root: ".", Mode: "review", ProtocolVersion: AdaptiveV2, Query: "RouteAuthorization",
	})
	if err != nil {
		t.Fatal(err)
	}
	pack, err := buildReviewContext(loaded, request)
	if err != nil {
		t.Fatal(err)
	}
	if len(pack.SourceSections) != 1 || len(pack.Review) != 1 || len(pack.Review[0].Sections) != 1 ||
		pack.FallbackRequired || pack.Confidence != "MEDIUM" {
		t.Fatalf("relative root review pack: %+v", pack)
	}
}
