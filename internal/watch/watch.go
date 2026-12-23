// Package watch keeps GoreGraph projections current for explicitly selected roots.
package watch

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/gorecodecom/goregraph/internal/config"
	"github.com/gorecodecom/goregraph/internal/scan"
	"github.com/gorecodecom/goregraph/internal/scipauto"
	"github.com/gorecodecom/goregraph/internal/version"
)

var (
	pollInterval      = 3 * time.Second
	quietPeriod       = 2 * time.Second
	retryInterval     = 30 * time.Second
	heartbeatInterval = 2 * time.Second
	// A change must stay unchanged for as long as the last update attempt
	// took, bounded by quietPeriod and maxSettleWindow, so a build is not
	// started again and again while files are still being rewritten.
	maxSettleWindow = 2 * time.Minute
	// Every consecutive failed update doubles the settle window and the retry
	// interval up to maxBackoff.
	maxBackoff = 15 * time.Minute
	// maxPendingAge forces an update attempt when changes have kept arriving
	// for this long without the settle window ever elapsing.
	maxPendingAge = 30 * time.Minute
	// A file check of duration d defers the next one by checkDutyFactor*d,
	// bounded by pollInterval and maxCheckInterval, so checks use at most
	// 1/(checkDutyFactor+1) of wall time. The maximum stays well below the
	// one-minute staleness warning of watch status.
	checkDutyFactor  = 9
	maxCheckInterval = 30 * time.Second
)

// idleCheckInterval spaces safety checks while native file events wake the
// watcher. Keep it below the file-check staleness threshold, including ticker jitter.
const idleCheckInterval = 45 * time.Second

// startFileEvents opens the native event stream; tests replace it.
var startFileEvents = watchFileEvents

const heartbeatLimit = 10 * time.Second

// updateGCPercent is the tighter garbage collection target while an update
// runs; it trades CPU for a lower peak heap.
const updateGCPercent = 50

// settleBackoffLimitDoublings bounds the failure factor of the settle window to
// 4, so a new change after a long failure streak is not delayed by the full
// retry backoff.
const settleBackoffLimitDoublings = 2

var freeOSMemory = debug.FreeOSMemory

// settleWindow is how long a changed fingerprint must stay unchanged before
// an update starts.
func settleWindow(lastAttempt time.Duration, failures int) time.Duration {
	base := min(max(lastAttempt, quietPeriod), maxSettleWindow)
	return backoff(base, min(failures, settleBackoffLimitDoublings))
}

// backoff doubles base once per consecutive failure, capped at maxBackoff.
func backoff(base time.Duration, failures int) time.Duration {
	for ; failures > 0 && base < maxBackoff; failures-- {
		base *= 2
	}
	return min(base, maxBackoff)
}

// tightenGC lowers the GC target for one update unless GOGC was set
// explicitly, and returns the function restoring the previous target.
func tightenGC() func() {
	if os.Getenv("GOGC") != "" {
		return func() {}
	}
	previous := debug.SetGCPercent(updateGCPercent)
	return func() { debug.SetGCPercent(previous) }
}

// Root identifies one independently watched project or workspace.
type Root struct {
	Path      string `json:"root"`
	Workspace bool   `json:"workspace"`
	ID        string `json:"-"`
}

// Status separates the live process from its future login setting.
type Status struct {
	Root           string         `json:"root"`
	Workspace      bool           `json:"workspace"`
	Running        bool           `json:"running"`
	Autostart      bool           `json:"autostart"`
	Method         string         `json:"method,omitempty"`
	AutostartError string         `json:"autostart_error,omitempty"`
	LastSuccess    time.Time      `json:"last_success,omitempty"`
	LastCheck      time.Time      `json:"last_check,omitempty"`
	CheckStarted   time.Time      `json:"check_started,omitempty"`
	UpdateStarted  time.Time      `json:"update_started,omitempty"`
	LastError      string         `json:"last_error,omitempty"`
	Supervised     bool           `json:"supervised"`
	SupervisorPID  int            `json:"supervisor_pid,omitempty"`
	PID            int            `json:"pid,omitempty"`
	Version        string         `json:"version,omitempty"`
	Commit         string         `json:"commit,omitempty"`
	Progress       *Progress      `json:"progress,omitempty"`
	LastUpdate     *UpdateSummary `json:"last_update,omitempty"`

	SettlingProjects []string `json:"settling_projects,omitempty"`
}

// UpdateSummary records observed wall time for the most recent update attempt.
type UpdateSummary struct {
	Started        time.Time                `json:"started"`
	Finished       time.Time                `json:"finished"`
	Duration       time.Duration            `json:"duration"`
	Succeeded      bool                     `json:"succeeded"`
	PhaseDurations map[string]time.Duration `json:"phase_durations"`
	// PeakMemoryBytes is the largest memory in use by the Go runtime sampled
	// during the attempt; it is not the process RSS. Zero when not recorded.
	PeakMemoryBytes uint64 `json:"peak_memory_bytes,omitempty"`
}

// Progress describes observed build work independently of process heartbeats.
type Progress struct {
	Phase             string    `json:"phase"`
	Project           string    `json:"project,omitempty"`
	File              string    `json:"file,omitempty"`
	Outcome           string    `json:"outcome,omitempty"`
	Completed         int       `json:"completed"`
	Total             int       `json:"total,omitempty"`
	ProjectsCompleted int       `json:"projects_completed"`
	ProjectsTotal     int       `json:"projects_total,omitempty"`
	LastProgress      time.Time `json:"last_progress"`
	PhaseStarted      time.Time `json:"phase_started,omitempty"`
}

type setting struct {
	Root       string `json:"root"`
	Workspace  bool   `json:"workspace"`
	Autostart  bool   `json:"autostart"`
	Method     string `json:"method,omitempty"`
	SetupError string `json:"setup_error,omitempty"`
}

type runtimeState struct {
	Token         string         `json:"token"`
	PID           int            `json:"pid"`
	Stopped       bool           `json:"stopped,omitempty"`
	Heartbeat     time.Time      `json:"heartbeat"`
	LastSuccess   time.Time      `json:"last_success,omitempty"`
	LastCheck     time.Time      `json:"last_check,omitempty"`
	CheckStarted  time.Time      `json:"check_started,omitempty"`
	UpdateStarted time.Time      `json:"update_started,omitempty"`
	LastError     string         `json:"last_error,omitempty"`
	CheckError    string         `json:"file_check_error,omitempty"`
	Version       string         `json:"version,omitempty"`
	Commit        string         `json:"commit,omitempty"`
	Upgrading     bool           `json:"upgrading,omitempty"`
	Progress      *Progress      `json:"progress,omitempty"`
	LastUpdate    *UpdateSummary `json:"last_update,omitempty"`

	SettlingProjects []string `json:"settling_projects,omitempty"`
}

// Resolve canonicalizes a selected root without creating watcher state.
// Missing paths remain addressable so their old autostart can be removed.
func Resolve(path string, workspace bool) (Root, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return Root{}, err
	}
	canonical, err := filepath.EvalSymlinks(absolute)
	if err == nil {
		absolute = canonical
	} else if !errors.Is(err, os.ErrNotExist) {
		return Root{}, err
	}
	info, err := os.Stat(absolute)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Root{}, err
	}
	if err == nil && !info.IsDir() {
		return Root{}, fmt.Errorf("%s is not a directory", path)
	}
	key := absolute
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}
	sum := sha256.Sum256([]byte(key))
	return Root{Path: absolute, Workspace: workspace, ID: hex.EncodeToString(sum[:8])}, nil
}

// PreferredWorkspace reports whether the selected root is itself a recognized
// workspace. A project inside a workspace keeps its own project watch scope.
func PreferredWorkspace(root Root) (bool, error) {
	workspaceRoot, found, err := scan.WorkspaceRoot(root.Path, config.Defaults())
	if err != nil || !found {
		return false, err
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(workspaceRoot, root.Path), nil
	}
	return workspaceRoot == root.Path, nil
}

func requireExistingRoot(root Root) error {
	info, err := os.Stat(root.Path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", root.Path)
	}
	return nil
}

var userConfigDir = os.UserConfigDir

func baseDir() (string, error) {
	if custom := os.Getenv("GOREGRAPH_WATCH_HOME"); custom != "" {
		return filepath.Abs(custom)
	}
	directory, err := userConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(directory, "goregraph", "watch"), nil
}

func stateDir(root Root) (string, error) {
	base, err := baseDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, root.ID), nil
}

func statePath(root Root, name string) (string, error) {
	directory, err := stateDir(root)
	if err != nil {
		return "", err
	}
	return filepath.Join(directory, name), nil
}

func ensureStateDir(root Root) error {
	directory, err := stateDir(root)
	if err != nil {
		return err
	}
	relative, err := filepath.Rel(root.Path, directory)
	if err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return fmt.Errorf("watcher state directory must be outside the watched root")
	}
	return os.MkdirAll(directory, 0o700)
}

func readJSON(path string, value any) error {
	var body []byte
	err := retryStateIO(func() error {
		var err error
		body, err = os.ReadFile(path)
		return err
	})
	if err != nil {
		return err
	}
	return json.Unmarshal(body, value)
}

func writeJSON(path string, value any) error {
	file, err := stageJSON(filepath.Dir(path), value)
	if err != nil {
		return err
	}
	defer os.Remove(file)
	return retryStateIO(func() error { return os.Rename(file, path) })
}

// stageJSON writes value to a fresh private temp file in dir and returns its path.
func stageJSON(dir string, value any) (string, error) {
	body, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return "", err
	}
	body = append(body, '\n')
	file, err := os.CreateTemp(dir, stagedStatePrefix+"*")
	if err != nil {
		return "", err
	}
	if err := file.Chmod(0o600); err != nil {
		file.Close()
		os.Remove(file.Name())
		return "", err
	}
	if _, err := file.Write(body); err != nil {
		file.Close()
		os.Remove(file.Name())
		return "", err
	}
	if err := file.Close(); err != nil {
		os.Remove(file.Name())
		return "", err
	}
	return file.Name(), nil
}

const stagedStatePrefix = ".watch-"

var errLockChanged = errors.New("lock changed")

// stageOwnedState stages value inside the lock directory. A takeover replaces
// that directory, so a staged file can never be published into a new owner's state.
func stageOwnedState(root Root, lockName string, value any) (string, error) {
	lock, err := statePath(root, lockName)
	if err != nil {
		return "", err
	}
	// Staging advances the lock directory's mtime on every publish attempt, which
	// keeps a live owner protected by the mtime rule in acquireNamed. A guarded
	// owner's death is recognized through the guard record, not through the mtime.
	staged, err := stageJSON(lock, value)
	if errors.Is(err, os.ErrNotExist) {
		return "", errLockChanged
	}
	return staged, err
}

// commitOwnedState publishes a staged file to target if token still owns the lock.
// The rename fails when the lock directory was replaced after the ownership check.
func commitOwnedState(root Root, token, lockName, staged, target string) error {
	defer os.Remove(staged)
	if !ownsNamedLock(root, token, lockName) {
		return errLockChanged
	}
	err := retryStateIO(func() error { return os.Rename(staged, target) })
	if errors.Is(err, os.ErrNotExist) {
		return errLockChanged
	}
	return err
}

func publishOwnedState(root Root, token, lockName, target string, value any) error {
	staged, err := stageOwnedState(root, lockName, value)
	if err != nil {
		return err
	}
	return commitOwnedState(root, token, lockName, staged, target)
}

// removeLockDir deletes a lock directory together with the owner file and any
// staged state a crashed publisher left behind. Callers that hold the guard
// keep it until this returns. If the directory is replaced
// by a takeover meanwhile, it returns nil and leaves the new directory alone.
func removeLockDir(lock string) error {
	before, err := os.Stat(lock)
	if err != nil {
		return err
	}
	if err := retryStateIO(func() error { return os.Remove(filepath.Join(lock, "owner")) }); err != nil {
		return err
	}
	var last error
	for attempt := 0; attempt < 5; attempt++ {
		current, err := os.Stat(lock)
		if err != nil || !os.SameFile(before, current) {
			return nil
		}
		removeStagedState(lock)
		if last = os.Remove(lock); last == nil {
			return nil
		}
		// A publisher may stage a file between the cleanup and the removal.
		if _, err := os.Stat(filepath.Join(lock, "owner")); !errors.Is(err, os.ErrNotExist) {
			return last
		}
	}
	return last
}

func removeStagedState(lock string) {
	entries, err := os.ReadDir(lock)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), stagedStatePrefix) {
			_ = os.Remove(filepath.Join(lock, entry.Name()))
		}
	}
}

func loadSetting(root Root) (setting, error) {
	path, err := statePath(root, "setting.json")
	if err != nil {
		return setting{}, err
	}
	var value setting
	if err := readJSON(path, &value); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return setting{Root: root.Path, Workspace: root.Workspace}, nil
		}
		return setting{}, err
	}
	if value.Root != root.Path && (runtime.GOOS != "windows" || !strings.EqualFold(value.Root, root.Path)) {
		return setting{}, fmt.Errorf("watch setting belongs to another root")
	}
	return value, nil
}

// HasSetting reports whether this root has ever been configured by watch start.
func HasSetting(root Root) (bool, error) {
	path, err := statePath(root, "setting.json")
	if err != nil {
		return false, err
	}
	_, err = os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// HelpSummary returns a cheap status hint for a recognizable current root.
func HelpSummary() string {
	current, err := os.Getwd()
	if err != nil {
		return "  Current root: unknown\n  goregraph watch start <path>  |  goregraph watch status <path>\n"
	}
	var configured *Root
	var fallback *Root
	for directory := current; ; directory = filepath.Dir(directory) {
		root, resolveErr := Resolve(directory, false)
		if resolveErr == nil {
			registered, settingErr := HasSetting(root)
			if settingErr == nil && registered {
				status, statusErr := GetStatus(root)
				if statusErr == nil {
					root.Workspace = status.Workspace
					if status.Running {
						return formatHelpStatus(root, status, current)
					}
					if configured == nil {
						copy := root
						configured = &copy
					}
				}
			}
		}
		for _, name := range []string{".goregraph-workspace.yml", ".goregraph-workspace", "goregraph.yml", "go.mod", "package.json", "pom.xml", "build.gradle", "build.gradle.kts", "goregraph-out"} {
			if _, err := os.Stat(filepath.Join(directory, name)); err == nil {
				if fallback == nil {
					candidate, err := Resolve(directory, name == ".goregraph-workspace.yml" || name == ".goregraph-workspace")
					if err == nil {
						fallback = &candidate
					}
				}
				break
			}
		}
		if filepath.Dir(directory) == directory {
			break
		}
	}
	if configured != nil {
		status, err := GetStatus(*configured)
		if err == nil {
			return formatHelpStatus(*configured, status, current)
		}
	}
	if fallback != nil {
		status, err := GetStatus(*fallback)
		if err == nil {
			return formatHelpStatus(*fallback, status, current)
		}
	}
	return "  Current root: unknown\n  goregraph watch start <path>  |  goregraph watch status <path>\n"
}

func formatHelpStatus(root Root, status Status, current string) string {
	path := "."
	if root.Path != current {
		path = "<path>"
	}
	workspace := ""
	mode := "project"
	if root.Workspace {
		workspace, mode = " --workspace", "workspace"
	}
	return fmt.Sprintf("  Current root (%s): running %t · autostart %t\n  goregraph watch start %s%s  |  goregraph watch status %s\n",
		mode, status.Running, status.Autostart, path, workspace, path)
}

// GetStatus reads only small local state files; it never scans source.
func GetStatus(root Root) (Status, error) {
	saved, err := loadSetting(root)
	if err != nil {
		return Status{}, err
	}
	status := Status{Root: root.Path, Workspace: saved.Workspace, Autostart: saved.Autostart, Method: saved.Method, AutostartError: saved.SetupError}
	supervisor, supervised, err := liveSupervisor(root)
	if err != nil {
		return Status{}, err
	}
	status.Supervised, status.SupervisorPID = supervised, supervisor.PID
	if supervised {
		status.LastError = supervisor.LastError
	}
	path, err := statePath(root, "runtime.json")
	if err != nil {
		return Status{}, err
	}
	var live runtimeState
	if err := readJSON(path, &live); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return status, nil
		}
		return Status{}, err
	}
	status.Running = !live.Stopped && live.Token != "" && ownsLock(root, live.Token) && time.Since(live.Heartbeat) >= 0 && time.Since(live.Heartbeat) < heartbeatLimit
	status.LastSuccess = live.LastSuccess
	status.LastUpdate = live.LastUpdate
	status.LastCheck = live.LastCheck
	if status.Running {
		status.CheckStarted = live.CheckStarted
		status.UpdateStarted = live.UpdateStarted
		if !live.UpdateStarted.IsZero() {
			status.Progress = live.Progress
		}
	}
	status.LastError = live.LastError
	status.SettlingProjects = live.SettlingProjects
	if live.CheckError != "" {
		if status.LastError != "" {
			status.LastError += "; "
		}
		status.LastError += live.CheckError
	}
	if supervised && supervisor.LastError != "" {
		status.LastError = supervisor.LastError
	}
	status.PID, status.Version, status.Commit = live.PID, live.Version, live.Commit
	if !status.Running && !live.Stopped && live.Token != "" && status.LastError == "" {
		status.LastError = "watcher process is not active (stale heartbeat or lock)"
	}
	return status, nil
}

// ChangeMode reconfigures a stopped watcher while preserving its login choice.
func ChangeMode(root Root, executable string) error {
	status, err := GetStatus(root)
	if err != nil {
		return err
	}
	if status.Running || status.Supervised {
		return fmt.Errorf("stop the watcher before changing its mode")
	}
	if status.Workspace == root.Workspace {
		return nil
	}
	if err := SetAutostart(root, status.Autostart, executable); err != nil {
		return err
	}
	runtimePath, err := statePath(root, "runtime.json")
	if err != nil {
		return err
	}
	if err := os.Remove(runtimePath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// RequestStop asks the live watcher to shut down after its current update.
func RequestStop(root Root) (bool, error) {
	supervisor, supervised, err := liveSupervisor(root)
	if err != nil {
		return false, err
	}
	if supervised {
		path, err := statePath(root, "supervisor.stop.request")
		if err != nil {
			return false, err
		}
		if err := writeJSON(path, map[string]string{"token": supervisor.Token}); err != nil {
			return false, err
		}
	}
	requested, err := requestWorkerStop(root)
	return requested || supervised, err
}

func requestWorkerStop(root Root) (bool, error) {
	status, err := GetStatus(root)
	if err != nil || !status.Running {
		return false, err
	}
	path, err := statePath(root, "runtime.json")
	if err != nil {
		return false, err
	}
	var live runtimeState
	if err := readJSON(path, &live); err != nil {
		return false, err
	}
	stopPath, err := statePath(root, "stop.request")
	if err != nil {
		return false, err
	}
	return true, writeJSON(stopPath, struct {
		Token string `json:"token"`
	}{live.Token})
}

// SetAutostart changes only this user's explicitly selected login entry.
func SetAutostart(root Root, enabled bool, executable string) error {
	if enabled {
		if err := requireExistingRoot(root); err != nil {
			return err
		}
	}
	if err := ensureStateDir(root); err != nil {
		return err
	}
	saved, err := loadSetting(root)
	if err != nil {
		return err
	}
	if enabled {
		method, err := enableAutostart(root, executable)
		if err != nil {
			saved.SetupError = err.Error()
			path, pathErr := statePath(root, "setting.json")
			if pathErr == nil {
				_ = writeJSON(path, saved)
			}
			return err
		}
		saved.Autostart, saved.Method, saved.Workspace = true, method, root.Workspace
	} else {
		if err := disableAutostart(root, saved.Method); err != nil {
			saved.SetupError = err.Error()
			path, pathErr := statePath(root, "setting.json")
			if pathErr == nil {
				_ = writeJSON(path, saved)
			}
			return err
		}
		saved.Autostart, saved.Method = false, ""
	}
	saved.Workspace = root.Workspace
	saved.SetupError = ""
	path, err := statePath(root, "setting.json")
	if err != nil {
		return err
	}
	return writeJSON(path, saved)
}

// Run owns one watcher process and updates only after selected inputs change.
func Run(ctx context.Context, root Root, update func() error) error {
	return RunWithProgress(ctx, root, func(func(scan.BuildEvent)) error { return update() })
}

// RunWithProgress publishes observed update progress without advancing it on
// heartbeats or exposing a previous attempt as current work.
func RunWithProgress(ctx context.Context, root Root, update func(func(scan.BuildEvent)) error) error {
	return runWithProgress(ctx, root, update, newFingerprinter().snapshot)
}

// RunContext is RunWithProgress for updates that honor cancellation. The
// update context ends on shutdown and when the memory guard trips; an update
// that ignores it for the shutdown grace period makes RunContext fail with
// ErrShutdownTimeout so the process can exit.
func RunContext(ctx context.Context, root Root, update func(context.Context, func(scan.BuildEvent)) error, options Options) error {
	fingerprints := newFingerprinter()
	if root.Workspace {
		fingerprints.settler = &workspaceSettler{}
	}
	return runWatcherWithSettler(ctx, root, update, fingerprints.snapshot, newRunSettings(options), fingerprints.settler)
}

func runWithProgress(ctx context.Context, root Root, update func(func(scan.BuildEvent)) error, snapshot func(context.Context, Root) (string, error)) error {
	contextual := func(_ context.Context, report func(scan.BuildEvent)) error { return update(report) }
	return runWatcher(ctx, root, contextual, snapshot, runSettings{sampleMemory: processMemory})
}

func runWatcher(ctx context.Context, root Root, update func(context.Context, func(scan.BuildEvent)) error, snapshot func(context.Context, Root) (string, error), settings runSettings) error {
	return runWatcherWithSettler(ctx, root, update, snapshot, settings, nil)
}

func runWatcherWithSettler(ctx context.Context, root Root, update func(context.Context, func(scan.BuildEvent)) error, snapshot func(context.Context, Root) (string, error), settings runSettings, settler *workspaceSettler) error {
	if err := requireExistingRoot(root); err != nil {
		return err
	}
	if err := ensureStateDir(root); err != nil {
		return err
	}
	release, token, err := acquire(root)
	if err != nil {
		return err
	}
	defer release()
	runtimePath, err := statePath(root, "runtime.json")
	if err != nil {
		return err
	}
	live := runtimeState{Token: token, PID: os.Getpid(), Heartbeat: time.Now(), Version: version.Version, Commit: version.Commit}
	var mutex sync.Mutex
	publish := func() error {
		mutex.Lock()
		defer mutex.Unlock()
		live.Heartbeat = time.Now()
		err := publishOwnedState(root, token, "run.lock", runtimePath, live)
		if errors.Is(err, errLockChanged) {
			return fmt.Errorf("watcher %w", err)
		}
		if err != nil {
			return fmt.Errorf("publish watcher state: %w", err)
		}
		return nil
	}
	if err := publish(); err != nil {
		return err
	}
	mode := "project"
	if root.Workspace {
		mode = "workspace"
	}
	limit := "disabled"
	if settings.memoryLimit > 0 {
		limit = fmt.Sprintf("%d", settings.memoryLimit>>20)
	}
	settings.log.printf("watcher started root=%q mode=%s pid=%d version=%s memory_limit_mb=%s", root.Path, mode, os.Getpid(), version.Version, limit)
	var shutdownLogged bool
	requestShutdown := func(cause string) {
		if !shutdownLogged {
			shutdownLogged = true
			settings.log.printf("shutdown requested cause=%s", cause)
		}
	}
	stopHeartbeat := make(chan struct{})
	doneHeartbeat := make(chan struct{})
	go func() {
		defer close(doneHeartbeat)
		ticker := time.NewTicker(heartbeatInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stopHeartbeat:
				return
			case <-ticker.C:
				_ = publish()
			}
		}
	}()
	defer func() {
		close(stopHeartbeat)
		<-doneHeartbeat
		mutex.Lock()
		live.Stopped = true
		live.CheckStarted = time.Time{}
		live.UpdateStarted = time.Time{}
		live.Progress = nil
		mutex.Unlock()
		_ = publish()
		settings.log.printf("shutdown completed")
	}()

	var retryAt time.Time
	var failing, resourceLimited bool
	var failures int
	var lastAttempt time.Duration
	var failureLogged string
	scipWorker := scipauto.Start(ctx, root.Path, func(project string) bool {
		if !root.Workspace {
			return coveragePathsEqual(root.Path, project)
		}
		covered, err := workspaceRegistryIncludesProject(root.Path, project)
		return err == nil && covered
	})
	defer scipWorker.Close()
	apply := func() (bool, error) {
		if !ownsLock(root, token) {
			return false, nil
		}
		resourceLimited = false
		defer tightenGC()()
		mutex.Lock()
		started := time.Now()
		live.UpdateStarted = started
		live.Progress = nil
		mutex.Unlock()
		stopPeak := trackPeakMemory()
		_ = publish()
		var lastPublished time.Time
		phaseDurations := make(map[string]time.Duration)
		phase, phaseStarted := "planning", started
		report := func(event scan.BuildEvent) {
			mutex.Lock()
			if !live.UpdateStarted.Equal(started) || live.Stopped {
				mutex.Unlock()
				return
			}
			progress := Progress{}
			if live.Progress != nil {
				progress = *live.Progress
			}

			now := time.Now()
			if phase != event.Phase {
				phaseDurations[phase] += now.Sub(phaseStarted)
				phase, phaseStarted = event.Phase, now
			}
			progress.PhaseStarted = phaseStarted
			progress.Phase, progress.Project, progress.File = event.Phase, event.Project, event.File
			progress.Outcome, progress.Completed, progress.Total = event.Outcome, event.Completed, event.Total
			progress.LastProgress = time.Now()
			if event.Phase == "workspace-project" {
				progress.ProjectsCompleted, progress.ProjectsTotal = event.Completed, event.Total
			}
			live.Progress = &progress
			flush := progress.LastProgress.Sub(lastPublished) >= time.Second || event.Phase == "workspace-project"
			if flush {
				lastPublished = progress.LastProgress
			}
			mutex.Unlock()
			if flush {
				_ = publish()
			}
		}
		parent := ctx
		if settler != nil && len(settler.deferred) > 0 {
			parent = context.WithValue(parent, deferredWorkspaceProjectsKey{}, append([]string(nil), settler.deferred...))
		}
		updateContext, cancelUpdate := context.WithCancel(parent)
		defer cancelUpdate()
		completed := make(chan error, 1)
		go func() { completed <- update(updateContext, report) }()
		tripped := make(chan error, 1)
		stopGuard := settings.guardMemory(tripped)
		var err, fatal error
		select {
		case err = <-completed:
		case <-ctx.Done():
			requestShutdown("signal")
			cancelUpdate()
			err, fatal = awaitStopped(completed, settings.log)
		case err = <-tripped:
			settings.log.printf("resource limit exceeded: %s", oneLine(err.Error()))
			cancelUpdate()
			if _, fatal = awaitStopped(completed, settings.log); fatal != nil {
				fatal = fmt.Errorf("%w (after %v)", fatal, err)
			}
		}
		stopGuard()
		peakMemory := stopPeak()
		resourceLimited = errors.Is(err, ErrResourceLimit)
		finished := time.Now()
		if fatal == nil {
			freeOSMemory()
		}
		mutex.Lock()
		lastAttempt = finished.Sub(started)
		phaseDurations[phase] += finished.Sub(phaseStarted)
		live.LastUpdate = &UpdateSummary{Started: started, Finished: finished, Duration: finished.Sub(started), Succeeded: err == nil && ctx.Err() == nil, PhaseDurations: phaseDurations, PeakMemoryBytes: peakMemory}
		live.UpdateStarted = time.Time{}
		live.Progress = nil
		if fatal != nil {
			live.LastError = fatal.Error()
			mutex.Unlock()
			_ = publish()
			return false, fatal
		}
		if ctx.Err() != nil {
			mutex.Unlock()
			_ = publish()
			return false, nil
		}
		if err != nil {
			live.LastError = err.Error()
			delay := resourceRetryInterval
			if !resourceLimited {
				failures++
				delay = backoff(retryInterval, failures-1)
			}
			retryAt = time.Now().Add(delay)
			failing = true
			if text := oneLine(err.Error()); text != failureLogged {
				failureLogged = text
				settings.log.printf("update failed error=%q", text)
			}
		} else {
			live.LastError = ""
			live.LastSuccess = time.Now()
			scipWorker.Notify()
			retryAt = time.Time{}
			failures = 0
			if failing {
				failing, failureLogged = false, ""
				settings.log.printf("update recovered after failure")
			}
		}
		mutex.Unlock()
		_ = publish()
		return err == nil, nil
	}
	var checkLogged string
	checked := func() {
		var settling []string
		if settler != nil {
			for _, project := range settler.deferred {
				if relative, err := filepath.Rel(root.Path, project); err == nil {
					settling = append(settling, filepath.ToSlash(relative))
				}
			}
		}
		mutex.Lock()
		live.LastCheck = time.Now()
		live.CheckError = ""
		live.SettlingProjects = settling
		mutex.Unlock()
		checkLogged = ""
	}
	checkFailed := func(err error) {
		mutex.Lock()
		live.CheckError = err.Error()
		mutex.Unlock()
		_ = publish()
		if text := oneLine(err.Error()); text != checkLogged {
			checkLogged = text
			settings.log.printf("file check failed error=%q", text)
		}
	}
	check := func() (string, error) {
		if settler != nil {
			settler.window = settleWindow(lastAttempt, 0)
		}
		mutex.Lock()
		live.CheckStarted = time.Now()
		mutex.Unlock()
		_ = publish()
		value, err := fingerprintUntilStopped(ctx, root, token, snapshot)
		mutex.Lock()
		live.CheckStarted = time.Time{}
		mutex.Unlock()
		return value, err
	}
	var nextCheck time.Time
	var changes <-chan struct{}
	if root.Workspace {
		var stop func()
		changes, stop = startFileEvents(root.Path)
		if stop != nil {
			defer stop()
		}
	}
	var nextIdleCheck time.Time
	pace := func(started time.Time) {
		nextCheck = time.Time{}
		if delay := min(max(time.Duration(checkDutyFactor)*time.Since(started), pollInterval), maxCheckInterval); delay > pollInterval {
			nextCheck = time.Now().Add(delay)
		}
	}
	checkStarted := time.Now()
	previous, err := check()
	pace(checkStarted)
	if err != nil {
		if cause := shutdownCause(ctx, err); cause != "" {
			requestShutdown(cause)
			return nil
		}
		checkFailed(err)
	} else {
		checked()
		if _, err := apply(); err != nil {
			return err
		}
	}
	var pending string
	var changedAt, firstChangeAt time.Time
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			requestShutdown("signal")
			return nil
		case <-ticker.C:
			if !ownsLock(root, token) {
				requestShutdown("lock changed")
				return fmt.Errorf("watcher lock changed")
			}
			if stopRequested(root, token) {
				requestShutdown("stop request")
				return nil
			}
			if time.Now().Before(nextCheck) {
				if pending == "" && !retryAt.IsZero() && !time.Now().Before(retryAt) {
					if _, err := apply(); err != nil {
						return err
					}
				}
				continue
			}
			now := time.Now()
			if pending == "" && retryAt.IsZero() && !checkDue(now, nextIdleCheck, changes) {
				continue
			}
			checkStarted = now
			current, err := check()
			pace(checkStarted)
			if err != nil {
				nextIdleCheck = time.Time{}
				if cause := shutdownCause(ctx, err); cause != "" {
					requestShutdown(cause)
					return nil
				}
				checkFailed(err)
				continue
			}
			checked()
			if current == previous {
				// Without native events nothing would wake the watcher early, so
				// it keeps polling at the regular pace.
				nextIdleCheck = time.Time{}
				if changes != nil && (settler == nil || len(settler.deferred) == 0) {
					nextIdleCheck = time.Now().Add(idleCheckInterval)
				}
				pending, firstChangeAt = "", time.Time{}
				if !retryAt.IsZero() && !time.Now().Before(retryAt) {
					if _, err := apply(); err != nil {
						return err
					}
				}
				continue
			}
			nextIdleCheck = time.Time{}
			starved := !firstChangeAt.IsZero() && time.Since(firstChangeAt) >= maxPendingAge
			if current != pending {
				pending, changedAt = current, time.Now()
				if firstChangeAt.IsZero() {
					firstChangeAt = changedAt
				}
				if !starved && settler == nil {
					continue
				}
			}
			if settler == nil && !starved && time.Since(changedAt) < settleWindow(lastAttempt, failures) {
				continue
			}
			firstChangeAt = time.Time{}
			applied, err := apply()
			if err != nil {
				return err
			}
			if applied || resourceLimited || settler != nil {
				previous = current
			}
			pending = ""
		}
	}
}

// checkDue consumes a native change notification or requests a periodic check
// once its deadline expires. A nil channel leaves only the deadline.
func checkDue(now, deadline time.Time, changes <-chan struct{}) bool {
	select {
	case <-changes:
		return true
	default:
		return !now.Before(deadline)
	}
}

// shutdownCause names why a failed file check means the watcher must stop, or
// returns "" for an ordinary check failure.
func shutdownCause(ctx context.Context, err error) string {
	switch {
	case ctx.Err() != nil:
		return "signal"
	case errors.Is(err, errWatcherStopped):
		return "stop request"
	}
	return ""
}

// awaitStopped waits for a cancelled update to return. It reports
// ErrShutdownTimeout when the update ignores cancellation past the grace period.
func awaitStopped(completed <-chan error, log *eventLog) (error, error) {
	timer := time.NewTimer(shutdownGrace)
	defer timer.Stop()
	select {
	case err := <-completed:
		return err, nil
	case <-timer.C:
		log.printf("shutdown grace period of %v expired; abandoning running update", shutdownGrace)
		return nil, fmt.Errorf("%w (%v)", ErrShutdownTimeout, shutdownGrace)
	}
}

func stopRequested(root Root, token string) bool {
	return namedStopRequested(root, token, "stop.request")
}

func namedStopRequested(root Root, token, name string) bool {
	path, err := statePath(root, name)
	if err != nil {
		return false
	}
	var request struct {
		Token string `json:"token"`
	}
	if readJSON(path, &request) != nil || request.Token != token {
		return false
	}
	_ = os.Remove(path)
	return true
}

func acquire(root Root) (func(), string, error) {
	return acquireNamed(root, "run.lock", "runtime.json")
}

// takeGuard locks the guard file of lockName in the state directory. It returns
// errGuardHeld while another process owns the guard, and a nil guard when the
// filesystem cannot lock files.
func takeGuard(root Root, lockName string) (*lockGuard, error) {
	path, err := statePath(root, lockName+".guard")
	if err != nil {
		return nil, err
	}
	return acquireGuard(path)
}

// guardWait bounds how long a contender waits for a guard held by someone else
// before it may displace a stale lock without it. A takeover by the holder takes
// milliseconds, so only a holder that is alive but silent outlasts it.
var guardWait = 2 * time.Second

// errGuardBusy tells acquireNamed to retry for the guard instead of displacing
// a stale lock while a guard holder may be taking it over.
var errGuardBusy = errors.New("lock guard busy")

// acquireNamed claims lockName for a new owner. The lock directory protocol is
// what older versions rely on and stays authoritative: an owner file inside the
// directory, heartbeats in runtimeName, and takeover of a directory that is not
// runtimeAlive and whose mtime is older than heartbeatLimit.
//
// The guard only adds to it. Contenders that hold the guard are serialized, and
// a guarded owner leaves a record in the guard file, so a holder that finds its
// own lock directory abandoned (see lockAbandoned) takes over at once. A
// contender that finds the guard held answers a live or fresh lock immediately.
// Only when the legacy rules would let it displace the lock does it wait up to
// guardWait for the guard, so it cannot race the holder's takeover, and then
// re-evaluates while holding it. A holder that stays silent past guardWait does
// not make the lock undisplaceable: the contender then follows the directory
// rules alone and writes no record, as it does on a filesystem without file locks.
func acquireNamed(root Root, lockName, runtimeName string) (func(), string, error) {
	deadline := time.Now().Add(guardWait)
	for pause := time.Millisecond; ; pause = min(2*pause, 20*time.Millisecond) {
		guard, err := takeGuard(root, lockName)
		contended := errors.Is(err, errGuardHeld)
		if contended {
			guard, err = nil, nil
		}
		if err != nil {
			return nil, "", err
		}
		release, token, err := claimLock(root, lockName, runtimeName, guard, contended && time.Now().Before(deadline))
		if !errors.Is(err, errGuardBusy) {
			return release, token, err
		}
		time.Sleep(pause)
	}
}

// claimLock runs one acquisition attempt. It takes ownership of guard, which may
// be nil. With wait set it returns errGuardBusy instead of displacing a stale lock.
func claimLock(root Root, lockName, runtimeName string, guard *lockGuard, wait bool) (func(), string, error) {
	acquired := false
	defer func() {
		if !acquired {
			guard.release()
		}
	}()
	lock, err := statePath(root, lockName)
	if err != nil {
		return nil, "", err
	}
	if err := os.Mkdir(lock, 0o700); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return nil, "", err
		}
		if !lockAbandoned(guard, lock) {
			path, pathErr := statePath(root, runtimeName)
			if pathErr != nil {
				return nil, "", pathErr
			}
			var live runtimeState
			if err := readJSON(path, &live); err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, "", err
			}
			if runtimeAlive(root, live, lockName) {
				return nil, "", fmt.Errorf("watcher already running for %s", root.Path)
			}
			info, statErr := os.Stat(lock)
			if statErr != nil {
				return nil, "", statErr
			}
			if time.Since(info.ModTime()) < heartbeatLimit {
				return nil, "", fmt.Errorf("watcher is starting for %s", root.Path)
			}
			if wait {
				return nil, "", errGuardBusy
			}
		}
		stale := lock + ".stale-" + fmt.Sprint(time.Now().UnixNano())
		if err := os.Rename(lock, stale); err != nil {
			return nil, "", fmt.Errorf("watcher lock changed: %w", err)
		}
		_ = removeStaleLock(stale)
		if err := os.Mkdir(lock, 0o700); err != nil {
			return nil, "", fmt.Errorf("watcher already starting: %w", err)
		}
	}
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		_ = os.Remove(lock)
		return nil, "", err
	}
	token := hex.EncodeToString(random)
	if err := writeOwnerExclusive(lock, token); err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil, "", fmt.Errorf("watcher already starting: %w", err)
		}
		_ = os.Remove(lock)
		return nil, "", err
	}
	if err := guard.record(token); err != nil {
		_ = removeLockDir(lock)
		return nil, "", err
	}
	removeStaleLocks(lock)
	acquired = true
	return func() {
		defer guard.release()
		if ownsNamedLock(root, token, lockName) && removeLockDir(lock) != nil {
			// The directory is still there. Keeping the record lets the next
			// guard holder take it over at once.
			return
		}
		guard.clear()
	}, token, nil
}

// lockAbandoned reports whether the lock directory belongs to a guarded owner
// that no longer holds the guard. It requires that the caller holds the guard,
// so the recorded owner has released or lost the OS lock, and that the record
// names the directory's current owner on this host. A guard on a state
// directory shared between hosts is host-local, so a record from another host
// proves nothing. Every other case falls back to the heartbeat rules.
func lockAbandoned(guard *lockGuard, lock string) bool {
	if guard == nil {
		return false
	}
	owner, err := os.ReadFile(filepath.Join(lock, "owner"))
	if err != nil || len(owner) == 0 {
		return false
	}
	recorded, ok := guard.recorded()
	if !ok || recorded.Token != string(owner) || recorded.Host == "" {
		return false
	}
	host, err := os.Hostname()
	return err == nil && host == recorded.Host
}

// lockAbandonedNow probes lockName's guard without waiting and reports whether
// the lock directory is abandoned. A held or unsupported guard answers false.
func lockAbandonedNow(root Root, lockName string) bool {
	lock, err := statePath(root, lockName)
	if err != nil {
		return false
	}
	guard, err := takeGuard(root, lockName)
	if err != nil || guard == nil {
		return false
	}
	defer guard.release()
	return lockAbandoned(guard, lock)
}

// removeStaleLock deletes a displaced lock directory. Its former owner can
// still stage a file into it while it is being emptied, so the removal is
// retried, and transient sharing violations back off through retryStateIO.
func removeStaleLock(stale string) error {
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		if err = retryStateIO(func() error { return os.RemoveAll(stale) }); err == nil {
			return nil
		}
	}
	return err
}

// removeStaleLocks best-effort deletes displaced directories that an earlier
// takeover could not remove.
func removeStaleLocks(lock string) {
	entries, err := os.ReadDir(filepath.Dir(lock))
	if err != nil {
		return
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), filepath.Base(lock)+".stale-") {
			_ = removeStaleLock(filepath.Join(filepath.Dir(lock), entry.Name()))
		}
	}
}

// writeOwnerExclusive creates the owner file once. It never rewrites an existing
// one, and removes only a file this call created.
func writeOwnerExclusive(lock, token string) error {
	path := filepath.Join(lock, "owner")
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = file.WriteString(token)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}

func ownsLock(root Root, token string) bool {
	return ownsNamedLock(root, token, "run.lock")
}

func ownsNamedLock(root Root, token, name string) bool {
	lock, err := statePath(root, name)
	if err != nil {
		return false
	}
	owner, err := os.ReadFile(filepath.Join(lock, "owner"))
	return err == nil && string(owner) == token
}

// fingerprinter derives the change fingerprint of a root. A cache lets
// unchanged files skip reading; a zero value re-reads everything.
type fingerprinter struct {
	cache   *scan.SnapshotCache
	settler *workspaceSettler
}

func newFingerprinter() *fingerprinter { return &fingerprinter{cache: scan.NewSnapshotCache()} }

func (f *fingerprinter) snapshot(ctx context.Context, root Root) (string, error) {
	hash := sha256.New()
	roots := []string{root.Path}
	if root.Workspace {
		cfg := config.Defaults()
		cfg.WorkspaceRoot = root.Path
		plan, err := scan.WorkspaceProjectScanPlan(root.Path, cfg)
		if err != nil {
			return "", err
		}
		roots = roots[:0]
		for _, item := range plan.Items {
			roots = append(roots, item.AbsPath)
		}
		_, _ = fmt.Fprintf(hash, "projects:%v\n", roots)
		specifications, err := f.cache.WorkspaceAPISpecificationFingerprint(ctx, root.Path, roots...)
		if err != nil {
			return "", err
		}
		_, _ = fmt.Fprintf(hash, "api_specifications:%s\n", specifications)
		for _, name := range []string{".goregraph-workspace.yml", ".goregraph-dashboard.json"} {
			body, err := os.ReadFile(filepath.Join(root.Path, name))
			if err == nil {
				_, _ = hash.Write(body)
			} else if !errors.Is(err, os.ErrNotExist) {
				return "", err
			}
		}
	}
	observations := make(map[string]workspaceProjectObservation, len(roots))
	for _, path := range roots {
		cfg, err := config.Load(path)
		if err != nil {
			if f.settler != nil && scan.IsWorkspaceProjectInputConflict(path, err) {
				observations[path] = workspaceProjectObservation{changing: true}
				continue
			}
			return "", err
		}
		cfg.UpdateGitignore = false
		records, report, err := f.cache.ProjectFiles(ctx, path, cfg)
		if err != nil {
			if f.settler != nil && scan.IsWorkspaceProjectInputConflict(path, err) {
				observations[path] = workspaceProjectObservation{changing: true}
				continue
			}
			return "", err
		}
		projectHash := hash
		if f.settler != nil {
			projectHash = sha256.New()
		}
		_, _ = fmt.Fprintf(projectHash, "%s:%s:%v\n", path, report.IgnoreDigest, cfg)
		for _, record := range records {
			_, _ = fmt.Fprintf(projectHash, "%s:%s\n", record.Path, record.Hash)
		}
		if f.settler != nil {
			observations[path] = workspaceProjectObservation{fingerprint: hex.EncodeToString(projectHash.Sum(nil))}
		}
	}
	if f.settler != nil {
		stable := f.settler.observe(observations, time.Now())
		for _, path := range roots {
			_, _ = fmt.Fprintf(hash, "%s:%s\n", path, stable[path])
		}
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
