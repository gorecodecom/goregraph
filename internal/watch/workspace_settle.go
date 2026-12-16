package watch

import (
	"context"
	"sort"
	"time"
)

type workspaceProjectObservation struct {
	fingerprint string
	changing    bool
}

type settledProject struct {
	stable    string
	candidate string
	changedAt time.Time
}

type workspaceSettler struct {
	projects map[string]settledProject
	deferred []string
	window   time.Duration
}

// observe replaces the inventory only after a complete workspace check.
// The retained hashes can advance independently of noisy neighbors.
func (s *workspaceSettler) observe(current map[string]workspaceProjectObservation, now time.Time) map[string]string {
	stable := make(map[string]string, len(current))
	projects := make(map[string]settledProject, len(current))
	s.deferred = s.deferred[:0]
	for path, input := range current {
		project, known := s.projects[path]
		switch {
		case input.changing:
			project.candidate, project.changedAt = "", time.Time{}
			s.deferred = append(s.deferred, path)
		case !known && s.projects == nil:
			project.stable = input.fingerprint
		case input.fingerprint == project.stable:
			project.candidate, project.changedAt = "", time.Time{}
		default:
			if input.fingerprint != project.candidate {
				project.candidate, project.changedAt = input.fingerprint, now
			}
			if now.Sub(project.changedAt) >= s.window {
				project.stable, project.candidate, project.changedAt = input.fingerprint, "", time.Time{}
			} else {
				s.deferred = append(s.deferred, path)
			}
		}
		projects[path], stable[path] = project, project.stable
	}
	sort.Strings(s.deferred)
	s.projects = projects
	return stable
}

type deferredWorkspaceProjectsKey struct{}

// DeferredWorkspaceProjects returns absolute project paths still settling for
// the current watcher update.
func DeferredWorkspaceProjects(ctx context.Context) []string {
	paths, _ := ctx.Value(deferredWorkspaceProjectsKey{}).([]string)
	return paths
}
