package main

import (
	"errors"
	"fmt"
	"math"
)

// BaselineDriftTolerance is the relative median shift, against the previous
// median, above which a baseline is reported as drifted.
const BaselineDriftTolerance = 0.25

// RescoreResult carries a fresh assessment plus the versions it replaced.
type RescoreResult struct {
	Assessment            RiskAssessment `json:"assessment"`
	PreviousModelVersion  string         `json:"previousModelVersion"`
	PreviousPolicyVersion string         `json:"previousPolicyVersion"`
	VersionChanged        bool           `json:"versionChanged"`
}

// Rescore re-scores a transaction under the current versions. A stored
// assessment is never rewritten: when the model or policy version differs the
// new assessment carries a version_changed warning and the previous versions.
func Rescore(previous RiskAssessment, t Transaction) (RescoreResult, error) {
	if err := ValidateAssessment(previous, nil); err != nil {
		return RescoreResult{}, err
	}
	current, err := Score(t)
	if err != nil {
		return RescoreResult{}, err
	}
	result := RescoreResult{
		Assessment:            current,
		PreviousModelVersion:  previous.ModelVersion,
		PreviousPolicyVersion: previous.PolicyVersion,
	}
	if previous.ModelVersion != current.ModelVersion || previous.PolicyVersion != current.PolicyVersion {
		result.VersionChanged = true
		result.Assessment = MergeWarnings(current, []Warning{{
			Code: WarningVersionChanged,
			Message: fmt.Sprintf("previous assessment used model %s and policy %s; this assessment was computed under model %s and policy %s",
				previous.ModelVersion, previous.PolicyVersion, current.ModelVersion, current.PolicyVersion),
		}})
		if err := ValidateAssessment(result.Assessment, &t); err != nil {
			return RescoreResult{}, err
		}
	}
	return result, nil
}

// BaselineDrift compares two baselines of the same feature and warns when the
// median shifted by more than BaselineDriftTolerance, or when a baseline is
// too small to compare.
func BaselineDrift(previous, current Baseline) ([]Warning, error) {
	if err := ValidateBaseline(previous); err != nil {
		return nil, err
	}
	if err := ValidateBaseline(current); err != nil {
		return nil, err
	}
	if previous.Feature != current.Feature {
		return nil, fmt.Errorf("%w: cannot compare baselines of %q and %q", ErrInvalidBaseline, previous.Feature, current.Feature)
	}
	warnings := []Warning{}
	if len(previous.Samples) < MinBaselineSamples || len(current.Samples) < MinBaselineSamples {
		warnings = append(warnings, Warning{
			Code:    WarningInsufficientBaseline,
			Feature: previous.Feature,
			Message: fmt.Sprintf("baseline comparison for %q needs at least %d samples on both sides (previous %d, current %d)",
				previous.Feature, MinBaselineSamples, len(previous.Samples), len(current.Samples)),
		})
		return warnings, nil
	}
	previousMedian := Median(previous.Samples)
	currentMedian := Median(current.Samples)
	denominator := math.Max(math.Abs(previousMedian), 1e-9)
	shift := math.Abs(currentMedian-previousMedian) / denominator
	if shift > BaselineDriftTolerance {
		warnings = append(warnings, Warning{
			Code:    WarningBaselineDrift,
			Feature: previous.Feature,
			Message: fmt.Sprintf("baseline median for %q shifted %s%% (previous %s -> current %s), above the %s%% tolerance",
				previous.Feature, formatNumber(Round2(shift*100)), formatNumber(previousMedian), formatNumber(currentMedian), formatNumber(BaselineDriftTolerance*100)),
		})
	}
	return warnings, nil
}

// Ensure the drift warnings carry a stable sentinel error when a caller needs one.
var errDriftUnavailable = errors.New("baseline drift comparison unavailable")
