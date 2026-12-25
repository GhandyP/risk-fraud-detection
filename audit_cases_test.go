package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/GhandyP/risk-fraud-detection/adapters"
)

func fixedClock() func() time.Time {
	at := time.Date(2026, 1, 16, 12, 0, 0, 0, time.UTC)
	return func() time.Time { return at }
}

func TestAuditLogAppendsSequencedImmutableEntries(t *testing.T) {
	log := NewAuditLog(fixedClock())
	first, err := log.Append(AuditEntry{Action: AuditAssessmentComputed, TransactionID: "txn-0002", Score: Float64(100), Band: BandCritical, ModelVersion: ModelVersion, PolicyVersion: PolicyVersion})
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	if first.Seq != 1 || first.At != "2026-01-16T12:00:00Z" {
		t.Fatalf("unexpected sequenced entry: %+v", first)
	}
	second, err := log.Append(AuditEntry{Action: AuditNarrativeAttached, TransactionID: "txn-0002"})
	if err != nil {
		t.Fatalf("append second: %v", err)
	}
	if second.Seq != 2 {
		t.Fatalf("expected seq 2, got %d", second.Seq)
	}
	if _, err := log.Append(AuditEntry{Action: "made_up_action"}); !errors.Is(err, ErrUnknownAuditAction) {
		t.Fatalf("want ErrUnknownAuditAction, got %v", err)
	}
	entries := log.Entries()
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}
	entries[0].Action = "tampered"
	if log.Entries()[0].Action != AuditAssessmentComputed {
		t.Fatal("Entries must return a copy so records stay immutable")
	}
}

func TestAuditLogRoundTripsThroughJSONL(t *testing.T) {
	log := NewAuditLog(fixedClock())
	if _, err := log.Append(AuditEntry{Action: AuditAssessmentComputed, TransactionID: "txn-0001", Score: Float64(0), Band: BandLow}); err != nil {
		t.Fatalf("append: %v", err)
	}
	if _, err := log.Append(AuditEntry{Action: AuditCaseActionRefused, TransactionID: "txn-0001", Detail: "no reviewer decision recorded"}); err != nil {
		t.Fatalf("append second: %v", err)
	}
	var buffer bytes.Buffer
	if err := log.WriteJSONL(&buffer); err != nil {
		t.Fatalf("write jsonl: %v", err)
	}
	loaded, err := DecodeAuditLog(strings.NewReader(buffer.String()), fixedClock())
	if err != nil {
		t.Fatalf("decode audit log: %v", err)
	}
	if len(loaded.Entries()) != 2 || loaded.Entries()[1].Action != AuditCaseActionRefused {
		t.Fatalf("unexpected reloaded entries: %+v", loaded.Entries())
	}
	if _, err := DecodeAuditLog(strings.NewReader(`{"seq":3,"at":"2026-01-16T12:00:00Z","action":"assessment_computed"}`), fixedClock()); err == nil {
		t.Fatal("non-contiguous sequence must be rejected")
	}
	if _, err := DecodeAuditLog(strings.NewReader("not json"), fixedClock()); err == nil {
		t.Fatal("broken JSONL must be rejected")
	}
}

func TestOpenCaseRequiresRecordedApproval(t *testing.T) {
	txs := loadFixtureTransactions(t)
	assessment := mustScore(t, txs[1])
	log := NewAuditLog(fixedClock())
	store := adapters.NewMemoryCaseStore()

	if _, err := OpenCase(store, log, assessment, ActionBlock, nil); !errors.Is(err, ErrReviewRequired) {
		t.Fatalf("want ErrReviewRequired without a decision, got %v", err)
	}
	entries := log.Entries()
	if len(entries) != 1 || entries[0].Action != AuditCaseActionRefused {
		t.Fatalf("refusal must be audited: %+v", entries)
	}
	if _, err := OpenCase(store, log, assessment, ActionBlock, &ReviewDecision{Outcome: OutcomeApprove, Reviewer: " ", Reason: "x"}); err == nil {
		t.Fatal("approval without a reviewer must be rejected")
	}
	if _, err := OpenCase(store, log, assessment, CaseAction("freeze"), &ReviewDecision{Outcome: OutcomeApprove, Reviewer: "ana", Reason: "ok"}); !errors.Is(err, ErrInvalidCaseAction) {
		t.Fatalf("want ErrInvalidCaseAction, got %v", err)
	}
	rejected, err := OpenCase(store, log, assessment, ActionBlock, &ReviewDecision{Outcome: OutcomeReject, Reviewer: "ana", Reason: "legitimate purchase"})
	if err != nil {
		t.Fatalf("reject decision must be recorded, not error: %v", err)
	}
	if rejected.Status != CaseRejected {
		t.Fatalf("reject outcome must produce a rejected case, got %q", rejected.Status)
	}
	if err := ExecuteCaseAction(rejected, log); !errors.Is(err, ErrReviewRequired) {
		t.Fatalf("rejected case must not execute an action: %v", err)
	}
	approved, err := OpenCase(store, log, assessment, ActionBlock, &ReviewDecision{Outcome: OutcomeApprove, Reviewer: "ana", Reason: "confirmed fraud pattern"})
	if err != nil {
		t.Fatalf("approve decision: %v", err)
	}
	if approved.Status != CaseAuthorized || approved.ID != "case-txn-0002-block-approve" {
		t.Fatalf("unexpected authorized case: %+v", approved)
	}
	if err := ExecuteCaseAction(approved, log); err != nil {
		t.Fatalf("authorized case must execute: %v", err)
	}
	stored, err := store.List()
	if err != nil {
		t.Fatalf("list cases: %v", err)
	}
	if len(stored) != 2 || stored[0].ID > stored[1].ID {
		t.Fatalf("cases must be stored and sorted by id: %+v", stored)
	}
	actions := map[string]int{}
	for _, entry := range log.Entries() {
		actions[entry.Action]++
	}
	if actions[AuditCaseActionAuthorized] != 1 || actions[AuditCaseCreated] != 2 {
		t.Fatalf("unexpected audit actions: %+v", actions)
	}
}

func TestDecideValidatesReviewerOutcome(t *testing.T) {
	if _, err := Decide(OutcomeApprove, "ana", "confirmed"); err != nil {
		t.Fatalf("valid decision rejected: %v", err)
	}
	if _, err := Decide(ReviewerOutcome("maybe"), "ana", "x"); err == nil {
		t.Fatal("unknown outcome must be rejected")
	}
	if _, err := Decide(OutcomeApprove, "", "x"); err == nil {
		t.Fatal("empty reviewer must be rejected")
	}
	if _, err := Decide(OutcomeApprove, "ana", "  "); err == nil {
		t.Fatal("empty reason must be rejected")
	}
}

func TestHashTransactionIsStableAndSensitive(t *testing.T) {
	txs := loadFixtureTransactions(t)
	first := HashTransaction(txs[0])
	if first != HashTransaction(txs[0]) {
		t.Fatal("hash must be stable")
	}
	if first == HashTransaction(txs[1]) {
		t.Fatal("different transactions must hash differently")
	}
	if len(first) != 64 {
		t.Fatalf("expected sha256 hex, got %q", first)
	}
}

func TestManualReviewerAdapterValidates(t *testing.T) {
	record, err := adapters.ManualReviewer{Outcome: "approve", Reviewer: "ana", Reason: "confirmed"}.Review("txn-0001")
	if err != nil || record.Reviewer != "ana" {
		t.Fatalf("valid manual reviewer rejected: %+v %v", record, err)
	}
	if _, err := (adapters.ManualReviewer{Outcome: "approve", Reviewer: "", Reason: "x"}).Review("txn-0001"); !errors.Is(err, adapters.ErrInvalidDecision) {
		t.Fatalf("want ErrInvalidDecision, got %v", err)
	}
	if _, err := (adapters.ManualReviewer{Outcome: "approve", Reviewer: "ana", Reason: "x"}).Review(" "); !errors.Is(err, adapters.ErrInvalidDecision) {
		t.Fatalf("want ErrInvalidDecision for empty transaction id, got %v", err)
	}
	raw, err := json.Marshal(record)
	if err != nil || !strings.Contains(string(raw), "approve") {
		t.Fatalf("decision record must marshal: %s %v", raw, err)
	}
}
