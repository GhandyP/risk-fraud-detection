package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// Audit actions recorded by the deterministic pipeline. Only these actions can
// be appended to an audit log.
const (
	AuditAssessmentComputed   = "assessment_computed"
	AuditNarrativeAttached    = "narrative_attached"
	AuditReviewRecorded       = "review_recorded"
	AuditCaseCreated          = "case_created"
	AuditCaseActionAuthorized = "case_action_authorized"
	AuditCaseActionRefused    = "case_action_refused"
)

// ErrUnknownAuditAction marks an append with an unsupported action.
var ErrUnknownAuditAction = errors.New("unknown audit action")

// ErrInvalidAuditLog marks a corrupt or out-of-order audit log stream.
var ErrInvalidAuditLog = errors.New("invalid audit log")

// AuditEntry is one immutable record of a decision taken by the pipeline.
type AuditEntry struct {
	Seq           int      `json:"seq"`
	At            string   `json:"at"`
	Action        string   `json:"action"`
	TransactionID string   `json:"transactionId,omitempty"`
	Score         *float64 `json:"score,omitempty"`
	Band          Band     `json:"band,omitempty"`
	ModelVersion  string   `json:"modelVersion,omitempty"`
	PolicyVersion string   `json:"policyVersion,omitempty"`
	Reviewer      string   `json:"reviewer,omitempty"`
	Outcome       string   `json:"outcome,omitempty"`
	CaseID        string   `json:"caseId,omitempty"`
	Detail        string   `json:"detail,omitempty"`
	InputHash     string   `json:"inputHash,omitempty"`
}

// AuditLog is an ordered, append-only log of decision records.
type AuditLog struct {
	entries []AuditEntry
	now     func() time.Time
}

// NewAuditLog returns an empty log using the supplied clock (time.Now when nil).
func NewAuditLog(now func() time.Time) *AuditLog {
	if now == nil {
		now = time.Now
	}
	return &AuditLog{entries: []AuditEntry{}, now: now}
}

// Append adds an entry with the next sequence number and the current clock.
// Unknown actions are rejected. Entries are never rewritten.
func (l *AuditLog) Append(entry AuditEntry) (AuditEntry, error) {
	if !validAuditAction(entry.Action) {
		return AuditEntry{}, fmt.Errorf("%w: %q", ErrUnknownAuditAction, entry.Action)
	}
	entry.Seq = len(l.entries) + 1
	if strings.TrimSpace(entry.At) == "" {
		entry.At = l.now().UTC().Format(time.RFC3339)
	}
	l.entries = append(l.entries, entry)
	return entry, nil
}

// Entries returns a copy of the recorded entries.
func (l *AuditLog) Entries() []AuditEntry {
	return append([]AuditEntry{}, l.entries...)
}

// WriteJSONL writes every entry as one JSON object per line.
func (l *AuditLog) WriteJSONL(out io.Writer) error {
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	for _, entry := range l.entries {
		if err := encoder.Encode(entry); err != nil {
			return fmt.Errorf("encode audit entry %d: %w", entry.Seq, err)
		}
	}
	return nil
}

// WriteFile writes the whole log to a file.
func (l *AuditLog) WriteFile(path string) error {
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create audit file: %w", err)
	}
	defer file.Close()
	return l.WriteJSONL(file)
}

// LoadAuditLogFile loads a JSONL audit file, or returns an empty log when the
// file does not exist yet.
func LoadAuditLogFile(path string, now func() time.Time) (*AuditLog, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return NewAuditLog(now), nil
	}
	if err != nil {
		return nil, fmt.Errorf("open audit file: %w", err)
	}
	defer file.Close()
	return DecodeAuditLog(file, now)
}

// DecodeAuditLog reads JSONL audit entries and enforces the documented
// invariants: contiguous sequence numbers starting at 1 and known actions.
func DecodeAuditLog(r io.Reader, now func() time.Time) (*AuditLog, error) {
	log := NewAuditLog(now)
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	line := 0
	for scanner.Scan() {
		text := strings.TrimSpace(scanner.Text())
		if text == "" {
			continue
		}
		line++
		var entry AuditEntry
		decoder := json.NewDecoder(strings.NewReader(text))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&entry); err != nil {
			return nil, fmt.Errorf("%w: line %d: %v", ErrInvalidAuditLog, line, err)
		}
		if entry.Seq != len(log.entries)+1 {
			return nil, fmt.Errorf("%w: line %d has sequence %d, want %d", ErrInvalidAuditLog, line, entry.Seq, len(log.entries)+1)
		}
		if !validAuditAction(entry.Action) {
			return nil, fmt.Errorf("%w: line %d has unknown action %q", ErrInvalidAuditLog, line, entry.Action)
		}
		log.entries = append(log.entries, entry)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidAuditLog, err)
	}
	return log, nil
}

// HashTransaction returns the hex sha256 of the canonical transaction JSON, so
// every audit record is tied to the exact input that produced it.
func HashTransaction(t Transaction) string {
	raw, err := json.Marshal(t)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func validAuditAction(action string) bool {
	switch action {
	case AuditAssessmentComputed, AuditNarrativeAttached, AuditReviewRecorded,
		AuditCaseCreated, AuditCaseActionAuthorized, AuditCaseActionRefused:
		return true
	}
	return false
}
