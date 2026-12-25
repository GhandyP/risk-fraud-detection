package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
)

// Band is the deterministic risk band derived from the score.
type Band string

const (
	BandLow      Band = "low"
	BandMedium   Band = "medium"
	BandHigh     Band = "high"
	BandCritical Band = "critical"
)

// Contract versions stamped on every assessment.
const (
	ModelVersion  = "risk-model-1.0.0"
	PolicyVersion = "risk-policy-1.0.0"
)

// Band thresholds on the 0-100 score scale. Boundaries are inclusive lower bounds.
const (
	BandMediumThreshold   = 25.0
	BandHighThreshold     = 50.0
	BandCriticalThreshold = 75.0
)

// Signal directions and methods.
const (
	DirectionIncreasesRisk = "increases_risk"
	DirectionAnomaly       = "anomaly"
	MethodRule             = "rule"
	MethodBaseline         = "baseline"
)

// Warning codes emitted by the deterministic pipeline.
const (
	WarningMissingFeature       = "missing_feature"
	WarningUnknownFeature       = "unknown_feature"
	WarningInsufficientBaseline = "insufficient_baseline"
	WarningFlatBaseline         = "flat_baseline"
	WarningVersionChanged       = "version_changed"
	WarningBaselineDrift        = "baseline_drift"
)

// Validation errors.
var (
	ErrEmptyTransactionID  = errors.New("transaction id is required")
	ErrNonFiniteNumber     = errors.New("number must be finite")
	ErrDuplicateFeature    = errors.New("duplicate feature")
	ErrEmptyFeatureName    = errors.New("feature name is required")
	ErrInvalidBand         = errors.New("invalid band")
	ErrInvalidScore        = errors.New("score must be between 0 and 100")
	ErrSignalFeatureAbsent = errors.New("signal references a feature that is not present on the transaction")
	ErrMissingVersion      = errors.New("assessment version is required")
)

// Feature is one transaction feature. Value is nil when the feature was not
// observed: a missing feature is never treated as zero.
type Feature struct {
	Name  string   `json:"name"`
	Unit  string   `json:"unit,omitempty"`
	Value *float64 `json:"value,omitempty"`
}

// Present reports whether the feature value was observed.
func (f Feature) Present() bool { return f.Value != nil }

// Float64 returns a pointer to v, for building Feature and SignalEvidence values.
func Float64(v float64) *float64 { return &v }

// Transaction is the input contract: a transaction id plus its supplied features.
type Transaction struct {
	ID       string    `json:"id"`
	Currency string    `json:"currency,omitempty"`
	At       string    `json:"at,omitempty"`
	Features []Feature `json:"features"`
}

// MarshalJSON guarantees that features marshals as [] and never as null.
func (t Transaction) MarshalJSON() ([]byte, error) {
	type alias Transaction
	out := alias(t)
	if out.Features == nil {
		out.Features = []Feature{}
	}
	return json.Marshal(out)
}

// Feature returns the named feature and whether it exists on the transaction.
func (t Transaction) Feature(name string) (Feature, bool) {
	for _, f := range t.Features {
		if f.Name == name {
			return f, true
		}
	}
	return Feature{}, false
}

// SignalEvidence records how a non-rule (baseline) signal was computed.
type SignalEvidence struct {
	Method       string   `json:"method"`
	BaselineSize int      `json:"baselineSize,omitempty"`
	Deviation    *float64 `json:"deviation,omitempty"`
	ExpectedLow  *float64 `json:"expectedLow,omitempty"`
	ExpectedHigh *float64 `json:"expectedHigh,omitempty"`
}

// Signal is one deterministic contributor to the risk score. Feature always
// names a feature that is present on the transaction.
type Signal struct {
	ID           string          `json:"id"`
	Code         string          `json:"code"`
	Feature      string          `json:"feature"`
	Value        float64         `json:"value"`
	Weight       float64         `json:"weight"`
	Contribution float64         `json:"contribution"`
	Direction    string          `json:"direction"`
	Method       string          `json:"method"`
	Explanation  string          `json:"explanation"`
	Evidence     *SignalEvidence `json:"evidence,omitempty"`
}

// NextCheck is one deterministic follow-up check derived from a signal, a
// missing feature or the band.
type NextCheck struct {
	Code     string `json:"code"`
	Summary  string `json:"summary"`
	SignalID string `json:"signalId,omitempty"`
	Feature  string `json:"feature,omitempty"`
}

// Warning is a deterministic data-quality or version warning.
type Warning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Feature string `json:"feature,omitempty"`
}

// RiskAssessment is the contract output: score and band computed in Go, with
// every signal pointing at a transaction feature.
type RiskAssessment struct {
	TransactionID   string      `json:"transactionId"`
	Score           float64     `json:"score"`
	Band            Band        `json:"band"`
	Signals         []Signal    `json:"signals"`
	NextChecks      []NextCheck `json:"nextChecks"`
	MissingFeatures []string    `json:"missingFeatures"`
	Warnings        []Warning   `json:"warnings"`
	ModelVersion    string      `json:"modelVersion"`
	PolicyVersion   string      `json:"policyVersion"`
}

// MarshalJSON guarantees that every exported slice marshals as [].
func (a RiskAssessment) MarshalJSON() ([]byte, error) {
	type alias RiskAssessment
	out := alias(a)
	if out.Signals == nil {
		out.Signals = []Signal{}
	}
	if out.NextChecks == nil {
		out.NextChecks = []NextCheck{}
	}
	if out.MissingFeatures == nil {
		out.MissingFeatures = []string{}
	}
	if out.Warnings == nil {
		out.Warnings = []Warning{}
	}
	return json.Marshal(out)
}

// ReviewerOutcome is the human reviewer decision over a case action.
type ReviewerOutcome string

const (
	OutcomeApprove             ReviewerOutcome = "approve"
	OutcomeReject              ReviewerOutcome = "reject"
	OutcomeRequestMoreEvidence ReviewerOutcome = "request_more_evidence"
)

// ReviewDecision records who decided what, and why.
type ReviewDecision struct {
	Outcome  ReviewerOutcome `json:"outcome"`
	Reviewer string          `json:"reviewer"`
	Reason   string          `json:"reason"`
}

// ValidBand reports whether b is one of the four deterministic bands.
func ValidBand(b Band) bool {
	switch b {
	case BandLow, BandMedium, BandHigh, BandCritical:
		return true
	}
	return false
}

// BandFor maps a score to its band. Boundaries are inclusive lower bounds.
func BandFor(score float64) Band {
	switch {
	case score >= BandCriticalThreshold:
		return BandCritical
	case score >= BandHighThreshold:
		return BandHigh
	case score >= BandMediumThreshold:
		return BandMedium
	default:
		return BandLow
	}
}

// Round2 rounds to two decimals, the documented rounding policy of the scorer.
func Round2(v float64) float64 { return math.Round(v*100) / 100 }

// ValidateTransaction enforces the input contract.
func ValidateTransaction(t Transaction) error {
	if strings.TrimSpace(t.ID) == "" {
		return ErrEmptyTransactionID
	}
	seen := map[string]bool{}
	for _, f := range t.Features {
		if strings.TrimSpace(f.Name) == "" {
			return ErrEmptyFeatureName
		}
		if seen[f.Name] {
			return fmt.Errorf("%w: %q", ErrDuplicateFeature, f.Name)
		}
		seen[f.Name] = true
		if f.Value != nil && (math.IsNaN(*f.Value) || math.IsInf(*f.Value, 0)) {
			return fmt.Errorf("%w: feature %q", ErrNonFiniteNumber, f.Name)
		}
	}
	return nil
}

// ValidateAssessment enforces the output contract. When t is not nil every
// signal must point at a feature that is present on the transaction.
func ValidateAssessment(a RiskAssessment, t *Transaction) error {
	if strings.TrimSpace(a.TransactionID) == "" {
		return ErrEmptyTransactionID
	}
	if math.IsNaN(a.Score) || math.IsInf(a.Score, 0) || a.Score < 0 || a.Score > 100 {
		return ErrInvalidScore
	}
	if !ValidBand(a.Band) {
		return fmt.Errorf("%w: %q", ErrInvalidBand, a.Band)
	}
	if strings.TrimSpace(a.ModelVersion) == "" || strings.TrimSpace(a.PolicyVersion) == "" {
		return ErrMissingVersion
	}
	for _, s := range a.Signals {
		if strings.TrimSpace(s.Feature) == "" {
			return fmt.Errorf("%w: signal %q has no feature", ErrSignalFeatureAbsent, s.ID)
		}
		if math.IsNaN(s.Value) || math.IsNaN(s.Weight) || math.IsNaN(s.Contribution) {
			return fmt.Errorf("%w: signal %q", ErrNonFiniteNumber, s.ID)
		}
		if t != nil {
			feature, ok := t.Feature(s.Feature)
			if !ok || !feature.Present() {
				return fmt.Errorf("%w: signal %q -> %q", ErrSignalFeatureAbsent, s.ID, s.Feature)
			}
		}
	}
	if t != nil {
		for _, name := range a.MissingFeatures {
			if feature, ok := t.Feature(name); ok && feature.Present() {
				return fmt.Errorf("%w: %q is listed as missing but present", ErrDuplicateFeature, name)
			}
		}
	}
	return nil
}
