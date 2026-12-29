---
id: "01-confirmation-admission"
specification_version: 1
title: "Let background confirmation reads complete"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001
  - REQ-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-002
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001.1
  - AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001.5
  - AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001.6
  - AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-002.8
system_design:
  - ../../specs/integrations/system-design/github-pr-check-results.md
---

# Task 01: Let background confirmation reads complete

## Summary

The PR monitor confirms a failing rollup with a full status read. That read
waits for background admission between requests and has a 20-second phase
budget. Superseded failures then clear without a user opening the PR.

## In scope

- The four source edits in the plan's technical approach.
- Regression tests that use real admission and `pollerContext`.

## Out of scope

- Exclusions listed in the plan, including the 401 responses and any change to
  admission pace, caps, or settlement windows.

## Acceptance

- Under `pollerContext`, one poll of a superseded failure stores the selected
  success. The batch query itself still uses non-blocking admission.
- An expired budget settles nothing, starts no further read, and leaves
  unstarted targets first in line. A real failure is never cleared.
- Groups that need no confirmation are applied before the first wait.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/github/rate_coordinator.go","apps/backend/internal/github/service_pr_watch_batched_failure_escalation.go","apps/backend/internal/github/service_pr_watch_batched.go","apps/backend/internal/github/service_inbox_refresh.go","apps/backend/internal/github/service_pr_watch_confirmation_admission_test.go"],"scenarios":[{"id":"superseded-clears","ac":["AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001.1","AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001.6"],"owner":"01-confirmation-admission","setup":"stored failure, passing replacement run, failing rollup, real paced admission","action":"run one batched sync under pollerContext","expected":"stored display is selected success and every REST read is admitted","check":"go test TestPollerConfirmationReplacesSupersededFailure","surfaces":[]},{"id":"budget-expiry","ac":["AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001.5"],"owner":"01-confirmation-admission","setup":"admission pace that exceeds the budget at the Actions request, with a second failing PR queued","action":"run one batched sync, then a later sync with normal pace","expected":"no settlement and no second read at expiry, then the later sync confirms","check":"go test TestConfirmationPastBudgetIsNotSettled","surfaces":[]},{"id":"unrelated-first","ac":["AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001.6"],"owner":"01-confirmation-admission","setup":"one failing PR and one passing PR in the same batch","action":"block the failing PR confirmation","expected":"the passing PR is already stored while confirmation waits","check":"go test TestConfirmationDoesNotWithholdOtherPRs","surfaces":[]},{"id":"inbox-waits","ac":["AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-002.8"],"owner":"01-confirmation-admission","setup":"unwatched PR with a superseded failure and running checks","action":"run the poller Inbox pass under pollerContext","expected":"stored display is selected pending","check":"go test TestPollerInboxConfirmationWaitsForAdmission","surfaces":[]}]}
```

## Verification

Run the new tests before the source edits. `superseded-clears` must fail with
a stored rollup failure. The most consequential risk is `budget-expiry`: a
truncated read could settle a false failure for one hour.

```bash
(cd apps/backend && go test -trimpath ./internal/github/ -run 'Confirmation|BatchedFailureEscalation|InboxRefresh|CheckDisplay|CheckSummary|BatchedBudget|StatusProgress|PRContinuation' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/github/ -run 'Confirmation|BatchedFailureEscalation' -count=1)
(cd apps/backend && go test -trimpath ./internal/github/ -count=1)
bash scripts/lint-go-changed apps/backend/internal/github/rate_coordinator.go apps/backend/internal/github/service_pr_watch_batched_failure_escalation.go apps/backend/internal/github/service_pr_watch_batched.go apps/backend/internal/github/service_inbox_refresh.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/github/rate_coordinator.go`
- `apps/backend/internal/github/service_pr_watch_batched_failure_escalation.go`
- `apps/backend/internal/github/service_pr_watch_batched.go`
- `apps/backend/internal/github/service_inbox_refresh.go`
- `apps/backend/internal/github/service_pr_watch_confirmation_admission_test.go`
- `apps/backend/internal/github/AGENTS.md`, for the new admission rule

## Dependencies

None.

## Risks

- `getPRStatus` discards an Actions error, so check context expiry after the
  fetch and not only its returned error.

## Parallelism

`sequential`

## Inputs

- System design: Superseded failures in batch counters; Confirmation admission.
- `supersededFailureFixture`, `escalationBatchResponse`, `seedEscalationWatch`,
  and the admission-backed client in `service_pr_watch_status_progress_test.go`.

## Results

Completed 2026-12-29.

- The four new tests failed before the source edits for the expected reasons
  and pass after them.
- Focused tests with `-race`, the full `internal/github` package and
  `lint-go-changed` pass.
- An existing escalation test now passes the confirmation context explicitly.
