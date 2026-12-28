---
created: 2026-12-28
status: in_progress
requirements:
  - REQ-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001
system_design:
  - ../../specs/integrations/system-design/github-connection-availability.md
legacy_specs: []
---
# Implementation plan: PAT watch deadlock repair

## Overview

Fix [issue 6394](https://github.com/kdlbs/kandev/issues/6394) and the related hangs
found by auditing the same locks. Task 01 corrects re-entry and lock order. Task 02
then removes locking from the shared feedback read. Task 02 comes second because its
PAT cases need the re-entry fix.

## Evidence and root cause

Confirmed on `eff91b2701` with temporary tests, since removed:

1. **Self-deadlock (reported).** A result is applied under the workspace write
   lock. If `RequiredReviews` is nil, `fetchRequiredReviewsForTaskPR` resolves the
   PAT, whose callback calls `RLock` on the same mutex. The callback receives only
   a workspace ID, so it cannot see the re-entry marker. Reachable from
   `applyBatchedNumberedWatch`, `Poller.applyPRStatusForWatch` and `SyncTaskPR`.
2. **Lock-order inversion (found during analysis).** `runPRStatusSync` calls
   `applyPRWatchStatusResult` with a new background context and no workspace lock.
   It takes the lifecycle lock, then waits for the workspace lock. A poller holds
   the workspace lock and waits for the same lifecycle lock. Both hang.
   With only the fix suggested in the issue, the inversion test still failed.
3. **Subscriber re-entry.** Even with `RequiredReviews` set, publishing
   `github.task_pr.updated` under the lock can call the workflow-wait handler, which
   resolves the PAT through `GetPRFeedbackForAutomation`. This hangs like cause 1.
4. **Discovery inversion.** The discovery functions have the inversion from cause 2
   when a subscriber resolves the PAT. No current production subscriber is confirmed
   to do so for a discovery event; a simulated subscriber reproduced it.
5. **Shared stripe.** The lock is one of 64 stripes, but the marker compares
   workspace IDs. A nested mutation for another workspace on the same stripe hangs.
   No current production nesting is confirmed.
6. **Shared feedback read (every connection source).** The `getPRFeedback`
   singleflight closure calls `SyncTaskPR`, which takes the workspace lock and
   publishes synchronously. The workflow-wait handler can request the same feedback
   and join its own read. Separately, a lock holder can join a read that waits for
   that lock. Both reproduced for PAT and `gh` CLI connections. The production route
   needs an open workflow wait and an unconfirmed check failure.
7. **Stale marker.** The marker stays in the context after unlock. With only the
   suggested fix, a detached context resolved a PAT while another goroutine held
   the write lock. No current production path is confirmed to do this.

An earlier draft moved the required-review lookup ahead of both locks. Review found
that this lets an older result overwrite a newer one, so the lookup stays inside.

Existing tests missed this because `configureTestWorkspaceAuth` replaces the
resolver and drops the callback installed by `NewService`.

Prototypes covered every cause with `-race` and passed the complete
`internal/github` package. The first kept the lookup inside both locks, as planned
here, and covered causes 1 and 2. Later ones added the lease, discovery order, stripe
and feedback changes, but had the lookup ahead of the locks. The exact combination
planned here has not been run.

The audit found no hang in the raw lock holders (settings, presets, reservations,
connection replacement, personal authorization): they nest no locked GitHub call.
Connection copying already locks two stripes in a fixed order.

## Scope

### In scope

- Context-aware PAT read lock, live stripe lease, and one lock order for status and
  discovery results.
- Feedback persistence outside the shared read.
- Focused service regressions.

### Out of scope

- Moving event publication or provider reads out of the polling and `SyncTaskPR`
  critical sections. Watch retirement relies on publication inside the boundary.
- Credential, polling, retirement, API, schema and UI changes.
- Publication is deferred to the assigned PR step.

## Technical approach

Follow the [design](../../specs/integrations/system-design/github-connection-availability.md).
All paths are in `apps/backend/internal/github/`.

- `service_enterprise_hosts.go`: replace the string marker with a lease and add
  `holdsWorkspaceMutation`. Use it in `lockResourceMutation`.
- `auth_resolver.go`: pass `ctx` through the `workspacePATReadLock` callback.
- `service.go`: skip `RLock` in the callback when the lease is live.
- `service_pr_watch_result.go`: take the workspace lock before the lifecycle lock in
  `applyPRWatchStatusResult` and the two discovery functions. Keep the
  required-review lookup inside both locks.
- `service_pr.go` and `service_pr_feedback_sync.go`: resolve stored workflow reasons
  inside the shared read. Persist the raw feedback after it returns, only in the
  fetching caller, after rechecking the operation fence.

This reuses the existing re-entry mechanism and corrects the order in the
shared functions instead of at each caller. The lease is the only new structure;
AC .3 requires it because PAT reads now rely on the marker.

| Source | Takes PAT read lock | Expected result |
| --- | --- | --- |
| PAT | Yes | Re-enters under a live lease; otherwise unchanged |
| GitHub App, CLI, legacy | No | Resolution unchanged; lock order and feedback fix apply |

## Tests

New file `service_pr_watch_locking_test.go`, with a fixture that keeps the
`NewService` callback. Extend `service_pr_feedback_sync_test.go` for task 02.

| Test | Criteria |
| --- | --- |
| `TestPRStatusApplyReleasesPATWorkspaceConnection` (batched, REST, task sync, subscriber) | .1 |
| `TestConcurrentPRWatchApplyDoesNotDeadlock` (status, discovery) | .2 |
| `TestSlowRequiredReviewLookupDoesNotOverwriteNewerStatus` | .2 |
| `TestWorkspaceMutationReentersSharedStripe` | .3 |
| `TestReleasedWorkspaceMutationDoesNotBypassPATReadLock` | .3 |
| `TestPRFeedbackReadDoesNotJoinItself` (PAT, CLI) | .4 |
| `TestPRFeedbackReadDoesNotBlockWorkspaceHolder` (PAT, CLI) | .4 |
| `TestPRFeedbackJoinedReadersPersistOnce` | .4 |
| Existing `TestGetPRFeedbackForWorkspace_DoesNotWritePromotedReasonToOtherRows` | .4 |
| Existing `TestGetPRFeedbackForWorkspace_CachedFeedbackKeepsResolvedReason` | .4 |

No E2E test: nothing rendered changes, and the service boundary proves the hang.

## Work orders

- [x] [Task 01: Make PR result application lock-safe](task-01-lock-safe-status-apply.md)
- [ ] [Task 02: Persist feedback outside the shared read](task-02-feedback-persistence.md)

## Verification results

Passed on the final combination:

- Task regressions with `-race -count=10` for both work orders.
- `go test ./internal/github`, `go vet`, `go build ./...` and changed-file Go lint.
- Orchestrator and workflow sync packages.
- Document validation, specification lint and `git diff --check`.

## Risks

- The write lock now covers on-demand status application, including a cold
  branch-protection request. PAT reads and local writes in that workspace can wait
  for that bounded request, as they already do for polling and `SyncTaskPR`.
- Cross-stripe nesting stays unsupported and is not enforced at runtime.
- Joined feedback callers can now return just before linked task rows are updated.
- Synchronous subscribers still run under the workspace lock. A subscriber that waits
  for a different lock could form a new inversion, for example a workflow operation
  lock held by a retry that needs GitHub credentials. This is unproven and needs an
  event-delivery design, so track it separately.
- Reviewers may expect the smaller patch from the issue. It leaves causes 2 and 4 to 7.
