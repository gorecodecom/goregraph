package scan

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorecodecom/goregraph/internal/config"
	"github.com/gorecodecom/goregraph/internal/gitignore"
)

func unityAnimationBody(name string, size int) string {
	var body strings.Builder
	body.WriteString("%YAML 1.1\n%TAG !u! tag:unity3d.com,2011:\n--- !u!74 &7400000\nAnimationClip:\n  m_Name: " + name + "\n  m_Curve:\n")
	for key := 0; body.Len() < size; key++ {
		fmt.Fprintf(&body, "  - serializedVersion: 3\n    time: %d.25\n    value: 1.5\n    inSlope: 0\n    outSlope: 0\n    tangentMode: 136\n    weightedMode: 0\n    inWeight: 0.33333334\n    outWeight: 0.33333334\n", key)
	}
	return body.String()
}

func TestUnityScanRetentionIsBoundedByOneDocument(t *testing.T) {
	const clips, clipSize = 64, 512 << 10
	root := t.TempDir()
	writeFile(t, root, "ProjectSettings/ProjectVersion.txt", "m_EditorVersion: 6000.6.4f1")
	writeFile(t, root, "Packages/manifest.json", "{}")
	writeFile(t, root, "Assets/Handler.cs", "public class Handler { public void Press(){} }")
	writeFile(t, root, "Assets/Handler.cs.meta", "guid: 11111111111111111111111111111111\n")
	writeFile(t, root, "Assets/Button.prefab", `%YAML 1.1
--- !u!114 &200
MonoBehaviour:
  m_Script: {fileID: 11500000, guid: 11111111111111111111111111111111, type: 3}
  onClick:
    m_PersistentCalls:
      m_Calls:
      - m_Target: {fileID: 200}
        m_MethodName: Press
        m_Mode: 1
        m_CallState: 2
`)
	for i := 0; i < clips; i++ {
		name := fmt.Sprintf("Clip%02d", i)
		writeFile(t, root, "Assets/Anim/"+name+".anim", unityAnimationBody(name, clipSize))
		writeFile(t, root, "Assets/Anim/"+name+".anim.meta", fmt.Sprintf("guid: %032x\n", i+1))
	}

	runtime.GC()
	var baseline runtime.MemStats
	runtime.ReadMemStats(&baseline)
	var peak uint64
	stop := make(chan struct{})
	var sampler sync.WaitGroup
	sampler.Add(1)
	go func() {
		defer sampler.Done()
		ticker := time.NewTicker(2 * time.Millisecond)
		defer ticker.Stop()
		for {
			var stats runtime.MemStats
			runtime.ReadMemStats(&stats)
			if stats.HeapAlloc > peak {
				peak = stats.HeapAlloc
			}
			select {
			case <-stop:
				return
			case <-ticker.C:
			}
		}
	}()
	index, _, err := scanProjectWithOptions(context.Background(), root, config.Defaults(), gitignore.Matcher{}, DefaultBuildOptions())
	close(stop)
	sampler.Wait()
	if err != nil {
		t.Fatal(err)
	}

	clipNodes, callbacks, scripts := 0, 0, 0
	for _, node := range index.Assets.Nodes {
		if node.Kind == "AnimationClip" && node.GUID != "" && node.LocalID == "7400000" {
			clipNodes++
		}
	}
	for _, ref := range index.SymbolFacts.References {
		if ref.Type == "persistent_callback" && ref.Resolution == SymbolResolutionExact {
			callbacks++
		}
		if ref.Type == "uses_script" && ref.Resolution == SymbolResolutionExact {
			scripts++
		}
	}
	if clipNodes != clips || callbacks != 1 || scripts != 1 {
		t.Fatalf("clips=%d callbacks=%d scripts=%d", clipNodes, callbacks, scripts)
	}

	input := uint64(clips * clipSize)
	increase := peak - min(peak, baseline.HeapAlloc)
	t.Logf("input=%d MiB peak increase=%d MiB (%.1fx)", input>>20, increase>>20, float64(increase)/float64(input))
	if limit := 2 * input; increase > limit {
		t.Fatalf("peak heap grew by %d MiB for %d MiB of Unity YAML; limit %d MiB", increase>>20, input>>20, limit>>20)
	}
}

func TestParseUnityFileStopsOnCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	body := "--- !u!1 &100\nGameObject:\n  m_Name: Knight\n"
	if _, err := parseUnityFile(ctx, FileRecord{Path: "Assets/Player.prefab"}, body); !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v", err)
	}
	if _, err := parseUnityFile(context.Background(), FileRecord{Path: "Assets/Player.prefab"}, body); err != nil {
		t.Fatal(err)
	}
}
