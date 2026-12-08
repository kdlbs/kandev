---
id: "02-batched-failure-escalation"
title: "Batched failure escalation"
status: completed
wave: 2
depends_on: ["01-selected-failure-evidence"]
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001.1
  - AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001.5
  - AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001.6
system_design:
  - ../../specs/integrations/system-design/github-pr-check-results.md
---

# Task 02: Batched failure escalation

## Acceptance

- In the numbered batch phase (`applyNumberedBatchGroups` in
  `service_pr_watch_batched.go`), before `applyPRWatchStatusResult`, find
  statuses whose display is a rollup failure with a positive counter-derived
  count and no settled read for the watch, head, and count.
- The settlement runs `checkPRWatchWithClient` for that watch, which already
  uses the credential-scoped Actions cache. Copy the selected check evidence
  onto the batch status so the selected classification is persisted without
  discarding merge-queue or review-thread fields the selected read does not
  observe.
- Cap: `maxBatchedFailureEscalations` (5) per workspace cycle. Throttle: a
  completed read is remembered per watch, head, and rollup failure count for
  one hour and keeps the selected display when that count returns; a failed or
  deferred attempt retries after `PRSyncFreshnessWindow`. The in-memory map is
  pruned with the cycle.
- A rollup failure without a positive counter-derived count is never settled
  and is persisted as before, including GitHub Enterprise reads without
  counters.
- Skipped, deferred (`AdmissionDeferredError`), or failed escalation persists
  the batch status unchanged. It does not enter auth circuits. Numbered-phase
  publication ordering and the searching phase are unchanged.
- A settled identical rollup makes no additional read and keeps the selected
  display, including when the cycle's escalation budget is exhausted.

## Regression tests (fail before the fix)

New `service_pr_watch_batched_failure_escalation_test.go`, using the
`service_pr_watch_batched_budget_test.go` harness:

- Stored selected success (2 failure records). The batch returns rollup failure
  with 2. Expect one settling `GetPRStatus` call and display `success`; a
  second identical cycle makes no further call.
- A new failing check replaces a superseded one without changing the count.
  Expect one read and the selected failure persisted.
- The full status read errors. Expect persisted display `failure`.
- The full status read errors, then the freshness window passes. Expect a retry
  and the selected result applied.
- Seven uncovered PRs in one workspace. Expect exactly 5 escalations.
- A batch failure without counters (GitHub Enterprise shape) over a stored
  selected success. Expect persisted display `failure` and zero `GetPRStatus`
  calls.
- A batch merge-queue entry with an escalated failure. Expect the entry,
  position, and estimate to survive the selected check update.
- A settled count with an exhausted cycle budget. Expect no read and the
  selected display preserved.
- A selection whose failure count stays below the rollup count. Expect one read
  per head and failure count: a repeated count makes no call after the
  freshness window and keeps the selected display, and a higher count escalates
  again.
- A detailed failure with the same failure count as a settled selected success.
  Expect the detailed failure to replace it.

## Verification

```bash
cd apps/backend && go test -trimpath ./internal/github/ -run 'BatchedFailureEscalation|BatchedBudget|CheckDisplay' -count=1
cd apps/backend && go test -trimpath -race ./internal/github/ -run 'BatchedFailureEscalation' -count=1
bash scripts/lint-go-changed <changed-go-files>
```

## Completion report

- Escalation: the numbered phase runs one full status read for every rollup
  failure with a positive count that is not already settled for its watch,
  head, and count. The selected check evidence is copied onto the batch status,
  so merge-queue and review-thread observations survive, and the settled count
  keeps the selected display when the same rollup returns.
- Bounds: at most five reads per workspace cycle. A completed read is keyed by
  watch, head, and failure count and holds for one hour; a failed read retries
  after the freshness window. A new failure count validates again. Entries
  older than the success TTL are pruned at cycle start.
- Unknown counts: a rollup failure without counters (including GitHub
  Enterprise) is persisted without a read, so missing evidence never erases a
  failure and cannot escalate forever.
- Tests: passed — focused `BatchedFailureEscalation|BatchedBudget|CheckDisplay`
  and the full `./internal/github/` package, including identical-count reuse, a
  same-count new failure, exactly five reads for seven uncovered PRs, retry
  after a failed read, merge-queue preservation, and settled-display preservation
  without cycle budget.
- Lint: passed — 0 issues.

## Files likely touched

- `apps/backend/internal/github/service_pr_watch_batched.go`
- `apps/backend/internal/github/service_pr_watch_batched_failure_escalation.go` (new helper)
- `apps/backend/internal/github/service_pr_watch_batched_failure_escalation_test.go`

## Dependencies

Task 01 (coverage rule and `failure_records`).
