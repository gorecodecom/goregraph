package scan

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gorecodecom/goregraph/internal/testresults"
)

func TestStreamedDashboardFileMatchesRenderedDocument(t *testing.T) {
	graph := WorkspaceGraphRecord{SchemaVersion: SchemaVersion, Root: "/workspace <&>"}
	serviceMap := WorkspaceServiceMapRecord{SchemaVersion: SchemaVersion, Root: "/workspace", Nodes: []WorkspaceServiceNodeRecord{
		{ID: "a", Label: "Orders", Project: "services/orders", Domain: "commerce"},
	}}
	symbols := WorkspaceSymbolIndexRecord{SchemaVersion: SchemaVersion, Symbols: []CanonicalSymbolRecord{
		{ID: "order", Project: "services/orders", Name: "Order <T>", QualifiedName: "example.Order", Kind: "class", DeclarationFile: "src/main/Order.java", DeclarationLine: 4},
	}}
	usages := WorkspaceSymbolUsageIndexRecord{SchemaVersion: SchemaVersion, Usages: []CanonicalSymbolUsageRecord{
		{ID: "u1", ProviderSymbolID: "order", ConsumerSymbolID: "order", Category: SymbolUsageDirectReference, SourceFile: "src/main/Order.java", SourceLine: 3, Resolution: "EXACT"},
	}}
	tooling := map[string]DashboardToolingRecord{"services/orders": {Version: 1, Sources: []DashboardToolingSource{}}}
	results := map[string]testresults.Record{"services/orders": {Version: 1}}
	traces := WorkspaceEndpointTraceIndexRecord{SchemaVersion: SchemaVersion}

	artifacts := buildWorkspaceDashboardArtifactsWithResults(graph, serviceMap, traces, APICatalogRecord{SchemaVersion: SchemaVersion}, symbols, usages, tooling, results)
	output := buildWorkspaceDashboardOutputWithResults(graph, serviceMap, traces, APICatalogRecord{SchemaVersion: SchemaVersion}, symbols, usages, tooling, results)
	path := filepath.Join(t.TempDir(), "workspace-map.html")
	if err := writeWorkspaceDashboardFile(path, output); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != artifacts.HTML {
		t.Fatalf("streamed dashboard differs from rendered document (%d vs %d bytes)", len(got), len(artifacts.HTML))
	}
	if len(output.Assets) != len(artifacts.Assets) || len(output.Assets) == 0 {
		t.Fatalf("assets = %d, want %d", len(output.Assets), len(artifacts.Assets))
	}
}
