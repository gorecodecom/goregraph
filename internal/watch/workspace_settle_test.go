package watch

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/gorecodecom/goregraph/internal/scan"
)

func TestWorkspaceSettlesStableProjectsDuringContinuousChanges(t *testing.T) {
	start := time.Unix(1, 0)
	settler := workspaceSettler{window: 3 * time.Second}
	a, b, c := "/workspace/a", "/workspace/b", "/workspace/c"
	initial := map[string]workspaceProjectObservation{
		a: {fingerprint: "original-a"},
		b: {fingerprint: "original-b"},
	}
	if got := settler.observe(initial, start); got[a] != "original-a" || got[b] != "original-b" || len(settler.deferred) != 0 {
		t.Fatalf("unexpected startup state: %v, deferred %v", got, settler.deferred)
	}

	for iteration := range 12 {
		observed := map[string]workspaceProjectObservation{
			a: {fingerprint: "settled-a"},
			b: {fingerprint: []string{"changing-b1", "changing-b2"}[iteration%2]},
			c: {changing: true},
		}
		got := settler.observe(observed, start.Add(time.Duration(iteration+1)*time.Second))
		wantA := "original-a"
		if iteration >= 3 {
			wantA = "settled-a"
		}
		if got[a] != wantA || got[b] != "original-b" || got[c] != "" {
			t.Fatalf("iteration %d: unexpected stable projects %v", iteration, got)
		}
		wantDeferred := []string{b, c}
		if iteration < 3 {
			wantDeferred = []string{a, b, c}
		}
		if !slices.Equal(settler.deferred, wantDeferred) {
			t.Fatalf("iteration %d: deferred %v, want %v", iteration, settler.deferred, wantDeferred)
		}
	}
	done := map[string]workspaceProjectObservation{
		a: {fingerprint: "settled-a"},
		b: {fingerprint: "settled-b"},
	}
	settler.observe(done, start.Add(13*time.Second))
	got := settler.observe(done, start.Add(16*time.Second))
	if got[b] != "settled-b" || len(settler.deferred) != 0 || len(got) != 2 {
		t.Fatalf("projects did not catch up or retain a verified removal: %v, deferred %v", got, settler.deferred)
	}
}

func TestWorkspaceWatcherUpdatesWhileNeighborsAreSettling(t *testing.T) {
	root := restartFixture(t)
	root.Workspace = true
	shortTimings(t)
	previousQuiet, previousAge := quietPeriod, maxPendingAge
	quietPeriod, maxPendingAge = 25*time.Millisecond, time.Hour
	t.Cleanup(func() { quietPeriod, maxPendingAge = previousQuiet, previousAge })
	settler := workspaceSettler{}
	active, noisy, failing := filepath.Join(root.Path, "a"), filepath.Join(root.Path, "b"), filepath.Join(root.Path, "c")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pending := make(chan []string, 4)
	update := func(ctx context.Context, _ func(scan.BuildEvent)) error {
		pending <- DeferredWorkspaceProjects(ctx)
		return nil
	}
	checks := 0
	snapshot := func(context.Context, Root) (string, error) {
		checks++
		current := make(map[string]workspaceProjectObservation)
		current[active] = workspaceProjectObservation{fingerprint: "new"}
		current[noisy] = workspaceProjectObservation{fingerprint: fmt.Sprint(checks)}
		current[failing] = workspaceProjectObservation{changing: checks > 1, fingerprint: "initial"}
		if checks == 1 {
			current[active] = workspaceProjectObservation{fingerprint: "old"}
		}
		got := settler.observe(current, time.Now())
		return got[active] + got[noisy] + got[failing], nil
	}
	var log syncBuffer
	done := make(chan error, 1)
	go func() { done <- runWatcherWithSettler(ctx, root, update, snapshot, watcherSettings(&log), &settler) }()
	defer func() {
		cancel()
		if err := awaitRun(t, done); err != nil {
			t.Error(err)
		}
	}()
	await := func() []string {
		t.Helper()
		select {
		case paths := <-pending:
			return paths
		case <-time.After(5 * time.Second):
			t.Fatal("stable workspace update did not run")
			return nil
		}
	}
	if got := await(); len(got) != 0 {
		t.Fatalf("initial update deferred %v", got)
	}
	if got := await(); !slices.Equal(got, []string{noisy, failing}) {
		t.Fatalf("update deferred %v, want both unstable projects", got)
	}
	status, err := GetStatus(root)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(status.SettlingProjects, []string{"b", "c"}) {
		t.Fatalf("watcher status settling projects = %v, want [b c]", status.SettlingProjects)
	}
}
