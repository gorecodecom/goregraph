package scan

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/gorecodecom/goregraph/internal/config"
)

func snapshotPaths(t *testing.T, root string) []string {
	t.Helper()
	files, _, err := SnapshotProjectFiles(context.Background(), root, config.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, file := range files {
		paths = append(paths, file.Path)
	}
	return paths
}

func TestEditorScratchFilesAreIgnoredEverywhere(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"main.go", "notes.swp.md", "~notes.txt", "a#b", "backup~/kept.go"} {
		writeFile(t, root, name, "package main\n")
	}
	for _, name := range []string{"main.go.swp", "main.go.swo", "main.go~", ".#main.go", "#main.go#", ".DS_Store", "sub/.DS_Store", "sub/x.swp", "sub/.#lock", "sub/#draft#"} {
		writeFile(t, root, name, "scratch")
	}
	want := []string{"a#b", "backup~/kept.go", "main.go", "notes.swp.md", "~notes.txt"}
	if got := snapshotPaths(t, root); !reflect.DeepEqual(got, want) {
		t.Fatalf("snapshot = %v, want %v", got, want)
	}
}

func TestUnityScratchRulesApplyOnlyToUnityProjects(t *testing.T) {
	layout := func(root string) {
		writeFile(t, root, "Assets/InitTestScene0a1b.unity", "scene")
		writeFile(t, root, "Assets/InitTestScene0a1b.unity.meta", "guid: 11111111111111111111111111111111\n")
		writeFile(t, root, "Assets/InitTestSceneNotes.txt", "kept")
		writeFile(t, root, "Assets/Nested/InitTestScene1.unity", "kept")
		writeFile(t, root, "Assets/Main.unity", "kept")
		writeFile(t, root, "Library/Cache.cs", "class Cache {}")
		writeFile(t, root, "UserSettings/Layout.cs", "class Layout {}")
		writeFile(t, root, "Temp/t.cs", "class T {}")
		writeFile(t, root, "Logs/l.cs", "class L {}")
		writeFile(t, root, "obj/o.cs", "class O {}")
	}
	unity := t.TempDir()
	writeFile(t, unity, "ProjectSettings/ProjectVersion.txt", "m_EditorVersion: 6000.0.1f1\n")
	writeFile(t, unity, "Packages/manifest.json", "{}")
	layout(unity)
	wantUnity := []string{"Assets/InitTestSceneNotes.txt", "Assets/Main.unity", "Assets/Nested/InitTestScene1.unity", "Packages/manifest.json", "ProjectSettings/ProjectVersion.txt"}
	if got := snapshotPaths(t, unity); !reflect.DeepEqual(got, wantUnity) {
		t.Fatalf("unity snapshot = %v, want %v", got, wantUnity)
	}

	plain := t.TempDir()
	layout(plain)
	wantPlain := []string{
		"Assets/InitTestScene0a1b.unity", "Assets/InitTestScene0a1b.unity.meta", "Assets/InitTestSceneNotes.txt", "Assets/Main.unity", "Assets/Nested/InitTestScene1.unity",
		"Library/Cache.cs", "Logs/l.cs", "Temp/t.cs", "UserSettings/Layout.cs", "obj/o.cs",
	}
	if got := snapshotPaths(t, plain); !reflect.DeepEqual(got, wantPlain) {
		t.Fatalf("plain snapshot = %v, want %v", got, wantPlain)
	}
}

func TestIgnoreDigestCoversVolatileRules(t *testing.T) {
	plain := t.TempDir()
	unity := t.TempDir()
	writeFile(t, unity, "ProjectSettings/ProjectVersion.txt", "m_EditorVersion: 6000.0.1f1\n")
	writeFile(t, unity, "Packages/manifest.json", "{}")
	_, plainReport, err := SnapshotProjectFiles(context.Background(), plain, config.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	_, unityReport, err := SnapshotProjectFiles(context.Background(), unity, config.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	const digestWithoutRules = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	if plainReport.IgnoreDigest == digestWithoutRules || plainReport.IgnoreDigest == unityReport.IgnoreDigest {
		t.Fatalf("digest does not reflect the volatile rules: plain %s unity %s", plainReport.IgnoreDigest, unityReport.IgnoreDigest)
	}
}

func TestWalkTreatsVanishedFilesAsAbsent(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "a.go", "package a\n")
	writeFile(t, root, "b.go", "package b\n")
	writeFile(t, root, "gone/c.go", "package c\n")
	var visited []string
	_, err := WalkProjectFiles(context.Background(), root, config.Defaults(), func(file WalkedFile) error {
		visited = append(visited, file.Path)
		if file.Path == "a.go" {
			if err := os.Remove(filepath.Join(root, "b.go")); err != nil {
				t.Fatal(err)
			}
			if err := os.RemoveAll(filepath.Join(root, "gone")); err != nil {
				t.Fatal(err)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"a.go"}
	if runtime.GOOS == "windows" {
		// A Windows directory listing already carries each file's metadata, so
		// a file deleted after the listing is still visited. Reading it then
		// reports fs.ErrNotExist, which the inventory treats as absent.
		want = []string{"a.go", "b.go"}
	}
	if !reflect.DeepEqual(visited, want) {
		t.Fatalf("visited = %v, want %v", visited, want)
	}
}

func TestWalkStillFailsOnUnreadableDirectories(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("permission errors cannot be provoked")
	}
	root := t.TempDir()
	writeFile(t, root, "locked/a.go", "package a\n")
	locked := filepath.Join(root, "locked")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o755) })
	_, err := WalkProjectFiles(context.Background(), root, config.Defaults(), func(WalkedFile) error { return nil })
	if err == nil || !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("err = %v, want a permission error", err)
	}
}

func TestProjectFileRecordReportsVanishedFilesAsNotExist(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"gone.go", "gone.png"} {
		_, _, err := projectFileRecord(context.Background(), root, WalkedFile{Path: name, Size: 3})
		if !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s: err = %v, want not-exist", name, err)
		}
	}
}

func TestBuildIndexesWithoutAFileThatVanishedDuringExtraction(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "a.go", "package a\n")
	writeFile(t, root, "b.go", "package b\n")
	options := DefaultBuildOptions()
	options.Observer = func(event BuildEvent) {
		if event.Phase == "extract" && event.File == "b.go" && event.Outcome == "started" {
			if err := os.Remove(filepath.Join(root, "b.go")); err != nil && !errors.Is(err, fs.ErrNotExist) {
				t.Error(err)
			}
		}
	}
	result, err := RunBuildWithOptions(context.Background(), root, config.Defaults(), BuildTargetAll, options)
	if err != nil {
		t.Fatal(err)
	}
	if result.ScannedFiles != 1 {
		t.Fatalf("scanned files = %d, want only a.go", result.ScannedFiles)
	}
}

func TestBuildRejectsAVanishedFileThatReturnsBeforePublication(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "a.go", "package a\n")
	writeFile(t, root, "b.go", "package b\n")
	options := DefaultBuildOptions()
	options.Observer = func(event BuildEvent) {
		switch {
		case event.Phase == "extract" && event.File == "b.go" && event.Outcome == "started":
			if err := os.Remove(filepath.Join(root, "b.go")); err != nil {
				t.Error(err)
			}
		case event.Phase == "resolve":
			if err := os.WriteFile(filepath.Join(root, "b.go"), []byte("package b\n"), 0o644); err != nil {
				t.Error(err)
			}
		}
	}
	_, err := RunBuildWithOptions(context.Background(), root, config.Defaults(), BuildTargetAll, options)
	if err == nil || !strings.Contains(err.Error(), "source inputs changed during analysis") {
		t.Fatalf("err = %v, want the inputs-changed error", err)
	}
}
