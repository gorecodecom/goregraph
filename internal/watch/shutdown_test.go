package watch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorecodecom/goregraph/internal/scan"
)

type syncBuffer struct {
	mutex  sync.Mutex
	buffer bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return b.buffer.Write(p)
}

func (b *syncBuffer) String() string {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return b.buffer.String()
}

func (b *syncBuffer) count(fragment string) int {
	return strings.Count(b.String(), fragment)
}

func watcherSettings(log *syncBuffer) runSettings {
	return runSettings{log: &eventLog{out: log}, sampleMemory: processMemory}
}

func staticSnapshot(context.Context, Root) (string, error) { return "snapshot", nil }

func shortTimings(t *testing.T) {
	t.Helper()
	grace, retry, resourceRetry, sample := shutdownGrace, retryInterval, resourceRetryInterval, memorySampleInterval
	shutdownGrace, retryInterval, resourceRetryInterval, memorySampleInterval = 150*time.Millisecond, 30*time.Millisecond, time.Hour, 5*time.Millisecond
	t.Cleanup(func() {
		shutdownGrace, retryInterval, resourceRetryInterval, memorySampleInterval = grace, retry, resourceRetry, sample
	})
}

func awaitRun(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("watcher did not return")
		return nil
	}
}

func assertStoppedAndReleased(t *testing.T, root Root) {
	t.Helper()
	runtimePath, err := statePath(root, "runtime.json")
	if err != nil {
		t.Fatal(err)
	}
	var live runtimeState
	if err := readJSON(runtimePath, &live); err != nil || !live.Stopped {
		t.Fatalf("runtime not marked stopped: %+v %v", live, err)
	}
	lock, _ := statePath(root, "run.lock")
	if _, err := os.Stat(lock); !os.IsNotExist(err) {
		t.Fatalf("run.lock was not released: %v", err)
	}
}

func TestCancelledWatcherAbandonsUnresponsiveUpdateAfterGracePeriod(t *testing.T) {
	root := restartFixture(t)
	shortTimings(t)
	var log syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	entered, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	done := make(chan error, 1)
	go func() {
		done <- runWatcher(ctx, root, func(context.Context, func(scan.BuildEvent)) error {
			close(entered)
			<-release
			return nil
		}, staticSnapshot, watcherSettings(&log))
	}()
	<-entered
	started := time.Now()
	cancel()
	err := awaitRun(t, done)
	if !errors.Is(err, ErrShutdownTimeout) {
		t.Fatalf("err=%v", err)
	}
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("shutdown took %v", elapsed)
	}
	assertStoppedAndReleased(t, root)
	for _, line := range []string{"watcher started", "shutdown requested cause=signal", "grace period", "shutdown completed"} {
		if log.count(line) != 1 {
			t.Fatalf("log lacks %q exactly once:\n%s", line, log.String())
		}
	}
}

func TestCancelledWatcherReturnsNilWhenUpdateStopsInTime(t *testing.T) {
	root := restartFixture(t)
	shortTimings(t)
	var log syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	entered := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- runWatcher(ctx, root, func(updateCtx context.Context, _ func(scan.BuildEvent)) error {
			close(entered)
			<-updateCtx.Done()
			return updateCtx.Err()
		}, staticSnapshot, watcherSettings(&log))
	}()
	<-entered
	cancel()
	if err := awaitRun(t, done); err != nil {
		t.Fatal(err)
	}
	assertStoppedAndReleased(t, root)
	if log.count("shutdown requested cause=signal") != 1 || log.count("shutdown completed") != 1 || log.count("grace period") != 0 {
		t.Fatalf("unexpected log:\n%s", log.String())
	}
}

func TestResourceLimitFailureDelaysRetryAndIsLogged(t *testing.T) {
	root := restartFixture(t)
	shortTimings(t)
	var log syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var updates atomic.Int32
	done := make(chan error, 1)
	go func() {
		done <- runWatcher(ctx, root, func(context.Context, func(scan.BuildEvent)) error {
			updates.Add(1)
			return fmt.Errorf("%w: injected", ErrResourceLimit)
		}, staticSnapshot, watcherSettings(&log))
	}()
	waitFor(t, func() bool { return log.count("update failed") == 1 })
	time.Sleep(10 * pollInterval)
	if updates.Load() != 1 {
		t.Fatalf("update retried %d times despite the resource retry delay", updates.Load())
	}
	cancel()
	if err := awaitRun(t, done); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), "watcher memory limit exceeded") {
		t.Fatalf("limit not logged:\n%s", log.String())
	}
}

func TestResourceLimitFailureYieldsToChangedFingerprint(t *testing.T) {
	root := restartFixture(t)
	shortTimings(t)
	originalQuiet := quietPeriod
	quietPeriod = 10 * time.Millisecond
	t.Cleanup(func() { quietPeriod = originalQuiet })
	var log syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var updates, version atomic.Int32
	done := make(chan error, 1)
	go func() {
		done <- runWatcher(ctx, root, func(context.Context, func(scan.BuildEvent)) error {
			if updates.Add(1) == 1 {
				return fmt.Errorf("%w: injected", ErrResourceLimit)
			}
			return nil
		}, func(context.Context, Root) (string, error) { return fmt.Sprint("v", version.Load()), nil }, watcherSettings(&log))
	}()
	waitFor(t, func() bool { return updates.Load() == 1 })
	time.Sleep(10 * pollInterval)
	if updates.Load() != 1 {
		t.Fatalf("limit failure retried without a change: %d", updates.Load())
	}
	version.Store(1)
	waitFor(t, func() bool { return updates.Load() == 2 })
	cancel()
	if err := awaitRun(t, done); err != nil {
		t.Fatal(err)
	}
}

func TestOrdinaryUpdateFailureIsLoggedOnceAndRecoveryIsLogged(t *testing.T) {
	root := restartFixture(t)
	shortTimings(t)
	var log syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var updates atomic.Int32
	done := make(chan error, 1)
	go func() {
		done <- runWatcher(ctx, root, func(context.Context, func(scan.BuildEvent)) error {
			if updates.Add(1) <= 2 {
				return errors.New("scan failed:\nbroken input")
			}
			return nil
		}, staticSnapshot, watcherSettings(&log))
	}()
	waitFor(t, func() bool { return log.count("update recovered after failure") == 1 })
	cancel()
	if err := awaitRun(t, done); err != nil {
		t.Fatal(err)
	}
	if updates.Load() != 3 || log.count("update failed") != 1 || !strings.Contains(log.String(), `error="scan failed: broken input"`) {
		t.Fatalf("updates=%d log:\n%s", updates.Load(), log.String())
	}
	for _, line := range strings.Split(strings.TrimSpace(log.String()), "\n") {
		if _, err := time.Parse(time.RFC3339, strings.Fields(line)[0]); err != nil {
			t.Fatalf("line without RFC3339 timestamp: %q", line)
		}
	}
}

func TestFileCheckFailureIsLoggedOnlyWhenTheErrorChanges(t *testing.T) {
	root := restartFixture(t)
	shortTimings(t)
	var log syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var checks atomic.Int32
	done := make(chan error, 1)
	go func() {
		done <- runWatcher(ctx, root, func(context.Context, func(scan.BuildEvent)) error { return nil }, func(context.Context, Root) (string, error) {
			if checks.Add(1) <= 5 {
				return "", errors.New("read denied")
			}
			return "", errors.New("read failed")
		}, watcherSettings(&log))
	}()
	waitFor(t, func() bool { return checks.Load() >= 8 && log.count("file check failed") == 2 })
	cancel()
	if err := awaitRun(t, done); err != nil {
		t.Fatal(err)
	}
	if log.count("file check failed") != 2 {
		t.Fatalf("repeated check failures were logged:\n%s", log.String())
	}
}

func TestMemoryGuardCancelsTheRunningUpdate(t *testing.T) {
	root := restartFixture(t)
	shortTimings(t)
	var log syncBuffer
	settings := watcherSettings(&log)
	settings.memoryLimit, settings.sampleMemory = 1<<20, func() uint64 { return 8 << 20 }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var updates atomic.Int32
	done := make(chan error, 1)
	go func() {
		done <- runWatcher(ctx, root, func(updateCtx context.Context, _ func(scan.BuildEvent)) error {
			updates.Add(1)
			<-updateCtx.Done()
			return updateCtx.Err()
		}, staticSnapshot, settings)
	}()
	waitFor(t, func() bool {
		status, _ := GetStatus(root)
		return strings.Contains(status.LastError, "process memory 8 MiB exceeds the limit of 1 MiB")
	})
	if !strings.Contains(log.String(), "resource limit exceeded") {
		t.Fatalf("guard trip not logged:\n%s", log.String())
	}
	time.Sleep(10 * pollInterval)
	if updates.Load() != 1 {
		t.Fatalf("guarded update retried early: %d", updates.Load())
	}
	cancel()
	if err := awaitRun(t, done); err != nil {
		t.Fatal(err)
	}
}

func TestMemoryGuardExitsWhenTheUpdateIgnoresCancellation(t *testing.T) {
	root := restartFixture(t)
	shortTimings(t)
	var log syncBuffer
	settings := watcherSettings(&log)
	settings.memoryLimit, settings.sampleMemory = 1<<20, func() uint64 { return 8 << 20 }
	release := make(chan struct{})
	defer close(release)
	done := make(chan error, 1)
	go func() {
		done <- runWatcher(context.Background(), root, func(context.Context, func(scan.BuildEvent)) error {
			<-release
			return nil
		}, staticSnapshot, settings)
	}()
	err := awaitRun(t, done)
	if !errors.Is(err, ErrShutdownTimeout) || !strings.Contains(err.Error(), ErrResourceLimit.Error()) {
		t.Fatalf("err=%v", err)
	}
	assertStoppedAndReleased(t, root)
}

func TestMemoryLimitFromEnv(t *testing.T) {
	for _, item := range []struct {
		value   string
		want    uint64
		invalid bool
	}{
		{value: "", want: 4096},
		{value: "512", want: 512},
		{value: " 2048 ", want: 2048},
		{value: "0", want: 0},
		{value: "-1", invalid: true},
		{value: "abc", invalid: true},
		{value: "1.5", invalid: true},
		{value: "99999999999", invalid: true},
	} {
		t.Run(item.value, func(t *testing.T) {
			t.Setenv(MemoryLimitEnv, item.value)
			got, err := MemoryLimitFromEnv()
			if item.invalid {
				if err == nil || !strings.Contains(err.Error(), MemoryLimitEnv) {
					t.Fatalf("accepted %q: %d %v", item.value, got, err)
				}
				return
			}
			if err != nil || got != item.want {
				t.Fatalf("got %d %v, want %d", got, err, item.want)
			}
		})
	}
}
