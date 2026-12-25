package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// ErrUnitMismatch is returned when a supplied unit contradicts the catalog unit.
var ErrUnitMismatch = errors.New("feature unit does not match the catalog unit")

// FeatureSpec is the canonical description of one transaction feature.
type FeatureSpec struct {
	Name        string
	Unit        string
	Description string
	Aliases     []string
}

var featureCatalog = []FeatureSpec{
	{Name: "account_age_days", Unit: "days", Description: "Age of the account in days.", Aliases: []string{"account_age"}},
	{Name: "amount_vs_avg_30d", Unit: "ratio", Description: "Transaction amount divided by the 30-day average amount.", Aliases: []string{"amount_ratio", "amt_vs_avg_30d"}},
	{Name: "avs_mismatch", Unit: "boolean", Description: "1 when the address verification check failed.", Aliases: []string{"address_mismatch"}},
	{Name: "card_age_days", Unit: "days", Description: "Age of the payment instrument in days.", Aliases: []string{"card_age"}},
	{Name: "chargeback_count_180d", Unit: "count", Description: "Chargebacks recorded in the last 180 days.", Aliases: []string{"chargebacks_180d"}},
	{Name: "cvv_mismatch", Unit: "boolean", Description: "1 when the card verification code check failed.", Aliases: []string{"cvc_mismatch"}},
	{Name: "distinct_countries_24h", Unit: "count", Description: "Distinct countries seen on the account in the last 24 hours.", Aliases: []string{"country_count_24h", "countries_24h"}},
	{Name: "distinct_devices_7d", Unit: "count", Description: "Distinct devices seen on the account in the last 7 days.", Aliases: []string{"device_count_7d", "devices_7d"}},
	{Name: "failed_auth_attempts_24h", Unit: "count", Description: "Failed authentication attempts in the last 24 hours.", Aliases: []string{"failed_auth_24h"}},
	{Name: "ip_risk_score", Unit: "score", Description: "Risk score of the originating IP address (0-100).", Aliases: []string{"ip_risk"}},
	{Name: "is_foreign_country", Unit: "boolean", Description: "1 when the transaction country differs from the account country.", Aliases: []string{"foreign_country"}},
	{Name: "is_new_device", Unit: "boolean", Description: "1 when the device was first seen on this account today.", Aliases: []string{"new_device"}},
	{Name: "is_night", Unit: "boolean", Description: "1 when the transaction happened between 00:00 and 05:59 account time.", Aliases: []string{"night"}},
	{Name: "merchant_category_risk", Unit: "ratio", Description: "Risk ratio of the merchant category (0-1).", Aliases: []string{"merchant_risk"}},
	{Name: "minutes_since_last_tx", Unit: "minutes", Description: "Minutes since the previous transaction on the account.", Aliases: []string{"time_since_last_tx"}},
	{Name: "tx_count_1h", Unit: "count", Description: "Transactions on the account in the last hour.", Aliases: []string{"transaction_count_1h"}},
	{Name: "tx_count_24h", Unit: "count", Description: "Transactions on the account in the last 24 hours.", Aliases: []string{"transaction_count_24h"}},
}

var catalogByName = map[string]FeatureSpec{}
var aliasToCanonical = map[string]string{}

func init() {
	for _, spec := range featureCatalog {
		catalogByName[spec.Name] = spec
		aliasToCanonical[spec.Name] = spec.Name
		for _, alias := range spec.Aliases {
			aliasToCanonical[alias] = spec.Name
		}
	}
}

// LookupFeature returns the catalog entry for a canonical feature name.
func LookupFeature(name string) (FeatureSpec, bool) {
	spec, ok := catalogByName[name]
	return spec, ok
}

// CatalogNames returns the canonical feature names in sorted order.
func CatalogNames() []string {
	names := make([]string, 0, len(featureCatalog))
	for _, spec := range featureCatalog {
		names = append(names, spec.Name)
	}
	sort.Strings(names)
	return names
}

// CanonicalFeatureName resolves a feature name or alias to its canonical name.
func CanonicalFeatureName(name string) (string, bool) {
	canonical, ok := aliasToCanonical[strings.ToLower(strings.TrimSpace(name))]
	return canonical, ok
}

// Normalize canonicalizes feature names, drops features that were not
// observed (missing is not zero), records unknown features as warnings and
// returns a deterministic, sorted transaction.
func Normalize(t Transaction) (Transaction, []Warning, error) {
	if err := ValidateTransaction(t); err != nil {
		return Transaction{}, nil, err
	}
	out := Transaction{ID: strings.TrimSpace(t.ID), Currency: strings.ToUpper(strings.TrimSpace(t.Currency)), At: strings.TrimSpace(t.At)}
	warnings := []Warning{}
	seen := map[string]bool{}
	for _, f := range t.Features {
		raw := strings.TrimSpace(f.Name)
		canonical, known := CanonicalFeatureName(raw)
		unit := ""
		if known {
			spec := catalogByName[canonical]
			if f.Unit != "" && !strings.EqualFold(strings.TrimSpace(f.Unit), spec.Unit) {
				return Transaction{}, nil, fmt.Errorf("%w: feature %q expects %q, got %q", ErrUnitMismatch, canonical, spec.Unit, f.Unit)
			}
			unit = spec.Unit
		} else {
			canonical = raw
			unit = strings.ToLower(strings.TrimSpace(f.Unit))
			warnings = append(warnings, Warning{
				Code:    WarningUnknownFeature,
				Feature: canonical,
				Message: fmt.Sprintf("feature %q is not part of the feature catalog and no policy rule consumes it", canonical),
			})
		}
		if seen[canonical] {
			return Transaction{}, nil, fmt.Errorf("%w: %q", ErrDuplicateFeature, canonical)
		}
		seen[canonical] = true
		if f.Value == nil {
			continue
		}
		value := *f.Value
		out.Features = append(out.Features, Feature{Name: canonical, Unit: unit, Value: &value})
	}
	if out.Features == nil {
		out.Features = []Feature{}
	}
	sort.Slice(out.Features, func(i, j int) bool { return out.Features[i].Name < out.Features[j].Name })
	sortWarnings(warnings)
	return out, warnings, nil
}

func sortWarnings(warnings []Warning) {
	sort.SliceStable(warnings, func(i, j int) bool {
		if warnings[i].Code != warnings[j].Code {
			return warnings[i].Code < warnings[j].Code
		}
		if warnings[i].Feature != warnings[j].Feature {
			return warnings[i].Feature < warnings[j].Feature
		}
		return warnings[i].Message < warnings[j].Message
	})
}
