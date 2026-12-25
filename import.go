package main

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/GhandyP/risk-fraud-detection/adapters"
)

// LoadTransactions reads a transaction document from a file path.
func LoadTransactions(path string) ([]Transaction, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open transactions file: %w", err)
	}
	defer file.Close()
	return DecodeTransactions(file)
}

// DecodeTransactions decodes a transaction document through the adapter and
// validates every transaction against the contract.
func DecodeTransactions(r io.Reader) ([]Transaction, error) {
	records, err := adapters.DecodeTransactions(r)
	if err != nil {
		return nil, err
	}
	return TransactionsFromRecords(records)
}

// TransactionsFromRecords converts adapter records into validated contract
// transactions, sorted by id. Duplicate ids are rejected.
func TransactionsFromRecords(records []adapters.TransactionRecord) ([]Transaction, error) {
	transactions := make([]Transaction, 0, len(records))
	ids := map[string]bool{}
	for _, record := range records {
		tx := Transaction{
			ID:       strings.TrimSpace(record.ID),
			Currency: strings.TrimSpace(record.Currency),
			At:       strings.TrimSpace(record.At),
			Features: make([]Feature, 0, len(record.Features)),
		}
		for _, feature := range record.Features {
			item := Feature{Name: feature.Name, Unit: feature.Unit}
			if feature.Value != nil {
				value := *feature.Value
				item.Value = &value
			}
			tx.Features = append(tx.Features, item)
		}
		if err := ValidateTransaction(tx); err != nil {
			return nil, fmt.Errorf("transaction %q: %w", tx.ID, err)
		}
		if ids[tx.ID] {
			return nil, fmt.Errorf("%w: %q", ErrDuplicateFeature, tx.ID)
		}
		ids[tx.ID] = true
		transactions = append(transactions, tx)
	}
	sort.SliceStable(transactions, func(i, j int) bool { return transactions[i].ID < transactions[j].ID })
	return transactions, nil
}
