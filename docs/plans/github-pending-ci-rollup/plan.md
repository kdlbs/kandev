---
created: 2026-12-15
status: complete
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001
  - REQ-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001
system_design:
  - ../../specs/integrations/system-design/github-pr-check-results.md
  - ../../specs/integrations/system-design/github-pr-ci-bubble.md
legacy_specs: []
---

# Keep pending CI yellow across background updates

## Overview

On PR #5907 at commit `62d3c79f`, one UI screenshots run failed and two
later runs passed while other jobs continued. The persisted display used a
rollup with one failure. Opening the task showed yellow. A background write
can restore red because `coveredRollupFailure` rejects every pending selection.

## Scope and technical approach

Use the existing same-head display comparison in the GitHub backend.
Retain pending only when selection already examined at least as many failures
as the positive rollup count and the rollup confirms ongoing work. This applies
AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001.6 and
AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.11 across the sidebar and top bar.
Keep provider state, automation, merge eligibility, rendering and polling intact.

## Tests and risks

A different failed job can replace an old one without changing the count.
Keep the existing active revalidation schedule and let newer detailed failures
win. Exercise the reducer and persistence boundary in Go. No new browser test
is needed because the same stored display drives both existing indicators.

## Work orders

1. [Protect pending selections during active CI](task-01-pending-selection.md) (done, no dependencies).

## Verification results

Implemented and verified on 2026-12-15.

- Focused tests failed red before the source edit for active pending rollup
  coverage and repeated active-poll lifecycle cases, then passed:
  `(cd apps/backend && go test -trimpath -tags fts5 ./internal/github -run 'Test(ChooseCheckDisplayObservationCoverage|ResolveTaskPRCheckSummaryLifecycle)$' -count=1)`.
- Package tests passed:
  `(cd apps/backend && go test -trimpath -tags fts5 ./internal/github -count=1)`
  (88.625s).
- `bash scripts/lint-go-changed apps/backend/internal/github/check_summary.go apps/backend/internal/github/check_summary_test.go` passed.
- `python3 scripts/list-docs.py validate` passed (498 decisions, 2288 specifications).
- `python3 scripts/lint-spec-files.py --all` passed.
- `git diff --check` passed.
No open product questions.
