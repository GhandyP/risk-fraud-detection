package main

import (
	"errors"
	"math"
	"testing"
)

func baselineSamples() []float64 {
	return []float64{10, 11, 12, 13, 14, 15, 16, 17}
}

func TestMedianAndMAD(t *testing.T) {
	samples := baselineSamples()
	if got := Median(samples); got != 13.5 {
		t.Fatalf("Median = %v, want 13.5", got)
	}
	if got := MAD(samples); got != 1.5 {
		t.Fatalf("MAD = %v, want 1.5", got)
	}
}

func TestBaselineAnomalyDetectedWithEvidence(t *testing.T) {
	tx := Transaction{ID: "t-1", Features: []Feature{{Name: "tx_count_1h", Value: Float64(30)}}}
	signals, warnings, err := BaselineAnomalies(tx, []Baseline{{Feature: "tx_count_1h", Samples: baselineSamples()}})
	if err != nil {
		t.Fatalf("baseline anomalies: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if len(signals) != 1 {
		t.Fatalf("expected one anomaly signal, got %+v", signals)
	}
	signal := signals[0]
	if signal.Method != MethodBaseline || signal.Direction != DirectionAnomaly || signal.Feature != "tx_count_1h" {
		t.Fatalf("unexpected signal shape: %+v", signal)
	}
	if signal.Contribution != BaselineContributionMax {
		t.Fatalf("expected clamped contribution %v, got %v", BaselineContributionMax, signal.Contribution)
	}
	if signal.Evidence == nil || signal.Evidence.Method != "median_mad" || signal.Evidence.BaselineSize != 8 {
		t.Fatalf("missing baseline evidence: %+v", signal.Evidence)
	}
	if signal.Evidence.Deviation == nil || *signal.Evidence.Deviation <= BaselineZThreshold {
		t.Fatalf("expected deviation above threshold, got %+v", signal.Evidence.Deviation)
	}
	if signal.Evidence.ExpectedLow == nil || signal.Evidence.ExpectedHigh == nil || *signal.Evidence.ExpectedLow >= *signal.Evidence.ExpectedHigh {
		t.Fatalf("expected a computed expected range, got %+v", signal.Evidence)
	}
}

func TestBaselineNoAnomalyForNormalValue(t *testing.T) {
	tx := Transaction{ID: "t-1", Features: []Feature{{Name: "tx_count_1h", Value: Float64(14)}}}
	signals, warnings, err := BaselineAnomalies(tx, []Baseline{{Feature: "tx_count_1h", Samples: baselineSamples()}})
	if err != nil {
		t.Fatalf("baseline anomalies: %v", err)
	}
	if len(signals) != 0 || len(warnings) != 0 {
		t.Fatalf("normal value must not raise anomalies or warnings: %+v %+v", signals, warnings)
	}
}

func TestBaselineInsufficientAndFlatWarnings(t *testing.T) {
	tx := Transaction{ID: "t-1", Features: []Feature{{Name: "tx_count_1h", Value: Float64(30)}}}
	_, warnings, err := BaselineAnomalies(tx, []Baseline{{Feature: "tx_count_1h", Samples: []float64{1, 2, 3}}})
	if err != nil {
		t.Fatalf("insufficient baseline must not error: %v", err)
	}
	if len(warnings) != 1 || warnings[0].Code != WarningInsufficientBaseline {
		t.Fatalf("expected insufficient_baseline warning, got %+v", warnings)
	}
	flat := make([]float64, 10)
	for i := range flat {
		flat[i] = 10
	}
	_, warnings, err = BaselineAnomalies(tx, []Baseline{{Feature: "tx_count_1h", Samples: flat}})
	if err != nil {
		t.Fatalf("flat baseline must not error: %v", err)
	}
	if len(warnings) != 1 || warnings[0].Code != WarningFlatBaseline {
		t.Fatalf("expected flat_baseline warning, got %+v", warnings)
	}
}

func TestBaselineRejectsUnknownFeatureAndNonFinite(t *testing.T) {
	tx := Transaction{ID: "t-1", Features: []Feature{{Name: "tx_count_1h", Value: Float64(30)}}}
	if _, _, err := BaselineAnomalies(tx, []Baseline{{Feature: "nope", Samples: baselineSamples()}}); !errors.Is(err, ErrInvalidBaseline) {
		t.Fatalf("want ErrInvalidBaseline, got %v", err)
	}
	bad := baselineSamples()
	bad[0] = math.NaN()
	if _, _, err := BaselineAnomalies(tx, []Baseline{{Feature: "tx_count_1h", Samples: bad}}); !errors.Is(err, ErrInvalidBaseline) {
		t.Fatalf("want ErrInvalidBaseline for NaN sample, got %v", err)
	}
}

func TestScoreMergesBaselineAnomalyIntoAssessment(t *testing.T) {
	txs := loadFixtureTransactions(t)
	assessment, err := ScoreWithBaselines(txs[0], []Baseline{{Feature: "tx_count_1h", Samples: baselineSamples()}})
	if err != nil {
		t.Fatalf("score with baselines: %v", err)
	}
	if len(assessment.Signals) != 1 || assessment.Signals[0].Method != MethodBaseline {
		t.Fatalf("expected the baseline anomaly signal, got %+v", assessment.Signals)
	}
	if assessment.Score != BaselineContributionMax || assessment.Band != BandLow {
		t.Fatalf("unexpected score/band: %v/%v", assessment.Score, assessment.Band)
	}
}
