---
created: 2026-12-28
status: implemented
requirements:
  - REQ-TASKS-STEP-AUTHORITY-001
system_design:
  - ../../specs/tasks/system-design/workflow-completion.md
legacy_specs:
  - ../../specs/current-turn-authority/spec.md
---

# Implementation Plan: Keep completion access after a session resumes

## Overview

Fix [issue 6353](https://github.com/kdlbs/kandev/issues/6353). A resumed step owner is refused by `step_complete_kandev` when its startup output is stored after the step prompt. One work order corrects admission and the transactions behind it together, because fixing either alone still refuses the call.

## Root cause

Resuming a parked session stores the agent's startup output in a synthetic, already completed turn marked `lifecycle_only` (`createCompletedTurn`). If it is created after the prompt turn, it is the newest row. Lifecycle-only turns must never be current-turn authority, but two layers count them:

1. **Admission.** `workflowOwnerInvocationIsCurrent`, `continuedInvocationTurn` and `stepCompletionLatestLaunch` in `mcp/handlers/step_completion_entry.go`, and `validateLatestWorkflowWaitTurn` in `workflow_wait.go`, take the last row of `ListTurnsBySession`.
2. **Transactions.** `latestTurnIDForClaimTx` in `task/repository/sqlite/step_completion_entry.go` filters only by `turnHistoryPredicate`. It guards the claim, wait registration, the owner guard and the guarded move.

The issue proposes a fix for two of the admission checks. With only that, the claim would still fail with "workflow entry changed before signal was recorded".

## Evidence

A temporary test on `54634b9a52` created a routed owner, an open prompt turn, then a lifecycle message through `Service.CreateMessage` with `CompletedTurn`:

| Call | Result before |
| --- | --- |
| `step_complete_kandev` | Refused with "no verified completion owner yet", as reported |
| `wait_for_event_kandev` | `stale` |
| `ClaimStepCompletionSignal` called directly | `ErrStepCompletionStale` |

A temporary prototype of the approach below made all three pass. The full `mcp/handlers` and `task/repository/sqlite` packages and the related `orchestrator` and `task/service` tests also passed. It ran on SQLite only and did not cover the guarded move. The test and prototype were removed.

## Scope

### In scope

- One rule for the latest turn in completion and wait admission, the claim and the guarded move.

### Out of scope

- When or whether lifecycle-only turns are created, and their display in turn history.
- `ListTurnsBySession` and `turnHistoryPredicate`, which other readers use for visible history.
- Schema changes, backfill, UI and refusal wording.
- Public docs, which already describe the intended behavior.
- Publication is deferred to the assigned PR step.

## Technical approach

- Add `LatestAgentTurn(turns []*Turn) *Turn` in `task/models`. It returns the last non-nil turn without a lifecycle-only marker, or nil. Accept the same marker values as `turnLifecycleOnlyPredicate`: `true`, `1`, `"true"` and `"1"`.
- Use it in the four admission functions above. With no agent turn, `stepCompletionLatestLaunch` uses its existing no-turn fallback.
- Use it in `latestTurnCompletedInCurrentEntry` in `task/service/step_approval.go`, replacing the same loop.
- Add `AND NOT (turnLifecycleOnlyPredicate)` to the query in `latestTurnIDForClaimTx`. Its callers need no change.

Do not switch the transaction to `currentTurnAuthority`. That also ranks open turns first and counts attempted but unpublished prompts, which would change the late-delivery rules. Do not accept any open bound turn either, because a newer prompt must still retire it.

This restores AC-TASKS-STEP-AUTHORITY-001.2, which already requires completion access on client reuse and resume. No requirement changes. The system design now defines "latest turn".

## Tests

| Criterion | Evidence |
| --- | --- |
| 001.2 accepted | `TestResumedOwnerLifecycleTurn` in `mcp/handlers/step_complete_lifecycle_turn_test.go` |
| 001.2 refused | `TestResumedOwnerLifecycleTurnRefusals` in the same file |
| 001.2 movement | `TestStepCompletionOutcome_LifecycleTurnKeepsSource` and `TestPostgresStepCompletionOutcome_LifecycleTurnKeepsSource` in `task/repository/sqlite` |
| 001.3 unchanged | Existing `TestSelfStarted*` tests |

No browser test is needed. The refusal happens in an MCP call and no rendered UI changes.

## Work orders

- [x] [Task 01: Ignore lifecycle-only turns in completion checks](task-01-latest-turn.md)

## Verification results

The work order's verification commands passed on SQLite. The PostgreSQL cases were skipped because no local instance is available; the Backend Tests CI job runs them. See the work order's Results.

## Risks

- Too broad a rule would let a retired endpoint act. The refusal cases place a lifecycle-only turn after a newer prompt to catch this.
- Lifecycle turns written before the marker existed still count as agent turns. The current-turn authority spec accepts that and prohibits a backfill.
- PostgreSQL is not available in this environment. Its case runs in the Backend Tests CI job.
