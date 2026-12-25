package main

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
)

func TestBandForBoundaries(t *testing.T) {
	cases := []struct {
		score float64
		band  Band
	}{
		{0, BandLow}, {24.99, BandLow},
		{25, BandMedium}, {49.99, BandMedium},
		{50, BandHigh}, {74.99, BandHigh},
		{75, BandCritical}, {100, BandCritical},
	}
	for _, tc := range cases {
		if got := BandFor(tc.score); got != tc.band {
			t.Fatalf("BandFor(%v) = %q, want %q", tc.score, got, tc.band)
		}
	}
}

func TestValidateTransaction(t *testing.T) {
	amount := 120.0
	valid := Transaction{ID: "t-1", Features: []Feature{{Name: "amount_vs_avg_30d", Value: &amount}}}
	if err := ValidateTransaction(valid); err != nil {
		t.Fatalf("valid transaction rejected: %v", err)
	}
	if err := ValidateTransaction(Transaction{Features: valid.Features}); !errors.Is(err, ErrEmptyTransactionID) {
		t.Fatalf("want ErrEmptyTransactionID, got %v", err)
	}
	nan := math.NaN()
	if err := ValidateTransaction(Transaction{ID: "t-1", Features: []Feature{{Name: "amount_vs_avg_30d", Value: &nan}}}); !errors.Is(err, ErrNonFiniteNumber) {
		t.Fatalf("want ErrNonFiniteNumber, got %v", err)
	}
	dup := Transaction{ID: "t-1", Features: []Feature{{Name: "tx_count_1h", Value: &amount}, {Name: "tx_count_1h", Value: &amount}}}
	if err := ValidateTransaction(dup); !errors.Is(err, ErrDuplicateFeature) {
		t.Fatalf("want ErrDuplicateFeature, got %v", err)
	}
	if err := ValidateTransaction(Transaction{ID: "t-1", Features: []Feature{{Value: &amount}}}); !errors.Is(err, ErrEmptyFeatureName) {
		t.Fatalf("want ErrEmptyFeatureName, got %v", err)
	}
}

func TestValidateAssessmentRejectsSignalOnAbsentFeature(t *testing.T) {
	amount := 120.0
	tx := Transaction{ID: "t-1", Features: []Feature{{Name: "amount_vs_avg_30d", Value: &amount}}}
	assessment := RiskAssessment{
		TransactionID: "t-1",
		Score:         30,
		Band:          BandMedium,
		Signals: []Signal{{
			ID: "rule.x", Code: "x", Feature: "cvv_mismatch", Value: 1, Weight: 20, Contribution: 20,
			Direction: DirectionIncreasesRisk, Method: MethodRule, Explanation: "x",
		}},
		ModelVersion:  ModelVersion,
		PolicyVersion: PolicyVersion,
	}
	if err := ValidateAssessment(assessment, &tx); !errors.Is(err, ErrSignalFeatureAbsent) {
		t.Fatalf("want ErrSignalFeatureAbsent, got %v", err)
	}
	if err := ValidateAssessment(assessment, nil); err != nil {
		t.Fatalf("validation without transaction must accept structural assessment: %v", err)
	}
}

func TestValidateAssessmentRejectsBadScoreAndBand(t *testing.T) {
	base := RiskAssessment{TransactionID: "t-1", Score: 10, Band: BandLow, ModelVersion: ModelVersion, PolicyVersion: PolicyVersion}
	over := base
	over.Score = 150
	if err := ValidateAssessment(over, nil); !errors.Is(err, ErrInvalidScore) {
		t.Fatalf("want ErrInvalidScore, got %v", err)
	}
	nan := base
	nan.Score = math.NaN()
	if err := ValidateAssessment(nan, nil); !errors.Is(err, ErrInvalidScore) {
		t.Fatalf("want ErrInvalidScore for NaN, got %v", err)
	}
	badBand := base
	badBand.Band = Band("severe")
	if err := ValidateAssessment(badBand, nil); !errors.Is(err, ErrInvalidBand) {
		t.Fatalf("want ErrInvalidBand, got %v", err)
	}
	noVersion := base
	noVersion.ModelVersion = ""
	if err := ValidateAssessment(noVersion, nil); !errors.Is(err, ErrMissingVersion) {
		t.Fatalf("want ErrMissingVersion, got %v", err)
	}
}

func TestSlicesMarshalAsEmptyArrays(t *testing.T) {
	raw, err := json.Marshal(RiskAssessment{TransactionID: "t-1"})
	if err != nil {
		t.Fatalf("marshal assessment: %v", err)
	}
	for _, field := range []string{"signals", "nextChecks", "missingFeatures", "warnings"} {
		if strings.Contains(string(raw), "\""+field+"\":null") {
			t.Fatalf("field %s must marshal as [] not null: %s", field, raw)
		}
	}
	txRaw, err := json.Marshal(Transaction{ID: "t-1"})
	if err != nil {
		t.Fatalf("marshal transaction: %v", err)
	}
	if strings.Contains(string(txRaw), "\"features\":null") {
		t.Fatalf("transaction features must marshal as [] not null: %s", txRaw)
	}
}
