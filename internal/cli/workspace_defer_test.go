package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorecodecom/goregraph/internal/scan"
)

func TestWorkspaceWatcherDefersOnlyUnstableProject(t *testing.T) {
	for _, mode := range []string{"manual", "reading", "analysis", "publication", "multiple", "new-project"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
			projects := []string{a, b}
			if mode == "multiple" {
				projects = append(projects, filepath.Join(root, "c"))
			}
			for _, project := range projects {
				writeFile(t, project, "go.mod", "module example.test/"+filepath.Base(project)+"\n")
				writeFile(t, project, "main.go", "package demo\nfunc Original() {}\n")
			}
			args := []string{root, "--workspace", root, "--no-update-gitignore"}
			var stderr bytes.Buffer
			exec := buildExecution{ctx: context.Background(), options: scan.DefaultBuildOptions()}
			run := func() int {
				stderr.Reset()
				return runWorkspaceUpdate(args, io.Discard, &stderr, exec)
			}
			if run() != 0 {
				t.Fatal(stderr.String())
			}
			var newProject string
			if mode == "new-project" {
				newProject = filepath.Join(root, "c")
				writeFile(t, newProject, "go.mod", "module example.test/c\n")
				writeFile(t, newProject, "main.go", "package demo\nfunc Changing() {}\n")
			}
			index := func(project string) string {
				data, err := os.ReadFile(filepath.Join(project, "goregraph-out", "agent", "context-index.json"))
				if err != nil {
					t.Fatal(err)
				}
				return string(data)
			}
			previous := map[string]string{}
			writeFile(t, a, "main.go", "package demo\nfunc Stable() {}\n")
			for _, project := range projects[1:] {
				previous[project] = index(project)
				writeFile(t, project, "main.go", "package demo\nfunc Changing() {}\n")
			}
			exec.watcher = mode != "manual"
			phase := "resolve"
			if mode == "publication" {
				phase = "project"
			}
			if mode == "reading" {
				phase = "extract"
			}
			exec.options.Observer = func(event scan.BuildEvent) {
				if (event.Project == "b" || event.Project == "c") && event.Phase == phase && event.Outcome == "started" {
					if mode == "reading" {
						if event.File == "main.go" {
							writeFile(t, b, "main.go", "package demo\nfunc SettledAfterReadingRace() {}\n")
						}
						return
					}
					writeFile(t, filepath.Join(root, event.Project), "main.go", "package demo\nfunc Settled() {}\n")
				}
			}
			if run() == 0 || !strings.Contains(stderr.String(), "source inputs changed") {
				t.Fatalf("missing retry signal: %s", stderr.String())
			}
			for project, old := range previous {
				if index(project) != old {
					t.Fatalf("unstable project changed: %s", project)
				}
			}
			if strings.Contains(index(a), "Stable") != exec.watcher {
				t.Fatalf("wrong project state after interrupted build: %s", stderr.String())
			}
			if newProject != "" {
				if _, err := os.Stat(filepath.Join(newProject, "goregraph-out", "agent", "context-index.json")); !os.IsNotExist(err) {
					t.Fatalf("new unstable project was published, stat error %v", err)
				}
				body, err := os.ReadFile(filepath.Join(root, ".goregraph-workspace", "index", "registry.json"))
				if err != nil {
					t.Fatal(err)
				}
				var registry scan.WorkspaceRegistryRecord
				if err := json.Unmarshal(body, &registry); err != nil {
					t.Fatal(err)
				}
				found := false
				for _, project := range registry.Projects {
					if project.Path == "c" && !project.Indexed && project.Status == "not_indexed" {
						found = true
					}
				}
				if !found {
					t.Fatal("new unstable project was not reported as unindexed")
				}
			}
			assertWorkspaceProjectionValid(t, root)
			exec.options.Observer = nil
			if run() != 0 || !strings.Contains(index(a), "Stable") {
				t.Fatalf("retry failed: %s", stderr.String())
			}
			for project := range previous {
				if !strings.Contains(index(project), "Settled") {
					t.Fatalf("retry missed %s", project)
				}
			}
			if newProject != "" && !strings.Contains(index(newProject), "Settled") {
				t.Fatal("retry missed the new project")
			}
			assertWorkspaceProjectionValid(t, root)
		})
	}
}

func TestWorkspaceWatcherDefersRootLostAfterPlanning(t *testing.T) {
	root := t.TempDir()
	changing := filepath.Join(root, "a")
	stable := filepath.Join(root, "b")
	side := filepath.Join(t.TempDir(), "a")
	writeFile(t, changing, "go.mod", "module example.test/a\n")
	writeFile(t, stable, "go.mod", "module example.test/b\n")
	execution := buildExecution{ctx: context.Background(), options: scan.DefaultBuildOptions(), watcher: true}
	execution.options.Observer = func(event scan.BuildEvent) {
		if event.Phase == "snapshot" && event.Project == "b" {
			if err := os.Rename(changing, side); err != nil {
				t.Fatal(err)
			}
		}
	}
	args := []string{root, "--workspace", root, "--no-update-gitignore"}
	var stderr bytes.Buffer
	if code := runWorkspaceUpdate(args, io.Discard, &stderr, execution); code == 0 || !strings.Contains(stderr.String(), "pending retry for a") {
		t.Fatalf("missing retry diagnostic: %d %s", code, stderr.String())
	}
	outputIndex := filepath.Join("goregraph-out", "agent", "context-index.json")
	if _, err := os.Stat(filepath.Join(stable, outputIndex)); err != nil {
		t.Fatalf("stable project did not publish: %v", err)
	}
	assertWorkspaceProjectionValid(t, root)
	if err := os.Rename(side, changing); err != nil {
		t.Fatal(err)
	}
	execution.options.Observer = nil
	stderr.Reset()
	if code := runWorkspaceUpdate(args, io.Discard, &stderr, execution); code != 0 {
		t.Fatalf("retry failed: %d %s", code, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(changing, outputIndex)); err != nil {
		t.Fatalf("returned project did not publish: %v", err)
	}
	assertWorkspaceProjectionValid(t, root)
}
