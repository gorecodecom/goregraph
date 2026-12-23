package agent

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gorecodecom/goregraph/internal/scan"
	"github.com/gorecodecom/goregraph/internal/scip"
)

// AffectedReport describes potential file-level impact in one index generation.
type AffectedReport struct {
	Health     scan.ProjectionHealth `json:"health"`
	Changed    []string              `json:"changed"`
	Dependents []Dependency          `json:"dependents"`
	Projects   []string              `json:"projects"`
	Tests      []string              `json:"tests"`
	Truncated  bool                  `json:"truncated"`
	SCIP       *ReferenceSummary     `json:"scip,omitempty"`
}

// ReferenceSummary counts cross-file links within the indexed corpus.
type ReferenceSummary struct {
	Accepted  int    `json:"accepted"`
	Skipped   int    `json:"skipped"`
	Freshness string `json:"freshness"`
}

// Dependency is one witness on a shortest path back to a changed file.
type Dependency struct {
	File       string `json:"file"`
	DependsOn  string `json:"depends_on"`
	Kind       string `json:"kind"`
	Line       int    `json:"line,omitempty"`
	TargetLine int    `json:"target_line,omitempty"`
	Depth      int    `json:"depth"`
}

// Affected reads existing projections only. SCIP references are request-local.
func Affected(root string, changed []string, refs []scip.Reference, depth int) (AffectedReport, error) {
	var report AffectedReport
	err := scan.WithOutputRead(context.Background(), root, func() error {
		loaded, err := loadContextIndex(ContextRequest{Root: root})
		if err != nil {
			return err
		}
		if loaded.Health.Integrity == "invalid" {
			return fmt.Errorf("invalid agent projection")
		}
		base, err := filepath.Abs(root)
		if err != nil {
			return err
		}
		report, err = traceAffected(loaded, base, changed, refs, depth)
		return err
	})
	return report, err
}

type impactGraph struct {
	projects map[string]string
	tests    map[string]bool
	incoming map[string][]Dependency
}

func newImpactGraph(loaded loadedContextIndex) impactGraph {
	g := impactGraph{map[string]string{}, map[string]bool{}, map[string][]Dependency{}}
	files := make(map[string]string, len(loaded.Index.Facts))
	lines := make(map[string]int, len(loaded.Index.Facts))
	for _, fact := range loaded.Index.Facts {
		if !validImpactPath(fact.File) || (loaded.Workspace && !validImpactPath(fact.Project)) {
			continue
		}
		file := fact.File
		if loaded.Workspace {
			file = fact.Project + "/" + file
		}
		files[fact.ID], lines[fact.ID] = file, fact.Line
		g.projects[file] = fact.Project
		if fact.Kind == "test" {
			g.tests[file] = true
		}
	}
	g.addCodeFiles(loaded)
	for _, edge := range loaded.Index.Edges {
		switch edge.Kind {
		case "call", "use", "reference", "import", "test_target", "persistence", "implements", "extends", "http_contract", "consumes_endpoint":
		default:
			continue
		}
		from, to := files[edge.FromFactID], files[edge.ToFactID]
		if from == "" || to == "" || from == to {
			continue
		}
		if edge.Kind == "test_target" {
			g.tests[from] = true
		}
		g.incoming[to] = append(g.incoming[to], Dependency{File: from, DependsOn: to, Kind: edge.Kind, Line: lines[edge.FromFactID], TargetLine: lines[edge.ToFactID]})
	}
	return g
}

// addCodeFiles adds indexed source files that declare no symbol of their own, such
// as entry points or test files, and the relative imports resolved between them.
func (g impactGraph) addCodeFiles(loaded loadedContextIndex) {
	names := make([]string, len(loaded.Index.AuditSources))
	for i, source := range loaded.Index.AuditSources {
		if source.Kind != "code" || !validImpactPath(source.File) || (loaded.Workspace && !validImpactPath(source.Project)) {
			continue
		}
		names[i] = source.File
		if loaded.Workspace {
			names[i] = source.Project + "/" + source.File
		}
		g.projects[names[i]] = source.Project
	}
	for i, source := range loaded.Index.AuditSources {
		if names[i] == "" {
			continue
		}
		prefix := strings.TrimSuffix(names[i], source.File)
		for _, ref := range source.References {
			to := prefix + ref.File
			if _, ok := g.projects[to]; ok && to != names[i] {
				g.incoming[to] = append(g.incoming[to], Dependency{File: names[i], DependsOn: to, Kind: ref.Kind, Line: ref.Line})
			}
		}
	}
}

func validImpactPath(file string) bool {
	return filepath.IsLocal(file) && file != "." && !strings.ContainsAny(file, "\\:\x00\r\n") && filepath.ToSlash(filepath.Clean(file)) == file
}

func (g impactGraph) addReferences(base string, refs []scip.Reference) *ReferenceSummary {
	if refs == nil {
		return nil
	}
	summary := &ReferenceSummary{Freshness: "unverified"}
	// Reuse indexed names instead of allocating the prefix for every occurrence.
	paths := make(map[string]string, len(g.projects))
	for file := range g.projects {
		if relative, ok := strings.CutPrefix(file, base); ok {
			paths[relative] = file
		}
	}
	for _, ref := range refs {
		from, to := paths[ref.ReferencePath], paths[ref.DefinitionPath]
		if from == "" || to == "" || from == to {
			summary.Skipped++
			continue
		}
		g.incoming[to] = append(g.incoming[to], Dependency{File: from, DependsOn: to, Kind: "scip_reference", Line: ref.ReferenceLine, TargetLine: ref.DefinitionLine})
		summary.Accepted++
	}
	return summary
}

func traceAffected(loaded loadedContextIndex, root string, changed []string, refs []scip.Reference, depth int) (AffectedReport, error) {
	return traceAffectedWithSCIP(loaded, root, changed, refs, depth, automaticSCIPProvider())
}

func traceAffectedWithSCIP(loaded loadedContextIndex, root string, changed []string, refs []scip.Reference, depth int, provider scipProvider) (AffectedReport, error) {
	report := AffectedReport{Health: loaded.Health, Dependents: []Dependency{}, Projects: []string{}, Tests: []string{}}
	prefix, err := filepath.Rel(loaded.ScopeRoot, root)
	if err != nil || !filepath.IsLocal(prefix) {
		return report, fmt.Errorf("root outside index")
	}
	if prefix == "." {
		prefix = ""
	} else {
		prefix = filepath.ToSlash(prefix) + "/"
	}
	g := newImpactGraph(loaded)
	if refs != nil {
		report.SCIP = g.addReferences(prefix, refs)
	} else {
		report.SCIP = addAutomaticImpactReferences(g, loaded, root, provider)
	}
	seen := map[string]bool{}
	for _, raw := range changed {
		file := filepath.ToSlash(raw)
		if !validImpactPath(file) {
			return report, fmt.Errorf("expected a clean root-relative path: %q", raw)
		}
		file = prefix + file
		if _, ok := g.projects[file]; !ok {
			return report, fmt.Errorf("no indexed facts for %q", raw)
		}
		if !seen[file] {
			report.Changed = append(report.Changed, file)
			seen[file] = true
		}
	}
	sort.Strings(report.Changed)
	frontier := report.Changed
	for hop := 1; len(frontier) > 0; hop++ {
		var next []string
		for _, file := range frontier {
			links := g.incoming[file]
			sort.Slice(links, func(i, j int) bool {
				a, b := links[i], links[j]
				if a.File != b.File {
					return a.File < b.File
				}
				if a.Kind != b.Kind {
					return a.Kind < b.Kind
				}
				if a.Line != b.Line {
					return a.Line < b.Line
				}
				return a.TargetLine < b.TargetLine
			})
			for _, link := range links {
				if seen[link.File] {
					continue
				}
				if hop > depth || len(report.Dependents) >= 500 {
					report.Truncated = true
					continue
				}
				seen[link.File] = true
				link.Depth = hop
				report.Dependents = append(report.Dependents, link)
				next = append(next, link.File)
			}
		}
		frontier = next
	}
	projects := map[string]bool{}
	for file := range seen {
		if g.tests[file] {
			report.Tests = append(report.Tests, file)
		}
		if project := g.projects[file]; project != "" && !projects[project] {
			projects[project] = true
			report.Projects = append(report.Projects, project)
		}
	}
	sort.Strings(report.Tests)
	sort.Strings(report.Projects)
	return report, nil
}
