package agent

import (
	"encoding/json"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gorecodecom/goregraph/internal/pathutil"
	"github.com/gorecodecom/goregraph/internal/scan"
)

const maximumFallbackSourceSections = 3

// attachAdaptiveFallbackEvidence preserves source-backed candidates without
// presenting them as a unique entrypoint or a complete answer to the task.
func attachAdaptiveFallbackEvidence(pack ContextPack, loaded loadedContextIndex, request ContextRequest) (ContextPack, error) {
	return attachAdaptiveCandidateEvidence(pack, loaded, request, false)
}

func attachAdaptiveCandidateEvidence(pack ContextPack, loaded loadedContextIndex, request ContextRequest, namedOnly bool) (ContextPack, error) {
	pack = adaptiveContextMetadata(pack)
	if !namedOnly && pack.FallbackReason != ContextFallbackInsufficientRelevance && pack.FallbackReason != ContextFallbackAmbiguousEntrypoint && pack.FallbackReason != ContextFallbackEvidenceConflict && pack.FallbackReason != ContextFallbackUnsupportedAnalysis {
		return finalizeContextPackWithinBudget(pack, request)
	}
	lowRelevance := !namedOnly && pack.FallbackReason == ContextFallbackInsufficientRelevance
	query := contextPrimaryQuery(request.Query)
	if lowRelevance {
		query = request.Query
	}
	tokens := contextExpandedTokenSet(query)
	queryNames := strings.FieldsFunc(request.Query, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_'
	})
	aliases := contextProjectAliases(loaded.Index.Facts, loaded.Index.Coverage)
	explicitPaths := contextExplicitProjectPaths(request.Query, aliases)
	normalizedQuery := " " + normalizeContextTerm(request.Query) + " "
	for project, names := range aliases {
		allowed := names[:0]
		for _, name := range names {
			if contextAdaptiveProjectAliasAllowed(name, normalizedQuery) {
				allowed = append(allowed, name)
			}
		}
		if len(allowed) == 0 {
			delete(aliases, project)
		} else {
			aliases[project] = allowed
		}
	}
	explicitProjects := contextExplicitProjects(request.Query, aliases)
	for project := range explicitPaths {
		explicitProjects[project] = true
	}
	requestRoot := ""
	scopeRoot := loaded.ScopeRoot
	if lowRelevance {
		// A project name selects scope; it does not establish source relevance.
		literalProjects := map[string]string{}
		for project, names := range aliases {
			for _, name := range names {
				literalProjects[strings.ToLower(name)] = project
			}
		}
		if !loaded.Workspace {
			literalProjects[strings.ToLower(filepath.Base(loaded.ScopeRoot))] = ""
		}
		for _, name := range queryNames {
			project, found := literalProjects[strings.ToLower(name)]
			if !found {
				continue
			}
			if loaded.Workspace {
				explicitProjects[project] = true
			}
			for token := range contextExpandedTokenSet(name) {
				delete(tokens, token)
			}
		}
		for project := range explicitProjects {
			for _, alias := range aliases[project] {
				for token := range contextExpandedTokenSet(alias) {
					delete(tokens, token)
				}
			}
		}
		if !loaded.Workspace {
			for token := range contextExpandedTokenSet(filepath.Base(loaded.ScopeRoot)) {
				delete(tokens, token)
			}
		}
		if loaded.Workspace {
			var err error
			requestRoot, err = pathutil.Resolve(request.Root)
			if err != nil {
				return ContextPack{}, err
			}
			scopeRoot, err = pathutil.Resolve(loaded.ScopeRoot)
			if err != nil {
				return ContextPack{}, err
			}
		}
	}
	for token := range tokens {
		if utf8.RuneCountInString(token) < 4 || contextEndpointGenericDomainToken(token) {
			delete(tokens, token)
		}
	}
	for _, token := range strings.Fields("which what when that this have from with without keep trace explain state current existing provided supplied describe determine behavior behaviour verhalten source sources file files project projects production evidence change changes required deren diese einer eines einen einem nicht sollen sollte welche erkläre nenne behalte vorhandene vorhandenen quellcode quelle quellen") {
		delete(tokens, token)
	}
	requestTokens := contextTokenSet(request.Query)
	storybookRequested := requestTokens["storybook"]
	requestsTests := contextQueryRequestsTests(request.Query)
	requestsFixtures := requestsTests || requestTokens["fixture"] || requestTokens["fixtures"] || requestTokens["testdata"]
	if len(tokens) == 0 && !storybookRequested {
		return finalizeContextPackWithinBudget(pack, request)
	}
	if lowRelevance {
		terms := make([]string, 0, len(tokens))
		for token := range tokens {
			terms = append(terms, token)
		}
		sort.Strings(terms)
		query = strings.Join(terms, " ")
	}
	type evidence struct {
		section  ContextSourceSection
		factID   string
		score    int
		changed  bool
		priority int
	}
	byPath := map[string]evidence{}
	files := map[string]sourceFile{}
	literalNames := map[string]bool{}
	for _, name := range queryNames {
		literalNames[strings.ToLower(name)] = true
	}
	storyPriorities := map[string]int{}
	assetPriorities := associatedAssetEvidencePriorities(loaded.Index, request.Query, literalNames)
	storyRequested := contextQueryRequestsStorySources(request.Query)
	sourceLimit := maximumFallbackSourceSections
	ranked := rankContextFactsForPrimaryQuery(loaded.Index.Facts, request.Query, query)
	exactCandidates := map[string]bool{}
	for _, item := range ranked {
		if item.exactClass > 0 || len(contextTokens(item.fact.Name)) > 1 && literalNames[strings.ToLower(item.fact.Name)] {
			exactCandidates[item.fact.ID] = true
		}
	}
	if storybookRequested {
		// Configuration evidence can be requested in a later sentence. Keep the
		// production ranking intact and recover only these explicit file candidates.
		var configurations []scan.AgentContextFactRecord
		for _, fact := range loaded.Index.Facts {
			if fact.Kind == "configuration" && scan.IsStorybookConfigurationSource(fact.File) {
				configurations = append(configurations, fact)
			}
		}
		ranked = append(rankContextFacts(configurations, "storybook"), ranked...)
	}
	if storyRequested {
		stories, priorities := storybookFallbackStoryCandidates(loaded, request.Query, files)
		storyPriorities = priorities
		ranked = append(stories, ranked...)
		sourceLimit = maximumStorybookFallbackSourceSections
	}
	seen := map[string]bool{}
	for _, item := range ranked {
		if lowRelevance && !exactCandidates[item.fact.ID] {
			// A generic term overlap in a fixture is not production evidence.
			path := "/" + strings.ToLower(filepath.ToSlash(item.fact.File))
			if !requestsFixtures && strings.Contains(path, "/testdata/") {
				continue
			}
			if len(exactCandidates) > 0 {
				continue
			}
			project := normalizeContextProject(item.fact.Project)
			if len(explicitProjects) > 0 {
				if !explicitProjects[project] {
					continue
				}
			} else if loaded.Workspace && !pathIsWithin(requestRoot, filepath.Join(scopeRoot, filepath.FromSlash(item.fact.Project), filepath.FromSlash(item.fact.File))) {
				continue
			}
		}
		if seen[item.fact.ID] {
			continue
		}
		if len(seen) == maxContextSourceSearchHandlers {
			break
		}
		fact := item.fact
		if namedOnly && assetPriorities[fact.ID] == 0 && (!(strings.HasSuffix(strings.ToLower(fact.File), ".cs") || strings.HasSuffix(strings.ToLower(fact.File), ".swift")) || !literalNames[strings.ToLower(fact.Name)]) {
			continue
		}
		alreadyRead := false
		for _, section := range pack.SourceSections {
			if section.Path == fact.File && normalizeContextProject(section.Project) == normalizeContextProject(fact.Project) {
				alreadyRead = true
				break
			}
		}
		if alreadyRead {
			continue
		}
		seen[fact.ID] = true
		if storyRequested && storyPriorities[fact.ID] == 0 && !(fact.Kind == "configuration" && scan.IsStorybookConfigurationSource(fact.File)) {
			continue
		}
		if fact.Kind == "storybook_story" && storyPriorities[fact.ID] == 0 {
			continue
		}
		if fact.Kind == "configuration" && scan.IsStorybookConfigurationSource(fact.File) && !storybookRequested {
			continue
		}
		if fact.File == "" || fact.Line <= 0 || contextFactUsesTestSource(fact) && !requestsTests && storyPriorities[fact.ID] == 0 {
			continue
		}
		candidate := sourceCandidate{FactID: fact.ID, Project: fact.Project, Path: fact.File, StartLine: fact.Line,
			EndLine: fact.EndLine, Kind: fact.Kind, Name: fact.Name, Qualified: fact.Qualified, Role: "candidate"}
		path, err := resolveSourcePath(loaded, candidate)
		if err != nil {
			continue
		}
		file, found := files[path]
		if !found {
			if len(files) == maxContextSourceSearchFiles {
				continue
			}
			file, err = readSourceFile(path)
			files[path] = file
			if err != nil {
				continue
			}
		}
		if reason := assetExportDependencyFallback(loaded, candidate, file); reason != "" {
			pack.FallbackRequired = true
			pack.FallbackReason = reason
			if pack.Health != nil {
				pack.Health.Freshness = "stale"
			}
			pack.Uncertainties = append(pack.Uncertainties, ContextUncertainty{Scope: "asset_export", Reason: "The export source changed or cannot be verified. Exported object and geometry evidence is withheld; generate a new export explicitly."})
			continue
		}
		section, err := renderSourceCandidate(candidate, file, "declaration_body")
		if err != nil && (strings.HasSuffix(strings.ToLower(candidate.Path), ".cs") || strings.HasSuffix(strings.ToLower(candidate.Path), ".swift")) && literalNames[strings.ToLower(fact.Name)] {
			section, err = renderSourceCandidate(candidate, file, "focused")
		}
		if err != nil && contextAssetSource(candidate.Path) {
			section, err = renderSourceCandidate(candidate, file, "focused")
		}
		if err != nil {
			continue
		}
		attachSourceReadReceipt(&section, file)
		contentTokens := contextExpandedTokenSet(section.Content)
		identityTokens := contextExpandedTokenSet(strings.Join([]string{fact.Name, fact.Qualified, fact.File}, " "))
		score := max(storyPriorities[fact.ID], assetPriorities[fact.ID])
		if namedOnly && literalNames[strings.ToLower(fact.Name)] {
			score++
		}
		if storybookRequested && fact.Kind == "configuration" && scan.IsStorybookConfigurationSource(fact.File) {
			score++
		}
		for token := range tokens {
			if contentTokens[token] || identityTokens[token] {
				score++
			}
		}
		if score == 0 {
			continue
		}
		key := normalizeContextProject(fact.Project) + "\x00" + candidate.Path
		priority := max(storyPriorities[fact.ID], assetPriorities[fact.ID])
		if strings.Contains(fact.Qualified, "#sample:") && (literalNames["frame"] || literalNames["frames"]) {
			if at := strings.LastIndex(strings.ToLower(fact.Name), " frame "); at >= 0 && literalNames[strings.ToLower(fact.Name[at+7:])] {
				for _, name := range strings.Fields(strings.ToLower(fact.Name[:at])) {
					if literalNames[name] {
						priority = max(priority, 2)
					}
				}
			}
		}
		if namedOnly || lowRelevance || pack.FallbackReason == ContextFallbackUnsupportedAnalysis {
			priority = max(priority, item.exactClass)
			if literalNames[strings.ToLower(fact.Name)] {
				priority = max(priority, 1)
			}
		}
		previous, found := byPath[key]
		if !found || priority > previous.priority || priority == previous.priority && (score > previous.score || score == previous.score && fact.ID < previous.factID) {
			byPath[key] = evidence{section: section, factID: fact.ID, score: score, changed: adaptiveSourceHashChanged(loaded, candidate, file), priority: priority}
		}
	}
	options := make([]evidence, 0, len(byPath))
	for _, option := range byPath {
		options = append(options, option)
	}
	sort.Slice(options, func(i, j int) bool {
		if options[i].priority != options[j].priority {
			return options[i].priority > options[j].priority
		}
		if options[i].score != options[j].score {
			return options[i].score > options[j].score
		}
		return options[i].factID < options[j].factID
	})
	identities := []string{}
	if namedOnly {
		identities = append(identities, pack.ContextID)
	}
	included := map[string]bool{}
	for _, option := range options {
		if len(pack.SourceSections) >= min(sourceLimit, request.MaxFiles) {
			break
		}
		candidate := cloneContextPack(pack)
		candidate.SourceSections = append(candidate.SourceSections, option.section)
		candidate.SourceCoverage = "partial"
		if namedOnly {
			candidate.Uncertainties = append(candidate.Uncertainties, ContextUncertainty{Scope: "named_source_candidates", Reason: "Explicitly named declarations and their indexed saved-asset links are supplied as source candidates; runtime activation and complete task coverage are not established."})
		}
		if option.changed {
			candidate.FallbackReason = ContextFallbackEvidenceConflict
			if candidate.Health != nil {
				candidate.Health.Freshness = "stale"
			}
			candidate.SourceSections[len(candidate.SourceSections)-1].SourceState = "current_source_changed_since_index"
		}
		if len(pack.SourceSections) == 0 {
			reason := "Query vocabulary occurs in these current declarations; a unique entrypoint, runtime ownership and complete task coverage are not established."
			if storybookRequested {
				reason = "Query vocabulary identifies these current sources; a unique entrypoint, runtime ownership, activation, successful execution and complete task coverage are not established."
			}
			if storyRequested {
				reason += " Story evidence is limited to one indexed story and its direct resolved imports; inclusion by the Storybook configuration is not established."
			}
			candidate.Uncertainties = append(candidate.Uncertainties, ContextUncertainty{
				Scope: "candidate_evidence", Reason: reason,
			})
		}
		fits, err := contextSourcePackFits(candidate, request)
		if err != nil {
			return ContextPack{}, err
		}
		if !fits {
			continue
		}
		pack = candidate
		included[option.factID] = true
		identities = append(identities, fallbackSourceIdentity(option.factID, option.section))
	}
	for _, option := range options {
		if len(pack.SourceOmissions) == maximumContextVerificationRequests {
			break
		}
		if included[option.factID] {
			continue
		}
		candidate := cloneContextPack(pack)
		candidate.SourceOmissions = append(candidate.SourceOmissions, ContextSourceOmission{
			Project: option.section.Project, Path: option.section.Path,
			StartLine: option.section.StartLine, EndLine: option.section.EndLine,
			Role: "candidate", Reason: "additional candidate evidence exceeds the inline source limit",
		})
		candidate = adaptiveContextMetadata(candidate)
		fits, err := contextSourcePackFits(candidate, request)
		if err != nil {
			return ContextPack{}, err
		}
		if fits {
			pack = candidate
			identities = append(identities, fallbackSourceIdentity(option.factID, option.section))
		}
	}
	if pack.ProtocolVersion == AdaptiveV2 && !namedOnly && !storybookRequested &&
		(pack.FallbackReason == ContextFallbackInsufficientRelevance || pack.FallbackReason == ContextFallbackAmbiguousEntrypoint) {
		for _, module := range contextModuleCandidates(loaded, request.Root, tokens) {
			next, accepted, err := tryContextPack(pack, request.BudgetTokens, func(candidate *ContextPack) bool {
				candidate.NavigationCandidates = append(append([]ContextNavigationCandidate(nil), candidate.NavigationCandidates...), module)
				return true
			})
			if err != nil {
				return ContextPack{}, err
			}
			if accepted {
				pack = next
				identities = append(identities, module.Path, module.Purpose, strings.Join(module.MatchedTerms, " "))
			}
		}
	}
	if len(identities) > 0 {
		pack.ContextID = contextIdentityForProtocol(request.ProtocolVersion, pack.Generation, identities, nil, nil)
	}
	if request.PreviousContextID != "" && request.PreviousContextID == pack.ContextID {
		duplicate, err := duplicateContextPack(pack)
		duplicate.FallbackRequired, duplicate.FallbackReason = pack.FallbackRequired, pack.FallbackReason
		if err != nil {
			return ContextPack{}, err
		}
		return finalizeContextPackWithinBudget(duplicate, request)
	}
	return finalizeContextPackWithinBudget(pack, request)
}

func fallbackSourceIdentity(factID string, section ContextSourceSection) string {
	// Keep the path-to-content association intact when the context ID sorts inputs.
	body, _ := json.Marshal(struct {
		FactID  string
		Section ContextSourceSection
	}{factID, section})
	return string(body)
}

func adaptiveSourceHashChanged(loaded loadedContextIndex, candidate sourceCandidate, file sourceFile) bool {
	expected := adaptiveIndexedSourceHash(loaded, candidate)
	return expected != "" && file.Hash != "" && expected != file.Hash
}

func adaptiveIndexedSourceHash(loaded loadedContextIndex, candidate sourceCandidate) string {
	key := contextPackSourceFile(candidate.Path)
	if loaded.Workspace {
		key = path.Join(normalizeContextProject(candidate.Project), key)
	}
	return loaded.Index.SourceHashes[key]
}

func adaptiveSelectedSourceFallbackReason(pack ContextPack, loaded loadedContextIndex) string {
	if len(loaded.Index.SourceHashes) == 0 {
		return ""
	}
	pack = contextPackWithSelectedClientPublicConcerns(pack)
	concerns := contextSourceConcerns(pack, loaded.Index)
	models := contextRequestedDomainModelIDsFromConcerns(pack, loaded.Index, concerns)
	seen := map[string]bool{}
	for _, candidate := range contextSourceCandidatesForConcernsWithModels(pack, loaded.Index, concerns, models) {
		if adaptiveIndexedSourceHash(loaded, candidate) == "" {
			continue
		}
		resolved, err := resolveSourcePath(loaded, candidate)
		if err != nil {
			return ContextFallbackSourceUnreadable
		}
		if seen[resolved] {
			continue
		}
		seen[resolved] = true
		file, err := readSourceFile(resolved)
		if err != nil {
			return ContextFallbackSourceUnreadable
		}
		if adaptiveSourceHashChanged(loaded, candidate, file) {
			return ContextFallbackEvidenceConflict
		}
		if reason := assetExportDependencyFallback(loaded, candidate, file); reason != "" {
			return reason
		}
	}
	return ""
}
