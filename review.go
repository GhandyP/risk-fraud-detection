package main

import (
	"errors"
	"fmt"
	"strings"
)

// ErrInvalidReviewDecision marks an incomplete reviewer decision.
var ErrInvalidReviewDecision = errors.New("invalid reviewer decision")

// ReviewRequired computes deterministically whether a human reviewer must
// look at the assessment before any case action: high or critical band,
// missing evidence, a version change or a baseline drift warning.
func ReviewRequired(a RiskAssessment) bool {
	if a.Band == BandHigh || a.Band == BandCritical {
		return true
	}
	if len(a.MissingFeatures) > 0 {
		return true
	}
	for _, warning := range a.Warnings {
		switch warning.Code {
		case WarningMissingFeature, WarningVersionChanged, WarningBaselineDrift, WarningInsufficientBaseline:
			return true
		}
	}
	return false
}

// ValidOutcome reports whether the outcome is one of the three supported ones.
func ValidOutcome(outcome ReviewerOutcome) bool {
	switch outcome {
	case OutcomeApprove, OutcomeReject, OutcomeRequestMoreEvidence:
		return true
	}
	return false
}

// ValidateReviewDecision requires an outcome, a named reviewer and a reason.
func ValidateReviewDecision(decision ReviewDecision) error {
	if !ValidOutcome(decision.Outcome) {
		return fmt.Errorf("%w: unknown outcome %q", ErrInvalidReviewDecision, decision.Outcome)
	}
	if strings.TrimSpace(decision.Reviewer) == "" {
		return fmt.Errorf("%w: reviewer is required", ErrInvalidReviewDecision)
	}
	if strings.TrimSpace(decision.Reason) == "" {
		return fmt.Errorf("%w: reason is required", ErrInvalidReviewDecision)
	}
	return nil
}

// Decide validates and normalizes a reviewer decision supplied by the CLI or
// by a reviewer adapter.
func Decide(outcome ReviewerOutcome, reviewer, reason string) (ReviewDecision, error) {
	decision := ReviewDecision{
		Outcome:  outcome,
		Reviewer: strings.TrimSpace(reviewer),
		Reason:   strings.TrimSpace(reason),
	}
	if err := ValidateReviewDecision(decision); err != nil {
		return ReviewDecision{}, err
	}
	return decision, nil
}
