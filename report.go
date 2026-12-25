package main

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
