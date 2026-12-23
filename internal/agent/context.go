package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/gorecodecom/goregraph/internal/agentguide"
	"github.com/gorecodecom/goregraph/internal/scan"
)

const (
	DefaultContextBudgetTokens         = 4000
	MinContextBudgetTokens             = 256
	MaxContextBudgetTokens             = 6000
	DefaultContextMetadataBudgetTokens = 1100
	DefaultContextMaxBytes             = 16000
	MaxContextBytes                    = 24000
	MinContextMaxFiles                 = 1
	DefaultContextMaxFiles             = 12
	MaxContextMaxFiles                 = 20
	MaxContextSourceSections           = 12
	MaxContextSourceOmissions          = 3
	MaxContextSourceFileBytes          = 2 * 1024 * 1024
	contextQueryJSONBudgetBytes        = 256
	finalContextBudgetFallbackReason   = "source evidence and final decision metadata exceed the requested budget"
	StrictV1                           = agentguide.StrictV1
	AdaptiveV2                         = agentguide.AdaptiveV2
)

type ContextRequest struct {
	Published         bool   `json:"-"`
	Mode              string `json:"mode,omitempty"`
	Root              string `json:"root,omitempty"`
	Query             string `json:"query"`
	BudgetTokens      int    `json:"budget_tokens,omitempty"`
	MaxFiles          int    `json:"max_files,omitempty"`
	PreviousContextID string `json:"previous_context_id,omitempty"`
	ProtocolVersion   string `json:"protocol_version,omitempty"`
	sourceSearchID    string
	indexCache        *contextIndexCache
	scip              *scipProvider
}

type ContextLocation struct {
	ID          string   `json:"id"`
	Project     string   `json:"project,omitempty"`
	Kind        string   `json:"kind"`
	Label       string   `json:"label"`
	File        string   `json:"file,omitempty"`
	Line        int      `json:"line,omitempty"`
	EndLine     int      `json:"end_line,omitempty"`
	Reason      string   `json:"reason,omitempty"`
	Confidence  string   `json:"confidence,omitempty"`
	EvidenceIDs []string `json:"evidence_ids,omitempty"`
}

type ContextRelationship struct {
	From       string `json:"from"`
	To         string `json:"to"`
	Kind       string `json:"kind"`
	Reason     string `json:"reason,omitempty"`
	Confidence string `json:"confidence,omitempty"`
}

type ContextConcern struct {
	Kind    string `json:"kind"`
	Project string `json:"project,omitempty"`
	Covered bool   `json:"covered"`
	Reason  string `json:"reason,omitempty"`
}

type ContextFile struct {
	Project    string `json:"project,omitempty"`
	Path       string `json:"path"`
	StartLine  int    `json:"start_line,omitempty"`
	EndLine    int    `json:"end_line,omitempty"`
	Role       string `json:"role"`
	Reason     string `json:"reason"`
	Confidence string `json:"confidence,omitempty"`
}

type ContextUncertainty struct {
	Scope  string `json:"scope"`
	Reason string `json:"reason"`
}

type ContextSourceOmission struct {
	Project   string `json:"project,omitempty"`
	Path      string `json:"path"`
	StartLine int    `json:"start_line,omitempty"`
	EndLine   int    `json:"end_line,omitempty"`
	Role      string `json:"role"`
	Reason    string `json:"reason"`
}

// ContextPlanFile identifies existing test evidence for a change plan without
// authorizing a source read.
type ContextPlanFile struct {
	Project string `json:"project,omitempty"`
	Path    string `json:"path"`
	Use     string `json:"use"`
}

// ContextConfigurationResource identifies relevant, value-free Spring
// configuration metadata without authorizing a source read.
type ContextConfigurationResource struct {
	Path    string `json:"path"`
	Profile string `json:"profile"`
}

// ContextConfigurationResourceGroup groups value-free resources that share
// the same project and configuration key identities.
type ContextConfigurationResourceGroup struct {
	Project   string                         `json:"project,omitempty"`
	KeyGroups []string                       `json:"key_groups,omitempty"`
	Resources []ContextConfigurationResource `json:"resources"`
}

// ContextProductionPlanFiles identifies exact existing production files for a
// change plan without authorizing a source read.
type ContextProductionPlanFiles struct {
	Project            string   `json:"project,omitempty"`
	ProviderContract   string   `json:"provider_contract,omitempty"`
	PrimaryPersistence []string `json:"primary_persistence,omitempty"`
}

type ContextEndpointConsumer struct {
	Project        string `json:"project"`
	File           string `json:"file,omitempty"`
	Line           int    `json:"line,omitempty"`
	Authentication string `json:"authentication"`
	Confidence     string `json:"confidence,omitempty"`
}

type ContextEndpoint struct {
	Provider           string                    `json:"provider"`
	HTTPMethod         string                    `json:"http_method"`
	Path               string                    `json:"path"`
	Handler            string                    `json:"handler,omitempty"`
	File               string                    `json:"file,omitempty"`
	Line               int                       `json:"line,omitempty"`
	RequestType        string                    `json:"request_type,omitempty"`
	ResponseType       string                    `json:"response_type,omitempty"`
	Security           string                    `json:"security"`
	SecurityConfidence string                    `json:"security_confidence,omitempty"`
	Consumers          []ContextEndpointConsumer `json:"consumers,omitempty"`
	OmittedConsumers   int                       `json:"omitted_consumers,omitempty"`
	Limitations        []string                  `json:"limitations,omitempty"`
}

type ContextPack struct {
	Watcher                *ContextWatcher               `json:"watcher,omitempty"`
	CallDiagnostics        []scan.GoCallDiagnosticRecord `json:"call_diagnostics,omitempty"`
	Mode                   string                        `json:"mode,omitempty"`
	Review                 []ContextReviewTopic          `json:"review,omitempty"`
	Audit                  *ContextAudit                 `json:"audit,omitempty"`
	Schema                 int                           `json:"schema"`
	Query                  string                        `json:"query"`
	selectionQuery         string
	budgetQuery            string
	Freshness              string                              `json:"freshness,omitempty"`
	ProtocolVersion        string                              `json:"protocol_version,omitempty"`
	Generation             string                              `json:"generation,omitempty"`
	Health                 *scan.ProjectionHealth              `json:"health,omitempty"`
	Confidence             string                              `json:"confidence"`
	FallbackRequired       bool                                `json:"fallback_required"`
	FallbackReason         string                              `json:"fallback_reason,omitempty"`
	Concerns               []ContextConcern                    `json:"concerns,omitempty"`
	Entrypoints            []ContextLocation                   `json:"entrypoints,omitempty"`
	Endpoints              []ContextEndpoint                   `json:"endpoints,omitempty"`
	CallChain              []ContextRelationship               `json:"call_chain,omitempty"`
	Contracts              []ContextLocation                   `json:"contracts,omitempty"`
	Persistence            []ContextLocation                   `json:"persistence,omitempty"`
	Tests                  []ContextLocation                   `json:"tests,omitempty"`
	Files                  []ContextFile                       `json:"files,omitempty"`
	PlanFiles              []ContextPlanFile                   `json:"plan_files,omitempty"`
	ConfigurationResources []ContextConfigurationResourceGroup `json:"configuration_resources,omitempty"`
	ProductionPlanFiles    []ContextProductionPlanFiles        `json:"production_plan_files,omitempty"`
	Uncertainties          []ContextUncertainty                `json:"uncertainties,omitempty"`
	SourceSections         []ContextSourceSection              `json:"source_sections,omitempty"`
	SourceOmissions        []ContextSourceOmission             `json:"source_omissions,omitempty"`
	SourceCoverage         string                              `json:"source_coverage,omitempty"`
	SourceUnrepresented    int                                 `json:"source_unrepresented,omitempty"`
	EstimatedTokens        int                                 `json:"estimated_tokens"`
	BudgetTokens           int                                 `json:"budget_tokens"`
	ContextID              string                              `json:"context_id,omitempty"`
	DuplicateOf            string                              `json:"duplicate_of,omitempty"`
	RetryAllowed           bool                                `json:"retry_allowed"`
	RetryAnchors           []string                            `json:"retry_anchors,omitempty"`
	VerificationRequests   []ContextVerificationRequest        `json:"verification_requests,omitempty"`
	NavigationCandidates   []ContextNavigationCandidate        `json:"navigation_candidates,omitempty"`
	SCIPReferences         []ContextSCIPReference              `json:"scip_references,omitempty"`
	NextRead               *ReadSourceRequest                  `json:"next_read,omitempty"`

	selectedSourceFactIDs []string
	selectedFactIDs       []string
	selectedEdgeIDs       []string
	selectedConcernKeys   []string
}

func BuildContext(request ContextRequest) (ContextPack, error) {
	request, err := normalizeContextRequest(request)
	if err != nil {
		return ContextPack{}, err
	}
	var pack ContextPack
	if request.Published {
		err = scan.WithExistingOutputRead(context.Background(), request.Root, func() error {
			pack, err = buildContext(request)
			return err
		})
		return pack, err
	}
	watcher := inspectContextWatcher(request.Root)
	err = scan.WithOutputRead(context.Background(), request.Root, func() error {
		pack, err = buildContext(request)
		return err
	})
	if err != nil {
		return pack, err
	}
	return attachContextWatcher(pack, watcher)
}

func buildContext(request ContextRequest) (ContextPack, error) {
	loaded, err := loadContextIndex(request)
	if err != nil {
		if request.ProtocolVersion == AdaptiveV2 {
			var loadErr *contextIndexLoadError
			if errors.As(err, &loadErr) {
				return adaptiveContextFailurePack(request, loadErr.code)
			}
		}
		return ContextPack{}, err
	}
	if request.Mode == "audit" {
		return buildAuditContext(loaded, request)
	}
	if request.Mode == "review" {
		pack, err := buildReviewContext(loaded, request)
		if err != nil {
			return pack, err
		}
		return attachAutomaticSCIP(pack, loaded, request)
	}
	loaded, err = scopeProductionIndex(loaded, request)
	if err != nil {
		return ContextPack{}, err
	}
	pack, err := buildProductionContext(loaded, request)
	if err != nil {
		return pack, err
	}
	selected := selectedSemanticDependencies(loaded, pack)
	if len(selected) > 0 {
		verification := loaded
		verification.Index.SemanticDependencies = selected
		if !semanticDependenciesCurrent(verification) {
			if request.ProtocolVersion == AdaptiveV2 {
				return adaptiveContextFailurePack(request, ContextFallbackIndexStale)
			}
			return ContextPack{}, fmt.Errorf("selected semantic source/configuration inputs changed; compiler snapshot requires an explicit new export")
		}
	}
	pack, err = attachContextCallDiagnostics(pack, loaded)
	if err != nil {
		return ContextPack{}, err
	}
	pack, err = attachContextNextRead(pack, loaded, request)
	if err != nil {
		return pack, err
	}
	return attachAutomaticSCIP(pack, loaded, request)
}

func buildProductionContext(loaded loadedContextIndex, request ContextRequest) (ContextPack, error) {
	var err error
	metadataRequest := request
	loaded = withContextSourceSearch(loaded, request.Query)
	metadataRequest.sourceSearchID = loaded.sourceSearchID
	metadataBudget := contextMetadataBudget(request.BudgetTokens)
	publicConcerns := []ContextConcern(nil)
	concernQuery := contextEvidenceQueryForProtocol(request.Query, request.ProtocolVersion)
	if seed, ok := contextConcernPlanningSeed(loaded.Index, request.Query); ok {
		publicConcerns = publicContextConcerns(planContextConcernsWithEvidenceQuery(request.Query, concernQuery, loaded.Index, seed))
		metadataBudget = contextMetadataBudgetForConcerns(request.BudgetTokens, publicConcerns)
		metadataRequest.BudgetTokens = metadataBudget
		var concernTokens int
		var measureErr error
		publicConcerns, concernTokens, measureErr = contextConcernsWithinMetadataBudget(publicConcerns, metadataBudget)
		if measureErr != nil {
			return ContextPack{}, measureErr
		}
		metadataRequest.BudgetTokens -= concernTokens
	} else {
		metadataRequest.BudgetTokens = metadataBudget
	}
	if request.ProtocolVersion == AdaptiveV2 {
		reserve, reserveErr := adaptiveContextHealthReserve(loaded.Health)
		if reserveErr != nil {
			return ContextPack{}, reserveErr
		}
		metadataRequest.BudgetTokens -= reserve
	}
	pack, err := compileContextPack(loaded.Index, metadataRequest)
	if err != nil {
		if request.ProtocolVersion == AdaptiveV2 && errors.Is(err, errContextPackBudget) {
			return adaptiveHealthFallbackPack(loaded.Index, request, "", loaded.Health, ContextFallbackBudgetExhausted)
		}
		return ContextPack{}, err
	}
	pack = applyAdaptiveContextHealth(pack, loaded.Health)
	if len(publicConcerns) > 0 && !pack.FallbackRequired {
		pack.Concerns = publicConcerns
		pack, err = finalizeContextEstimate(pack)
		if err != nil {
			return ContextPack{}, err
		}
		fits, fitErr := contextPackFitsBudget(pack, metadataBudget)
		if fitErr != nil {
			return ContextPack{}, fitErr
		}
		if !fits {
			if request.ProtocolVersion == AdaptiveV2 {
				return adaptiveHealthFallbackPack(loaded.Index, request, "", loaded.Health, ContextFallbackBudgetExhausted)
			}
			return ContextPack{}, fmt.Errorf("required context concerns exceed metadata budget: %w", errContextPackBudget)
		}
	}
	pack.BudgetTokens = request.BudgetTokens
	if request.ProtocolVersion == AdaptiveV2 {
		pack.ContextID = contextIdentityForProtocol(
			request.ProtocolVersion,
			pack.Generation,
			pack.selectedFactIDs,
			pack.selectedEdgeIDs,
			pack.selectedConcernKeys,
		)
	} else {
		pack.ContextID = contextIdentity(
			pack.Freshness,
			pack.selectedFactIDs,
			pack.selectedEdgeIDs,
			pack.selectedConcernKeys,
		)
	}
	if reason := adaptiveHealthFallbackReason(pack); reason != "" {
		fallback, fallbackErr := adaptiveHealthFallbackPack(loaded.Index, request, pack.ContextID, loaded.Health, reason)
		if fallbackErr == nil && reason == ContextFallbackUnsupportedAnalysis && loaded.Health.Integrity == "valid" && loaded.Health.Freshness != "stale" {
			return attachAdaptiveFallbackEvidence(fallback, loaded, request)
		}
		return fallback, fallbackErr
	}
	if request.ProtocolVersion == AdaptiveV2 && !pack.FallbackRequired {
		if reason := adaptiveSelectedSourceFallbackReason(pack, loaded); reason != "" {
			pack, err = fallbackContextPack(loaded.Index, request, reason, nil)
			if err != nil {
				return ContextPack{}, err
			}
			pack = applyAdaptiveContextHealth(pack, loaded.Health)
			pack.Health.Freshness = "stale"
			pack.ContextID = contextIdentityForProtocol(request.ProtocolVersion, pack.Generation, []string{reason}, nil, nil)
		}
	}
	if request.ProtocolVersion == AdaptiveV2 && (pack.FallbackRequired || pack.Confidence == "LOW") {
		return attachAdaptiveFallbackEvidence(pack, loaded, request)
	}
	if request.PreviousContextID != "" && request.PreviousContextID == pack.ContextID {
		return duplicateContextPack(pack)
	}
	if pack.FallbackRequired || pack.Confidence == "LOW" {
		pack.SourceCoverage = "none"
		pack = adaptiveContextMetadata(pack)
		return finalizeContextPackWithinBudget(pack, request)
	}
	pack, err = attachContextSourceWithinFinalBudget(pack, loaded, request)
	if err != nil {
		return ContextPack{}, err
	}
	if request.ProtocolVersion == AdaptiveV2 {
		return attachAdaptiveCandidateEvidence(pack, loaded, request, true)
	}
	return pack, nil
}

func attachContextSourceWithinFinalBudget(
	metadataPack ContextPack,
	loaded loadedContextIndex,
	request ContextRequest,
) (ContextPack, error) {
	sourceRequest := request
	reserve, err := contextFinalDecisionBudgetReserve(metadataPack, loaded.Index)
	if err != nil {
		return ContextPack{}, err
	}
	if reserve > 0 && sourceRequest.BudgetTokens-reserve >= MinContextBudgetTokens {
		sourceRequest.BudgetTokens -= reserve
	}
	var finalUncertainties []ContextUncertainty
	for range 8 {
		pack, err := attachContextSource(metadataPack, loaded, sourceRequest)
		if err != nil &&
			sourceRequest.BudgetTokens == request.BudgetTokens &&
			request.BudgetTokens == MinContextBudgetTokens {
			compact := metadataPack
			compact.Files = nil
			pack, err = attachContextSource(compact, loaded, sourceRequest)
		}
		if err != nil {
			if errors.Is(err, errContextPackBudget) {
				return finalContextBudgetFallback(
					metadataPack,
					loaded.Index,
					request,
					finalUncertainties,
				)
			}
			return ContextPack{}, err
		}

		pack = finalizeContextSourceDecision(pack, loaded.Index)
		pack.RetryAllowed, pack.RetryAnchors = contextRetryPermission(pack, loaded.Index)
		pack = adaptiveContextMetadata(pack)
		pack, err = finalizeContextEstimate(pack)
		if err != nil {
			return ContextPack{}, err
		}
		fits, err := contextSourcePackFits(pack, request)
		if err != nil {
			return ContextPack{}, err
		}
		if fits {
			return pack, nil
		}
		packWithoutOptionalNavigation, navigationHandled, navigationErr :=
			fitInferredConfigurationNavigationWithinBudget(pack, loaded.Index, request)
		if navigationErr != nil {
			return ContextPack{}, navigationErr
		}
		if navigationHandled {
			return packWithoutOptionalNavigation, nil
		}
		finalUncertainties = append([]ContextUncertainty(nil), pack.Uncertainties...)

		reduction, err := contextFinalDecisionBudgetReduction(pack, request)
		if err != nil {
			return ContextPack{}, err
		}
		nextBudget := sourceRequest.BudgetTokens - reduction
		if nextBudget < MinContextBudgetTokens || nextBudget >= sourceRequest.BudgetTokens {
			break
		}
		sourceRequest.BudgetTokens = nextBudget
	}
	return finalContextBudgetFallback(
		metadataPack,
		loaded.Index,
		request,
		finalUncertainties,
	)
}

func contextFinalDecisionBudgetReserve(
	pack ContextPack,
	index scan.AgentContextIndexRecord,
) (int, error) {
	before, err := contextBudgetView(pack)
	if err != nil {
		return 0, err
	}
	probe := cloneContextPack(pack)
	for concernIndex := range probe.Concerns {
		probe.Concerns[concernIndex].Covered = true
	}
	probe = finalizeContextSourceDecision(probe, index)
	probe = contextPlanFileReserveView(pack, probe)
	after, err := contextBudgetView(probe)
	if err != nil {
		return 0, err
	}
	reserve := after.EstimatedTokens - before.EstimatedTokens
	beforeBody, err := json.Marshal(before)
	if err != nil {
		return 0, err
	}
	afterBody, err := json.Marshal(after)
	if err != nil {
		return 0, err
	}
	if byteReserve := (len(afterBody) - len(beforeBody) + 3) / 4; byteReserve > reserve {
		reserve = byteReserve
	}
	if reserve > 0 {
		reserve++
	}
	return reserve, nil
}

func contextFinalDecisionBudgetReduction(
	pack ContextPack,
	request ContextRequest,
) (int, error) {
	view, err := contextBudgetView(pack)
	if err != nil {
		return 0, err
	}
	reduction := view.EstimatedTokens - request.BudgetTokens
	body, err := json.Marshal(view)
	if err != nil {
		return 0, err
	}
	if byteReduction := (len(body) - contextByteBudget(request.BudgetTokens) + 3) / 4; byteReduction > reduction {
		reduction = byteReduction
	}
	if reduction < 1 {
		reduction = 1
	}
	return reduction, nil
}

func finalContextBudgetFallback(
	metadataPack ContextPack,
	index scan.AgentContextIndexRecord,
	request ContextRequest,
	uncertainties []ContextUncertainty,
) (ContextPack, error) {
	pack := cloneContextPack(metadataPack)
	pack.FallbackRequired = true
	pack.FallbackReason = finalContextBudgetFallbackReason
	pack.SourceCoverage = "none"
	pack.SourceSections = nil
	pack.SourceOmissions = nil
	pack.SourceUnrepresented = 0
	pack.RetryAllowed = false
	pack.RetryAnchors = nil
	for _, uncertainty := range uncertainties {
		if len(pack.Uncertainties) >= maximumContextUncertainty {
			break
		}
		if contextUncertaintyExists(pack.Uncertainties, uncertainty.Scope, uncertainty.Reason) {
			continue
		}
		pack.Uncertainties = append(pack.Uncertainties, uncertainty)
	}
	pack, err := finalizeContextPackWithinBudget(pack, request)
	if err == nil {
		return pack, nil
	}
	if !errors.Is(err, errContextPackBudget) {
		return ContextPack{}, err
	}

	pack, err = fallbackContextPack(
		index,
		request,
		finalContextBudgetFallbackReason,
		uncertainties,
	)
	if err != nil {
		return ContextPack{}, err
	}
	pack.ContextID = metadataPack.ContextID
	return finalizeContextPackWithinBudget(pack, request)
}

func finalizeContextSourceDecision(
	pack ContextPack,
	index scan.AgentContextIndexRecord,
) ContextPack {
	pack.ConfigurationResources = contextConfigurationResources(pack, index)
	pack.PlanFiles = contextPlanFiles(pack, index)
	pack.ProductionPlanFiles = contextProductionPlanFiles(pack, index)
	pack = compactContextPlanFileInventory(pack)
	for _, concern := range pack.Concerns {
		if concern.Covered {
			continue
		}
		switch normalizedContextConcernKind(concern.Kind) {
		case contextConcernEntrypoint, contextConcernPrimaryPath:
			pack.FallbackRequired = true
		}
	}
	decisionGaps := make([]ContextUncertainty, 0, maximumContextUncertainty)
	if gap := contextRequestedContractGap(pack, index); gap != nil {
		decisionGaps = append(decisionGaps, *gap)
	}
	decisionGaps = append(decisionGaps, contextDependentPersistenceGaps(pack, index)...)
	if gap := contextMissingTransitionOrderingGap(pack); gap != nil {
		decisionGaps = append(decisionGaps, *gap)
	}
	pack.Uncertainties = prioritizeContextDecisionGaps(decisionGaps, pack.Uncertainties)
	if len(pack.Uncertainties) > 1 {
		sort.Slice(pack.Uncertainties, func(left, right int) bool {
			if pack.Uncertainties[left].Scope != pack.Uncertainties[right].Scope {
				return pack.Uncertainties[left].Scope < pack.Uncertainties[right].Scope
			}
			return pack.Uncertainties[left].Reason < pack.Uncertainties[right].Reason
		})
	}
	return pack
}

func contextMissingTransitionOrderingGap(pack ContextPack) *ContextUncertainty {
	if len(pack.SourceSections) == 0 ||
		!contextQueryPlansMissingTransition(contextSelectionQuery(pack)) {
		return nil
	}
	projects := make(map[string]bool)
	addProject := func(project string) {
		if project = normalizeContextProject(project); project != "" {
			projects[project] = true
		}
	}
	for _, entrypoint := range pack.Entrypoints {
		addProject(entrypoint.Project)
	}
	for _, endpoint := range pack.Endpoints {
		addProject(endpoint.Provider)
		for _, consumer := range endpoint.Consumers {
			addProject(consumer.Project)
		}
	}
	for _, contract := range pack.Contracts {
		addProject(contract.Project)
	}
	for _, concern := range pack.Concerns {
		addProject(concern.Project)
	}
	if len(projects) < 2 {
		return nil
	}
	return &ContextUncertainty{
		Scope:  "cross_service_ordering",
		Reason: "source evidence does not decide whether the remote or local mutation runs first; either order risks inconsistent state without an explicit compensation policy",
	}
}

func contextRequestedContractGap(
	pack ContextPack,
	index scan.AgentContextIndexRecord,
) *ContextUncertainty {
	query := contextSelectionQuery(pack)
	if !contextQueryRequestsMissingContract(query) {
		return nil
	}
	contractCovered := false
	for _, concern := range pack.Concerns {
		if normalizedContextConcernKind(concern.Kind) == contextConcernHTTPContract && concern.Covered {
			contractCovered = true
			break
		}
	}
	if !contractCovered || len(pack.Contracts) == 0 {
		return nil
	}
	method := contextRequestedHTTPMethod(query)
	if method == "" && len(pack.Endpoints) == 1 {
		method = strings.ToUpper(strings.TrimSpace(pack.Endpoints[0].HTTPMethod))
	}
	if method == "" {
		return nil
	}
	selectedContracts := contextLocationIDs(pack.Contracts)
	primaryProjects := make(map[string]bool, len(pack.Endpoints))
	for _, endpoint := range pack.Endpoints {
		primaryProjects[normalizeContextProject(endpoint.Provider)] = true
	}
	for _, fact := range index.Facts {
		if normalizedContextConcernKind(fact.Kind) != contextConcernHTTPContract {
			continue
		}
		if primaryProjects[normalizeContextProject(fact.Project)] && !selectedContracts[fact.ID] {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(fact.HTTPMethod), method) &&
			contextRetryFactMatchesAction(fact, index, query) &&
			(selectedContracts[fact.ID] || contextContractDomainScore(fact, query) >= 2) {
			return nil
		}
	}
	return &ContextUncertainty{
		Scope:  "requested_http_contract",
		Reason: "no indexed HTTP contract matches the requested operation; included contracts are adjacent current implementation evidence",
	}
}

func contextQueryRequestsMissingContract(query string) bool {
	lower := strings.ToLower(query)
	if !contextQueryRequestsConcern(query, contextConcernHTTPContract) {
		return false
	}
	for _, marker := range []string{
		"missing", "absent", "future contract", "required contract",
		"fehlend", "zukünftig", "künftig", "benötigt",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func contextQueryPlansMissingTransition(query string) bool {
	if contextQueryRequestsMissingContract(query) {
		return true
	}
	if !contextQueryRequestsConcern(query, contextConcernHTTPContract) {
		return false
	}
	lower := strings.ToLower(query)
	for _, marker := range []string{
		"new call chain", "new invocation chain",
		"neue aufrufkette", "neuen aufrufkette",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func contextContractDomainScore(fact scan.AgentContextFactRecord, query string) int {
	queryTokens := contextConcernDomainQueryTokens(contextExpandedTokenSet(query))
	for _, generic := range []string{
		"current", "id", "internal", "missing", "path", "related", "required",
		"service", "services",
	} {
		delete(queryTokens, generic)
	}
	for token := range queryTokens {
		if contextEndpointGenericDomainToken(token) ||
			len(contextActionFamilies(token, "")) > 0 {
			delete(queryTokens, token)
		}
	}
	factTokens := contextExpandedTokenSet(strings.Join([]string{
		fact.Name,
		fact.Qualified,
		fact.Search,
		fact.HTTPMethod,
		fact.Path,
	}, " "))
	score := 0
	for token := range queryTokens {
		if factTokens[token] {
			score++
		}
	}
	return score
}

func contextRequestedHTTPMethod(query string) string {
	for _, anchor := range contextQueryAnchors(contextPrimaryQuery(query)) {
		fields := strings.Fields(anchor)
		if len(fields) >= 2 && contextHTTPVerbs[strings.ToUpper(fields[0])] {
			return strings.ToUpper(fields[0])
		}
	}
	return ""
}

func contextUncertaintyExists(
	uncertainties []ContextUncertainty,
	scope string,
	reason string,
) bool {
	for _, uncertainty := range uncertainties {
		if uncertainty.Scope == scope && uncertainty.Reason == reason {
			return true
		}
	}
	return false
}

func contextIdentity(freshness string, factIDs, edgeIDs, concernKeys []string) string {
	identity := struct {
		Freshness   string   `json:"freshness"`
		FactIDs     []string `json:"fact_ids"`
		EdgeIDs     []string `json:"edge_ids"`
		ConcernKeys []string `json:"concern_keys"`
	}{
		Freshness:   strings.TrimSpace(freshness),
		FactIDs:     orderedContextIdentityValues(factIDs),
		EdgeIDs:     orderedContextIdentityValues(edgeIDs),
		ConcernKeys: orderedContextIdentityValues(concernKeys),
	}
	body, _ := json.Marshal(identity)
	digest := sha256.Sum256(body)
	return hex.EncodeToString(digest[:12])
}

func contextIdentityForProtocol(
	protocol string,
	generation string,
	factIDs, edgeIDs, concernKeys []string,
) string {
	identity := struct {
		Protocol    string   `json:"protocol"`
		Generation  string   `json:"generation"`
		FactIDs     []string `json:"fact_ids"`
		EdgeIDs     []string `json:"edge_ids"`
		ConcernKeys []string `json:"concern_keys"`
	}{
		Protocol:    strings.TrimSpace(protocol),
		Generation:  strings.TrimSpace(generation),
		FactIDs:     orderedContextIdentityValues(factIDs),
		EdgeIDs:     orderedContextIdentityValues(edgeIDs),
		ConcernKeys: orderedContextIdentityValues(concernKeys),
	}
	body, _ := json.Marshal(identity)
	digest := sha256.Sum256(body)
	return hex.EncodeToString(digest[:12])
}

func orderedContextIdentityValues(values []string) []string {
	ordered := make([]string, 0, len(values))
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			ordered = append(ordered, value)
		}
	}
	sort.Strings(ordered)
	result := ordered[:0]
	for _, value := range ordered {
		if len(result) > 0 && result[len(result)-1] == value {
			continue
		}
		result = append(result, value)
	}
	return result
}

func duplicateContextPack(pack ContextPack) (ContextPack, error) {
	duplicate := ContextPack{
		Schema:                pack.Schema,
		Freshness:             pack.Freshness,
		ProtocolVersion:       pack.ProtocolVersion,
		Generation:            pack.Generation,
		Health:                pack.Health,
		Confidence:            pack.Confidence,
		ContextID:             pack.ContextID,
		DuplicateOf:           pack.ContextID,
		BudgetTokens:          pack.BudgetTokens,
		selectedFactIDs:       append([]string(nil), pack.selectedFactIDs...),
		selectedSourceFactIDs: append([]string(nil), pack.selectedSourceFactIDs...),
		selectedEdgeIDs:       append([]string(nil), pack.selectedEdgeIDs...),
	}
	return finalizeContextEstimate(duplicate)
}

func contextMetadataBudget(total int) int {
	if total < DefaultContextMetadataBudgetTokens {
		return total
	}
	return DefaultContextMetadataBudgetTokens
}

func contextMetadataBudgetForConcerns(total int, concerns []ContextConcern) int {
	base := contextMetadataBudget(total)
	projects := map[string]bool{}
	for _, concern := range concerns {
		if concern.Kind == contextConcernProject {
			if project := normalizeContextProject(concern.Project); project != "" {
				projects[project] = true
			}
		}
	}
	if len(projects) <= 1 || total <= base {
		return base
	}
	expanded := base + (len(projects)-1)*(DefaultContextMetadataBudgetTokens/2)
	maximum := total / 2
	if maximum < base {
		return base
	}
	if expanded > maximum {
		return maximum
	}
	return expanded
}

func contextConcernMetadataTokens(concerns []ContextConcern) (int, error) {
	withoutConcerns, err := json.Marshal(ContextPack{})
	if err != nil {
		return 0, err
	}
	withConcerns, err := json.Marshal(ContextPack{
		Concerns:       concerns,
		SourceCoverage: "complete",
	})
	if err != nil {
		return 0, err
	}
	extraBytes := len(withConcerns) - len(withoutConcerns)
	return (extraBytes+3)/4 + 1, nil
}

func contextConcernsWithinMetadataBudget(
	concerns []ContextConcern,
	metadataBudget int,
) ([]ContextConcern, int, error) {
	selected := corePublicContextConcerns(concerns)
	selectedTokens, err := contextConcernMetadataTokens(selected)
	if err != nil {
		return nil, 0, err
	}
	minimumCompilationBudget := MinContextBudgetTokens - selectedTokens
	for _, concern := range concerns {
		if concern.Kind == contextConcernEntrypoint || concern.Kind == contextConcernPrimaryPath {
			continue
		}
		candidate := append(append([]ContextConcern(nil), selected...), concern)
		candidateTokens, measureErr := contextConcernMetadataTokens(candidate)
		if measureErr != nil {
			return nil, 0, measureErr
		}
		if metadataBudget-candidateTokens < minimumCompilationBudget {
			continue
		}
		selected = candidate
		selectedTokens = candidateTokens
	}
	return selected, selectedTokens, nil
}

func contextByteBudget(tokens int) int {
	bytes := tokens * 4
	if bytes > MaxContextBytes {
		return MaxContextBytes
	}
	return bytes
}

func normalizeContextRequest(request ContextRequest) (ContextRequest, error) {
	if request.Mode != "" && request.Mode != "audit" && request.Mode != "review" {
		return ContextRequest{}, fmt.Errorf("context mode must be audit, review, or omitted")
	}
	if strings.TrimSpace(request.Root) == "" {
		request.Root = "."
	}
	request.Query = strings.TrimSpace(request.Query)
	if request.Query == "" {
		return ContextRequest{}, fmt.Errorf("context query is required")
	}
	if request.MaxFiles == 0 {
		request.MaxFiles = DefaultContextMaxFiles
	}
	if request.ProtocolVersion == "" {
		request.ProtocolVersion = StrictV1
	}
	if _, err := agentguide.Instruction(request.ProtocolVersion); err != nil {
		return ContextRequest{}, fmt.Errorf("context protocol must be %q or %q", StrictV1, AdaptiveV2)
	}
	if request.BudgetTokens == 0 {
		request.BudgetTokens = defaultBudgetForContext(request)
	}
	if request.BudgetTokens < MinContextBudgetTokens || request.BudgetTokens > MaxContextBudgetTokens {
		return ContextRequest{}, fmt.Errorf(
			"budget-tokens must be between %d and %d",
			MinContextBudgetTokens,
			MaxContextBudgetTokens,
		)
	}
	if request.MaxFiles < MinContextMaxFiles || request.MaxFiles > MaxContextMaxFiles {
		return ContextRequest{}, fmt.Errorf(
			"max-files must be between %d and %d",
			MinContextMaxFiles,
			MaxContextMaxFiles,
		)
	}
	return request, nil
}

func defaultBudgetForContext(request ContextRequest) int {
	if request.ProtocolVersion != AdaptiveV2 || request.Mode != "" || request.PreviousContextID != "" {
		return DefaultContextBudgetTokens
	}
	// Reserve smaller budgets for a single anchored question. Planning and
	// unanchored queries retain the normal allowance for related evidence.
	words := strings.Fields(strings.ToLower(request.Query))
	if len(words) < 2 || len(words) > 12 || len(contextQueryAnchors(request.Query)) != 1 {
		return DefaultContextBudgetTokens
	}
	for _, word := range words {
		switch strings.Trim(word, ",;?!") {
		case "and", "or", "und", "oder":
			return DefaultContextBudgetTokens
		}
	}
	switch words[0] {
	case "where", "wo":
		return 800
	case "why", "warum", "wieso", "weshalb":
		return 1600
	default:
		return DefaultContextBudgetTokens
	}
}

func EstimateContextTokens(value any) (int, error) {
	body, err := json.Marshal(value)
	if err != nil {
		return 0, err
	}
	runes := utf8.RuneCount(body)
	return (runes + 3) / 4, nil
}

func finalizeContextEstimate(pack ContextPack) (ContextPack, error) {
	for range 12 {
		estimate, err := EstimateContextTokens(pack)
		if err != nil {
			return ContextPack{}, err
		}
		if estimate == pack.EstimatedTokens {
			return pack, nil
		}
		pack.EstimatedTokens = estimate
	}
	return ContextPack{}, fmt.Errorf("context token estimate did not converge")
}

func newContextEnvelope(index scan.AgentContextIndexRecord, request ContextRequest) (ContextPack, error) {
	freshness := strings.TrimSpace(index.Generated)
	if freshness == "" {
		freshness = "unknown"
	}
	publicQuery, compacted := compactContextQuery(request.Query)
	budgetQuery := publicQuery
	if compacted {
		budgetQuery = contextQueryBudgetPlaceholder()
	}
	envelope := ContextPack{
		Schema:         scan.SchemaVersion,
		Query:          publicQuery,
		selectionQuery: request.Query,
		budgetQuery:    budgetQuery,
		Freshness:      freshness,
		Confidence:     "LOW",
		BudgetTokens:   request.BudgetTokens,
	}
	if request.ProtocolVersion == AdaptiveV2 {
		envelope.ProtocolVersion = AdaptiveV2
	}
	pack, err := finalizeContextEstimate(envelope)
	if err != nil {
		return ContextPack{}, err
	}
	fits, err := contextPackFitsBudget(pack, request.BudgetTokens)
	if err != nil {
		return ContextPack{}, err
	}
	if !fits {
		return ContextPack{}, fmt.Errorf(
			"context envelope exceeds budget %d: %w",
			request.BudgetTokens,
			errContextPackBudget,
		)
	}
	return pack, nil
}

func compactContextQuery(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if contextQueryFitsPublicBudget(value) {
		return value, false
	}
	if primary := contextPrimaryQuery(value); primary != "" {
		value = strings.TrimSpace(primary)
	}
	if contextQueryFitsPublicBudget(value) {
		return value, true
	}
	runes := []rune(value)
	maximumPrefix := len(runes)
	if maximumPrefix >= maximumContextQueryAnchorRunes {
		maximumPrefix = maximumContextQueryAnchorRunes - 1
	}
	for length := maximumPrefix; length >= 0; length-- {
		candidate := string(runes[:length]) + "…"
		if contextQueryFitsPublicBudget(candidate) {
			return candidate, true
		}
	}
	return "…", true
}

func contextQueryFitsPublicBudget(value string) bool {
	if len([]rune(value)) > maximumContextQueryAnchorRunes {
		return false
	}
	body, err := json.Marshal(value)
	return err == nil && len(body) <= contextQueryJSONBudgetBytes
}

// contextQueryJSONBudgetBytes includes JSON quotes and escaping. Reserving that
// payload keeps the mandatory Context Pack envelope safe at the 1024-byte minimum.
func contextQueryBudgetPlaceholder() string {
	return strings.Repeat("x", contextQueryJSONBudgetBytes-2)
}

func contextSelectionQuery(pack ContextPack) string {
	if strings.TrimSpace(pack.selectionQuery) != "" {
		return pack.selectionQuery
	}
	return pack.Query
}

func contextEvidenceSelectionQuery(pack ContextPack) string {
	return contextEvidenceQueryForProtocol(contextSelectionQuery(pack), pack.ProtocolVersion)
}

func contextBudgetView(pack ContextPack) (ContextPack, error) {
	view := pack
	if pack.budgetQuery != "" {
		view.Query = pack.budgetQuery
	}
	return finalizeContextEstimate(view)
}

func fallbackContextPack(
	index scan.AgentContextIndexRecord,
	request ContextRequest,
	reason string,
	uncertainties []ContextUncertainty,
) (ContextPack, error) {
	pack, err := newContextEnvelope(index, request)
	if err != nil {
		return ContextPack{}, err
	}
	pack.FallbackRequired = true
	pack.FallbackReason = strings.TrimSpace(reason)
	pack.SourceCoverage = "none"
	pack, err = finalizeContextEstimate(pack)
	if err != nil {
		return ContextPack{}, err
	}
	fallbackRequest := request
	if fallbackRequest.BudgetTokens > MinContextBudgetTokens {
		fallbackRequest.BudgetTokens = MinContextBudgetTokens
	}
	fits, err := contextSourcePackFits(pack, fallbackRequest)
	if err != nil {
		return ContextPack{}, err
	}
	if !fits {
		return ContextPack{}, fmt.Errorf("context fallback exceeds the minimum token or byte envelope")
	}
	if len(uncertainties) > 0 {
		candidate := cloneContextPack(pack)
		candidate.Uncertainties = append(candidate.Uncertainties, uncertainties[0])
		candidate, err = finalizeContextEstimate(candidate)
		if err != nil {
			return ContextPack{}, err
		}
		fits, err = contextSourcePackFits(candidate, fallbackRequest)
		if err != nil {
			return ContextPack{}, err
		}
		if fits {
			pack = candidate
		}
	}
	return pack, nil
}
