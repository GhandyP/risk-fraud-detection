package adapters

import (
	"fmt"
	"sort"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"
)

// AssessmentToolName is the name of the only tool exposed to the ADK agent.
const AssessmentToolName = "read_risk_assessment"

// FeatureView is the read-only view of one transaction feature.
type FeatureView struct {
	Name  string   `json:"name"`
	Unit  string   `json:"unit,omitempty"`
	Value *float64 `json:"value,omitempty"`
}

// SignalView is the read-only view of one deterministic signal.
type SignalView struct {
	ID           string  `json:"id"`
	Code         string  `json:"code"`
	Feature      string  `json:"feature"`
	Value        float64 `json:"value"`
	Weight       float64 `json:"weight"`
	Contribution float64 `json:"contribution"`
	Direction    string  `json:"direction"`
	Method       string  `json:"method"`
}

// CheckView is the read-only view of one deterministic next check.
type CheckView struct {
	Code     string `json:"code"`
	Summary  string `json:"summary"`
	SignalID string `json:"signalId,omitempty"`
	Feature  string `json:"feature,omitempty"`
}

// AssessmentView is the read-only view of a deterministic assessment.
type AssessmentView struct {
	TransactionID   string       `json:"transactionId"`
	Score           float64      `json:"score"`
	Band            string       `json:"band"`
	ModelVersion    string       `json:"modelVersion"`
	PolicyVersion   string       `json:"policyVersion"`
	Signals         []SignalView `json:"signals"`
	NextChecks      []CheckView  `json:"nextChecks"`
	MissingFeatures []string     `json:"missingFeatures"`
}

// Snapshot is the complete read-only surface the agent may read: the consumed
// transaction features and the deterministic assessment computed in Go.
type Snapshot struct {
	TransactionID string         `json:"transactionId"`
	Features      []FeatureView  `json:"features"`
	Assessment    AssessmentView `json:"assessment"`
}

// ReadRequest selects an optional signal and optionally the feature values.
type ReadRequest struct {
	SignalID        string `json:"signalId,omitempty" jsonschema:"Optional signal id to filter, for example rule.avs_mismatch."`
	IncludeFeatures bool   `json:"includeFeatures,omitempty" jsonschema:"Set true to include the transaction feature values in the result."`
}

// ReadResult is the filtered read-only slice returned by the tool.
type ReadResult struct {
	TransactionID   string        `json:"transactionId"`
	Score           float64       `json:"score"`
	Band            string        `json:"band"`
	ModelVersion    string        `json:"modelVersion"`
	PolicyVersion   string        `json:"policyVersion"`
	Signals         []SignalView  `json:"signals"`
	NextChecks      []CheckView   `json:"nextChecks"`
	MissingFeatures []string      `json:"missingFeatures"`
	Features        []FeatureView `json:"features"`
}

// ReadSnapshot returns a filtered, independent copy of the snapshot. Unknown
// signal ids are rejected instead of silently returning empty data.
func ReadSnapshot(snapshot Snapshot, req ReadRequest) (ReadResult, error) {
	assessment := snapshot.Assessment
	result := ReadResult{
		TransactionID:   assessment.TransactionID,
		Score:           assessment.Score,
		Band:            assessment.Band,
		ModelVersion:    assessment.ModelVersion,
		PolicyVersion:   assessment.PolicyVersion,
		Signals:         []SignalView{},
		NextChecks:      []CheckView{},
		MissingFeatures: append([]string{}, assessment.MissingFeatures...),
		Features:        []FeatureView{},
	}
	if req.SignalID != "" {
		found := false
		for _, signal := range assessment.Signals {
			if signal.ID == req.SignalID {
				found = true
				break
			}
		}
		if !found {
			return ReadResult{}, fmt.Errorf("unknown signal id %q", req.SignalID)
		}
	}
	for _, signal := range assessment.Signals {
		if req.SignalID != "" && signal.ID != req.SignalID {
			continue
		}
		result.Signals = append(result.Signals, signal)
	}
	for _, check := range assessment.NextChecks {
		if req.SignalID != "" && check.SignalID != req.SignalID {
			continue
		}
		result.NextChecks = append(result.NextChecks, check)
	}
	if req.IncludeFeatures {
		for _, feature := range snapshot.Features {
			copied := feature
			if feature.Value != nil {
				value := *feature.Value
				copied.Value = &value
			}
			result.Features = append(result.Features, copied)
		}
	}
	return result, nil
}

// NewReadOnlyAssessmentTool builds the ADK function tool over a private copy
// of the snapshot. The tool has no write path and no network access.
func NewReadOnlyAssessmentTool(snapshot Snapshot) (tool.Tool, error) {
	private := cloneSnapshot(snapshot)
	return functiontool.New(functiontool.Config{
		Name:        AssessmentToolName,
		Description: "Read-only access to the deterministic risk assessment computed in Go: score, band, signals, missing features and next checks. It never modifies any value and never scores or decides anything.",
	}, func(_ agent.Context, req ReadRequest) (ReadResult, error) {
		return ReadSnapshot(private, req)
	})
}

func cloneSnapshot(snapshot Snapshot) Snapshot {
	cloned := Snapshot{
		TransactionID: snapshot.TransactionID,
		Features:      make([]FeatureView, 0, len(snapshot.Features)),
		Assessment:    snapshot.Assessment,
	}
	for _, feature := range snapshot.Features {
		copied := feature
		if feature.Value != nil {
			value := *feature.Value
			copied.Value = &value
		}
		cloned.Features = append(cloned.Features, copied)
	}
	assessment := snapshot.Assessment
	assessment.Signals = append([]SignalView{}, snapshot.Assessment.Signals...)
	assessment.NextChecks = append([]CheckView{}, snapshot.Assessment.NextChecks...)
	assessment.MissingFeatures = append([]string{}, snapshot.Assessment.MissingFeatures...)
	cloned.Assessment = assessment
	sort.SliceStable(cloned.Features, func(i, j int) bool { return cloned.Features[i].Name < cloned.Features[j].Name })
	return cloned
}
