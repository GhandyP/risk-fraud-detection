package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func loadFixtureTransactions(t *testing.T) []Transaction {
	t.Helper()
	txs, err := LoadTransactions("testdata/transactions.json")
	if err != nil {
		t.Fatalf("load fixture: %v", err)
	}
	normalized := make([]Transaction, 0, len(txs))
	for _, tx := range txs {
		n, _, err := Normalize(tx)
		if err != nil {
			t.Fatalf("normalize %s: %v", tx.ID, err)
		}
		normalized = append(normalized, n)
	}
	return normalized
}

func TestScoreNormalTransactionIsLowAndClean(t *testing.T) {
	txs := loadFixtureTransactions(t)
	got, err := Score(txs[0])
	if err != nil {
		t.Fatalf("score normal transaction: %v", err)
	}
	if got.Score != 0 || got.Band != BandLow {
		t.Fatalf("normal transaction should score 0/low, got %v/%v", got.Score, got.Band)
	}
	if len(got.Signals) != 0 || len(got.MissingFeatures) != 0 {
		t.Fatalf("unexpected signals or missing features: %+v %v", got.Signals, got.MissingFeatures)
	}
	if got.ModelVersion != ModelVersion || got.PolicyVersion != PolicyVersion {
		t.Fatalf("versions not stamped: %+v", got)
	}
}

func TestScoreSuspiciousTransactionIsClampedCritical(t *testing.T) {
	txs := loadFixtureTransactions(t)
	got, err := Score(txs[1])
	if err != nil {
		t.Fatalf("score suspicious transaction: %v", err)
	}
	if got.Score != 100 || got.Band != BandCritical {
		t.Fatalf("expected clamped 100/critical, got %v/%v", got.Score, got.Band)
	}
	if len(got.Signals) != 18 {
		t.Fatalf("expected 18 fired rules, got %d", len(got.Signals))
	}
	for i := 1; i < len(got.Signals); i++ {
		prev, cur := got.Signals[i-1], got.Signals[i]
		if prev.Contribution < cur.Contribution {
			t.Fatalf("signals must be ordered by contribution desc: %v then %v", prev.Contribution, cur.Contribution)
		}
	}
}

func scoreOf(t *testing.T, features map[string]float64) RiskAssessment {
	t.Helper()
	tx := Transaction{ID: "boundary"}
	for name, value := range features {
		tx.Features = append(tx.Features, Feature{Name: name, Value: Float64(value)})
	}
	got, err := Score(tx)
	if err != nil {
		t.Fatalf("score %v: %v", features, err)
	}
	return got
}

func TestThresholdBoundaryBands(t *testing.T) {
	low := scoreOf(t, map[string]float64{"avs_mismatch": 1})
	if low.Score != 20 || low.Band != BandLow {
		t.Fatalf("20 points must stay low, got %v/%v", low.Score, low.Band)
	}
	medium := scoreOf(t, map[string]float64{"cvv_mismatch": 1})
	if medium.Score != 25 || medium.Band != BandMedium {
		t.Fatalf("25 points must be medium, got %v/%v", medium.Score, medium.Band)
	}
	high := scoreOf(t, map[string]float64{"cvv_mismatch": 1, "avs_mismatch": 1, "is_night": 1})
	if high.Score != 50 || high.Band != BandHigh {
		t.Fatalf("50 points must be high, got %v/%v", high.Score, high.Band)
	}
	critical := scoreOf(t, map[string]float64{"cvv_mismatch": 1, "avs_mismatch": 1, "distinct_countries_24h": 3, "is_new_device": 1})
	if critical.Score != 75 || critical.Band != BandCritical {
		t.Fatalf("75 points must be critical, got %v/%v", critical.Score, critical.Band)
	}
}

func TestMissingFeaturesAreExplicitNotZero(t *testing.T) {
	txs := loadFixtureTransactions(t)
	got, err := Score(txs[2])
	if err != nil {
		t.Fatalf("score sparse transaction: %v", err)
	}
	if got.Score != 0 || got.Band != BandLow {
		t.Fatalf("sparse transaction without firing rules should be 0/low, got %v/%v", got.Score, got.Band)
	}
	if len(got.MissingFeatures) != 15 {
		t.Fatalf("expected 15 missing policy features, got %d: %v", len(got.MissingFeatures), got.MissingFeatures)
	}
	missingWarnings := 0
	for _, warning := range got.Warnings {
		if warning.Code == WarningMissingFeature {
			missingWarnings++
		}
	}
	if missingWarnings != 15 {
		t.Fatalf("expected a missing_feature warning per missing feature, got %d", missingWarnings)
	}
	if len(got.Signals) != 0 {
		t.Fatalf("no rule may fire on a missing feature: %+v", got.Signals)
	}
}

func TestEverySignalPointsToPresentFeature(t *testing.T) {
	txs := loadFixtureTransactions(t)
	for _, tx := range txs {
		got, err := Score(tx)
		if err != nil {
			t.Fatalf("score %s: %v", tx.ID, err)
		}
		for _, signal := range got.Signals {
			feature, ok := tx.Feature(signal.Feature)
			if !ok || !feature.Present() {
				t.Fatalf("%s: signal %s points at absent feature %q", tx.ID, signal.ID, signal.Feature)
			}
		}
	}
}

func TestScoreIsDeterministicAcrossRuns(t *testing.T) {
	txs := loadFixtureTransactions(t)
	first, err := json.Marshal(mustScore(t, txs[1]))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for i := 0; i < 5; i++ {
		again, err := json.Marshal(mustScore(t, txs[1]))
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		if string(again) != string(first) {
			t.Fatalf("run %d differs:\n%s\n%s", i, first, again)
		}
	}
	if strings.Contains(string(first), "null") {
		t.Fatalf("assessment JSON must not contain null slices: %s", first)
	}
}

func mustScore(t *testing.T, tx Transaction) RiskAssessment {
	t.Helper()
	got, err := Score(tx)
	if err != nil {
		t.Fatalf("score %s: %v", tx.ID, err)
	}
	return got
}

func TestNextChecksCoverSignalsBandAndMissing(t *testing.T) {
	txs := loadFixtureTransactions(t)
	suspicious := mustScore(t, txs[1])
	codes := map[string]bool{}
	for _, check := range suspicious.NextChecks {
		codes[check.Code] = true
	}
	for _, want := range []string{"verify_amount_with_cardholder", "escalate_to_reviewer", "hold_until_review"} {
		if !codes[want] {
			t.Fatalf("expected next check %q in %v", want, codes)
		}
	}
	if suspicious.NextChecks[0].SignalID != suspicious.Signals[0].ID {
		t.Fatalf("first next check must follow the first signal, got %+v", suspicious.NextChecks[0])
	}
	last := suspicious.NextChecks[len(suspicious.NextChecks)-1]
	_ = last
	sparse := mustScore(t, txs[2])
	missingChecks := 0
	for _, check := range sparse.NextChecks {
		if check.Code == "collect_missing_feature" {
			missingChecks++
		}
	}
	if missingChecks != 15 {
		t.Fatalf("expected a collect_missing_feature check per missing feature, got %d", missingChecks)
	}
	normal := mustScore(t, txs[0])
	if len(normal.NextChecks) != 0 {
		t.Fatalf("normal low-risk transaction should not propose checks: %+v", normal.NextChecks)
	}
	first := mustScore(t, txs[1]).NextChecks
	for i := 0; i < 3; i++ {
		again := mustScore(t, txs[1]).NextChecks
		for j := range first {
			if first[j] != again[j] {
				t.Fatalf("next checks are not deterministic: %+v vs %+v", first[j], again[j])
			}
		}
	}
}
