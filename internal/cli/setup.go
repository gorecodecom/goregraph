package cli

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"github.com/gorecodecom/goregraph/internal/scipauto"
	"github.com/gorecodecom/goregraph/internal/watch"
)

const setupHelp = `Usage: goregraph setup [project] [--enable-scip [--yes]] [--watch]
       goregraph setup [project] --disable-scip

Run from the directory containing the project manifest (default: current directory).
  goregraph setup .                 Check tools, watcher and SCIP status (read-only)
  goregraph setup . --watch         Reuse a watcher or start one without granting SCIP

Optional: let the watcher refresh symbol references after edits.
Install a matching indexer shown by setup first. Only approve trusted projects.
External builds can run project scripts, change files and download dependencies.
  goregraph setup . --enable-scip --watch

--enable-scip approves installed indexers for this directory and future edits.
It asks for confirmation. Add --yes to confirm in scripts.
Repeat after adding tools. Omit --watch to leave the watcher unchanged.
Check progress with goregraph setup . (ready means references are up to date).
  goregraph setup . --disable-scip  Revoke approval and keep the watcher running
`

func runSetup(args []string, in io.Reader, out, diag io.Writer) int {
	var root string
	var enable, disable, start, confirmed bool
	for _, arg := range args {
		switch arg {
		case "--help", "-h", "help":
			fmt.Fprint(out, setupHelp)
			return 0
		case "--enable-scip":
			enable = true
		case "--disable-scip":
			disable = true
		case "--yes":
			confirmed = true
		case "--watch":
			start = true
		default:
			if root != "" || arg == "" || strings.HasPrefix(arg, "-") {
				fmt.Fprint(diag, setupHelp)
				return 2
			}
			root = arg
		}
	}
	if disable && (enable || start) || confirmed && !enable {
		fmt.Fprint(diag, setupHelp)
		return 2
	}
	if root == "" {
		root = "."
	}
	project, err := watch.Resolve(root, false)
	if err != nil {
		fmt.Fprintln(diag, "error:", err)
		return 1
	}
	if disable {
		if err := scipauto.Disable(project.Path); err != nil {
			fmt.Fprintln(diag, "error:", err)
			return 1
		}
		fmt.Fprintln(out, "Automatic SCIP disabled. Watcher settings are unchanged.")
		return 0
	}
	watching, err := setupWatcher(project, out)
	if err != nil {
		fmt.Fprintln(diag, "error:", err)
		return 1
	}
	tools := scipauto.Detect(project.Path)
	fmt.Fprintln(out, "Project:", project.Path)
	if len(tools) == 0 {
		fmt.Fprintln(out, "No supported project manifest here. Choose a project root. Static analysis remains available.")
	}
	hasIndexer := false
	for _, tool := range tools {
		if tool.Path == "" {
			fmt.Fprintf(out, "%s missing or not usable from PATH (location, owner or permissions). Install: %s\n", tool.Name, tool.Install)
		} else {
			hasIndexer = true
			fmt.Fprintf(out, "%s found: %s\n", tool.Name, tool.Path)
		}
	}
	if len(tools) > 0 {
		for _, directory := range scipauto.SkippedDirectories(project.Path) {
			fmt.Fprintf(out, "Skipped PATH directory (%s): %s\n", directory.Reason, directory.Path)
		}
	}
	if enable {
		if hasIndexer && !confirmed && !confirmIndexers(in, out) {
			if scipauto.Inspect(project.Path).State != "disabled" {
				fmt.Fprintln(diag, "error: not confirmed. The existing SCIP approval is unchanged, use --disable-scip to revoke it.")
			} else {
				fmt.Fprintln(diag, "error: SCIP not approved. Answer y to confirm, or add --yes in scripts.")
			}
			return 1
		}
		if err := scipauto.Enable(project.Path, tools); err != nil {
			fmt.Fprintln(diag, "error:", err)
			return 1
		}
	}
	status := scipauto.Inspect(project.Path)
	fmt.Fprintf(out, "Automatic SCIP: %s (%d references)\n", status.State, status.Count)
	if status.Reason != "" {
		fmt.Fprintln(out, status.Reason)
	}
	for _, tool := range status.Tools {
		fmt.Fprintf(out, "Approved: %s (%s)\n", tool.Name, tool.Path)
	}
	if start && !watching {
		if code := runWatch([]string{"start", project.Path}, out, diag); code != 0 {
			return code
		}
	} else if !watching {
		fmt.Fprintln(out, "Watcher inactive. Add --watch to start one.")
	}
	if status.State == "disabled" && hasIndexer {
		fmt.Fprintln(out, "External builds can run scripts, change files and download dependencies.")
		fmt.Fprintln(out, "If you trust this project, run from its directory: goregraph setup . --enable-scip --watch")
	} else if !hasIndexer && len(tools) > 0 {
		fmt.Fprintln(out, "Optional: install a matching indexer above, then repeat setup. Static analysis works without SCIP.")
	}
	fmt.Fprintln(out, "Agent connection: use the GoreGraph plugin or goregraph mcp once per client. See docs/agent-plugins.md.")
	return 0
}

func confirmIndexers(in io.Reader, out io.Writer) bool {
	fmt.Fprintln(out, "The watcher will run the indexers found above after edits and branch changes.")
	fmt.Fprintln(out, "External builds can run project scripts, change files and download dependencies.")
	fmt.Fprint(out, "Approve them for this project? [y/N] ")
	reply, _ := bufio.NewReader(in).ReadString('\n')
	fmt.Fprintln(out)
	reply = strings.TrimSpace(reply)
	return strings.EqualFold(reply, "y") || strings.EqualFold(reply, "yes")
}

func setupWatcher(project watch.Root, out io.Writer) (bool, error) {
	status, err := watch.GetStatus(project)
	if err != nil {
		return false, err
	}
	if status.Running || status.Supervised {
		fmt.Fprintln(out, "Existing watcher:", project.Path)
		return true, nil
	}
	parent, _, ok, err := watch.FindResponsibleWorkspace(project)
	if ok {
		fmt.Fprintln(out, "Existing workspace watcher:", parent.Path)
	}
	return ok, err
}
