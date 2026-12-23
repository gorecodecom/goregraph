package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorecodecom/goregraph/internal/agentbench"
)

func TestValidateCommandAcceptsDevelopmentManifest(t *testing.T) {
	manifest := filepath.Join("..", "..", "testdata", "agent-effectiveness", "development", "manifest.json")
	code, stdout, stderr := invoke("validate", "--manifest", manifest)
	if code != 0 || stderr != "" || !strings.Contains(stdout, `"tasks": 12`) {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestSummarizeCommandWritesReportWithoutLaunchingAnything(t *testing.T) {
	directory := t.TempDir()
	attemptsPath := filepath.Join(directory, "attempts.jsonl")
	outputPath := filepath.Join(directory, "report.json")
	attempt := agentbench.EffectivenessAttempt{
		Schema: 1, CaseID: "case", Language: "en", Treatment: "ordinary",
		SnapshotID: "snapshot", CandidateCommit: "commit", Repetition: 1,
		Completed: true, Correct: true, DurationMilliseconds: 10, UsageRecorded: true,
		InputTokens: 10, CachedInputTokens: 4, OutputTokens: 2, ToolCalls: 1,
	}
	body, err := json.Marshal(attempt)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(attemptsPath, append(body, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := invoke("summarize", "--attempts", attemptsPath, "--output", outputPath)
	if code != 0 || stdout != "" || stderr != "" {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	result, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(result), `"effective_tokens": 8`) {
		t.Fatalf("report = %s", result)
	}
}

func TestCommandsRejectMalformedOrUnsafeInputs(t *testing.T) {
	tests := [][]string{
		{"validate"},
		{"summarize", "--attempts", "missing.jsonl", "--output", filepath.Join(t.TempDir(), "out.json")},
		{"unknown"},
	}
	for _, args := range tests {
		code, stdout, stderr := invoke(args...)
		if code != 2 || stdout != "" || stderr == "" {
			t.Fatalf("run(%q) exit=%d stdout=%q stderr=%q", args, code, stdout, stderr)
		}
	}
}

func TestSummarizeDoesNotOverwriteExistingOutput(t *testing.T) {
	directory := t.TempDir()
	attempts := filepath.Join(directory, "attempts.jsonl")
	output := filepath.Join(directory, "report.json")
	if err := os.WriteFile(attempts, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, []byte("sentinel"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, _ := invoke("summarize", "--attempts", attempts, "--output", output)
	if code != 2 {
		t.Fatalf("exit = %d", code)
	}
	got, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "sentinel" {
		t.Fatalf("output = %q", got)
	}
}

func TestSpannerCGComparisonCommand(t *testing.T) {
	manifestPath := filepath.Join("..", "..", "testdata", "agent-effectiveness", "workspace-precision", "manifest.json")
	manifest, err := agentbench.LoadEffectivenessManifest(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	task := manifest.Tasks[0]
	encoder := json.NewEncoder(&data)
	for _, treatment := range []string{"ordinary", "adaptive-v2", "spannercg"} {
		attempt := agentbench.EffectivenessAttempt{
			Schema: 1, CaseID: task.ID, Language: task.Languages[0], Treatment: treatment,
			SnapshotID: "snapshot", CandidateCommit: "version-" + treatment, EnvironmentID: "environment",
			Repetition: 1, Completed: true, Correct: true, DurationMilliseconds: 10,
		}
		if err := encoder.Encode(attempt); err != nil {
			t.Fatal(err)
		}
	}
	attemptsPath := filepath.Join(t.TempDir(), "attempts.jsonl")
	if err := os.WriteFile(attemptsPath, data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	outputPath := filepath.Join(t.TempDir(), "report.json")
	args := []string{"summarize", "--compare-spannercg", "--attempts", attemptsPath, "--output", outputPath}
	if code, _, stderr := invoke(args...); code != 2 || !strings.Contains(stderr, "requires --manifest") {
		t.Fatalf("missing manifest: exit=%d, stderr=%q", code, stderr)
	}
	if code, _, stderr := invoke(append(args, "--manifest", manifestPath)...); code != 0 {
		t.Fatalf("comparison: exit=%d, stderr=%q", code, stderr)
	}
	body, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	var report agentbench.SpannerCGComparison
	if err := json.Unmarshal(body, &report); err != nil {
		t.Fatal(err)
	}
	if report.ExpectedTriples != 144 || report.CompleteTriples != 1 || len(report.SuccessfulTrialMedians) != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func invoke(args ...string) (int, string, string) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}
