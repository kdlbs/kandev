---
created: 2026-12-29
status: done
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001
  - REQ-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-002
system_design:
  - ../../specs/integrations/system-design/github-pr-check-results.md
legacy_specs: []
---

# Fix plan: Background check confirmation never completes

## Overview

A PR whose failed check was replaced by a passing run stays red until a user
opens it. Let the poller's existing confirmation read finish. One work order
covers the backend change and its regression tests.

## Evidence and root cause

On PR #6418, head `eb6520c5`, `UI screenshots` failed at 14:52 UTC and a newer
run passed at 15:04. GitHub's rollup still counts the old run and reports
`FAILURE`. The monitor polled every minute through 15:52 and the task stayed
red. An interactive refresh at 15:54:38 stored the selected `success`.

`pollerContext` sets non-blocking background admission. `escalateBatchedFailure`
passes that context to `getPRStatus`, which makes sequential REST requests.
The first request starts the one-second pace and the second returns
`AdmissionDeferredError`. `confirmSelection` discards the error, so each retry
fails the same way. A temporary test reproduced this: `GetPR: ok`, then
`ListPRReviews: background_pacing`, stored display `failure`. The same fixture
under an interactive context stored `success`.

The existing escalation tests use a plain context and clients without
admission, so they cannot expose the defect.

## Requirement conformance

The code violates active criteria 001.1, 001.6, and 002.8. No requirement
changes. The system design omitted the admission mode of the confirmation read;
[Confirmation admission](../../specs/integrations/system-design/github-pr-check-results.md#confirmation-admission)
now defines it.

## Scope

### In scope

- Blocking background admission and one time budget for confirmation reads in
  the numbered watch phase and the Inbox pass.
- Rejection of confirmations that outlive the budget.
- Applying unrelated groups before the first confirmation.
- A debug log for unsuccessful confirmations.

### Out of scope

- The intermittent `401 Bad credentials` responses seen from 15:53 UTC.
- Provider `checks_state`, merge eligibility, and CI automation eligibility.
- Admission pace, poll cadence, the confirmation cap, and settlement windows.
- Frontend changes. All surfaces already read the stored display state.
- Publication is deferred to the assigned PR step.

## Technical approach

All production edits are in `apps/backend/internal/github`.

1. `rate_coordinator.go`: add the inverse of `WithNonBlockingGitHubAdmission`
   next to it. It sets the existing context key to false.
2. `service_pr_watch_batched_failure_escalation.go`: add
   `batchedFailureConfirmationBudget` and one helper that derives the waiting,
   time-bounded context. `confirmBatchedFailureDisplay` receives that context,
   skips a new claim once it has expired, and treats a result as failed when it
   has expired after the fetch. Log the discarded error.
3. `service_pr_watch_batched.go`: `applyNumberedBatchGroups` applies groups
   whose status cannot be validated first, then confirms and applies the rest
   in the existing oldest-attempt order.
4. `service_inbox_refresh.go`: `confirmInboxBatchChecks` uses the same helper
   and retains its apply-reserve deadline.

This is the simplest sufficient change. Resuming a partial read would need
stored intermediate evidence and new scheduler state. Interactive priority
would let background work bypass its quota reserve. Skipping the review
request alone would still leave several sequential requests.

## Tests

| Criterion | Evidence |
| --- | --- |
| 001.1, 001.6 | `service_pr_watch_confirmation_admission_test.go`: `TestPollerConfirmationReplacesSupersededFailure` |
| 001.5 | Same file: `TestConfirmationPastBudgetIsNotSettled` |
| 001.6 | Same file: `TestConfirmationDoesNotWithholdOtherPRs` |
| 002.8 | Same file: `TestPollerInboxConfirmationWaitsForAdmission` |

The fixture places real `RateAdmission` in front of each REST read and runs
under `pollerContext`. Use `synctest` for pacing and deadlines.

No browser test is needed. No rendered behavior changes, and existing tests
cover the display of a stored selected state.

## Work orders

- [x] [Task 01: Let background confirmation reads complete](task-01-confirmation-admission.md)

## Verification results

Completed 2026-12-29.

- The four new tests failed before the source edits for the expected reasons
  and pass after them.
- Focused tests with `-race`, the full `internal/github` package and
  `lint-go-changed` pass.
- An existing escalation test now passes the confirmation context explicitly.

## Risks

- A phase with superseded failures can take up to 20 seconds longer. This
  delays branch discovery, workflow attention, and later workspaces in that
  cycle. A settled result is reused for one hour when no checks are active.
- A passive sync that joins an unfinished target waits for that target within
  the same budget. Interactive PR feedback reads do not join it.
- Low remaining quota lengthens the pace, so a read may not fit the budget.
  The PR then keeps its stored evidence, as it does now.
