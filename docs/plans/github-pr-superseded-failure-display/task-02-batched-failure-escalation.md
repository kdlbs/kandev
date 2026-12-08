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
  statuses whose display is a rollup failure that the stored same-head
  `check_summary` does not cover (Task 01 rule).
- Uncovered results run `checkPRWatchWithClient` for that watch, which already
  uses the credential-scoped Actions cache. Persist that selected status instead
  of the batch status.
- Cap: `maxBatchedFailureEscalations` (5) per workspace cycle. Throttle: a
  completed escalation is remembered per watch, head, and rollup failure count
  for one hour and keeps the selected display when that count returns; a failed
  or deferred attempt retries after `PRSyncFreshnessWindow`. The in-memory map
  is pruned with the cycle.
- A rollup failure without a positive counter-derived count is never escalated
  and is persisted as before, including GitHub Enterprise reads without
  counters.
- Skipped, deferred (`AdmissionDeferredError`), or failed escalation persists
  the batch status unchanged. It does not enter auth circuits. Numbered-phase
  publication ordering and the searching phase are unchanged.
- A covered rollup failure triggers no escalation and no publication.

## Regression tests (fail before the fix)

New `service_pr_watch_batched_failure_escalation_test.go`, using the
`service_pr_watch_batched_budget_test.go` harness:

- Stored selected success (2 failure records). The batch returns rollup failure
  with 2. Expect zero `GetPRStatus` calls, display stays `success`, no
  `github.task_pr.updated` event.
- No stored selection. The batch returns rollup failure and the mock full status
  returns selected success. Expect one `GetPRStatus` call and persisted display
  `success`. A second cycle makes no further call.
- The full status read errors. Expect persisted display `failure`.
- The full status read errors, then the freshness window passes. Expect a retry
  and the selected result applied.
- Seven uncovered PRs in one workspace. Expect exactly 5 escalations.
- A batch failure without counters (GitHub Enterprise shape) over a stored
  selected success. Expect persisted display `failure` and zero `GetPRStatus`
  calls.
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

- Escalation: the numbered phase replaces an uncovered rollup failure with the
  selected status from `checkPRWatchWithClient` before the normal apply.
  Covered failures skip the read and publish nothing.
- Bounds: at most five reads per workspace cycle. A completed read is keyed by
  watch, head, and failure count and holds for one hour; it also preserves the
  selected display when the same count returns, even if the selection counted
  fewer records. A failed read retries after the freshness window. A new
  failure count escalates again. Entries older than the success TTL are pruned
  at cycle start.
- Unknown counts: a rollup failure without counters (including GitHub
  Enterprise) is persisted without a read, so missing evidence never erases a
  failure and cannot escalate forever.
- Failure safety: skipped, deferred, or failed reads keep the batch status, so
  a stored failure is never erased by missing evidence.
- Tests: passed — focused `BatchedFailureEscalation|BatchedBudget|CheckDisplay`
  and the full `./internal/github/` package, including exactly five reads for
  seven uncovered PRs, one read per head and count across cycles, and a retry
  after a failed read.
- Lint: passed — 0 issues.

## Files likely touched

- `apps/backend/internal/github/service_pr_watch_batched.go`
- `apps/backend/internal/github/service_pr_watch_batched_failure_escalation.go` (new helper)
- `apps/backend/internal/github/service_pr_watch_batched_failure_escalation_test.go`

## Dependencies

Task 01 (coverage rule and `failure_records`).
