package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/GhandyP/risk-fraud-detection/adapters"
)

// Exit codes of the CLI.
const (
	exitOK             = 0
	exitError          = 1
	exitUsage          = 2
	exitReviewRequired = 3
)

// dependencies lets tests inject the model, environment and clock.
type dependencies struct {
	getenv  func(string) string
	explain func(context.Context, ExplainerConfig) (*Narrative, error)
	now     func() time.Time
}

func defaultDependencies() dependencies {
	return dependencies{getenv: os.Getenv, explain: Explain, now: time.Now}
}

const usageText = `Usage: risk-fraud-detection [flags]

Deterministic risk scoring from supplied transaction features, with an optional
schema-constrained explanation. Scores, bands, signals and next checks come
from the versioned Go scorer, never from model prose.

Flags:
  -input <file>       Transaction JSON file (default: stdin)
  -baseline <file>    Optional baseline JSON file for statistical anomalies
  -format <format>    Export format: json or markdown (default json)
  -export <file>      Write the report to a file instead of stdout
  -no-narrative       Skip the AI explanation (works without GOOGLE_API_KEY)
  -case-action <a>    Request a governed case action: investigate or block
  -decision <d>       Reviewer outcome: approve, reject, request_more_evidence
  -reviewer <id>      Human reviewer id recorded in the case and the audit log
  -reason <text>      Reviewer reason recorded in the case and the audit log
  -audit <file>       Append decision records to this JSONL audit log
  -help               Print this help and exit

Exit codes:
  0 success
  1 input, model or validation error
  2 usage error
  3 review required: the requested case action is not authorized by a reviewer
`

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr, defaultDependencies()))
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, deps dependencies) int {
	fs := flag.NewFlagSet("risk-fraud-detection", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	inputPath := fs.String("input", "", "transaction JSON file")
	baselinePath := fs.String("baseline", "", "baseline JSON file")
	format := fs.String("format", FormatJSON, "export format: json or markdown")
	exportPath := fs.String("export", "", "report output file")
	noNarrative := fs.Bool("no-narrative", false, "skip the AI explanation")
	caseAction := fs.String("case-action", "", "governed case action: investigate or block")
	decisionFlag := fs.String("decision", "", "reviewer outcome")
	reviewer := fs.String("reviewer", "", "reviewer id")
	reason := fs.String("reason", "", "reviewer reason")
	auditPath := fs.String("audit", "", "audit JSONL file")
	help := fs.Bool("help", false, "print help")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, usageText)
			return exitOK
		}
		fmt.Fprintf(stderr, "error: %v\n\n%s", err, usageText)
		return exitUsage
	}
	if *help {
		fmt.Fprint(stdout, usageText)
		return exitOK
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "error: unexpected argument %q\n\n%s", fs.Arg(0), usageText)
		return exitUsage
	}
	normalizedFormat := strings.ToLower(strings.TrimSpace(*format))
	if normalizedFormat != FormatJSON && normalizedFormat != FormatMarkdown {
		fmt.Fprintf(stderr, "error: unsupported format %q: use %q or %q\n\n%s", *format, FormatJSON, FormatMarkdown, usageText)
		return exitUsage
	}
	action := CaseAction(strings.TrimSpace(*caseAction))
	if action != "" && !ValidCaseAction(action) {
		fmt.Fprintf(stderr, "error: invalid case action %q: use %q or %q\n\n%s", *caseAction, ActionInvestigate, ActionBlock, usageText)
		return exitUsage
	}

	raw, err := readInput(*inputPath, stdin)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return exitError
	}
	transactions, err := DecodeTransactions(bytes.NewReader(raw))
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return exitError
	}
	if len(transactions) != 1 {
		fmt.Fprintf(stderr, "error: input must contain exactly one transaction, got %d\n", len(transactions))
		return exitError
	}
	normalized, normalizeWarnings, err := Normalize(transactions[0])
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return exitError
	}
	baselines, err := loadBaselines(*baselinePath)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return exitError
	}
	assessment, err := ScoreWithBaselines(normalized, baselines)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return exitError
	}
	assessment = MergeWarnings(assessment, normalizeWarnings)

	auditLog := NewAuditLog(deps.now)
	if _, err := auditLog.Append(AuditEntry{
		Action:        AuditAssessmentComputed,
		TransactionID: assessment.TransactionID,
		Score:         Float64(assessment.Score),
		Band:          assessment.Band,
		ModelVersion:  assessment.ModelVersion,
		PolicyVersion: assessment.PolicyVersion,
		InputHash:     HashTransaction(normalized),
	}); err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return exitError
	}

	var narrative *Narrative
	if !*noNarrative {
		apiKey := strings.TrimSpace(deps.getenv("GOOGLE_API_KEY"))
		if apiKey == "" {
			fmt.Fprintln(stderr, "error: GOOGLE_API_KEY is required for the AI explanation; rerun with -no-narrative for the deterministic assessment")
			return exitError
		}
		narrative, err = deps.explain(ctx, ExplainerConfig{
			APIKey:      apiKey,
			ModelName:   strings.TrimSpace(deps.getenv("ADK_MODEL")),
			Snapshot:    BuildSnapshot(normalized, assessment),
			Assessment:  assessment,
			Transaction: normalized,
		})
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return exitError
		}
		if _, err := auditLog.Append(AuditEntry{Action: AuditNarrativeAttached, TransactionID: assessment.TransactionID, Detail: "explanation attached after deterministic scoring"}); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return exitError
		}
	}
	report, err := Merge(assessment, narrative)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return exitError
	}

	if action != "" {
		decision, decided := reviewerDecision(*decisionFlag, *reviewer, *reason)
		if !decided || decision.Outcome != OutcomeApprove {
			detail := "no reviewer decision recorded"
			if decided {
				detail = "reviewer outcome " + string(decision.Outcome) + " does not authorize the action"
			}
			if _, err := auditLog.Append(AuditEntry{Action: AuditCaseActionRefused, TransactionID: assessment.TransactionID, Detail: string(action) + ": " + detail}); err != nil {
				fmt.Fprintf(stderr, "error: %v\n", err)
				return exitError
			}
			if err := writeAuditIfRequested(*auditPath, auditLog); err != nil {
				fmt.Fprintf(stderr, "error: %v\n", err)
				return exitError
			}
			fmt.Fprintf(stderr, "review required: -case-action %s needs -decision approve -reviewer <id> -reason <text>\n", action)
			return exitReviewRequired
		}
		store := adapters.NewMemoryCaseStore()
		if _, err := OpenCase(store, auditLog, assessment, action, &decision); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return exitError
		}
	}
	if err := writeAuditIfRequested(*auditPath, auditLog); err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return exitError
	}

	if *exportPath != "" {
		if err := WriteReport(*exportPath, report, normalizedFormat); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return exitError
		}
		return exitOK
	}
	rendered, err := Render(report, normalizedFormat)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return exitError
	}
	if _, err := stdout.Write(rendered); err != nil {
		fmt.Fprintf(stderr, "error: write report: %v\n", err)
		return exitError
	}
	return exitOK
}

func readInput(path string, stdin io.Reader) ([]byte, error) {
	if strings.TrimSpace(path) != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("open transaction file: %w", err)
		}
		return data, nil
	}
	data, err := io.ReadAll(stdin)
	if err != nil {
		return nil, fmt.Errorf("read stdin: %w", err)
	}
	return data, nil
}

func loadBaselines(path string) ([]Baseline, error) {
	if strings.TrimSpace(path) == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("open baseline file: %w", err)
	}
	var baselines []Baseline
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&baselines); err != nil {
		return nil, fmt.Errorf("decode baseline file: %w", err)
	}
	for _, baseline := range baselines {
		if err := ValidateBaseline(baseline); err != nil {
			return nil, err
		}
	}
	return baselines, nil
}

func reviewerDecision(decisionFlag, reviewer, reason string) (ReviewDecision, bool) {
	if strings.TrimSpace(decisionFlag) == "" {
		return ReviewDecision{}, false
	}
	decision, err := Decide(ReviewerOutcome(strings.TrimSpace(decisionFlag)), reviewer, reason)
	if err != nil {
		return ReviewDecision{}, false
	}
	return decision, true
}

func writeAuditIfRequested(path string, log *AuditLog) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	existing, err := LoadAuditLogFile(path, log.now)
	if err != nil {
		return err
	}
	for _, entry := range log.Entries() {
		if _, err := existing.Append(entry); err != nil {
			return err
		}
	}
	return existing.WriteFile(path)
}
