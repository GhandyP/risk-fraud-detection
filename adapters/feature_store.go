package adapters

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// FeatureSetVersion is the versioned identifier of the normalized feature set.
const FeatureSetVersion = "features-v1"

// ErrFeatureSetNotFound is returned when the store has no set for a transaction.
var ErrFeatureSetNotFound = errors.New("feature set not found")

// FeatureSet is the normalized, versioned feature snapshot of one transaction.
type FeatureSet struct {
	Version       string        `json:"version"`
	TransactionID string        `json:"transactionId"`
	Features      []FeatureView `json:"features"`
}

// FeatureStore is an in-memory feature store adapter keyed by transaction id.
type FeatureStore struct {
	mu   sync.RWMutex
	sets map[string]FeatureSet
}

// NewFeatureStore returns an empty store.
func NewFeatureStore() *FeatureStore {
	return &FeatureStore{sets: map[string]FeatureSet{}}
}

// Put stores a validated feature set with a deterministic feature order.
func (s *FeatureStore) Put(set FeatureSet) error {
	if set.Version != FeatureSetVersion {
		return fmt.Errorf("unsupported feature set version %q, want %q", set.Version, FeatureSetVersion)
	}
	if strings.TrimSpace(set.TransactionID) == "" {
		return errors.New("feature set transaction id is required")
	}
	copied := FeatureSet{Version: set.Version, TransactionID: set.TransactionID, Features: make([]FeatureView, 0, len(set.Features))}
	for _, feature := range set.Features {
		item := feature
		if feature.Value != nil {
			value := *feature.Value
			item.Value = &value
		}
		copied.Features = append(copied.Features, item)
	}
	sort.SliceStable(copied.Features, func(i, j int) bool { return copied.Features[i].Name < copied.Features[j].Name })
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sets[set.TransactionID] = copied
	return nil
}

// Get returns the feature set of a transaction.
func (s *FeatureStore) Get(transactionID string) (FeatureSet, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	set, ok := s.sets[transactionID]
	if !ok {
		return FeatureSet{}, fmt.Errorf("%w: %q", ErrFeatureSetNotFound, transactionID)
	}
	copied := set
	copied.Features = append([]FeatureView{}, set.Features...)
	return copied, nil
}

// List returns every feature set sorted by transaction id.
func (s *FeatureStore) List() []FeatureSet {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sets := make([]FeatureSet, 0, len(s.sets))
	for _, set := range s.sets {
		copied := set
		copied.Features = append([]FeatureView{}, set.Features...)
		sets = append(sets, copied)
	}
	sort.SliceStable(sets, func(i, j int) bool { return sets[i].TransactionID < sets[j].TransactionID })
	return sets
}
