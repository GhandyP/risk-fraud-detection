package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Deterministic next-check codes produced outside the rule table.
const (
	NextCheckCollectMissingFeature = "collect_missing_feature"
	NextCheckEscalateToReviewer    = "escalate_to_reviewer"
	NextCheckHoldUntilReview       = "hold_until_review"
	AnomalyCheckCode               = "review_baseline_deviation"
	AnomalyCheckSummary            = "Compare the feature against recent history and confirm the deviation is legitimate."
)

// Score runs the deterministic rule scorer over a normalized transaction.
func Score(t Transaction) (RiskAssessment, error) {
	return ScoreWithBaselines(t, nil)
}

// ScoreWithBaselines runs the deterministic rule scorer plus the optional
// baseline anomaly scorer. Every signal points at a present feature; missing
// policy features are reported explicitly and never treated as zero.
func ScoreWithBaselines(t Transaction, baselines []Baseline) (RiskAssessment, error) {
	if err := ValidateTransaction(t); err != nil {
		return RiskAssessment{}, err
	}
	if err := ValidatePolicy(policyRules); err != nil {
		return RiskAssessment{}, err
	}
	present := map[string]Feature{}
	for _, feature := range t.Features {
		if feature.Present() {
			present[feature.Name] = feature
		}
	}
	signals := []Signal{}
	warnings := []Warning{}
	missingSet := map[string]bool{}
	for _, rule := range policyRules {
		feature, ok := present[rule.Feature]
		if !ok {
			if !missingSet[rule.Feature] {
				missingSet[rule.Feature] = true
				warnings = append(warnings, Warning{
					Code:    WarningMissingFeature,
					Feature: rule.Feature,
					Message: fmt.Sprintf("feature %q is required by the policy and was not observed on the transaction", rule.Feature),
				})
			}
			continue
		}
		value := *feature.Value
		if !ruleFires(rule, value) {
			continue
		}
		signals = append(signals, Signal{
			ID:           rule.ID,
			Code:         rule.Code,
			Feature:      rule.Feature,
			Value:        Round2(value),
			Weight:       rule.Weight,
			Contribution: rule.Weight,
			Direction:    DirectionIncreasesRisk,
			Method:       MethodRule,
			Explanation:  fmt.Sprintf("%s (observed %s = %s)", rule.Explanation, rule.Feature, formatNumber(value)),
		})
	}
	anomalies, anomalyWarnings, err := BaselineAnomalies(t, baselines)
	if err != nil {
		return RiskAssessment{}, err
	}
	signals = append(signals, anomalies...)
	warnings = append(warnings, anomalyWarnings...)
	sort.SliceStable(signals, func(i, j int) bool {
		if signals[i].Contribution != signals[j].Contribution {
			return signals[i].Contribution > signals[j].Contribution
		}
		return signals[i].ID < signals[j].ID
	})
	total := 0.0
	for _, signal := range signals {
		total += signal.Contribution
	}
	score := Round2(total)
	if score > 100 {
		score = 100
	}
	if score < 0 {
		score = 0
	}
	band := BandFor(score)
	missing := sortedKeys(missingSet)
	sortWarnings(warnings)
	assessment := RiskAssessment{
		TransactionID:   t.ID,
		Score:           score,
		Band:            band,
		Signals:         signals,
		NextChecks:      BuildNextChecks(signals, missing, band),
		MissingFeatures: missing,
		Warnings:        warnings,
		ModelVersion:    ModelVersion,
		PolicyVersion:   PolicyVersion,
	}
	if err := ValidateAssessment(assessment, &t); err != nil {
		return RiskAssessment{}, err
	}
	return assessment, nil
}

// BuildNextChecks derives deterministic follow-up checks from the signals, the
// missing features and the band. Order: signal checks (same order as the
// signals), then band checks, then one check per missing feature (sorted).
func BuildNextChecks(signals []Signal, missing []string, band Band) []NextCheck {
	checks := []NextCheck{}
	ruleChecks := map[string]Rule{}
	for _, rule := range policyRules {
		ruleChecks[rule.ID] = rule
	}
	for _, signal := range signals {
		if rule, ok := ruleChecks[signal.ID]; ok {
			checks = append(checks, NextCheck{
				Code:     rule.CheckCode,
				Summary:  rule.CheckSummary,
				SignalID: signal.ID,
				Feature:  signal.Feature,
			})
			continue
		}
		checks = append(checks, NextCheck{
			Code:     AnomalyCheckCode,
			Summary:  AnomalyCheckSummary,
			SignalID: signal.ID,
			Feature:  signal.Feature,
		})
	}
	switch band {
	case BandHigh:
		checks = append(checks, NextCheck{Code: NextCheckEscalateToReviewer, Summary: "Route this assessment to a human reviewer before any case action."})
	case BandCritical:
		checks = append(checks,
			NextCheck{Code: NextCheckEscalateToReviewer, Summary: "Route this assessment to a human reviewer before any case action."},
			NextCheck{Code: NextCheckHoldUntilReview, Summary: "Hold this transaction until a human reviewer records an outcome."},
		)
	}
	orderedMissing := append([]string{}, missing...)
	sort.Strings(orderedMissing)
	for _, feature := range orderedMissing {
		checks = append(checks, NextCheck{
			Code:    NextCheckCollectMissingFeature,
			Summary: fmt.Sprintf("Obtain the missing feature %q before relying on this assessment.", feature),
			Feature: feature,
		})
	}
	return checks
}

// MergeWarnings appends extra warnings and keeps the canonical sorted order.
func MergeWarnings(assessment RiskAssessment, extra []Warning) RiskAssessment {
	merged := append([]Warning{}, assessment.Warnings...)
	merged = append(merged, extra...)
	if merged == nil {
		merged = []Warning{}
	}
	sortWarnings(merged)
	assessment.Warnings = merged
	return assessment
}

func ruleFires(rule Rule, value float64) bool {
	switch rule.Kind {
	case RuleAbove:
		return value >= rule.Threshold
	case RuleBelow:
		return value <= rule.Threshold
	default:
		return false
	}
}

func sortedKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func formatNumber(v float64) string {
	return strings.TrimSuffix(strconv.FormatFloat(Round2(v), 'f', -1, 64), ".0")
}
