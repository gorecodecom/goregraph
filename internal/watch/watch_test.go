package watch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestWatcherUpdatesSelectedFilesAndIgnoresGeneratedOutput(t *testing.T) {
	originalConfigDir, originalPoll, originalQuiet, originalHeartbeat := userConfigDir, pollInterval, quietPeriod, heartbeatInterval
	configPath := t.TempDir()
	userConfigDir = func() (string, error) { return configPath, nil }
	pollInterval, quietPeriod, heartbeatInterval = 20*time.Millisecond, 40*time.Millisecond, 20*time.Millisecond
	t.Cleanup(func() {
		userConfigDir, pollInterval, quietPeriod, heartbeatInterval = originalConfigDir, originalPoll, originalQuiet, originalHeartbeat
	})
	unpacedChecks(t)
	rootPath := t.TempDir()
	if err := os.WriteFile(filepath.Join(rootPath, "main.go"), []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	root, err := Resolve(rootPath, false)
	if err != nil {
		t.Fatal(err)
	}
	var updates atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Run(ctx, root, func() error { updates.Add(1); return nil }) }()
	waitFor(t, func() bool {
		status, err := GetStatus(root)
		return err == nil && status.Running && updates.Load() == 1
	})

	output := filepath.Join(rootPath, "goregraph-out")
	if err := os.MkdirAll(output, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(output, "report.md"), []byte("generated"), 0o600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(140 * time.Millisecond)
	if got := updates.Load(); got != 1 {
		t.Fatalf("generated output triggered %d updates, want 1", got)
	}

	if err := os.WriteFile(filepath.Join(rootPath, "main.go"), []byte("package main\n// changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return updates.Load() == 2 })
	time.Sleep(100 * time.Millisecond)
	if got := updates.Load(); got != 2 {
		t.Fatalf("one source edit triggered %d updates, want 2", got)
	}

	requested, err := RequestStop(root)
	if err != nil || !requested {
		t.Fatalf("stop requested=%t err=%v", requested, err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("watcher did not stop")
	}
	status, err := GetStatus(root)
	if err != nil {
		t.Fatal(err)
	}
	if status.Running {
		t.Fatal("stopped watcher still reported as running")
	}
	if status.LastSuccess.IsZero() || status.LastError != "" {
		t.Fatalf("stopped watcher lost its successful update or gained an error: %+v", status)
	}
}

func TestWatcherRetriesFailedUpdateWithoutNewSourceChange(t *testing.T) {
	originalConfigDir, originalPoll, originalQuiet, originalRetry, originalHeartbeat := userConfigDir, pollInterval, quietPeriod, retryInterval, heartbeatInterval
	configPath := t.TempDir()
	userConfigDir = func() (string, error) { return configPath, nil }
	pollInterval, quietPeriod, retryInterval, heartbeatInterval = 20*time.Millisecond, 40*time.Millisecond, 120*time.Millisecond, 20*time.Millisecond
	t.Cleanup(func() {
		userConfigDir, pollInterval, quietPeriod, retryInterval, heartbeatInterval = originalConfigDir, originalPoll, originalQuiet, originalRetry, originalHeartbeat
	})
	unpacedChecks(t)
	path := t.TempDir()
	if err := os.WriteFile(filepath.Join(path, "main.go"), []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	root, err := Resolve(path, false)
	if err != nil {
		t.Fatal(err)
	}
	var attempts atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, root, func() error {
			if attempts.Add(1) == 1 {
				return errors.New("transient update failure")
			}
			return nil
		})
	}()
	waitFor(t, func() bool {
		status, err := GetStatus(root)
		return err == nil && attempts.Load() == 1 && strings.Contains(status.LastError, "transient update failure")
	})
	waitFor(t, func() bool {
		status, err := GetStatus(root)
		return err == nil && attempts.Load() == 2 && !status.LastSuccess.IsZero() && status.LastError == ""
	})
	time.Sleep(150 * time.Millisecond)
	if got := attempts.Load(); got != 2 {
		t.Fatalf("unchanged source triggered %d update attempts after success, want 2", got)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("watcher did not stop")
	}
}

func TestWatcherCancellationDuringUpdateIsNotAnError(t *testing.T) {
	original := userConfigDir
	configPath := t.TempDir()
	userConfigDir = func() (string, error) { return configPath, nil }
	t.Cleanup(func() { userConfigDir = original })
	path := t.TempDir()
	if err := os.WriteFile(filepath.Join(path, "main.go"), []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	root, err := Resolve(path, false)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, root, func() error {
			close(started)
			<-ctx.Done()
			return ctx.Err()
		})
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("initial update did not start")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("watcher did not exit")
	}
	status, err := GetStatus(root)
	if err != nil {
		t.Fatal(err)
	}
	if status.Running || status.LastError != "" {
		t.Fatalf("canceled watcher reported an update error: %+v", status)
	}
}

func TestStatusKeepsAutostartSeparateFromLiveness(t *testing.T) {
	original := userConfigDir
	configPath := t.TempDir()
	userConfigDir = func() (string, error) { return configPath, nil }
	t.Cleanup(func() { userConfigDir = original })
	root, err := Resolve(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	if err := ensureStateDir(root); err != nil {
		t.Fatal(err)
	}
	settingPath, err := statePath(root, "setting.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(settingPath, setting{Root: root.Path, Autostart: true, Method: "launchd"}); err != nil {
		t.Fatal(err)
	}
	runtimePath, err := statePath(root, "runtime.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(runtimePath, runtimeState{Token: "dead", Heartbeat: time.Now().Add(-time.Minute)}); err != nil {
		t.Fatal(err)
	}
	status, err := GetStatus(root)
	if err != nil {
		t.Fatal(err)
	}
	if status.Running || !status.Autostart {
		t.Fatalf("status = %+v, want stopped with autostart on", status)
	}
	if !strings.Contains(status.LastError, "stale") {
		t.Fatalf("missing stale process hint: %+v", status)
	}
}

func TestWatcherRejectsStateInsideWatchedRoot(t *testing.T) {
	root, err := Resolve(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOREGRAPH_WATCH_HOME", filepath.Join(root.Path, "watch-state"))
	if err := ensureStateDir(root); err == nil {
		t.Fatal("watcher state inside the source tree would trigger self-updates")
	}
}

func TestPreferredWorkspaceOnlySelectsTheWorkspaceRoot(t *testing.T) {
	workspace := t.TempDir()
	project := filepath.Join(workspace, "frontend", "app")
	if err := os.MkdirAll(project, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(workspace, "microservices", "api"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		path string
		want bool
	}{
		{workspace, true},
		{project, false},
	} {
		root, err := Resolve(test.path, false)
		if err != nil {
			t.Fatal(err)
		}
		got, err := PreferredWorkspace(root)
		if err != nil || got != test.want {
			t.Fatalf("PreferredWorkspace(%s) = %t, %v; want %t", test.path, got, err, test.want)
		}
	}
}

func TestChangeModePreservesDisabledAutostartAndClearsOldSuccess(t *testing.T) {
	t.Setenv("GOREGRAPH_WATCH_HOME", t.TempDir())
	root, err := Resolve(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	if err := ensureStateDir(root); err != nil {
		t.Fatal(err)
	}
	settingPath, err := statePath(root, "setting.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(settingPath, setting{Root: root.Path}); err != nil {
		t.Fatal(err)
	}
	runtimePath, err := statePath(root, "runtime.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(runtimePath, runtimeState{Stopped: true, LastSuccess: time.Now()}); err != nil {
		t.Fatal(err)
	}
	root.Workspace = true
	if err := ChangeMode(root, "goregraph"); err != nil {
		t.Fatal(err)
	}
	status, err := GetStatus(root)
	if err != nil {
		t.Fatal(err)
	}
	if !status.Workspace || status.Autostart || !status.LastSuccess.IsZero() {
		t.Fatalf("status after mode change = %+v", status)
	}
}

func TestStaleWatcherCannotRemoveReplacementLock(t *testing.T) {
	original := userConfigDir
	configPath := t.TempDir()
	userConfigDir = func() (string, error) { return configPath, nil }
	t.Cleanup(func() { userConfigDir = original })
	root, err := Resolve(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	if err := ensureStateDir(root); err != nil {
		t.Fatal(err)
	}
	releaseOld, oldToken, err := acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := statePath(root, "run.lock")
	if err != nil {
		t.Fatal(err)
	}
	stale := lock + ".stale"
	if err := os.Rename(lock, stale); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(lock, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lock, "owner"), []byte("replacement"), 0o600); err != nil {
		t.Fatal(err)
	}
	releaseOld()
	if ownsLock(root, oldToken) {
		t.Fatal("old watcher still owns the replacement lock")
	}
	if body, err := os.ReadFile(filepath.Join(lock, "owner")); err != nil || string(body) != "replacement" {
		t.Fatalf("replacement lock was removed: %q, %v", body, err)
	}
}

func TestWorkspaceFingerprintTracksProjectChanges(t *testing.T) {
	workspace := t.TempDir()
	orders := filepath.Join(workspace, "services", "orders")
	if err := os.MkdirAll(orders, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(orders, "go.mod"), []byte("module example.test/orders\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(orders, "main.go"), []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	root, err := Resolve(workspace, true)
	if err != nil {
		t.Fatal(err)
	}
	before, err := (&fingerprinter{}).snapshot(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(orders, "main.go"), []byte("package main\nconst value = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	after, err := (&fingerprinter{}).snapshot(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if before == after {
		t.Fatal("workspace fingerprint ignored a project edit")
	}
	users := filepath.Join(workspace, "services", "users")
	if err := os.MkdirAll(users, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(users, "go.mod"), []byte("module example.test/users\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	added, err := (&fingerprinter{}).snapshot(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if after == added {
		t.Fatal("workspace fingerprint ignored a new project")
	}
}

func TestWatcherRechecksChangesMadeDuringUpdate(t *testing.T) {
	originalConfigDir, originalPoll, originalQuiet, originalHeartbeat := userConfigDir, pollInterval, quietPeriod, heartbeatInterval
	configPath := t.TempDir()
	userConfigDir = func() (string, error) { return configPath, nil }
	pollInterval, quietPeriod, heartbeatInterval = 20*time.Millisecond, 40*time.Millisecond, 20*time.Millisecond
	t.Cleanup(func() {
		userConfigDir, pollInterval, quietPeriod, heartbeatInterval = originalConfigDir, originalPoll, originalQuiet, originalHeartbeat
	})
	unpacedChecks(t)
	path := t.TempDir()
	source := filepath.Join(path, "main.go")
	if err := os.WriteFile(source, []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	root, err := Resolve(path, false)
	if err != nil {
		t.Fatal(err)
	}
	var updates atomic.Int32
	secondStarted := make(chan struct{})
	releaseSecond := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, root, func() error {
			if updates.Add(1) == 2 {
				close(secondStarted)
				<-releaseSecond
			}
			return nil
		})
	}()
	waitFor(t, func() bool { return updates.Load() == 1 })
	if err := os.WriteFile(source, []byte("package main\nconst first = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-secondStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("second update did not start")
	}
	if err := os.WriteFile(source, []byte("package main\nconst second = 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	close(releaseSecond)
	waitFor(t, func() bool { return updates.Load() == 3 })
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("watcher did not exit")
	}
}

func TestHelpSummaryFindsRunningWorkspaceFromNestedProject(t *testing.T) {
	original := userConfigDir
	configPath := t.TempDir()
	userConfigDir = func() (string, error) { return configPath, nil }
	t.Cleanup(func() { userConfigDir = original })
	workspace := t.TempDir()
	project := filepath.Join(workspace, "services", "orders")
	if err := os.MkdirAll(project, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "go.mod"), []byte("module example.test/orders\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	root, err := Resolve(workspace, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := ensureStateDir(root); err != nil {
		t.Fatal(err)
	}
	settingPath, err := statePath(root, "setting.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(settingPath, setting{Root: root.Path, Workspace: true, Autostart: true}); err != nil {
		t.Fatal(err)
	}
	runtimePath, err := statePath(root, "runtime.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(runtimePath, runtimeState{Token: "active", Heartbeat: time.Now()}); err != nil {
		t.Fatal(err)
	}
	lockPath, err := statePath(root, "run.lock")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(lockPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lockPath, "owner"), []byte("active"), 0o600); err != nil {
		t.Fatal(err)
	}
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(project); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(previous) })
	summary := HelpSummary()
	if !strings.Contains(summary, "Current root (workspace): running true · autostart true") {
		t.Fatalf("help missed the active parent watcher: %s", summary)
	}
}

func TestMacAutostartIsUserScopedAndRemovable(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS LaunchAgent only")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	original := userConfigDir
	userConfigDir = func() (string, error) { return filepath.Join(home, "Library", "Application Support"), nil }
	t.Cleanup(func() { userConfigDir = original })
	root, err := Resolve(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	if err := SetAutostart(root, true, filepath.Join(home, "bin", "goregraph")); err != nil {
		t.Fatal(err)
	}
	status, err := GetStatus(root)
	if err != nil || !status.Autostart || status.Running || status.Method != "launchd" {
		t.Fatalf("autostart status = %+v, err=%v", status, err)
	}
	plist := filepath.Join(home, "Library", "LaunchAgents", "com.gorecode.goregraph.watch."+root.ID+".plist")
	if _, err := os.Stat(plist); err != nil {
		t.Fatalf("LaunchAgent missing: %v", err)
	}
	if err := os.Remove(root.Path); err != nil {
		t.Fatal(err)
	}
	missing, err := Resolve(root.Path, false)
	if err != nil || missing.ID != root.ID {
		t.Fatalf("deleted root is no longer addressable: %+v, %v", missing, err)
	}
	if err := SetAutostart(missing, false, filepath.Join(home, "bin", "goregraph")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(plist); !os.IsNotExist(err) {
		t.Fatalf("LaunchAgent still present: %v", err)
	}
}

func waitFor(t *testing.T, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if ready() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition was not reached")
}

// takeOverLock replaces the lock directory the way acquireNamed does for a stale lock.
func takeOverLock(t *testing.T, lock, token string) {
	t.Helper()
	stale := lock + ".stale-" + fmt.Sprint(time.Now().UnixNano())
	deadline := time.Now().Add(time.Second)
	for {
		err := os.Rename(lock, stale)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := removeStaleLock(stale); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(lock, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lock, "owner"), []byte(token), 0o600); err != nil {
		t.Fatal(err)
	}
}

func ownedStateFixture(t *testing.T) (Root, string, string, string) {
	root, release, token, lock, target := releasableStateFixture(t)
	t.Cleanup(release)
	return root, token, lock, target
}

func releasableStateFixture(t *testing.T) (Root, func(), string, string, string) {
	t.Helper()
	original := userConfigDir
	configPath := t.TempDir()
	userConfigDir = func() (string, error) { return configPath, nil }
	t.Cleanup(func() { userConfigDir = original })
	root, err := Resolve(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	if err := ensureStateDir(root); err != nil {
		t.Fatal(err)
	}
	release, token, err := acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	lock, _ := statePath(root, "run.lock")
	target, _ := statePath(root, "runtime.json")
	return root, release, token, lock, target
}

func lockEntries(t *testing.T, lock string) []string {
	t.Helper()
	entries, err := os.ReadDir(lock)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestPublishOwnedStateWritesPrivateFileAndLeavesNoTemp(t *testing.T) {
	root, token, lock, target := ownedStateFixture(t)
	if err := publishOwnedState(root, token, "run.lock", target, runtimeState{Token: token, PID: 7}); err != nil {
		t.Fatal(err)
	}
	var live runtimeState
	if err := readJSON(target, &live); err != nil || live.Token != token || live.PID != 7 {
		t.Fatalf("state was not published: %+v %v", live, err)
	}
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(target); err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("state file mode: %v %v", info, err)
		}
	}
	if names := lockEntries(t, lock); len(names) != 1 || names[0] != "owner" {
		t.Fatalf("publish left files in the lock directory: %v", names)
	}
}

func TestCommitOwnedStateRejectsReplacedLockDirectory(t *testing.T) {
	root, token, lock, target := ownedStateFixture(t)
	staged, err := stageOwnedState(root, "run.lock", runtimeState{Token: token, PID: 1})
	if err != nil {
		t.Fatal(err)
	}
	takeOverLock(t, lock, "new-owner")
	if err := writeJSON(target, runtimeState{Token: "new-owner", PID: 2}); err != nil {
		t.Fatal(err)
	}
	if err := commitOwnedState(root, token, "run.lock", staged, target); !errors.Is(err, errLockChanged) {
		t.Fatalf("commit after takeover = %v", err)
	}
	var live runtimeState
	if err := readJSON(target, &live); err != nil || live.Token != "new-owner" || live.PID != 2 {
		t.Fatalf("new owner's state was overwritten: %+v %v", live, err)
	}
}

func TestCommitOwnedStateRejectsReplacedLockDirectoryEvenWhenOwnershipCheckPasses(t *testing.T) {
	root, token, lock, target := ownedStateFixture(t)
	staged, err := stageOwnedState(root, "run.lock", runtimeState{Token: token, PID: 1})
	if err != nil {
		t.Fatal(err)
	}
	takeOverLock(t, lock, token)
	if err := writeJSON(target, runtimeState{Token: "new-owner", PID: 2}); err != nil {
		t.Fatal(err)
	}
	if err := commitOwnedState(root, token, "run.lock", staged, target); !errors.Is(err, errLockChanged) {
		t.Fatalf("rename from a replaced lock directory = %v", err)
	}
	var live runtimeState
	if err := readJSON(target, &live); err != nil || live.Token != "new-owner" {
		t.Fatalf("target was touched: %+v %v", live, err)
	}
}

func TestCommitOwnedStateRejectsChangedOwnerAndRemovesTemp(t *testing.T) {
	root, token, lock, target := ownedStateFixture(t)
	staged, err := stageOwnedState(root, "run.lock", runtimeState{Token: token, PID: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lock, "owner"), []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := commitOwnedState(root, token, "run.lock", staged, target); !errors.Is(err, errLockChanged) {
		t.Fatalf("commit with a foreign owner = %v", err)
	}
	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("target was written: %v", err)
	}
	if names := lockEntries(t, lock); len(names) != 1 || names[0] != "owner" {
		t.Fatalf("temp file left behind: %v", names)
	}
}

func TestLeftoverStagedStateDoesNotBlockReleaseOrReacquire(t *testing.T) {
	root, releaseFirst, _, lock, _ := releasableStateFixture(t)
	if err := os.RemoveAll(lock); err != nil {
		t.Fatal(err)
	}
	// The fixture owner stands in for a crashed process, so its guard must be free.
	releaseFirst()
	release, token, err := acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stageOwnedState(root, "run.lock", runtimeState{Token: token}); err != nil {
		t.Fatal(err)
	}
	release()
	if _, err := os.Stat(lock); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lock survived release with a staged file: %v", err)
	}
	releaseAgain, again, err := acquire(root)
	if err != nil || again == token {
		t.Fatalf("re-acquisition failed: %v", err)
	}
	releaseAgain()
}

func TestWriteOwnerExclusiveNeverRewritesOwner(t *testing.T) {
	lock := t.TempDir()
	if err := writeOwnerExclusive(lock, "first"); err != nil {
		t.Fatal(err)
	}
	if err := writeOwnerExclusive(lock, "second"); !errors.Is(err, os.ErrExist) {
		t.Fatalf("second owner write = %v", err)
	}
	if body, err := os.ReadFile(filepath.Join(lock, "owner")); err != nil || string(body) != "first" {
		t.Fatalf("owner was rewritten: %q %v", body, err)
	}
}

func TestAcquireWithLiveOwnerLeavesLockUntouched(t *testing.T) {
	root, token, lock, _ := ownedStateFixture(t)
	if _, _, err := acquire(root); err == nil {
		t.Fatal("second acquire succeeded")
	}
	if !ownsNamedLock(root, token, "run.lock") {
		t.Fatalf("owner changed: %v", lockEntries(t, lock))
	}
}

func TestRemoveLockDirLeavesReplacedDirectoryAlone(t *testing.T) {
	_, _, lock, _ := ownedStateFixture(t)
	stale := lock + ".moved"
	if err := os.Rename(lock, stale); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(lock, 0o700); err != nil {
		t.Fatal(err)
	}
	staged := filepath.Join(lock, stagedStatePrefix+"inflight")
	if err := os.WriteFile(staged, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := removeLockDir(lock); err == nil {
		t.Fatal("removing an ownerless replacement should report the missing owner")
	}
	if _, err := os.Stat(staged); err != nil {
		t.Fatalf("new directory's staged file was removed: %v", err)
	}
}

func TestRemoveLockDirRemovesOwnerStagedFilesAndDirectory(t *testing.T) {
	_, _, lock, _ := ownedStateFixture(t)
	if err := os.WriteFile(filepath.Join(lock, stagedStatePrefix+"a"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := removeLockDir(lock); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(lock); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lock remains: %v", err)
	}
}
