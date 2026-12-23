package watch

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// leftLock writes the lock directory an owner leaves behind.
func leftLock(t *testing.T, root Root, name, token string) string {
	t.Helper()
	lock, _ := statePath(root, name)
	if err := os.Mkdir(lock, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lock, "owner"), []byte(token), 0o600); err != nil {
		t.Fatal(err)
	}
	return lock
}

// leftRecord writes the guard record of a holder that no longer runs.
func leftRecord(t *testing.T, root Root, name, token, host string) {
	t.Helper()
	path, _ := statePath(root, name+".guard")
	body, err := json.Marshal(guardRecord{Token: token, Host: host})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
}

func thisHost(t *testing.T) string {
	t.Helper()
	host, err := os.Hostname()
	if err != nil || host == "" {
		t.Skipf("no host name: %v", err)
	}
	return host
}

func liveRuntime(t *testing.T, root Root, token string, heartbeat time.Time) {
	t.Helper()
	path, _ := statePath(root, "runtime.json")
	if err := writeJSON(path, runtimeState{Token: token, PID: 1, Heartbeat: heartbeat}); err != nil {
		t.Fatal(err)
	}
}

func ageLock(t *testing.T, lock string) {
	t.Helper()
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(lock, old, old); err != nil {
		t.Fatal(err)
	}
}

func unsupportedGuard(t *testing.T) {
	t.Helper()
	original := lockFileExclusive
	lockFileExclusive = func(*os.File) error { return errGuardUnsupported }
	t.Cleanup(func() { lockFileExclusive = original })
}

func TestSecondAcquireIsRefusedAndLeavesLockUntouched(t *testing.T) {
	root := restartFixture(t)
	release, token, err := acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	lock, _ := statePath(root, "run.lock")
	if _, _, err = acquire(root); err == nil || !strings.Contains(err.Error(), "watcher is starting") {
		t.Fatalf("second acquire = %v", err)
	}
	if names := lockEntries(t, lock); !ownsNamedLock(root, token, "run.lock") || len(names) != 1 || names[0] != "owner" {
		t.Fatalf("lock directory was touched: %v", names)
	}
}

func TestHeldGuardWithFreshHeartbeatIsAlreadyRunning(t *testing.T) {
	root := restartFixture(t)
	release, token, err := acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	liveRuntime(t, root, token, time.Now())
	if _, _, err := acquire(root); err == nil || !strings.Contains(err.Error(), "watcher already running") {
		t.Fatalf("live guarded owner = %v", err)
	}
}

func TestHeldGuardOfSilentHolderIsDisplacedByLegacyRules(t *testing.T) {
	root := restartFixture(t)
	originalWait := guardWait
	guardWait = 30 * time.Millisecond
	t.Cleanup(func() { guardWait = originalWait })
	holder, err := takeGuard(root, "run.lock")
	if err != nil {
		t.Fatal(err)
	}
	defer holder.release()
	if err := holder.record("silent"); err != nil {
		t.Fatal(err)
	}
	ageLock(t, leftLock(t, root, "run.lock", "silent"))
	liveRuntime(t, root, "silent", time.Now().Add(-time.Hour))
	release, token, err := acquire(root)
	if err != nil {
		t.Fatalf("silent holder could not be displaced: %v", err)
	}
	defer release()
	if !ownsNamedLock(root, token, "run.lock") {
		t.Fatal("takeover did not install the new owner")
	}
	if recorded, ok := holder.recorded(); !ok || recorded.Token != "silent" {
		t.Fatalf("an unguarded acquire changed the guard record: %+v %t", recorded, ok)
	}
}

func TestContenderWaitsForGuardBeforeDisplacingStaleLock(t *testing.T) {
	root := restartFixture(t)
	holder, err := takeGuard(root, "run.lock")
	if err != nil {
		t.Fatal(err)
	}
	ageLock(t, leftLock(t, root, "run.lock", "stale"))
	var releasing atomic.Bool
	go func() {
		time.Sleep(50 * time.Millisecond)
		releasing.Store(true)
		holder.release()
	}()
	start := time.Now()
	release, token, err := acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if !releasing.Load() {
		t.Fatal("contender displaced the lock while the guard was held")
	}
	if time.Since(start) < 40*time.Millisecond || !ownsNamedLock(root, token, "run.lock") {
		t.Fatalf("contender did not wait for the guard: %v", time.Since(start))
	}
}

func TestAbandonedGuardedOwnerIsTakenOverWithoutWaiting(t *testing.T) {
	root := restartFixture(t)
	lock := leftLock(t, root, "run.lock", "dead")
	leftRecord(t, root, "run.lock", "dead", thisHost(t))
	// The old owner's heartbeat is still fresh, as right after a crash.
	liveRuntime(t, root, "dead", time.Now())
	release, token, err := acquire(root)
	if err != nil {
		t.Fatalf("abandoned lock blocked the takeover: %v", err)
	}
	defer release()
	if token == "dead" || !ownsNamedLock(root, token, "run.lock") {
		t.Fatalf("lock was not taken over: %v", lockEntries(t, lock))
	}
	if names := lockEntries(t, lock); len(names) != 1 {
		t.Fatalf("lock directory holds more than the owner: %v", names)
	}
}

func TestGuardRecordThatDoesNotProveAbandonmentKeepsHeartbeatRule(t *testing.T) {
	for name, prepare := range map[string]func(t *testing.T, root Root){
		"different token": func(t *testing.T, root Root) {
			leftLock(t, root, "run.lock", "owner")
			leftRecord(t, root, "run.lock", "someone-else", thisHost(t))
		},
		"another host": func(t *testing.T, root Root) {
			leftLock(t, root, "run.lock", "owner")
			leftRecord(t, root, "run.lock", "owner", thisHost(t)+"-elsewhere")
		},
		"empty host": func(t *testing.T, root Root) {
			leftLock(t, root, "run.lock", "owner")
			leftRecord(t, root, "run.lock", "owner", "")
		},
		"missing owner file": func(t *testing.T, root Root) {
			lock, _ := statePath(root, "run.lock")
			if err := os.Mkdir(lock, 0o700); err != nil {
				t.Fatal(err)
			}
			leftRecord(t, root, "run.lock", "owner", thisHost(t))
		},
		"unreadable record": func(t *testing.T, root Root) {
			leftLock(t, root, "run.lock", "owner")
			path, _ := statePath(root, "run.lock.guard")
			if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"no record": func(t *testing.T, root Root) { leftLock(t, root, "run.lock", "owner") },
	} {
		t.Run(name, func(t *testing.T) {
			root := restartFixture(t)
			prepare(t, root)
			lock, _ := statePath(root, "run.lock")
			if _, _, err := acquire(root); err == nil || !strings.Contains(err.Error(), "watcher is starting") {
				t.Fatalf("fresh lock = %v", err)
			}
			ageLock(t, lock)
			release, token, err := acquire(root)
			if err != nil {
				t.Fatalf("old lock was not taken over: %v", err)
			}
			defer release()
			if !ownsNamedLock(root, token, "run.lock") {
				t.Fatal("takeover did not install the new owner")
			}
		})
	}
}

func TestLiveOwnerWithoutGuardBlocksGuardedAcquire(t *testing.T) {
	root := restartFixture(t)
	leftLock(t, root, "run.lock", "legacy")
	liveRuntime(t, root, "legacy", time.Now())
	if _, _, err := acquire(root); err == nil || !strings.Contains(err.Error(), "watcher already running") {
		t.Fatalf("live legacy owner = %v", err)
	}
}

func TestGuardedReleaseRemovesEverythingAndFreesGuard(t *testing.T) {
	root := restartFixture(t)
	release, token, err := acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	lock, _ := statePath(root, "run.lock")
	if _, err := stageOwnedState(root, "run.lock", runtimeState{Token: token}); err != nil {
		t.Fatal(err)
	}
	if names := lockEntries(t, lock); len(names) != 2 {
		t.Fatalf("fixture lock directory = %v", names)
	}
	release()
	if _, err := os.Stat(lock); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lock directory survived release: %v", err)
	}
	guard, err := takeGuard(root, "run.lock")
	if err != nil || guard == nil {
		t.Fatalf("guard was not freed: %v", err)
	}
	if recorded, ok := guard.recorded(); ok {
		t.Fatalf("release left a guard record: %+v", recorded)
	}
	guard.release()
	again, _, err := acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	again()
}

func TestReleaseOfDisplacedOwnerKeepsReplacementAndFreesGuard(t *testing.T) {
	root := restartFixture(t)
	release, _, err := acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	lock, _ := statePath(root, "run.lock")
	takeOverLock(t, lock, "replacement")
	release()
	if !ownsNamedLock(root, "replacement", "run.lock") {
		t.Fatal("displaced owner removed the replacement lock")
	}
	guard, err := takeGuard(root, "run.lock")
	if err != nil {
		t.Fatalf("guard was not freed: %v", err)
	}
	guard.release()
}

func TestOlderVersionReleaseOfGuardedOwnerSucceeds(t *testing.T) {
	root := restartFixture(t)
	release, _, err := acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	lock, _ := statePath(root, "run.lock")
	if err := os.Remove(filepath.Join(lock, "owner")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(lock); err != nil {
		t.Fatalf("older release cannot remove a guarded owner's directory: %v", err)
	}
	release()
	again, _, err := acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	again()
}

func TestAbandonedLockEndsWorkerWaitImmediately(t *testing.T) {
	root := restartFixture(t)
	leftLock(t, root, "run.lock", "dead")
	leftRecord(t, root, "run.lock", "dead", thisHost(t))
	liveRuntime(t, root, "dead", time.Now())
	if !runLockReleased(root) {
		t.Fatal("abandoned lock was not reported as released")
	}
	select {
	case err := <-awaitExistingWorker(root, 5*time.Millisecond):
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("abandoned lock was not noticed")
	}
}

func TestLockHeldByGuardedOwnerIsNotAbandoned(t *testing.T) {
	root := restartFixture(t)
	release, token, err := acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	liveRuntime(t, root, token, time.Now())
	if runLockReleased(root) {
		release()
		t.Fatal("a lock held by its owner was reported as released")
	}
	exited := awaitExistingWorker(root, 5*time.Millisecond)
	select {
	case err := <-exited:
		release()
		t.Fatalf("a live worker was reported as gone: %v", err)
	case <-time.After(150 * time.Millisecond):
	}
	// Let the watching goroutine finish before the next test changes package state.
	release()
	select {
	case <-exited:
	case <-time.After(3 * time.Second):
		t.Fatal("released lock was not noticed")
	}
}

func TestExitedWorkerIsNotReleasedWhileAnotherHoldsRunGuard(t *testing.T) {
	root := restartFixture(t)
	leftLock(t, root, "run.lock", "worker")
	liveRuntime(t, root, "worker", time.Now())
	runtimePath, _ := statePath(root, "runtime.json")
	guard, err := takeGuard(root, "run.lock")
	if err != nil {
		t.Fatal(err)
	}
	if err := releaseExitedWorker(root, 1); err != nil {
		t.Fatal(err)
	}
	var after runtimeState
	if err := readJSON(runtimePath, &after); err != nil || after.Stopped || !ownsLock(root, "worker") {
		t.Fatalf("worker state changed under a held guard: %+v %v", after, err)
	}
	guard.release()
	if err := releaseExitedWorker(root, 1); err != nil {
		t.Fatal(err)
	}
	lock, _ := statePath(root, "run.lock")
	if _, err := os.Stat(lock); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("exited worker's lock was not released: %v", err)
	}
	if err := readJSON(runtimePath, &after); err != nil || !after.Stopped {
		t.Fatalf("exited worker was not marked stopped: %+v %v", after, err)
	}
}

func TestExitedWorkerIsReleasedWithoutGuardSupport(t *testing.T) {
	root := restartFixture(t)
	unsupportedGuard(t)
	leftLock(t, root, "run.lock", "worker")
	liveRuntime(t, root, "worker", time.Now())
	if err := releaseExitedWorker(root, 1); err != nil {
		t.Fatal(err)
	}
	lock, _ := statePath(root, "run.lock")
	if _, err := os.Stat(lock); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("exited worker's lock was not released: %v", err)
	}
}

func upgradeHandoff(t *testing.T, root Root) (string, string) {
	t.Helper()
	path, _ := statePath(root, "supervisor.json")
	handoff := runtimeState{Token: "previous", PID: 1, Heartbeat: time.Now(), Upgrading: true}
	if err := writeJSON(path, handoff); err != nil {
		t.Fatal(err)
	}
	stopPath, _ := statePath(root, "supervisor.stop.request")
	if err := writeJSON(stopPath, map[string]string{"token": "previous"}); err != nil {
		t.Fatal(err)
	}
	return path, stopPath
}

func TestUpgradeHandoffStopIsRefusedWhileSupervisorGuardIsHeld(t *testing.T) {
	root := restartFixture(t)
	path, stopPath := upgradeHandoff(t, root)
	guard, err := takeGuard(root, "supervisor.lock")
	if err != nil {
		t.Fatal(err)
	}
	err = supervise(context.Background(), root, "unused", supervisorOptions{})
	if err == nil || !strings.Contains(err.Error(), "watcher already running") {
		t.Fatalf("handoff under a held guard = %v", err)
	}
	var after runtimeState
	if err := readJSON(path, &after); err != nil || !after.Upgrading || after.Stopped {
		t.Fatalf("supervisor state was written without the guard: %+v %v", after, err)
	}
	if _, err := os.Stat(stopPath); err != nil {
		t.Fatalf("stop request was consumed: %v", err)
	}
	guard.release()
	if err := supervise(context.Background(), root, "unused", supervisorOptions{}); err != nil {
		t.Fatal(err)
	}
	var acknowledged runtimeState
	if err := readJSON(path, &acknowledged); err != nil || acknowledged.Upgrading || !acknowledged.Stopped {
		t.Fatalf("handoff stop was not acknowledged: %+v %v", acknowledged, err)
	}
}

func TestUpgradeHandoffStopIsAcknowledgedWithoutGuardSupport(t *testing.T) {
	root := restartFixture(t)
	unsupportedGuard(t)
	path, _ := upgradeHandoff(t, root)
	handled, err := acknowledgeUpgradeStop(root)
	if err != nil || !handled {
		t.Fatalf("handoff = %t %v", handled, err)
	}
	var after runtimeState
	if err := readJSON(path, &after); err != nil || after.Upgrading || !after.Stopped {
		t.Fatalf("handoff stop was not acknowledged: %+v %v", after, err)
	}
}

func TestUnsupportedGuardFallsBackToDirectoryProtocol(t *testing.T) {
	root := restartFixture(t)
	unsupportedGuard(t)
	release, token, err := acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	lock, _ := statePath(root, "run.lock")
	guardPath, _ := statePath(root, "run.lock.guard")
	if info, err := os.Stat(guardPath); err == nil && info.Size() != 0 {
		t.Fatalf("unguarded owner wrote a guard record of %d bytes", info.Size())
	}
	if _, _, err := acquire(root); err == nil || !strings.Contains(err.Error(), "watcher is starting") {
		t.Fatalf("second unguarded acquire = %v", err)
	}
	release()
	if ownsNamedLock(root, token, "run.lock") {
		t.Fatal("release left the lock in place")
	}
	if _, err := os.Stat(lock); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lock directory survived release: %v", err)
	}
}

func TestUnsupportedGuardIgnoresRecordOfAbandonedOwner(t *testing.T) {
	root := restartFixture(t)
	leftLock(t, root, "run.lock", "dead")
	leftRecord(t, root, "run.lock", "dead", thisHost(t))
	unsupportedGuard(t)
	if _, _, err := acquire(root); err == nil || !strings.Contains(err.Error(), "watcher is starting") {
		t.Fatalf("record was trusted without a guard: %v", err)
	}
}

func TestOtherGuardErrorsAreReturned(t *testing.T) {
	root := restartFixture(t)
	original := lockFileExclusive
	failure := errors.New("lock failed")
	lockFileExclusive = func(*os.File) error { return failure }
	t.Cleanup(func() { lockFileExclusive = original })
	if _, _, err := acquire(root); !errors.Is(err, failure) {
		t.Fatalf("guard error = %v", err)
	}
	lock, _ := statePath(root, "run.lock")
	if _, err := os.Stat(lock); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lock was created without the guard: %v", err)
	}
}

func TestAcquireSweepsLeftoverStaleDirectories(t *testing.T) {
	root := restartFixture(t)
	lock, _ := statePath(root, "run.lock")
	leftover := lock + ".stale-1"
	if err := os.MkdirAll(filepath.Join(leftover, "inner"), 0o700); err != nil {
		t.Fatal(err)
	}
	release, _, err := acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if _, err := os.Stat(leftover); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("leftover stale directory remains: %v", err)
	}
}

func TestConcurrentTakeoverOfStaleLockHasOneWinner(t *testing.T) {
	const rounds, contenders = 25, 8
	t.Setenv("GOREGRAPH_WATCH_HOME", t.TempDir())
	for round := 0; round < rounds; round++ {
		root, err := Resolve(t.TempDir(), false)
		if err != nil {
			t.Fatal(err)
		}
		if err := ensureStateDir(root); err != nil {
			t.Fatal(err)
		}
		ageLock(t, leftLock(t, root, "run.lock", "dead"))
		start := make(chan struct{})
		var group sync.WaitGroup
		var mutex sync.Mutex
		var releases []func()
		for i := 0; i < contenders; i++ {
			group.Add(1)
			go func() {
				defer group.Done()
				<-start
				release, _, err := acquire(root)
				if err == nil {
					mutex.Lock()
					releases = append(releases, release)
					mutex.Unlock()
				}
			}()
		}
		close(start)
		group.Wait()
		if len(releases) != 1 {
			t.Fatalf("round %d: %d contenders acquired the stale lock", round, len(releases))
		}
		releases[0]()
	}
}
