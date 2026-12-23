package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/gorecodecom/goregraph/internal/config"
	"github.com/gorecodecom/goregraph/internal/scan"
	"github.com/gorecodecom/goregraph/internal/watch"
)

func printWatchHelp(out io.Writer) {
	fmt.Fprint(out, `Usage: goregraph watch <start|restart|stop|status|autostart|run> [path] [options]

Quick start from the project directory:
  goregraph watch start .       Start watching this project in the background
  goregraph watch restart .     Restart with the installed version; preserve autostart
  goregraph watch status .      Check whether it is running and updating
  goregraph dashboard open .   Open the dashboard; reload it after changes

"." means the current directory. From elsewhere, pass the project path instead.
The first interactive start asks about automatic startup at future logins;
press Enter for no. For scripts, choose explicitly with --autostart on|off.

To stop watching now, run "goregraph watch stop .". If Autostart is on,
also run "goregraph watch autostart off ." to prevent future login startup.
Supervised watchers adopt new binaries automatically after their current update.
Legacy watchers need one "goregraph watch restart ." to enable supervision.
Set GOREGRAPH_WATCH_MEMORY_LIMIT_MB (default 4096, 0 disables) to bound the
memory of an update; an update over the limit is cancelled and retried later.
On a stop signal the watcher waits up to 10 seconds for a running update, then
exits non-zero if it does not stop. Events are logged to watch.log.

Recognized workspace roots are selected automatically. For a workspace that
is not recognized, use "goregraph watch start <workspace-path> --workspace".
Stop a running watcher before changing its project/workspace mode.
The watcher updates the agent index and dashboard after file changes.
Static analysis runs no tests or application code. Separately approved SCIP
indexers can run project scripts, change files and download dependencies.
Run "goregraph setup ." in a project to check tools and SCIP status.
Installation never enables a watcher or starts a stopped watcher.

All commands:
  start [path] [--workspace] [--autostart on|off]  Start in the background
  restart [path] [--workspace]                   Restart, preserving autostart
  stop [path]                                    Stop the running watcher
  status [path]                                  Show live and login status
  autostart on|off [path] [--workspace]          Change login startup
  run [path] [--workspace]                       Run in the foreground
`)
}

func runWatch(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || isHelp(args[0]) {
		printWatchHelp(stdout)
		return 0
	}
	action := args[0]
	if action != "start" && action != "restart" && action != "stop" && action != "status" && action != "autostart" && action != "run" && action != "supervise" {
		fmt.Fprintf(stderr, "error: unknown watch command %q\n", action)
		return 2
	}
	path := "."
	workspace := false
	workspaceFlag := false
	autoChoice := ""
	positionals := []string{}
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--help", "-h", "help":
			printWatchHelp(stdout)
			return 0
		case "--workspace":
			workspace = true
			workspaceFlag = true
		case "--autostart":
			i++
			if i >= len(args) || (args[i] != "on" && args[i] != "off") {
				fmt.Fprintln(stderr, "error: --autostart requires on or off")
				return 2
			}
			autoChoice = args[i]
		default:
			if strings.HasPrefix(args[i], "-") {
				fmt.Fprintf(stderr, "error: unknown watch option %q\n", args[i])
				return 2
			}
			positionals = append(positionals, args[i])
		}
	}
	if action == "autostart" {
		if len(positionals) == 0 || (positionals[0] != "on" && positionals[0] != "off") {
			fmt.Fprintln(stderr, "error: usage: goregraph watch autostart on|off [path]")
			return 2
		}
		autoChoice = positionals[0]
		positionals = positionals[1:]
	} else if action != "start" && autoChoice != "" {
		fmt.Fprintln(stderr, "error: --autostart is supported only by watch start")
		return 2
	}
	if len(positionals) > 1 {
		fmt.Fprintln(stderr, "error: watch accepts only one root path")
		return 2
	}
	if len(positionals) == 1 {
		path = positionals[0]
	}
	root, err := watch.Resolve(path, workspace)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	detectWorkspace := action == "start" || action == "restart"
	if action == "autostart" && autoChoice == "on" {
		registered, err := watch.HasSetting(root)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
		detectWorkspace = !registered
	}
	if detectWorkspace && !workspaceFlag {
		preferred, err := watch.PreferredWorkspace(root)
		if err != nil {
			fmt.Fprintf(stderr, "error: detecting watcher mode: %v\n", err)
			return 1
		}
		if preferred {
			workspace, workspaceFlag, root.Workspace = true, true, true
		}
	}
	if action == "start" || action == "restart" || action == "run" || action == "supervise" || action == "autostart" {
		registered, err := watch.HasSetting(root)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
		if registered {
			status, err := watch.GetStatus(root)
			if err != nil {
				fmt.Fprintf(stderr, "error: %v\n", err)
				return 1
			}
			if !workspaceFlag {
				workspace = status.Workspace
				root.Workspace = workspace
			} else if status.Workspace != workspace {
				if action != "start" {
					fmt.Fprintln(stderr, "error: this root is already configured with a different project/workspace mode")
					return 2
				}
				if status.Running || status.Supervised {
					fmt.Fprintf(stderr, "error: watcher is running in %s mode; run goregraph watch stop %s, then start it again with --workspace\n", watchMode(status.Workspace), root.Path)
					return 2
				}
				executable, err := watch.ExecutablePath()
				if err == nil {
					err = watch.ChangeMode(root, executable)
				}
				if err != nil {
					fmt.Fprintf(stderr, "error: changing watcher mode: %v\n", err)
					return 1
				}
			}
		}
	}
	switch action {
	case "status":
		status, err := watch.GetStatus(root)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
		if !status.Running && !workspaceFlag {
			coveringRoot, coveringStatus, covered, err := coveringWorkspaceWatcher(root)
			if err != nil {
				fmt.Fprintf(stdout, "Coverage warning: %v\n", err)
			} else if covered {
				fmt.Fprintf(stdout, "Requested root: %s\nDirect watcher running: false\nCoverage: indexed project in active workspace watcher\n", root.Path)
				if status.LastError != "" {
					fmt.Fprintf(stdout, "Direct watcher error: %s\n", status.LastError)
				}
				if output, err := watchOutputPath(root.Path, false); err == nil {
					fmt.Fprintf(stdout, "Project output: %s\n", output)
				} else {
					fmt.Fprintf(stdout, "Project output error: %v\n", err)
				}
				root, status = coveringRoot, coveringStatus
			}
		}
		fmt.Fprintf(stdout, "Root: %s\nMode: %s\nRunning: %t\nAutostart: %t\n", root.Path, watchMode(status.Workspace), status.Running, status.Autostart)
		fmt.Fprintf(stdout, "Supervised: %t\n", status.Supervised)
		if status.Supervised {
			fmt.Fprintf(stdout, "Supervisor PID: %d\n", status.SupervisorPID)
			if !status.Running {
				fmt.Fprintln(stdout, "Recovery: supervisor is waiting for or restarting the watcher; see Last error")
			}
		}
		if status.Running {
			fmt.Fprintf(stdout, "Watcher PID: %d\n", status.PID)
			if status.Version == "" {
				fmt.Fprintln(stdout, "Watcher version: unknown (legacy process; one restart is required)")
			} else {
				fmt.Fprintf(stdout, "Watcher version: %s\nWatcher commit: %s\n", status.Version, status.Commit)
			}
		}
		if output, err := watchOutputPath(root.Path, status.Workspace); err == nil {
			fmt.Fprintf(stdout, "Target output: %s\n", output)
			printWatchOutputStatus(stdout, output)
		} else {
			fmt.Fprintf(stdout, "Output error: %v\n", err)
		}
		if preferred, err := watch.PreferredWorkspace(root); err == nil && preferred && !status.Workspace {
			fmt.Fprintf(stdout, "Warning: this root is a workspace; this project watcher does not update its dashboard at %s. Stop it and start again with --workspace.\n", filepath.Join(root.Path, ".goregraph-workspace"))
		}
		if status.Method != "" {
			fmt.Fprintf(stdout, "Start mechanism: %s\n", status.Method)
		}
		if status.AutostartError != "" {
			fmt.Fprintf(stdout, "Autostart error: %s\n", status.AutostartError)
		}
		printWatchActivity(stdout, status)
		if status.LastError != "" {
			fmt.Fprintf(stdout, "Last error: %s\n", status.LastError)
		}
		return 0
	case "stop":
		stopped, err := watch.RequestStop(root)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
		if !stopped {
			fmt.Fprintln(stdout, "Watcher is not running.")
			return 0
		}
		fmt.Fprintln(stdout, "Stop requested. The current update may finish first.")
		return 0
	case "autostart":
		executable, err := watch.ExecutablePath()
		if err == nil {
			err = watch.SetAutostart(root, autoChoice == "on", executable)
		}
		if err != nil {
			fmt.Fprintf(stderr, "error: autostart: %v\n", err)
			return 1
		}
		if autoChoice == "on" {
			status, err := watch.GetStatus(root)
			if err == nil && !status.Running && !status.Supervised {
				err = watch.Start(root)
			}
			if err != nil {
				fmt.Fprintf(stderr, "error: autostart enabled, but watcher startup failed: %v\n", err)
				return 1
			}
		}
		fmt.Fprintf(stdout, "Autostart: %s\n", autoChoice)
		return 0
	case "restart":
		fmt.Fprintln(stdout, "Restarting watcher. The current update may finish first; autostart will be preserved.")
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		ctx, timeout := context.WithTimeout(ctx, time.Minute)
		defer timeout()
		if err := watch.Restart(ctx, root); err != nil {
			fmt.Fprintf(stderr, "error: restarting watcher: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Watcher restarted for %s (%s mode). Autostart setting preserved.\n", root.Path, watchMode(workspace))
		return 0
	case "start":
		registered, err := watch.HasSetting(root)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
		if !registered && autoChoice == "" {
			autoChoice = "off"
			if info, err := os.Stdin.Stat(); err == nil && info.Mode()&os.ModeCharDevice != 0 {
				fmt.Fprint(stdout, "Start this watcher automatically at future logins? [y/N] ")
				reply, _ := bufio.NewReader(os.Stdin).ReadString('\n')
				if strings.EqualFold(strings.TrimSpace(reply), "y") || strings.EqualFold(strings.TrimSpace(reply), "yes") {
					autoChoice = "on"
				}
			}
		}
		if err := watch.Start(root); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
		if autoChoice != "" {
			executable, err := watch.ExecutablePath()
			if err == nil {
				err = watch.SetAutostart(root, autoChoice == "on", executable)
			}
			if err != nil {
				fmt.Fprintf(stderr, "error: watcher started, but autostart setup failed: %v\n", err)
				return 1
			}
		}
		fmt.Fprintf(stdout, "Watcher started for %s (%s mode).\n", root.Path, watchMode(workspace))
		return 0
	case "supervise":
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		err := watch.Supervise(ctx, root)
		if errors.Is(err, watch.ErrSupervisorUpgrade) {
			err = watch.ReloadSupervisor(root)
		}
		if err != nil {
			fmt.Fprintf(stderr, "error: watcher supervisor: %v\n", err)
			return 1
		}
		return 0
	case "run":
		memoryLimit, err := watch.MemoryLimitFromEnv()
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		update := func(updateCtx context.Context, report func(scan.BuildEvent)) error {
			execution := buildExecution{ctx: updateCtx, options: scan.DefaultBuildOptions(), watcher: true}
			execution.options.Observer = report
			if !workspace {
				needed, err := scan.ProjectUpdateNeeded(updateCtx, root.Path, scan.BuildTargetAll, execution.options)
				if err != nil {
					return err
				}
				if !needed {
					return nil
				}
			}
			var diagnostic bytes.Buffer
			var code int
			if workspace {
				code = runWorkspaceUpdate([]string{root.Path, "--workspace", root.Path, "--no-update-gitignore"}, io.Discard, &diagnostic, execution)
			} else {
				code = runScan([]string{root.Path, "--target", "all", "--no-update-gitignore", "--no-workspace"}, io.Discard, &diagnostic, true, true, execution)
			}
			if code != 0 {
				message := strings.TrimSpace(diagnostic.String())
				if len(message) > 4096 {
					message = message[:4096]
				}
				return fmt.Errorf("update failed with exit code %d: %s", code, message)
			}
			return nil
		}
		if err := watch.RunContext(ctx, root, update, watch.Options{Log: stderr, MemoryLimitMB: memoryLimit}); err != nil {
			fmt.Fprintf(stderr, "error: watcher: %v\n", err)
			return 1
		}
		return 0
	}
	return 2
}

func watchMode(workspace bool) string {
	if workspace {
		return "workspace"
	}
	return "project"
}

func watchOutputPath(path string, workspace bool) (string, error) {
	if workspace {
		return filepath.Join(path, ".goregraph-workspace"), nil
	}
	cfg, err := config.Load(path)
	if err != nil {
		return "", err
	}
	return filepath.Join(path, cfg.OutputDir), nil
}

func printWatchOutputStatus(out io.Writer, output string) {
	body, err := os.ReadFile(filepath.Join(output, "manifest.json"))
	if os.IsNotExist(err) {
		fmt.Fprintln(out, "Output: not built yet")
		return
	}
	if err != nil {
		fmt.Fprintf(out, "Output error: %v\n", err)
		return
	}
	var manifest scan.OutputManifest
	if err := json.Unmarshal(body, &manifest); err != nil {
		fmt.Fprintf(out, "Output error: invalid manifest: %v\n", err)
		return
	}
	for _, projection := range []struct {
		name   string
		status scan.ProjectionStatus
	}{
		{"Agent generated", manifest.Agent},
		{"Dashboard generated", manifest.Dashboard},
	} {
		if !projection.status.Complete || projection.status.GeneratedAt == "" {
			fmt.Fprintf(out, "%s: not built yet\n", projection.name)
			continue
		}
		generated, err := time.Parse(time.RFC3339, projection.status.GeneratedAt)
		if err != nil {
			fmt.Fprintf(out, "%s: %s\n", projection.name, projection.status.GeneratedAt)
			continue
		}
		fmt.Fprintf(out, "%s: %s\n", projection.name, generated.Local().Format("2006-01-02 15:04:05 MST"))
	}
}
