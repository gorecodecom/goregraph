package scipauto

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestDetectMatchingProjectMarkers(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", "")
	for _, file := range []string{"go.mod", "package.json", "pom.xml", "Application.slnx"} {
		writeMarker(t, root, file)
	}
	var got []string
	for _, tool := range Detect(root) {
		if tool.Path != "" || tool.Install == "" {
			t.Fatalf("unexpected tool: %+v", tool)
		}
		got = append(got, tool.Name)
	}
	want := []string{"scip-go", "scip-typescript", "scip-java", "scip-dotnet"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tools = %v, want %v", got, want)
	}
	if got := Detect(t.TempDir()); len(got) > 0 {
		t.Fatalf("unexpected tools for empty project: %v", got)
	}
}

func TestDetectAndRunPinnedOutsideProject(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test uses shell scripts as inert Unix executables")
	}
	root, external, outputDir := t.TempDir(), t.TempDir(), t.TempDir()
	writeMarker(t, root, "go.mod")
	writeExecutable(t, root, "scip-go", "#!/bin/sh\nexit 99\n")
	writeExecutable(t, external, "indexer-helper", "#!/bin/sh\nexit 0\n")
	resolved := writeExecutable(t, external, "scip-go", `#!/bin/sh
[ "$1" = "--output" ] || exit 1
[ "$3" = "./..." ] || exit 2
[ -f go.mod ] || exit 3
indexer-helper || exit 4
printf 'SCIP' > "$2"
`)
	t.Setenv("PATH", strings.Join([]string{".", root, external}, string(os.PathListSeparator)))
	tools := Detect(root)
	if len(tools) != 1 || tools[0].Path != resolved {
		t.Fatalf("tools = %+v, want executable %q", tools, resolved)
	}
	if tools[0].SearchPath != filepath.Dir(resolved) {
		t.Fatalf("search path = %q, want %q", tools[0].SearchPath, filepath.Dir(resolved))
	}
	// Discovery is not repeated by Run after the caller selected the executable.
	t.Setenv("PATH", root)
	output := filepath.Join(outputDir, "index.scip")
	if err := Run(context.Background(), root, tools[0], output); err != nil {
		t.Fatal(err)
	}
	if body, err := os.ReadFile(output); err != nil || string(body) != "SCIP" {
		t.Fatalf("artifact = %q, err = %v", body, err)
	}
	if err := Run(context.Background(), root, tools[0], output); err == nil {
		t.Fatal("overwrote an existing artifact")
	}
	if err := Run(context.Background(), root, tools[0], filepath.Join(root, "new.scip")); err == nil {
		t.Fatal("wrote an artifact into the project")
	}
	if err := Run(context.Background(), root, Tool{Name: "other", Path: resolved}, filepath.Join(outputDir, "other.scip")); err == nil {
		t.Fatal("unsupported indexer was executed")
	}
}

func TestDetectRejectsProjectSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic link test requires Unix")
	}
	root, outside := t.TempDir(), t.TempDir()
	writeMarker(t, root, "go.mod")
	inside := writeExecutable(t, root, "scip-go", "#!/bin/sh\nexit 99\n")
	if err := os.Symlink(inside, filepath.Join(outside, "scip-go")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", outside)
	tools := Detect(root)
	if len(tools) != 1 || tools[0].Path != "" {
		t.Fatalf("accepted project executable: %+v", tools)
	}
}

func TestRunReportsMissingOutputAndCancellation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test uses shell scripts as inert Unix executables")
	}
	root, directory, outputDir := t.TempDir(), t.TempDir(), t.TempDir()
	output := filepath.Join(outputDir, "result.scip")
	path := writeExecutable(t, directory, "scip-go", "#!/bin/sh\nexit 0\n")
	if err := Run(context.Background(), root, Tool{Name: "scip-go", Path: path}, output); err == nil {
		t.Fatal("missing artifact was reported as success")
	}
	path = writeExecutable(t, directory, "blocking", "#!/bin/sh\n/bin/sleep 30 &\nwait\n")
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := Run(ctx, root, Tool{Name: "scip-go", Path: path}, output)
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 5*time.Second {
		t.Fatalf("unexpected timeout behavior: %v", err)
	}
}

func TestToolArgumentsJavaUsesExplicitNonCleanBuild(t *testing.T) {
	output := filepath.Join(t.TempDir(), "result.scip")
	for _, test := range []struct {
		marker string
		want   []string
	}{
		{"pom.xml", []string{"Maven", "--", "--batch-mode", "-DskipTests", "test-compile"}},
		{"settings.gradle.kts", []string{"Gradle", "--", "--rerun-tasks", "scipPrintDependencies", "scipCompileAll"}},
	} {
		root := t.TempDir()
		writeMarker(t, root, test.marker)
		args, err := toolArguments(root, "scip-java", output)
		want := append([]string{"index", "--output", output, "--targetroot", output + ".shards", "--build-tool"}, test.want...)
		if err != nil || !reflect.DeepEqual(args, want) {
			t.Fatalf("args = %v, want %v; err = %v", args, want, err)
		}
	}
}

func writeMarker(t *testing.T, root, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), nil, 0600); err != nil {
		t.Fatal(err)
	}
}

func writeExecutable(t *testing.T, directory, name, contents string) string {
	t.Helper()
	path := filepath.Join(directory, name)
	if err := os.WriteFile(path, []byte(contents), 0700); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func TestDirectoryPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permissions")
	}
	root, directory := t.TempDir(), t.TempDir()
	writeMarker(t, root, "go.mod")
	path := writeExecutable(t, directory, "scip-go", "#!/bin/sh\nexit 0\n")
	directory = filepath.Dir(path)
	t.Setenv("PATH", directory)
	for _, test := range []struct {
		directory, file os.FileMode
		found, skipped  bool
	}{
		{0755, 0755, true, false},
		{0775, 0755, true, false}, // Homebrew's bin directory
		{0777, 0755, false, true},
		{0757, 0755, false, true},
		{0775, 0775, false, false},
	} {
		if err := errors.Join(os.Chmod(directory, test.directory), os.Chmod(path, test.file)); err != nil {
			t.Fatal(err)
		}
		if found := Detect(root)[0].Path == path; found != test.found {
			t.Errorf("%+v: found = %t", test, found)
		}
		if skipped := reflect.DeepEqual(SkippedDirectories(root), []SkippedDirectory{{directory, "unsafe owner or permissions on it or a parent"}}); skipped != test.skipped {
			t.Errorf("%+v: skipped = %v", test, SkippedDirectories(root))
		}
	}
}

func TestToolsOfTheEnclosingRepositoryAreRejected(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	repository := filepath.Join(home, "repository")
	project, tools := filepath.Join(repository, "service"), filepath.Join(repository, "tools")
	for _, directory := range []string{project, tools} {
		if err := os.MkdirAll(directory, 0755); err != nil {
			t.Fatal(err)
		}
	}
	writeMarker(t, project, "go.mod")
	name := "scip-go"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := writeExecutable(t, tools, name, "")
	t.Setenv("PATH", tools)
	if got := Detect(project)[0].Path; got != path {
		t.Fatalf("tool outside a repository = %q, want %q", got, path)
	}
	// A repository around the home directory does not make installed tools project code.
	writeMarker(t, home, ".git")
	if got := Detect(project)[0].Path; got != path {
		t.Fatalf("tool below a home repository = %q, want %q", got, path)
	}
	writeMarker(t, repository, ".git")
	if got := Detect(project)[0].Path; got != "" {
		t.Fatalf("accepted a tool from the project's repository: %q", got)
	}
	if skipped := SkippedDirectories(project); len(skipped) != 1 || !strings.Contains(skipped[0].Reason, "repository") {
		t.Fatalf("skipped = %+v", skipped)
	}
}
