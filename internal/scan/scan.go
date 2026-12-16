package scan

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gorecodecom/goregraph/internal/config"
	"github.com/gorecodecom/goregraph/internal/gitignore"
	"github.com/gorecodecom/goregraph/internal/outputstore"
)

const (
	ToolName      = "goregraph"
	SchemaVersion = 3
)

// ErrSourceChanged identifies a transient input race, not a failed output write.
var ErrSourceChanged = errors.New("source inputs changed")

var IndexGeneratedFiles = []string{
	"tooling.json",
	"freshness.json",
	"files.json",
	"symbols.json",
	"relations.json",
	"graph.json",
	"symbols-full.json",
	"relations-full.json",
	"graph-full.json",
	"callgraph.json",
	"endpoint-flows.json",
	"test-map.json",
	"routes.json",
	"flows.json",
	"api-contracts.json",
	"api-catalog.json",
	"architecture-capabilities.json",
	"assets.json",
	"service-dependencies.json",
	"frontend-usage.json",
	"contract-matches.json",
	"diagnostics.json",
	"diagnostics-canonical.json",
	"diagnostic-families.json",
	"package-graph.json",
	"maven-graph.json",
	"analyzers.json",
	"evidence.json",
	"capabilities.json",
	"coverage.json",
	"spring.json",
	"audit.json",
	"workspace-contract-matches.json",
	"workspace-feature-flows.json",
	"workspace-feature-dossiers.json",
	"workspace-graph.json",
	"workspace-service-map.json",
	"workspace-endpoint-traces.json",
	"directed-traces.json",
	"data-flows.json",
}

var AgentGeneratedFiles = []string{
	"agent-guide.md",
	"context-index.json",
}

var DashboardGeneratedFiles = []string{
	"workspace.md",
	"endpoints.md",
	"endpoint-flows.md",
	"dependencies.md",
	"callgraph.md",
	"routes.md",
	"flows.md",
	"api-contracts.md",
	"frontend-usage.md",
	"contract-matches.md",
	"potentially-broken-contracts.md",
	"diagnostics.md",
	"workspace-context.md",
	"workspace-contract-matches.md",
	"workspace-feature-flows.md",
	"workspace-feature-dossiers.md",
	"data-flows.md",
	"workspace-map.md",
	"workspace-next-actions.md",
	"frontend-consumers.md",
	"package-graph.md",
	"maven-graph.md",
	"navigation.md",
	"analyzers.md",
	"coverage.md",
	"workspace-summary.md",
	"architecture.md",
	"affected.md",
	"report.md",
	"modules.md",
	"entrypoints.md",
	"test-map.md",
}

var GeneratedFiles = generatedFilesForTarget(BuildTargetAll)

var workspaceSymbolGeneratedFiles = []string{
	"symbol-index.json",
	"symbol-usages.json",
}

func Run(root string, cfg config.Config) (Result, error) {
	return RunBuild(root, cfg, BuildTargetAll)
}

type projectExtractorFunc func(string, config.Config, gitignore.Matcher) (Index, int, error)

var projectExtractor = scanProjectWithOptions

type projectionWriteHookFunc func(scope, projection string) error

var projectionWriteHook projectionWriteHookFunc = func(string, string) error { return nil }

func replaceProjectExtractorForTest(replacement projectExtractorFunc) func() {
	previous := projectExtractor
	projectExtractor = func(_ context.Context, root string, cfg config.Config, matcher gitignore.Matcher, _ BuildOptions) (Index, int, error) {
		return replacement(root, cfg, matcher)
	}
	return func() {
		projectExtractor = previous
	}
}

func replaceProjectionWriteHookForTest(replacement projectionWriteHookFunc) func() {
	previous := projectionWriteHook
	projectionWriteHook = replacement
	return func() {
		projectionWriteHook = previous
	}
}

func RunBuild(root string, cfg config.Config, target BuildTarget) (Result, error) {
	return RunBuildWithOptions(context.Background(), root, cfg, target, DefaultBuildOptions())
}

// RunBuildWithOptions builds a project with cancellation and phase-level progress.
func RunBuildWithOptions(ctx context.Context, root string, cfg config.Config, target BuildTarget, options BuildOptions) (Result, error) {
	if err := options.validate(); err != nil {
		return Result{}, err
	}
	ctx, cancel := budgetContext(ctx, options.ProjectTimeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if err := target.Validate(); err != nil {
		return Result{}, err
	}
	started := time.Now().UTC()
	resolved, err := filepath.Abs(root)
	if err != nil {
		return Result{}, err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return Result{}, err
	}
	if !info.IsDir() {
		return Result{}, fmt.Errorf("scan root %q is not a directory", root)
	}
	output := filepath.Join(resolved, cfg.OutputDir)
	if err := options.requireStagedOutput(output); err != nil {
		return Result{}, err
	}
	out := options.outputRoot(output)
	if legacyGeneratedOutputExists(out) {
		return Result{}, fmt.Errorf("legacy pre-1.3.0 output detected; run `goregraph clean %s --execute` and `goregraph build all %s`", root, root)
	}

	matcher := gitignore.Matcher{}
	if cfg.UseGitignore {
		matcher = gitignore.Load(resolved)
	}

	options.emit("discover", resolved, "", "started", 0, 0, started)
	index, skipped, err := projectExtractor(ctx, resolved, cfg, matcher, options)
	if err != nil {
		return Result{}, err
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	options.emit("resolve", resolved, "", "started", 0, 0, started)
	index.BuildIdentity = CurrentBuildIdentity(cfg, options, index.IgnoreDigest, sourceFingerprint(index.Files))
	sortIndex(&index)
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	currentFiles, currentReport, err := SnapshotProjectFiles(ctx, resolved, cfg)
	if err != nil {
		return Result{}, err
	}
	if index.BuildIdentity.SourceFingerprint != sourceFingerprint(currentFiles) || index.IgnoreDigest != currentReport.IgnoreDigest {
		return Result{}, fmt.Errorf("%w during analysis; retry the build", ErrSourceChanged)
	}
	options.emit("project", resolved, "", "started", 0, 0, started)
	if err := writeOutputsWithOptions(ctx, out, resolved, cfg, index, skipped, started, target, options); err != nil {
		return Result{}, err
	}
	if _, err := ReconcileWorkspaceWithOptions(ctx, resolved, cfg, target, options); err != nil {
		return Result{}, err
	}
	options.emit("publish", resolved, "", "completed", len(index.Files), len(index.Files), started)
	return Result{ScannedFiles: len(index.Files), SkippedFiles: skipped, OutputDir: out, PartialFiles: len(index.AnalysisIssues)}, nil
}

func legacyGeneratedOutputExists(out string) bool {
	for _, name := range []string{"routes.json", "report.md", "workspace-map.html", "context-index.json"} {
		if info, err := os.Stat(filepath.Join(out, name)); err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

func scanProject(root string, cfg config.Config, matcher gitignore.Matcher) (Index, int, error) {
	return scanProjectWithOptions(context.Background(), root, cfg, matcher, DefaultBuildOptions())
}

func scanProjectWithOptions(ctx context.Context, root string, cfg config.Config, matcher gitignore.Matcher, options BuildOptions) (Index, int, error) {
	var index Index
	javaBodies := map[string]string{}
	var csharpSources []csharpSource
	var unityFiles []unityFile
	var swiftSources []swiftSource
	var dartSources []dartSource
	var supplementarySources []supplementarySource
	var exportSources []assetExportSource
	var semanticSources []assetExportSource
	var swiftMetadata []assetExportSource
	semanticBodies := map[string]string{}
	var dotnetFacts ProjectSymbolFacts
	var scriptFacts ProjectSymbolFacts
	skipped := 0
	report, err := walkProjectFiles(ctx, root, cfg, matcher, nil, func(file WalkedFile) error {
		started := time.Now()
		rel := file.Path
		options.emit("extract", root, rel, "started", len(index.Files), 0, started)
		if projectBinaryAssetFile(root, rel) {
			record, err := binaryAssetRecord(ctx, root, file)
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			index.Files = append(index.Files, record)
			return nil
		}
		body, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if errors.Is(err, fs.ErrNotExist) {
			// A file deleted after the walk listed it is absent from the index.
			// RunBuildWithOptions compares inventories again after analysis, so
			// a file that returns cannot be published unnoticed.
			return nil
		}
		if err != nil {
			return fmt.Errorf("read %s: %w", rel, err)
		}
		if int64(len(body)) != file.Size {
			return fmt.Errorf("%w during scan: %s", ErrSourceChanged, rel)
		}
		if isBinary(body) {
			if detectLanguage(rel) == "unity" {
				record := fileRecord(rel, file.Size, body)
				record.Kind = "binary_asset"
				index.Files = append(index.Files, record)
				return nil
			}
			skipped++
			return nil
		}
		record := fileRecord(rel, file.Size, body)
		fileContext, cancel := budgetContext(ctx, options.FileTimeout)
		defer cancel()
		var facts ProjectSymbolFacts
		if record.Language == "javascript" || record.Language == "typescript" {
			facts, err = ExtractScriptSymbolFactsContext(fileContext, record, string(body))
			if err != nil {
				if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
					index.Files = append(index.Files, record)
					index.AnalysisIssues = append(index.AnalysisIssues, AnalysisIssue{File: rel, Reason: "file analysis time budget exceeded"})
					options.emit("extract", root, rel, "partial", len(index.Files), 0, started)
					return nil
				}
				return err
			}
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		text := string(body)
		record.Language = detectSourceLanguage(rel, text)
		index.Files = append(index.Files, record)
		if strings.HasSuffix(rel, ".pbxproj") || filepath.Base(rel) == "Package.swift" {
			swiftMetadata = append(swiftMetadata, assetExportSource{record, text})
		}
		if record.Language == "csharp" || record.Language == "swift" {
			semanticBodies[record.Path] = text
		}
		if strings.HasSuffix(rel, ".goregraph-csharp.json") || strings.HasSuffix(rel, ".goregraph-swift.json") {
			semanticSources = append(semanticSources, assetExportSource{record, text})
		}
		MergeProjectSymbolFacts(&dotnetFacts, extractDotnetMetadata(record, text))
		if strings.HasSuffix(rel, ".goregraph-blender.json") || strings.HasSuffix(rel, ".goregraph-unity.json") {
			exportSources = append(exportSources, assetExportSource{record, text})
		}
		if record.Language == "unity" {
			var parsed unityFile
			var err error
			if isUnityAnimation(record.Path) {
				if index.unityAnimations == nil {
					output := options.outputRoot(filepath.Join(root, cfg.OutputDir))
					index.unityAnimations = readUnityAnimationCache(output)
				}
				parsed, err = index.unityAnimations.parse(ctx, record, text)
			} else {
				parsed, err = parseUnityFile(ctx, record, text)
			}
			if err != nil {
				return err
			}
			unityFiles = append(unityFiles, parsed)
		}
		if source, ok := extractAgentAuditSource(record, text); ok {
			index.AuditSources = append(index.AuditSources, source)
			if notes := extractDashboardToolingObservations(source, text); len(notes) > 0 {
				if index.ToolingObservations == nil {
					index.ToolingObservations = map[string][]DashboardToolingObservation{}
				}
				index.ToolingObservations[record.Path] = notes
			}
		}
		index.AgentContextConfigurationFacts = append(index.AgentContextConfigurationFacts, extractAgentContextConfigurationFacts(record, text)...)
		index.AgentContextStoryFacts = append(index.AgentContextStoryFacts, extractAgentContextStoryFacts(record, text)...)
		if supplementaryLanguage(record.Language) {
			supplementarySources = append(supplementarySources, supplementarySource{record, text})
		} else if record.Language == "dart" {
			source := parseDartSource(record, text)
			dartSources = append(dartSources, source)
			for _, typ := range source.types {
				index.Symbols = append(index.Symbols, SymbolRecord{Name: typ.symbol.Name, Kind: typ.symbol.Kind, File: record.Path, Line: typ.symbol.Line})
			}
		} else if record.Language == "swift" {
			source := parseSwiftSource(record, text)
			swiftSources = append(swiftSources, source)
			for _, typ := range source.types {
				symbol := typ.symbol
				index.Symbols = append(index.Symbols, SymbolRecord{Name: symbol.Name, Kind: symbol.Kind, File: symbol.File, Line: symbol.Line})
			}
		} else if record.Language == "csharp" {
			source := parseCSharpSource(record, text)
			csharpSources = append(csharpSources, source)
			for _, typ := range source.types {
				symbol := typ.symbol
				index.Symbols = append(index.Symbols, SymbolRecord{Name: symbol.Name, Kind: symbol.Kind, File: symbol.File, Line: symbol.Line})
			}
		} else {
			index.Symbols = append(index.Symbols, extractSymbols(record, text)...)
		}
		index.Relations = append(index.Relations, extractRelations(record, text)...)
		if record.Language == "java" {
			source := extractJavaSource(record, text)
			index.JavaSources = append(index.JavaSources, source)
			javaBodies[source.File] = text
		}
		MergeProjectSymbolFacts(&scriptFacts, facts)
		if base := filepath.Base(record.Path); base == "tsconfig.json" || base == "jsconfig.json" {
			if scriptConfig, ok := ExtractScriptResolutionConfig(record.Path, text); ok {
				if index.ScriptConfigs == nil {
					index.ScriptConfigs = map[string]ScriptResolutionConfig{}
				}
				index.ScriptConfigs[record.Path] = scriptConfig
			} else {
				index.scriptConfigLimitations = append(index.scriptConfigLimitations, record.Path+": malformed script resolution config")
			}
		}
		mergeCodeIntelligence(&index.Code, extractCodeIntelligence(record, text))
		index.ArchitectureCapabilities = append(index.ArchitectureCapabilities, extractArchitectureCapabilityFacts(record, text)...)
		mergeWorkspaceIndex(&index.Workspace, extractWorkspaceRecord(record, text))
		options.emit("extract", root, rel, "completed", len(index.Files), 0, started)
		return ctx.Err()
	})
	if index.unityAnimations != nil {
		index.unityAnimations.previous = nil
	}
	skipped -= report.SkippedDirectories
	for _, count := range report.Skipped {
		skipped += count
	}
	if err == nil {
		options.emit("resolve", root, "", "started", 0, 0, time.Now())
		if err := ctx.Err(); err != nil {
			return Index{}, skipped, err
		}
		javaFacts := ExtractJavaProjectSymbolFacts(index.JavaSources, javaBodies, index.Workspace)
		if err := ctx.Err(); err != nil {
			return Index{}, skipped, err
		}
		scriptFacts, err = ResolveScriptSymbolFactsContext(ctx, index.Files, index.Workspace.NodePackages, index.ScriptConfigs, scriptFacts)
		if err != nil {
			return Index{}, skipped, err
		}
		if len(index.scriptConfigLimitations) > 0 {
			for factIndex := range scriptFacts.Declarations {
				scriptFacts.Declarations[factIndex].Coverage = CoveragePartial
				scriptFacts.Declarations[factIndex].Limitations = append([]string(nil), index.scriptConfigLimitations...)
			}
		}
		dotnetFacts = resolveDotnetMetadata(dotnetFacts, unityFiles)
		assignCSharpModules(csharpSources, dotnetFacts)
		index.CSharp = analyzeCSharpProject(csharpSources)
		assignSwiftTargets(swiftSources, swiftMetadata)
		index.Swift = analyzeSwiftProject(swiftSources)
		assignDartPackages(dartSources, index.Workspace.DartPackages)
		index.Dart = analyzeDartProject(dartSources, index.Workspace.DartPackages)
		index.Supplementary = analyzeSupplementarySources(supplementarySources, index.Files, index.Workspace)
		applyLanguageSemanticSources(&index, semanticSources, semanticBodies)
		mergeCodeIntelligence(&index.Code, index.CSharp.code)
		mergeCodeIntelligence(&index.Code, index.Swift.code)
		mergeCodeIntelligence(&index.Code, index.Dart.code)
		mergeCodeIntelligence(&index.Code, index.Supplementary.code)
		index.ArchitectureCapabilities = append(index.ArchitectureCapabilities, index.Swift.capabilities...)
		index.ArchitectureCapabilities = append(index.ArchitectureCapabilities, index.Dart.capabilities...)
		index.ArchitectureCapabilities = append(index.ArchitectureCapabilities, index.Supplementary.capabilities...)
		index.ArchitectureCapabilities = append(index.ArchitectureCapabilities, index.CSharp.capabilities...)
		index.SymbolFacts = javaFacts
		MergeProjectSymbolFacts(&index.SymbolFacts, dotnetFacts)
		MergeProjectSymbolFacts(&index.SymbolFacts, index.CSharp.facts)
		MergeProjectSymbolFacts(&index.SymbolFacts, index.Swift.facts)
		MergeProjectSymbolFacts(&index.SymbolFacts, index.Dart.facts)
		MergeProjectSymbolFacts(&index.SymbolFacts, index.Supplementary.facts)
		MergeProjectSymbolFacts(&index.SymbolFacts, scriptFacts)
		var assetFacts ProjectSymbolFacts
		index.Assets, assetFacts = analyzeUnityAssets(index.Files, unityFiles, index.CSharp.facts, csharpSources)
		MergeProjectSymbolFacts(&index.SymbolFacts, assetFacts)
		exports, exportFacts := analyzeAssetExports(index.Files, exportSources)
		mergeAssetIndex(&index.Assets, exports)
		linkExportedUnityReferences(&index.Assets, &exportFacts)
		MergeProjectSymbolFacts(&index.SymbolFacts, exportFacts)
		index.SymbolFacts = FinalizeProjectSymbolFacts(index.Files, index.Workspace, index.SymbolFacts)
	}
	index.IgnoreDigest = report.IgnoreDigest
	if err == nil {
		err = ctx.Err()
	}
	return index, skipped, err
}

func fileRecord(rel string, size int64, body []byte) FileRecord {
	sum := sha256.Sum256(body)
	return FileRecord{
		Path:     rel,
		Language: detectLanguage(rel),
		Size:     size,
		Hash:     hex.EncodeToString(sum[:]),
		Kind:     detectKind(rel),
	}
}

func sortIndex(index *Index) {
	sortArchitectureCapabilityFacts(index.ArchitectureCapabilities)
	sort.Slice(index.Files, func(i, j int) bool { return index.Files[i].Path < index.Files[j].Path })
	sort.Slice(index.Symbols, func(i, j int) bool {
		if index.Symbols[i].File != index.Symbols[j].File {
			return index.Symbols[i].File < index.Symbols[j].File
		}
		if index.Symbols[i].Line != index.Symbols[j].Line {
			return index.Symbols[i].Line < index.Symbols[j].Line
		}
		if index.Symbols[i].Kind != index.Symbols[j].Kind {
			return index.Symbols[i].Kind < index.Symbols[j].Kind
		}
		return index.Symbols[i].Name < index.Symbols[j].Name
	})
	index.Relations = append(index.Relations, buildTestRelations(index.Files)...)
	index.Relations = append(index.Relations, javaTestRelations(index.JavaSources)...)
	index.Relations = replaceJavaImportRelations(index.Relations, resolveJavaImportRelations(index.JavaSources))
	resolveLocalImportRelations(index)
	sort.Slice(index.Relations, func(i, j int) bool {
		if index.Relations[i].From != index.Relations[j].From {
			return index.Relations[i].From < index.Relations[j].From
		}
		if index.Relations[i].To != index.Relations[j].To {
			return index.Relations[i].To < index.Relations[j].To
		}
		if index.Relations[i].Type != index.Relations[j].Type {
			return index.Relations[i].Type < index.Relations[j].Type
		}
		return index.Relations[i].Line < index.Relations[j].Line
	})
}

func writeOutputs(out, root string, cfg config.Config, index Index, skipped int, started time.Time, target BuildTarget) error {
	return writeOutputsWithContext(context.Background(), out, root, cfg, index, skipped, started, target)
}

func writeOutputsWithContext(ctx context.Context, out, root string, cfg config.Config, index Index, skipped int, started time.Time, target BuildTarget) error {
	return writeOutputsWithOptions(ctx, out, root, cfg, index, skipped, started, target, DefaultBuildOptions())
}

func writeOutputsWithOptions(ctx context.Context, out, root string, cfg config.Config, index Index, skipped int, started time.Time, target BuildTarget, options BuildOptions) error {
	request := outputstore.UpdateRequest{
		Root:    out,
		Observe: options.outputObserver(root, "project"),
		Write: func(stage string) error {
			return writeOutputsStage(ctx, stage, root, cfg, index, skipped, started, target)
		},
		Validate: func(stage string) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := validateGeneratedOutput(stage, target); err != nil {
				return err
			}
			if index.BuildIdentity.SourceFingerprint == "" {
				return nil
			}
			files, report, err := SnapshotProjectFiles(ctx, root, cfg)
			if err != nil {
				return err
			}
			if sourceFingerprint(files) != index.BuildIdentity.SourceFingerprint || report.IgnoreDigest != index.IgnoreDigest {
				return fmt.Errorf("%w during publication; retry the build", ErrSourceChanged)
			}
			return nil
		},
	}
	if len(options.stagedOutputs) > 0 {
		return outputstore.PreparePrivate(ctx, []outputstore.UpdateRequest{request}, nil)
	}
	return outputstore.Update(ctx, request)
}

func writeOutputsStage(ctx context.Context, out, root string, cfg config.Config, index Index, skipped int, started time.Time, target BuildTarget) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	graph := buildGraph(index.Files, index.Symbols, index.Relations)
	springIndex := buildSpringIndex(index.JavaSources)
	callGraph := mergeCallGraphs(buildJavaCallGraph(index.JavaSources), index.CSharp.graph)
	callGraph = mergeCallGraphs(callGraph, index.Swift.graph)
	callGraph = mergeCallGraphs(callGraph, index.Dart.graph)
	callGraph = mergeCallGraphs(callGraph, index.Supplementary.graph)
	bindGoCodePackages(&index.Code, index.Symbols)
	callGraph = mergeCallGraphs(callGraph, buildGenericCallGraph(index.Code))
	linkCallGraphSymbolFacts(&callGraph, index.SymbolFacts)
	index.Relations = append(index.Relations, buildCallRelations(callGraph)...)
	sort.Slice(index.Relations, func(i, j int) bool {
		if index.Relations[i].From != index.Relations[j].From {
			return index.Relations[i].From < index.Relations[j].From
		}
		if index.Relations[i].To != index.Relations[j].To {
			return index.Relations[i].To < index.Relations[j].To
		}
		if index.Relations[i].Type != index.Relations[j].Type {
			return index.Relations[i].Type < index.Relations[j].Type
		}
		return index.Relations[i].Line < index.Relations[j].Line
	})
	graph = buildGraph(index.Files, index.Symbols, index.Relations)
	endpointFlows := buildEndpointFlows(springIndex, callGraph)
	codeFlows := buildCodeFlows(index.Code, springIndex, endpointFlows, callGraph)
	testMap := append(append(buildJavaTestMap(index.JavaSources, springIndex.Endpoints), buildGenericTestMap(index.Code)...), index.CSharp.tests...)
	testMap = append(testMap, index.Swift.tests...)
	testMap = append(testMap, index.Dart.tests...)
	testMap = append(testMap, index.Supplementary.tests...)
	routes := buildCodeRoutes(index.Code, springIndex)
	apiContracts := append([]APIContractRecord(nil), index.Code.APIContracts...)
	apiContracts = append(apiContracts, buildJavaAPIContracts(index.JavaSources)...)
	sortAPIContracts(apiContracts)
	frontendUsage := buildFrontendUsage(index.Code.APIContracts, codeFlows)
	contractMatches := buildContractMatches(apiContracts, routes)
	serviceDependencies := buildServiceDependencies(WorkspaceProjectRecord{}, index.JavaSources)
	diagnostics := buildDiagnostics(routes, contractMatches, endpointFlows, codeFlows, testMap)
	packageGraph := buildPackageGraph(index.Workspace)
	mavenGraph := buildMavenGraph(index.Workspace)
	analyzers := buildAnalyzerInventory(index.Files, index.Workspace)
	prefixAnalyzerOutputPaths(analyzers)
	capabilities := BuildCapabilityInventory(index.Files, index.Workspace, index.ArchitectureCapabilities)
	applyAnalysisIssues(capabilities, index.Files, index.AnalysisIssues)
	coverage := BuildCoverage(index.Files, capabilities)
	legacySymbols := []SymbolRecord{}
	languages := languageMap(index.Files)
	for _, symbol := range index.Symbols {
		if languages[symbol.File] != "csharp" && languages[symbol.File] != "swift" && languages[symbol.File] != "dart" && !supplementaryLanguage(languages[symbol.File]) {
			legacySymbols = append(legacySymbols, symbol)
		}
	}
	richSymbols := dedupeRichSymbolFacts(append(buildRichSymbols(index.Files, legacySymbols), index.SymbolFacts.Declarations...))
	richRelations := dedupeRichRelationFacts(append(buildRichRelations(index.Files, index.Relations), index.SymbolFacts.References...))
	richGraph := buildRichGraph(index.Files, richSymbols, richRelations)
	evidence := LinkEvidenceReferences(filepath.Base(root), index.Files, richSymbols, richRelations, &callGraph, routes, codeFlows, contractMatches)
	canonicalDiagnostics := append(BuildCanonicalDiagnostics(contractMatches, capabilities), canonicalAssetDiagnostics(index.Assets)...)
	diagnosticFamilies := BuildDiagnosticFamilies(filepath.Base(root), canonicalDiagnostics)
	finished := time.Now().UTC()
	apiCatalog := BuildProjectAPICatalog(filepath.Base(root), finished.Format(time.RFC3339), routes, springIndex, apiContracts, capabilities)
	var contextIndex AgentContextIndexRecord
	if target.IncludesAgent() {
		contextIndex = BuildProjectAgentContextIndex(
			filepath.Base(root),
			finished.Format(time.RFC3339),
			routes,
			codeFlows,
			richSymbols,
			richRelations,
			testMap,
			apiContracts,
			evidence,
			capabilities,
		)
		contextIndex.CallDiagnostics = append([]GoCallDiagnosticRecord(nil), callGraph.UnresolvedCalls...)
		for i := range contextIndex.CallDiagnostics {
			contextIndex.CallDiagnostics[i].Project = filepath.Base(root)
		}
		enrichAssetContext(&contextIndex, index.Assets)
		contextIndex = appendAgentContextConfigurationFacts(
			contextIndex,
			filepath.Base(root),
			index.AgentContextConfigurationFacts,
		)
		contextIndex = linkAgentContextContractConfiguration(contextIndex, apiContracts)
		contextIndex = appendAgentContextStoryFacts(contextIndex, filepath.Base(root), index.AgentContextStoryFacts, index.SymbolFacts)
		contextIndex.AuditVersion = 1
		contextIndex.AuditSources = finalizeAgentAuditSources(index.AuditSources, filepath.Base(root))
		contextIndex.SourceHashes = make(map[string]string)
		contextIndex.SemanticDependencies = index.SemanticDependencies
		representedFiles := make(map[string]bool)
		for _, fact := range contextIndex.Facts {
			representedFiles[fact.File] = true
		}
		for _, node := range index.Assets.Nodes {
			if source, ok := node.Properties["source_asset"].(string); ok {
				representedFiles[source] = true
			}
		}
		for _, file := range index.Files {
			if representedFiles[file.Path] && file.Hash != "" {
				contextIndex.SourceHashes[file.Path] = file.Hash
			}
		}
	}
	layout := NewProjectOutputLayout(out)
	previous := readCurrentOutputManifest(layout.Manifest)
	previous.Agent = currentAgentProjectionStatus(layout.Root, previous.Agent)
	previous.Dashboard = validProjectionStatus(layout.Root, previous.Dashboard)
	manifest := OutputManifest{
		BuildIdentity: index.BuildIdentity,
		Tool:          ToolName,
		Schema:        SchemaVersion,
		Scope:         "project",
		OutputDir:     cfg.OutputDir,
		Files:         len(index.Files),
		Skipped:       skipped,
		ProjectRoot:   filepath.Base(root),
		Git:           readGitMetadata(root),
		Index: ProjectionStatus{
			GeneratedAt: finished.Format(time.RFC3339),
			Complete:    true,
			Files:       prefixedGeneratedFiles("index", IndexGeneratedFiles),
		},
		Agent:     previous.Agent,
		Dashboard: previous.Dashboard,
	}
	generation, err := newOutputGeneration()
	if err != nil {
		return err
	}
	manifest.GenerationID = generation
	if target.IncludesAgent() {
		manifest.Agent = ProjectionStatus{
			GeneratedAt: finished.Format(time.RFC3339),
			Complete:    true,
			Files:       prefixedGeneratedFiles("agent", AgentGeneratedFiles),
		}
	}
	if target.IncludesDashboard() {
		manifest.Dashboard = ProjectionStatus{
			GeneratedAt: finished.Format(time.RFC3339),
			Complete:    true,
			Files:       prefixedGeneratedFiles("dashboard", DashboardGeneratedFiles),
		}
	}
	manifest.Index.InputFingerprint = index.BuildIdentity.fingerprint("index")
	if target.IncludesAgent() {
		manifest.Agent.InputFingerprint = index.BuildIdentity.fingerprint("agent")
	}
	if target.IncludesDashboard() {
		manifest.Dashboard.InputFingerprint = index.BuildIdentity.fingerprint("dashboard")
	}
	manifest.Agent.Stale = manifest.Agent.Complete && manifest.Agent.InputFingerprint != index.BuildIdentity.fingerprint("agent")
	manifest.Dashboard.Stale = manifest.Dashboard.Complete && manifest.Dashboard.InputFingerprint != index.BuildIdentity.fingerprint("dashboard")
	freshness := BuildArtifactFreshness(manifest.Schema, finished.Format(time.RFC3339), index.Files, prefixedGeneratedFiles("index", IndexGeneratedFiles))
	manifest.AnalysisCoverage = analysisCoverage(capabilities, index.AnalysisIssues)
	manifest.AnalysisIssues = append([]AnalysisIssue(nil), index.AnalysisIssues...)
	audit := newAuditRecord(root, cfg.OutputDir, started, finished, len(index.Files), skipped, generatedFilesForTarget(target))
	for _, issue := range index.AnalysisIssues {
		audit.Warnings = append(audit.Warnings, issue.File+": "+issue.Reason)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := writeOutputManifestAtomic(layout.Manifest, incompleteManifestForTarget(manifest, target)); err != nil {
		return err
	}
	writes := []struct {
		name  string
		value any
	}{
		{"tooling.json", buildDashboardTooling(index.AuditSources, index.ToolingObservations)},
		{"freshness.json", freshness},
		{"files.json", index.Files},
		{"symbols.json", index.Symbols},
		{"relations.json", index.Relations},
		{"graph.json", graph},
		{"symbols-full.json", richSymbols},
		{"relations-full.json", richRelations},
		{"graph-full.json", richGraph},
		{"callgraph.json", callGraph},
		{"endpoint-flows.json", endpointFlows},
		{"test-map.json", testMap},
		{"routes.json", routes},
		{"flows.json", codeFlows},
		{"api-contracts.json", apiContracts},
		{"api-catalog.json", apiCatalog},
		{"architecture-capabilities.json", index.ArchitectureCapabilities},
		{"assets.json", index.Assets},
		{"service-dependencies.json", serviceDependencies},
		{"frontend-usage.json", frontendUsage},
		{"contract-matches.json", contractMatches},
		{"diagnostics.json", diagnostics},
		{"diagnostics-canonical.json", canonicalDiagnostics},
		{"diagnostic-families.json", diagnosticFamilies},
		{"workspace-contract-matches.json", []WorkspaceContractMatchRecord{}},
		{"workspace-feature-flows.json", []WorkspaceFeatureFlowRecord{}},
		{"workspace-feature-dossiers.json", []FeatureDossierRecord{}},
		{"workspace-graph.json", WorkspaceGraphRecord{SchemaVersion: SchemaVersion, Nodes: []WorkspaceGraphNodeRecord{}, Edges: []WorkspaceGraphEdgeRecord{}}},
		{"workspace-service-map.json", WorkspaceServiceMapRecord{SchemaVersion: SchemaVersion, Nodes: []WorkspaceServiceNodeRecord{}, Edges: []WorkspaceServiceEdgeRecord{}}},
		{"workspace-endpoint-traces.json", WorkspaceEndpointTraceIndexRecord{SchemaVersion: SchemaVersion, Traces: []WorkspaceEndpointTraceRecord{}}},
		{"directed-traces.json", DirectedTraceIndexRecord{SchemaVersion: SchemaVersion, Traces: []DirectedTraceRecord{}}},
		{"data-flows.json", []DataFlowRecord{}},
		{"package-graph.json", packageGraph},
		{"maven-graph.json", mavenGraph},
		{"analyzers.json", analyzers},
		{"evidence.json", evidence},
		{"capabilities.json", capabilities},
		{"coverage.json", coverage},
		{"spring.json", springIndex},
		{"audit.json", audit},
	}
	if err := os.RemoveAll(filepath.Join(out, "index")); err != nil {
		return err
	}
	if err := projectionWriteHook("project", "index"); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(out, "index"), 0o755); err != nil {
		return err
	}
	for _, write := range writes {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := writeJSON(layout.Index(write.name), write.value); err != nil {
			return err
		}
	}

	reports := []struct {
		name string
		body string
	}{
		{"report.md", renderReport(root, index.Files, skipped)},
		{"modules.md", renderModulesReport(index.Files)},
		{"workspace.md", renderWorkspaceReport(index.Workspace)},
		{"endpoints.md", renderEndpointsReport(springIndex)},
		{"endpoint-flows.md", renderEndpointFlowsReport(endpointFlows)},
		{"dependencies.md", renderDependenciesReport(springIndex)},
		{"callgraph.md", renderCallGraphReport(callGraph)},
		{"routes.md", renderRoutesReport(routes)},
		{"flows.md", renderCodeFlowsReport(codeFlows)},
		{"api-contracts.md", renderAPIContractsReport(apiContracts)},
		{"frontend-usage.md", renderFrontendUsageReport(frontendUsage)},
		{"contract-matches.md", renderContractMatchesReport(contractMatches)},
		{"potentially-broken-contracts.md", renderPotentiallyBrokenContractsReport(contractMatches)},
		{"diagnostics.md", renderCanonicalDiagnosticsEntry(canonicalDiagnostics) + "\n## Detailed legacy-compatible diagnostics\n\n" + renderDiagnosticsReport(diagnostics)},
		{"workspace-context.md", renderNoWorkspaceContextReport()},
		{"workspace-contract-matches.md", renderProjectWorkspaceMatchesReport("", nil)},
		{"workspace-feature-flows.md", renderWorkspaceFeatureFlowsReport(nil)},
		{"workspace-feature-dossiers.md", renderFeatureDossiersReport(nil)},
		{"workspace-map.md", "Workspace map is available after workspace reconciliation.\n"},
		{"workspace-next-actions.md", renderNoWorkspaceNextActionsReport()},
		{"frontend-consumers.md", renderFrontendConsumersReport("", nil)},
		{"package-graph.md", renderPackageGraphReport(packageGraph)},
		{"maven-graph.md", renderMavenGraphReport(mavenGraph)},
		{"navigation.md", renderNavigationReport(index.Files, index.Symbols, index.Relations, routes, codeFlows, testMap, analyzers)},
		{"analyzers.md", renderAnalyzersReport(analyzers)},
		{"coverage.md", RenderCoverageReport(coverage)},
		{"workspace-summary.md", renderWorkspaceSummaryEntry(filepath.Base(root), len(index.Files), coverage)},
		{"architecture.md", renderArchitectureEntry(routes, richRelations)},
		{"data-flows.md", RenderDataFlowsReport(nil)},
		{"affected.md", renderAffectedReport(richGraph)},
		{"entrypoints.md", renderEntrypointsReport(index.Files, index.Symbols, springIndex)},
		{"test-map.md", renderTestMapReport(index.Relations, testMap)},
	}
	if target.IncludesDashboard() {
		if err := os.RemoveAll(filepath.Join(out, "dashboard")); err != nil {
			return err
		}
		if err := projectionWriteHook("project", "dashboard"); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(out, "dashboard"), 0o755); err != nil {
			return err
		}
	}
	for _, report := range reports {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !target.IncludesDashboard() {
			break
		}
		if err := os.WriteFile(layout.Dashboard(report.name), []byte(report.body), 0o644); err != nil {
			return err
		}
	}
	if target.IncludesAgent() {
		if err := os.RemoveAll(filepath.Join(out, "agent")); err != nil {
			return err
		}
		if err := projectionWriteHook("project", "agent"); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(out, "agent"), 0o755); err != nil {
			return err
		}
		if err := writeJSON(layout.Agent("context-index.json"), contextIndex); err != nil {
			return err
		}
		if err := os.WriteFile(layout.Agent("agent-guide.md"), []byte(renderAgentGuideEntry()), 0o644); err != nil {
			return err
		}
	}
	index.unityAnimations.persist(out)
	return writeOutputManifestAtomic(layout.Manifest, manifest)
}

func incompleteManifestForTarget(manifest OutputManifest, target BuildTarget) OutputManifest {
	manifest.Index.Complete = false
	if target.IncludesAgent() {
		manifest.Agent.Complete = false
	}
	if target.IncludesDashboard() {
		manifest.Dashboard.Complete = false
	}
	return manifest
}

func generatedFilesForTarget(target BuildTarget) []string {
	files := prefixedGeneratedFiles("index", IndexGeneratedFiles)
	if target.IncludesAgent() {
		files = append(files, prefixedGeneratedFiles("agent", AgentGeneratedFiles)...)
	}
	if target.IncludesDashboard() {
		files = append(files, prefixedGeneratedFiles("dashboard", DashboardGeneratedFiles)...)
	}
	return append([]string{"manifest.json"}, files...)
}

func prefixedGeneratedFiles(dir string, names []string) []string {
	result := make([]string, 0, len(names))
	for _, name := range names {
		result = append(result, filepath.ToSlash(filepath.Join(dir, name)))
	}
	return result
}

func readCurrentOutputManifest(path string) OutputManifest {
	var manifest OutputManifest
	body, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(body, &manifest) != nil ||
		manifest.Tool != ToolName || manifest.Schema != SchemaVersion {
		return OutputManifest{}
	}
	return manifest
}

func validProjectionStatus(root string, status ProjectionStatus) ProjectionStatus {
	if !status.Complete {
		return ProjectionStatus{}
	}
	for _, name := range status.Files {
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil || info.IsDir() {
			return ProjectionStatus{}
		}
	}
	return status
}

func currentAgentProjectionStatus(root string, status ProjectionStatus) ProjectionStatus {
	return currentProjectionStatus(root, status, prefixedGeneratedFiles("agent", AgentGeneratedFiles))
}

func currentProjectionStatus(root string, status ProjectionStatus, expected []string) ProjectionStatus {
	status = validProjectionStatus(root, status)
	if !status.Complete {
		return ProjectionStatus{}
	}
	actual := append([]string(nil), status.Files...)
	expected = append([]string(nil), expected...)
	sort.Strings(actual)
	sort.Strings(expected)
	if len(actual) != len(expected) {
		return ProjectionStatus{}
	}
	for index := range actual {
		if actual[index] != expected[index] {
			return ProjectionStatus{}
		}
	}
	return status
}

func mergeGeneratedPaths(groups ...[]string) []string {
	seen := map[string]bool{}
	var result []string
	for _, group := range groups {
		for _, name := range group {
			if !seen[name] {
				seen[name] = true
				result = append(result, name)
			}
		}
	}
	sort.Strings(result)
	return result
}

func prefixAnalyzerOutputPaths(records []AnalyzerRecord) {
	for recordIndex := range records {
		for outputIndex, name := range records[recordIndex].Outputs {
			if strings.HasSuffix(name, ".json") {
				records[recordIndex].Outputs[outputIndex] = filepath.ToSlash(filepath.Join("index", name))
			} else {
				records[recordIndex].Outputs[outputIndex] = filepath.ToSlash(filepath.Join("dashboard", name))
			}
		}
	}
}

func writeOutputManifestAtomic(path string, manifest OutputManifest) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".manifest-*.json")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	encoder := json.NewEncoder(temp)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(manifest); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempPath, path)
}
