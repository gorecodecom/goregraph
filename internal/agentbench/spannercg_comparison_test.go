package agentbench

import (
	"strings"
	"testing"
)

func TestSpannerCGComparisonReportsMatchedSuccessfulTrials(t *testing.T) {
	manifest, attempts := spannerCGTrials()
	report, err := SummarizeSpannerCGComparison(attempts, manifest, 3)
	if err != nil {
		t.Fatal(err)
	}
	if report.ExpectedTriples != 144 || report.CompleteTriples != 144 || report.CorrectTriples != 144 || report.CorrectTriplesWithUsage != 144 {
		t.Fatalf("unexpected coverage: %+v", report)
	}
	medians := report.SuccessfulTrialMedians
	if len(medians) != 3 || medians[0].Treatment != "ordinary" || medians[1].Treatment != "adaptive-v2" || medians[2].Treatment != "spannercg" {
		t.Fatalf("unexpected treatment order: %+v", medians)
	}
	if medians[2].EffectiveTokens == nil || *medians[2].EffectiveTokens != 80 ||
		medians[2].TotalTokens == nil || *medians[2].TotalTokens != 90 || medians[2].DurationMillis != 100 {
		t.Fatalf("unexpected SpannerCG metrics: %+v", medians[2])
	}

	// A missing treatment suppresses the successful-trial comparison.
	report, err = SummarizeSpannerCGComparison(attempts[1:], manifest, 3)
	if err != nil || report.CompleteTriples != 143 || len(report.Missing) != 1 || len(report.SuccessfulTrialMedians) != 0 {
		t.Fatalf("incomplete trial yielded comparison: %+v, %v", report, err)
	}

	// A failed treatment remains visible in quality totals but removes the entire
	// triple from efficiency medians.
	attempts[1].Correct = false
	attempts[1].FailureReason = "incorrect source evidence"
	attempts[1].RubricScore = 0
	report, err = SummarizeSpannerCGComparison(attempts, manifest, 3)
	if err != nil || report.CorrectTriples != 143 || report.CompleteTriples != 144 || report.Treatments[2].Failed != 1 {
		t.Fatalf("incorrect attempt was lost: %+v, %v", report, err)
	}

	// Missing token data on a successful triple suppresses token medians for all arms.
	attempts[4].UsageRecorded = false
	attempts[4].InputTokens, attempts[4].CachedInputTokens, attempts[4].OutputTokens, attempts[4].ReasoningOutputTokens = 0, 0, 0, 0
	report, err = SummarizeSpannerCGComparison(attempts, manifest, 3)
	if err != nil || report.CorrectTriplesWithUsage != 142 || len(report.SuccessfulTrialMedians) != 3 {
		t.Fatalf("missing usage was not reported: %+v, %v", report, err)
	}
	for _, median := range report.SuccessfulTrialMedians {
		if median.EffectiveTokens != nil || median.TotalTokens != nil {
			t.Fatalf("missing usage produced token medians: %+v", median)
		}
	}
}

func TestSpannerCGComparisonRejectsIncompatibleTrials(t *testing.T) {
	manifest, attempts := spannerCGTrials()
	cases := []struct {
		name string
		edit func(*EffectivenessAttempt)
		want string
	}{
		{"environment", func(a *EffectivenessAttempt) { a.EnvironmentID = "different-model" }, "environment_id"},
		{"cold start", func(a *EffectivenessAttempt) { a.ColdStart = true }, "cold_start"},
		{"version", func(a *EffectivenessAttempt) { a.CandidateCommit = "different-version" }, "different revisions"},
		{"snapshot", func(a *EffectivenessAttempt) { a.SnapshotID = "different" }, "different snapshots"},
		{"repetition", func(a *EffectivenessAttempt) { a.Repetition = 4 }, "outside the expected"},
		{"treatment", func(a *EffectivenessAttempt) { a.Treatment = "branch-baseline" }, "unsupported comparison treatment"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			changed := append([]EffectivenessAttempt(nil), attempts...)
			tc.edit(&changed[4])
			if _, err := SummarizeSpannerCGComparison(changed, manifest, 3); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("wanted %q, got %v", tc.want, err)
			}
		})
	}
	if _, err := SummarizeSpannerCGComparison(append(attempts, attempts[0]), manifest, 3); err == nil || !strings.Contains(err.Error(), "duplicates treatment") {
		t.Fatalf("duplicate accepted: %v", err)
	}
}

func TestSpannerCGComparisonIncludesColdStartTimeAndExcludesFailedTriples(t *testing.T) {
	manifest, attempts := spannerCGTrials()
	manifest.Tasks = manifest.Tasks[:1]
	attempts = attempts[:18]
	for i := range attempts {
		attempts[i].ColdStart = true
		if attempts[i].Treatment == "spannercg" {
			attempts[i].IndexSetupMilliseconds = 21
			attempts[i].IndexUpdateMilliseconds = 9
		}
		if attempts[i].Language == "de" {
			attempts[i].DurationMilliseconds = 10000
			if attempts[i].Treatment == "ordinary" {
				attempts[i].Correct = false
				attempts[i].FailureReason = "incorrect source evidence"
				attempts[i].RubricScore = 0
			}
		}
	}
	report, err := SummarizeSpannerCGComparison(attempts, manifest, 3)
	if err != nil {
		t.Fatal(err)
	}
	if report.CorrectTriples != 3 || len(report.SuccessfulTrialMedians) != 3 ||
		report.SuccessfulTrialMedians[2].DurationMillis != 130 {
		t.Fatalf("incorrect cold-start or trial matching: %+v", report)
	}
}

func spannerCGTrials() (EffectivenessManifest, []EffectivenessAttempt) {
	manifest, attempts := workspacePrecisionTrials()
	for i := range attempts {
		attempts[i].EnvironmentID = "same-model-harness-settings"
		if attempts[i].Treatment == branchBaselineTreatment {
			attempts[i].Treatment = "spannercg"
			attempts[i].CandidateCommit = "spannercg-0.1.19"
		}
	}
	return manifest, attempts
}
