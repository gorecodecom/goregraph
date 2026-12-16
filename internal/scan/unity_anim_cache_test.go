package scan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gorecodecom/goregraph/internal/config"
	"github.com/gorecodecom/goregraph/internal/gitignore"
)

func benchmarkAnimationSource() string {
	return "--- !u!74 &7400000\nAnimationClip:\n  m_Name: Move\n  m_References:\n" +
		strings.Repeat("  - time: 0.125\n    value: {x: 1, y: 2, z: 3}\n", 5000)
}

func BenchmarkUnityAnimationParse(b *testing.B) {
	body := benchmarkAnimationSource()
	record := fileRecord("Assets/Move.anim", int64(len(body)), []byte(body))
	b.ReportAllocs()
	b.SetBytes(int64(len(body)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := parseUnityFile(context.Background(), record, body); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkUnityAnimationCacheReuse(b *testing.B) {
	body := benchmarkAnimationSource()
	record := fileRecord("Assets/Move.anim", int64(len(body)), []byte(body))
	cache := readUnityAnimationCache(b.TempDir())
	if _, err := cache.parse(context.Background(), record, body); err != nil {
		b.Fatal(err)
	}
	cache.previous = cache.current
	cache.current = make(map[string]json.RawMessage)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cache.bytes = 0
		if _, err := cache.parse(context.Background(), record, body); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkUnityAnimationProjectScan(b *testing.B) {
	for _, warm := range []bool{false, true} {
		b.Run(fmt.Sprintf("warm=%t", warm), func(b *testing.B) {
			root := b.TempDir()
			cfg := config.Defaults()
			cfg.Workspace, cfg.UpdateGitignore = false, false
			ctx := context.Background()
			options := DefaultBuildOptions()
			out := filepath.Join(root, cfg.OutputDir)
			body := benchmarkAnimationSource()
			write := func(name, contents string) {
				b.Helper()
				name = filepath.Join(root, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
					b.Fatal(err)
				}
				if err := os.WriteFile(name, []byte(contents), 0o600); err != nil {
					b.Fatal(err)
				}
			}
			for i := 0; i < 8; i++ {
				write(fmt.Sprintf("Assets/Clip%d.anim", i), body)
			}
			write("ProjectSettings/ProjectVersion.txt", "m_EditorVersion: 6000.0.65f1\n")
			write("Packages/manifest.json", "{}")
			write("Assets/Player.cs", "public class Player {}")
			if warm {
				initial, _, err := scanProjectWithOptions(ctx, root, cfg, gitignore.Matcher{}, options)
				if err != nil {
					b.Fatal(err)
				}
				if err := os.MkdirAll(out, 0o700); err != nil {
					b.Fatal(err)
				}
				initial.unityAnimations.persist(out)
				if len(readUnityAnimationCache(out).previous) != 8 {
					b.Fatal("expected eight cached animations")
				}
			}
			write("Assets/Player.cs", "public class Player { public int Score; }")
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, _, err := scanProjectWithOptions(ctx, root, cfg, gitignore.Matcher{}, options); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestUnityAnimationCacheMatchesFreshAnalysisAndResolvesCurrentMetadata(t *testing.T) {
	const oldGUID = "11111111111111111111111111111111"
	const newGUID = "22222222222222222222222222222222"
	body := "--- !u!74 &7400000\nAnimationClip:\n  m_Name: Move\n  m_LoopTime: 1\n" +
		"  m_Ref: {fileID: 1, guid: " + oldGUID + "}\n"
	anim := fileRecord("Assets/Move.anim", int64(len(body)), []byte(body))
	target := fileRecord("Assets/Target.asset", 0, nil)
	meta := fileRecord(target.Path+".meta", 0, nil)
	ctx := context.Background()
	out := t.TempDir()
	cold := readUnityAnimationCache(out)
	initial, err := cold.parse(ctx, anim, body)
	if err != nil || len(initial.objects) != 1 || len(initial.objects[0].references) != 1 {
		t.Fatalf("initial parse: %+v (%v)", initial, err)
	}
	cold.persist(out)
	warm := readUnityAnimationCache(out)
	if len(warm.previous) != 1 {
		t.Fatal("no animation cache survived reloading")
	}
	// Force the cache-hit path to prove it uses the parser result from disk.
	reused, err := warm.parse(ctx, anim, "")
	if err != nil || !reflect.DeepEqual(reused, initial) {
		t.Fatalf("warm parse differs: %+v (%v)", reused, err)
	}
	for _, guid := range []string{oldGUID, newGUID} {
		metaSource, err := parseUnityFile(ctx, meta, "guid: "+guid)
		if err != nil {
			t.Fatal(err)
		}
		files := []FileRecord{anim, target, meta}
		want, wantFacts := analyzeUnityAssets(files, []unityFile{initial, metaSource}, ProjectSymbolFacts{})
		got, gotFacts := analyzeUnityAssets(files, []unityFile{reused, metaSource}, ProjectSymbolFacts{})
		if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(gotFacts, wantFacts) {
			t.Fatalf("warm output differs after metadata changed to %s", guid)
		}
		found := false
		for _, ref := range got.References {
			if ref.Property == "m_Ref" {
				found = true
				if (ref.To != "") != (guid == oldGUID) {
					t.Fatalf("reference reused outdated metadata: %+v", ref)
				}
			}
		}
		if !found {
			t.Fatal("animation reference disappeared")
		}
	}
	changed := strings.Replace(body, "Move", "Updated", 1)
	changedRecord := fileRecord(anim.Path, int64(len(changed)), []byte(changed))
	fresh, err := warm.parse(ctx, changedRecord, changed)
	if err != nil || len(fresh.objects) != 1 || fresh.objects[0].node.Name != "Updated" {
		t.Fatalf("changed source reused stale parsing: %+v (%v)", fresh, err)
	}
	renamed := fileRecord("Assets/Renamed.anim", int64(len(body)), []byte(body))
	moved, err := warm.parse(ctx, renamed, body)
	if err != nil || len(moved.objects) != 1 || moved.objects[0].node.File != renamed.Path || moved.objects[0].node.ID == initial.objects[0].node.ID {
		t.Fatalf("renamed source reused stale identity: %+v (%v)", moved, err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := warm.parse(canceled, anim, body); !errors.Is(err, context.Canceled) {
		t.Fatalf("cached parse failed to honor cancellation: %v", err)
	}
}

func TestUnityAnimationCacheRejectsCorruptAndIncompatibleData(t *testing.T) {
	out := t.TempDir()
	for _, body := range []string{
		"not JSON",
		`{"Version":-1,"Extractor":"` + currentExtractorRevision + `","Entries":{"Assets/Move.anim":{}}}`,
		fmt.Sprintf(`{"Version":%d,"Extractor":"older","Entries":{"Assets/Move.anim":{}}}`, unityAnimationCacheVersion),
		strings.Repeat("x", unityAnimationCacheLimit+1),
	} {
		if err := os.WriteFile(filepath.Join(out, unityAnimationCacheName), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if cache := readUnityAnimationCache(out); len(cache.previous) != 0 {
			t.Fatal("invalid cache was accepted")
		}
	}
}

func TestUnityAnimationCacheReparsesValidJSONWithCorruptPayload(t *testing.T) {
	const path = "Assets/Move.anim"
	body := benchmarkAnimationSource()
	record := fileRecord(path, int64(len(body)), []byte(body))
	out := t.TempDir()
	cache := readUnityAnimationCache(out)
	want, err := cache.parse(context.Background(), record, body)
	if err != nil {
		t.Fatal(err)
	}
	cache.persist(out)
	file := filepath.Join(out, unityAnimationCacheName)
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	corrupt := strings.Replace(string(data), `"name":"Move"`, `"name":"Invalid"`, 1)
	if string(data) == corrupt || !json.Valid([]byte(corrupt)) {
		t.Fatal("fixture did not produce syntactically valid corruption")
	}
	if err := os.WriteFile(file, []byte(corrupt), 0o600); err != nil {
		t.Fatal(err)
	}
	warm := readUnityAnimationCache(out)
	if len(warm.previous) != 1 {
		t.Fatal("expected to load the corrupt entry before checksum validation")
	}
	got, err := warm.parse(context.Background(), record, body)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("corrupt cached payload was reused: %+v (%v)", got, err)
	}
	if !reflect.DeepEqual(warm.current[path], cache.current[path]) {
		t.Fatal("fresh parsing did not repair the cache entry")
	}
}

func TestUnityAnimationCachePersistsWithProjectOutput(t *testing.T) {
	root := t.TempDir()
	cfg := config.Defaults()
	cfg.Workspace, cfg.UpdateGitignore = false, false
	out := filepath.Join(root, cfg.OutputDir)
	clip := "Assets/Move.anim"
	writeFile(t, root, "ProjectSettings/ProjectVersion.txt", "m_EditorVersion: 6000.0.65f1\n")
	writeFile(t, root, "Packages/manifest.json", "{}")
	writeFile(t, root, clip, benchmarkAnimationSource())
	writeFile(t, root, "Assets/Player.cs", "public class Player {}")
	build := func() []byte {
		t.Helper()
		if _, err := RunBuildWithOptions(context.Background(), root, cfg, BuildTargetAll, DefaultBuildOptions()); err != nil {
			t.Fatal(err)
		}
		assets, err := os.ReadFile(filepath.Join(out, "index", "assets.json"))
		if err != nil {
			t.Fatal(err)
		}
		return assets
	}
	build()
	first := readUnityAnimationCache(out).previous[clip]
	if len(first) == 0 {
		t.Fatal("first build did not persist animation results")
	}
	writeFile(t, root, "Assets/Player.cs", "public class Player { public int Score; }")
	warmAssets := build()
	if after := readUnityAnimationCache(out).previous[clip]; !reflect.DeepEqual(after, first) {
		t.Fatal("unchanged animation result changed after editing C#")
	}
	if err := os.Remove(filepath.Join(out, unityAnimationCacheName)); err != nil {
		t.Fatal(err)
	}
	if coldAssets := build(); !reflect.DeepEqual(coldAssets, warmAssets) {
		t.Fatal("warm and cold builds produced different asset graphs")
	}
	originalBody := benchmarkAnimationSource()
	writeFile(t, root, clip, strings.Replace(originalBody, "Move", "Candidate", 1))
	options := DefaultBuildOptions()
	options.Observer = func(event BuildEvent) {
		if event.Phase == "resolve" && event.Outcome == "started" {
			writeFile(t, root, clip, strings.Replace(originalBody, "Move", "ChangedAgain", 1))
		}
	}
	if _, err := RunBuildWithOptions(context.Background(), root, cfg, BuildTargetAll, options); !errors.Is(err, ErrSourceChanged) {
		t.Fatalf("changed source did not stop publication: %v", err)
	}
	if after := readUnityAnimationCache(out).previous[clip]; !reflect.DeepEqual(after, first) {
		t.Fatal("abandoned analysis replaced the committed cache")
	}
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(clip))); err != nil {
		t.Fatal(err)
	}
	build()
	if entries := readUnityAnimationCache(out).previous; len(entries) != 0 {
		t.Fatal("deleted animation remained cached")
	}
}
