package main

import (
	"errors"
	"testing"
)

func TestNormalizeCanonicalizesAndSorts(t *testing.T) {
	tx := Transaction{ID: "t-1", Currency: " usd ", Features: []Feature{
		{Name: " Amount_Ratio ", Value: Float64(4), Unit: "ratio"},
		{Name: "tx_count_1h", Value: Float64(2)},
		{Name: "address_mismatch", Value: Float64(1)},
	}}
	got, warnings, err := Normalize(tx)
	if err != nil {
		t.Fatalf("normalize valid transaction: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("expected no warnings, got %v", warnings)
	}
	if got.Currency != "USD" {
		t.Fatalf("currency not normalized: %q", got.Currency)
	}
	want := []string{"amount_vs_avg_30d", "avs_mismatch", "tx_count_1h"}
	if len(got.Features) != len(want) {
		t.Fatalf("unexpected features: %+v", got.Features)
	}
	for i, name := range want {
		if got.Features[i].Name != name {
			t.Fatalf("feature %d = %q, want %q", i, got.Features[i].Name, name)
		}
	}
	if got.Features[0].Unit != "ratio" {
		t.Fatalf("canonical unit not applied: %q", got.Features[0].Unit)
	}
}

func TestNormalizeTracksUnknownFeatureAndDropsAbsent(t *testing.T) {
	tx := Transaction{ID: "t-1", Features: []Feature{
		{Name: "mystery_signal", Value: Float64(1)},
		{Name: "tx_count_24h", Value: nil},
	}}
	got, warnings, err := Normalize(tx)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if len(got.Features) != 1 || got.Features[0].Name != "mystery_signal" {
		t.Fatalf("unexpected features: %+v", got.Features)
	}
	if len(warnings) != 1 || warnings[0].Code != WarningUnknownFeature || warnings[0].Feature != "mystery_signal" {
		t.Fatalf("unexpected warnings: %+v", warnings)
	}
}

func TestNormalizeRejectsAliasCollisionAndUnitMismatch(t *testing.T) {
	_, _, err := Normalize(Transaction{ID: "t-1", Features: []Feature{
		{Name: "amount_ratio", Value: Float64(1)},
		{Name: "amount_vs_avg_30d", Value: Float64(2)},
	}})
	if !errors.Is(err, ErrDuplicateFeature) {
		t.Fatalf("want ErrDuplicateFeature, got %v", err)
	}
	_, _, err = Normalize(Transaction{ID: "t-1", Features: []Feature{{Name: "tx_count_1h", Value: Float64(1), Unit: "ratio"}}})
	if !errors.Is(err, ErrUnitMismatch) {
		t.Fatalf("want ErrUnitMismatch, got %v", err)
	}
}
