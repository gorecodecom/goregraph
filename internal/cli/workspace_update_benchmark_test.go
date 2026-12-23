package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorecodecom/goregraph/internal/scan"
)

func BenchmarkWorkspaceUpdateProcessing(b *testing.B) {
	const animation = "%YAML 1.1\n%TAG !u! tag:unity3d.com,2011:\n--- !u!74 &7400000\nAnimationClip:\n  m_Name: "
	const script = "public class Player { public int Score() { return %d; } }\n"
	for _, scenario := range []struct {
		name        string
		wantChanged int
	}{
		{name: "unchanged"},
		{name: "csharp", wantChanged: 1},
		{name: "animation", wantChanged: 1},
		{name: "project-removed"},
		{name: "two-unstable-projects", wantChanged: 1},
	} {
		b.Run(scenario.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				b.StopTimer()
				root := b.TempDir()
				write := func(name, body string) {
					path := filepath.Join(root, name)
					if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
						b.Fatal(err)
					}
					if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
						b.Fatal(err)
					}
				}
				write("game/ProjectSettings/ProjectVersion.txt", "m_EditorVersion: 6000.0.0f1\n")
				write("game/Packages/manifest.json", "{}\n")
				write("game/Assets/Player.cs", fmt.Sprintf(script, 1))
				for clip := 0; clip < 16; clip++ {
					write(fmt.Sprintf("game/Assets/Clip%d.anim", clip), animation+fmt.Sprintf("Clip%d\n", clip))
				}
				for _, project := range []string{"noisy-a", "noisy-b"} {
					write(project+"/go.mod", "module example.test/"+project+"\n")
					write(project+"/main.go", "package demo\nfunc Initial() {}\n")
				}
				args := []string{root, "--workspace", root, "--no-update-gitignore"}
				execution := buildExecution{ctx: context.Background(), options: scan.DefaultBuildOptions()}
				var diagnostic bytes.Buffer
				if code := runWorkspaceUpdate(args, io.Discard, &diagnostic, execution); code != 0 {
					b.Fatalf("initialize fixture: %d %s", code, diagnostic.String())
				}
				readIndex := func(project string) []byte {
					body, err := os.ReadFile(filepath.Join(root, project, "goregraph-out", "index", "files.json"))
					if err != nil {
						b.Fatal(err)
					}
					return body
				}
				before := map[string][]byte{}
				for _, project := range []string{"game", "noisy-a", "noisy-b"} {
					before[project] = readIndex(project)
				}
				switch scenario.name {
				case "csharp":
					write("game/Assets/Player.cs", fmt.Sprintf(script, 2))
				case "animation":
					write("game/Assets/Clip0.anim", animation+"Changed\n")
				case "project-removed":
					if err := os.Rename(filepath.Join(root, "noisy-a"), filepath.Join(b.TempDir(), "noisy-a")); err != nil {
						b.Fatal(err)
					}
					delete(before, "noisy-a")
				case "two-unstable-projects":
					write("game/Assets/Player.cs", fmt.Sprintf(script, 2))
					write("noisy-a/main.go", "package demo\nfunc Changed() {}\n")
					write("noisy-b/main.go", "package demo\nfunc Changed() {}\n")
					execution.watcher = true
					execution.options.Observer = func(event scan.BuildEvent) {
						if event.Phase == "resolve" && event.Outcome == "started" && strings.HasPrefix(event.Project, "noisy-") {
							write(event.Project+"/main.go", "package demo\nfunc ChangedDuringAnalysis() {}\n")
						}
					}
				}
				diagnostic.Reset()
				b.StartTimer()
				code := runWorkspaceUpdate(args, io.Discard, &diagnostic, execution)
				b.StopTimer()
				if execution.watcher {
					if code == 0 || !strings.Contains(diagnostic.String(), "pending retry for noisy-a, noisy-b") {
						b.Fatalf("expected both noisy projects to be deferred: %d %s", code, diagnostic.String())
					}
				} else if code != 0 {
					b.Fatalf("update fixture: %d %s", code, diagnostic.String())
				}
				changed := 0
				for project, old := range before {
					if !bytes.Equal(old, readIndex(project)) {
						changed++
						if project != "game" {
							b.Fatalf("unexpected change in published index for %q", project)
						}
					}
				}
				if changed != scenario.wantChanged {
					b.Fatalf("published %d changed project inventories, want %d", changed, scenario.wantChanged)
				}
				if scenario.name == "project-removed" {
					body, err := os.ReadFile(filepath.Join(root, ".goregraph-workspace", "index", "registry.json"))
					if err != nil {
						b.Fatal(err)
					}
					var registry scan.WorkspaceRegistryRecord
					if err := json.Unmarshal(body, &registry); err != nil {
						b.Fatal(err)
					}
					if len(registry.Projects) != 2 {
						b.Fatalf("workspace still lists removed project: %+v", registry.Projects)
					}
				}
				b.ReportMetric(float64(changed), "changed-projects/op")
			}
		})
	}
}
