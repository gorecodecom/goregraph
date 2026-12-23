package agentbench

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestBranchComparisonKeepsExistingGateAndReportsMissingEvidence(t *testing.T) {
	a, b, c := comparisonTrial()
	old, err := SummarizeEffectiveness([]EffectivenessAttempt{a, c})
	if err != nil {
		t.Fatal(err)
	}
	extra := b
	extra.Repetition = 2
	report, err := SummarizeEffectiveness([]EffectivenessAttempt{a, b, c, extra})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(report.Gate, old.Gate) {
		t.Fatalf("ordinary/candidate gate changed: %+v, want %+v", report.Gate, old.Gate)
	}
	comparison := report.BranchComparison
	if comparison == nil || comparison.Paired != 1 || comparison.MissingCandidate != 1 ||
		comparison.DurationReduction == nil || *comparison.DurationReduction != 50 ||
		comparison.EffectiveTokenReduction == nil || *comparison.EffectiveTokenReduction != 50 ||
		comparison.CandidateDurationP95Millis != nil {
		t.Fatalf("unexpected branch comparison: %+v", comparison)
	}
	b.UsageRecorded = false
	b.InputTokens, b.CachedInputTokens, b.OutputTokens, b.ReasoningOutputTokens = 0, 0, 0, 0
	report, err = SummarizeEffectiveness([]EffectivenessAttempt{a, b, c})
	if err != nil {
		t.Fatal(err)
	}
	if got := report.BranchComparison; got.MissingPairedUsage != 1 || got.EffectiveTokenReduction != nil || got.DurationReduction == nil {
		t.Fatalf("report inferred unrecorded token usage: %+v", got)
	}
	for _, invalid := range []struct {
		attempts []EffectivenessAttempt
		error    string
	}{
		{[]EffectivenessAttempt{a, b, c, b}, "duplicate"},
		{[]EffectivenessAttempt{a, c, withSnapshot(b, "unrelated")}, "different snapshots"},
	} {
		if _, err := SummarizeEffectiveness(invalid.attempts); err == nil || !strings.Contains(err.Error(), invalid.error) {
			t.Fatalf("wanted %s error, got %v", invalid.error, err)
		}
	}
}

func TestWorkspacePrecisionReleaseReadinessRequiresCompleteThreeWayCoverage(t *testing.T) {
	manifest, attempts := workspacePrecisionTrials()
	report, err := SummarizeEffectivenessForManifest(attempts, manifest)
	if err != nil {
		t.Fatal(err)
	}
	ready := report.ReleaseReadiness
	if ready == nil || !ready.Ready || ready.ExpectedTaskLanguages != 48 || ready.CompleteTriples != 144 {
		t.Fatalf("complete suite not ready: %+v", ready)
	}
	if got := report.BranchComparison; got.CandidateDurationP95Millis == nil || *got.CandidateDurationP95Millis != 37 {
		t.Fatalf("missing candidate p95: %+v", got)
	}
	report, err = SummarizeEffectivenessForManifest(attempts[1:], manifest)
	if err != nil {
		t.Fatal(err)
	}
	ready = report.ReleaseReadiness
	if ready.Ready || len(ready.Missing) != 1 || ready.Missing[0] != (MissingRepetitions{"case-00", "de", 1}) || ready.CompleteTriples != 143 {
		t.Fatalf("missing repetition accepted: %+v", ready)
	}
	changed := append([]EffectivenessAttempt(nil), attempts...)
	for i := 3; i < 6; i++ {
		changed[i].SnapshotID = "different-after-first-repetition"
	}
	if _, err := SummarizeEffectivenessForManifest(changed, manifest); err == nil || !strings.Contains(err.Error(), "different snapshots") {
		t.Fatalf("retargeted snapshot across repetitions was accepted: %v", err)
	}
}

func comparisonTrial() (EffectivenessAttempt, EffectivenessAttempt, EffectivenessAttempt) {
	a := validEffectivenessAttempt("ordinary", true, true, true)
	b := validEffectivenessAttempt(branchBaselineTreatment, true, true, true)
	c := validEffectivenessAttempt("adaptive-v2", true, true, true)
	b.CandidateCommit = "baseline"
	c.CandidateCommit = "candidate"
	c.DurationMilliseconds = 50
	b.InputTokens, b.CachedInputTokens, b.OutputTokens, b.ReasoningOutputTokens = 80, 10, 10, 0
	c.InputTokens, c.CachedInputTokens, c.OutputTokens, c.ReasoningOutputTokens = 40, 10, 10, 0
	return a, b, c
}

func withSnapshot(attempt EffectivenessAttempt, snapshot string) EffectivenessAttempt {
	attempt.SnapshotID = snapshot
	return attempt
}

func workspacePrecisionTrials() (EffectivenessManifest, []EffectivenessAttempt) {
	manifest := EffectivenessManifest{Schema: 1, Suite: workspacePrecisionSuite}
	var attempts []EffectivenessAttempt
	for i := range 24 {
		id := fmt.Sprintf("case-%02d", i)
		manifest.Tasks = append(manifest.Tasks, EffectivenessTask{
			Schema: 1, ID: id, Family: "source", TaskKind: "read",
			Languages: []string{"de", "en"}, Prompts: map[string]string{"de": "de.txt", "en": "en.txt"},
			Fixture: "fixture.json", RequiredOutcomes: []string{"Find the file"}, ForbiddenOutcomes: []string{"Guess"},
			Verification: TaskVerification{Kind: "blinded_source_evidence", Expected: "Source evidence", EvidenceCriteria: []string{"The file"}},
		})
		for _, language := range []string{"de", "en"} {
			for repetition := 1; repetition <= 3; repetition++ {
				a, b, c := comparisonTrial()
				c.DurationMilliseconds = int64(15 + i)
				for _, attempt := range []EffectivenessAttempt{a, b, c} {
					attempt.CaseID, attempt.Language, attempt.Repetition = id, language, repetition
					attempts = append(attempts, attempt)
				}
			}
		}
	}
	return manifest, attempts
}
