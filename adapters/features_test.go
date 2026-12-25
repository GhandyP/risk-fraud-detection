package adapters

import (
	"testing"
)

func sampleSnapshot() Snapshot {
	value := 3.0
	return Snapshot{
		TransactionID: "txn-0001",
		Features:      []FeatureView{{Name: "amount_vs_avg_30d", Unit: "ratio", Value: &value}},
		Assessment: AssessmentView{
			TransactionID: "txn-0001",
			Score:         25,
			Band:          "medium",
			ModelVersion:  "risk-model-1.0.0",
			PolicyVersion: "risk-policy-1.0.0",
			Signals: []SignalView{
				{ID: "rule.avs_mismatch", Code: "address_mismatch", Feature: "avs_mismatch", Value: 1, Weight: 20, Contribution: 20, Direction: "increases_risk", Method: "rule"},
				{ID: "rule.night_transaction", Code: "night_transaction", Feature: "is_night", Value: 1, Weight: 5, Contribution: 5, Direction: "increases_risk", Method: "rule"},
			},
			NextChecks: []CheckView{
				{Code: "verify_billing_details", Summary: "Re-check the billing address and cardholder details.", SignalID: "rule.avs_mismatch", Feature: "avs_mismatch"},
				{Code: "confirm_with_cardholder", Summary: "Contact the cardholder to confirm the transaction and its time.", SignalID: "rule.night_transaction", Feature: "is_night"},
			},
			MissingFeatures: []string{"cvv_mismatch"},
		},
	}
}

func TestReadSnapshotFiltersBySignalAndOmitsFeaturesByDefault(t *testing.T) {
	result, err := ReadSnapshot(sampleSnapshot(), ReadRequest{SignalID: "rule.avs_mismatch"})
	if err != nil {
		t.Fatalf("read snapshot: %v", err)
	}
	if len(result.Signals) != 1 || result.Signals[0].ID != "rule.avs_mismatch" {
		t.Fatalf("unexpected filtered signals: %+v", result.Signals)
	}
	if len(result.NextChecks) != 1 || result.NextChecks[0].SignalID != "rule.avs_mismatch" {
		t.Fatalf("next checks must follow the selected signal: %+v", result.NextChecks)
	}
	if len(result.Features) != 0 {
		t.Fatalf("features must be omitted unless requested: %+v", result.Features)
	}
	if result.Score != 25 || result.Band != "medium" || result.ModelVersion != "risk-model-1.0.0" {
		t.Fatalf("assessment header lost: %+v", result)
	}
	full, err := ReadSnapshot(sampleSnapshot(), ReadRequest{IncludeFeatures: true})
	if err != nil {
		t.Fatalf("read full snapshot: %v", err)
	}
	if len(full.Features) != 1 || len(full.Signals) != 2 {
		t.Fatalf("full snapshot incomplete: %+v", full)
	}
}

func TestReadSnapshotRejectsUnknownSignal(t *testing.T) {
	if _, err := ReadSnapshot(sampleSnapshot(), ReadRequest{SignalID: "rule.unknown"}); err == nil {
		t.Fatal("unknown signal id must be rejected")
	}
}

func TestReadOnlyToolIsNamedAndCarriesNoWritePath(t *testing.T) {
	snapshot := sampleSnapshot()
	ts, err := NewReadOnlyAssessmentTool(snapshot)
	if err != nil {
		t.Fatalf("build tool: %v", err)
	}
	if ts.Name() != AssessmentToolName {
		t.Fatalf("unexpected tool name %q", ts.Name())
	}
	if ts.IsLongRunning() {
		t.Fatal("the read-only tool must not be long running")
	}
	snapshot.Assessment.Score = 99
	result, err := ReadSnapshot(cloneSnapshot(snapshot), ReadRequest{})
	if err != nil {
		t.Fatalf("read clone: %v", err)
	}
	if result.Score != 99 {
		t.Fatalf("clone must copy the assessment: %+v", result)
	}
}

func TestFeatureStorePutGetList(t *testing.T) {
	store := NewFeatureStore()
	value := 2.5
	if err := store.Put(FeatureSet{Version: FeatureSetVersion, TransactionID: "txn-0002", Features: []FeatureView{{Name: "tx_count_24h", Value: &value}}}); err != nil {
		t.Fatalf("put: %v", err)
	}
	if err := store.Put(FeatureSet{Version: FeatureSetVersion, TransactionID: "txn-0001"}); err != nil {
		t.Fatalf("put second: %v", err)
	}
	list := store.List()
	if len(list) != 2 || list[0].TransactionID != "txn-0001" || list[1].TransactionID != "txn-0002" {
		t.Fatalf("feature sets must be listed sorted by transaction id: %+v", list)
	}
	got, err := store.Get("txn-0002")
	if err != nil || len(got.Features) != 1 || got.Features[0].Name != "tx_count_24h" {
		t.Fatalf("unexpected get result: %+v err=%v", got, err)
	}
	if _, err := store.Get("missing"); err == nil {
		t.Fatal("unknown transaction id must be rejected")
	}
	if err := store.Put(FeatureSet{Version: "features-v0", TransactionID: "txn-0003"}); err == nil {
		t.Fatal("wrong feature set version must be rejected")
	}
	if err := store.Put(FeatureSet{Version: FeatureSetVersion, TransactionID: " "}); err == nil {
		t.Fatal("empty transaction id must be rejected")
	}
}
