package watch

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorecodecom/goregraph/internal/scan"
)

func TestProgressReportsWorkWithoutConfusingHeartbeatsAndClearsFinishedAttempts(t *testing.T) {
	for _, failure := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "failure"}[failure], func(t *testing.T) {
			root := restartFixture(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			ready, next, reported, release := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
			finish := sync.OnceFunc(func() { close(release) })
			defer finish()
			var lateReport func(scan.BuildEvent)
			done := make(chan error, 1)
			go func() {
				done <- RunWithProgress(ctx, root, func(report func(scan.BuildEvent)) error {
					lateReport = report
					report(scan.BuildEvent{Phase: "workspace-project", Project: "services/orders", Outcome: "started", Completed: 1, Total: 3})
					close(ready)
					<-next
					report(scan.BuildEvent{Phase: "analyze", Project: "services/orders", File: "OrderService.go", Completed: 4, Total: 10})
					close(reported)
					<-release
					if failure {
						return errors.New("injected failure")
					}
					return nil
				})
			}()
			select {
			case <-ready:
			case <-time.After(5 * time.Second):
				t.Fatal("watcher did not report progress")
			}
			waitFor(t, func() bool { status, _ := GetStatus(root); return status.Progress != nil })
			first, err := GetStatus(root)
			if err != nil {
				t.Fatal(err)
			}
			runtimePath, err := statePath(root, "runtime.json")
			if err != nil {
				t.Fatal(err)
			}
			var before runtimeState
			if err := readJSON(runtimePath, &before); err != nil {
				t.Fatal(err)
			}
			waitFor(t, func() bool {
				var live runtimeState
				return readJSON(runtimePath, &live) == nil && live.Heartbeat.After(before.Heartbeat)
			})
			idle, err := GetStatus(root)
			if err != nil || !idle.Progress.LastProgress.Equal(first.Progress.LastProgress) || !idle.Progress.PhaseStarted.Equal(first.Progress.PhaseStarted) {
				t.Fatalf("heartbeat falsely advanced work progress: %+v %v", idle, err)
			}
			close(next)
			<-reported
			waitFor(t, func() bool {
				status, _ := GetStatus(root)
				return status.Progress != nil && status.Progress.File == "OrderService.go"
			})
			active, err := GetStatus(root)
			if err != nil || active.Progress.ProjectsCompleted != 1 || active.Progress.ProjectsTotal != 3 || active.Progress.Completed != 4 || !active.Progress.LastProgress.After(first.Progress.LastProgress) {
				t.Fatalf("progress lost project totals or did not advance: %+v %v", active, err)
			}
			finish()
			waitFor(t, func() bool {
				status, _ := GetStatus(root)
				return status.UpdateStarted.IsZero() && (failure && status.LastError != "" || !failure && !status.LastSuccess.IsZero())
			})
			lateReport(scan.BuildEvent{Phase: "obsolete", Project: "other-project"})
			finished, err := GetStatus(root)
			if err != nil || finished.Progress != nil {
				t.Fatalf("completed or late attempt remained active: %+v %v", finished, err)
			}
			summary := finished.LastUpdate
			if summary == nil || summary.Succeeded == failure || summary.Duration <= 0 || !summary.Finished.After(summary.Started) {
				t.Fatalf("invalid update summary: %+v", summary)
			}
			var total time.Duration
			for _, duration := range summary.PhaseDurations {
				total += duration
			}
			if total != summary.Duration || summary.PhaseDurations["workspace-project"] <= 0 || summary.PhaseDurations["analyze"] <= 0 {
				t.Fatalf("observed phases do not account for the attempt: %+v", summary)
			}
			cancel()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func updateSummaryAfter(t *testing.T, root Root, update func(func(scan.BuildEvent)) error) *UpdateSummary {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- RunWithProgress(ctx, root, update) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	waitFor(t, func() bool {
		status, _ := GetStatus(root)
		return status.LastUpdate != nil
	})
	status, err := GetStatus(root)
	if err != nil {
		t.Fatal(err)
	}
	return status.LastUpdate
}

func TestUpdateSummaryCarriesPeakMemoryOfAnAllocatingUpdate(t *testing.T) {
	root := restartFixture(t)
	original := peakSampleInterval
	peakSampleInterval = 5 * time.Millisecond
	t.Cleanup(func() { peakSampleInterval = original })
	var keep []byte
	summary := updateSummaryAfter(t, root, func(func(scan.BuildEvent)) error {
		keep = make([]byte, 32<<20)
		for i := range keep {
			keep[i] = 1
		}
		time.Sleep(20 * time.Millisecond)
		return nil
	})
	if summary.PeakMemoryBytes < uint64(len(keep)) {
		t.Fatalf("peak %d MiB is below the live allocation", summary.PeakMemoryBytes>>20)
	}
}

func TestPeakMemoryIsMeasuredPerUpdate(t *testing.T) {
	original, originalInterval := memoryInUse, peakSampleInterval
	peakSampleInterval = 2 * time.Millisecond
	t.Cleanup(func() { memoryInUse, peakSampleInterval = original, originalInterval })
	var level atomic.Uint64
	memoryInUse = level.Load
	level.Store(1 << 30)
	stop := trackPeakMemory()
	time.Sleep(10 * time.Millisecond)
	level.Store(64 << 20)
	time.Sleep(10 * time.Millisecond)
	if peak := stop(); peak != 1<<30 {
		t.Fatalf("first peak = %d", peak)
	}
	level.Store(32 << 20)
	stop = trackPeakMemory()
	time.Sleep(10 * time.Millisecond)
	level.Store(48 << 20)
	if peak := stop(); peak != 48<<20 {
		t.Fatalf("second update reported %d MiB instead of its own peak", peak>>20)
	}
}

func TestPeakSamplerStopsWithTheUpdate(t *testing.T) {
	original, originalInterval := memoryInUse, peakSampleInterval
	peakSampleInterval = time.Millisecond
	t.Cleanup(func() { memoryInUse, peakSampleInterval = original, originalInterval })
	var calls atomic.Int64
	memoryInUse = func() uint64 { calls.Add(1); return 1 }
	stop := trackPeakMemory()
	time.Sleep(10 * time.Millisecond)
	stop()
	settled := calls.Load()
	time.Sleep(20 * time.Millisecond)
	if calls.Load() != settled {
		t.Fatal("sampler kept running after the update ended")
	}
}

func TestUpdateSummaryWithoutPeakMemoryStillDecodes(t *testing.T) {
	var summary UpdateSummary
	if err := json.Unmarshal([]byte(`{"started":"2026-01-01T00:00:00Z","finished":"2026-01-01T00:00:01Z","duration":1000000000,"succeeded":true,"phase_durations":{}}`), &summary); err != nil || summary.PeakMemoryBytes != 0 || !summary.Succeeded {
		t.Fatalf("old state file decoded as %+v %v", summary, err)
	}
	body, err := json.Marshal(UpdateSummary{})
	if err != nil || strings.Contains(string(body), "peak_memory_bytes") {
		t.Fatalf("zero peak is serialized: %s %v", body, err)
	}
	body, err = json.Marshal(UpdateSummary{PeakMemoryBytes: 5})
	if err != nil || !strings.Contains(string(body), `"peak_memory_bytes":5`) {
		t.Fatalf("peak is not serialized: %s %v", body, err)
	}
}
