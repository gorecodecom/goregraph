package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorecodecom/goregraph/internal/agent"
	"github.com/gorecodecom/goregraph/internal/scan"
	"google.golang.org/protobuf/encoding/protowire"
)

func writeImpactFixture(t *testing.T, root string, workspace bool) {
	t.Helper()
	output := "goregraph-out"
	if workspace {
		output = ".goregraph-workspace"
	}
	dir := filepath.Join(root, output, "agent")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	idx := scan.AgentContextIndexRecord{
		SchemaVersion: scan.SchemaVersion,
		Facts: []scan.AgentContextFactRecord{
			{ID: "model", Kind: "symbol", File: "model.go", Project: "api", Name: "Item", Line: 2},
			{ID: "save", Kind: "symbol", File: "save.go", Project: "api", Name: "Save", Line: 3},
			{ID: "web", Kind: "api_contract", File: "save.ts", Project: "web", Name: "send", Line: 8},
			{ID: "spec", Kind: "test", File: "save.test.ts", Project: "web", Name: "TestSave", Line: 6},
			{ID: "other", Kind: "symbol", File: "model.go", Project: "unrelated", Name: "Other", Line: 2},
		},
		Edges: []scan.AgentContextEdgeRecord{
			{ID: "calls", Kind: "call", FromFactID: "save", ToFactID: "model"},
			{ID: "cycle", Kind: "use", FromFactID: "model", ToFactID: "save"},
			{ID: "test", Kind: "test_target", FromFactID: "spec", ToFactID: "web"},
		},
	}
	if workspace {
		idx.Edges = append(idx.Edges, scan.AgentContextEdgeRecord{ID: "http", Kind: "http_contract", FromFactID: "web", ToFactID: "save"})
	} else {
		idx.Facts = idx.Facts[:4]
		for i := range idx.Facts {
			idx.Facts[i].Project = "."
		}
	}
	m := scan.OutputManifest{Tool: scan.ToolName, Schema: scan.SchemaVersion, GenerationID: "test-generation"}
	m.Agent.GeneratedAt = "2026-01-01T00:00:00Z"
	m.Agent.Complete = true
	for path, obj := range map[string]any{filepath.Join(dir, "context-index.json"): idx, filepath.Join(root, output, "manifest.json"): m} {
		data, err := json.Marshal(obj)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := scan.WithOutputRead(context.Background(), root, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestAffectedWorkspace(t *testing.T) {
	root := t.TempDir()
	writeImpactFixture(t, root, true)
	run := func(args ...string) agent.AffectedReport {
		t.Helper()
		var out, diag bytes.Buffer
		if code := Run(append([]string{"affected", root}, args...), &out, &diag); code != 0 {
			t.Fatalf("code %d: %s", code, diag.String())
		}
		var report agent.AffectedReport
		if err := json.Unmarshal(out.Bytes(), &report); err != nil {
			t.Fatal(err)
		}
		return report
	}
	got := run("--file", "api/model.go", "--file", "api/model.go")
	if got.Truncated || len(got.Changed) != 1 || len(got.Dependents) != 3 || strings.Join(got.Projects, ",") != "api,web" || strings.Join(got.Tests, ",") != "web/save.test.ts" || got.Health.GenerationID != "test-generation" {
		t.Fatalf("%+v", got)
	}
	for i, kind := range []string{"call", "http_contract", "test_target"} {
		if got.Dependents[i].Kind != kind || got.Dependents[i].Depth != i+1 {
			t.Fatalf("%+v", got)
		}
	}
	got = run("--file", "api/model.go", "--depth", "1")
	if !got.Truncated || len(got.Dependents) != 1 || len(got.Tests) != 0 {
		t.Fatalf("%+v", got)
	}
	got = run("--file", "web/save.ts", "--file", "api/model.go")
	if len(got.Dependents) != 2 || got.Dependents[1].Depth != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestAffectedSCIPOverlay(t *testing.T) {
	root := t.TempDir()
	writeImpactFixture(t, root, false)
	field := func(n protowire.Number, data []byte) []byte {
		return protowire.AppendBytes(protowire.AppendTag(nil, n, protowire.BytesType), data)
	}
	doc := func(file string, line, role byte) []byte {
		occ := append(field(1, []byte{line, 0, 4}), field(2, []byte("scip-go gomod example v1 Save()."))...)
		occ = append(occ, 0x18, role)
		return field(2, append(field(1, []byte(file)), field(2, occ)...))
	}
	data := append(field(1, nil), doc("save.go", 2, 1)...)
	data = append(data, doc("save.ts", 7, 0)...)
	data = append(data, doc("unknown.ts", 9, 0)...)
	name := filepath.Join(root, "index.scip")
	if err := os.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	args := []string{"affected", root, "--file", "save.go"}
	if code := Run(append(args, "--scip", name), &out, &diag); code != 0 {
		t.Fatalf("%d: %s", code, diag.String())
	}
	var got agent.AffectedReport
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.SCIP == nil || got.SCIP.Accepted != 1 || got.SCIP.Skipped != 1 || got.SCIP.Freshness != "unverified" || len(got.Tests) != 1 || !strings.Contains(out.String(), `"kind":"scip_reference","line":8,"target_line":3`) {
		t.Fatalf("%s", out.String())
	}
	out.Reset()
	if code := Run(args, &out, &diag); code != 0 || strings.Contains(out.String(), "save.ts") {
		t.Fatalf("overlay persisted: %s %s", out.String(), diag.String())
	}
	for _, bad := range [][]string{{"--file", "../save.go"}, {"--file", "missing.go"}, {"--file", "save.go", "--depth", "33"}, {"--file", "save.go", "--scip", root}, {"--file", "save.go", "--scip", filepath.Join(root, "goregraph-out", "manifest.json")}} {
		out.Reset()
		if Run(append([]string{"affected", root}, bad...), &out, &diag) == 0 || out.Len() != 0 {
			t.Fatalf("accepted %v: %s", bad, out.String())
		}
	}
}

func TestAffectedAfterPlainProjectBuild(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"go.mod":  "module sample\n\ngo 1.23\n",
		"main.go": "package main\n\nfunc main() { greet() }\n\nfunc greet() {}\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"build", "all", root}, {"affected", root, "--file", "main.go"}} {
		var out, diag bytes.Buffer
		if code := Run(args, &out, &diag); code != 0 {
			t.Fatalf("%v: code %d: %s", args, code, diag.String())
		}
	}
}

func TestAffectedIncludesFilesWithoutSymbols(t *testing.T) {
	for _, workspace := range []bool{false, true} {
		root := t.TempDir()
		project, prefix, build := root, "", []string{"build", "all", root}
		if workspace {
			project, prefix = filepath.Join(root, "services", "web"), "services/web/"
			build = []string{"workspace", "build", "all", root}
		}
		if err := os.MkdirAll(filepath.Join(project, "src"), 0700); err != nil {
			t.Fatal(err)
		}
		for name, body := range map[string]string{
			"package.json": "{\"name\":\"sample\"}",
			"src/lib.ts":   "export function greet() { return \"hi\"; }\n",
			"src/main.ts":  "import { greet } from \"./lib\";\nconsole.log(greet());\n",
		} {
			if err := os.WriteFile(filepath.Join(project, name), []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
		}
		run := func(args ...string) string {
			t.Helper()
			var out, diag bytes.Buffer
			if code := Run(args, &out, &diag); code != 0 {
				t.Fatalf("%v: code %d: %s", args, code, diag.String())
			}
			return out.String()
		}
		run(build...)
		var report agent.AffectedReport
		if err := json.Unmarshal([]byte(run("affected", root, "--file", prefix+"src/lib.ts")), &report); err != nil {
			t.Fatal(err)
		}
		if len(report.Dependents) != 1 || report.Dependents[0].File != prefix+"src/main.ts" || report.Dependents[0].Line != 1 {
			t.Errorf("workspace %t: dependents = %+v", workspace, report.Dependents)
		}
		run("affected", root, "--file", prefix+"src/main.ts")
	}
}
