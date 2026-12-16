//go:build darwin && cgo

package watch

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestFileEventsWakeForExternalChange(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	events, stop := watchFileEvents(root)
	if stop == nil {
		if os.Getenv("GOREGRAPH_TEST_REQUIRE_NATIVE_EVENTS") == "1" {
			t.Fatal("could not start FSEvents stream")
		}
		t.Skip("FSEvents is unavailable in this test environment")
	}
	defer stop()
	if output, err := exec.Command("/usr/bin/touch", filepath.Join(root, "main.go")).CombinedOutput(); err != nil {
		t.Fatalf("touch source file: %v (%s)", err, output)
	}
	select {
	case <-events:
	case <-time.After(5 * time.Second):
		t.Fatal("missing filesystem event for an external file change")
	}
}
