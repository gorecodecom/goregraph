package watch

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorecodecom/goregraph/internal/scan"
)

func TestSettleWindowScalesWithLastUpdateAndIsCapped(t *testing.T) {
	tests := []struct {
		name     string
		last     time.Duration
		failures int
		want     time.Duration
	}{
		{"before the first update", 0, 0, 2 * time.Second},
		{"short update keeps the quiet period", 500 * time.Millisecond, 0, 2 * time.Second},
		{"long update widens the window", 30 * time.Second, 0, 30 * time.Second},
		{"window is capped", 10 * time.Minute, 0, 2 * time.Minute},
		{"one failure doubles the window", 30 * time.Second, 1, time.Minute},
		{"failure factor is limited to four", 10 * time.Second, 2, 40 * time.Second},
		{"more failures do not widen the window further", 10 * time.Second, 40, 40 * time.Second},
		{"window with factor stays within the backoff cap", 2 * time.Minute, 5, 8 * time.Minute},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := settleWindow(test.last, test.failures); got != test.want {
				t.Fatalf("settleWindow(%v, %d) = %v, want %v", test.last, test.failures, got, test.want)
			}
		})
	}
}

func TestRetryBackoffDoublesPerFailureUpToTheCap(t *testing.T) {
	// The watcher retries after backoff(retryInterval, failures-1): the first
	// retry waits the plain interval.
	want := []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 15 * time.Minute, 15 * time.Minute}
	for index, expected := range want {
		failures := index + 1
		if got := backoff(30*time.Second, failures-1); got != expected {
			t.Fatalf("retry delay after %d failures = %v, want %v", failures, got, expected)
		}
	}
}

type attemptLog struct {
	mutex sync.Mutex
	times []time.Time
}

func (l *attemptLog) record() int {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.times = append(l.times, time.Now())
	return len(l.times)
}

func (l *attemptLog) snapshot() []time.Time {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	return append([]time.Time(nil), l.times...)
}

func TestConsecutiveFailuresDoubleRetryDelayAndResetOnSuccess(t *testing.T) {
	root := restartFixture(t)
	shortTimings(t)
	previousRetry, previousMax, previousQuiet := retryInterval, maxBackoff, quietPeriod
	retryInterval, maxBackoff, quietPeriod = 100*time.Millisecond, 2*time.Second, 50*time.Millisecond
	t.Cleanup(func() { retryInterval, maxBackoff, quietPeriod = previousRetry, previousMax, previousQuiet })

	// Attempts 1-3 fail, 4 succeeds; a changed fingerprint then triggers
	// attempt 5, which fails again and is retried after a settle window.
	var attempts attemptLog
	var changed atomic.Bool
	update := func(context.Context, func(scan.BuildEvent)) error {
		switch attempts.record() {
		case 1, 2, 3, 5:
			return errors.New("transient update failure")
		}
		return nil
	}
	snapshot := func(context.Context, Root) (string, error) {
		if changed.Load() {
			return "changed", nil
		}
		return "initial", nil
	}
	var log syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- runWatcher(ctx, root, update, snapshot, watcherSettings(&log)) }()
	waitFor(t, func() bool { return len(attempts.snapshot()) == 4 })
	changed.Store(true)
	deadline := time.Now().Add(5 * time.Second)
	for len(attempts.snapshot()) < 6 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	if err := awaitRun(t, done); err != nil {
		t.Fatal(err)
	}
	times := attempts.snapshot()
	if len(times) < 6 {
		t.Fatalf("only %d attempts ran", len(times))
	}
	for i, minimum := range []time.Duration{100 * time.Millisecond, 200 * time.Millisecond, 400 * time.Millisecond} {
		if gap := times[i+1].Sub(times[i]); gap < minimum {
			t.Fatalf("retry %d started %v after the previous attempt, want at least %v", i+1, gap, minimum)
		}
	}
	// A changed fingerprint is retried after at least the settle window.
	if gap := times[5].Sub(times[4]); gap < 2*quietPeriod {
		t.Fatalf("settle window after the first failure following a success was %v, want at least %v", gap, 2*quietPeriod)
	}
}

func TestChangedFingerprintWaitsForTheLastUpdateDuration(t *testing.T) {
	root := restartFixture(t)
	shortTimings(t)
	previousQuiet := quietPeriod
	quietPeriod = 20 * time.Millisecond
	t.Cleanup(func() { quietPeriod = previousQuiet })

	const duration = 400 * time.Millisecond
	var attempts attemptLog
	var changedAt atomic.Int64
	update := func(ctx context.Context, _ func(scan.BuildEvent)) error {
		if attempts.record() == 1 {
			select {
			case <-time.After(duration):
			case <-ctx.Done():
			}
		}
		return nil
	}
	snapshot := func(context.Context, Root) (string, error) {
		if changedAt.Load() != 0 {
			return "changed", nil
		}
		return "initial", nil
	}
	var log syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- runWatcher(ctx, root, update, snapshot, watcherSettings(&log)) }()
	waitFor(t, func() bool { return len(attempts.snapshot()) == 1 })
	time.Sleep(duration)
	changeTime := time.Now()
	changedAt.Store(changeTime.UnixNano())
	deadline := time.Now().Add(5 * time.Second)
	for len(attempts.snapshot()) < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	if err := awaitRun(t, done); err != nil {
		t.Fatal(err)
	}
	times := attempts.snapshot()
	if len(times) < 2 {
		t.Fatal("no update followed the change")
	}
	if wait := times[1].Sub(changeTime); wait < duration {
		t.Fatalf("update started %v after the change, want at least the last update duration %v", wait, duration)
	}
}

func TestStopRequestIsHonoredDuringALongSettleWindow(t *testing.T) {
	root := restartFixture(t)
	shortTimings(t)
	previousQuiet := quietPeriod
	quietPeriod = time.Hour
	t.Cleanup(func() { quietPeriod = previousQuiet })

	var attempts attemptLog
	var changed atomic.Bool
	update := func(context.Context, func(scan.BuildEvent)) error {
		attempts.record()
		return nil
	}
	snapshot := func(context.Context, Root) (string, error) {
		if changed.Load() {
			return "changed", nil
		}
		return "initial", nil
	}
	var log syncBuffer
	done := make(chan error, 1)
	go func() { done <- runWatcher(context.Background(), root, update, snapshot, watcherSettings(&log)) }()
	waitFor(t, func() bool { return len(attempts.snapshot()) == 1 })
	changed.Store(true)
	time.Sleep(10 * pollInterval)
	if requested, err := RequestStop(root); err != nil || !requested {
		t.Fatalf("stop request failed: %v %v", requested, err)
	}
	started := time.Now()
	if err := awaitRun(t, done); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("stop took %v during the settle window", elapsed)
	}
	if got := len(attempts.snapshot()); got != 1 {
		t.Fatalf("update ran %d times, want only the initial one", got)
	}
	assertStoppedAndReleased(t, root)
}

func TestUpdateRunsWithTighterGCTargetAndFreesMemoryAfterwards(t *testing.T) {
	t.Setenv("GOGC", "")
	root := restartFixture(t)
	shortTimings(t)
	baseline := debug.SetGCPercent(100)
	debug.SetGCPercent(baseline)
	var freed atomic.Int32
	previousFree := freeOSMemory
	freeOSMemory = func() { freed.Add(1) }
	t.Cleanup(func() { freeOSMemory = previousFree })

	var during atomic.Int64
	var log syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- runWatcher(ctx, root, func(context.Context, func(scan.BuildEvent)) error {
			current := debug.SetGCPercent(100)
			debug.SetGCPercent(current)
			during.Store(int64(current))
			return nil
		}, staticSnapshot, watcherSettings(&log))
	}()
	waitFor(t, func() bool { return freed.Load() >= 1 })
	cancel()
	if err := awaitRun(t, done); err != nil {
		t.Fatal(err)
	}
	if during.Load() != updateGCPercent {
		t.Fatalf("GC percent during the update = %d, want %d", during.Load(), updateGCPercent)
	}
	if restored := debug.SetGCPercent(baseline); restored != baseline {
		t.Fatalf("GC percent after the update = %d, want %d", restored, baseline)
	}
}

func TestExplicitGOGCIsNotOverridden(t *testing.T) {
	t.Setenv("GOGC", "200")
	baseline := debug.SetGCPercent(100)
	debug.SetGCPercent(baseline)
	restore := tightenGC()
	current := debug.SetGCPercent(baseline)
	restore()
	if current != baseline {
		t.Fatalf("GC percent = %d with GOGC set, want it unchanged at %d", current, baseline)
	}
}

func TestContinuouslyChangingFingerprintForcesAnUpdateAfterTheCeiling(t *testing.T) {
	root := restartFixture(t)
	shortTimings(t)
	previousQuiet, previousAge := quietPeriod, maxPendingAge
	quietPeriod, maxPendingAge = 150*time.Millisecond, 600*time.Millisecond
	t.Cleanup(func() { quietPeriod, maxPendingAge = previousQuiet, previousAge })

	var attempts attemptLog
	update := func(context.Context, func(scan.BuildEvent)) error {
		attempts.record()
		return nil
	}
	var mutex sync.Mutex
	var calls int
	var firstChange time.Time
	snapshot := func(context.Context, Root) (string, error) {
		mutex.Lock()
		defer mutex.Unlock()
		calls++
		if calls == 2 {
			firstChange = time.Now()
		}
		return fmt.Sprintf("value-%d", calls), nil
	}
	var log syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- runWatcher(ctx, root, update, snapshot, watcherSettings(&log)) }()
	deadline := time.Now().Add(5 * time.Second)
	for len(attempts.snapshot()) < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	if err := awaitRun(t, done); err != nil {
		t.Fatal(err)
	}
	times := attempts.snapshot()
	if len(times) < 2 {
		t.Fatal("a continuously changing fingerprint never led to an update attempt")
	}
	mutex.Lock()
	defer mutex.Unlock()
	if wait := times[1].Sub(firstChange); wait < maxPendingAge {
		t.Fatalf("update was forced %v after the first change, want at least %v", wait, maxPendingAge)
	}
}
