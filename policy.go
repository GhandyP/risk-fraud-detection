package main

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
)

// Policy error sentinel.
var ErrInvalidPolicy = errors.New("invalid scoring policy")

// RuleKind is the comparison a rule performs against its threshold.
type RuleKind string

const (
	RuleAbove RuleKind = "above_or_equal"
	RuleBelow RuleKind = "below_or_equal"
)

// Rule is one transparent scoring rule: the feature it reads, the comparison
// that fires it, the points it contributes and the check it proposes.
type Rule struct {
	ID           string   `json:"id"`
	Code         string   `json:"code"`
	Feature      string   `json:"feature"`
	Kind         RuleKind `json:"kind"`
	Threshold    float64  `json:"threshold"`
	Weight       float64  `json:"weight"`
	Explanation  string   `json:"explanation"`
	CheckCode    string   `json:"checkCode"`
	CheckSummary string   `json:"checkSummary"`
}

// policyRules is the versioned rule table of the deterministic scorer. Points
// are summed and clamped to 100; the published bands map scores to risk levels.
var policyRules = []Rule{
	{ID: "rule.amount_ratio_3x", Code: "amount_above_baseline", Feature: "amount_vs_avg_30d", Kind: RuleAbove, Threshold: 3, Weight: 20,
		Explanation: "amount is at least 3x the 30-day average amount",
		CheckCode:   "verify_amount_with_cardholder", CheckSummary: "Confirm the transaction amount matches the cardholder intent."},
	{ID: "rule.amount_ratio_10x", Code: "amount_far_above_baseline", Feature: "amount_vs_avg_30d", Kind: RuleAbove, Threshold: 10, Weight: 35,
		Explanation: "amount is at least 10x the 30-day average amount",
		CheckCode:   "verify_amount_with_cardholder", CheckSummary: "Confirm the transaction amount matches the cardholder intent."},
	{ID: "rule.velocity_1h_5", Code: "velocity_spike_1h", Feature: "tx_count_1h", Kind: RuleAbove, Threshold: 5, Weight: 15,
		Explanation: "at least 5 transactions on the account in the last hour",
		CheckCode:   "review_recent_transactions", CheckSummary: "List the transactions from the last hour and confirm the cardholder initiated them."},
	{ID: "rule.velocity_24h_20", Code: "velocity_spike_24h", Feature: "tx_count_24h", Kind: RuleAbove, Threshold: 20, Weight: 15,
		Explanation: "at least 20 transactions on the account in the last 24 hours",
		CheckCode:   "review_recent_transactions", CheckSummary: "List the transactions from the last hour and confirm the cardholder initiated them."},
	{ID: "rule.geo_spread_3", Code: "geo_spread", Feature: "distinct_countries_24h", Kind: RuleAbove, Threshold: 3, Weight: 20,
		Explanation: "transactions from at least 3 distinct countries in 24 hours",
		CheckCode:   "verify_geolocation", CheckSummary: "Verify the countries and IP addresses tied to the recent sessions."},
	{ID: "rule.device_spread_4", Code: "device_spread", Feature: "distinct_devices_7d", Kind: RuleAbove, Threshold: 4, Weight: 15,
		Explanation: "account seen on at least 4 distinct devices in 7 days",
		CheckCode:   "verify_devices", CheckSummary: "Confirm the devices registered on the account in the last 7 days."},
	{ID: "rule.new_device", Code: "new_device", Feature: "is_new_device", Kind: RuleAbove, Threshold: 1, Weight: 10,
		Explanation: "the device was first seen on this account today",
		CheckCode:   "verify_devices", CheckSummary: "Confirm the devices registered on the account in the last 7 days."},
	{ID: "rule.foreign_country", Code: "foreign_country", Feature: "is_foreign_country", Kind: RuleAbove, Threshold: 1, Weight: 10,
		Explanation: "the transaction country differs from the account country",
		CheckCode:   "verify_geolocation", CheckSummary: "Verify the countries and IP addresses tied to the recent sessions."},
	{ID: "rule.night_transaction", Code: "night_transaction", Feature: "is_night", Kind: RuleAbove, Threshold: 1, Weight: 5,
		Explanation: "the transaction happened between 00:00 and 05:59 account time",
		CheckCode:   "confirm_with_cardholder", CheckSummary: "Contact the cardholder to confirm the transaction and its time."},
	{ID: "rule.avs_mismatch", Code: "address_mismatch", Feature: "avs_mismatch", Kind: RuleAbove, Threshold: 1, Weight: 20,
		Explanation: "the address verification check failed",
		CheckCode:   "verify_billing_details", CheckSummary: "Re-check the billing address and cardholder details."},
	{ID: "rule.cvv_mismatch", Code: "cvv_mismatch", Feature: "cvv_mismatch", Kind: RuleAbove, Threshold: 1, Weight: 25,
		Explanation: "the card verification code check failed",
		CheckCode:   "verify_billing_details", CheckSummary: "Re-check the billing address and cardholder details."},
	{ID: "rule.failed_auth_5", Code: "failed_auth_burst", Feature: "failed_auth_attempts_24h", Kind: RuleAbove, Threshold: 5, Weight: 15,
		Explanation: "at least 5 failed authentication attempts in 24 hours",
		CheckCode:   "review_authentication_log", CheckSummary: "Review the authentication attempts and lockout state of the account."},
	{ID: "rule.chargeback_history", Code: "prior_chargeback", Feature: "chargeback_count_180d", Kind: RuleAbove, Threshold: 1, Weight: 20,
		Explanation: "at least one chargeback recorded in the last 180 days",
		CheckCode:   "review_dispute_history", CheckSummary: "Review the dispute history of the account and instrument."},
	{ID: "rule.ip_risk_70", Code: "risky_ip", Feature: "ip_risk_score", Kind: RuleAbove, Threshold: 70, Weight: 15,
		Explanation: "originating IP risk score is at least 70",
		CheckCode:   "verify_geolocation", CheckSummary: "Verify the countries and IP addresses tied to the recent sessions."},
	{ID: "rule.account_age_7", Code: "new_account", Feature: "account_age_days", Kind: RuleBelow, Threshold: 7, Weight: 10,
		Explanation: "the account is at most 7 days old",
		CheckCode:   "confirm_account_ownership", CheckSummary: "Confirm account ownership with an independent contact channel."},
	{ID: "rule.card_age_3", Code: "new_card", Feature: "card_age_days", Kind: RuleBelow, Threshold: 3, Weight: 10,
		Explanation: "the payment instrument is at most 3 days old",
		CheckCode:   "verify_instrument", CheckSummary: "Verify the payment instrument with the issuing bank or cardholder."},
	{ID: "rule.merchant_category_high", Code: "risky_merchant_category", Feature: "merchant_category_risk", Kind: RuleAbove, Threshold: 0.7, Weight: 10,
		Explanation: "the merchant category risk ratio is at least 0.7",
		CheckCode:   "verify_merchant", CheckSummary: "Verify the merchant and its category reputation."},
	{ID: "rule.rapid_repeat", Code: "rapid_repeat", Feature: "minutes_since_last_tx", Kind: RuleBelow, Threshold: 2, Weight: 10,
		Explanation: "the previous transaction on the account was at most 2 minutes earlier",
		CheckCode:   "review_recent_transactions", CheckSummary: "List the transactions from the last hour and confirm the cardholder initiated them."},
}

// PolicyRules returns a copy of the versioned rule table.
func PolicyRules() []Rule {
	return append([]Rule{}, policyRules...)
}

// PolicyFeatures returns the sorted unique feature names the policy reads.
func PolicyFeatures() []string {
	seen := map[string]bool{}
	features := []string{}
	for _, rule := range policyRules {
		if !seen[rule.Feature] {
			seen[rule.Feature] = true
			features = append(features, rule.Feature)
		}
	}
	sort.Strings(features)
	return features
}

// ValidatePolicy rejects rules that reference unknown features, duplicate ids
// or invalid thresholds and weights.
func ValidatePolicy(rules []Rule) error {
	ids := map[string]bool{}
	for _, rule := range rules {
		if strings.TrimSpace(rule.ID) == "" {
			return fmt.Errorf("%w: rule id is required", ErrInvalidPolicy)
		}
		if ids[rule.ID] {
			return fmt.Errorf("%w: duplicate rule id %q", ErrInvalidPolicy, rule.ID)
		}
		ids[rule.ID] = true
		if _, ok := LookupFeature(rule.Feature); !ok {
			return fmt.Errorf("%w: rule %q references unknown feature %q", ErrInvalidPolicy, rule.ID, rule.Feature)
		}
		if rule.Kind != RuleAbove && rule.Kind != RuleBelow {
			return fmt.Errorf("%w: rule %q has unknown kind %q", ErrInvalidPolicy, rule.ID, rule.Kind)
		}
		if math.IsNaN(rule.Threshold) || math.IsInf(rule.Threshold, 0) {
			return fmt.Errorf("%w: rule %q has a non-finite threshold", ErrInvalidPolicy, rule.ID)
		}
		if math.IsNaN(rule.Weight) || math.IsInf(rule.Weight, 0) || rule.Weight <= 0 {
			return fmt.Errorf("%w: rule %q must have a positive weight", ErrInvalidPolicy, rule.ID)
		}
		if strings.TrimSpace(rule.Code) == "" || strings.TrimSpace(rule.Explanation) == "" ||
			strings.TrimSpace(rule.CheckCode) == "" || strings.TrimSpace(rule.CheckSummary) == "" {
			return fmt.Errorf("%w: rule %q is incomplete", ErrInvalidPolicy, rule.ID)
		}
	}
	return nil
}
