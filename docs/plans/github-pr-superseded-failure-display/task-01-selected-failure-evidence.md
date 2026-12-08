---
id: "01-selected-failure-evidence"
title: "Selected failure evidence and coverage"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
spec: "../../specs/integrations/requirements/github-pr-check-results.md"
---

# Task 01: Selected failure evidence and coverage

## Acceptance

- `CheckDisplayObservation` gains `Source` (`json:"source,omitempty"`,
  `selected` | `rollup`) and `FailureRecords` (`json:"failure_records,omitempty"`).
  Legacy rows without them stay valid and are treated as uncovered.
- The full status path (`client_helpers.go` callers of `selectCurrentPRChecks`)
  sets `Source=selected` and counts failing records in the unselected provider
  checks and status contexts. It uses the same classification as
  `checkDisplayRunStates` / `checkDisplayStatusStates`.
- `convertBatchedCheckDisplay` sets `Source=rollup`, and sets `FailureRecords`
  to run plus status failures when it derives from complete counters.
- `chooseCheckDisplayObservation` keeps the previous observation when the
  incoming one is a covered rollup failure: previous is `selected`, not
  `pending`, incoming `FailureRecords` is positive and at most previous. A
  rollup failure without counters is never covered and is persisted.
- A kept observation produces no `github.task_pr.updated` publication.
- `checkDisplaySemanticEqual` keeps ignoring `ObservedAt`.

## Regression tests (fail before the fix)

- `check_selection_test.go` or a new `check_selected_failure_test.go`: the
  #5786 fixture. One workflow has three `UI screenshots` runs in separate
  suites, two `failure` and the newest `success`, plus 65 other passes.
  Expect display `success` and `FailureRecords=2`.
- `check_summary_test.go`: previous selected success with 2 failure records,
  incoming rollup failure with 2. Expect previous kept. With 3, expect incoming.
  With previous `pending`, expect incoming. With previous legacy (no source),
  expect incoming.
- `check_display_test.go`: rollup counters with 2 failures give
  `Source=rollup` and `FailureRecords=2`.

## Verification

```bash
cd apps/backend && go test -trimpath ./internal/github/ -run 'CheckDisplay|CheckSummary|CheckSelection|SelectedFailure' -count=1
bash scripts/lint-go-changed apps/backend/internal/github/check_summary.go apps/backend/internal/github/check_display.go apps/backend/internal/github/graphql.go apps/backend/internal/github/client_helpers.go
```

## Completion report

- Selected evidence: `CheckDisplayObservation` records `source` and
  `failure_records`. The full status and feedback paths classify unselected
  provider records with the rollup maps; the batched converter records
  `rollup` plus the complete-counter failure count.
- Coverage: a settled selected sample keeps its state when a same-head rollup
  failure carries a positive count no greater than its own. Legacy rows,
  pending selections, and rollups without counters remain uncovered; an
  unknown-count failure is persisted.
- Tests: passed — `go test -trimpath ./internal/github/ -run
  'CheckDisplay|CheckSummary|CheckSelection|SelectedFailure|BatchedFailureEscalation|BatchedBudget'
  -count=1` and the full `./internal/github/` package.
- Lint: passed — `bash scripts/lint-go-changed` reported 0 issues.

## Files likely touched

- `apps/backend/internal/github/check_summary.go`
- `apps/backend/internal/github/check_display.go`
- `apps/backend/internal/github/graphql.go`
- `apps/backend/internal/github/client_helpers.go`
- Tests listed above. Use a new test file if an existing one is near 800 lines.

## Dependencies

None.
