---
id: "01-pending-selection"
title: "Protect pending selections during active CI"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001
  - REQ-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001.6
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.11
system_design:
  - ../../specs/integrations/system-design/github-pr-check-results.md
  - ../../specs/integrations/system-design/github-pr-ci-bubble.md
---

# Task 01: Protect pending selections during active CI

## Summary and scope

Work in `apps/backend/internal/github/`. Reproduce the red overwrite in
`check_summary_test.go`, then narrow the pending exclusion in
`check_summary.go` using the existing transient activity counter.
Leave the watch scheduler, API, database schema and web components unchanged.

## Acceptance and verification

1. For AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001.6 extend
   `TestChooseCheckDisplayObservationCoverage`. Start with selected pending
   and one discarded failure. A newer rollup with one failure and active
   jobs must retain pending, selected source and original observation time.
   Confirm this fails red before the edit. Preserve the existing unknown
   activity case and check zero activity, increased failures and a newer
   detailed failure with equal count all yield failure.
2. For AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.11 extend
   `TestResolveTaskPRCheckSummaryLifecycle` with repeated same-head active
   polls. Assert the shared display stays pending until detailed success,
   and a changed head never inherits pending. Keep raw provider status intact.

Run the focused command before and after the edit, then run the package and
lint checks from the repository root. Record outcomes here and in the plan.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/github -run 'Test(ChooseCheckDisplayObservationCoverage|ResolveTaskPRCheckSummaryLifecycle)$' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/github -count=1)
bash scripts/lint-go-changed apps/backend/internal/github/check_summary.go apps/backend/internal/github/check_summary_test.go
```

## Results

Implemented on 2026-12-15.

- AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001.6:
  `TestChooseCheckDisplayObservationCoverage` reproduced the red overwrite
  before the source edit. After the change, selected pending with one discarded
  failure retains pending, selected source and the original observation time
  under a newer same-head rollup with one failure and active jobs. Unknown
  activity, zero activity, an increased failure count and a newer detailed
  failure with the same count yield failure.
- AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.11:
  `TestResolveTaskPRCheckSummaryLifecycle` reproduced red before the source
  edit. Repeated same-head active polls retain the shared pending display until
  detailed success replaces it. A changed head never inherits pending, and raw
  provider `ChecksState` remains intact.
- Focused command with `-trimpath` failed red before the source edit, then
  passed after the edit.
- `(cd apps/backend && go test -trimpath -tags fts5 ./internal/github -count=1)`
  passed (88.625s).
- `bash scripts/lint-go-changed apps/backend/internal/github/check_summary.go apps/backend/internal/github/check_summary_test.go`
  passed.
- `python3 scripts/list-docs.py validate` passed (498 decisions, 2288
  specifications); `python3 scripts/lint-spec-files.py --all` and
  `git diff --check` passed.
