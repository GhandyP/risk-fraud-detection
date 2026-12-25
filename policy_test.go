package main

import (
	"errors"
	"testing"
)

func TestPolicyIsValid(t *testing.T) {
	if err := ValidatePolicy(policyRules); err != nil {
		t.Fatalf("policy rules must be valid: %v", err)
	}
	if len(policyRules) < 15 {
		t.Fatalf("expected a rich rule table, got %d rules", len(policyRules))
	}
	if ModelVersion == "" || PolicyVersion == "" {
		t.Fatal("contract versions must be set")
	}
}

func TestValidatePolicyRejectsBrokenRules(t *testing.T) {
	base := Rule{ID: "rule.ok", Code: "code", Feature: "amount_vs_avg_30d", Kind: RuleAbove, Threshold: 1, Weight: 10, Explanation: "x", CheckCode: "check", CheckSummary: "check"}
	unknown := base
	unknown.Feature = "not_a_feature"
	noID := base
	noID.ID = ""
	negative := base
	negative.Weight = -1
	badKind := base
	badKind.Kind = RuleKind("between")
	noCheck := base
	noCheck.CheckCode = ""
	cases := []struct {
		name  string
		rules []Rule
	}{
		{"unknown feature", []Rule{unknown}},
		{"duplicate id", []Rule{base, base}},
		{"missing id", []Rule{noID}},
		{"negative weight", []Rule{negative}},
		{"unknown kind", []Rule{badKind}},
		{"missing check", []Rule{noCheck}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidatePolicy(tc.rules); !errors.Is(err, ErrInvalidPolicy) {
				t.Fatalf("want ErrInvalidPolicy, got %v", err)
			}
		})
	}
}

func TestPolicyFeaturesAreSortedAndUnique(t *testing.T) {
	features := PolicyFeatures()
	if len(features) == 0 {
		t.Fatal("policy must reference features")
	}
	seen := map[string]bool{}
	for i, f := range features {
		if seen[f] {
			t.Fatalf("duplicate feature %q", f)
		}
		seen[f] = true
		if i > 0 && features[i-1] >= f {
			t.Fatalf("features not sorted: %v", features)
		}
	}
}
