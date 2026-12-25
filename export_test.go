package main

import (
	"os"
	"strings"
	"testing"
)

func goldenReport(t *testing.T) Report {
	t.Helper()
	txs := loadFixtureTransactions(t)
	assessment := mustScore(t, txs[1])
	report, err := Merge(assessment, narrativeFor(t, assessment))
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	return report
}

func compareGolden(t *testing.T, path string, got []byte) {
	t.Helper()
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatalf("update golden %s: %v", path, err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s: %v", path, err)
	}
	if string(got) != string(want) {
		t.Fatalf("%s does not match the golden file\n--- got ---\n%s\n--- want ---\n%s", path, got, want)
	}
}

func TestRenderJSONMatchesGolden(t *testing.T) {
	report := goldenReport(t)
	first, err := RenderJSON(report)
	if err != nil {
		t.Fatalf("render json: %v", err)
	}
	second, err := RenderJSON(goldenReport(t))
	if err != nil {
		t.Fatalf("render json twice: %v", err)
	}
	if string(first) != string(second) {
		t.Fatal("JSON rendering must be deterministic")
	}
	compareGolden(t, "testdata/golden_assessment.json", first)
}

func TestRenderMarkdownMatchesGolden(t *testing.T) {
	report := goldenReport(t)
	first, err := RenderMarkdown(report)
	if err != nil {
		t.Fatalf("render markdown: %v", err)
	}
	compareGolden(t, "testdata/golden_assessment.md", first)
	for _, want := range []string{"# Risk assessment report", "## Band thresholds", "## Signals", "## Missing features", "## Warnings", "## Next checks", "## Explanation", "## Review gate", "| low |", "| critical |"} {
		if !strings.Contains(string(first), want) {
			t.Fatalf("markdown missing section %q", want)
		}
	}
}

func TestRenderMarkdownWithoutNarrativeStatesIt(t *testing.T) {
	txs := loadFixtureTransactions(t)
	assessment := mustScore(t, txs[0])
	report, err := Merge(assessment, nil)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	data, err := RenderMarkdown(report)
	if err != nil {
		t.Fatalf("render markdown: %v", err)
	}
	text := string(data)
	if !strings.Contains(text, "No explanation was attached") {
		t.Fatalf("missing narrative must be stated explicitly:\n%s", text)
	}
	if !strings.Contains(text, "Review required: no") {
		t.Fatalf("review flag missing:\n%s", text)
	}
	if !strings.Contains(text, "- none") {
		t.Fatalf("empty lists must render as none:\n%s", text)
	}
}

func TestRenderRejectsUnknownFormat(t *testing.T) {
	txs := loadFixtureTransactions(t)
	assessment := mustScore(t, txs[0])
	if _, err := Render(Report{Assessment: assessment}, "pdf"); err == nil {
		t.Fatal("unknown format must be rejected")
	}
}
