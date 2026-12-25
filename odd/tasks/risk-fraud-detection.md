# risk-fraud-detection — v1 deterministic risk scoring and governed case actions

Public Go portfolio project (case 63): a deterministic, versioned risk/fraud scorer in pure Go over supplied
transaction features plus a Google ADK (Go v2) agent that only explains the computed evidence and proposes
next checks. Score, band and signals are always produced by Go; prose never scores, blocks or approves anything.
Repo: `github.com/GhandyP/risk-fraud-detection` (public, MIT). Work lands on `main`, one work-unit commit per task.

## Specs

S1 — README "Goal" (verbatim): "Explain risk signals from supplied transaction features without making the LLM the fraud detector."

S2 — README "Run the current prototype" (verbatim): "The shared `internal/adkhelper.Run` uses ADK Go v2.2.0, Gemini, and `gemini-flash-latest`; set `ADK_MODEL` to override the model." Sample prompt (verbatim): "Explain the risk signals in these anonymized transactions and list the next checks. Do not approve or block anything."

S3 — README "What exists now" (verbatim): "`main.go (exists)` sends transaction text to one focused Gemini ADK agent. It has no feature schema, anomaly model, evidence, or case workflow. This is intentionally text-only: it does not access transactions or block accounts."

S4 — README "Missing elements" → Contract (verbatim): "**Contract:** Define `Transaction{ID, features}` -> `RiskAssessment{score, band, signals[], nextChecks[], modelVersion}`."

S5 — README "Missing elements" → ADK layer (verbatim): "**ADK layer:** Add a read-only feature tool and explanation schema; keep scoring in a rules/statistical component."

S6 — README "Missing elements" → Domain boundary (verbatim): "**Domain boundary:** Add transaction stream, feature store, anomaly/rules scorer, case-management, and reviewer adapters."

S7 — README "Missing elements" → Fixtures and safety (verbatim): "**Fixtures and safety:** Test false positives, missing features, drift, threshold boundaries, and audit every decision."

S8 — README "Target structure" (verbatim):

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

S9 — README "Implementation order" (verbatim, five steps): "1. Define signals, score bands, model version, and reviewer outcome types." / "2. Implement a deterministic baseline scorer with table-driven tests." / "3. Use ADK only to explain evidence and propose next checks." / "4. Test missing data, thresholds, false positives, and model-version changes." / "5. Create cases or blocks only after a reviewed policy decision."

S10 — README "Done when" (verbatim): "Scores come from a versioned deterministic/model scorer, not prose." / "Every signal points to a transaction feature." / "Threshold and false-positive fixtures pass." / "Blocking or investigation actions are audited and human-approved."

S11 — README "Next improvement" (verbatim): "Define `RiskAssessment` and implement one transparent rule-based scorer."

S12 — user request (verbatim): "crea odd para hacer este proyecto de go y adk para mi portafolio como hemos hecho anterior mente , con masxima calidad, con la mayor cantidad de pasos detallado para que no falten elementos ni estructuras"

S13 — user answers (verbatim labels, one batch): repo/módulo `risk-fraud-detection`; license `MIT`; scope `Todo el README (recomendado)`; delivery `Repo público con gh, en main`.

S14 — prototype agent instruction and README "Run" framing (verbatim): "Review transaction features supplied by the user for risk signals. Explain evidence and uncertainty, distinguish rules from hypotheses, and do not claim to run a fraud model or block a transaction."

Non-goals (v1, from S3 and S14): no transaction system, account, or payment network connection; no write tools bound to the agent; the LLM never approves, blocks, scores or reclassifies; no automatic case creation or blocking outside the human-review gate; no third-party data or network service beyond the optional Gemini narrative call.

## Tasks

| ID | Task | Specs | Route | Commit |
| --- | --- | --- | --- | --- |
| T1 | Bootstrap public repo: `git init -b main` in the case directory; MIT `LICENSE` (2026, GhandyP); `.gitignore` (Go build artifacts, binary output, `.env*`, coverage files, `.atl/`); archive the case-63 `README.md` and prototype `main.go` verbatim under `.legacy-prototype/`; `gh repo create GhandyP/risk-fraud-detection --public --source=. --remote=origin --push` on `main`; add repo topics (`go`, `google-adk`, `gemini`, `ai-agents`, `fraud-detection`, `risk-scoring`) | S12, S13 | inline | — |
| T2 | Standalone Go module `github.com/GhandyP/risk-fraud-detection`: own `go.mod`/`go.sum`, ADK Go v2 pinned to the cache-verified `v2.9.2` (go directive `1.26.10`, resolved offline by the cached toolchain `go1.26.11`/`go1.26.12` via `GOTOOLCHAIN=auto`); rewrite `main.go` off the unbuildable private `internal/adkhelper` into a compiling stub; keep `.legacy-prototype/` out of the build (dot directory ignored by the Go tool); commit `chore: bootstrap public repository and standalone module` | S3, S12, S13 | inline | — |
| T3 | Contract types, JSON tags and validation in `schema.go` with RED tests: `Transaction{ID, features}` with per-feature presence (`value` + `present`) so a missing feature is never silently zero; `Signal{ID, code, feature, weight, value, contribution, direction, explanation}`; `Band` (`low`, `medium`, `high`, `critical`); `RiskAssessment{transactionID, score, band, signals, nextChecks, missingFeatures, modelVersion, policyVersion}`; `ReviewerOutcome` (`approve`, `reject`, `request_more_evidence`) with reviewer id and reason; reject empty transaction ID, unknown band, non-finite or out-of-range score, and a signal whose `feature` is not present on the transaction; every exported slice marshals as `[]`, never `null`. Commit `feat(contract): define transaction, signal and assessment contract` | S4, S9 (step 1), S10, S11 | inline | — |
| T4 | Transaction import adapter (`adapters/transactions.go`, `import.go`) and `testdata/transactions.json`: strict JSON decode (`DisallowUnknownFields`), single and batch documents, validation through T3, deterministic ordering by transaction ID; table tests for valid and rejected documents (unknown field, empty ID, wrong feature type) | S6, S8, S9 (step 1) | inline | — |
| T5 | Feature normalization and feature-store adapter (`normalize.go`, `adapters/feature_store.go`): canonical feature names and units, present vs missing tracked explicitly (missing is reported in `missingFeatures`, never defaulted to 0), deterministic ordering, versioned feature-set id; table tests for alias mapping, duplicate features, unit mismatch, absent features | S6, S7, S9 (step 4) | inline | — |
| T6 | Scoring policy and version (`policy.go`): a table of transparent rules, each with id, name, feature predicate, weight, band contribution and human-readable evidence text; explicit `policyVersion` and `modelVersion` constants; documented score scale (0–100), rounding policy and band thresholds with exact boundary semantics pinned; a rule referencing an unknown feature is rejected at load (test-first) | S4, S9 (steps 1–2), S11 | inline | — |
| T7 | Deterministic rule-based scorer (`risk.go`) with RED table-driven tests: weighted score from the T6 rules, band assignment at every threshold boundary (inclusive/exclusive pinned by tests), every emitted signal carries the transaction feature it came from, value, weight and contribution; missing required features yield an explicit `missing_feature` path instead of a fabricated value; no `NaN`/`Inf`; repeated runs are byte-identical. Commit `feat(scorer): add deterministic transparent rule scorer with bands` | S4, S9 (step 2), S10, S11 | inline | — |
| T8 | Deterministic `nextChecks` (in `risk.go` or `next_checks.go`): follow-up checks derived only from emitted signals, missing features and band — fixed ordering, stable codes, no model involvement; table tests per band and per missing-feature case | S4, S9 (step 3) | inline | — |
| T9 | Statistical baseline anomaly scorer (`anomaly.go`): robust deviation (median + MAD) over a supplied per-feature baseline with a minimum sample size; anomalies become `Signal`s with method, baseline size, expected range and observed value as evidence; absent/insufficient baseline yields an explicit missing result, never a panic or a false anomaly; table tests including a normal transaction that must not raise an anomaly | S5, S6, S9 (step 2) | inline | — |
| T10 | Drift and version-change handling (`drift.go`): a stored assessment keeps the `modelVersion`/`policyVersion` that produced it; re-scoring under a changed version emits a new assessment flagged as a version change instead of silently rewriting history; baseline drift (feature distribution shift) is reported as an explicit warning signal; table tests for policy change, model change and no-change | S7, S9 (step 4) | inline | — |
| T11 | Edge-case fixtures and regression tests (`testdata/` + `*_test.go`): false-positive fixture (normal transaction with one weak signal stays `low`), missing-feature fixture, drift fixtures, exact threshold-boundary fixtures for all four bands, empty batch, out-of-range/invalid input; assert every warning code, no crash and no partial output. Commit `feat(fixtures): cover false positives, missing features, drift and thresholds` | S7, S9 (step 4), S10 | inline | — |
| T12 | Read-only ADK feature/score tool (`adapters/features.go`): exposes only the validated `Transaction` features and the deterministic scorer's computed `RiskAssessment` as deterministic JSON; read-only by construction (no write functions, no network, no file writes), tool input schema constrained to a transaction ID selector | S5, S9 (step 3), S8 | inline | — |
| T13 | ADK agent layer (`agent.go`): `llmagent` on Gemini (`gemini-flash-latest`, `ADK_MODEL` override), instruction that all scores, bands and signal weights come only from the tool and that it must not approve, block or run a fraud model; `OutputSchema` for narrative sections only (summary, per-signal explanation, uncertainty, proposed additional next checks — no numeric score/band/weight fields that could overwrite deterministic values); one fresh session per run; injectable model handle so the whole layer is tested offline. Commit `feat(agent): add schema-constrained ADK explainer over deterministic scores` | S1, S5, S9 (step 3), S10, S14 | inline | — |
| T14 | Explanation merger and evidence guard (`report.go`): merge the deterministic assessment with the narrative; reject a model answer that introduces an unknown signal id, states a score/band/weight that differs from the deterministic one, omits a required narrative section, or returns non-JSON; rejection returns no partial report. Commit `feat(report): merge narrative with deterministic evidence guard` | S1, S4, S5, S10 | inline | — |
| T15 | Append-only audit log (`audit.go`): every decision is recorded as an ordered JSON-lines entry — assessment computed (score, band, signals, modelVersion, policyVersion), narrative attached, reviewer outcome, case action — with input hash and timestamp injected for determinism in tests; tamper/append semantics pinned (records are immutable, ordered, and one entry per action); table tests | S7, S10 | inline | — |
| T16 | Case management adapter and workflow (`adapters/case_management.go`, `cases.go`): an in-memory case store with create-case, attach-assessment, set-outcome, list/show; creating a case is allowed only from an existing assessment, and opening a blocking/investigation action requires a recorded human reviewer outcome — no bypass path; the action is refused (with a pinned error and exit code) until that outcome exists | S6, S9 (step 5), S10 | inline | — |
| T17 | Reviewer adapter and human review gate (`adapters/reviewer.go`, `review.go`): `reviewRequired` computed deterministically from band and missing-evidence warnings; explicit reviewer decision via flags (`-decision approve|reject|request_more_evidence -reviewer <id> -reason <text>`); validation that the reviewer is not empty and the reason is recorded; audit entry written for every outcome; messages and exit codes pinned by tests. Commit `feat(review): add audited case workflow with human review gate` | S6, S7, S9 (step 5), S10 | inline | — |
| T18 | Deterministic export adapters (`export.go`): JSON and Markdown renderings of `RiskAssessment` with fixed ordering, explicit missing features, band and thresholds shown, every signal tied to its feature, and a review-gate notice; golden-file tests pin both formats. Commit `feat(export): render deterministic JSON and Markdown assessments with goldens` | S4, S8, S9 (step 5) | inline | — |
| T19 | CLI (`main.go` + `main_test.go`): transaction file or stdin input, `ADK_MODEL`, export path, `-no-narrative` deterministic path (works without `GOOGLE_API_KEY`), case/review flags from T16–T17, help text, exit codes (`0` success, `1` input/model error, `2` usage, `3` review required), offline missing-credential diagnostic naming `GOOGLE_API_KEY`; deterministic score + JSON output usable with no model key. Commit `feat(cli): add deterministic and narrated CLI with review-gated case actions` | S2, S3, S8, S9, S10 | inline | — |
| T20 | Examples and golden assessment: extend `testdata/transactions.json` with realistic anonymized fixtures, add `examples/` inputs and a committed golden assessment consistent with the deterministic scorer | S7, S8, S10 | inline | — |
| T21 | README rewrite and docs: goal, pipeline diagram (features → policy/scorer → band → narrative → review gate → case action), contract documents, rule table with weights and thresholds, band table, signal codes, warning codes, flags, exit codes, audit format, verification commands and an honest scope statement (no transaction/account system, no blocking, observed live-Gemini status); update the stale `ADK Go v2.2.0` mention to the pinned version. Commit `docs: document contract, scoring rules, thresholds, review gate and CI` | S1, S2, S3, S8, S10, S11 | inline | — |
| T22 | CI workflow (`.github/workflows/ci.yml`): `gofmt -l .`, `go vet ./...`, `go build ./...`, `go test ./... -count=1` on push and pull request, toolchain from the `go` directive | S12 | inline | — |
| T23 | Full verification and native assessment: run the full check suite, collect RED/GREEN evidence per task, query the review switch (`gentle-ai review mode status`) and run `gentle_review assess` over the candidate; independent verifier only if a named high-risk item or assess requires it | S10 (all Done-when) | inline + verifier if required | — |
| T24 | Closure: reconcile the README "Done when" checklist against observed evidence, record every commit in this document, confirm `origin/main` matches HEAD, report live-model status honestly, close the task list | S10, S12 | inline | closure commit |

## Log

L1 — user request (verbatim): "crea odd para hacer este proyecto de go y adk para mi portafolio como hemos hecho anterior mente , con masxima calidad, con la mayor cantidad de pasos detallado para que no falten elementos ni estructuras"

L2 — user answers (verbatim labels, one batch): repo/módulo "risk-fraud-detection"; license "MIT"; scope "Todo el README (recomendado)"; delivery "Repo público con gh, en main".

L3 — exploration evidence (2026-12-25): `/home/ghandy/Documents/63-risk-fraud-detection` holds only `README.md`, `main.go` and `.atl/`. No Git repository at or above the path (`git rev-parse --show-toplevel` fails), so `git init -b main` is required. `go1.26.4` installed, `GOTOOLCHAIN=auto`, `GOMODCACHE=/home/ghandy/go/pkg/mod`. Cached ADK v2 releases with their `go` directives: `v2.2.0` (1.26.5), `v2.4.0`/`v2.5.0`/`v2.6.0` (1.26.6), `v2.9.2` (1.26.10), `v2.11.0` (1.26.12); cached toolchains include `go1.26.10`, `go1.26.11`, `go1.26.12`, `go1.27.4`, so `v2.9.2` resolves offline. `google.golang.org/genai` cached at `v1.74.0`, `v1.77.0`, `v1.82.0`. `gh` authenticated as `GhandyP` (keyring). Existing account repositories matching `risk`/`fraud`: `bayesian-financial-risk-analyzer`, `fraud-detection`, `cybersecurity-risk-analyzer`; the `GhandyP/risk-fraud-detection` name is free.

L4 — design decisions: module `github.com/GhandyP/risk-fraud-detection`; license MIT; ADK Go v2 pinned at `v2.9.2` (go directive `1.26.10`, resolved offline by cached toolchains, matching case 62's verified resolution with `genai v1.77.0`; `v2.11.0` stays available if a later task needs it); README's `v2.2.0` wording is stale and corrected in T21; legacy case files preserved verbatim under `.legacy-prototype/` as in cases 62/63; root layout follows the S8 tree (`schema.go`, `risk.go`, `adapters/transactions.go`, `testdata/transactions.json`, `main_test.go`) plus the root files the other specs need (`policy.go`, `anomaly.go`, `drift.go`, `import.go`, `normalize.go`, `report.go`, `audit.go`, `cases.go`, `review.go`, `export.go`, `agent.go`) and the remaining adapters (`adapters/feature_store.go`, `adapters/features.go`, `adapters/case_management.go`, `adapters/reviewer.go`); scoring, bands, signals and next checks stay pure Go, the narrative output schema exposes no numeric score/band/weight fields; missing feature ≠ zero feature; lesson carried from `financial-analysis-reporting-go` L4: `git init` inside the case directory mid-session can invalidate the session's Git identity for subagents and native review, so T1 runs first and delegation is only attempted after the repository identity is stable.

L5 — plan evidence: created this feature document (`odd/tasks/risk-fraud-detection.md`, 14 specs, 24 tasks), its Engram mirror under topic `odd/risk-fraud-detection/tasks`, and the visible todo list with the 24 pending tasks. No source change, no commit, no repository creation yet; T1 is the first implementation step.
