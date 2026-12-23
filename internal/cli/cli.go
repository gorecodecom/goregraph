package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"github.com/gorecodecom/goregraph/internal/agent"
	"github.com/gorecodecom/goregraph/internal/agentguide"
	"github.com/gorecodecom/goregraph/internal/config"
	"github.com/gorecodecom/goregraph/internal/dashboardeditor"
	"github.com/gorecodecom/goregraph/internal/doctor"
	"github.com/gorecodecom/goregraph/internal/gitignore"
	"github.com/gorecodecom/goregraph/internal/mcp"
	"github.com/gorecodecom/goregraph/internal/outputstore"
	"github.com/gorecodecom/goregraph/internal/query"
	"github.com/gorecodecom/goregraph/internal/scan"
	"github.com/gorecodecom/goregraph/internal/version"
	"github.com/gorecodecom/goregraph/internal/watch"
)

var (
	serveDashboardEditor   = dashboardeditor.Serve
	openDashboardEditorURL = openGeneratedPath
)

func Run(args []string, stdout, stderr io.Writer) (code int) {
	args, execution, closeExecution, err := prepareBuildExecution(args, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	defer closeExecution()
	defer func() {
		if execution.ctx.Err() != nil {
			code = 130
		}
	}()
	if len(args) == 0 {
		printHelp(stdout)
		return 0
	}
	if isHelp(args[0]) {
		if len(args) == 2 && printHelpTopic(args[1], stdout) {
			return 0
		}
		return runHelpSelector(args[1:], stdout, stderr, printHelp, printAllHelp, "goregraph help")
	}

	switch args[0] {
	case "assets":
		return runAssets(args[1:], stdout, stderr)
	case "languages":
		return runLanguages(args[1:], stdout, stderr)
	case "build":
		return runBuild(args[1:], stdout, stderr, execution)
	case "scan":
		return runScan(args[1:], stdout, stderr, false, false, execution)
	case "update":
		return runScan(args[1:], stdout, stderr, true, true, execution)
	case "report":
		return runReport(args[1:], stdout, stderr)
	case "dashboard":
		return runDashboard(args[1:], stdout, stderr)
	case "results":
		return runResults(args[1:], stdout, stderr, execution)
	case "watch", "watcher":
		return runWatch(args[1:], stdout, stderr)
	case "context":
		return runContext(args[1:], stdout, stderr)
	case "affected":
		return runAffected(args[1:], stdout, stderr)
	case "setup":
		return runSetup(args[1:], os.Stdin, stdout, stderr)
	case "team":
		return runTeam(args[1:], os.Stdin, stdout, stderr)
	case "read":
		return runSourceRead(args[1:], stdout, stderr)
	case "answer-check":
		return runAnswerCheck(args[1:], stdout, stderr)
	case "query":
		return runQuery(args[1:], stdout, stderr)
	case "explain":
		return runExplain(args[1:], stdout, stderr)
	case "doctor":
		return runDoctor(args[1:], stdout, stderr)
	case "git":
		return runGit(args[1:], stdout, stderr)
	case "workspace":
		return runWorkspace(args[1:], stdout, stderr, execution)
	case "mcp":
		return runMCP(args[1:], stdout, stderr)
	case "version":
		return runVersion(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown command: %s\n\n", args[0])
		printHelp(stderr)
		return 2
	}
}

func runVersion(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && isHelp(args[0]) {
		fmt.Fprint(stdout, "Usage: goregraph version\n\nPrints GoreGraph build metadata.\n")
		return 0
	}
	if len(args) > 0 {
		fmt.Fprint(stderr, "error: usage: goregraph version\n")
		return 2
	}
	_, _ = stdout.Write([]byte(version.Info(scan.SchemaVersion)))
	return 0
}

func runMCP(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && args[0] == "--reload-protocol" {
		fmt.Fprintln(stdout, mcp.ReloadProtocol)
		return 0
	}
	const help = `Usage: goregraph mcp [--expert-tools] [--protocol strict-v1|adaptive-v2]

Starts the read-only MCP stdio server.
Default mode exposes only task_context to prevent query cascades.
The default protocol is adaptive-v2; use --protocol strict-v1 for historical replay.
--expert-tools exposes legacy diagnostic and exploration tools.
`
	if len(args) == 1 && isHelp(args[0]) {
		fmt.Fprint(stdout, help)
		return 0
	}
	options := mcp.Options{}
	seen := map[string]bool{}
	for i := 0; i < len(args); i++ {
		if seen[args[i]] {
			fmt.Fprintln(stderr, "error: usage: goregraph mcp [--expert-tools] [--protocol strict-v1|adaptive-v2]; duplicate option", args[i])
			return 2
		}
		seen[args[i]] = true
		switch args[i] {
		case "--expert-tools":
			options.ExpertTools = true
		case "--protocol":
			i++
			if i >= len(args) {
				fmt.Fprintln(stderr, "error: --protocol requires strict-v1 or adaptive-v2")
				return 2
			}
			options.ProtocolVersion = args[i]
			if _, err := agentguide.Instruction(options.ProtocolVersion); err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 2
			}
		default:
			fmt.Fprintln(stderr, "error: usage: goregraph mcp [--expert-tools] [--protocol strict-v1|adaptive-v2]; unknown option", args[i])
			return 2
		}
	}
	if err := mcp.ServeInstalled(stdout, stderr, options); err != nil {
		fmt.Fprintf(stderr, "error: mcp failed: %v\n", err)
		return 1
	}
	return 0
}

func runDoctor(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && isHelp(args[0]) {
		fmt.Fprint(stdout, "Usage: goregraph doctor <path>\n\nChecks config and generated GoreGraph output health without scanning.\n")
		return 0
	}
	root := "."
	if len(args) > 0 {
		root = args[0]
	}
	result, err := doctor.Run(root)
	if err != nil {
		fmt.Fprintf(stderr, "error: doctor failed: %v\n", err)
		return 1
	}
	_, _ = stdout.Write([]byte(result.String()))
	if result.Failures > 0 || result.Warnings > 0 {
		return 1
	}
	return 0
}

func runWorkspace(args []string, stdout, stderr io.Writer, execution buildExecution) int {
	if len(args) > 0 && isHelp(args[0]) {
		return runHelpSelector(
			args[1:],
			stdout,
			stderr,
			printWorkspaceHelp,
			printAllWorkspaceHelp,
			"goregraph workspace help",
		)
	}
	if len(args) == 0 {
		fmt.Fprint(stderr, "error: usage: goregraph workspace <build|update|status|scan-missing|scan-all|refresh|clean|diff|dashboard|explain|path|impact|git> [path] [options]\n")
		return 2
	}
	switch args[0] {
	case "build":
		return runWorkspaceBuild(args[1:], stdout, stderr, execution)
	case "update":
		return runWorkspaceUpdate(args[1:], stdout, stderr, execution)
	case "status":
		return runWorkspaceStatus(args[1:], stdout, stderr)
	case "scan-missing":
		return runWorkspaceScanMissing(args[1:], stdout, stderr, execution)
	case "scan-all":
		return runWorkspaceScanAll(args[1:], stdout, stderr, execution)
	case "refresh":
		return runWorkspaceRefresh(args[1:], stdout, stderr, execution)
	case "clean":
		return runWorkspaceClean(args[1:], stdout, stderr)
	case "diff":
		return runWorkspaceDiff(args[1:], stdout, stderr)
	case "dashboard":
		return runWorkspaceDashboard(args[1:], stdout, stderr)
	case "explain":
		return runWorkspaceExplain(args[1:], stdout, stderr)
	case "path":
		return runWorkspacePath(args[1:], stdout, stderr)
	case "impact":
		return runWorkspaceImpact(args[1:], stdout, stderr)
	case "git":
		return runWorkspaceGit(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown workspace command: %s\n", args[0])
		return 2
	}
}

func runBuild(args []string, stdout, stderr io.Writer, execution buildExecution) int {
	if len(args) == 0 || isHelp(args[0]) {
		if len(args) > 0 {
			fmt.Fprint(stdout, `Usage: goregraph build <agent|dashboard|all> [path] [--no-update-gitignore] [--no-workspace]

Builds the shared machine index and the selected project projection.
  agent      Write bounded agent context under goregraph-out/agent/
  dashboard  Write human reports under goregraph-out/dashboard/
  all        Write both projections

Extracts source once per command; all reuses that extraction for both projections.
A single-project build does not require a workspace marker.
Build controls: --progress auto|plain|json|off, --file-timeout 5s, --project-timeout 0s.
Zero disables a time budget. Progress uses stderr; cancellation returns exit code 130.
`)
			return 0
		}
		fmt.Fprint(stderr, "error: build target is required; accepted values: agent, dashboard, all\n")
		return 2
	}
	target, err := scan.ParseBuildTarget(args[0])
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	projectArgs := append([]string(nil), args[1:]...)
	projectArgs = append(projectArgs, "--target", string(target))
	return runScan(projectArgs, stdout, stderr, false, true, execution)
}

func runWorkspaceBuild(args []string, stdout, stderr io.Writer, execution buildExecution) int {
	if len(args) == 0 || isHelp(args[0]) {
		if len(args) > 0 {
			fmt.Fprint(stdout, `Usage: goregraph workspace build <agent|dashboard|all> [path] [--dry-run] [--workspace <path>] [--no-update-gitignore]

Builds the shared workspace index and the selected projection.
Choose agent, dashboard, or all immediately after build.
Scans each discovered project once and reconciles the workspace once after the project loop.
Continues after project failures, reports all failed projects and exits non-zero.
Workspace reconciliation is skipped if any project failed. Ctrl-C stops the loop.
Use a detected grouped layout, --workspace <path>, or .goregraph-workspace.yml.
The positional [path] selects where to scan; it does not declare a workspace.
For flat layouts, run from the workspace root:
  goregraph workspace build all . --workspace . --dry-run
Remove --dry-run to scan the listed projects.
Build controls: --progress auto|plain|json|off, --file-timeout 5s, --project-timeout 0s.
`)
			return 0
		}
		fmt.Fprint(stderr, "error: workspace build target is required; accepted values: agent, dashboard, all\n")
		return 2
	}
	target, err := scan.ParseBuildTarget(args[0])
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	return runWorkspaceScanAllTarget(args[1:], stdout, stderr, target, execution)
}

func runWorkspaceUpdate(args []string, stdout, stderr io.Writer, execution buildExecution) int {
	configLoader := newProjectConfigLoader(stderr)
	root := "."
	dryRun := false
	target := scan.BuildTargetAll
	overrides := config.Defaults()
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--dry-run":
			dryRun = true
		case "--target":
			if i+1 >= len(args) {
				fmt.Fprint(stderr, "error: --target requires agent, dashboard, or all\n")
				return 2
			}
			i++
			parsed, err := scan.ParseBuildTarget(args[i])
			if err != nil {
				fmt.Fprintf(stderr, "error: %v\n", err)
				return 2
			}
			target = parsed
		case "--workspace":
			if i+1 >= len(args) {
				fmt.Fprint(stderr, "error: --workspace requires a path\n")
				return 2
			}
			i++
			overrides.WorkspaceRoot = args[i]
		case "--no-update-gitignore":
			overrides.UpdateGitignore = false
		case "--help", "-h", "help":
			printWorkspaceUpdateHelp(stdout)
			return 0
		default:
			if strings.HasPrefix(arg, "-") {
				fmt.Fprintf(stderr, "unknown option: %s\n", arg)
				return 2
			}
			root = arg
		}
	}

	loaded, err := configLoader.load(root)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	loaded.UpdateGitignore = overrides.UpdateGitignore
	loaded.Workspace = true
	loaded.WorkspaceRoot = overrides.WorkspaceRoot
	if !dryRun {
		if err := scan.RecoverOutputPublications(execution.ctx, root, loaded); err != nil {
			fmt.Fprintf(stderr, "error: recovering previous output failed: %v\n", err)
			return 1
		}
		if loaded.UpdateGitignore {
			if err := migrateWorkspaceIgnores(execution.ctx, root, loaded, stdout, configLoader.load); err != nil {
				fmt.Fprintf(stderr, "error: updating generated-output ignore rules failed: %v\n", err)
				return 1
			}
		}
	}
	var plan scan.WorkspaceUpdatePlanRecord
	if execution.watcher {
		plan, err = scan.WorkspaceWatcherUpdatePlan(execution.ctx, root, loaded, target, execution.options, watch.DeferredWorkspaceProjects(execution.ctx))
	} else {
		plan, err = scan.WorkspaceUpdatePlanWithOptions(execution.ctx, root, loaded, target, execution.options)
	}
	if err != nil {
		fmt.Fprintf(stderr, "error: workspace update failed: %v\n", err)
		if err.Error() == "no GoreGraph workspace detected" {
			fmt.Fprint(stderr, "hint: rerun with --workspace <workspace-root> or add .goregraph-workspace.yml to the workspace root\n")
		}
		return 1
	}
	printWorkspaceUpdatePlan(stdout, plan, dryRun)
	if dryRun {
		return 0
	}

	buildCount := 0
	var pending []string
	for _, item := range plan.Items {
		if item.Action == scan.WorkspaceUpdateActionBuild {
			buildCount++
		}
		if item.Action == scan.WorkspaceUpdateActionDefer {
			pending = append(pending, item.Project)
		}
	}
	updated := 0
	unstable := -1
	prepare := func(options scan.BuildOptions) error {
		updated = 0
		for i, item := range plan.Items {
			if item.Action != scan.WorkspaceUpdateActionBuild {
				continue
			}
			projectConfig, err := configLoader.load(item.AbsPath)
			if err != nil {
				if execution.watcher && scan.IsWorkspaceProjectInputConflict(item.AbsPath, err) {
					unstable = i
					return fmt.Errorf("%w while loading %s: %w", scan.ErrSourceChanged, item.Project, err)
				}
				return fmt.Errorf("loading %s failed: %w", item.Project, err)
			}
			projectConfig.UpdateGitignore = loaded.UpdateGitignore
			projectConfig.Workspace = false
			projectConfig.WorkspaceRoot = plan.WorkspaceRoot
			if projectConfig.UpdateGitignore {
				changed, err := gitignore.EnsureOutputIgnored(item.AbsPath, projectConfig.OutputDir)
				if err != nil {
					return fmt.Errorf("updating %s .gitignore failed: %w", item.Project, err)
				}
				if changed {
					fmt.Fprintf(stdout, "- Updated .gitignore: %s\n", filepath.Join(item.AbsPath, ".gitignore"))
				}
			}
			projectOptions := options
			if options.Observer != nil {
				options.Observer(scan.BuildEvent{Phase: "workspace-project", Project: item.Project, Outcome: "started", Completed: updated, Total: buildCount})
				projectOptions.Observer = func(event scan.BuildEvent) {
					event.Project = item.Project
					options.Observer(event)
				}
			}
			result, err := scan.RunBuildWithOptions(execution.ctx, item.AbsPath, projectConfig, target, projectOptions)
			if err != nil {
				if execution.watcher && errors.Is(err, scan.ErrSourceChanged) {
					unstable = i
				}
				return fmt.Errorf("building %s failed: %w", item.Project, err)
			}
			updated++
			if options.Observer != nil {
				options.Observer(scan.BuildEvent{Phase: "workspace-project", Project: item.Project, Outcome: "completed", Completed: updated, Total: buildCount})
			}
			fmt.Fprintf(stdout, "Completed [%d/%d] %s (%d files, %d skipped, %d partial)\n", updated, buildCount, item.Project, result.ScannedFiles, result.SkippedFiles, result.PartialFiles)
		}

		loaded.Workspace = true
		loaded.WorkspaceRoot = plan.WorkspaceRoot
		current := false
		if updated == 0 {
			current, err = scan.WorkspaceProjectionCurrentContext(execution.ctx, plan.WorkspaceRoot, loaded, target, options)
			if err != nil {
				return fmt.Errorf("checking workspace inputs failed: %w", err)
			}
		}
		if !current {
			if _, err := scan.ReconcileWorkspaceWithOptions(execution.ctx, plan.WorkspaceRoot, loaded, target, options); err != nil {
				return fmt.Errorf("reconciling workspace failed: %w", err)
			}
		}
		return nil
	}
	if buildCount > 0 {
		// Never reuse a partially prepared stage. Each transient failure
		// removes one project from this attempt and leaves it pending for retry.
		for buildCount > 0 {
			unstable = -1
			err = scan.WithWorkspaceUpdatePublication(execution.ctx, loaded, plan, execution.options, prepare)
			var conflict *scan.WorkspaceProjectPreparationConflict
			if execution.watcher && unstable < 0 && errors.As(err, &conflict) {
				for i, item := range plan.Items {
					if item.Project == conflict.Project && item.Action == scan.WorkspaceUpdateActionBuild {
						unstable = i
						break
					}
				}
			}
			if unstable < 0 || !errors.Is(err, scan.ErrSourceChanged) || execution.ctx.Err() != nil {
				break
			}
			pending = append(pending, plan.Items[unstable].Project)
			plan.Items[unstable].Action = scan.WorkspaceUpdateActionSkip
			buildCount--
		}
	} else {
		err = prepare(execution.options)
	}
	if len(pending) > 0 {
		if err == nil {
			err = fmt.Errorf("published %d stable project(s), pending retry for %s: %w", updated, strings.Join(pending, ", "), scan.ErrSourceChanged)
		} else {
			err = fmt.Errorf("pending retry for %s: %w", strings.Join(pending, ", "), err)
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "error: workspace update failed: %v\n", err)
		return 1
	}
	if loaded.UpdateGitignore {
		changed, err := gitignore.EnsureWorkspaceIgnored(plan.WorkspaceRoot)
		if err != nil {
			fmt.Fprintf(stderr, "error: updating workspace .gitignore failed: %v\n", err)
			return 1
		}
		if changed {
			fmt.Fprintf(stdout, "- Updated .gitignore: %s\n", filepath.Join(plan.WorkspaceRoot, ".gitignore"))
		}
	}
	unchanged := len(plan.Items) - updated
	fmt.Fprintf(stdout, "\nUpdated %d workspace project(s); %d unchanged.\n", updated, unchanged)
	manifest := scan.NewWorkspaceOutputLayout(filepath.Join(plan.WorkspaceRoot, ".goregraph-workspace")).Manifest
	if err := printProjectionSummary(stdout, target, manifest); err != nil {
		fmt.Fprintf(stderr, "error: reading workspace update manifest failed: %v\n", err)
		return 1
	}
	return 0
}

func runWorkspaceRefresh(args []string, stdout, stderr io.Writer, execution buildExecution) int {
	cfg := config.Defaults()
	cfg.Workspace = true
	root := "."
	target := scan.BuildTargetAll
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--target":
			if i+1 >= len(args) {
				fmt.Fprint(stderr, "error: --target requires agent, dashboard, or all\n")
				return 2
			}
			i++
			parsed, err := scan.ParseBuildTarget(args[i])
			if err != nil {
				fmt.Fprintf(stderr, "error: %v\n", err)
				return 2
			}
			target = parsed
		case "--workspace":
			if i+1 >= len(args) {
				fmt.Fprint(stderr, "error: --workspace requires a path\n")
				return 2
			}
			i++
			cfg.WorkspaceRoot = args[i]
		case "--help", "-h", "help":
			fmt.Fprint(stdout, "Usage: goregraph workspace refresh [path] [--target agent|dashboard|all] [--workspace <path>]\n\nRefreshes workspace overlays from existing project GoreGraph outputs without scanning source files.\n")
			return 0
		default:
			if strings.HasPrefix(arg, "-") {
				fmt.Fprintf(stderr, "unknown option: %s\n", arg)
				return 2
			}
			root = arg
		}
	}
	registry, err := scan.ReconcileWorkspaceWithOptions(execution.ctx, root, cfg, target, execution.options)
	if err != nil {
		fmt.Fprintf(stderr, "error: workspace refresh failed: %v\n", err)
		return 1
	}
	if registry == nil {
		fmt.Fprint(stderr, "error: workspace root not found or no projects discovered\n")
		return 1
	}
	fmt.Fprintf(stdout, "Refreshed workspace overlay: %s\n", filepath.Join(registry.Root, ".goregraph-workspace"))
	fmt.Fprintf(stdout, "- index/workspace-service-map.json\n")
	fmt.Fprintf(stdout, "- index/workspace-endpoint-traces.json\n")
	if target.IncludesAgent() {
		fmt.Fprintf(stdout, "- agent/agent-guide.md\n")
	}
	if target.IncludesDashboard() {
		fmt.Fprintf(stdout, "- dashboard/workspace-map.html\n")
	}
	if err := printProjectionSummary(stdout, target, scan.NewWorkspaceOutputLayout(filepath.Join(registry.Root, ".goregraph-workspace")).Manifest); err != nil {
		fmt.Fprintf(stderr, "error: reading workspace manifest failed: %v\n", err)
		return 1
	}
	return 0
}

func runWorkspaceDashboard(args []string, stdout, stderr io.Writer) int {
	cfg := config.Defaults()
	root := "."
	action := "path"
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "path", "open", "edit":
			action = arg
		case "--workspace":
			if i+1 >= len(args) {
				fmt.Fprint(stderr, "error: --workspace requires a path\n")
				return 2
			}
			i++
			cfg.WorkspaceRoot = args[i]
		case "--help", "-h", "help":
			printWorkspaceDashboardHelp(stdout)
			return 0
		default:
			if strings.HasPrefix(arg, "-") {
				fmt.Fprintf(stderr, "unknown option: %s\n", arg)
				return 2
			}
			root = arg
		}
	}
	workspaceRoot, ok, err := scan.WorkspaceRoot(root, cfg)
	if err != nil || !ok {
		fmt.Fprintf(stderr, "error: workspace root not found: %v\n", err)
		return 1
	}
	path := scan.NewWorkspaceOutputLayout(filepath.Join(workspaceRoot, ".goregraph-workspace")).Dashboard("workspace-map.html")
	if _, err := os.Stat(path); err != nil {
		fmt.Fprintf(stderr, "error: dashboard not found; run goregraph workspace build dashboard first: %v\n", err)
		return 1
	}
	abs, _ := filepath.Abs(path)
	if action == "edit" {
		if err := requireCompleteWorkspaceDashboard(workspaceRoot, path); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		err := serveDashboardEditor(ctx, dashboardeditor.Options{
			WorkspaceRoot: workspaceRoot,
			DashboardPath: abs,
			OpenURL:       openDashboardEditorURL,
			OnReady: func(url string) {
				fmt.Fprintf(stdout, "Dashboard editor: %s\n", url)
			},
		})
		if err != nil {
			fmt.Fprintf(stderr, "error: dashboard editor failed: %v\n", err)
			return 1
		}
		return 0
	}
	if action == "open" {
		if err := openGeneratedPath(abs); err != nil {
			fmt.Fprintf(stderr, "error: opening dashboard failed: %v\n", err)
			return 1
		}
	}
	fmt.Fprintf(stdout, "%s\n", abs)
	return 0
}

func requireCompleteWorkspaceDashboard(workspaceRoot, dashboardPath string) error {
	return outputstore.WithRead(context.Background(), filepath.Join(workspaceRoot, ".goregraph-workspace"), func(string) error {
		return requireCompleteWorkspaceDashboardUnlocked(workspaceRoot, dashboardPath)
	})
}

func requireCompleteWorkspaceDashboardUnlocked(workspaceRoot, dashboardPath string) error {
	manifestPath := scan.NewWorkspaceOutputLayout(filepath.Join(workspaceRoot, ".goregraph-workspace")).Manifest
	body, err := os.ReadFile(manifestPath)
	if err != nil {
		return fmt.Errorf("dashboard is incomplete; run goregraph workspace build dashboard first: %w", err)
	}
	var manifest scan.OutputManifest
	if err := json.Unmarshal(body, &manifest); err != nil {
		return fmt.Errorf("dashboard is incomplete; run goregraph workspace build dashboard first: %w", err)
	}
	if !manifest.Dashboard.Complete {
		return fmt.Errorf("dashboard is incomplete; run goregraph workspace build dashboard first")
	}
	info, err := os.Stat(dashboardPath)
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("dashboard is incomplete; run goregraph workspace build dashboard first")
	}
	return nil
}

func printWorkspaceDashboardHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: goregraph workspace dashboard path|open|edit [path] [--workspace <path>]

path prints the generated static dashboard file.
open opens that static read-only file in the configured browser.
Only edit starts an authenticated loopback server. It saves layout choices in
.goregraph-dashboard.json. The editor stays in the foreground; press Ctrl-C to stop it.
`)
}

func runDashboard(args []string, stdout, stderr io.Writer) int {
	action := "path"
	root := "."
	if len(args) > 0 && (args[0] == "path" || args[0] == "open" || args[0] == "edit") {
		action = args[0]
		args = args[1:]
	}
	if len(args) > 0 && isHelp(args[0]) {
		fmt.Fprint(stdout, `Usage: goregraph dashboard path|open|edit [path]

GoreGraph resolves a generated interactive workspace dashboard first
and falls back to project reports in Markdown. path prints the resolved path.
open opens its primary file in the configured browser.
edit starts the authenticated local editor for the workspace dashboard.
`)
		return 0
	}
	if len(args) > 0 {
		root = args[0]
	}
	if action == "edit" {
		return runWorkspaceDashboard([]string{"edit", root}, stdout, stderr)
	}
	cfg, err := config.Load(root)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	path, openPath, err := resolveDashboardPaths(root, cfg)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		fmt.Fprintf(stderr, "error: resolving dashboard path failed: %v\n", err)
		return 1
	}
	if action == "open" {
		absOpenPath, err := filepath.Abs(openPath)
		if err != nil {
			fmt.Fprintf(stderr, "error: resolving dashboard file failed: %v\n", err)
			return 1
		}
		if err := openGeneratedPath(absOpenPath); err != nil {
			fmt.Fprintf(stderr, "error: opening dashboard failed: %v\n", err)
			return 1
		}
	}
	fmt.Fprintf(stdout, "%s\n", abs)
	return 0
}

func resolveDashboardPaths(root string, cfg config.Config) (string, string, error) {
	projectLayout := scan.NewProjectOutputLayout(filepath.Join(root, cfg.OutputDir))
	projectPath := filepath.Join(projectLayout.Root, "dashboard")
	projectFile := projectLayout.Dashboard("report.md")
	projectDashboardExists := regularFileExists(projectFile)

	workspaceRoot, ok, err := scan.WorkspaceRoot(root, cfg)
	if err != nil {
		if projectDashboardExists {
			return projectPath, projectFile, nil
		}
		return "", "", fmt.Errorf("detect workspace dashboard: %w", err)
	}
	if ok {
		workspaceFile := scan.NewWorkspaceOutputLayout(
			filepath.Join(workspaceRoot, ".goregraph-workspace"),
		).Dashboard("workspace-map.html")
		if regularFileExists(workspaceFile) {
			return workspaceFile, workspaceFile, nil
		}
	}
	if projectDashboardExists {
		return projectPath, projectFile, nil
	}

	return "", "", fmt.Errorf(
		"dashboard not found for %s; run goregraph build dashboard %s or goregraph workspace build dashboard %s",
		root,
		root,
		root,
	)
}

func regularFileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func openGeneratedPath(path string) error {
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" && runtime.GOOS == "linux" {
		return fmt.Errorf("no graphical session is available")
	}
	var command string
	switch runtime.GOOS {
	case "darwin":
		command = "open"
	case "windows":
		command = "cmd"
	default:
		command = "xdg-open"
	}
	args := []string{path}
	if runtime.GOOS == "windows" {
		args = []string{"/c", "start", "", path}
	}
	if err := exec.Command(command, args...).Start(); err != nil {
		return err
	}
	return nil
}

func runWorkspaceExplain(args []string, stdout, stderr io.Writer) int {
	cfg := config.Defaults()
	root := "."
	target := ""
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--workspace":
			if i+1 >= len(args) {
				fmt.Fprint(stderr, "error: --workspace requires a path\n")
				return 2
			}
			i++
			cfg.WorkspaceRoot = args[i]
		case "--help", "-h", "help":
			fmt.Fprint(stdout, "Usage: goregraph workspace explain <target> [--workspace <path>]\n\nExplains a route, file, symbol, contract, or feature from generated workspace outputs.\n")
			return 0
		default:
			if strings.HasPrefix(arg, "-") {
				fmt.Fprintf(stderr, "unknown option: %s\n", arg)
				return 2
			}
			if target == "" {
				target = arg
			} else {
				target += " " + arg
			}
		}
	}
	if target == "" {
		fmt.Fprint(stderr, "error: workspace explain requires a target\n")
		return 2
	}
	workspaceRoot, ok, err := scan.WorkspaceRoot(root, cfg)
	if err != nil || !ok {
		fmt.Fprintf(stderr, "error: workspace root not found: %v\n", err)
		return 1
	}
	record, err := scan.ExplainWorkspaceTarget(filepath.Join(workspaceRoot, ".goregraph-workspace"), target)
	if err != nil {
		fmt.Fprintf(stderr, "error: workspace explain failed: %v\n", err)
		return 1
	}
	_, _ = stdout.Write([]byte(scan.RenderWorkspaceExplain(record)))
	return 0
}

func runWorkspacePath(args []string, stdout, stderr io.Writer) int {
	cfg := config.Defaults()
	root := "."
	from := ""
	to := ""
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--from":
			if i+1 >= len(args) {
				fmt.Fprint(stderr, "error: --from requires a target\n")
				return 2
			}
			i++
			from = args[i]
		case "--to":
			if i+1 >= len(args) {
				fmt.Fprint(stderr, "error: --to requires a target\n")
				return 2
			}
			i++
			to = args[i]
		case "--workspace":
			if i+1 >= len(args) {
				fmt.Fprint(stderr, "error: --workspace requires a path\n")
				return 2
			}
			i++
			cfg.WorkspaceRoot = args[i]
		case "--help", "-h", "help":
			fmt.Fprint(stdout, "Usage: goregraph workspace path --from <target> --to <target> [--workspace <path>]\n\nShows the shortest generated workspace graph path between two targets.\n")
			return 0
		default:
			if strings.HasPrefix(arg, "-") {
				fmt.Fprintf(stderr, "unknown option: %s\n", arg)
				return 2
			}
			root = arg
		}
	}
	if from == "" || to == "" {
		fmt.Fprint(stderr, "error: workspace path requires --from and --to\n")
		return 2
	}
	workspaceRoot, ok, err := scan.WorkspaceRoot(root, cfg)
	if err != nil || !ok {
		fmt.Fprintf(stderr, "error: workspace root not found: %v\n", err)
		return 1
	}
	nodes, edges, err := scan.WorkspacePath(filepath.Join(workspaceRoot, ".goregraph-workspace"), from, to)
	if err != nil {
		fmt.Fprintf(stderr, "error: workspace path failed: %v\n", err)
		return 1
	}
	_, _ = stdout.Write([]byte(scan.RenderWorkspacePath(nodes, edges)))
	return 0
}

func runWorkspaceImpact(args []string, stdout, stderr io.Writer) int {
	cfg := config.Defaults()
	root := "."
	var changedFiles []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--changed-file":
			if i+1 >= len(args) {
				fmt.Fprint(stderr, "error: --changed-file requires a path\n")
				return 2
			}
			i++
			changedFiles = append(changedFiles, args[i])
		case "--workspace":
			if i+1 >= len(args) {
				fmt.Fprint(stderr, "error: --workspace requires a path\n")
				return 2
			}
			i++
			cfg.WorkspaceRoot = args[i]
		case "--help", "-h", "help":
			fmt.Fprint(stdout, "Usage: goregraph workspace impact --changed-file <path> [--changed-file <path>] [--workspace <path>]\n\nShows affected feature dossiers for changed files using generated workspace outputs.\n")
			return 0
		default:
			if strings.HasPrefix(arg, "-") {
				fmt.Fprintf(stderr, "unknown option: %s\n", arg)
				return 2
			}
			root = arg
		}
	}
	if len(changedFiles) == 0 {
		fmt.Fprint(stderr, "error: workspace impact requires at least one --changed-file\n")
		return 2
	}
	workspaceRoot, ok, err := scan.WorkspaceRoot(root, cfg)
	if err != nil || !ok {
		fmt.Fprintf(stderr, "error: workspace root not found: %v\n", err)
		return 1
	}
	record, err := scan.WorkspaceImpact(filepath.Join(workspaceRoot, ".goregraph-workspace"), changedFiles)
	if err != nil {
		fmt.Fprintf(stderr, "error: workspace impact failed: %v\n", err)
		return 1
	}
	_, _ = stdout.Write([]byte(scan.RenderWorkspaceImpact(record)))
	return 0
}

func runWorkspaceDiff(args []string, stdout, stderr io.Writer) int {
	before := ""
	after := ""
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--before":
			if i+1 >= len(args) {
				fmt.Fprint(stderr, "error: --before requires a path\n")
				return 2
			}
			i++
			before = args[i]
		case "--after":
			if i+1 >= len(args) {
				fmt.Fprint(stderr, "error: --after requires a path\n")
				return 2
			}
			i++
			after = args[i]
		case "--help", "-h", "help":
			fmt.Fprint(stdout, "Usage: goregraph workspace diff --before <workspace-output> --after <workspace-output>\n\nCompares two .goregraph-workspace output directories without scanning.\n")
			return 0
		default:
			fmt.Fprintf(stderr, "unknown option: %s\n", arg)
			return 2
		}
	}
	if before == "" || after == "" {
		fmt.Fprint(stderr, "error: workspace diff requires --before and --after\n")
		return 2
	}
	diff, err := scan.WorkspaceDiff(before, after)
	if err != nil {
		fmt.Fprintf(stderr, "error: workspace diff failed: %v\n", err)
		return 1
	}
	_, _ = stdout.Write([]byte(scan.RenderWorkspaceDiffReport(diff)))
	return 0
}

func runWorkspaceStatus(args []string, stdout, stderr io.Writer) int {
	cfg := config.Defaults()
	root := "."
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--workspace":
			if i+1 >= len(args) {
				fmt.Fprint(stderr, "error: --workspace requires a path\n")
				return 2
			}
			i++
			cfg.WorkspaceRoot = args[i]
		case "--help", "-h", "help":
			fmt.Fprint(stdout, "Usage: goregraph workspace status [path] [--workspace <path>]\n\nShows discovered workspace projects and loaded GoreGraph indexes without scanning.\n")
			return 0
		default:
			if strings.HasPrefix(arg, "-") {
				fmt.Fprintf(stderr, "unknown option: %s\n", arg)
				return 2
			}
			root = arg
		}
	}

	body, err := scan.WorkspaceStatus(root, cfg)
	if err != nil {
		fmt.Fprintf(stderr, "error: workspace status failed: %v\n", err)
		return 1
	}
	_, _ = stdout.Write([]byte(body))
	return 0
}

func runWorkspaceScanMissing(args []string, stdout, stderr io.Writer, execution buildExecution) int {
	configLoader := newProjectConfigLoader(stderr)
	root := "."
	top := 5
	execute := false
	overrides := config.Defaults()
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--top":
			if i+1 >= len(args) {
				fmt.Fprint(stderr, "error: --top requires a positive number\n")
				return 2
			}
			i++
			value, err := strconv.Atoi(args[i])
			if err != nil || value <= 0 {
				fmt.Fprint(stderr, "error: --top requires a positive number\n")
				return 2
			}
			top = value
		case "--execute":
			execute = true
		case "--no-update-gitignore":
			overrides.UpdateGitignore = false
		case "--workspace":
			if i+1 >= len(args) {
				fmt.Fprint(stderr, "error: --workspace requires a path\n")
				return 2
			}
			i++
			overrides.WorkspaceRoot = args[i]
		case "--help", "-h", "help":
			fmt.Fprint(stdout, "Usage: goregraph workspace scan-missing [path] [--top N] [--execute] [--workspace <path>] [--no-update-gitignore]\n\nShows a prioritized missing-service scan plan. Add --execute to run the scans.\n")
			return 0
		default:
			if strings.HasPrefix(arg, "-") {
				fmt.Fprintf(stderr, "unknown option: %s\n", arg)
				return 2
			}
			root = arg
		}
	}

	loaded, err := configLoader.load(root)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	loaded.UpdateGitignore = overrides.UpdateGitignore
	loaded.Workspace = true
	loaded.WorkspaceRoot = overrides.WorkspaceRoot

	plan, err := scan.WorkspaceMissingScanPlan(root, loaded, top)
	if err != nil {
		fmt.Fprintf(stderr, "error: workspace scan-missing failed: %v\n", err)
		return 1
	}
	if !execute {
		printWorkspaceMissingScanPlan(stdout, plan, true)
		return 0
	}
	printWorkspaceMissingScanPlan(stdout, plan, false)
	scanned := 0
	for _, item := range plan.Items {
		projectCfg, err := configLoader.load(item.AbsPath)
		if err != nil {
			fmt.Fprintf(stderr, "error: loading %s failed: %v\n", item.Project, err)
			return 1
		}
		projectCfg.UpdateGitignore = loaded.UpdateGitignore
		projectCfg.Workspace = true
		projectCfg.WorkspaceRoot = plan.WorkspaceRoot
		if projectCfg.UpdateGitignore {
			if _, err := gitignore.EnsureOutputIgnored(item.AbsPath, projectCfg.OutputDir); err != nil {
				fmt.Fprintf(stderr, "error: updating %s .gitignore failed: %v\n", item.Project, err)
				return 1
			}
		}
		result, err := scan.RunBuildWithOptions(execution.ctx, item.AbsPath, projectCfg, scan.BuildTargetAll, execution.options)
		if err != nil {
			fmt.Fprintf(stderr, "error: building %s failed: %v\n", item.Project, err)
			return 1
		}
		scanned++
		fmt.Fprintf(stdout, "Completed [%d/%d] %s (%d files, %d skipped, %d partial)\n", scanned, len(plan.Items), item.Project, result.ScannedFiles, result.SkippedFiles, result.PartialFiles)
	}
	if loaded.UpdateGitignore {
		if _, err := gitignore.EnsureWorkspaceIgnored(plan.WorkspaceRoot); err != nil {
			fmt.Fprintf(stderr, "error: updating workspace .gitignore failed: %v\n", err)
			return 1
		}
	}
	fmt.Fprintf(stdout, "\nScanned %d missing workspace project(s).\n", scanned)
	return 0
}

func runWorkspaceScanAll(args []string, stdout, stderr io.Writer, execution buildExecution) int {
	return runWorkspaceScanAllTarget(args, stdout, stderr, scan.BuildTargetAll, execution)
}

func runWorkspaceScanAllTarget(args []string, stdout, stderr io.Writer, target scan.BuildTarget, execution buildExecution) int {
	configLoader := newProjectConfigLoader(stderr)
	root := "."
	dryRun := false
	overrides := config.Defaults()
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--dry-run":
			dryRun = true
		case "--no-update-gitignore":
			overrides.UpdateGitignore = false
		case "--workspace":
			if i+1 >= len(args) {
				fmt.Fprint(stderr, "error: --workspace requires a path\n")
				return 2
			}
			i++
			overrides.WorkspaceRoot = args[i]
		case "--help", "-h", "help":
			fmt.Fprint(stdout, `Usage: goregraph workspace scan-all [path] [--dry-run] [--workspace <path>] [--no-update-gitignore]

Compatibility alias for goregraph workspace build all.
Scans each discovered project once and reconciles the workspace once after the project loop.
Continues after project failures, reports all failed projects and exits non-zero.
Workspace reconciliation is skipped if any project failed. Ctrl-C stops the loop.

Workspace detection:
  GoreGraph detects common grouped frontend/services layouts. Otherwise use
  --workspace <path> or add .goregraph-workspace.yml to the workspace root.
  [path] selects where to scan; it does not declare a workspace. For a flat
  layout, run from its root:
    goregraph workspace scan-all . --workspace . --dry-run
  Remove --dry-run to scan the listed projects.
  Automatic workspace scans require a project/build marker. A .git alone
  identifies a repository for Git operations but is not a scan project.
  Use a project-local goregraph.yml to opt in a non-standard project. An
  explicit project build can still scan a deliberately selected markerless directory.
  Once a project root is detected, nested manifests remain part of that project.
  A scan does not create .goregraph-workspace.yml. The generated
  .goregraph-workspace/ is removable generated output, not a persistent marker.
`)
			return 0
		default:
			if strings.HasPrefix(arg, "-") {
				fmt.Fprintf(stderr, "unknown option: %s\n", arg)
				return 2
			}
			root = arg
		}
	}

	loaded, err := configLoader.load(root)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	loaded.UpdateGitignore = overrides.UpdateGitignore
	loaded.Workspace = true
	loaded.WorkspaceRoot = overrides.WorkspaceRoot

	plan, err := scan.WorkspaceProjectScanPlan(root, loaded)
	if err != nil {
		fmt.Fprintf(stderr, "error: workspace scan-all failed: %v\n", err)
		if err.Error() == "no GoreGraph workspace detected" {
			fmt.Fprint(stderr, "hint: a flat project layout is not auto-detected; from the workspace root, run `goregraph workspace scan-all . --workspace . --dry-run` to preview, then omit --dry-run to scan (or add .goregraph-workspace.yml there)\n")
		}
		return 1
	}
	printWorkspaceScanAllPlan(stdout, plan, dryRun)
	if dryRun {
		return 0
	}
	scanned := 0
	var failed []string
	for index, item := range plan.Items {
		if err := execution.ctx.Err(); err != nil {
			fmt.Fprintf(stderr, "error: workspace scan canceled: %v\n", err)
			return 1
		}
		projectCfg, err := configLoader.load(item.AbsPath)
		if err != nil {
			fmt.Fprintf(stderr, "error: loading %s failed: %v\n", item.Project, err)
			failed = append(failed, item.Project)
			continue
		}
		projectCfg.UpdateGitignore = loaded.UpdateGitignore
		projectCfg.Workspace = false
		projectCfg.WorkspaceRoot = plan.WorkspaceRoot
		if projectCfg.UpdateGitignore {
			changed, err := gitignore.EnsureOutputIgnored(item.AbsPath, projectCfg.OutputDir)
			if err != nil {
				fmt.Fprintf(stderr, "error: updating %s .gitignore failed: %v\n", item.Project, err)
				failed = append(failed, item.Project)
				continue
			}
			if changed {
				fmt.Fprintf(stdout, "- Updated .gitignore: %s\n", filepath.Join(item.AbsPath, ".gitignore"))
			}
		}
		result, err := scan.RunBuildWithOptions(execution.ctx, item.AbsPath, projectCfg, target, execution.options)
		if err != nil {
			fmt.Fprintf(stderr, "error: building %s failed: %v\n", item.Project, err)
			if execution.ctx.Err() != nil {
				return 1
			}
			failed = append(failed, item.Project)
			continue
		}
		scanned++
		fmt.Fprintf(stdout, "Completed [%d/%d] %s (%d files, %d skipped, %d partial)\n", index+1, len(plan.Items), item.Project, result.ScannedFiles, result.SkippedFiles, result.PartialFiles)
	}
	if len(failed) > 0 {
		fmt.Fprintf(stdout, "\nAttempted %d workspace project(s): %d succeeded, %d failed.\n", len(plan.Items), scanned, len(failed))
		fmt.Fprintf(stderr, "error: workspace reconciliation skipped because %d project(s) failed: %s\n", len(failed), strings.Join(failed, ", "))
		return 1
	}
	loaded.Workspace = true
	loaded.WorkspaceRoot = plan.WorkspaceRoot
	if _, err := scan.ReconcileWorkspaceWithOptions(execution.ctx, plan.WorkspaceRoot, loaded, target, execution.options); err != nil {
		fmt.Fprintf(stderr, "error: reconciling workspace failed: %v\n", err)
		return 1
	}
	if loaded.UpdateGitignore {
		changed, err := gitignore.EnsureWorkspaceIgnored(plan.WorkspaceRoot)
		if err != nil {
			fmt.Fprintf(stderr, "error: updating workspace .gitignore failed: %v\n", err)
			return 1
		}
		if changed {
			fmt.Fprintf(stdout, "- Updated .gitignore: %s\n", filepath.Join(plan.WorkspaceRoot, ".gitignore"))
		}
	}
	fmt.Fprintf(stdout, "\nScanned %d workspace project(s).\n", scanned)
	if err := printProjectionSummary(stdout, target, scan.NewWorkspaceOutputLayout(filepath.Join(plan.WorkspaceRoot, ".goregraph-workspace")).Manifest); err != nil {
		fmt.Fprintf(stderr, "error: reading workspace build manifest failed: %v\n", err)
		return 1
	}
	return 0
}

func runWorkspaceClean(args []string, stdout, stderr io.Writer) int {
	root := "."
	execute := false
	overrides := config.Defaults()
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--execute":
			execute = true
		case "--workspace":
			if i+1 >= len(args) {
				fmt.Fprint(stderr, "error: --workspace requires a path\n")
				return 2
			}
			i++
			overrides.WorkspaceRoot = args[i]
		case "--help", "-h", "help":
			fmt.Fprint(stdout, "Usage: goregraph workspace clean [path] [--execute] [--workspace <path>]\n\nShows generated GoreGraph workspace output paths by default. Add --execute to remove project output directories and .goregraph-workspace.\n")
			return 0
		default:
			if strings.HasPrefix(arg, "-") {
				fmt.Fprintf(stderr, "unknown option: %s\n", arg)
				return 2
			}
			root = arg
		}
	}

	loaded, err := config.Load(root)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	loaded.Workspace = true
	loaded.WorkspaceRoot = overrides.WorkspaceRoot
	plan, err := scan.WorkspaceCleanPlan(root, loaded)
	if err != nil {
		fmt.Fprintf(stderr, "error: workspace clean failed: %v\n", err)
		return 1
	}
	printWorkspaceCleanPlan(stdout, plan, !execute)
	if !execute {
		return 0
	}
	removed := 0
	for _, item := range plan.Items {
		if !item.Exists {
			continue
		}
		if err := os.RemoveAll(item.Path); err != nil {
			fmt.Fprintf(stderr, "error: removing %s failed: %v\n", item.Path, err)
			return 1
		}
		removed++
	}
	fmt.Fprintf(stdout, "\nRemoved %d GoreGraph output path(s).\n", removed)
	return 0
}

func printWorkspaceMissingScanPlan(w io.Writer, plan scan.WorkspaceMissingScanPlanRecord, dryRun bool) {
	fmt.Fprint(w, "# GoreGraph Workspace Missing Scan Plan\n\n")
	fmt.Fprintf(w, "- Workspace root: `%s`\n", plan.WorkspaceRoot)
	if plan.Current != "" {
		fmt.Fprintf(w, "- Current project: `%s`\n", plan.Current)
	}
	fmt.Fprintf(w, "- Top: %d\n", plan.Top)
	fmt.Fprintf(w, "- Dry run: %t\n\n", dryRun)
	if len(plan.Items) == 0 {
		fmt.Fprint(w, "- none\n")
		return
	}
	for index, item := range plan.Items {
		fmt.Fprintf(w, "%d. `%s` - %d contracts - project `%s` - %s\n", index+1, item.Service, item.Contracts, item.Project, emptyCLI(item.Status))
	}
	if dryRun {
		fmt.Fprint(w, "\nRun with `goregraph workspace scan-missing <path> --top N --execute` to scan these projects.\n")
	}
}

func printWorkspaceScanAllPlan(w io.Writer, plan scan.WorkspaceProjectScanPlanRecord, dryRun bool) {
	fmt.Fprint(w, "# GoreGraph Workspace Scan All Plan\n\n")
	fmt.Fprintf(w, "- Workspace root: `%s`\n", plan.WorkspaceRoot)
	if plan.Current != "" {
		fmt.Fprintf(w, "- Current project: `%s`\n", plan.Current)
	}
	fmt.Fprintf(w, "- Dry run: %t\n\n", dryRun)
	if len(plan.Items) == 0 {
		fmt.Fprint(w, "- none\n")
		return
	}
	for index, item := range plan.Items {
		fmt.Fprintf(w, "%d. project `%s` - %s\n", index+1, item.Project, emptyCLI(item.Status))
	}
	if dryRun {
		fmt.Fprint(w, "\nRun without `--dry-run` to scan these projects.\n")
	}
}

func printWorkspaceUpdatePlan(w io.Writer, plan scan.WorkspaceUpdatePlanRecord, dryRun bool) {
	fmt.Fprint(w, "# GoreGraph Workspace Update Plan\n\n")
	fmt.Fprintf(w, "- Workspace root: `%s`\n", plan.WorkspaceRoot)
	if plan.Current != "" {
		fmt.Fprintf(w, "- Current project: `%s`\n", plan.Current)
	}
	fmt.Fprintf(w, "- Dry run: %t\n\n", dryRun)
	if len(plan.Items) == 0 {
		fmt.Fprint(w, "- none\n")
		return
	}
	for index, item := range plan.Items {
		fmt.Fprintf(w, "%d. project `%s` - %s - %s", index+1, item.Project, item.Action, item.Reason)
		if item.Added != 0 || item.Modified != 0 || item.Deleted != 0 {
			fmt.Fprintf(w, " - added %d, modified %d, deleted %d", item.Added, item.Modified, item.Deleted)
		}
		fmt.Fprintln(w)
	}
	if dryRun {
		fmt.Fprint(w, "\nRun without `--dry-run` to build changed projects and reconcile the workspace.\n")
	}
}

func printWorkspaceCleanPlan(w io.Writer, plan scan.WorkspaceCleanPlanRecord, dryRun bool) {
	fmt.Fprint(w, "# GoreGraph Workspace Clean Plan\n\n")
	fmt.Fprintf(w, "- Workspace root: `%s`\n", plan.WorkspaceRoot)
	if plan.Current != "" {
		fmt.Fprintf(w, "- Current project: `%s`\n", plan.Current)
	}
	fmt.Fprintf(w, "- Dry run: %t\n\n", dryRun)
	if len(plan.Items) == 0 {
		fmt.Fprint(w, "- none\n")
		return
	}
	for index, item := range plan.Items {
		status := "missing"
		if item.Exists {
			status = "exists"
		}
		fmt.Fprintf(w, "%d. `%s` - %s - %s\n", index+1, item.Path, status, item.Reason)
	}
	if dryRun {
		fmt.Fprint(w, "\nRun with `--execute` to remove these generated output paths.\n")
	}
}

func emptyCLI(value string) string {
	if value == "" {
		return "none"
	}
	return value
}

func runContext(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && isHelp(args[0]) {
		fmt.Fprint(stdout, `Usage: goregraph context <path> --query <task> [--budget-tokens 4000] [--max-files 12] [--mode audit|review] [--format markdown|json] [--previous-context-id <id>]

Builds one deterministic, budgeted Context Pack from existing generated output.
Budget tokens: 256-6000. Max files: 1-20.
Protocol: --protocol strict-v1 (default) or adaptive-v2 (bounded verification/fallback).

Audit mode: --mode audit permits multiple tooling sources and reports scoped coverage.
Review mode: --mode review selects indexed candidates per semicolon-separated topic within the requested root.
Use --max-files 20 for broad audits; runtime execution and repository-wide absence remain unproven.

`+agentguide.AuditInstruction+`

Normal agent workflow:

`+agentguide.AssistedInstruction+`

  Run goregraph doctor . only when Context reports missing or stale output.

Agent input comes only from goregraph-out/agent/ or .goregraph-workspace/agent/.
Do not read index/, dashboard/, dashboard assets, or index/symbol-usages.json as AI context.
`)
		return 0
	}
	if len(args) == 0 {
		fmt.Fprint(stderr, "error: usage: goregraph context <path> --query <task> [options]\n")
		return 2
	}
	options := query.ContextOptions{Root: args[0]}
	for i := 1; i < len(args); i++ {
		option := args[i]
		if i+1 >= len(args) {
			fmt.Fprintf(stderr, "error: context option %s requires a value\n", option)
			return 2
		}
		value := args[i+1]
		i++
		switch option {
		case "--mode":
			options.Mode = value
		case "--protocol":
			options.ProtocolVersion = value
		case "--query":
			options.Query = value
		case "--budget-tokens":
			parsed, err := parseBoundedCLIInteger(
				"--budget-tokens", value,
				agent.MinContextBudgetTokens, agent.MaxContextBudgetTokens,
			)
			if err != nil {
				fmt.Fprintf(stderr, "error: %v\n", err)
				return 2
			}
			options.BudgetTokens = parsed
		case "--max-files":
			parsed, err := parseBoundedCLIInteger(
				"--max-files", value, agent.MinContextMaxFiles, agent.MaxContextMaxFiles,
			)
			if err != nil {
				fmt.Fprintf(stderr, "error: %v\n", err)
				return 2
			}
			options.MaxFiles = parsed
		case "--format":
			options.Format = value
		case "--previous-context-id":
			options.PreviousContextID = value
		default:
			fmt.Fprintf(stderr, "error: unknown context option %s\n", option)
			return 2
		}
	}
	if strings.TrimSpace(options.Query) == "" {
		fmt.Fprintln(stderr, "error: context requires --query")
		return 2
	}
	result, err := query.RunContext(options)
	if err != nil {
		fmt.Fprintf(stderr, "error: context failed: %v\n", err)
		return 1
	}
	_, _ = stdout.Write([]byte(result))
	return 0
}

func runQuery(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && isHelp(args[0]) {
		fmt.Fprint(stdout, `Usage: goregraph query <path> <term-or-output>

Searches existing generated output.
Legacy/manual compatibility operations are supported but are not the normal agent workflow.
Agents should use goregraph context: when source_coverage is complete, run no source-reading commands on indexed project files; answer only from source_sections and mark details absent from them as unknown. When source_coverage is partial or none, inspect only exact project/path and start_line/end_line ranges listed in source_omissions; do not inspect outside those ranges or other files, and report pathless or unbounded omissions as uncertainty.

Canonical symbol operations are:
  symbol-inventory       List declarations by project, package, module, or name
  symbol-resolve         Resolve human text to every matching stable symbol candidate
  symbol-usages          Return exact direct references for a stable symbol ID
  symbol-api-consumers   Return HTTP reachability consumers for a stable symbol ID
  symbol-explain         Explain a stable symbol or usage ID

Task options: --query <value> --format <json|text|markdown> --detail <summary|standard|full> --limit <1-100> --continue <token>
task-context options: --budget-tokens <256-6000> --max-files <1-20>. Explicit --max-files wins; otherwise --limit maps to max files capped at 20.
Known output aliases such as graph-full, symbol-index, symbol-usages-json, workspace-context, and audit print that generated file directly.
`)
		return 0
	}
	if len(args) < 2 {
		fmt.Fprint(stderr, "error: usage: goregraph query <path> <term>\n")
		return 2
	}
	if isAgentQueryTask(args[1]) {
		options := query.TaskOptions{Root: args[0], Task: args[1], Format: "json"}
		for i := 2; i < len(args); i++ {
			if i+1 >= len(args) {
				fmt.Fprintf(stderr, "error: query option %s requires a value\n", args[i])
				return 2
			}
			value := args[i+1]
			i++
			switch args[i-1] {
			case "--query":
				options.Query = value
			case "--format":
				options.Format = value
			case "--detail":
				options.Detail = value
			case "--limit":
				parsed, err := parseBoundedCLIInteger("--limit", value, 1, 100)
				if err != nil {
					fmt.Fprintf(stderr, "error: %v\n", err)
					return 2
				}
				options.Limit = parsed
			case "--budget-tokens":
				parsed, err := parseBoundedCLIInteger(
					"--budget-tokens", value,
					agent.MinContextBudgetTokens, agent.MaxContextBudgetTokens,
				)
				if err != nil {
					fmt.Fprintf(stderr, "error: %v\n", err)
					return 2
				}
				options.BudgetTokens = parsed
			case "--max-files":
				parsed, err := parseBoundedCLIInteger(
					"--max-files", value, agent.MinContextMaxFiles, agent.MaxContextMaxFiles,
				)
				if err != nil {
					fmt.Fprintf(stderr, "error: %v\n", err)
					return 2
				}
				options.MaxFiles = parsed
			case "--continue":
				options.Continuation = value
			default:
				fmt.Fprintf(stderr, "error: unknown query option %s\n", args[i-1])
				return 2
			}
		}
		if agentTaskRequiresQuery(options.Task) && strings.TrimSpace(options.Query) == "" {
			fmt.Fprintf(stderr, "error: %s requires --query\n", options.Task)
			return 2
		}
		result, err := query.RunTask(options)
		if err != nil {
			fmt.Fprintf(stderr, "error: query failed: %v\n", err)
			return 1
		}
		_, _ = stdout.Write([]byte(result))
		return 0
	}
	result, err := query.Search(args[0], strings.Join(args[1:], " "))
	if err != nil {
		fmt.Fprintf(stderr, "error: query failed: %v\n", err)
		return 1
	}
	_, _ = stdout.Write([]byte(result))
	return 0
}

func agentTaskRequiresQuery(task string) bool {
	switch task {
	case "task-context", "symbol-resolve", "symbol-usages", "symbol-api-consumers", "symbol-explain":
		return true
	default:
		return false
	}
}

func parseBoundedCLIInteger(option, value string, minimum, maximum int) (int, error) {
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer", option)
	}
	if parsed < minimum || parsed > maximum {
		return 0, fmt.Errorf("%s must be between %d and %d", option, minimum, maximum)
	}
	return parsed, nil
}

func isAgentQueryTask(value string) bool {
	switch value {
	case "workspace-summary", "workspace-delta", "service-context", "endpoint-search", "task-context", "endpoint-trace", "symbol-trace", "trace-from", "data-flow", "diagnostics", "coverage", "evidence", "tests", "change-context", "impact-summary",
		"symbol-inventory", "symbol-resolve", "symbol-usages", "symbol-api-consumers", "symbol-explain":
		return true
	default:
		return false
	}
}

func runExplain(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && isHelp(args[0]) {
		fmt.Fprint(stdout, "Usage: goregraph explain <path> <file-or-symbol-or-stable-id>\n\nExplains a local file/symbol or a canonical symbol:<id> / usage:<id> from generated output.\n")
		return 0
	}
	if len(args) < 2 {
		fmt.Fprint(stderr, "error: usage: goregraph explain <path> <file-or-symbol>\n")
		return 2
	}
	result, err := query.Explain(args[0], strings.Join(args[1:], " "))
	if err != nil {
		fmt.Fprintf(stderr, "error: explain failed: %v\n", err)
		return 1
	}
	_, _ = stdout.Write([]byte(result))
	return 0
}

func runReport(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && isHelp(args[0]) {
		fmt.Fprint(stdout, "Usage: goregraph report <path>\n\nPrints goregraph-out/dashboard/report.md for a project.\n")
		return 0
	}
	root := "."
	if len(args) > 0 {
		root = args[0]
	}
	cfg, err := config.Load(root)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	var body []byte
	err = outputstore.WithRead(context.Background(), filepath.Join(root, cfg.OutputDir), func(string) error {
		var err error
		body, err = os.ReadFile(scan.NewProjectOutputLayout(filepath.Join(root, cfg.OutputDir)).Dashboard("report.md"))
		return err
	})
	if err != nil {
		fmt.Fprintf(stderr, "error: reading report failed: %v\n", err)
		return 1
	}
	_, _ = stdout.Write(body)
	return 0
}

func runScan(args []string, stdout, stderr io.Writer, update, allowTarget bool, execution buildExecution) int {
	configLoader := newProjectConfigLoader(stderr)
	if len(args) > 0 && isHelp(args[0]) {
		if update {
			printUpdateHelp(stdout)
		} else {
			printScanHelp(stdout)
		}
		return 0
	}

	root := "."
	cfg := config.Defaults()
	target := scan.BuildTargetAll
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--target":
			if !allowTarget {
				fmt.Fprint(stderr, "error: --target is not supported by scan; scan is an alias for build all\n")
				return 2
			}
			if i+1 >= len(args) {
				fmt.Fprint(stderr, "error: --target requires agent, dashboard, or all\n")
				return 2
			}
			i++
			parsed, err := scan.ParseBuildTarget(args[i])
			if err != nil {
				fmt.Fprintf(stderr, "error: %v\n", err)
				return 2
			}
			target = parsed
		case "--no-update-gitignore":
			cfg.UpdateGitignore = false
		case "--no-workspace":
			cfg.Workspace = false
		case "--workspace":
			if i+1 >= len(args) {
				fmt.Fprint(stderr, "error: --workspace requires a path\n")
				return 2
			}
			i++
			cfg.WorkspaceRoot = args[i]
		case "--help", "help":
			if update {
				printUpdateHelp(stdout)
			} else {
				printScanHelp(stdout)
			}
			return 0
		default:
			if strings.HasPrefix(arg, "-") {
				fmt.Fprintf(stderr, "unknown option: %s\n", arg)
				return 2
			}
			root = arg
		}
	}

	if update && root == "." {
		// Explicit for readability: update refreshes the current project in MVP.
		root = "."
	}

	loaded, err := configLoader.load(root)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	loaded.UpdateGitignore = cfg.UpdateGitignore
	loaded.Workspace = cfg.Workspace
	loaded.WorkspaceRoot = cfg.WorkspaceRoot

	if loaded.UpdateGitignore {
		if _, err := gitignore.EnsureOutputIgnored(root, loaded.OutputDir); err != nil {
			fmt.Fprintf(stderr, "error: updating .gitignore failed: %v\n", err)
			return 1
		}
	}

	result, err := scan.RunBuildWithOptions(execution.ctx, root, loaded, target, execution.options)
	if err != nil {
		fmt.Fprintf(stderr, "error: scan failed: %v\n", err)
		return 1
	}
	if loaded.UpdateGitignore && loaded.Workspace {
		workspaceRoot, ok, err := scan.WorkspaceRoot(root, loaded)
		if err != nil {
			fmt.Fprintf(stderr, "error: detecting workspace root failed: %v\n", err)
			return 1
		}
		if ok {
			if _, err := gitignore.EnsureWorkspaceIgnored(workspaceRoot); err != nil {
				fmt.Fprintf(stderr, "error: updating workspace .gitignore failed: %v\n", err)
				return 1
			}
		}
	}

	fmt.Fprintf(stdout, "Scanned %d files, skipped %d files.\n", result.ScannedFiles, result.SkippedFiles)
	fmt.Fprintf(stdout, "Output written to %s\n", loaded.OutputDir)
	if err := printProjectionSummary(stdout, target, filepath.Join(result.OutputDir, "manifest.json")); err != nil {
		fmt.Fprintf(stderr, "error: reading build manifest failed: %v\n", err)
		return 1
	}
	return 0
}

func printProjectionSummary(stdout io.Writer, target scan.BuildTarget, manifestPath string) error {
	return outputstore.WithRead(context.Background(), filepath.Dir(manifestPath), func(string) error {
		return printProjectionSummaryUnlocked(stdout, target, manifestPath)
	})
}

func printProjectionSummaryUnlocked(stdout io.Writer, target scan.BuildTarget, manifestPath string) error {
	body, err := os.ReadFile(manifestPath)
	if err != nil {
		return err
	}
	var manifest scan.OutputManifest
	if err := json.Unmarshal(body, &manifest); err != nil {
		return err
	}
	written := []string{"index"}
	if target.IncludesAgent() {
		written = append(written, "agent")
	}
	if target.IncludesDashboard() {
		written = append(written, "dashboard")
	}
	preserved := []string{}
	if !target.IncludesAgent() && manifest.Agent.Complete {
		preserved = append(preserved, "agent")
	}
	if !target.IncludesDashboard() && manifest.Dashboard.Complete {
		preserved = append(preserved, "dashboard")
	}
	fmt.Fprintf(stdout, "Written projections: %s\n", strings.Join(written, ", "))
	if len(preserved) == 0 {
		fmt.Fprintln(stdout, "Preserved projections: none")
	} else {
		fmt.Fprintf(stdout, "Preserved projections: %s\n", strings.Join(preserved, ", "))
	}
	if target.IncludesDashboard() && manifest.Dashboard.Complete && !manifest.Dashboard.Stale {
		name, next := "report.md", "Open the report to see indexed files, symbols, and analysis limits."
		if manifest.Scope == "workspace" {
			name, next = "workspace-map.html", "Open the dashboard, select a project, then go to Service Code to find a symbol and its usages."
		}
		path := filepath.Join(filepath.Dir(manifestPath), "dashboard", name)
		if regularFileExists(path) {
			fmt.Fprintf(stdout, "Dashboard: %s\nNext: %s\n", path, next)
		}
	}
	return nil
}

func isHelp(arg string) bool {
	return arg == "help" || arg == "--help" || arg == "-h"
}

func runHelpSelector(
	args []string,
	stdout, stderr io.Writer,
	standard, complete func(io.Writer),
	usage string,
) int {
	switch {
	case len(args) == 0:
		standard(stdout)
		return 0
	case len(args) == 1 && args[0] == "--all":
		complete(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "error: unknown help option %q; run %s\n", args[0], usage)
		return 2
	}
}

func printHelpTopic(topic string, w io.Writer) bool {
	switch topic {
	case "watch", "watcher":
		printWatchHelp(w)
	case "quickstart":
		fmt.Fprint(w, `Quick start from the project directory (. means the current directory)

1. Check your tools and watcher without changing anything.
   goregraph setup .

2. Choose how to keep the index current. Skip this if a watcher covers you.
   goregraph watch start .       # refresh after edits
   goregraph build all .         # alternative for a one-time snapshot

3. Use the index. Replace the example file with a path in your project.
   goregraph dashboard open .
   goregraph context . --protocol adaptive-v2 --query "Where is login handled?"
   goregraph affected . --file src/login.ts

Optional: get more precise symbol references with automatic SCIP.
   Install a matching indexer shown by setup. It can run project scripts,
   change files and download dependencies. Only approve trusted projects.
   goregraph setup . --enable-scip --watch
   Run goregraph setup . again to check for ready. No manual import is needed.
   goregraph setup . --disable-scip     # keep the watcher running

For Codex or Claude Code, use the GoreGraph plugin or one existing MCP
connection (goregraph mcp). Check index health with goregraph doctor .
`)
	case "setup":
		fmt.Fprint(w, setupHelp)
	case "affected":
		fmt.Fprint(w, affectedHelp)
	case "team":
		fmt.Fprint(w, teamHelp)
	default:
		return false
	}
	return true
}

func printHelp(w io.Writer) {
	fmt.Fprint(w, `GoreGraph creates deterministic local code maps.

Usage: goregraph <command> [options]

File watcher (optional; never enabled by installation; guide: goregraph help watch):
`)
	fmt.Fprint(w, watch.HelpSummary())
	fmt.Fprint(w, `
First steps: goregraph help quickstart
  goregraph setup .    Check tools, watcher and optional SCIP (read-only)
  Agent context:
    goregraph build agent .
    goregraph context . --query "<current coding task>"
  Dashboard:
    goregraph build dashboard .
    goregraph dashboard open .
  Diagnosis:
    goregraph doctor .

Core commands:
  affected <path>   Find files and tests that depend on a changed file
  team <path>       Share a published snapshot with an MCP client over stdio
  build <target>    Build agent, dashboard, or all project projections
  context <path>    Build one deterministic, budgeted Context Pack
  read <root>       Read bounded source ranges with delivery receipts
  answer-check      Check answer paths and citations against a supplied ledger
  dashboard         Print, open, or edit the applicable dashboard
  watch             Refresh index and dashboard after file changes
  results           Import optional JUnit test evidence
  doctor <path>     Check generated output health
  workspace         Build, update, and inspect workspace-wide projections
  mcp               Start standard MCP with task_context only

More commands: goregraph help --all
Details:       goregraph <command> --help
`)
}

func printAllHelp(w io.Writer) {
	fmt.Fprint(w, `GoreGraph creates deterministic local code maps.

Usage: goregraph <command> [options]

Core commands:
  build <target>    Build agent, dashboard, or all project projections
  context <path>    Build one deterministic, budgeted Context Pack
  affected <path>   Trace changed files to dependents and tests, optionally using SCIP
  setup [path]      Check integration and optionally enable automatic SCIP
  team <path>       Serve task_context for one published root over stdio
  read <root>       Read bounded source ranges with delivery receipts
  answer-check      Check answer paths and citations against a supplied ledger
  dashboard         Print, open, or edit the applicable dashboard
  watch             Start, stop, and inspect the optional file watcher
  results           Import optional JUnit test evidence
  doctor <path>     Check generated output health
  workspace         Show, build, update, clean, and inspect workspace projects
  mcp               Start standard MCP with task_context only

Manual exploration:
  assets            Write explicit Unity/Blender exporter templates
  languages         Read language inputs or write explicit compiler exporters
  query <path>      Search the generated index or print an output alias
  explain <path>    Explain a file or symbol from the generated index
  report <path>     Print the generated Markdown report

Maintenance:
  update            Refresh the current project's selected projections
  git update [path] Preview or execute a safe Git update

Compatibility:
  scan <path>       Compatibility alias for build all

Utility:
  version           Print build metadata
  help              Show workflows or a guide (quickstart, setup, watch, affected, team)

Examples:
  goregraph help quickstart
  goregraph setup .
  goregraph affected . --file src/login.ts
  goregraph build agent .
  goregraph build dashboard .
  goregraph dashboard open .
  goregraph dashboard edit .
  goregraph build all .
  goregraph update . --target agent
  goregraph scan .
  goregraph scan . --no-update-gitignore
  goregraph update
  goregraph report .
  goregraph context . --query "DELETE /users/{id}"
  goregraph query . StartServer
  goregraph query . graph-full
  goregraph query . api-contracts
  goregraph query . package-graph
  goregraph query . maven-graph
  goregraph query . audit
  goregraph explain . src/main.go
  goregraph doctor .
  goregraph git update .
  goregraph git update . --execute
  goregraph workspace status .
  goregraph workspace scan-missing . --top 5
  goregraph workspace build agent .
  goregraph workspace build dashboard .
  goregraph workspace build all .
  goregraph workspace update . --dry-run
  goregraph workspace scan-all .
  goregraph workspace git update .
  goregraph workspace git update . --execute
  goregraph workspace refresh . --target agent
  goregraph workspace clean . --execute
  goregraph workspace dashboard .
  goregraph workspace dashboard path .
  goregraph workspace dashboard open .
  goregraph workspace dashboard edit .
  goregraph workspace explain "GET /users/{userId}"
  goregraph workspace path --from frontend/app --to UserController.get
  goregraph workspace impact --changed-file src/api/users.ts
  goregraph mcp
  goregraph mcp --expert-tools
  goregraph version

Build behavior:
  Project build commands do not require a workspace marker. Each build extracts
  source once; all writes agent and dashboard projections from that extraction.
  scan is the compatibility alias for build all.

Project vs workspace builds:
  goregraph build dashboard .
    Scans only the selected project and writes goregraph-out/dashboard/.
    Does not scan sibling projects. If a workspace is detected, GoreGraph
    refreshes its overlay from existing sibling indexes.
  goregraph build dashboard . --no-workspace
    Scans only the selected project. Skips workspace discovery and reconciliation.
  goregraph workspace build dashboard .
    Scans every discovered workspace project. Writes the interactive dashboard
    under .goregraph-workspace/dashboard/.
  The same project, isolated-project, and full-workspace scopes apply to agent
  and all builds.

Dashboard editing:
  dashboard edit starts the workspace editor for the selected path.
  workspace dashboard path prints the generated static dashboard file.
  workspace dashboard open opens that static read-only file.
  workspace dashboard edit changes layout and grouping configuration.
  Only edit starts an authenticated loopback server; it saves layout choices in
  .goregraph-dashboard.json and runs until Ctrl-C.

MCP behavior:
  standard MCP exposes only task_context. --expert-tools is for manual diagnostics
  and exploration, not the normal agent workflow.

Workspace detection:
  Workspace commands require a detected grouped layout, --workspace <path>, or
  .goregraph-workspace.yml at the workspace root.
  [path] selects where to scan; it does not declare a workspace. For a flat
  layout, run from its root:
    goregraph workspace build all . --workspace . --dry-run
  Remove --dry-run to scan the listed projects.
  Automatic workspace scans require a project/build marker. A .git alone
  identifies a repository for Git operations but is not a scan project.
  Use a project-local goregraph.yml to opt in a non-standard project. An
  explicit project build can still scan a deliberately selected markerless directory.
  A build or scan does not create .goregraph-workspace.yml. The generated
  .goregraph-workspace/ is removable generated output, not a persistent marker.
`)
}

func printWorkspaceHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: goregraph workspace <command> [options]

Core commands:
  build <target>    Build agent, dashboard, or all workspace projections
  update [path]     Rebuild changed projects and reconcile the workspace
  dashboard [path] Print, open, or edit the workspace dashboard
  status [path]    Show projects and loaded indexes without scanning

Exploration:
  explain <target> Explain a route, file, symbol, contract, or feature
  path             Show a graph path between two workspace targets
  impact           Show affected features for changed files

Compatibility:
  scan-all [path]  Scan all discovered projects (alias for build all)

Workspace detection:
  Grouped layouts are detected automatically. For flat layouts, use
  --workspace <path> or add .goregraph-workspace.yml to the workspace root.
  [path] selects where to scan; it does not declare a workspace. From a flat
  workspace root, preview with:
    goregraph workspace build all . --workspace . --dry-run
  Or use the alias:
    goregraph workspace scan-all . --workspace . --dry-run
  Remove --dry-run to scan the listed projects.
  Scans include only projects with a build marker or goregraph.yml;
  .git alone does not make a directory a scan project.

More workspace commands and compatibility aliases:
  goregraph workspace help --all

Command-specific help:
  goregraph workspace <command> --help
`)
}

func printAllWorkspaceHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: goregraph workspace <command> [options]

Core commands:
  build <target>       Build agent, dashboard, or all workspace projections
  status [path]        Show workspace projects and loaded indexes without scanning
  dashboard [path]     Print, open, or edit the workspace dashboard

Exploration:
  explain <target>     Explain a route, file, symbol, contract, or feature
  path                 Show graph path between two workspace targets
  impact               Show affected features for changed files
  diff                 Compare two generated workspace output directories

Maintenance:
  update [path]        Rebuild content-changed or incomplete workspace projects
  scan-missing [path]  Show prioritized missing service scans; add --execute to scan
  refresh [path]       Refresh workspace overlays without scanning source files
  clean [path]         Show generated workspace outputs; add --execute to remove
  git update [path]    Preview or execute safe updates for workspace Git repositories

Compatibility:
  scan-all [path]      Compatibility alias for workspace build all

Examples:
  goregraph workspace status .
  goregraph workspace scan-missing .
  goregraph workspace scan-missing . --top 5 --execute
  goregraph workspace build agent .
  goregraph workspace build dashboard .
  goregraph workspace build all .
  goregraph workspace update .
  goregraph workspace update . --dry-run
  goregraph workspace update . --target dashboard
  goregraph workspace refresh . --target agent
  goregraph workspace scan-all .
  goregraph workspace git update .
  goregraph workspace git update . --execute
  goregraph workspace clean . --execute
  goregraph workspace dashboard .
  goregraph workspace dashboard path .
  goregraph workspace dashboard open .
  goregraph workspace dashboard edit .
  goregraph workspace explain "GET /users/{userId}"
  goregraph workspace path --from frontend/app --to UserController.get
  goregraph workspace impact --changed-file frontend/app/src/api/users.ts

Workspace detection:
  Common grouped frontend/services layouts are detected automatically. Otherwise
  use --workspace <path> or add .goregraph-workspace.yml to the workspace root.
  [path] selects where to scan; it does not declare a workspace. From a flat
  workspace root, preview with:
    goregraph workspace scan-all . --workspace . --dry-run
  Remove --dry-run to scan the listed projects.
  Automatic workspace scans require a project/build marker. A .git alone
  identifies a repository for Git operations but is not a scan project.
  Use a project-local goregraph.yml to opt in a non-standard project. An
  explicit project build can still scan a deliberately selected markerless directory.
  Once a project root is detected, nested manifests remain part of that project.
  Scans each discovered project once and reconciles once after the project loop.
  workspace update hashes relevant project files and rebuilds only changed or incomplete projects.
  It reconciles once after those selective builds.
  scan-all is the compatibility alias for workspace build all.
  A build or scan does not create .goregraph-workspace.yml. The generated
  .goregraph-workspace/ is removable generated output, not a persistent marker.

Dashboard editing:
  workspace dashboard path prints the generated static dashboard file.
  workspace dashboard open opens that static read-only file.
  workspace dashboard edit changes layout and grouping configuration.
  Only edit starts an authenticated loopback server; it saves layout choices in
  .goregraph-dashboard.json and runs until Ctrl-C.
`)
}

func printScanHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: goregraph scan <path> [options]

Compatibility alias for goregraph build all <path>.

Options:
  --no-update-gitignore   Do not add generated GoreGraph output to .gitignore files
  --no-workspace          Do not discover or refresh workspace overlays
  --workspace <path>      Use an explicit workspace root

Examples:
  goregraph scan .
  goregraph scan . --no-update-gitignore
  goregraph scan . --workspace ..
`)
	printBuildExecutionHelp(w)
}

func printUpdateHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: goregraph update [path] [--target agent|dashboard|all] [options]

Refreshes the current project's selected projections.

Options:
  --target agent|dashboard|all  Select projections to refresh; default is all
  --no-update-gitignore        Do not add generated GoreGraph output to .gitignore files
  --no-workspace               Do not discover or refresh workspace overlays
  --workspace <path>           Use an explicit workspace root

Examples:
  goregraph update
  goregraph update . --target agent
  goregraph update . --target dashboard --no-workspace
  goregraph update . --target all --workspace ..
`)
	printBuildExecutionHelp(w)
}

func printWorkspaceUpdateHelp(w io.Writer) {
	fmt.Fprint(w, `Usage: goregraph workspace update [path] [--target agent|dashboard|all] [--dry-run] [--workspace <path>] [--no-update-gitignore]

Checks every discovered project by relevant file path and content hash, rebuilds
only changed or incomplete projects, then reconciles the workspace once.
Uncommitted, added, and deleted files are detected without requiring Git.

Options:
  --target <target>          Build agent, dashboard, or all projections (default: all)
  --dry-run                  Show changed and unchanged projects without writing files
  --workspace <path>         Use an explicit workspace root
  --no-update-gitignore      Do not add generated outputs to .gitignore

Examples:
  goregraph workspace update .
  goregraph workspace update . --dry-run
  goregraph workspace update . --target dashboard
  goregraph workspace update . --workspace C:\path\to\workspace
`)
	printBuildExecutionHelp(w)
}

func printBuildExecutionHelp(w io.Writer) {
	fmt.Fprint(w, `
Build controls:
  --progress <mode>         auto, plain, json, or off; events are written to stderr
  --file-timeout <duration> Cooperative script analysis budget (default: 5s; 0 disables)
  --project-timeout <time>  Project deadline (default: 0s, unlimited)
  Ctrl-C                   Cancel safely; exit status 130
`)
}
