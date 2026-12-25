# risk-fraud-detection

## Goal

Explain risk signals from supplied transaction features without making the LLM the fraud detector.

Scores, bands, signals, next checks and audit records are computed deterministically in Go. The
optional Google ADK agent only explains the evidence and proposes extra checks; it never scores,
approves, blocks or improves a value.

## Pipeline

```
transaction JSON
   -> adapters.DecodeTransactions      strict decode, sorted, validated
   -> Normalize                        canonical feature names, missing != zero
   -> ScoreWithBaselines               versioned rule table + optional median/MAD baseline
        -> RiskAssessment              score 0-100, band, signals[], nextChecks[], missingFeatures[], warnings[]
   -> Merge(assessment, narrative?)    ADK explanation, guarded against drift
   -> Report{assessment, narrative?, reviewRequired}
   -> case action (investigate|block)  only with a recorded human approve decision, always audited
```

## Contract

- `Transaction{ID, features}` → `RiskAssessment{score, band, signals[], nextChecks[], modelVersion}`
  (plus `policyVersion`, `missingFeatures[]`, `warnings[]`).
- `Feature{Name, Unit, Value}`: `Value` is null when the feature was not observed. A missing feature is
  never treated as zero; it is listed in `missingFeatures` and raises a `missing_feature` warning.
- `Signal{ID, Code, Feature, Value, Weight, Contribution, Direction, Method, Explanation, Evidence?}`:
  every signal points at a feature that is present on the transaction.
- `NextCheck{Code, Summary, SignalID?, Feature?}`: deterministic follow-up checks derived from signals,
  band and missing features.
- `ReviewDecision{Outcome, Reviewer, Reason}` with outcomes `approve`, `reject`, `request_more_evidence`.
- Versions: `modelVersion = risk-model-1.0.0`, `policyVersion = risk-policy-1.0.0`, stamped on every
  assessment and on every audit entry.

## Scoring policy (v1)

Score = sum of the contributions of every fired rule, rounded to two decimals and clamped to 0-100.
A rule fires when the feature is present and the comparison holds (boundaries are inclusive).

| Rule | Feature | Fires when | Points | Signal code | Next check |
| --- | --- | --- | --- | --- | --- |
| rule.amount_ratio_3x | amount_vs_avg_30d | >= 3 | 20 | amount_above_baseline | verify_amount_with_cardholder |
| rule.amount_ratio_10x | amount_vs_avg_30d | >= 10 | 35 | amount_far_above_baseline | verify_amount_with_cardholder |
| rule.velocity_1h_5 | tx_count_1h | >= 5 | 15 | velocity_spike_1h | review_recent_transactions |
| rule.velocity_24h_20 | tx_count_24h | >= 20 | 15 | velocity_spike_24h | review_recent_transactions |
| rule.geo_spread_3 | distinct_countries_24h | >= 3 | 20 | geo_spread | verify_geolocation |
| rule.device_spread_4 | distinct_devices_7d | >= 4 | 15 | device_spread | verify_devices |
| rule.new_device | is_new_device | >= 1 | 10 | new_device | verify_devices |
| rule.foreign_country | is_foreign_country | >= 1 | 10 | foreign_country | verify_geolocation |
| rule.night_transaction | is_night | >= 1 | 5 | night_transaction | confirm_with_cardholder |
| rule.avs_mismatch | avs_mismatch | >= 1 | 20 | address_mismatch | verify_billing_details |
| rule.cvv_mismatch | cvv_mismatch | >= 1 | 25 | cvv_mismatch | verify_billing_details |
| rule.failed_auth_5 | failed_auth_attempts_24h | >= 5 | 15 | failed_auth_burst | review_authentication_log |
| rule.chargeback_history | chargeback_count_180d | >= 1 | 20 | prior_chargeback | review_dispute_history |
| rule.ip_risk_70 | ip_risk_score | >= 70 | 15 | risky_ip | verify_geolocation |
| rule.account_age_7 | account_age_days | <= 7 | 10 | new_account | confirm_account_ownership |
| rule.card_age_3 | card_age_days | <= 3 | 10 | new_card | verify_instrument |
| rule.merchant_category_high | merchant_category_risk | >= 0.7 | 10 | risky_merchant_category | verify_merchant |
| rule.rapid_repeat | minutes_since_last_tx | <= 2 | 10 | rapid_repeat | review_recent_transactions |

### Bands

| Band | Score range |
| --- | --- |
| low | 0.00 - 24.99 |
| medium | 25.00 - 49.99 |
| high | 50.00 - 74.99 |
| critical | 75.00 - 100.00 |

### Feature catalog (units)

`amount_vs_avg_30d` (ratio), `tx_count_1h`, `tx_count_24h`, `distinct_countries_24h`,
`distinct_devices_7d`, `failed_auth_attempts_24h`, `chargeback_count_180d` (count),
`is_new_device`, `is_foreign_country`, `is_night`, `avs_mismatch`, `cvv_mismatch` (boolean),
`ip_risk_score` (score), `account_age_days`, `card_age_days` (days),
`minutes_since_last_tx` (minutes), `merchant_category_risk` (ratio).
Known aliases are canonicalized (`amount_ratio`, `new_device`, `foreign_country`, `address_mismatch`,
`ip_risk`, `account_age`, `card_age`, `merchant_risk`, `transaction_count_1h`, `countries_24h`,
`devices_7d`, `failed_auth_24h`, `chargebacks_180d`, `time_since_last_tx`, `cvc_mismatch`,
`amt_vs_avg_30d`, `card_age`). Unknown names are kept on the transaction with an `unknown_feature`
warning; a collision after alias mapping or a unit mismatch is an error.

## Statistical baseline (optional)

`-baseline <file>` loads `[{"feature": "...", "samples": [...]}]`. For each baseline with at least 8
samples the scorer computes the median and the median absolute deviation (MAD), and flags the feature
when `|0.6745 * (value - median) / MAD| >= 3.5`. The anomaly signal (`baseline.<feature>`,
`baseline_deviation`) carries the method, baseline size, deviation and expected range as evidence and
contributes 5-20 points (min(20, |z| * 5)). A short baseline raises `insufficient_baseline`; a
zero-dispersion baseline raises `flat_baseline`; neither produces a false anomaly.

## Warnings and versions

| Warning code | Meaning |
| --- | --- |
| missing_feature | a feature required by the policy was not observed |
| unknown_feature | a supplied feature is not part of the catalog |
| insufficient_baseline | baseline has fewer than 8 samples |
| flat_baseline | baseline has zero dispersion; no robust deviation possible |
| version_changed | a stored assessment was produced under different model/policy versions |
| baseline_drift | the baseline median shifted more than 25% since the previous baseline |

`Rescore(previous, tx)` never rewrites a stored assessment: when model or policy version changed it
returns a new assessment with a `version_changed` warning and the previous versions.

## Review gate and cases

`reviewRequired` is computed deterministically: band `high` or `critical`, any missing feature, or a
`version_changed`, `baseline_drift` or `insufficient_baseline` warning.

Creating a case (`investigate` or `block`) requires an explicit human reviewer decision with outcome
`approve`, a reviewer id and a reason. There is no bypass path: without it the CLI exits 3, prints no
report and writes no export file. `reject` records a rejected case; `request_more_evidence` leaves the
case open; only `approve` authorizes the action. Cases are immutable records keyed by transaction,
action and outcome (`case-<transactionId>-<action>-<outcome>`).

## Audit log

`-audit <file>` appends one JSON object per line. Sequence numbers are assigned sequentially
(`seq`), every entry carries `at` (RFC3339), `action` and, when relevant, `transactionId`, `score`,
`band`, `modelVersion`, `policyVersion`, `reviewer`, `outcome`, `caseId`, `detail` and `inputHash`
(sha256 of the canonical transaction JSON). Actions: `assessment_computed`, `narrative_attached`,
`review_recorded`, `case_created`, `case_action_authorized`, `case_action_refused`. A log with
non-contiguous sequence numbers or unknown actions is rejected on load.

## ADK layer

The agent is built with ADK Go v2 (`google.golang.org/adk/v2 v2.9.2`), Gemini and
`gemini-flash-latest`; set `ADK_MODEL` to override the model and `GOOGLE_API_KEY` for the API key.
It is wired with exactly one tool, `read_risk_assessment`: a read-only function tool over a private
copy of the deterministic snapshot (score, band, signals, missing features, next checks, optionally
the feature values). Its `OutputSchema` has text-only sections (`summary`, `signals`,
`uncertainty`, `proposedChecks`) with no score, band or weight field. `Merge` rejects a narrative that
omits a section, references an unknown signal, misses a signal explanation or restates the score or
band differently from the deterministic assessment.

## Flags and exit codes

```text
Usage: risk-fraud-detection [flags]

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

Exit codes: 0 success, 1 input/model/validation error, 2 usage error, 3 review required.
```

## Run

```bash
go build ./...
go test ./... -count=1

# deterministic assessment, no API key needed
go run . -input examples/transaction.json -no-narrative

# markdown export
go run . -input examples/transaction.json -no-narrative -format markdown -export /tmp/report.md

# baseline anomaly example
go run . -input examples/transaction-normal.json -baseline examples/baseline.json -no-narrative

# narrated assessment (needs GOOGLE_API_KEY; ADK_MODEL overrides gemini-flash-latest)
export GOOGLE_API_KEY="your-key"
go run . -input examples/transaction.json

# governed case action: exits 3 until a reviewer approves it
go run . -input examples/transaction.json -no-narrative \
  -case-action block -decision approve -reviewer ana -reason "confirmed fraud pattern" -audit /tmp/audit.jsonl
```

## Layout

```text
63-risk-fraud-detection/
├── main.go                     CLI (flags, exit codes, audit, review gate)
├── schema.go                   contract types, validation, bands, versions
├── policy.go                   versioned rule table and validation
├── risk.go                     deterministic scorer and next checks
├── anomaly.go                  median/MAD baseline anomaly scorer
├── drift.go                    version-change and baseline-drift handling
├── normalize.go                feature catalog, aliases, normalization
├── import.go                   transaction document import
├── report.go                   narrative merge and evidence guard
├── review.go                   review gate and reviewer decisions
├── cases.go                    governed case workflow
├── audit.go                    append-only JSONL audit log
├── export.go                   deterministic JSON and Markdown rendering
├── agent.go                    ADK explainer (read-only tool + output schema)
├── adapters/                   transactions, feature store, case store, reviewer, ADK tool
├── testdata/                   fixtures and golden reports
└── examples/                   runnable inputs
```

## Scope and honest limits

- v1 reads only the transaction features supplied in the JSON document. It does not connect to a
  transaction system, account system or payment network, and it never blocks an account or a card.
- The LLM never scores, approves, blocks or reclassifies anything. Without `GOOGLE_API_KEY` the CLI
  runs the full deterministic path with `-no-narrative`.
- Case stores are in-memory adapters for this v1; the audit log is the durable record written by the CLI.
- The live Gemini round trip is covered by a test that skips when `GOOGLE_API_KEY` is unset.
- `.legacy-prototype/` keeps the original case-63 README and prototype `main.go` verbatim.

## Verification

```bash
gofmt -l .
go vet ./...
go build ./...
go test ./... -count=1
```

The suite covers threshold boundaries, false-positive fixture, missing features, drift, version
changes, determinism, the evidence guard, the audit log, the review gate, the CLI exit codes and the
golden JSON/Markdown reports.
