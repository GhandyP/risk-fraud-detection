package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var errUnexpectedExplainCall = errors.New("explain must not be called when -no-narrative is set")

func testDeps() dependencies {
	return dependencies{
		getenv: func(string) string { return "" },
		explain: func(context.Context, ExplainerConfig) (*Narrative, error) {
			return nil, errUnexpectedExplainCall
		},
		now: func() time.Time { return time.Date(2026, 1, 16, 12, 0, 0, 0, time.UTC) },
	}
}

func executeCLI(t *testing.T, deps dependencies, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), args, strings.NewReader(stdin), &stdout, &stderr, deps)
	return code, stdout.String(), stderr.String()
}

func TestCLIDeterministicJSONFromFile(t *testing.T) {
	code, stdout, stderr := executeCLI(t, testDeps(), "", "-input", "examples/transaction.json", "-no-narrative")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d stderr=%s", code, stderr)
	}
	if stderr != "" {
		t.Fatalf("expected empty stderr, got %q", stderr)
	}
	var decoded Report
	if err := json.Unmarshal([]byte(stdout), &decoded); err != nil {
		t.Fatalf("stdout is not report JSON: %v\n%s", err, stdout)
	}
	if decoded.Assessment.Score != 100 || decoded.Assessment.Band != BandCritical || !decoded.ReviewRequired {
		t.Fatalf("unexpected report: %+v", decoded)
	}
	if decoded.Narrative != nil {
		t.Fatalf("no narrative expected: %+v", decoded.Narrative)
	}
}

func TestCLIAcceptsTransactionFromStdinAndScoresLow(t *testing.T) {
	raw, err := os.ReadFile("examples/transaction-normal.json")
	if err != nil {
		t.Fatalf("read example: %v", err)
	}
	code, stdout, stderr := executeCLI(t, testDeps(), string(raw), "-no-narrative")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d stderr=%s", code, stderr)
	}
	var decoded Report
	if err := json.Unmarshal([]byte(stdout), &decoded); err != nil {
		t.Fatalf("stdout is not report JSON: %v", err)
	}
	if decoded.Assessment.Band != BandLow || decoded.ReviewRequired {
		t.Fatalf("normal transaction must be low without review: %+v", decoded)
	}
}

func TestCLIDeterministicMarkdownToFile(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "report.md")
	code, stdout, stderr := executeCLI(t, testDeps(), "", "-input", "examples/transaction.json", "-no-narrative", "-format", "markdown", "-export", outPath)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d stderr=%s", code, stderr)
	}
	if stdout != "" {
		t.Fatalf("exported report must not be printed to stdout: %q", stdout)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read exported file: %v", err)
	}
	if !strings.Contains(string(data), "# Risk assessment report") || !strings.Contains(string(data), "| critical |") {
		t.Fatalf("unexpected export content: %s", data)
	}
}

func TestCLIRejectsBatchInputAndBrokenJSON(t *testing.T) {
	code, stdout, stderr := executeCLI(t, testDeps(), "", "-input", "testdata/transactions.json", "-no-narrative")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "exactly one transaction") {
		t.Fatalf("batch input must be rejected with exit 1: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	code, _, _ = executeCLI(t, testDeps(), "{not json", "-no-narrative")
	if code != 1 {
		t.Fatalf("broken JSON must exit 1, got %d", code)
	}
	code, _, stderr = executeCLI(t, testDeps(), "", "-input", "does/not/exist.json", "-no-narrative")
	if code != 1 || !strings.Contains(stderr, "open") {
		t.Fatalf("missing file must exit 1: code=%d stderr=%q", code, stderr)
	}
}

func TestCLIReviewGateExit3WithoutOutputOrFile(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "blocked.json")
	code, stdout, stderr := executeCLI(t, testDeps(), "", "-input", "examples/transaction.json", "-no-narrative", "-case-action", "block", "-export", outPath)
	if code != 3 {
		t.Fatalf("expected exit 3 without reviewer decision, got %d stderr=%s", code, stderr)
	}
	if stdout != "" {
		t.Fatalf("gate failure must not print a report: %q", stdout)
	}
	if !strings.Contains(stderr, "review required") {
		t.Fatalf("gate error must say review required: %q", stderr)
	}
	if _, err := os.Stat(outPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("gate failure must not create the export file: %v", err)
	}
}

func TestCLINonApprovalDecisionStillExits3(t *testing.T) {
	code, _, stderr := executeCLI(t, testDeps(), "", "-input", "examples/transaction.json", "-no-narrative",
		"-case-action", "block", "-decision", "reject", "-reviewer", "ana", "-reason", "legitimate purchase")
	if code != 3 || !strings.Contains(stderr, "review required") {
		t.Fatalf("reject outcome must not authorize the action: code=%d stderr=%q", code, stderr)
	}
}

func TestCLIApprovedCaseActionAuditsEverything(t *testing.T) {
	dir := t.TempDir()
	auditPath := filepath.Join(dir, "audit.jsonl")
	code, stdout, stderr := executeCLI(t, testDeps(), "", "-input", "examples/transaction.json", "-no-narrative",
		"-case-action", "block", "-decision", "approve", "-reviewer", "ana", "-reason", "confirmed fraud pattern", "-audit", auditPath)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d stderr=%s", code, stderr)
	}
	var decoded Report
	if err := json.Unmarshal([]byte(stdout), &decoded); err != nil {
		t.Fatalf("stdout is not report JSON: %v", err)
	}
	log, err := LoadAuditLogFile(auditPath, testDeps().now)
	if err != nil {
		t.Fatalf("load audit log: %v", err)
	}
	actions := []string{}
	for _, entry := range log.Entries() {
		actions = append(actions, entry.Action)
	}
	joined := strings.Join(actions, ",")
	for _, want := range []string{AuditAssessmentComputed, AuditCaseCreated, AuditCaseActionAuthorized} {
		if !strings.Contains(joined, want) {
			t.Fatalf("audit log missing %q: %s", want, joined)
		}
	}
	entries := log.Entries()
	if entries[0].TransactionID != "txn-0002" || entries[0].Score == nil || *entries[0].Score != 100 || entries[0].InputHash == "" {
		t.Fatalf("assessment audit entry incomplete: %+v", entries[0])
	}
	if entries[2].Reviewer != "ana" || entries[2].Outcome != "approve" {
		t.Fatalf("authorization entry must record the reviewer: %+v", entries[2])
	}
}

func TestCLIUsageErrorsAndHelp(t *testing.T) {
	code, _, stderr := executeCLI(t, testDeps(), "", "-nope")
	if code != 2 || !strings.Contains(stderr, "Usage:") {
		t.Fatalf("unknown flag must exit 2 with usage: code=%d stderr=%q", code, stderr)
	}
	code, _, _ = executeCLI(t, testDeps(), "", "-no-narrative", "-format", "pdf")
	if code != 2 {
		t.Fatalf("unknown format must exit 2, got %d", code)
	}
	code, _, _ = executeCLI(t, testDeps(), "", "-no-narrative", "extra-arg")
	if code != 2 {
		t.Fatalf("positional arguments must exit 2, got %d", code)
	}
	code, stdout, stderr := executeCLI(t, testDeps(), "", "-help")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "Exit codes:") {
		t.Fatalf("help must exit 0 on stdout: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestCLIMissingCredentialNamesFix(t *testing.T) {
	code, stdout, stderr := executeCLI(t, testDeps(), "", "-input", "examples/transaction.json")
	if code != 1 || stdout != "" {
		t.Fatalf("expected exit 1 with no output, got code=%d stdout=%q", code, stdout)
	}
	if !strings.Contains(stderr, "GOOGLE_API_KEY") || !strings.Contains(stderr, "-no-narrative") {
		t.Fatalf("credential error must name GOOGLE_API_KEY and -no-narrative: %q", stderr)
	}
}

func TestCLINarratedPathWithInjectedModelAndAudit(t *testing.T) {
	dir := t.TempDir()
	auditPath := filepath.Join(dir, "audit.jsonl")
	deps := testDeps()
	deps.getenv = func(key string) string {
		if key == "GOOGLE_API_KEY" {
			return "test-key"
		}
		return ""
	}
	called := 0
	deps.explain = func(_ context.Context, cfg ExplainerConfig) (*Narrative, error) {
		called++
		if cfg.APIKey != "test-key" || cfg.Assessment.Band != BandCritical {
			t.Fatalf("explainer received unexpected config: %+v", cfg)
		}
		return narrativeFor(t, cfg.Assessment), nil
	}
	code, stdout, stderr := executeCLI(t, deps, "", "-input", "examples/transaction.json", "-audit", auditPath)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d stderr=%s", code, stderr)
	}
	if called != 1 {
		t.Fatalf("expected one explainer call, got %d", called)
	}
	var decoded Report
	if err := json.Unmarshal([]byte(stdout), &decoded); err != nil {
		t.Fatalf("stdout is not report JSON: %v", err)
	}
	if decoded.Narrative == nil || decoded.Narrative.Summary == "" {
		t.Fatalf("narrative missing from report: %+v", decoded)
	}
	log, err := LoadAuditLogFile(auditPath, deps.now)
	if err != nil {
		t.Fatalf("load audit: %v", err)
	}
	found := false
	for _, entry := range log.Entries() {
		if entry.Action == AuditNarrativeAttached {
			found = true
		}
	}
	if !found {
		t.Fatalf("narrative attachment must be audited: %+v", log.Entries())
	}
}

func TestCLINarrativeDriftIsRejected(t *testing.T) {
	deps := testDeps()
	deps.getenv = func(key string) string {
		if key == "GOOGLE_API_KEY" {
			return "test-key"
		}
		return ""
	}
	deps.explain = func(_ context.Context, cfg ExplainerConfig) (*Narrative, error) {
		narrative := narrativeFor(t, cfg.Assessment)
		narrative.Summary = "The score is 12."
		return narrative, nil
	}
	code, stdout, stderr := executeCLI(t, deps, "", "-input", "examples/transaction.json")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "narrative restates the score") {
		t.Fatalf("drifted narrative must exit 1: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestCLIBaselineFileAddsAnomalySignal(t *testing.T) {
	code, stdout, stderr := executeCLI(t, testDeps(), "", "-input", "examples/transaction-normal.json", "-baseline", "examples/baseline.json", "-no-narrative")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d stderr=%s", code, stderr)
	}
	var decoded Report
	if err := json.Unmarshal([]byte(stdout), &decoded); err != nil {
		t.Fatalf("stdout is not report JSON: %v", err)
	}
	if len(decoded.Assessment.Signals) == 0 {
		t.Fatalf("expected a baseline anomaly signal: %+v", decoded.Assessment)
	}
	if decoded.Assessment.Signals[0].Method != MethodBaseline {
		t.Fatalf("expected the baseline signal, got %+v", decoded.Assessment.Signals[0])
	}
}
