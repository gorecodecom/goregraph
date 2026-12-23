package watch

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorecodecom/goregraph/internal/scan"
)

func TestCheckDueWithAndWithoutNativeEvents(t *testing.T) {
	now := time.Now()
	deadline := now.Add(time.Second)
	changes := make(chan struct{}, 1)
	if checkDue(now, deadline, changes) || checkDue(now, deadline, nil) {
		t.Fatal("checked before the idle deadline without an event")
	}
	changes <- struct{}{}
	if !checkDue(now, deadline, changes) {
		t.Fatal("an event must wake the watcher before the idle deadline")
	}
	if checkDue(now, deadline, changes) {
		t.Fatal("a consumed event must not trigger another check")
	}
	if !checkDue(deadline, deadline, changes) || !checkDue(deadline, deadline, nil) {
		t.Fatal("a periodic check must occur at the deadline in both modes")
	}
}

func TestIdleWorkspaceKeepsPollingWithoutNativeEvents(t *testing.T) {
	checks, _ := idleWorkspace(t, nil)
	// A growing idle interval would need more than 40 seconds for these checks.
	waitFor(t, func() bool { return checks.Load() >= 12 })
}

func TestIdleWorkspaceWaitsForNativeEvents(t *testing.T) {
	changes := make(chan struct{}, 1)
	checks, updates := idleWorkspace(t, changes)
	waitFor(t, func() bool { return updates.Load() == 1 && checks.Load() >= 2 })
	time.Sleep(200 * time.Millisecond)
	idle := checks.Load()
	time.Sleep(200 * time.Millisecond)
	if got := checks.Load(); got != idle {
		t.Fatalf("checked %d more times while idle without an event", got-idle)
	}
	changes <- struct{}{}
	waitFor(t, func() bool { return checks.Load() > idle })
}

// idleWorkspace runs a workspace watcher over unchanged inputs with the given
// native event stream and counts its file checks and updates.
func idleWorkspace(t *testing.T, changes <-chan struct{}) (checks, updates *atomic.Int32) {
	t.Helper()
	root := restartFixture(t)
	root.Workspace = true
	shortTimings(t)
	unpacedChecks(t)
	original := startFileEvents
	startFileEvents = func(string) (<-chan struct{}, func()) { return changes, nil }
	checks, updates = new(atomic.Int32), new(atomic.Int32)
	snapshot := func(context.Context, Root) (string, error) { checks.Add(1); return "unchanged", nil }
	update := func(func(scan.BuildEvent)) error { updates.Add(1); return nil }
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runWithProgress(ctx, root, update, snapshot) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
		startFileEvents = original
	})
	return checks, updates
}
