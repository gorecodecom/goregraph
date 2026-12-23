package agent

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gorecodecom/goregraph/internal/scan"
)

type precisionTarget struct {
	Root      string
	Evidence  []string
	Forbidden []string
	Holdout   bool
}

// TestWorkspacePrecision uses a fixed projection to isolate retrieval from extraction.
func TestWorkspacePrecision(t *testing.T) {
	fixtures := os.DirFS("../../testdata/agent-effectiveness/workspace-precision")
	read := func(path string) []byte {
		t.Helper()
		body, err := fs.ReadFile(fixtures, path)
		if err != nil {
			t.Fatal(err)
		}
		return body
	}
	var manifest struct {
		Tasks []struct {
			ID, Family string
			Prompts    map[string]string
		}
	}
	var projection struct {
		Facts   []scan.AgentContextFactRecord
		Edges   []scan.AgentContextEdgeRecord
		Targets map[string]precisionTarget
	}
	if err := json.Unmarshal(read("manifest.json"), &manifest); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(read("projection.json"), &projection); err != nil {
		t.Fatal(err)
	}
	if len(manifest.Tasks) != 24 || len(projection.Targets) != 24 {
		t.Fatal("expected 24 paired tasks")
	}
	root := t.TempDir()
	writeContextSourceFile(t, root, ".goregraph-workspace.yml", "projects: []\n")
	facts := make(map[string]scan.AgentContextFactRecord)
	for _, f := range projection.Facts {
		path := f.Project + "/" + f.File
		if !fs.ValidPath(path) || !filepath.IsLocal(path) {
			t.Fatal("invalid fixture path")
		}
		body := string(read("workspace/" + path))
		lines := strings.Split(body, "\n")
		if f.Line < 1 || f.EndLine > len(lines) || !strings.Contains(lines[f.Line-1], f.Name+"(") {
			t.Fatalf("fixture declaration drift: %s", f.ID)
		}
		writeContextSourceFile(t, root, path, body)
		facts[f.ID] = f
	}
	for _, edge := range projection.Edges {
		if facts[edge.FromFactID].Name == "" || facts[edge.ToFactID].Name == "" {
			t.Fatalf("unresolved fixture edge %s", edge.ID)
		}
	}
	writeContextIndexAt(t, filepath.Join(root, ".goregraph-workspace", "agent", "context-index.json"), scan.AgentContextIndexRecord{
		SchemaVersion: scan.SchemaVersion, Facts: projection.Facts, Edges: projection.Edges,
	})
	for _, language := range []string{"de", "en"} {
		t.Run(language, func(t *testing.T) {
			var hits, answerable, empty, unknown, abstained, holdouts, heldHits, tokens int
			families := map[string]int{}
			for _, task := range manifest.Tasks {
				target, ok := projection.Targets[task.ID]
				if !ok || target.Root != "engine" {
					t.Fatalf("missing target %s", task.ID)
				}
				query := strings.TrimSpace(string(read(task.Prompts[language])))
				pack, err := BuildContext(ContextRequest{Root: filepath.Join(root, target.Root), Query: query, ProtocolVersion: AdaptiveV2})
				if err != nil {
					t.Fatalf("%s: %v", task.ID, err)
				}
				tokens += pack.EstimatedTokens
				hit := false
				found := make(map[string]bool)
				for i, section := range pack.SourceSections {
					if slices.Contains(target.Forbidden, section.Project) {
						t.Errorf("%s: unexpected project %s", task.ID, section.Project)
					}
					for _, id := range target.Evidence {
						f := facts[id]
						if section.Project == f.Project && section.Path == f.File && section.StartLine <= f.Line && section.EndLine >= f.Line && strings.Contains(section.Content, f.Name+"(") {
							found[id] = true
							hit = hit || i < 3
						}
					}
				}
				if len(target.Evidence) > 1 {
					for _, id := range target.Evidence {
						if !found[id] {
							t.Errorf("%s: incomplete response, missing declaration %s", task.ID, id)
						}
					}
				}
				if target.Holdout {
					families[task.Family]++
				}
				unanswered := len(target.Evidence) == 0
				t.Logf("%s held=%t unknown=%t hit=%t sections=%d confidence=%s estimated=%d", task.ID, target.Holdout, unanswered, hit, len(pack.SourceSections), pack.Confidence, pack.EstimatedTokens)
				if unanswered {
					unknown++
					if len(pack.SourceSections) == 0 && pack.Confidence == "LOW" {
						abstained++
					}
					continue
				}
				answerable++
				if len(pack.SourceSections) == 0 {
					empty++
				}
				if hit {
					hits++
				}
				if target.Holdout {
					holdouts++
					if hit {
						heldHits++
					}
				}
			}
			t.Logf("top3=%d/%d held=%d/%d empty=%d abstained=%d/%d total_estimated_tokens=%d", hits, answerable, heldHits, holdouts, empty, abstained, unknown, tokens)
			if answerable != 20 || unknown != 4 || len(families) != 6 || holdouts != 5 || hits*10 < 9*answerable || abstained != unknown {
				t.Error("workspace retrieval failed its coverage or relevance requirements")
			}
		})
	}
}
