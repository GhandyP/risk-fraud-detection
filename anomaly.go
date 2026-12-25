package main

import (
	"errors"
	"fmt"
	"math"
	"sort"
)

// Baseline scoring constants.
const (
	MinBaselineSamples      = 8
	BaselineZThreshold      = 3.5
	BaselineContributionMin = 5.0
	BaselineContributionMax = 20.0
	robustConsistency       = 0.6745
)

// ErrInvalidBaseline marks a malformed baseline document.
var ErrInvalidBaseline = errors.New("invalid baseline")

// Baseline is the historical sample set of one feature used by the statistical
// anomaly scorer.
type Baseline struct {
	Feature string    `json:"feature"`
	Samples []float64 `json:"samples"`
}

// Median returns the median of the values (average of the two middles for an
// even count). The input slice is not modified.
func Median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64{}, values...)
	sort.Float64s(sorted)
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return (sorted[mid-1] + sorted[mid]) / 2
}

// MAD returns the median absolute deviation from the median.
func MAD(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	med := Median(values)
	deviations := make([]float64, 0, len(values))
	for _, v := range values {
		deviations = append(deviations, math.Abs(v-med))
	}
	return Median(deviations)
}

// ValidateBaseline rejects unknown features and non-finite samples.
func ValidateBaseline(b Baseline) error {
	if _, ok := LookupFeature(b.Feature); !ok {
		return fmt.Errorf("%w: unknown feature %q", ErrInvalidBaseline, b.Feature)
	}
	for _, v := range b.Samples {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("%w: feature %q has a non-finite sample", ErrInvalidBaseline, b.Feature)
		}
	}
	return nil
}

// BaselineAnomalies flags feature values that deviate from their baseline by
// BaselineZThreshold robust deviations (median/MAD). Insufficient or flat
// baselines produce an explicit warning instead of an anomaly.
func BaselineAnomalies(t Transaction, baselines []Baseline) ([]Signal, []Warning, error) {
	if len(baselines) == 0 {
		return []Signal{}, []Warning{}, nil
	}
	ordered := append([]Baseline{}, baselines...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].Feature < ordered[j].Feature })
	signals := []Signal{}
	warnings := []Warning{}
	for _, baseline := range ordered {
		if err := ValidateBaseline(baseline); err != nil {
			return nil, nil, err
		}
		if len(baseline.Samples) < MinBaselineSamples {
			warnings = append(warnings, Warning{
				Code:    WarningInsufficientBaseline,
				Feature: baseline.Feature,
				Message: fmt.Sprintf("baseline for %q has %d samples; at least %d are required, so no anomaly was evaluated", baseline.Feature, len(baseline.Samples), MinBaselineSamples),
			})
			continue
		}
		feature, ok := t.Feature(baseline.Feature)
		if !ok || !feature.Present() {
			continue
		}
		value := *feature.Value
		med := Median(baseline.Samples)
		mad := MAD(baseline.Samples)
		if mad == 0 {
			warnings = append(warnings, Warning{
				Code:    WarningFlatBaseline,
				Feature: baseline.Feature,
				Message: fmt.Sprintf("baseline for %q has zero dispersion (median %s), so no robust deviation can be computed", baseline.Feature, formatNumber(med)),
			})
			continue
		}
		deviation := Round2(robustConsistency * (value - med) / mad)
		if math.Abs(deviation) < BaselineZThreshold {
			continue
		}
		contribution := Round2(math.Abs(deviation) * 5)
		if contribution < BaselineContributionMin {
			contribution = BaselineContributionMin
		}
		if contribution > BaselineContributionMax {
			contribution = BaselineContributionMax
		}
		low := Round2(med - BaselineZThreshold*mad/robustConsistency)
		high := Round2(med + BaselineZThreshold*mad/robustConsistency)
		signals = append(signals, Signal{
			ID:           "baseline." + baseline.Feature,
			Code:         "baseline_deviation",
			Feature:      baseline.Feature,
			Value:        Round2(value),
			Weight:       contribution,
			Contribution: contribution,
			Direction:    DirectionAnomaly,
			Method:       MethodBaseline,
			Explanation: fmt.Sprintf("feature %s value %s deviates %s robust deviations from the baseline median %s (span %s..%s, baseline size %d)",
				baseline.Feature, formatNumber(value), formatNumber(deviation), formatNumber(med), formatNumber(low), formatNumber(high), len(baseline.Samples)),
			Evidence: &SignalEvidence{
				Method:       "median_mad",
				BaselineSize: len(baseline.Samples),
				Deviation:    Float64(deviation),
				ExpectedLow:  Float64(low),
				ExpectedHigh: Float64(high),
			},
		})
	}
	sortWarnings(warnings)
	return signals, warnings, nil
}
