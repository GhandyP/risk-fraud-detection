package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/GhandyP/risk-fraud-detection/adapters"
	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/model/gemini"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/genai"
)

const (
	appName          = "risk_fraud_detection"
	explainerName    = "risk_explainer"
	defaultModelName = "gemini-flash-latest"
	scoreToolName    = adapters.AssessmentToolName
)

// NarrativeSchema is the OutputSchema of the explanation agent. Every field is
// text or an array of text: no numeric score, band or weight exists that could
// overwrite a value computed in Go.
func NarrativeSchema() *genai.Schema {
	return &genai.Schema{
		Type:        genai.TypeObject,
		Description: "Text-only narrative explaining a deterministic risk assessment computed in Go. Never restate or invent a score, band or weight.",
		Properties: map[string]*genai.Schema{
			"summary": {
				Type:        genai.TypeString,
				Description: "Short factual summary naming the transaction id, the deterministic band and the model and policy versions.",
			},
			"signals": {
				Type:        genai.TypeArray,
				Description: "One explanation per deterministic signal id listed in the prompt.",
				Items: &genai.Schema{
					Type: genai.TypeObject,
					Properties: map[string]*genai.Schema{
						"signalId": {
							Type:        genai.TypeString,
							Description: "Signal id exactly as listed in the prompt, for example rule.avs_mismatch.",
						},
						"explanation": {
							Type:        genai.TypeString,
							Description: "Plain-language explanation of that signal and the transaction feature it came from.",
						},
					},
					Required: []string{"signalId", "explanation"},
				},
			},
			"uncertainty": {
				Type:        genai.TypeString,
				Description: "Uncertainty statement: missing features, weak signals and what was not evaluated.",
			},
			"proposedChecks": {
				Type:        genai.TypeArray,
				Description: "Additional follow-up checks proposed by the agent, as plain sentences. They never replace the deterministic nextChecks.",
				Items:       &genai.Schema{Type: genai.TypeString},
			},
		},
		Required: []string{"summary", "signals", "uncertainty"},
	}
}

func agentInstruction() string {
	return "You explain a risk assessment that was computed deterministically in Go. " +
		"Call the read_risk_assessment tool before writing and treat it as the only source of the score, band, signals and next checks. " +
		"Never invent, change or recalculate a score, band, weight or contribution, and never state that a transaction is approved, blocked or safe. " +
		"Name the transaction id and the model and policy versions. " +
		"State missing features and weak evidence explicitly as uncertainty. " +
		"Answer only with the JSON object required by the output schema."
}

// ExplainerConfig configures the explanation agent. Model is injected in
// tests so the whole layer runs offline; a nil Model creates the Gemini model.
type ExplainerConfig struct {
	Model       model.LLM
	ModelName   string
	APIKey      string
	Snapshot    adapters.Snapshot
	Assessment  RiskAssessment
	Transaction Transaction
}

// NewExplainerAgent builds the ADK agent with the read-only assessment tool
// and the text-only output schema.
func NewExplainerAgent(ctx context.Context, cfg ExplainerConfig) (agent.Agent, error) {
	modelHandle := cfg.Model
	if modelHandle == nil {
		modelName := cfg.ModelName
		if strings.TrimSpace(modelName) == "" {
			modelName = defaultModelName
		}
		if strings.TrimSpace(cfg.APIKey) == "" {
			return nil, errors.New("GOOGLE_API_KEY is required for the AI explanation; rerun with -no-narrative for the deterministic assessment")
		}
		created, err := gemini.NewModel(ctx, modelName, &genai.ClientConfig{APIKey: cfg.APIKey})
		if err != nil {
			return nil, fmt.Errorf("create gemini model: %w", err)
		}
		modelHandle = created
	}
	assessmentTool, err := adapters.NewReadOnlyAssessmentTool(cfg.Snapshot)
	if err != nil {
		return nil, fmt.Errorf("create read-only assessment tool: %w", err)
	}
	created, err := llmagent.New(llmagent.Config{
		Name:         explainerName,
		Description:  "Explains a deterministic risk assessment without changing its score, band or signals.",
		Model:        modelHandle,
		Instruction:  agentInstruction(),
		Tools:        []tool.Tool{assessmentTool},
		OutputSchema: NarrativeSchema(),
	})
	if err != nil {
		return nil, fmt.Errorf("create explainer agent: %w", err)
	}
	return created, nil
}

// Explain runs one fresh session against the explanation agent and parses the
// structured narrative. The runner keeps its session store in memory per call,
// so one assessment never leaks into the next prompt.
func Explain(ctx context.Context, cfg ExplainerConfig) (*Narrative, error) {
	explainer, err := NewExplainerAgent(ctx, cfg)
	if err != nil {
		return nil, err
	}
	run, err := runner.NewInMemory(appName, explainer)
	if err != nil {
		return nil, fmt.Errorf("create runner: %w", err)
	}
	message := genai.NewContentFromText(buildNarrativePrompt(cfg), genai.RoleUser)
	finalText := ""
	var output any
	for event, runErr := range run.Run(ctx, "user", "run", message, agent.RunConfig{}) {
		if runErr != nil {
			return nil, fmt.Errorf("agent run: %w", runErr)
		}
		if event == nil {
			continue
		}
		if event.Output != nil {
			output = event.Output
		}
		if event.IsFinalResponse() && event.Content != nil {
			for _, part := range event.Content.Parts {
				if part != nil && part.Text != "" {
					finalText += part.Text
				}
			}
		}
	}
	return parseNarrative(output, finalText)
}

func parseNarrative(output any, finalText string) (*Narrative, error) {
	candidates := []string{}
	if strings.TrimSpace(finalText) != "" {
		candidates = append(candidates, finalText)
	}
	if text, ok := output.(string); ok && strings.TrimSpace(text) != "" {
		candidates = append(candidates, text)
	}
	if output != nil && strings.TrimSpace(finalText) == "" {
		if raw, err := json.Marshal(output); err == nil {
			candidates = append(candidates, string(raw))
		}
	}
	if len(candidates) == 0 {
		return nil, errors.New("model returned no narrative JSON")
	}
	var lastErr error
	for _, candidate := range candidates {
		var narrative Narrative
		if err := json.Unmarshal([]byte(stripCodeFence(candidate)), &narrative); err == nil {
			if narrative.Signals == nil {
				narrative.Signals = []SignalExplanation{}
			}
			if narrative.ProposedChecks == nil {
				narrative.ProposedChecks = []string{}
			}
			return &narrative, nil
		} else {
			lastErr = err
		}
	}
	return nil, fmt.Errorf("decode narrative JSON: %w", lastErr)
}

func stripCodeFence(text string) string {
	trimmed := strings.TrimSpace(text)
	if !strings.HasPrefix(trimmed, "```") {
		return trimmed
	}
	if idx := strings.Index(trimmed, "\n"); idx >= 0 {
		trimmed = trimmed[idx+1:]
	} else {
		return ""
	}
	trimmed = strings.TrimSpace(trimmed)
	return strings.TrimSpace(strings.TrimSuffix(trimmed, "```"))
}

func buildNarrativePrompt(cfg ExplainerConfig) string {
	var builder strings.Builder
	builder.WriteString("Write the narrative for a deterministic risk assessment.\n\n")
	builder.WriteString("Use the read_risk_assessment tool to read the deterministic assessment computed in Go. ")
	builder.WriteString("Call it before writing; it is the only source of the score, band, signals and next checks.\n\n")
	fmt.Fprintf(&builder, "Transaction: %s\nScore: %s\nBand: %s\nModel version: %s\nPolicy version: %s\n\n",
		cfg.Assessment.TransactionID, formatNumber(cfg.Assessment.Score), cfg.Assessment.Band, cfg.Assessment.ModelVersion, cfg.Assessment.PolicyVersion)
	builder.WriteString("Cover every signal id exactly once in \"signals\":\n")
	for _, signal := range cfg.Assessment.Signals {
		fmt.Fprintf(&builder, "- %s [code %s, feature %s, contribution %s]\n", signal.ID, signal.Code, signal.Feature, formatNumber(signal.Contribution))
	}
	if len(cfg.Assessment.MissingFeatures) > 0 {
		fmt.Fprintf(&builder, "\nMissing features (state them as unavailable): %s\n", strings.Join(cfg.Assessment.MissingFeatures, ", "))
	}
	if len(cfg.Assessment.Warnings) > 0 {
		builder.WriteString("\nWarnings:\n")
		for _, warning := range cfg.Assessment.Warnings {
			fmt.Fprintf(&builder, "- %s: %s\n", warning.Code, warning.Message)
		}
	}
	builder.WriteString("\nRules:\n")
	builder.WriteString("- Never invent, change or recalculate a score, band, weight or contribution.\n")
	builder.WriteString("- Never state that a transaction is approved, blocked or safe.\n")
	builder.WriteString("- \"uncertainty\" must name missing features, weak signals and what was not evaluated.\n")
	builder.WriteString("- \"proposedChecks\" may add follow-up checks as sentences; the deterministic nextChecks stay authoritative.\n")
	builder.WriteString("- Return only the JSON object required by the output schema: summary, signals, uncertainty, proposedChecks.\n")
	return builder.String()
}

// BuildSnapshot converts the normalized transaction and its deterministic
// assessment into the read-only view served by the ADK tool.
func BuildSnapshot(t Transaction, a RiskAssessment) adapters.Snapshot {
	snapshot := adapters.Snapshot{
		TransactionID: a.TransactionID,
		Features:      make([]adapters.FeatureView, 0, len(t.Features)),
		Assessment: adapters.AssessmentView{
			TransactionID:   a.TransactionID,
			Score:           a.Score,
			Band:            string(a.Band),
			ModelVersion:    a.ModelVersion,
			PolicyVersion:   a.PolicyVersion,
			Signals:         make([]adapters.SignalView, 0, len(a.Signals)),
			NextChecks:      make([]adapters.CheckView, 0, len(a.NextChecks)),
			MissingFeatures: append([]string{}, a.MissingFeatures...),
		},
	}
	for _, feature := range t.Features {
		view := adapters.FeatureView{Name: feature.Name, Unit: feature.Unit}
		if feature.Value != nil {
			value := *feature.Value
			view.Value = &value
		}
		snapshot.Features = append(snapshot.Features, view)
	}
	for _, signal := range a.Signals {
		snapshot.Assessment.Signals = append(snapshot.Assessment.Signals, adapters.SignalView{
			ID: signal.ID, Code: signal.Code, Feature: signal.Feature, Value: signal.Value,
			Weight: signal.Weight, Contribution: signal.Contribution, Direction: signal.Direction, Method: signal.Method,
		})
	}
	for _, check := range a.NextChecks {
		snapshot.Assessment.NextChecks = append(snapshot.Assessment.NextChecks, adapters.CheckView{
			Code: check.Code, Summary: check.Summary, SignalID: check.SignalID, Feature: check.Feature,
		})
	}
	return snapshot
}
