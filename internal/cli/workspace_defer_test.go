package cli

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorecodecom/goregraph/internal/scan"
)

func TestWorkspaceWatcherDefersOnlyUnstableProject(t *testing.T) {
	for _, mode := range []string{"manual", "analysis", "publication", "multiple"} {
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
			exec.options.Observer = func(event scan.BuildEvent) {
				if (event.Project == "b" || event.Project == "c") && event.Phase == phase && event.Outcome == "started" {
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
			assertWorkspaceProjectionValid(t, root)
		})
	}
}
