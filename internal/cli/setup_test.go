package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gorecodecom/goregraph/internal/scipauto"
)

func TestSetupPreviewAndLocalConsent(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(name, home)
	}
	root := t.TempDir()
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module test"), 0600); err != nil {
		t.Fatal(err)
	}
	check := func(code int, want string, args ...string) string {
		t.Helper()
		var out, diag bytes.Buffer
		got := Run(append([]string{"setup", root}, args...), &out, &diag)
		if got != code || !strings.Contains(out.String()+diag.String(), want) {
			t.Fatalf("%v: %d %q %q", args, got, out.String(), diag.String())
		}
		return out.String()
	}
	if preview := check(0, "go install"); strings.Contains(preview, "--enable-scip") || !strings.Contains(preview, "repeat setup") {
		t.Fatalf("unexpected advice for missing indexer: %s", preview)
	}
	check(1, "no supported indexer", "--enable-scip")
	tool := "scip-go"
	if runtime.GOOS == "windows" {
		tool += ".exe"
	}
	if err := os.WriteFile(filepath.Join(bin, tool), []byte("not executed"), 0700); err != nil {
		t.Fatal(err)
	}
	if preview := check(0, "Automatic SCIP: disabled"); !strings.Contains(preview, "--enable-scip --watch") {
		t.Fatalf("missing advice for available indexer: %s", preview)
	}
	check(2, "Usage:", "--disable-scip", "--enable-scip")
	check(2, "Usage:", "--yes")
	check(1, "SCIP not approved", "--enable-scip")
	answer := func(reply string) int {
		return runSetup([]string{root, "--enable-scip"}, strings.NewReader(reply), io.Discard, io.Discard)
	}
	if code := answer("n\n"); code != 1 || scipauto.Inspect(root).State != "disabled" {
		t.Fatalf("declined approval was stored: %d", code)
	}
	if code := answer("y\n"); code != 0 || scipauto.Inspect(root).State != "pending" {
		t.Fatalf("confirmed approval was not stored: %d", code)
	}
	check(1, "existing SCIP approval is unchanged", "--enable-scip")
	check(0, "Automatic SCIP disabled", "--disable-scip")
	check(0, "Automatic SCIP: pending", "--enable-scip", "--yes")
	check(0, "Automatic SCIP disabled", "--disable-scip")
	check(1, "no SCIP approval found", "--disable-scip")
	if scipauto.Inspect(root).State != "disabled" {
		t.Fatal("not revoked")
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 {
		t.Fatalf("project modified: %v / %v", entries, err)
	}
}
