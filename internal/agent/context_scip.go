package agent

import (
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"github.com/gorecodecom/goregraph/internal/pathutil"
	"github.com/gorecodecom/goregraph/internal/scip"
	"github.com/gorecodecom/goregraph/internal/scipauto"
)

// ContextSCIPReference locates an occurrence and its definition in a current
// compiler index. References are navigation evidence, independent of call flow.
type ContextSCIPReference struct {
	Project        string `json:"project,omitempty"`
	Symbol         string `json:"symbol,omitempty"`
	DefinitionPath string `json:"definition_path"`
	DefinitionLine int    `json:"definition_line"`
	ReferencePath  string `json:"reference_path"`
	ReferenceLine  int    `json:"reference_line"`
}

type scipProvider struct {
	enabled func(string) []string
	current func(string) ([]scip.Reference, scipauto.Status)
}

func automaticSCIPProvider() scipProvider {
	return scipProvider{enabled: scipauto.EnabledProjects, current: scipauto.Current}
}

type indexedSCIPProject struct {
	name string
	root string
}

// Only enabled projects that already occur in the scoped index are eligible.
// In particular, a path advertised by an external artifact cannot add scope.
func indexedSCIPProjects(loaded loadedContextIndex, root string, selected map[string]bool, provider scipProvider) []indexedSCIPProject {
	enabled := provider.enabled(root)
	if len(enabled) == 0 {
		return nil
	}
	scope, err := pathutil.Resolve(loaded.ScopeRoot)
	if err != nil {
		return nil
	}
	requested, err := pathutil.Resolve(root)
	if err != nil || !pathIsWithin(scope, requested) {
		return nil
	}
	projects := map[string]string{}
	for _, fact := range loaded.Index.Facts {
		if !loaded.Workspace {
			projects[scope] = ""
			break
		}
		if selected != nil && !selected[fact.Project] {
			continue
		}
		if fact.Project != "." && !validImpactPath(fact.Project) {
			continue
		}
		dir := filepath.Join(scope, filepath.FromSlash(fact.Project))
		if pathIsWithin(requested, dir) {
			projects[dir] = fact.Project
		}
	}
	var result []indexedSCIPProject
	seen := map[string]bool{}
	for _, dir := range enabled {
		name, ok := projects[dir]
		if !ok || seen[dir] {
			continue
		}
		resolved, err := pathutil.Resolve(dir)
		if err != nil || resolved != dir {
			continue
		}
		seen[dir] = true
		result = append(result, indexedSCIPProject{name: name, root: dir})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].root < result[j].root })
	return result
}

// SCIP can refer to files outside GoreGraph's selected source corpus, including
// dependencies. Retain only known, authorized, regular project files.
func currentIndexedSCIP(loaded loadedContextIndex, project indexedSCIPProject, provider scipProvider, matches func(scip.Reference) bool) []scip.Reference {
	refs, status := provider.current(project.root)
	if status.State != "ready" || len(refs) == 0 {
		return nil
	}
	files := map[string]bool{}
	for _, fact := range loaded.Index.Facts {
		if (!loaded.Workspace || fact.Project == project.name) &&
			validImpactPath(fact.File) && !sourceReadGeneratedPath(fact.File) {
			files[fact.File] = true
		}
	}
	// Entry points and similar files can reference code without declaring a symbol.
	for _, source := range loaded.Index.AuditSources {
		if source.Kind == "code" && (!loaded.Workspace || source.Project == project.name) &&
			validImpactPath(source.File) && !sourceReadGeneratedPath(source.File) {
			files[source.File] = true
		}
	}
	checked := map[string]bool{}
	allowed := func(path string) bool {
		if !files[path] {
			return false
		}
		if valid, known := checked[path]; known {
			return valid
		}
		resolved, err := resolveSourcePath(loaded, sourceCandidate{Project: project.name, Path: path})
		valid := err == nil && pathIsWithin(project.root, resolved)
		checked[path] = valid
		return valid
	}
	var result []scip.Reference
	for _, ref := range refs {
		if matches != nil && !matches(ref) {
			continue
		}
		if ref.DefinitionLine < 1 || ref.ReferenceLine < 1 ||
			!allowed(ref.DefinitionPath) || !allowed(ref.ReferencePath) {
			continue
		}
		result = append(result, ref)
	}
	return result
}

func attachAutomaticSCIP(pack ContextPack, loaded loadedContextIndex, request ContextRequest) (ContextPack, error) {
	provider := automaticSCIPProvider()
	if request.scip != nil {
		provider = *request.scip
	}
	return attachSCIPReferences(pack, loaded, request, provider)
}

const maxContextSCIPReferences = 6

func attachSCIPReferences(pack ContextPack, loaded loadedContextIndex, request ContextRequest, provider scipProvider) (ContextPack, error) {
	if request.Published || request.ProtocolVersion != AdaptiveV2 || request.Mode == "audit" ||
		pack.DuplicateOf != "" || len(pack.SourceSections) == 0 || adaptiveHealthFallbackReason(pack) != "" {
		return pack, nil
	}
	selected := map[string]bool{}
	for _, section := range pack.SourceSections {
		selected[section.Project] = true
	}
	seen := map[ContextSCIPReference]bool{}
	attempted := 0
	for _, project := range indexedSCIPProjects(loaded, request.Root, selected, provider) {
		matches := func(ref scip.Reference) bool {
			return ref.DefinitionPath != ref.ReferencePath &&
				scipIncidentToSection(pack.SourceSections, project, ref, loaded.Workspace)
		}
		for _, ref := range currentIndexedSCIP(loaded, project, provider, matches) {
			link := ContextSCIPReference{
				Project: project.name, DefinitionPath: ref.DefinitionPath, DefinitionLine: ref.DefinitionLine,
				ReferencePath: ref.ReferencePath, ReferenceLine: ref.ReferenceLine,
			}
			if len(ref.Symbol) <= 256 && strings.IndexFunc(ref.Symbol, unicode.IsControl) < 0 {
				link.Symbol = ref.Symbol
			}
			if seen[link] {
				continue
			}
			seen[link] = true
			attempted++
			next := pack
			next.SCIPReferences = append(append([]ContextSCIPReference(nil), pack.SCIPReferences...), link)
			next, err := finalizeContextEstimate(next)
			if err != nil {
				return pack, err
			}
			fits, err := contextSourcePackFits(next, request)
			if err != nil {
				return pack, err
			}
			if fits {
				pack = next
			}
			if len(pack.SCIPReferences) >= maxContextSCIPReferences || attempted >= 2*maxContextSCIPReferences {
				return pack, nil
			}
		}
	}
	return pack, nil
}

func scipIncidentToSection(sections []ContextSourceSection, project indexedSCIPProject, ref scip.Reference, workspace bool) bool {
	for _, section := range sections {
		if workspace && section.Project != project.name {
			continue
		}
		if section.SourceState != "indexed_range_current" && section.SourceState != "relocated_current" {
			continue
		}
		if section.Path == ref.DefinitionPath && ref.DefinitionLine >= section.StartLine && ref.DefinitionLine <= section.EndLine {
			return true
		}
		if section.Path == ref.ReferencePath && ref.ReferenceLine >= section.StartLine && ref.ReferenceLine <= section.EndLine {
			return true
		}
	}
	return false
}

func addAutomaticImpactReferences(g impactGraph, loaded loadedContextIndex, root string, provider scipProvider) *ReferenceSummary {
	var total *ReferenceSummary
	scope, err := pathutil.Resolve(loaded.ScopeRoot)
	if err != nil {
		return nil
	}
	for _, project := range indexedSCIPProjects(loaded, root, nil, provider) {
		refs := currentIndexedSCIP(loaded, project, provider, nil)
		if len(refs) == 0 {
			continue
		}
		relative, err := filepath.Rel(scope, project.root)
		if err != nil || !filepath.IsLocal(relative) {
			continue
		}
		prefix := ""
		if relative != "." {
			prefix = filepath.ToSlash(relative) + "/"
		}
		summary := g.addReferences(prefix, refs)
		if total == nil {
			total = &ReferenceSummary{Freshness: "current"}
		}
		total.Accepted += summary.Accepted
		total.Skipped += summary.Skipped
	}
	return total
}
