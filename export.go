package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Export formats.
const (
	FormatJSON     = "json"
	FormatMarkdown = "markdown"
)

// RenderJSON renders a report as indented JSON with a trailing newline. Field
// order is fixed by the struct definitions, so the output is deterministic.
func RenderJSON(report Report) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(report); err != nil {
		return nil, fmt.Errorf("encode report JSON: %w", err)
	}
	return buffer.Bytes(), nil
}

// RenderMarkdown renders a report as deterministic Markdown: fixed section
// order, fixed table order, no timestamps.
func RenderMarkdown(report Report) ([]byte, error) {
	assessment := report.Assessment
	var out strings.Builder
	out.WriteString("# Risk assessment report\n\n")
	fmt.Fprintf(&out, "- Transaction: %s\n", assessment.TransactionID)
	fmt.Fprintf(&out, "- Score: %s / 100\n", formatNumber(assessment.Score))
	fmt.Fprintf(&out, "- Band: %s\n", assessment.Band)
	fmt.Fprintf(&out, "- Model version: %s\n", assessment.ModelVersion)
	fmt.Fprintf(&out, "- Policy version: %s\n", assessment.PolicyVersion)
	fmt.Fprintf(&out, "- Review required: %s\n\n", yesNo(report.ReviewRequired))

	out.WriteString("## Band thresholds\n\n")
	out.WriteString("| Band | Score range |\n| --- | --- |\n")
	fmt.Fprintf(&out, "| low | %s - %s |\n", "0.00", "24.99")
	fmt.Fprintf(&out, "| medium | %s - %s |\n", "25.00", "49.99")
	fmt.Fprintf(&out, "| high | %s - %s |\n", "50.00", "74.99")
	fmt.Fprintf(&out, "| critical | %s - %s |\n\n", "75.00", "100.00")

	fmt.Fprintf(&out, "## Signals (%d)\n\n", len(assessment.Signals))
	if len(assessment.Signals) == 0 {
		out.WriteString("- none\n\n")
	} else {
		out.WriteString("| Signal | Code | Feature | Value | Weight | Contribution | Method |\n")
		out.WriteString("| --- | --- | --- | --- | --- | --- | --- |\n")
		for _, signal := range assessment.Signals {
			fmt.Fprintf(&out, "| %s | %s | %s | %s | %s | %s | %s |\n",
				signal.ID, signal.Code, signal.Feature, formatNumber(signal.Value),
				formatNumber(signal.Weight), formatNumber(signal.Contribution), signal.Method)
		}
		out.WriteString("\n")
	}

	out.WriteString("## Missing features\n\n")
	if len(assessment.MissingFeatures) == 0 {
		out.WriteString("- none\n\n")
	} else {
		for _, feature := range assessment.MissingFeatures {
			fmt.Fprintf(&out, "- %s\n", feature)
		}
		out.WriteString("\n")
	}

	out.WriteString("## Warnings\n\n")
	if len(assessment.Warnings) == 0 {
		out.WriteString("- none\n\n")
	} else {
		for _, warning := range assessment.Warnings {
			if warning.Feature != "" {
				fmt.Fprintf(&out, "- `%s` (%s): %s\n", warning.Code, warning.Feature, warning.Message)
			} else {
				fmt.Fprintf(&out, "- `%s`: %s\n", warning.Code, warning.Message)
			}
		}
		out.WriteString("\n")
	}

	out.WriteString("## Next checks\n\n")
	if len(assessment.NextChecks) == 0 {
		out.WriteString("- none\n\n")
	} else {
		for i, check := range assessment.NextChecks {
			refs := []string{}
			if check.SignalID != "" {
				refs = append(refs, "signal "+check.SignalID)
			}
			if check.Feature != "" {
				refs = append(refs, "feature "+check.Feature)
			}
			suffix := ""
			if len(refs) > 0 {
				suffix = " (" + strings.Join(refs, ", ") + ")"
			}
			fmt.Fprintf(&out, "%d. `%s` %s%s\n", i+1, check.Code, check.Summary, suffix)
		}
		out.WriteString("\n")
	}

	out.WriteString("## Explanation\n\n")
	if report.Narrative == nil {
		out.WriteString("No explanation was attached: this report contains only the deterministic assessment.\n\n")
	} else {
		fmt.Fprintf(&out, "%s\n\n", report.Narrative.Summary)
		out.WriteString("### Signal explanations\n\n")
		if len(report.Narrative.Signals) == 0 {
			out.WriteString("- none\n\n")
		} else {
			for _, explanation := range report.Narrative.Signals {
				fmt.Fprintf(&out, "- `%s`: %s\n", explanation.SignalID, explanation.Explanation)
			}
			out.WriteString("\n")
		}
		out.WriteString("### Uncertainty\n\n")
		fmt.Fprintf(&out, "%s\n\n", report.Narrative.Uncertainty)
		out.WriteString("### Proposed checks\n\n")
		if len(report.Narrative.ProposedChecks) == 0 {
			out.WriteString("- none\n\n")
		} else {
			for _, check := range report.Narrative.ProposedChecks {
				fmt.Fprintf(&out, "- %s\n", check)
			}
			out.WriteString("\n")
		}
	}

	out.WriteString("## Review gate\n\n")
	out.WriteString("This report never approves, blocks or executes anything. ")
	if report.ReviewRequired {
		out.WriteString("A human reviewer must record an outcome before any case action is executed.\n")
	} else {
		out.WriteString("No review gate is triggered: the band is low without missing evidence or drift warnings.\n")
	}
	return []byte(out.String()), nil
}

// Render renders a report in the requested format.
func Render(report Report, format string) ([]byte, error) {
	switch format {
	case FormatJSON:
		return RenderJSON(report)
	case FormatMarkdown:
		return RenderMarkdown(report)
	}
	return nil, fmt.Errorf("unsupported format %q: use %q or %q", format, FormatJSON, FormatMarkdown)
}

// WriteReport renders and writes a report file.
func WriteReport(path string, report Report, format string) error {
	data, err := Render(report, format)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write report file: %w", err)
	}
	return nil
}

func yesNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}
