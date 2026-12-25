package main

import (
	"context"
	"encoding/json"
	"errors"
	"iter"
	"os"
	"strings"
	"testing"

	"github.com/GhandyP/risk-fraud-detection/adapters"
	"google.golang.org/adk/v2/model"
	"google.golang.org/genai"
)

type fakeModel struct {
	name     string
	calls    int
	requests []*model.LLMRequest
	reply    string
	err      error
}

func (f *fakeModel) Name() string { return f.name }

func (f *fakeModel) Capabilities() model.Capabilities {
	return model.Capabilities{AcceptsOutputSchemaAndTools: true}
}

func (f *fakeModel) GenerateContent(_ context.Context, req *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	return func(yield func(*model.LLMResponse, error) bool) {
		f.calls++
		f.requests = append(f.requests, req)
		if f.err != nil {
			yield(nil, f.err)
			return
		}
		yield(&model.LLMResponse{
			Content:      genai.NewContentFromText(f.reply, genai.RoleModel),
			FinishReason: genai.FinishReasonStop,
		}, nil)
	}
}

func explainerFixture(t *testing.T) (Transaction, RiskAssessment, adapters.Snapshot) {
	t.Helper()
	txs := loadFixtureTransactions(t)
	assessment := mustScore(t, txs[1])
	return txs[1], assessment, BuildSnapshot(txs[1], assessment)
}

func validNarrativeJSON(t *testing.T, assessment RiskAssessment) string {
	t.Helper()
	narrative := Narrative{
		Summary:     "Transaction " + assessment.TransactionID + " scored " + formatNumber(assessment.Score) + " in band " + string(assessment.Band) + ".",
		Uncertainty: "All policy features were observed; no baseline was supplied.",
	}
	for _, signal := range assessment.Signals {
		narrative.Signals = append(narrative.Signals, SignalExplanation{
			SignalID:    signal.ID,
			Explanation: "Signal " + signal.Code + " came from feature " + signal.Feature + ".",
		})
	}
	raw, err := json.Marshal(narrative)
	if err != nil {
		t.Fatalf("marshal narrative: %v", err)
	}
	return string(raw)
}

func assertNoNumericSchema(t *testing.T, schema *genai.Schema) {
	t.Helper()
	if schema == nil {
		return
	}
	if schema.Type == genai.TypeNumber || schema.Type == genai.TypeInteger {
		t.Fatalf("narrative schema must not contain numeric field: %+v", schema)
	}
	for name, prop := range schema.Properties {
		if prop == nil {
			t.Fatalf("nil property %q", name)
		}
		for _, forbidden := range []string{"score", "band", "weight", "contribution"} {
			if strings.EqualFold(name, forbidden) {
				t.Fatalf("narrative schema must not expose %q", name)
			}
		}
		assertNoNumericSchema(t, prop)
	}
	assertNoNumericSchema(t, schema.Items)
}

func TestNarrativeSchemaExposesTextOnly(t *testing.T) {
	schema := NarrativeSchema()
	if schema.Type != genai.TypeObject {
		t.Fatalf("expected object schema, got %v", schema.Type)
	}
	for _, key := range []string{"summary", "signals", "uncertainty", "proposedChecks"} {
		if _, ok := schema.Properties[key]; !ok {
			t.Fatalf("missing schema property %q", key)
		}
	}
	if len(schema.Properties) != 4 {
		t.Fatalf("narrative schema must expose exactly four text sections, got %d", len(schema.Properties))
	}
	assertNoNumericSchema(t, schema)
}

func requestText(req *model.LLMRequest) string {
	var builder strings.Builder
	if req.Config != nil && req.Config.SystemInstruction != nil {
		for _, part := range req.Config.SystemInstruction.Parts {
			builder.WriteString(part.Text)
			builder.WriteString("\n")
		}
	}
	for _, content := range req.Contents {
		for _, part := range content.Parts {
			builder.WriteString(part.Text)
			builder.WriteString("\n")
		}
	}
	return builder.String()
}

func TestExplainUsesInjectedModelToolAndSchema(t *testing.T) {
	tx, assessment, snapshot := explainerFixture(t)
	fake := &fakeModel{name: "fake-gemini", reply: validNarrativeJSON(t, assessment)}
	narrative, err := Explain(context.Background(), ExplainerConfig{
		Model:       fake,
		ModelName:   "fake-model",
		Snapshot:    snapshot,
		Assessment:  assessment,
		Transaction: tx,
	})
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	if fake.calls != 1 {
		t.Fatalf("expected exactly one model call, got %d", fake.calls)
	}
	if narrative == nil || len(narrative.Signals) != len(assessment.Signals) {
		t.Fatalf("expected narrative covering %d signals, got %+v", len(assessment.Signals), narrative)
	}
	req := fake.requests[0]
	if len(req.Tools) != 1 {
		t.Fatalf("only the read-only assessment tool may be exposed, got %d tools", len(req.Tools))
	}
	if _, ok := req.Tools[adapters.AssessmentToolName]; !ok {
		t.Fatalf("read-only assessment tool not registered: %v", req.Tools)
	}
	joined := requestText(req)
	if !strings.Contains(joined, "rule.cvv_mismatch") || !strings.Contains(joined, string(assessment.Band)) {
		t.Fatalf("prompt must name signal ids and band, got %q", joined)
	}
	if !strings.Contains(strings.ToLower(joined), "never") {
		t.Fatalf("instruction must forbid changing values, got %q", joined)
	}
	if req.Config == nil || req.Config.ResponseSchema == nil {
		t.Fatal("expected a response schema on the model request")
	}
	assertNoNumericSchema(t, req.Config.ResponseSchema)
}

func TestExplainPropagatesModelError(t *testing.T) {
	_, assessment, snapshot := explainerFixture(t)
	fake := &fakeModel{name: "fake-gemini", err: errors.New("model exploded")}
	_, err := Explain(context.Background(), ExplainerConfig{Model: fake, Snapshot: snapshot, Assessment: assessment})
	if err == nil || !strings.Contains(err.Error(), "model exploded") {
		t.Fatalf("model error must propagate, got %v", err)
	}
}

func TestExplainRejectsNonJSONNarrative(t *testing.T) {
	_, assessment, snapshot := explainerFixture(t)
	fake := &fakeModel{name: "fake-gemini", reply: "Here is a friendly risk summary."}
	if _, err := Explain(context.Background(), ExplainerConfig{Model: fake, Snapshot: snapshot, Assessment: assessment}); err == nil {
		t.Fatal("non-JSON narrative must be rejected")
	}
}

func TestExplainRequiresAPIKeyWithoutInjectedModel(t *testing.T) {
	_, assessment, snapshot := explainerFixture(t)
	_, err := Explain(context.Background(), ExplainerConfig{Snapshot: snapshot, Assessment: assessment})
	if err == nil {
		t.Fatal("expected a missing credential error")
	}
	if !strings.Contains(err.Error(), "GOOGLE_API_KEY") || !strings.Contains(err.Error(), "-no-narrative") {
		t.Fatalf("error must name GOOGLE_API_KEY and -no-narrative, got %v", err)
	}
}

func TestExplainLiveSkippedWithoutKey(t *testing.T) {
	if os.Getenv("GOOGLE_API_KEY") == "" {
		t.Skip("GOOGLE_API_KEY is not set; live Gemini round trip not executed")
	}
	_, assessment, snapshot := explainerFixture(t)
	narrative, err := Explain(context.Background(), ExplainerConfig{
		APIKey:     os.Getenv("GOOGLE_API_KEY"),
		ModelName:  os.Getenv("ADK_MODEL"),
		Snapshot:   snapshot,
		Assessment: assessment,
	})
	if err != nil {
		t.Fatalf("live explain: %v", err)
	}
	if narrative == nil || strings.TrimSpace(narrative.Summary) == "" {
		t.Fatalf("live narrative empty: %+v", narrative)
	}
}
