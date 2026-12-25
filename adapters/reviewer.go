package adapters

import (
	"errors"
	"fmt"
	"strings"
)

// ErrInvalidDecision marks an incomplete reviewer decision record.
var ErrInvalidDecision = errors.New("invalid reviewer decision")

// DecisionRecord is the boundary shape of a human reviewer decision.
type DecisionRecord struct {
	Outcome  string `json:"outcome"`
	Reviewer string `json:"reviewer"`
	Reason   string `json:"reason"`
}

// Reviewer is the reviewer adapter: it produces the decision record of a
// human reviewer for a transaction. It never authorizes anything by itself.
type Reviewer interface {
	Review(transactionID string) (DecisionRecord, error)
}

// ManualReviewer records a decision supplied explicitly by a human reviewer
// through the CLI flags.
type ManualReviewer struct {
	Outcome  string
	Reviewer string
	Reason   string
}

// Review validates the human decision. A missing transaction id, reviewer,
// reason or an unknown outcome is rejected.
func (m ManualReviewer) Review(transactionID string) (DecisionRecord, error) {
	if strings.TrimSpace(transactionID) == "" {
		return DecisionRecord{}, fmt.Errorf("%w: transaction id is required", ErrInvalidDecision)
	}
	record := DecisionRecord{
		Outcome:  strings.TrimSpace(m.Outcome),
		Reviewer: strings.TrimSpace(m.Reviewer),
		Reason:   strings.TrimSpace(m.Reason),
	}
	if strings.TrimSpace(record.Reviewer) == "" {
		return DecisionRecord{}, fmt.Errorf("%w: reviewer is required", ErrInvalidDecision)
	}
	if strings.TrimSpace(record.Reason) == "" {
		return DecisionRecord{}, fmt.Errorf("%w: reason is required", ErrInvalidDecision)
	}
	switch record.Outcome {
	case "approve", "reject", "request_more_evidence":
	default:
		return DecisionRecord{}, fmt.Errorf("%w: unknown outcome %q", ErrInvalidDecision, record.Outcome)
	}
	return record, nil
}
