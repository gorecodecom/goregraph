package agentbench

import (
	"fmt"
	"sort"
	"strings"
)

var spannerCGTreatments = [...]string{"ordinary", "adaptive-v2", "spannercg"}

// SpannerCGComparison reports an external, matched comparison independent of release readiness.
type SpannerCGComparison struct {
	Schema                  int                  `json:"schema"`
	Suite                   string               `json:"suite"`
	EnvironmentID           string               `json:"environment_id"`
	ColdStart               bool                 `json:"cold_start"`
	Repetitions             int                  `json:"repetitions"`
	ExpectedTriples         int                  `json:"expected_triples"`
	CompleteTriples         int                  `json:"complete_triples"`
	CorrectTriples          int                  `json:"correct_triples"`
	CorrectTriplesWithUsage int                  `json:"correct_triples_with_usage"`
	Missing                 []MissingRepetitions `json:"missing"`
	Treatments              []TreatmentSummary   `json:"treatments"`
	Revisions               map[string]string    `json:"treatment_revisions"`
	SuccessfulTrialMedians  []ComparisonMedian   `json:"successful_trial_medians,omitempty"`
}

// ComparisonMedian reports the same successful trials for every treatment.
type ComparisonMedian struct {
	Treatment       string   `json:"treatment"`
	DurationMillis  float64  `json:"duration_milliseconds"`
	ToolCalls       float64  `json:"tool_calls"`
	TotalTokens     *float64 `json:"total_tokens,omitempty"`
	EffectiveTokens *float64 `json:"effective_tokens,omitempty"`
}

type comparisonTaskLanguage struct {
	task, language string
}

type comparisonTrialKey struct {
	comparisonTaskLanguage
	repetition int
}

// SummarizeSpannerCGComparison validates the expected trials and reports matched medians.
func SummarizeSpannerCGComparison(attempts []EffectivenessAttempt, manifest EffectivenessManifest, repetitions int) (SpannerCGComparison, error) {
	if err := ValidateEffectivenessManifest(manifest); err != nil {
		return SpannerCGComparison{}, err
	}
	if repetitions < 3 || len(attempts) == 0 {
		return SpannerCGComparison{}, fmt.Errorf("comparison requires attempts and at least three repetitions")
	}
	report := SpannerCGComparison{
		Schema: effectivenessSchemaVersion, Suite: manifest.Suite,
		EnvironmentID: attempts[0].EnvironmentID, ColdStart: attempts[0].ColdStart,
		Repetitions: repetitions, Revisions: map[string]string{}, Missing: []MissingRepetitions{},
	}
	if strings.TrimSpace(report.EnvironmentID) == "" {
		return SpannerCGComparison{}, fmt.Errorf("comparison requires environment_id")
	}
	expected := map[comparisonTaskLanguage]int{}
	for _, task := range manifest.Tasks {
		for _, language := range task.Languages {
			expected[comparisonTaskLanguage{task.ID, language}] = 0
		}
	}
	if len(expected) > int(^uint(0)>>1)/repetitions {
		return SpannerCGComparison{}, fmt.Errorf("expected trial count overflows int")
	}
	report.ExpectedTriples = len(expected) * repetitions

	trials := map[comparisonTrialKey][]EffectivenessAttempt{}
	snapshots := map[string]string{}
	for i, attempt := range attempts {
		key := comparisonTaskLanguage{attempt.CaseID, attempt.Language}
		if _, ok := expected[key]; !ok || attempt.Repetition > repetitions {
			return SpannerCGComparison{}, fmt.Errorf("attempt %d is outside the expected comparison trials", i+1)
		}
		if err := validateComparisonAttempt(attempt, &report, snapshots); err != nil {
			return SpannerCGComparison{}, fmt.Errorf("attempt %d: %w", i+1, err)
		}
		trial := comparisonTrialKey{key, attempt.Repetition}
		trials[trial] = append(trials[trial], attempt)
	}
	// Reuse existing validation and aggregation, including overflow and duplicate checks.
	summary, err := SummarizeEffectiveness(attempts)
	if err != nil {
		return SpannerCGComparison{}, err
	}
	report.Treatments = summary.Treatments

	successful := map[string][]EffectivenessAttempt{}
	for key, trial := range trials {
		if len(trial) != len(spannerCGTreatments) {
			continue
		}
		expected[key.comparisonTaskLanguage]++
		report.CompleteTriples++
		correct, recorded := true, true
		for _, attempt := range trial {
			correct = correct && attempt.Correct
			recorded = recorded && attempt.UsageRecorded
		}
		if correct {
			report.CorrectTriples++
			for _, attempt := range trial {
				successful[attempt.Treatment] = append(successful[attempt.Treatment], attempt)
			}
			if recorded {
				report.CorrectTriplesWithUsage++
			}
		}
	}
	for key, complete := range expected {
		if complete < repetitions {
			report.Missing = append(report.Missing, MissingRepetitions{key.task, key.language, repetitions - complete})
		}
	}
	sort.Slice(report.Missing, func(i, j int) bool {
		if report.Missing[i].CaseID == report.Missing[j].CaseID {
			return report.Missing[i].Language < report.Missing[j].Language
		}
		return report.Missing[i].CaseID < report.Missing[j].CaseID
	})
	if report.CompleteTriples == report.ExpectedTriples && report.CorrectTriples > 0 {
		for _, treatment := range spannerCGTreatments {
			value, err := comparisonMedian(treatment, successful[treatment], report.CorrectTriples == report.CorrectTriplesWithUsage)
			if err != nil {
				return SpannerCGComparison{}, err
			}
			report.SuccessfulTrialMedians = append(report.SuccessfulTrialMedians, value)
		}
	}
	return report, nil
}

func validateComparisonAttempt(attempt EffectivenessAttempt, report *SpannerCGComparison, snapshots map[string]string) error {
	switch attempt.Treatment {
	case "ordinary", "adaptive-v2", "spannercg":
	default:
		return fmt.Errorf("unsupported comparison treatment %q", attempt.Treatment)
	}
	if attempt.EnvironmentID != report.EnvironmentID || attempt.ColdStart != report.ColdStart {
		return fmt.Errorf("comparison requires the same environment_id and cold_start")
	}
	if revision, ok := report.Revisions[attempt.Treatment]; ok && revision != attempt.CandidateCommit {
		return fmt.Errorf("treatment %q uses different revisions", attempt.Treatment)
	}
	report.Revisions[attempt.Treatment] = attempt.CandidateCommit
	if snapshot, ok := snapshots[attempt.CaseID]; ok && snapshot != attempt.SnapshotID {
		return fmt.Errorf("case %q uses different snapshots", attempt.CaseID)
	}
	snapshots[attempt.CaseID] = attempt.SnapshotID
	return nil
}

func comparisonMedian(treatment string, attempts []EffectivenessAttempt, includeUsage bool) (ComparisonMedian, error) {
	var duration, calls, total, effective []int64
	for _, attempt := range attempts {
		elapsed := attempt.DurationMilliseconds
		if attempt.ColdStart {
			var err error
			elapsed, err = checkedSum(elapsed, attempt.IndexSetupMilliseconds, attempt.IndexUpdateMilliseconds)
			if err != nil {
				return ComparisonMedian{}, err
			}
		}
		duration = append(duration, elapsed)
		calls = append(calls, int64(attempt.ToolCalls))
		if includeUsage {
			usage, err := attemptTokenUsage(attempt)
			if err != nil {
				return ComparisonMedian{}, err
			}
			total = append(total, usage.TotalTokens)
			effective = append(effective, usage.EffectiveTokens)
		}
	}
	result := ComparisonMedian{Treatment: treatment, DurationMillis: median(duration), ToolCalls: median(calls)}
	if includeUsage {
		totalMedian, effectiveMedian := median(total), median(effective)
		result.TotalTokens, result.EffectiveTokens = &totalMedian, &effectiveMedian
	}
	return result, nil
}
