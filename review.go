package main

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
