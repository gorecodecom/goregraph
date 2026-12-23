package agent

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/gorecodecom/goregraph/internal/config"
	"github.com/gorecodecom/goregraph/internal/scan"
)

// ValidatePublished checks an immutable, operator-owned release before serving it.
func ValidatePublished(root string) error {
	cfg, err := config.Load(root)
	if err != nil {
		return err
	}
	workspace, ok, err := scan.WorkspaceRoot(root, cfg)
	if err != nil {
		return err
	}
	if ok && filepath.Clean(workspace) != root {
		return fmt.Errorf("publish the workspace root or an isolated project")
	}
	for _, output := range []string{cfg.OutputDir, ".goregraph-workspace"} {
		for _, name := range []string{"manifest.json", "agent/context-index.json"} {
			path := filepath.Join(root, output, name)
			resolved, err := filepath.EvalSymlinks(path)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil || resolved != path {
				return fmt.Errorf("published index and manifest must not use symlinks")
			}
			if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
				return fmt.Errorf("published index and manifest must be regular files")
			}
		}
	}
	return scan.WithExistingOutputRead(context.Background(), root, func() error {
		loaded, err := loadContextIndex(ContextRequest{Root: root})
		if err != nil {
			return err
		}
		if loaded.ScopeRoot != root {
			return fmt.Errorf("index must be inside the published root without symlinks")
		}
		if loaded.Health.Integrity != "valid" || loaded.Health.Freshness == "stale" {
			return fmt.Errorf("a complete agent manifest without known staleness is required")
		}
		return nil
	})
}
