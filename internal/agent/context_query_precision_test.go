package agent

import (
	"path/filepath"
	"testing"

	"github.com/gorecodecom/goregraph/internal/scan"
)

func TestAdaptiveContextUsesSmallerDefaultsOnlyForAnchoredQuestions(t *testing.T) {
	for _, test := range []struct {
		name, protocol, mode, query, previous string
		explicit, want                        int
	}{
		{name: "English location", protocol: AdaptiveV2, query: "Where is `RefreshWatcher` defined?", want: 800},
		{name: "German location", protocol: AdaptiveV2, query: "Wo liegt `RefreshWatcher`?", want: 800},
		{name: "German diagnosis", protocol: AdaptiveV2, query: "Warum bricht `RefreshWatcher` ab?", want: 1600},
		{name: "compound", protocol: AdaptiveV2, query: "Why does `RefreshWatcher` fail and abort publication?", want: 4000},
		{name: "multiple anchors", protocol: AdaptiveV2, query: "Where are `RefreshWatcher`, `WriteOutput`?", want: 4000},
		{name: "unanchored", protocol: AdaptiveV2, query: "Where is the watcher?", want: 4000},
		{name: "explicit", protocol: AdaptiveV2, query: "Where is `RefreshWatcher`?", explicit: 5000, want: 5000},
		{name: "strict", protocol: StrictV1, query: "Where is `RefreshWatcher`?", want: 4000},
		{name: "audit", protocol: AdaptiveV2, mode: "audit", query: "Where is `RefreshWatcher`?", want: 4000},
		{name: "review", protocol: AdaptiveV2, mode: "review", query: "Where is `RefreshWatcher`?", want: 4000},
		{name: "retry", protocol: AdaptiveV2, query: "Where is `RefreshWatcher`?", previous: "0123456789abcdef01234567", want: 4000},
	} {
		t.Run(test.name, func(t *testing.T) {
			request, err := normalizeContextRequest(ContextRequest{
				Query: test.query, BudgetTokens: test.explicit, ProtocolVersion: test.protocol, Mode: test.mode, PreviousContextID: test.previous,
			})
			if err != nil || request.BudgetTokens != test.want {
				t.Fatalf("budget = %d (%v), want %d", request.BudgetTokens, err, test.want)
			}
		})
	}
}

func TestAdaptiveLocationBudgetKeepsTheRequestedSource(t *testing.T) {
	root := t.TempDir()
	const file = "watcher.go"
	const symbol = "RefreshWatcher"
	body := "package watcher\n\nfunc RefreshWatcher() {}\n"
	writeContextSourceFile(t, root, file, body)
	writeContextIndexAt(t, filepath.Join(root, "goregraph-out", "agent", "context-index.json"), scan.AgentContextIndexRecord{
		SchemaVersion: scan.SchemaVersion,
		Facts: []scan.AgentContextFactRecord{
			{ID: "watcher", Kind: "symbol", File: file, Name: symbol, Qualified: symbol, Line: 3, EndLine: 3, Confidence: "EXACT"},
		},
	})
	for _, budget := range []int{0, 4000} {
		pack, err := BuildContext(ContextRequest{Root: root, Query: "Wo liegt `RefreshWatcher`?", ProtocolVersion: AdaptiveV2, BudgetTokens: budget})
		if err != nil {
			t.Fatal(err)
		}
		if len(pack.SourceSections) != 1 || pack.SourceSections[0].Path != file || pack.SourceSections[0].ReadReceipt == "" {
			t.Fatalf("budget %d lost requested evidence: %+v", budget, pack)
		}
		t.Logf("budget %d, estimated response tokens %d", pack.BudgetTokens, pack.EstimatedTokens)
	}
}

func TestAdaptiveGermanPlanningKeepsForeignUnityCodeOut(t *testing.T) {
	root := t.TempDir()
	writeContextSourceFile(t, root, ".goregraph-workspace.yml", "projects: []\n")
	writeContextSourceFile(t, root, "goregraph/watcher.go", "package watch\nfunc RefreshWatcher() {}\n")
	writeContextSourceFile(t, root, "crownandrunes/Unity/Arena.cs", "class Arena { void Stand() {} }\n")
	writeContextSourceFile(t, root, "crownandrunes/Unity/Geometry.cs", "class Geometry { void Clip(Plane value) {} }\n")
	index := scan.AgentContextIndexRecord{SchemaVersion: scan.SchemaVersion, Facts: []scan.AgentContextFactRecord{
		{ID: "watcher", Project: "goregraph", Kind: "symbol", File: "watcher.go", Name: "RefreshWatcher", Line: 2, EndLine: 2},
		{ID: "stand", Project: "crownandrunes/Unity", Kind: "symbol", File: "Arena.cs", Name: "Stand", Qualified: "Arena.Stand", Line: 1, EndLine: 1},
		{ID: "clip", Project: "crownandrunes/Unity", Kind: "symbol", File: "Geometry.cs", Name: "Clip", Qualified: "Geometry.Clip", Search: "Clip Plane", Line: 1, EndLine: 1},
	}}
	writeContextIndexAt(t, filepath.Join(root, ".goregraph-workspace", "agent", "context-index.json"), index)
	for _, test := range []struct {
		query string
		want  string
	}{
		{"Welche Verbesserungen sind auf dem gesicherten Stand für die Laufzeit von Unity-Updates, stabile Workspace-Watcher und den Tokenverbrauch beim Kontextabruf noch möglich?", ""},
		{"Plane die Verbesserungen für GoreGraph auf cb88bbd: Projektauswahl und Trefferqualität, inkrementelle Unity-Dateianalyse, Projektisolierung bei instabilen Dateien, adaptive Kontextbudgets, gezieltes Laden von Indizes und vergleichbare Qualitäts- und Tokenbenchmarks.", ""},
		{"Explain `Stand` in crownandrunes/Unity", "crownandrunes/Unity"},
		{"Erkläre `Stand` im Projekt Unity", "crownandrunes/Unity"},
	} {
		t.Run(test.query, func(t *testing.T) {
			request := ContextRequest{Root: filepath.Join(root, "goregraph"), Query: test.query, ProtocolVersion: AdaptiveV2}
			loaded, err := scopeProductionIndex(loadedContextIndex{Index: index, ScopeRoot: root, Workspace: true}, request)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, fact := range loaded.Index.Facts {
				if fact.Project == "crownandrunes/Unity" {
					found = true
				}
			}
			if found != (test.want != "") {
				t.Fatalf("unexpected project scope: %+v", loaded.Index.Facts)
			}
			pack, err := BuildContext(request)
			if err != nil {
				t.Fatal(err)
			}
			hasRequestedSource := false
			for _, section := range pack.SourceSections {
				if section.Project == "crownandrunes/Unity" && test.want == "" {
					t.Fatalf("foreign source section returned: %+v", section)
				}
				if section.Project == test.want && section.Path == "Arena.cs" && section.ReadReceipt != "" {
					hasRequestedSource = true
				}
			}
			if test.want != "" && !hasRequestedSource {
				t.Fatalf("requested Unity declaration missing: %+v", pack.SourceSections)
			}
		})
	}
}

func TestAdaptiveTopLevelEngineProjectPathsAndQualifiedSymbols(t *testing.T) {
	root := t.TempDir()
	writeContextSourceFile(t, root, ".goregraph-workspace.yml", "projects: []\n")
	writeContextSourceFile(t, root, "goregraph/watcher.go", "package watch\nfunc RefreshWatcher() {}\n")
	writeContextSourceFile(t, root, "Unity/Arena.cs", "class Arena { void Stand() {} }\n")
	writeContextSourceFile(t, root, "Godot/Player.cs", "class Player { void Move() {} }\n")
	index := scan.AgentContextIndexRecord{SchemaVersion: scan.SchemaVersion, Facts: []scan.AgentContextFactRecord{
		{ID: "watcher", Project: "goregraph", Kind: "symbol", File: "watcher.go", Name: "RefreshWatcher", Line: 1, EndLine: 1},
		{ID: "stand", Project: "Unity", Kind: "symbol", File: "Arena.cs", Name: "Stand", Qualified: "Arena.Stand", Line: 1, EndLine: 1},
		{ID: "godot", Project: "Godot", Kind: "symbol", File: "Player.cs", Name: "Move", Qualified: "Player.Move", Line: 1, EndLine: 1},
	}}
	writeContextIndexAt(t, filepath.Join(root, ".goregraph-workspace", "agent", "context-index.json"), index)
	for _, test := range []struct{ query, want string }{
		{"Explain Stand in ./Unity.", "stand"},
		{"Inspect Unity/Arena.cs", "stand"},
		{"Prüfe ./Godot/Player.cs", "godot"},
		{"Explain Arena.Stand", "stand"},
		{"Explain Unity and Godot support", ""},
		{"Erkläre Unity-Updates", ""},
	} {
		t.Run(test.query, func(t *testing.T) {
			request := ContextRequest{Root: filepath.Join(root, "goregraph"), Query: test.query, ProtocolVersion: AdaptiveV2}
			loaded, err := scopeProductionIndex(loadedContextIndex{Index: index, ScopeRoot: root, Workspace: true},
				request)
			if err != nil {
				t.Fatal(err)
			}
			var neighbor string
			for _, fact := range loaded.Index.Facts {
				if fact.ID != "watcher" {
					if neighbor != "" {
						t.Fatalf("multiple neighboring projects selected: %+v", loaded.Index.Facts)
					}
					neighbor = fact.ID
				}
			}
			if neighbor != test.want {
				t.Fatalf("neighboring fact = %q, want %q", neighbor, test.want)
			}
			pack, err := BuildContext(request)
			if err != nil {
				t.Fatal(err)
			}
			got := ""
			for _, section := range pack.SourceSections {
				switch section.Project {
				case "Unity":
					got = "stand"
				case "Godot":
					got = "godot"
				}
			}
			if got != test.want {
				t.Fatalf("neighboring evidence = %q, want %q; pack = %+v", got, test.want, pack)
			}
		})
	}
	t.Run("ambiguous qualified symbol", func(t *testing.T) {
		index.Facts = append(index.Facts, scan.AgentContextFactRecord{
			ID: "other-stand", Project: "games/Unity", Kind: "symbol", File: "Arena.cs", Name: "Stand", Qualified: "Arena.Stand", Line: 1, EndLine: 1,
		})
		loaded := loadedContextIndex{Index: index, ScopeRoot: root, Workspace: true}
		request := ContextRequest{Root: filepath.Join(root, "goregraph"), Query: "Explain Arena.Stand", ProtocolVersion: AdaptiveV2}
		got, err := scopeProductionIndex(loaded, request)
		if err != nil || len(got.Index.Facts) != 1 || got.Index.Facts[0].ID != "watcher" {
			t.Fatalf("ambiguous owner/member selected a neighboring declaration: %+v (%v)", got.Index.Facts, err)
		}
		request.Root, request.Query = root, "Inspect games/Unity/Arena.cs"
		got, err = scopeProductionIndex(loaded, request)
		if err != nil || len(got.Index.Facts) != 1 || got.Index.Facts[0].ID != "other-stand" {
			t.Fatalf("explicit workspace path did not select only its project: %+v (%v)", got.Index.Facts, err)
		}
	})
}
