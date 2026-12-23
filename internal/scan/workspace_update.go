package scan

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gorecodecom/goregraph/internal/config"
	"github.com/gorecodecom/goregraph/internal/outputstore"
)

const (
	// WorkspaceUpdateActionBuild marks a project that needs a new index.
	WorkspaceUpdateActionBuild = "build"
	// WorkspaceUpdateActionSkip marks a project whose existing index is current.
	WorkspaceUpdateActionSkip = "skip"
	// WorkspaceUpdateActionDefer preserves an unstable project's existing output.
	WorkspaceUpdateActionDefer = "defer"
)

// WorkspaceUpdatePlanRecord describes the projects inspected by a workspace update.
type WorkspaceUpdatePlanRecord struct {
	WorkspaceRoot string                      `json:"workspace_root"`
	Current       string                      `json:"current,omitempty"`
	Items         []WorkspaceUpdateItemRecord `json:"items"`
}

// WorkspaceUpdateItemRecord describes whether and why one project needs rebuilding.
type WorkspaceUpdateItemRecord struct {
	Project  string `json:"project"`
	AbsPath  string `json:"abs_path"`
	Action   string `json:"action"`
	Reason   string `json:"reason"`
	Added    int    `json:"added"`
	Modified int    `json:"modified"`
	Deleted  int    `json:"deleted"`
}

// WorkspaceUpdatePlan compares current project content with existing project indexes.
func WorkspaceUpdatePlan(root string, cfg config.Config, target BuildTarget) (WorkspaceUpdatePlanRecord, error) {
	return WorkspaceUpdatePlanWithOptions(context.Background(), root, cfg, target, DefaultBuildOptions())
}

// ProjectUpdateNeeded applies the same content and projection checks to one project.
func ProjectUpdateNeeded(ctx context.Context, root string, target BuildTarget, options BuildOptions) (bool, error) {
	resolved, err := filepath.Abs(root)
	if err != nil {
		return false, err
	}
	item, err := workspaceProjectUpdateItemWithOptions(ctx, WorkspaceProjectScanItemRecord{Project: filepath.Base(resolved), AbsPath: resolved}, target, options)
	if err != nil {
		return false, err
	}
	return item.Action == WorkspaceUpdateActionBuild, nil
}

// WorkspaceUpdatePlanWithOptions compares current inputs with cancellable snapshots.
func WorkspaceUpdatePlanWithOptions(ctx context.Context, root string, cfg config.Config, target BuildTarget, options BuildOptions) (WorkspaceUpdatePlanRecord, error) {
	return workspaceUpdatePlan(ctx, root, cfg, target, options, nil)
}

// WorkspaceWatcherUpdatePlan keeps unstable projects pending so a workspace
// watcher can continue to process the stable projects from this inventory.
func WorkspaceWatcherUpdatePlan(ctx context.Context, root string, cfg config.Config, target BuildTarget, options BuildOptions, deferred []string) (WorkspaceUpdatePlanRecord, error) {
	waiting := make(map[string]bool, len(deferred))
	for _, path := range deferred {
		// Discovered projects record slash-separated paths on every platform.
		waiting[filepath.ToSlash(path)] = true
	}
	return workspaceUpdatePlan(ctx, root, cfg, target, options, waiting)
}

func workspaceUpdatePlan(ctx context.Context, root string, cfg config.Config, target BuildTarget, options BuildOptions, waiting map[string]bool) (WorkspaceUpdatePlanRecord, error) {
	if err := options.validate(); err != nil {
		return WorkspaceUpdatePlanRecord{}, err
	}
	if err := ctx.Err(); err != nil {
		return WorkspaceUpdatePlanRecord{}, err
	}
	if err := target.Validate(); err != nil {
		return WorkspaceUpdatePlanRecord{}, err
	}
	projects, err := WorkspaceProjectScanPlan(root, cfg)
	if err != nil {
		return WorkspaceUpdatePlanRecord{}, err
	}
	plan := WorkspaceUpdatePlanRecord{
		WorkspaceRoot: projects.WorkspaceRoot,
		Current:       projects.Current,
		Items:         make([]WorkspaceUpdateItemRecord, 0, len(projects.Items)),
	}
	for _, project := range projects.Items {
		if err := ctx.Err(); err != nil {
			return WorkspaceUpdatePlanRecord{}, err
		}
		deferProject := func(reason string) {
			plan.Items = append(plan.Items, WorkspaceUpdateItemRecord{
				Project: project.Project, AbsPath: project.AbsPath, Action: WorkspaceUpdateActionDefer, Reason: reason,
			})
		}
		if waiting[project.AbsPath] {
			deferProject("project inputs are settling")
			continue
		}
		options.emit("snapshot", project.AbsPath, "", "started", len(plan.Items), len(projects.Items), time.Now())
		item, err := workspaceProjectUpdateItemWithOptions(ctx, project, target, options)
		if err != nil {
			if waiting != nil && IsWorkspaceProjectInputConflict(project.AbsPath, err) {
				deferProject(err.Error())
				continue
			}
			return WorkspaceUpdatePlanRecord{}, fmt.Errorf("inspect %s: %w", project.Project, err)
		}
		plan.Items = append(plan.Items, item)
	}
	return plan, nil
}

// IsWorkspaceProjectInputConflict identifies a known content race or confirms
// that a project root disappeared after discovery.
func IsWorkspaceProjectInputConflict(path string, err error) bool {
	if errors.Is(err, ErrSourceChanged) {
		return true
	}
	if !errors.Is(err, os.ErrNotExist) {
		return false
	}
	_, statErr := os.Lstat(path)
	return errors.Is(statErr, os.ErrNotExist)
}

func workspaceProjectUpdateItem(project WorkspaceProjectScanItemRecord, target BuildTarget) (WorkspaceUpdateItemRecord, error) {
	return workspaceProjectUpdateItemWithOptions(context.Background(), project, target, DefaultBuildOptions())
}

func workspaceProjectUpdateItemWithOptions(ctx context.Context, project WorkspaceProjectScanItemRecord, target BuildTarget, options BuildOptions) (WorkspaceUpdateItemRecord, error) {
	ctx, cancel := budgetContext(ctx, options.ProjectTimeout)
	defer cancel()
	cfg, err := config.Load(project.AbsPath)
	if err != nil {
		return WorkspaceUpdateItemRecord{}, err
	}
	var result WorkspaceUpdateItemRecord
	err = outputstore.WithReads(ctx, []string{options.outputRoot(filepath.Join(project.AbsPath, cfg.OutputDir))}, func() error {
		var err error
		result, err = workspaceProjectUpdateItemUnlocked(ctx, project, target, options)
		return err
	})
	return result, err
}

func workspaceProjectUpdateItemUnlocked(ctx context.Context, project WorkspaceProjectScanItemRecord, target BuildTarget, options BuildOptions) (WorkspaceUpdateItemRecord, error) {
	item := WorkspaceUpdateItemRecord{
		Project: project.Project,
		AbsPath: project.AbsPath,
		Action:  WorkspaceUpdateActionBuild,
	}
	projectConfig, err := config.Load(project.AbsPath)
	if err != nil {
		return item, err
	}
	layout := NewProjectOutputLayout(options.outputRoot(filepath.Join(project.AbsPath, projectConfig.OutputDir)))
	manifest, manifestErr := readProjectOutputManifest(layout.Manifest)
	switch {
	case manifestErr != nil || manifest.Tool != ToolName || !currentProjectionStatus(layout.Root, manifest.Index, prefixedGeneratedFiles("index", IndexGeneratedFiles)).Complete:
		item.Reason = "project index is missing or invalid"
		return item, nil
	case manifest.Schema != SchemaVersion:
		item.Reason = "output schema changed"
		return item, nil
	case target.IncludesAgent() && !currentAgentProjectionStatus(layout.Root, manifest.Agent).Complete:
		item.Reason = "agent projection is missing or incomplete"
		return item, nil
	case target.IncludesDashboard() && !currentProjectionStatus(layout.Root, manifest.Dashboard, prefixedGeneratedFiles("dashboard", DashboardGeneratedFiles)).Complete:
		item.Reason = "dashboard projection is missing or incomplete"
		return item, nil
	}
	previous, err := readProjectFileRecords(layout.Index("files.json"))
	if err != nil {
		item.Reason = "project file index is missing or invalid"
		return item, nil
	}
	current, report, err := SnapshotProjectFiles(ctx, project.AbsPath, projectConfig)
	if err != nil {
		return item, err
	}
	item.Added, item.Modified, item.Deleted = compareProjectFiles(previous, current)
	if item.Added == 0 && item.Modified == 0 && item.Deleted == 0 {
		identity := CurrentBuildIdentity(projectConfig, options, report.IgnoreDigest, sourceFingerprint(current))
		if reason := identityChange(manifest.BuildIdentity, identity, target); reason != "" {
			item.Reason = reason
			return item, nil
		}
		if (target.IncludesAgent() && manifest.Agent.Stale) || (target.IncludesDashboard() && manifest.Dashboard.Stale) {
			item.Reason = "requested projection is stale"
			return item, nil
		}
		item.Action = WorkspaceUpdateActionSkip
		item.Reason = "source files unchanged"
		return item, nil
	}
	item.Reason = "source files changed"
	return item, nil
}

func readProjectOutputManifest(path string) (OutputManifest, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return OutputManifest{}, err
	}
	var manifest OutputManifest
	if err := json.Unmarshal(body, &manifest); err != nil {
		return OutputManifest{}, err
	}
	return manifest, nil
}

func readProjectFileRecords(path string) ([]FileRecord, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var records []FileRecord
	if err := json.Unmarshal(body, &records); err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(records))
	for _, record := range records {
		clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(record.Path)))
		decodedHash, hashErr := hex.DecodeString(record.Hash)
		_, duplicate := seen[record.Path]
		if record.Path == "" || filepath.IsAbs(filepath.FromSlash(record.Path)) || clean != record.Path ||
			strings.HasPrefix(clean, "../") || hashErr != nil || len(decodedHash) != sha256.Size || duplicate {
			return nil, fmt.Errorf("invalid file record %q", record.Path)
		}
		seen[record.Path] = struct{}{}
	}
	return records, nil
}

func snapshotProjectFiles(root string, cfg config.Config) ([]FileRecord, error) {
	records, _, err := SnapshotProjectFiles(context.Background(), root, cfg)
	return records, err
}
func compareProjectFiles(previous, current []FileRecord) (added, modified, deleted int) {
	previousByPath := make(map[string]FileRecord, len(previous))
	for _, record := range previous {
		previousByPath[record.Path] = record
	}
	for _, record := range current {
		old, ok := previousByPath[record.Path]
		if !ok {
			added++
		} else if old.Hash != record.Hash {
			modified++
		}
		delete(previousByPath, record.Path)
	}
	return added, modified, len(previousByPath)
}
