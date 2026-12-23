package plugins

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/gorecodecom/goregraph/internal/version"
)

func TestGoreGraphPluginConfiguration(t *testing.T) {
	type identity struct {
		Name        string
		Version     string
		Description string
	}
	var codex struct {
		identity
		Skills     string
		MCPServers string
	}
	var claude identity
	readJSON(t, "goregraph/.codex-plugin/plugin.json", &codex)
	readJSON(t, "goregraph/.claude-plugin/plugin.json", &claude)
	if codex.identity != claude || claude.Name != "goregraph" || claude.Version != version.Version || claude.Description == "" {
		t.Fatalf("inconsistent plugin identities: Codex %+v, Claude %+v", codex.identity, claude)
	}
	if codex.Skills != "./skills/" || codex.MCPServers != "./.mcp.json" {
		t.Fatalf("unexpected Codex component paths: %+v", codex)
	}
	for _, name := range []string{"context-followup", "goregraph-setup"} {
		if _, err := os.Stat(filepath.Join("goregraph", "skills", name, "SKILL.md")); err != nil {
			t.Fatalf("missing packaged skill: %v", err)
		}
	}

	var mcp struct {
		MCPServers map[string]struct {
			Type    string
			Command string
			Args    []string
			URL     string
		}
	}
	readJSON(t, filepath.Join("goregraph", codex.MCPServers), &mcp)
	server, exists := mcp.MCPServers["goregraph"]
	if len(mcp.MCPServers) != 1 || !exists {
		t.Fatalf("expected one GoreGraph server, got %v", mcp.MCPServers)
	}
	expectedArgs := []string{"mcp", "--protocol", "adaptive-v2"}
	if server.Type != "stdio" || server.Command != "goregraph" || server.URL != "" || !reflect.DeepEqual(server.Args, expectedArgs) {
		t.Fatalf("expected the local read-only adaptive MCP launcher, got %+v", server)
	}

	var marketplace struct {
		Name    string
		Plugins []struct {
			Name   string
			Source string
			Policy struct {
				Installation   string
				Authentication string
			}
		}
	}
	readJSON(t, "../.claude-plugin/marketplace.json", &marketplace)
	if marketplace.Name != "goregraph" || len(marketplace.Plugins) != 1 {
		t.Fatalf("unexpected marketplace: %+v", marketplace)
	}
	entry := marketplace.Plugins[0]
	if entry.Name != claude.Name || entry.Source != "./plugins/goregraph" {
		t.Fatalf("unexpected plugin source: %+v", entry)
	}
	if entry.Policy.Installation != "AVAILABLE" || entry.Policy.Authentication != "ON_INSTALL" {
		t.Fatalf("unexpected automatic install or authentication policy: %+v", entry.Policy)
	}
}

func readJSON(t *testing.T, path string, target any) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if err := json.Unmarshal(content, target); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
}
