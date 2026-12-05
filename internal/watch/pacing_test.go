package watch

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorecodecom/goregraph/internal/scan"
)

func ageTree(t *testing.T, root string) {
	t.Helper()
	old := time.Now().Add(-time.Hour)
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err == nil && info.Mode().IsRegular() {
			err = os.Chtimes(path, old, old)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCachedFingerprintEqualsUncachedAcrossEdits(t *testing.T) {
	workspace := t.TempDir()
	orders := filepath.Join(workspace, "services", "orders")
	docs := filepath.Join(workspace, "documentation")
	for _, directory := range []string{orders, filepath.Join(docs, ".git")} {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(orders, "go.mod"), "module example.test/orders\n")
	write(filepath.Join(orders, "main.go"), "package main\n")
	write(filepath.Join(docs, "swagger.yaml"), "swagger: '2.0'\npaths: {}\n")
	ageTree(t, workspace)
	project, err := Resolve(orders, false)
	if err != nil {
		t.Fatal(err)
	}
	workspaceRoot, err := Resolve(workspace, true)
	if err != nil {
		t.Fatal(err)
	}
	cached := newFingerprinter()
	compare := func(label string, root Root) string {
		t.Helper()
		want, err := (&fingerprinter{}).snapshot(context.Background(), root)
		if err != nil {
			t.Fatal(err)
		}
		for pass := 0; pass < 2; pass++ {
			got, err := cached.snapshot(context.Background(), root)
			if err != nil || got != want {
				t.Fatalf("%s pass %d: cached %q uncached %q (%v)", label, pass, got, want, err)
			}
		}
		return want
	}
	before := []string{compare("project", project), compare("workspace", workspaceRoot)}
	write(filepath.Join(orders, "main.go"), "package main\nconst value = 1\n")
	write(filepath.Join(docs, "swagger.yaml"), "swagger: '2.0'\npaths: {}\ninfo: {}\n")
	after := []string{compare("project", project), compare("workspace", workspaceRoot)}
	for i := range before {
		if before[i] == after[i] {
			t.Fatalf("edit was not reflected in fingerprint %d", i)
		}
	}
}

type checkLog struct {
	mutex  sync.Mutex
	starts []time.Time
	ends   []time.Time
}

func (l *checkLog) snapshot(duration time.Duration) func(context.Context, Root) (string, error) {
	return func(context.Context, Root) (string, error) {
		started := time.Now()
		l.mutex.Lock()
		l.starts = append(l.starts, started)
		l.mutex.Unlock()
		time.Sleep(duration)
		l.mutex.Lock()
		l.ends = append(l.ends, time.Now())
		l.mutex.Unlock()
		return "snapshot", nil
	}
}

func (l *checkLog) count() int {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	return len(l.ends)
}

func TestCheckFrequencyRespectsDutyFactor(t *testing.T) {
	root := restartFixture(t)
	shortTimings(t)
	pacedChecks(t)
	const duration = 60 * time.Millisecond
	var checks checkLog
	var log syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- runWatcher(ctx, root, func(context.Context, func(scan.BuildEvent)) error { return nil }, checks.snapshot(duration), watcherSettings(&log))
	}()
	deadline := time.Now().Add(10 * time.Second)
	for checks.count() < 3 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	if err := awaitRun(t, done); err != nil {
		t.Fatal(err)
	}
	checks.mutex.Lock()
	defer checks.mutex.Unlock()
	if len(checks.ends) < 3 {
		t.Fatalf("only %d checks ran", len(checks.ends))
	}
	for i := 1; i < len(checks.ends); i++ {
		if gap := checks.starts[i].Sub(checks.ends[i-1]); gap < time.Duration(checkDutyFactor)*duration {
			t.Fatalf("check %d started %v after the previous one finished, want at least %v", i, gap, time.Duration(checkDutyFactor)*duration)
		}
	}
}

func TestStopRequestIsHonoredWhileNoCheckIsDue(t *testing.T) {
	root := restartFixture(t)
	shortTimings(t)
	pacedChecks(t)
	var checks checkLog
	var log syncBuffer
	done := make(chan error, 1)
	go func() {
		done <- runWatcher(context.Background(), root, func(context.Context, func(scan.BuildEvent)) error { return nil }, checks.snapshot(200*time.Millisecond), watcherSettings(&log))
	}()
	waitFor(t, func() bool { return checks.count() == 1 })
	if requested, err := RequestStop(root); err != nil || !requested {
		t.Fatalf("stop request failed: %v %v", requested, err)
	}
	started := time.Now()
	if err := awaitRun(t, done); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("stop took %v while the next check was %v away", elapsed, time.Duration(checkDutyFactor)*200*time.Millisecond)
	}
	if checks.count() != 1 {
		t.Fatalf("a check ran after the stop request: %d", checks.count())
	}
	assertStoppedAndReleased(t, root)
}

func TestDueRetryRunsWithoutDueFileCheck(t *testing.T) {
	root := restartFixture(t)
	shortTimings(t)
	pacedChecks(t)
	var checks checkLog
	var log syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var attempts, checksAtRetry atomic.Int32
	done := make(chan error, 1)
	go func() {
		done <- runWatcher(ctx, root, func(context.Context, func(scan.BuildEvent)) error {
			if attempts.Add(1) == 1 {
				return errors.New("transient update failure")
			}
			checksAtRetry.Store(int32(checks.count()))
			return nil
		}, checks.snapshot(200*time.Millisecond), watcherSettings(&log))
	}()
	waitFor(t, func() bool { return attempts.Load() == 2 })
	if got := checksAtRetry.Load(); got != 1 {
		t.Fatalf("retry waited for the next file check: %d checks had run", got)
	}
	cancel()
	if err := awaitRun(t, done); err != nil {
		t.Fatal(err)
	}
}
