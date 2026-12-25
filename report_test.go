package main

import (
	"errors"
	"testing"
)

func narrativeFor(t *testing.T, assessment RiskAssessment) *Narrative {
	t.Helper()
	narrative := &Narrative{
		Summary:        "Transaction " + assessment.TransactionID + " is in band " + string(assessment.Band) + ".",
		Uncertainty:    "No baseline was supplied, so no statistical anomaly was evaluated.",
		ProposedChecks: []string{"Call the cardholder on a verified number."},
	}
	for _, signal := range assessment.Signals {
		narrative.Signals = append(narrative.Signals, SignalExplanation{
			SignalID:    signal.ID,
			Explanation: "Feature " + signal.Feature + " fired " + signal.Code + ".",
		})
	}
	return narrative
}

func TestMergeWithoutNarrativeReportsReviewState(t *testing.T) {
	txs := loadFixtureTransactions(t)
	assessment := mustScore(t, txs[1])
	report, err := Merge(assessment, nil)
	if err != nil {
		t.Fatalf("merge without narrative: %v", err)
	}
	if report.Narrative != nil {
		t.Fatalf("expected no narrative, got %+v", report.Narrative)
	}
	if !report.ReviewRequired {
		t.Fatal("critical assessment must require review")
	}
	if report.Assessment.Score != assessment.Score || report.Assessment.Band != assessment.Band {
		t.Fatalf("assessment was changed by merge: %+v", report.Assessment)
	}
}

func TestMergeAcceptsValidNarrative(t *testing.T) {
	txs := loadFixtureTransactions(t)
	assessment := mustScore(t, txs[1])
	report, err := Merge(assessment, narrativeFor(t, assessment))
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if report.Narrative == nil || len(report.Narrative.Signals) != len(assessment.Signals) {
		t.Fatalf("narrative not attached: %+v", report.Narrative)
	}
	if report.Assessment.Score != assessment.Score {
		t.Fatalf("score changed by narrative: %v", report.Assessment.Score)
	}
}

func TestMergeRejectsMissingSections(t *testing.T) {
	txs := loadFixtureTransactions(t)
	assessment := mustScore(t, txs[1])
	noSummary := narrativeFor(t, assessment)
	noSummary.Summary = "   "
	if _, err := Merge(assessment, noSummary); !errors.Is(err, ErrMissingSection) {
		t.Fatalf("want ErrMissingSection for empty summary, got %v", err)
	}
	noUncertainty := narrativeFor(t, assessment)
	noUncertainty.Uncertainty = ""
	if _, err := Merge(assessment, noUncertainty); !errors.Is(err, ErrMissingSection) {
		t.Fatalf("want ErrMissingSection for empty uncertainty, got %v", err)
	}
}

func TestMergeRejectsUnknownAndMissingSignalExplanation(t *testing.T) {
	txs := loadFixtureTransactions(t)
	assessment := mustScore(t, txs[1])
	unknown := narrativeFor(t, assessment)
	unknown.Signals = append(unknown.Signals, SignalExplanation{SignalID: "rule.invented", Explanation: "Made up."})
	if _, err := Merge(assessment, unknown); !errors.Is(err, ErrUnknownSignal) {
		t.Fatalf("want ErrUnknownSignal, got %v", err)
	}
	missing := narrativeFor(t, assessment)
	missing.Signals = missing.Signals[:len(missing.Signals)-1]
	if _, err := Merge(assessment, missing); !errors.Is(err, ErrMissingSignalExplanation) {
		t.Fatalf("want ErrMissingSignalExplanation, got %v", err)
	}
	duplicate := narrativeFor(t, assessment)
	duplicate.Signals = append(duplicate.Signals, duplicate.Signals[0])
	if _, err := Merge(assessment, duplicate); !errors.Is(err, ErrDuplicateSignalExplanation) {
		t.Fatalf("want ErrDuplicateSignalExplanation, got %v", err)
	}
	empty := narrativeFor(t, assessment)
	empty.Signals[0].Explanation = " "
	if _, err := Merge(assessment, empty); !errors.Is(err, ErrMissingSection) {
		t.Fatalf("want ErrMissingSection for empty signal explanation, got %v", err)
	}
}

func TestMergeRejectsScoreAndBandDrift(t *testing.T) {
	txs := loadFixtureTransactions(t)
	assessment := mustScore(t, txs[1])
	scoreDrift := narrativeFor(t, assessment)
	scoreDrift.Summary += " The score is 42."
	if _, err := Merge(assessment, scoreDrift); !errors.Is(err, ErrScoreDrift) {
		t.Fatalf("want ErrScoreDrift, got %v", err)
	}
	bandDrift := narrativeFor(t, assessment)
	bandDrift.Uncertainty += " Overall the band is low."
	if _, err := Merge(assessment, bandDrift); !errors.Is(err, ErrBandDrift) {
		t.Fatalf("want ErrBandDrift, got %v", err)
	}
	matching := narrativeFor(t, assessment)
	matching.Summary = "Score: 100 with band critical, computed in Go."
	if _, err := Merge(assessment, matching); err != nil {
		t.Fatalf("matching restatement must be accepted: %v", err)
	}
}

func TestReviewRequiredMatrix(t *testing.T) {
	txs := loadFixtureTransactions(t)
	normal := mustScore(t, txs[0])
	if ReviewRequired(normal) {
		t.Fatalf("clean low assessment must not require review: %+v", normal.Warnings)
	}
	sparse := mustScore(t, txs[2])
	if !ReviewRequired(sparse) {
		t.Fatal("missing features must require review")
	}
	high := scoreOf(t, map[string]float64{"cvv_mismatch": 1, "avs_mismatch": 1, "is_night": 1})
	if !ReviewRequired(high) {
		t.Fatal("high band must require review")
	}
	versionChanged := normal
	versionChanged.Warnings = []Warning{{Code: WarningVersionChanged, Message: "versions changed"}}
	if !ReviewRequired(versionChanged) {
		t.Fatal("version change must require review")
	}
	drifting := normal
	drifting.Warnings = []Warning{{Code: WarningBaselineDrift, Feature: "tx_count_1h", Message: "drift"}}
	if !ReviewRequired(drifting) {
		t.Fatal("baseline drift must require review")
	}
}
