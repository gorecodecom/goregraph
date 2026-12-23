package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestTeamOnlyAcceptsPublishedContext(t *testing.T) {
	root := t.TempDir()
	writeImpactFixture(t, root, false)
	input := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"task_context","arguments":{"query":"Save","root":"../"}}}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"get_file","arguments":{}}}
{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"task_context","arguments":{"query":"Save","mode":"review"}}}
`)
	var out, diag bytes.Buffer
	if code := runTeam([]string{root}, input, &out, &diag); code != 0 {
		t.Fatalf("%d: %s", code, diag.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 4 {
		t.Fatal(out.String())
	}
	var listed struct {
		Result struct {
			Tools []struct {
				Name        string
				InputSchema struct{ Properties map[string]any }
			}
		}
	}
	if err := json.Unmarshal([]byte(lines[0]), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Result.Tools) != 1 || listed.Result.Tools[0].Name != "task_context" || listed.Result.Tools[0].InputSchema.Properties["root"] != nil {
		t.Fatal(lines[0])
	}
	if !strings.Contains(lines[1], "root is fixed") || !strings.Contains(lines[2], "unknown tool") || !strings.Contains(lines[3], "test-generation") || strings.Contains(lines[3], `"error":`) {
		t.Fatal(out.String())
	}
}

func TestTeamRejectsIncompleteReleases(t *testing.T) {
	root := t.TempDir()
	var out, diag bytes.Buffer
	reject := func() {
		t.Helper()
		if code := runTeam([]string{root}, strings.NewReader(""), &out, &diag); code != 1 || out.Len() != 0 {
			t.Fatalf("accepted invalid snapshot: %s", out.String())
		}
	}
	reject()
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatalf("created entries %v: %v", entries, err)
	}
	writeImpactFixture(t, root, false)
	manifest := filepath.Join(root, "goregraph-out", "manifest.json")
	if err := os.WriteFile(manifest, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	reject()
	if runtime.GOOS != "windows" {
		writeImpactFixture(t, root, false)
		index := filepath.Join(root, "goregraph-out", "agent", "context-index.json")
		outside := filepath.Join(t.TempDir(), "other.json")
		if err := os.Rename(index, outside); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, index); err != nil {
			t.Fatal(err)
		}
		reject()
	}
}
