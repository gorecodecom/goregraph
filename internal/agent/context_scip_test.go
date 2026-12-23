package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/gorecodecom/goregraph/internal/pathutil"
	"github.com/gorecodecom/goregraph/internal/scan"
	"github.com/gorecodecom/goregraph/internal/scip"
	"github.com/gorecodecom/goregraph/internal/scipauto"
)

func testSCIPProvider(root string, state string, refs []scip.Reference) scipProvider {
	return scipProvider{
		enabled: func(string) []string { return []string{root} },
		current: func(string) ([]scip.Reference, scipauto.Status) {
			return refs, scipauto.Status{State: state}
		},
	}
}

func TestAdaptiveContextIncludesCurrentSCIPNavigation(t *testing.T) {
	root, err := pathutil.Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeSourceFile(t, root, "Payment.java", "class Payment {\n void capturePayment() {}\n}\n")
	writeSourceFile(t, root, "Bridge.java", "class Bridge {\n Object target = Payment.class;\n}\n")
	writeSourceFile(t, root, "Unindexed.java", "class Unindexed {}\n")
	index := scan.AgentContextIndexRecord{
		SchemaVersion: scan.SchemaVersion,
		Facts: []scan.AgentContextFactRecord{
			{ID: "payment", Kind: "symbol", Name: "capturePayment", File: "Payment.java", Line: 2, EndLine: 2, Confidence: "EXACT"},
			{ID: "bridge", Kind: "symbol", Name: "Bridge", File: "Bridge.java", Line: 1, EndLine: 3, Confidence: "EXACT"},
		},
	}
	writeContextIndexAt(t, filepath.Join(root, "goregraph-out", "agent", "context-index.json"), index)
	references := []scip.Reference{
		{DefinitionPath: "Payment.java", DefinitionLine: 2, ReferencePath: "Bridge.java", ReferenceLine: 2, Symbol: "scip-java maven example v1 Payment#capturePayment()."},
		{DefinitionPath: "Payment.java", DefinitionLine: 2, ReferencePath: "Unindexed.java", ReferenceLine: 1},
		{DefinitionPath: "../outside.java", DefinitionLine: 1, ReferencePath: "Payment.java", ReferenceLine: 2},
	}
	request := ContextRequest{Root: root, Query: "capturePayment", ProtocolVersion: AdaptiveV2, BudgetTokens: 4000}
	disabled := testSCIPProvider(root, "disabled", references)
	request.scip = &disabled
	baseline, err := BuildContext(request)
	if err != nil || len(baseline.SourceSections) == 0 || len(baseline.SCIPReferences) != 0 {
		t.Fatalf("baseline: %#v %v", baseline, err)
	}
	ready := testSCIPProvider(root, "ready", references)
	request.scip = &ready
	pack, err := BuildContext(request)
	if err != nil || len(pack.SCIPReferences) != 1 {
		t.Fatalf("ready SCIP context: %#v %v", pack, err)
	}
	ref := pack.SCIPReferences[0]
	if ref.DefinitionPath != "Payment.java" || ref.DefinitionLine != 2 || ref.ReferencePath != "Bridge.java" || ref.ReferenceLine != 2 || ref.Symbol != references[0].Symbol {
		t.Fatalf("invalid reference: %+v", ref)
	}
	if !reflect.DeepEqual(pack.CallChain, baseline.CallChain) ||
		!reflect.DeepEqual(pack.SourceSections, baseline.SourceSections) ||
		pack.SourceCoverage != baseline.SourceCoverage || pack.Confidence != baseline.Confidence {
		t.Fatal("references changed executable behavior evidence or source selection")
	}
	body, err := json.Marshal(pack)
	if err != nil {
		t.Fatal(err)
	}
	var decoded ContextPack
	if err := json.Unmarshal(body, &decoded); err != nil || len(decoded.SCIPReferences) != 1 {
		t.Fatalf("SCIP reference missing in serialized context: %s (%v)", body, err)
	}
	if ok, err := contextSourcePackFits(pack, request); err != nil || !ok {
		t.Fatalf("SCIP exceeded context budget: %v", err)
	}
	limited := request
	limited.BudgetTokens = baseline.EstimatedTokens
	limitedPack, err := attachSCIPReferences(baseline, loadedContextIndex{ScopeRoot: root, Index: index}, limited, ready)
	if err != nil || len(limitedPack.SCIPReferences) != 0 {
		t.Fatalf("SCIP displaced existing budget: %+v %v", limitedPack.SCIPReferences, err)
	}
	review := request
	review.Mode = "review"
	reviewPack, err := BuildContext(review)
	if err != nil || len(reviewPack.SCIPReferences) != 1 || len(reviewPack.Review) != 1 {
		t.Fatalf("SCIP review: %+v %v", reviewPack, err)
	}
	for _, state := range []string{"stale", "disabled", "failed"} {
		provider := testSCIPProvider(root, state, references)
		request.scip = &provider
		pack, err := BuildContext(request)
		if err != nil || len(pack.SCIPReferences) != 0 {
			t.Fatalf("%s SCIP references: %+v, %v", state, pack.SCIPReferences, err)
		}
	}
	request.scip = &ready
	for _, change := range []ContextRequest{
		{Root: root, Query: request.Query, ProtocolVersion: StrictV1},
		{Root: root, Query: request.Query, ProtocolVersion: AdaptiveV2, Mode: "audit"},
		{Root: root, Query: request.Query, ProtocolVersion: AdaptiveV2, Published: true},
	} {
		change.scip = &ready
		result, err := attachSCIPReferences(baseline, loadedContextIndex{}, change, ready)
		if err != nil || len(result.SCIPReferences) != 0 {
			t.Fatalf("excluded mode included SCIP: %+v %v", change, err)
		}
	}
}

func TestAffectedAutomaticallyUsesOnlyFreshScopedSCIP(t *testing.T) {
	root, err := pathutil.Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"api/model.go", "api/save.go", "api/save_test.go", "other/save.go"} {
		writeSourceFile(t, root, path, "package sample\n")
	}
	api := filepath.Join(root, "api")
	other := filepath.Join(root, "other")
	loaded := loadedContextIndex{
		ScopeRoot: root, Workspace: true,
		Index: scan.AgentContextIndexRecord{Facts: []scan.AgentContextFactRecord{
			{ID: "model", Project: "api", Kind: "symbol", File: "model.go", Line: 2},
			{ID: "save", Project: "api", Kind: "symbol", File: "save.go", Line: 3},
			{ID: "test", Project: "api", Kind: "test", File: "save_test.go", Line: 4},
			{ID: "other", Project: "other", Kind: "symbol", File: "save.go", Line: 2},
		}},
	}
	refs := []scip.Reference{
		{DefinitionPath: "model.go", DefinitionLine: 2, ReferencePath: "save.go", ReferenceLine: 3},
		{DefinitionPath: "save.go", DefinitionLine: 3, ReferencePath: "save_test.go", ReferenceLine: 4},
		{DefinitionPath: "model.go", DefinitionLine: 2, ReferencePath: "../other/save.go", ReferenceLine: 2},
	}
	ready := testSCIPProvider(api, "ready", refs)
	ready.enabled = func(string) []string { return []string{api, other} }
	ready.current = func(dir string) ([]scip.Reference, scipauto.Status) {
		if dir != api {
			t.Fatalf("unrelated project was queried: %s", dir)
		}
		return refs, scipauto.Status{State: "ready"}
	}
	changed := []string{"model.go"}
	got, err := traceAffectedWithSCIP(loaded, api, changed, nil, 5, ready)
	if err != nil || got.SCIP == nil || got.SCIP.Freshness != "current" || got.SCIP.Accepted != 2 ||
		len(got.Dependents) != 2 || !reflect.DeepEqual(got.Tests, []string{"api/save_test.go"}) {
		t.Fatalf("automatic impact: %+v %v", got, err)
	}
	for _, dependency := range got.Dependents {
		if dependency.Kind != "scip_reference" {
			t.Fatalf("reference became a call: %+v", dependency)
		}
	}
	stale := testSCIPProvider(api, "stale", refs)
	got, err = traceAffectedWithSCIP(loaded, api, changed, nil, 5, stale)
	if err != nil || got.SCIP != nil || len(got.Dependents) != 0 {
		t.Fatalf("stale impact: %+v %v", got, err)
	}
	explicit := []scip.Reference{}
	ready.current = func(string) ([]scip.Reference, scipauto.Status) {
		t.Fatal("explicit SCIP argument did not override automatic references")
		return nil, scipauto.Status{}
	}
	got, err = traceAffectedWithSCIP(loaded, api, changed, explicit, 5, ready)
	if err != nil || got.SCIP == nil || got.SCIP.Freshness != "unverified" || len(got.Dependents) != 0 {
		t.Fatalf("explicit SCIP impact: %+v %v", got, err)
	}
}

func TestAutomaticSCIPAcceptsIndexedCodeWithoutSymbols(t *testing.T) {
	root, err := pathutil.Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"lib.ts", "main.ts", "notes.md", "unindexed.ts"} {
		writeSourceFile(t, root, path, "\n")
	}
	loaded := loadedContextIndex{ScopeRoot: root, Index: scan.AgentContextIndexRecord{
		Facts:        []scan.AgentContextFactRecord{{ID: "lib", Kind: "symbol", File: "lib.ts", Line: 1}},
		AuditSources: []scan.AgentAuditSource{{File: "main.ts", Kind: "code"}, {File: "notes.md", Kind: "documentation"}},
	}}
	var refs []scip.Reference
	for _, path := range []string{"main.ts", "notes.md", "unindexed.ts"} {
		refs = append(refs, scip.Reference{DefinitionPath: "lib.ts", DefinitionLine: 1, ReferencePath: path, ReferenceLine: 1})
	}
	got, err := traceAffectedWithSCIP(loaded, root, []string{"lib.ts"}, nil, 5, testSCIPProvider(root, "ready", refs))
	if err != nil || got.SCIP == nil || got.SCIP.Accepted != 1 || len(got.Dependents) != 1 || got.Dependents[0].File != "main.ts" {
		t.Fatalf("impact: %+v %v", got, err)
	}
}

func TestAutomaticSCIPRejectsEscapingSource(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink support depends on Windows account")
	}
	root, err := pathutil.Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeSourceFile(t, root, "model.go", "package model\n")
	outside := writeSourceFile(t, t.TempDir(), "outside.go", "package outside\n")
	if err := os.Symlink(outside, filepath.Join(root, "alias.go")); err != nil {
		t.Fatal(err)
	}
	loaded := loadedContextIndex{ScopeRoot: root, Index: scan.AgentContextIndexRecord{
		Facts: []scan.AgentContextFactRecord{
			{ID: "model", File: "model.go"},
			{ID: "alias", File: "alias.go"},
		},
	}}
	provider := testSCIPProvider(root, "ready", []scip.Reference{
		{DefinitionPath: "model.go", DefinitionLine: 1, ReferencePath: "alias.go", ReferenceLine: 1},
	})
	got := currentIndexedSCIP(loaded, indexedSCIPProject{root: root}, provider, nil)
	if len(got) != 0 {
		t.Fatalf("escaping path accepted: %+v", got)
	}
}
