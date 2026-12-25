package adapters

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// Case store errors.
var (
	ErrCaseExists   = errors.New("case already exists")
	ErrCaseNotFound = errors.New("case not found")
)

// CaseRecord is the boundary shape of a governed case.
type CaseRecord struct {
	ID            string  `json:"id"`
	TransactionID string  `json:"transactionId"`
	Action        string  `json:"action"`
	Status        string  `json:"status"`
	Score         float64 `json:"score"`
	Band          string  `json:"band"`
	ModelVersion  string  `json:"modelVersion"`
	PolicyVersion string  `json:"policyVersion"`
	Reviewer      string  `json:"reviewer,omitempty"`
	Outcome       string  `json:"outcome,omitempty"`
	Reason        string  `json:"reason,omitempty"`
	CreatedAt     string  `json:"createdAt"`
}

// CaseStore is the case-management adapter boundary.
type CaseStore interface {
	Save(CaseRecord) error
	Get(id string) (CaseRecord, error)
	List() ([]CaseRecord, error)
}

// MemoryCaseStore keeps cases in memory, keyed by id, safe for concurrent use.
type MemoryCaseStore struct {
	mu    sync.RWMutex
	cases map[string]CaseRecord
}

// NewMemoryCaseStore returns an empty case store.
func NewMemoryCaseStore() *MemoryCaseStore {
	return &MemoryCaseStore{cases: map[string]CaseRecord{}}
}

// Save stores a new case. Existing cases are immutable and cannot be replaced.
func (s *MemoryCaseStore) Save(record CaseRecord) error {
	if strings.TrimSpace(record.ID) == "" {
		return errors.New("case id is required")
	}
	if strings.TrimSpace(record.TransactionID) == "" {
		return errors.New("case transaction id is required")
	}
	if strings.TrimSpace(record.Action) == "" || strings.TrimSpace(record.Status) == "" {
		return errors.New("case action and status are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.cases[record.ID]; exists {
		return fmt.Errorf("%w: %q", ErrCaseExists, record.ID)
	}
	s.cases[record.ID] = record
	return nil
}

// Get returns a case by id.
func (s *MemoryCaseStore) Get(id string) (CaseRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	record, ok := s.cases[id]
	if !ok {
		return CaseRecord{}, fmt.Errorf("%w: %q", ErrCaseNotFound, id)
	}
	return record, nil
}

// List returns every case sorted by id.
func (s *MemoryCaseStore) List() ([]CaseRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	records := make([]CaseRecord, 0, len(s.cases))
	for _, record := range s.cases {
		records = append(records, record)
	}
	sort.SliceStable(records, func(i, j int) bool { return records[i].ID < records[j].ID })
	return records, nil
}
