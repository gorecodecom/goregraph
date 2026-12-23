package agent

import (
	"path"
	"path/filepath"
	"strings"

	"github.com/gorecodecom/goregraph/internal/scan"
)

// scopeProductionIndex keeps source ranking within the requested workspace subtree,
// plus explicitly named projects and facts linked directly to the selected scope.
func scopeProductionIndex(loaded loadedContextIndex, request ContextRequest) (loadedContextIndex, error) {
	if !loaded.Workspace {
		return loaded, nil
	}
	root, err := filepath.Abs(request.Root)
	if err != nil {
		return loadedContextIndex{}, err
	}
	workspaceRootRequested := filepath.Clean(root) == filepath.Clean(loaded.ScopeRoot)
	if workspaceRootRequested && request.ProtocolVersion != AdaptiveV2 {
		return loaded, nil
	}
	index := loaded.Index
	explicit := map[string]bool{}
	var qualified map[string]int
	query := " " + normalizeContextTerm(request.Query) + " "
	projectAliases := contextProjectAliases(index.Facts, index.Coverage)
	if request.ProtocolVersion == AdaptiveV2 {
		explicit = contextExplicitProjectPaths(request.Query, projectAliases)
		qualified = contextUniqueLanguageAnchors(index.Facts, contextQueryAnchors(request.Query))
	}
	for project, aliases := range projectAliases {
		for _, alias := range aliases {
			if request.ProtocolVersion == AdaptiveV2 && !contextAdaptiveProjectAliasAllowed(alias, query) {
				continue
			}
			if contextQueryContainsProjectPath(request.Query, alias) ||
				(alias != project && strings.Contains(query, " "+alias+" ")) {
				explicit[project] = true
			}
		}
	}
	if workspaceRootRequested && len(explicit) == 0 {
		return loaded, nil
	}
	base := map[string]bool{}
	for _, fact := range index.Facts {
		if qualified[fact.ID] > 0 || explicit[normalizeContextProject(fact.Project)] ||
			(!workspaceRootRequested && fact.Project != "" && !isPortableAbsolutePath(fact.Project) &&
				pathIsWithin(root, filepath.Join(loaded.ScopeRoot, filepath.FromSlash(fact.Project)))) {
			base[fact.ID] = true
		}
	}
	linked := map[string]bool{}
	for _, edge := range index.Edges {
		if !reviewScopeEdge(edge) {
			continue
		}
		if base[edge.FromFactID] {
			linked[edge.ToFactID] = true
		}
		if base[edge.ToFactID] {
			linked[edge.FromFactID] = true
		}
	}
	index.Facts = nil
	index.Edges = nil
	index.Coverage = nil
	projects := map[string]bool{}
	for _, fact := range loaded.Index.Facts {
		if base[fact.ID] || linked[fact.ID] {
			index.Facts = append(index.Facts, fact)
			projects[normalizeContextProject(fact.Project)] = true
		}
	}
	for _, edge := range loaded.Index.Edges {
		if (base[edge.FromFactID] && base[edge.ToFactID]) ||
			(reviewScopeEdge(edge) && ((base[edge.FromFactID] && linked[edge.ToFactID]) ||
				(base[edge.ToFactID] && linked[edge.FromFactID]))) {
			index.Edges = append(index.Edges, edge)
		}
	}
	for _, coverage := range loaded.Index.Coverage {
		if projects[normalizeContextProject(coverage.Project)] {
			index.Coverage = append(index.Coverage, coverage)
		}
	}
	loaded.Index = index
	return loaded, nil
}

// Relative paths select the deepest project they name. A bare engine name
// has no path marker, while ./Unity and Unity/Assets/Game.cs both do.
func contextExplicitProjectPaths(query string, projects map[string][]string) map[string]bool {
	explicit := map[string]bool{}
	for _, token := range contextQueryAnchorTokens(query) {
		raw := strings.ToLower(strings.TrimSuffix(strings.ReplaceAll(token.value, "\\", "/"), "."))
		if !strings.Contains(raw, "/") || !filepath.IsLocal(raw) || isPortableAbsolutePath(raw) {
			continue
		}
		relative := path.Clean(raw)
		if relative == "." {
			continue
		}
		best := ""
		for project := range projects {
			if (project == relative || strings.HasPrefix(relative, project+"/")) && len(project) > len(best) {
				best = project
			}
		}
		if best != "" {
			explicit[best] = true
		}
	}
	return explicit
}

// An engine name alone describes technology. A full path or an explicit
// project reference still lets users select projects named after engines.
func contextAdaptiveProjectAliasAllowed(alias, normalizedQuery string) bool {
	switch alias {
	case "unity", "godot":
		return strings.Contains(normalizedQuery, " project "+alias+" ") ||
			strings.Contains(normalizedQuery, " projekt "+alias+" ")
	default:
		return true
	}
}

func reviewScopeEdge(edge scan.AgentContextEdgeRecord) bool {
	if edge.FromFactID == "" || edge.ToFactID == "" {
		return false
	}
	switch edge.Confidence {
	case string(scan.ConfidenceExact), string(scan.ConfidenceResolved), string(scan.ConfidenceNormalized):
		return edge.Kind == "call" || edge.Kind == "http_contract" || edge.Kind == "reference" || edge.Kind == "import"
	default:
		return false
	}
}
