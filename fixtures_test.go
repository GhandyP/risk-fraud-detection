package main

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"
)

func TestFalsePositiveFixtureStaysLow(t *testing.T) {
	txs, err := LoadTransactions("testdata/false_positive.json")
	if err != nil {
		t.Fatalf("load fixture: %v", err)
	}
	if len(txs) != 1 {
		t.Fatalf("expected one transaction, got %d", len(txs))
	}
	normalized, warnings, err := Normalize(txs[0])
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected normalization warnings: %v", warnings)
	}
	assessment, err := Score(normalized)
	if err != nil {
		t.Fatalf("score: %v", err)
	}
	if assessment.Band != BandLow {
		t.Fatalf("false positive fixture must stay low, got %v with score %v", assessment.Band, assessment.Score)
	}
	if len(assessment.Signals) != 1 || assessment.Signals[0].Code != "night_transaction" {
		t.Fatalf("expected exactly the weak night signal, got %+v", assessment.Signals)
	}
	if assessment.Score != 5 {
		t.Fatalf("weak signal must contribute 5 points, got %v", assessment.Score)
	}
}

func TestMissingFeatureFixtureIsExplicit(t *testing.T) {
	txs, err := LoadTransactions("testdata/missing_features.json")
	if err != nil {
		t.Fatalf("load fixture: %v", err)
	}
	normalized, _, err := Normalize(txs[0])
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	assessment, err := Score(normalized)
	if err != nil {
		t.Fatalf("score: %v", err)
	}
	if len(assessment.MissingFeatures) != 16 {
		t.Fatalf("expected 16 missing features, got %d", len(assessment.MissingFeatures))
	}
	if len(assessment.Signals) != 0 || assessment.Score != 0 || assessment.Band != BandLow {
		t.Fatalf("unexpected assessment for missing-only fixture: %+v", assessment)
	}
	hasWarning := false
	for _, warning := range assessment.Warnings {
		if warning.Code == WarningMissingFeature {
			hasWarning = true
		}
	}
	if !hasWarning {
		t.Fatal("missing features must raise missing_feature warnings")
	}
}

func TestBaselineDriftFixture(t *testing.T) {
	raw, err := os.ReadFile("testdata/baseline_drift.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var doc struct {
		Previous Baseline `json:"previous"`
		Current  Baseline `json:"current"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	warnings, err := BaselineDrift(doc.Previous, doc.Current)
	if err != nil {
		t.Fatalf("baseline drift: %v", err)
	}
	if len(warnings) != 1 || warnings[0].Code != WarningBaselineDrift {
		t.Fatalf("expected one baseline_drift warning, got %+v", warnings)
	}
}

func TestThresholdFixturePinsEveryBand(t *testing.T) {
	txs, err := LoadTransactions("testdata/thresholds.json")
	if err != nil {
		t.Fatalf("load fixture: %v", err)
	}
	if len(txs) != 4 {
		t.Fatalf("expected four threshold fixtures, got %d", len(txs))
	}
	wantBand := map[string]Band{"band-low": BandLow, "band-medium": BandMedium, "band-high": BandHigh, "band-critical": BandCritical}
	wantScore := map[string]float64{"band-low": 20, "band-medium": 25, "band-high": 50, "band-critical": 75}
	for _, tx := range txs {
		normalized, _, err := Normalize(tx)
		if err != nil {
			t.Fatalf("normalize %s: %v", tx.ID, err)
		}
		assessment, err := Score(normalized)
		if err != nil {
			t.Fatalf("score %s: %v", tx.ID, err)
		}
		if assessment.Band != wantBand[tx.ID] || assessment.Score != wantScore[tx.ID] {
			t.Fatalf("%s: got %v/%v, want %v/%v", tx.ID, assessment.Score, assessment.Band, wantScore[tx.ID], wantBand[tx.ID])
		}
	}
}

func TestFixtureOutputsContainNoNonFiniteNumbers(t *testing.T) {
	for _, path := range []string{"testdata/transactions.json", "testdata/false_positive.json", "testdata/missing_features.json", "testdata/thresholds.json"} {
		txs, err := LoadTransactions(path)
		if err != nil {
			t.Fatalf("load %s: %v", path, err)
		}
		for _, tx := range txs {
			normalized, _, err := Normalize(tx)
			if err != nil {
				t.Fatalf("normalize %s: %v", path, err)
			}
			assessment, err := Score(normalized)
			if err != nil {
				t.Fatalf("score %s: %v", path, err)
			}
			if math.IsNaN(assessment.Score) || math.IsInf(assessment.Score, 0) {
				t.Fatalf("%s produced a non-finite score", path)
			}
			raw, err := json.Marshal(assessment)
			if err != nil {
				t.Fatalf("marshal %s: %v", path, err)
			}
			text := string(raw)
			if strings.Contains(text, "NaN") || strings.Contains(text, "Inf") || strings.Contains(text, "null") {
				t.Fatalf("%s serialized invalid values: %s", path, text)
			}
		}
	}
}
