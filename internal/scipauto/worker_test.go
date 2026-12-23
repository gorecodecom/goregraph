package scipauto

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protowire"
)

func put(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0700); err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T) (string, grant) {
	t.Helper()
	home := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(name, home)
	}
	root, err := projectRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tools := t.TempDir()
	t.Setenv("PATH", tools)
	tool := "scip-go"
	if runtime.GOOS == "windows" {
		tool += ".exe"
	}
	put(t, filepath.Join(tools, tool), []byte("test program"))
	put(t, filepath.Join(root, "go.mod"), []byte("module sample"))
	put(t, filepath.Join(root, "main.go"), []byte("package sample"))
	if s := Inspect(root); s.State != "disabled" {
		t.Fatal(s)
	}
	if err := Enable(root, Detect(root)); err != nil {
		t.Fatal(err)
	}
	g, ok := approved(root)
	if !ok {
		t.Fatal("grant missing")
	}
	return root, g
}

func artifact() []byte {
	field := func(n protowire.Number, data []byte) []byte {
		return protowire.AppendBytes(protowire.AppendTag(nil, n, protowire.BytesType), data)
	}
	doc := func(file string, role byte) []byte {
		occ := append(field(1, []byte{0, 0, 1}), field(2, []byte("scip-go gomod sample v1 Name."))...)
		occ = append(occ, 0x18, role)
		return field(2, append(field(1, []byte(file)), field(2, occ)...))
	}
	return append(append(field(1, nil), doc("main.go", 1)...), doc("use.go", 0)...)
}

func TestAutomaticSCIPFreshness(t *testing.T) {
	root, g := fixture(t)
	ctx := context.Background()
	if got := EnabledProjects(filepath.Dir(root)); len(got) != 1 || got[0] != root {
		t.Fatal(got)
	}
	if got := EnabledProjects(t.TempDir()); len(got) != 0 {
		t.Fatal(got)
	}
	calls := 0
	run := func(_ context.Context, dir string, tool Tool, out string) error {
		calls++
		if dir != root || tool.Name != "scip-go" || within(root, out) {
			t.Fatal(dir, tool, out)
		}
		put(t, out, artifact())
		return nil
	}
	refresh(ctx, g, run)
	refresh(ctx, g, run)
	refs, status := Current(root)
	if status.State != "ready" || len(refs) != 1 || refs[0].DefinitionPath != "main.go" || calls != 1 {
		t.Fatal(status, refs, calls)
	}
	path := filepath.Join(root, "main.go")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	put(t, path, []byte("package change"))
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if refs, s := Current(root); len(refs) != 0 || s.State != "stale" {
		t.Fatal(refs, s)
	}
	refresh(ctx, g, run)
	if calls != 2 || Inspect(root).State != "ready" {
		t.Fatal(calls)
	}
	put(t, filepath.Join(g.dir(), "references.json"), []byte("[]"))
	if refs, s := Current(root); len(refs) != 0 || s.State != "stale" {
		t.Fatal(refs, s)
	}
	refresh(ctx, g, run)
	if calls != 3 || Inspect(root).Count != 1 {
		t.Fatal(calls)
	}
	put(t, filepath.Join(root, "added.go"), []byte("package sample"))
	if Inspect(root).State != "stale" {
		t.Fatal("addition ignored")
	}
	refresh(ctx, g, func(ctx context.Context, dir string, tool Tool, out string) error {
		put(t, path, []byte("package edit"))
		return run(ctx, dir, tool, out)
	})
	if Inspect(root).State != "stale" {
		t.Fatal("published mixed inputs")
	}
	refresh(ctx, g, run)
	if err := os.Remove(filepath.Join(root, "added.go")); err != nil {
		t.Fatal(err)
	}
	if Inspect(root).State != "stale" {
		t.Fatal("deletion ignored")
	}
}

func TestAutomaticSCIPBuildConfigChanges(t *testing.T) {
	root, g := fixture(t)
	put(t, filepath.Join(root, "tsconfig.json"), []byte(`{"extends":"./config/base.json"}`))
	for _, name := range []string{"config/base.json", "config/ts.jsonc", ".mvn/maven.config", "gradle/libs.versions.toml", "common/build.xml", "pnpm-lock.yaml"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		put(t, path, []byte("first"))
		refresh(context.Background(), g, func(_ context.Context, _ string, _ Tool, out string) error {
			put(t, out, artifact())
			return nil
		})
		if Inspect(root).State != "ready" {
			t.Fatal(name)
		}
		put(t, path, []byte("other"))
		if refs, s := Current(root); len(refs) > 0 || s.State != "stale" {
			t.Fatalf("missed change to %s: %v", name, s)
		}
	}
}

func TestAutomaticSCIPRevocationAndFailures(t *testing.T) {
	root, g := fixture(t)
	calls := 0
	run := func(context.Context, string, Tool, string) error { calls++; return errors.New("private output") }
	refresh(context.Background(), g, run)
	refresh(context.Background(), g, run)
	if s := Inspect(root); s.State != "failed" || strings.Contains(s.Reason, "private output") || calls != 1 {
		t.Fatal(s, calls)
	}
	if err := Disable(root); err != nil {
		t.Fatal(err)
	}
	if s := Inspect(root); s.State != "disabled" {
		t.Fatal(s)
	}
	if err := Enable(root, Detect(root)); err != nil {
		t.Fatal(err)
	}
	if current, ok := approved(root); !ok || current.ID == g.ID || Inspect(root).State != "pending" {
		t.Fatal("reused revoked grant")
	}
	if err := os.Rename(root, root+"-moved"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root + "-moved") })
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if _, ok := approved(root); ok {
		t.Fatal("replacement inherited trust")
	}
}

func TestAutomaticSCIPWorker(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX stub executable")
	}
	root, g := fixture(t)
	put(t, filepath.Join(root, "fixture.bin"), artifact())
	put(t, g.Tools[0].Path, []byte("#!/bin/sh\n/bin/cat fixture.bin > \"$2\"\n"))
	worker := Start(context.Background(), root, func(path string) bool { return path == root })
	defer worker.Close()
	for i := 0; i < 20; i++ {
		worker.Notify()
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if refs, s := Current(root); s.State == "ready" && len(refs) == 1 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("background refresh did not complete: %+v", Inspect(root))
}

func TestAutomaticSCIPRevokesDeletedProject(t *testing.T) {
	root, _ := fixture(t)
	path, err := filename(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	if err := Disable(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("grant survived revocation: %v", err)
	}
}

func TestRevocationRootResolvesParentsOfMissingPath(t *testing.T) {
	target, err := projectRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(target, alias); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	want := filepath.Join(target, "gone", "project")
	if got, err := revocationRoot(filepath.Join(alias, "gone", "project")); err != nil || got != want {
		t.Fatalf("resolved %q, want %q: %v", got, want, err)
	}
}

func TestAutomaticSCIPBacksOffWhenIndexerChangesInputs(t *testing.T) {
	for _, fails := range []bool{false, true} {
		root, g := fixture(t)
		calls := 0
		run := func(_ context.Context, _ string, _ Tool, out string) error {
			calls++
			put(t, filepath.Join(root, "generated.json"), []byte(strings.Repeat("x", calls)))
			if fails {
				return errors.New("build failed")
			}
			put(t, out, artifact())
			return nil
		}
		for range 10 {
			refresh(context.Background(), g, run)
		}
		const want = 2 // the first run and one immediate retry
		if calls != want {
			t.Fatalf("fails=%t: %d runs without waiting, want %d", fails, calls, want)
		}
		r := latest(g)
		r.Updated -= int64(2 * minUnsettledBackoff / time.Second)
		if err := writeJSON(filepath.Join(g.dir(), "status.json"), r); err != nil {
			t.Fatal(err)
		}
		refresh(context.Background(), g, run)
		if calls != want+1 {
			t.Fatalf("fails=%t: no retry after the backoff", fails)
		}
	}
}

func TestUnsettledBackoffGrowsToLimit(t *testing.T) {
	for runs, want := range map[int]time.Duration{0: 0, 1: 0, 2: time.Minute, 3: 2 * time.Minute, 7: 32 * time.Minute, 8: time.Hour, 1000: time.Hour} {
		if got := unsettledBackoff(runs); got != want {
			t.Errorf("%d runs: %s, want %s", runs, got, want)
		}
	}
}

func TestAutomaticSCIPRevocationNeedsMatchingApproval(t *testing.T) {
	root, _ := fixture(t)
	for _, path := range []string{root + "-typo", t.TempDir()} {
		if err := Disable(path); !errors.Is(err, ErrNotApproved) {
			t.Fatalf("%s: %v", path, err)
		}
	}
	if _, ok := approved(root); !ok {
		t.Fatal("revoked another project")
	}
	// On a case-insensitive filesystem another spelling is the same project.
	parent := filepath.Dir(root)
	spelled := filepath.Join(filepath.Dir(parent), strings.ToUpper(filepath.Base(parent)), filepath.Base(root))
	if _, err := os.Stat(spelled); err != nil {
		t.Skip("case-sensitive filesystem")
	}
	if err := Disable(spelled); err != nil {
		t.Fatal(err)
	}
	if _, ok := approved(root); ok {
		t.Fatal("grant survived revocation through another spelling")
	}
}

func TestAutomaticSCIPRetriesEditSavedDuringFailedRun(t *testing.T) {
	root, g := fixture(t)
	calls := 0
	refresh(context.Background(), g, func(context.Context, string, Tool, string) error {
		calls++
		put(t, filepath.Join(root, "main.go"), []byte("package fixed"))
		return errors.New("build failed")
	})
	refresh(context.Background(), g, func(_ context.Context, _ string, _ Tool, out string) error {
		calls++
		put(t, out, artifact())
		return nil
	})
	if s := Inspect(root); calls != 2 || s.State != "ready" {
		t.Fatalf("the edit was not indexed right away: %d runs, %+v", calls, s)
	}
}

func TestAutomaticSCIPSlowsDownWhileInputsKeepChanging(t *testing.T) {
	root, g := fixture(t)
	calls, version := 0, 0
	edit := func() {
		version++
		put(t, filepath.Join(root, "main.go"), []byte(fmt.Sprintf("package v%d", version)))
	}
	index := func(_ context.Context, _ string, _ Tool, out string) error {
		calls++
		edit()
		put(t, out, artifact())
		return nil
	}
	for range 5 {
		refresh(context.Background(), g, index)
		edit() // another process rewrites inputs between the runs too
	}
	if calls != 2 {
		t.Fatalf("%d runs in a row, want the first and one immediate retry", calls)
	}
	r := latest(g)
	r.Unsettled = 10
	r.Updated -= int64(2 * minUnsettledBackoff / time.Second)
	put(t, filepath.Join(g.dir(), "status.json"), mustJSON(t, r))
	if refresh(context.Background(), g, index); calls != 3 {
		t.Fatalf("a new edit had to wait longer than %s", minUnsettledBackoff)
	}
}

func TestEnableRefusesToolsTheUserHasNotSeen(t *testing.T) {
	root, _ := fixture(t)
	if err := Disable(root); err != nil {
		t.Fatal(err)
	}
	if err := Enable(root, nil); err == nil || Inspect(root).State != "disabled" {
		t.Fatalf("approved an unseen indexer: %v", err)
	}
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
