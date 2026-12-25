// Package adapters holds the boundaries between the deterministic risk domain
// and external consumers: transaction inputs, feature store, case store,
// reviewer records and the read-only tool exposed to the Google ADK agent.
package adapters

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"sort"
	"strings"
)

// ErrInvalidInput marks a rejected transaction document.
var ErrInvalidInput = errors.New("invalid transaction input")

// FeatureRecord is one supplied feature of a transaction record.
type FeatureRecord struct {
	Name  string   `json:"name"`
	Value *float64 `json:"value"`
	Unit  string   `json:"unit,omitempty"`
}

// TransactionRecord is the boundary shape of a transaction.
type TransactionRecord struct {
	ID       string          `json:"id"`
	Currency string          `json:"currency,omitempty"`
	At       string          `json:"at,omitempty"`
	Features []FeatureRecord `json:"features"`
}

// Source is a transaction stream adapter.
type Source interface {
	Transactions() ([]TransactionRecord, error)
}

// FileSource reads transactions from a JSON file.
type FileSource struct {
	Path string
}

// Transactions implements Source over the file path.
func (f FileSource) Transactions() ([]TransactionRecord, error) {
	file, err := os.Open(f.Path)
	if err != nil {
		return nil, fmt.Errorf("open transactions file: %w", err)
	}
	defer file.Close()
	return DecodeTransactions(file)
}

type transactionDocument struct {
	Transactions []TransactionRecord `json:"transactions"`
}

// DecodeTransactions strictly decodes a transaction document, either a JSON
// array or {"transactions": [...]}, and rejects unknown fields, empty ids,
// empty or duplicate feature names and duplicate transaction ids.
func DecodeTransactions(r io.Reader) ([]TransactionRecord, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("%w: read: %v", ErrInvalidInput, err)
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("%w: empty document", ErrInvalidInput)
	}
	records := []TransactionRecord{}
	if trimmed[0] == '[' {
		decoder := json.NewDecoder(bytes.NewReader(trimmed))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&records); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
	} else {
		var probe map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &probe); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
		if _, isDocument := probe["transactions"]; isDocument {
			var doc transactionDocument
			decoder := json.NewDecoder(bytes.NewReader(trimmed))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&doc); err != nil {
				return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
			}
			records = doc.Transactions
		} else {
			var single TransactionRecord
			decoder := json.NewDecoder(bytes.NewReader(trimmed))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&single); err != nil {
				return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
			}
			records = []TransactionRecord{single}
		}
	}
	if err := validateRecords(records); err != nil {
		return nil, err
	}
	sort.SliceStable(records, func(i, j int) bool { return records[i].ID < records[j].ID })
	return records, nil
}

func validateRecords(records []TransactionRecord) error {
	ids := map[string]bool{}
	for i := range records {
		record := &records[i]
		record.ID = strings.TrimSpace(record.ID)
		if record.ID == "" {
			return fmt.Errorf("%w: transaction id is required", ErrInvalidInput)
		}
		if ids[record.ID] {
			return fmt.Errorf("%w: duplicate transaction id %q", ErrInvalidInput, record.ID)
		}
		ids[record.ID] = true
		if record.Features == nil {
			record.Features = []FeatureRecord{}
		}
		names := map[string]bool{}
		for _, feature := range record.Features {
			name := strings.TrimSpace(feature.Name)
			if name == "" {
				return fmt.Errorf("%w: transaction %q has a feature without a name", ErrInvalidInput, record.ID)
			}
			if names[name] {
				return fmt.Errorf("%w: transaction %q repeats feature %q", ErrInvalidInput, record.ID, name)
			}
			names[name] = true
			if feature.Value != nil && (math.IsNaN(*feature.Value) || math.IsInf(*feature.Value, 0)) {
				return fmt.Errorf("%w: transaction %q feature %q is not finite", ErrInvalidInput, record.ID, name)
			}
		}
	}
	return nil
}
