package scan

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gorecodecom/goregraph/internal/scipauto"
)

func TestWorkspaceDashboardSCIPProjection(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, project := range []string{"enabled", "disabled", "missing"} {
		if err := os.Mkdir(filepath.Join(root, project), 0700); err != nil {
			t.Fatal(err)
		}
	}
	graph := WorkspaceGraphRecord{Root: root}
	for _, project := range []string{"enabled", "enabled", "disabled", "missing", "../outside", filepath.Join(root, "enabled")} {
		graph.Nodes = append(graph.Nodes, WorkspaceGraphNodeRecord{Kind: "project", Project: project})
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "escape")); err == nil {
		graph.Nodes = append(graph.Nodes, WorkspaceGraphNodeRecord{Kind: "project", Project: "escape"})
	}
	var visited []string
	result := collectDashboardSCIP(graph, func(root string) scipauto.Status {
		project := filepath.Base(root)
		visited = append(visited, project)
		switch project {
		case "enabled":
			return scipauto.Status{
				State: "ready", Count: 3,
				Tools: []scipauto.Tool{{Name: "scip-typescript", Path: "/private/path/scip-typescript", Install: "private command"}},
			}
		case "missing":
			return scipauto.Status{State: "missing", Tools: []scipauto.Tool{{Name: "scip-go"}}}
		default:
			return scipauto.Status{State: "disabled"}
		}
	})
	if !reflect.DeepEqual(visited, []string{"enabled", "disabled", "missing"}) {
		t.Fatalf("unexpected inspected projects: %v", visited)
	}
	want := map[string]dashboardSCIPStatus{
		"enabled": {State: "ready", Count: 3, Tools: []dashboardSCIPTool{{Name: "scip-typescript", Available: true}}},
		"missing": {State: "missing", Tools: []dashboardSCIPTool{{Name: "scip-go"}}},
	}
	if !reflect.DeepEqual(result, want) {
		t.Fatalf("statuses: got %+v, want %+v", result, want)
	}
	body, err := json.Marshal(workspaceDashboardPayload{SCIP: result})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "private") {
		t.Fatalf("dashboard contains machine-local tool data: %s", body)
	}
}

func TestWorkspaceDashboardSCIPOmitsDisabledStatus(t *testing.T) {
	graph := WorkspaceGraphRecord{Root: t.TempDir(), Nodes: []WorkspaceGraphNodeRecord{{Kind: "project", Project: "."}}}
	result := collectDashboardSCIP(graph, func(string) scipauto.Status {
		return scipauto.Status{State: "disabled"}
	})
	body, err := json.Marshal(workspaceDashboardPayload{SCIP: result})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), `"scip"`) {
		t.Fatalf("disabled status should omit payload field: %s", body)
	}
}

func TestWorkspaceDashboardSCIPQualityRuntime(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatalf("node is required for dashboard behavior tests: %v", err)
	}
	uiScript := dashboardFile("workspace-ui.js")
	start := strings.Index(uiScript, "function renderSCIPQuality()")
	if start < 0 {
		t.Fatal("missing SCIP quality render function")
	}
	end := strings.Index(uiScript[start:], "function renderQuality()")
	if end < 0 {
		t.Fatal("SCIP quality render function is incomplete")
	}
	if !strings.Contains(uiScript, "if(scip)document.querySelector('#content .quality-grid').insertAdjacentHTML('beforebegin',scip);") {
		t.Fatal("quality page does not include SCIP status")
	}
	script := uiScript[start:start+end] + `
const assert = require('node:assert/strict');
const esc = value => String(value).replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;');
const state = {moduleScope: 'all'};
const selectedProject = () => 'service-a';
const workspace = {scip: {
  'service-a': {state: 'ready', count: 42, tools: [{name:'scip-go', available:true}]},
  'service-b': {state: 'failed', count: 123, tools: [{name:'scip-typescript', available:false}]},
  '<private>': {state: 'stale', count: 999}
}};
let html = renderSCIPQuality();
assert.ok(html.includes('service-a') && html.includes('Aktuell') && html.includes('42'));
assert.ok(html.includes('service-b') && html.includes('Fehlgeschlagen') && html.includes('scip-typescript (fehlt)'));
assert.ok(html.includes('Veraltet') && !html.includes('999') && !html.includes('123'));
assert.ok(html.includes('&lt;private&gt;') && !html.includes('<private>'));
state.moduleScope = 'service';
html = renderSCIPQuality();
assert.ok(html.includes('service-a') && !html.includes('service-b'));
workspace.scip = {};
assert.equal(renderSCIPQuality(), '');
`
	if output, err := exec.Command(node, "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("SCIP dashboard rendering failed: %v\n%s", err, output)
	}
}
