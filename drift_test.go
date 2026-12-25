package main

import (
	"errors"
	"testing"
)

func TestRescoreUnchangedVersionKeepsAssessmentClean(t *testing.T) {
	txs := loadFixtureTransactions(t)
	previous := mustScore(t, txs[0])
	result, err := Rescore(previous, txs[1])
	if err != nil {
		t.Fatalf("rescore: %v", err)
	}
	if result.VersionChanged {
		t.Fatal("same versions must not flag a version change")
	}
	if result.Assessment.Score != 100 || result.Assessment.Band != BandCritical {
		t.Fatalf("unexpected rescored assessment: %v/%v", result.Assessment.Score, result.Assessment.Band)
	}
	for _, warning := range result.Assessment.Warnings {
		if warning.Code == WarningVersionChanged {
			t.Fatal("unexpected version_changed warning")
		}
	}
}

func TestRescoreVersionChangeFlagsNewAssessment(t *testing.T) {
	txs := loadFixtureTransactions(t)
	previous := mustScore(t, txs[0])
	previous.ModelVersion = "risk-model-0.9.0"
	previous.PolicyVersion = "risk-policy-0.9.0"
	before := previous
	result, err := Rescore(previous, txs[0])
	if err != nil {
		t.Fatalf("rescore: %v", err)
	}
	if !result.VersionChanged {
		t.Fatal("version change must be flagged")
	}
	if result.PreviousModelVersion != "risk-model-0.9.0" || result.PreviousPolicyVersion != "risk-policy-0.9.0" {
		t.Fatalf("previous versions not reported: %+v", result)
	}
	if result.Assessment.ModelVersion != ModelVersion || result.Assessment.PolicyVersion != PolicyVersion {
		t.Fatalf("new assessment must carry current versions: %+v", result.Assessment)
	}
	found := false
	for _, warning := range result.Assessment.Warnings {
		if warning.Code == WarningVersionChanged {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected version_changed warning, got %+v", result.Assessment.Warnings)
	}
	if previous.ModelVersion != before.ModelVersion || previous.PolicyVersion != before.PolicyVersion {
		t.Fatal("previous assessment must not be mutated")
	}
}

func TestRescoreRequiresPreviousVersions(t *testing.T) {
	txs := loadFixtureTransactions(t)
	previous := mustScore(t, txs[0])
	previous.ModelVersion = ""
	if _, err := Rescore(previous, txs[0]); !errors.Is(err, ErrMissingVersion) {
		t.Fatalf("want ErrMissingVersion, got %v", err)
	}
}

func TestBaselineDriftDetectsShiftAndStable(t *testing.T) {
	prev := Baseline{Feature: "tx_count_1h", Samples: baselineSamples()}
	stable, err := BaselineDrift(prev, prev)
	if err != nil {
		t.Fatalf("stable baseline drift: %v", err)
	}
	if len(stable) != 0 {
		t.Fatalf("identical baselines must not warn: %+v", stable)
	}
	shifted := Baseline{Feature: "tx_count_1h", Samples: []float64{20, 21, 22, 23, 24, 25, 26, 27}}
	warnings, err := BaselineDrift(prev, shifted)
	if err != nil {
		t.Fatalf("shifted baseline drift: %v", err)
	}
	if len(warnings) != 1 || warnings[0].Code != WarningBaselineDrift {
		t.Fatalf("expected baseline_drift warning, got %+v", warnings)
	}
	if _, err := BaselineDrift(prev, Baseline{Feature: "tx_count_24h", Samples: baselineSamples()}); !errors.Is(err, ErrInvalidBaseline) {
		t.Fatalf("want ErrInvalidBaseline for feature mismatch, got %v", err)
	}
	short, err := BaselineDrift(prev, Baseline{Feature: "tx_count_1h", Samples: []float64{1, 2, 3}})
	if err != nil {
		t.Fatalf("insufficient current baseline must not error: %v", err)
	}
	if len(short) != 1 || short[0].Code != WarningInsufficientBaseline {
		t.Fatalf("expected insufficient_baseline warning, got %+v", short)
	}
}
