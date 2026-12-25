# 63 — Risk and fraud detection

## Goal

Explain risk signals from supplied transaction features without making the LLM the fraud detector.

## Run the current prototype

From this case directory:

```bash
export GOOGLE_API_KEY="your-key"
go run .
```

The shared `internal/adkhelper.Run` uses ADK Go v2.2.0, Gemini, and `gemini-flash-latest`; set `ADK_MODEL` to override the model.

Sample prompt:

```text
Explain the risk signals in these anonymized transactions and list the next checks. Do not approve or block anything.
```

## What exists now

- `main.go (exists)` sends transaction text to one focused Gemini ADK agent. It has no feature schema, anomaly model, evidence, or case workflow. This is intentionally text-only: it does not access transactions or block accounts.

## Missing elements

- **Contract:** Define `Transaction{ID, features}` -> `RiskAssessment{score, band, signals[], nextChecks[], modelVersion}`.
- **ADK layer:** Add a read-only feature tool and explanation schema; keep scoring in a rules/statistical component.
- **Domain boundary:** Add transaction stream, feature store, anomaly/rules scorer, case-management, and reviewer adapters.
- **Fixtures and safety:** Test false positives, missing features, drift, threshold boundaries, and audit every decision.

## Target structure

```text
63-risk-fraud-detection/
├── main.go (exists)
├── README.md (exists)
├── schema.go (next)
├── risk.go (next)
├── adapters/transactions.go (next)
├── testdata/transactions.json (next)
└── main_test.go (next)
```

## Implementation order

1. Define signals, score bands, model version, and reviewer outcome types.
2. Implement a deterministic baseline scorer with table-driven tests.
3. Use ADK only to explain evidence and propose next checks.
4. Test missing data, thresholds, false positives, and model-version changes.
5. Create cases or blocks only after a reviewed policy decision.

## Done when

- [ ] Scores come from a versioned deterministic/model scorer, not prose.
- [ ] Every signal points to a transaction feature.
- [ ] Threshold and false-positive fixtures pass.
- [ ] Blocking or investigation actions are audited and human-approved.

## Next improvement

Define `RiskAssessment` and implement one transparent rule-based scorer.
