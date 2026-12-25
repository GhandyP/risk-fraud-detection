package main

import (
	"errors"
	"fmt"
	"time"

	"github.com/GhandyP/risk-fraud-detection/adapters"
)

// CaseAction is the outward action a human may authorize from an assessment.
type CaseAction string

const (
	ActionInvestigate CaseAction = "investigate"
	ActionBlock       CaseAction = "block"
)

// CaseStatus is the lifecycle state of a case.
type CaseStatus string

const (
	CaseOpen       CaseStatus = "open"
	CaseAuthorized CaseStatus = "authorized"
	CaseRejected   CaseStatus = "rejected"
	CaseClosed     CaseStatus = "closed"
)

// Case errors.
var (
	ErrReviewRequired    = errors.New("human review required: a case action needs a recorded approve decision")
	ErrInvalidCaseAction = errors.New("invalid case action")
)

// Case is one governed action attached to an assessment.
type Case struct {
	ID            string          `json:"id"`
	TransactionID string          `json:"transactionId"`
	Action        CaseAction      `json:"action"`
	Status        CaseStatus      `json:"status"`
	Score         float64         `json:"score"`
	Band          Band            `json:"band"`
	ModelVersion  string          `json:"modelVersion"`
	PolicyVersion string          `json:"policyVersion"`
	Reviewer      string          `json:"reviewer,omitempty"`
	Outcome       ReviewerOutcome `json:"outcome,omitempty"`
	Reason        string          `json:"reason,omitempty"`
	CreatedAt     string          `json:"createdAt"`
}

// ValidCaseAction reports whether the action is investigate or block.
func ValidCaseAction(action CaseAction) bool {
	return action == ActionInvestigate || action == ActionBlock
}

// CaseStatusForOutcome maps a reviewer outcome to the resulting case status.
func CaseStatusForOutcome(outcome ReviewerOutcome) (CaseStatus, error) {
	switch outcome {
	case OutcomeApprove:
		return CaseAuthorized, nil
	case OutcomeReject:
		return CaseRejected, nil
	case OutcomeRequestMoreEvidence:
		return CaseOpen, nil
	}
	return "", fmt.Errorf("%w: unknown reviewer outcome %q", ErrReviewRequired, outcome)
}

// CaseID is the deterministic identifier of one reviewed case: transaction,
// action and reviewer outcome, so a rejected attempt and a later approval stay
// distinct immutable records.
func CaseID(transactionID string, action CaseAction, outcome ReviewerOutcome) string {
	return "case-" + transactionID + "-" + string(action) + "-" + string(outcome)
}

// OpenCase creates a case from an existing assessment and an explicit human
// reviewer decision. There is no bypass path: without a reviewer decision the
// action is refused and the refusal is audited. Only an approve outcome
// authorizes the action; reject closes the case as rejected and
// request_more_evidence leaves it open.
func OpenCase(store adapters.CaseStore, audit *AuditLog, assessment RiskAssessment, action CaseAction, decision *ReviewDecision) (Case, error) {
	if err := ValidateAssessment(assessment, nil); err != nil {
		return Case{}, err
	}
	if !ValidCaseAction(action) {
		return Case{}, fmt.Errorf("%w: %q", ErrInvalidCaseAction, action)
	}
	if decision == nil {
		auditCaseRefusal(audit, assessment.TransactionID, action, "no reviewer decision recorded")
		return Case{}, fmt.Errorf("%w: %q needs a recorded reviewer decision", ErrReviewRequired, action)
	}
	if err := ValidateReviewDecision(*decision); err != nil {
		auditCaseRefusal(audit, assessment.TransactionID, action, err.Error())
		return Case{}, err
	}
	status, err := CaseStatusForOutcome(decision.Outcome)
	if err != nil {
		return Case{}, err
	}
	created := Case{
		ID:            CaseID(assessment.TransactionID, action, decision.Outcome),
		TransactionID: assessment.TransactionID,
		Action:        action,
		Status:        status,
		Score:         assessment.Score,
		Band:          assessment.Band,
		ModelVersion:  assessment.ModelVersion,
		PolicyVersion: assessment.PolicyVersion,
		Reviewer:      decision.Reviewer,
		Outcome:       decision.Outcome,
		Reason:        decision.Reason,
		CreatedAt:     auditNow(audit),
	}
	record := adapters.CaseRecord{
		ID: created.ID, TransactionID: created.TransactionID, Action: string(created.Action), Status: string(created.Status),
		Score: created.Score, Band: string(created.Band), ModelVersion: created.ModelVersion, PolicyVersion: created.PolicyVersion,
		Reviewer: created.Reviewer, Outcome: string(created.Outcome), Reason: created.Reason, CreatedAt: created.CreatedAt,
	}
	if err := store.Save(record); err != nil {
		return Case{}, fmt.Errorf("save case: %w", err)
	}
	auditAppend(audit, AuditEntry{Action: AuditCaseCreated, TransactionID: created.TransactionID, CaseID: created.ID, Score: &created.Score, Band: created.Band, Detail: "status " + string(created.Status)})
	switch decision.Outcome {
	case OutcomeApprove:
		auditAppend(audit, AuditEntry{Action: AuditCaseActionAuthorized, TransactionID: created.TransactionID, CaseID: created.ID, Reviewer: decision.Reviewer, Outcome: string(decision.Outcome), Detail: "action " + string(created.Action) + ": " + decision.Reason})
	case OutcomeReject, OutcomeRequestMoreEvidence:
		auditAppend(audit, AuditEntry{Action: AuditReviewRecorded, TransactionID: created.TransactionID, CaseID: created.ID, Reviewer: decision.Reviewer, Outcome: string(decision.Outcome), Detail: decision.Reason})
	}
	return created, nil
}

// ExecuteCaseAction reports whether the case action may be carried out. Only
// an authorized case (a recorded approve outcome) may execute; every other
// attempt is refused and audited.
func ExecuteCaseAction(c Case, audit *AuditLog) error {
	if c.Status != CaseAuthorized {
		auditCaseRefusal(audit, c.TransactionID, c.Action, "case status is "+string(c.Status))
		return fmt.Errorf("%w: case %s is %s", ErrReviewRequired, c.ID, c.Status)
	}
	return nil
}

func auditCaseRefusal(audit *AuditLog, transactionID string, action CaseAction, detail string) {
	auditAppend(audit, AuditEntry{Action: AuditCaseActionRefused, TransactionID: transactionID, Detail: string(action) + ": " + detail})
}

func auditAppend(audit *AuditLog, entry AuditEntry) {
	if audit == nil {
		return
	}
	_, _ = audit.Append(entry)
}

func auditNow(audit *AuditLog) string {
	if audit == nil {
		return time.Now().UTC().Format(time.RFC3339)
	}
	return audit.now().UTC().Format(time.RFC3339)
}
