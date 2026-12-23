package scan

import (
	"path/filepath"
	"sort"

	"github.com/gorecodecom/goregraph/internal/scipauto"
)

type dashboardSCIPStatus struct {
	State string              `json:"state"`
	Count int                 `json:"count"`
	Tools []dashboardSCIPTool `json:"tools,omitempty"`
}

type dashboardSCIPTool struct {
	Name      string `json:"name"`
	Available bool   `json:"available"`
}

func workspaceDashboardSCIP(graph WorkspaceGraphRecord) map[string]dashboardSCIPStatus {
	return collectDashboardSCIP(graph, scipauto.Inspect)
}

// collectDashboardSCIP reads status only for projects inside the workspace.
func collectDashboardSCIP(graph WorkspaceGraphRecord, inspect func(string) scipauto.Status) map[string]dashboardSCIPStatus {
	if !filepath.IsAbs(graph.Root) {
		return nil
	}
	root, err := filepath.EvalSymlinks(graph.Root)
	if err != nil {
		return nil
	}
	status := make(map[string]dashboardSCIPStatus)
	seen := make(map[string]bool)
	for _, node := range graph.Nodes {
		if node.Kind != "project" || !filepath.IsLocal(node.Project) || seen[node.Project] {
			continue
		}
		seen[node.Project] = true
		project, err := filepath.EvalSymlinks(filepath.Join(root, node.Project))
		if err != nil {
			continue
		}
		relative, err := filepath.Rel(root, project)
		if err != nil || !filepath.IsLocal(relative) {
			continue
		}
		current := inspect(project)
		switch current.State {
		case "pending", "running", "ready", "stale", "failed", "missing":
		default:
			continue
		}
		entry := dashboardSCIPStatus{State: current.State, Count: current.Count}
		for _, tool := range current.Tools {
			entry.Tools = append(entry.Tools, dashboardSCIPTool{Name: tool.Name, Available: tool.Path != ""})
		}
		sort.Slice(entry.Tools, func(i, j int) bool { return entry.Tools[i].Name < entry.Tools[j].Name })
		status[node.Project] = entry
	}
	if len(status) == 0 {
		return nil
	}
	return status
}
