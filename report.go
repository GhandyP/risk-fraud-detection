package main

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Narrative and merge errors.
var (
	ErrMissingSection             = errors.New("narrative section missing or empty")
	ErrUnknownSignal              = errors.New("narrative references an unknown signal id")
	ErrMissingSignalExplanation   = errors.New("narrative does not explain a deterministic signal")
	ErrDuplicateSignalExplanation = errors.New("narrative explains a signal more than once")
	ErrScoreDrift                 = errors.New("narrative restates the score differently from the deterministic assessment")
	ErrBandDrift                  = errors.New("narrative restates the band differently from the deterministic assessment")
)

var (
	scoreClaimPattern = regexp.MustCompile(`(?i)\bscore\s*(?:of|is|=|:)?\s*"?([0-9]+(?:\.[0-9]+)?)"?`)
	bandClaimPattern  = regexp.MustCompile(`(?i)\bband\s*(?:of|is|=|:)?\s*"?(low|medium|high|critical)"?`)
)

// SignalExplanation is the narrative explanation of one deterministic signal.
type SignalExplanation struct {
	SignalID    string `json:"signalId"`
	Explanation string `json:"explanation"`
}

// Narrative is the text-only explanation produced by the ADK agent. It carries
// no score, band or weight field: the model can never overwrite a value.
type Narrative struct {
	Summary        string              `json:"summary"`
	Signals        []SignalExplanation `json:"signals"`
	Uncertainty    string              `json:"uncertainty"`
	ProposedChecks []string            `json:"proposedChecks"`
}

// Report is the merged result: the deterministic assessment, the optional
// narrative and the deterministic review gate flag.
type Report struct {
	Assessment     RiskAssessment `json:"assessment"`
	Narrative      *Narrative     `json:"narrative,omitempty"`
	ReviewRequired bool           `json:"reviewRequired"`
}

// Merge attaches a narrative to a deterministic assessment without letting the
// narrative change any value. The narrative must cover every section and every
// signal exactly once, must not reference unknown signals and must not restate
// the score or the band differently from the deterministic assessment.
func Merge(assessment RiskAssessment, narrative *Narrative) (Report, error) {
	if err := ValidateAssessment(assessment, nil); err != nil {
		return Report{}, err
	}
	report := Report{Assessment: assessment, ReviewRequired: ReviewRequired(assessment)}
	if narrative == nil {
		return report, nil
	}
	if strings.TrimSpace(narrative.Summary) == "" {
		return Report{}, fmt.Errorf("%w: summary", ErrMissingSection)
	}
	if strings.TrimSpace(narrative.Uncertainty) == "" {
		return Report{}, fmt.Errorf("%w: uncertainty", ErrMissingSection)
	}
	cleaned := &Narrative{
		Summary:        strings.TrimSpace(narrative.Summary),
		Uncertainty:    strings.TrimSpace(narrative.Uncertainty),
		Signals:        []SignalExplanation{},
		ProposedChecks: []string{},
	}
	known := map[string]bool{}
	for _, signal := range assessment.Signals {
		known[signal.ID] = true
	}
	explained := map[string]bool{}
	for _, explanation := range narrative.Signals {
		id := strings.TrimSpace(explanation.SignalID)
		if !known[id] {
			return Report{}, fmt.Errorf("%w: %q", ErrUnknownSignal, id)
		}
		if explained[id] {
			return Report{}, fmt.Errorf("%w: %q", ErrDuplicateSignalExplanation, id)
		}
		if strings.TrimSpace(explanation.Explanation) == "" {
			return Report{}, fmt.Errorf("%w: signal explanation for %q", ErrMissingSection, id)
		}
		explained[id] = true
		cleaned.Signals = append(cleaned.Signals, SignalExplanation{SignalID: id, Explanation: strings.TrimSpace(explanation.Explanation)})
	}
	for _, signal := range assessment.Signals {
		if !explained[signal.ID] {
			return Report{}, fmt.Errorf("%w: %q", ErrMissingSignalExplanation, signal.ID)
		}
	}
	for _, check := range narrative.ProposedChecks {
		trimmed := strings.TrimSpace(check)
		if trimmed == "" {
			return Report{}, fmt.Errorf("%w: empty proposed check", ErrMissingSection)
		}
		cleaned.ProposedChecks = append(cleaned.ProposedChecks, trimmed)
	}
	texts := []string{cleaned.Summary, cleaned.Uncertainty}
	for _, explanation := range cleaned.Signals {
		texts = append(texts, explanation.Explanation)
	}
	texts = append(texts, cleaned.ProposedChecks...)
	for _, text := range texts {
		if err := guardAgainstDrift(assessment, text); err != nil {
			return Report{}, err
		}
	}
	report.Narrative = cleaned
	return report, nil
}

func guardAgainstDrift(assessment RiskAssessment, text string) error {
	for _, match := range scoreClaimPattern.FindAllStringSubmatch(text, -1) {
		value, err := strconv.ParseFloat(match[1], 64)
		if err != nil {
			continue
		}
		if Round2(value) != Round2(assessment.Score) {
			return fmt.Errorf("%w: narrative says %s, deterministic score is %s", ErrScoreDrift, match[1], formatNumber(assessment.Score))
		}
	}
	for _, match := range bandClaimPattern.FindAllStringSubmatch(text, -1) {
		claimed := Band(strings.ToLower(match[1]))
		if claimed != assessment.Band {
			return fmt.Errorf("%w: narrative says %q, deterministic band is %q", ErrBandDrift, claimed, assessment.Band)
		}
	}
	return nil
}
