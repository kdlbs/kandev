---
created: 2026-12-06
status: implemented
requirements:
  - REQ-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001
  - REQ-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-003
system_design:
  - ../../specs/tasks/system-design/workflow-explicit-completion-signal.md
legacy_specs: []
---

# Fix plan for asynchronous workflow step completion

## Overview

An eligible completion signal from an asynchronous ACP turn advances the
workflow when Kandev settles that turn. One work order delivers the readiness
change, the workflow guard, and the regression tests.

The Tasks system owns the move and its review handoff. The ACP lifecycle
supplies evidence that the source turn ended. The existing
[entry-bound turn decision](../../decisions/2026-10-22-entry-bound-delivery-turns.md)
sets the attribution rules.

## Incident and reproduction

On December 6, 2026, OpenCode resumed on Implement outside a Kandev prompt.
At 22:26 UTC, raw ACP frame 3308 showed the accepted completion signal with
outcome `pending`. The backend recorded `async_turn_idle` at delivery sequence
3380 with an empty `submission_id`. The source output turn and signal both
identified entry 11247.

The readiness handler closed the turn. The workflow engine then deferred
evaluation because the terminal lacked the submission identity required
for a dispatched prompt. The signal stayed pending. The follow-up started
a tracked prompt, and the next signal committed transition 11253 to Review.

Reproduce the sequence with a closed predecessor turn, one projected native
output turn, its accepted signal, and one unnumbered idle completion. Drive
the readiness handler and read the stored workflow step. Current code
leaves the task on Implement. The regression expects one transition to Review
and one reviewer prompt from the source signal.

## Scope

### In scope

- Signal-gated Kanban tasks with a live ACP idle completion and a matching
  signal from the turn that ended.
- Exact turn and workflow entry checks before evaluation and at commit.
- Existing workflow policy, destination admission, receipt, and reviewer handoff.

### Out of scope

- Office recovery policy, legacy or passthrough transports, and turn restoration.
- Prompt admission, delivery schema, MCP arguments, and workflow UI.
- Historical signal replay or mutation of the task from the incident.

## Technical approach

1. Carry the adapter's `async_turn_idle` classification on the internal
   `agent.ready` event from lifecycle to the orchestrator. Use the existing
   delivery keys and the captured canonical turn to establish ownership.
2. At the workflow decision point in `handleAgentReady`, reconcile the exact
   signal for the turn that closed. Reuse the normal workflow evaluator after
   deferred move, clarification, and queue rules have run.
3. Use the existing signal guard and move transaction to compare the entry,
   signal ID, and latest turn for this path. Commit the receipt and move
   together. Let destination entry actions dispatch the review prompt.

The existing receipt already proves which signal won the transition.
The async path needs this proof and the closed turn. A submission ID proves
ownership of a dispatched prompt.

See the [acceptance criteria](../../specs/tasks/requirements/workflow-explicit-completion-signal.md)
and [settlement design](../../specs/tasks/system-design/workflow-explicit-completion-signal.md#asynchronous-acp-turn-settlement).
The public [automation guidance](../../public/automation-and-mcp.md)
already describes completion from self-resumed turns.

| Runtime path | Evidence | Behavior and verification |
| --- | --- | --- |
| OpenCode ACP and other ACP adapters using the native idle finalizer | Live, unnumbered idle terminal from the canonical output turn's stream | Reconcile its accepted signal during settlement. `TestNativeAsyncStepCompletionAdvancesOnce` |
| Kandev-dispatched ACP prompt | Prompt generation and bound delivery submission | Use the submission-bound workflow path. `TestAgentReadyRetainsDurableTerminalIdentity` |
| Unproven or replayed native terminal | Missing proof, a different stream, or a later turn or entry | Reject the immediate move. A late terminal leaves successor work intact. `TestNativeAsyncStepCompletionPreservesSuccessor` |
| Office, passthrough, and other readiness sources | Existing transport or task ownership | Use the existing eligibility and recovery paths. `TestNativeAsyncStepCompletionRespectsBarriers` |

## Tests

| Criterion | Planned evidence |
| --- | --- |
| AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.4 | Canonical output turn with the step and entry recorded at creation. Reuse `TestDeliveryFallbackStepCompletionAdvancesOnce`. |
| AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.6 | Real readiness entry point, signal receipt, workflow move, and review prompt. Check the same signal after a duplicate end event. |
| AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-003.7 | A replay or a prior entry cannot use a later signal. Check a newer native turn at the move transaction on SQLite and PostgreSQL. |

## End-to-end evidence

The backend integration test runs the readiness handler against real task
storage and the workflow engine. It observes the destination entry and its
prompt through the existing review routing fixture. This covers the workflow
handoff without a browser fixture or a live provider account.

## Work orders

- [x] [Task 01. Reconcile workflow completion for asynchronous turns](task-01-reconcile-async-completion.md)

## Verification results

The red regression failed on `step-a` before the change. After implementation:

- `go test -trimpath -tags fts5 -p 2 -race -count=1 -run '^(TestNativeAsyncStepCompletion.*|TestDeliveryFallbackStepCompletionAdvancesOnce|TestPartialDeliveryWorkflowIdentityRemainsBlocked|TestStepCompletionOutcome_(NativeVerificationKeepsAcceptedSource|QueuedReviewAndPromotion|ProofFailureRetriesSameSignal)|TestAgentReadyWaitsForReservedTurnThenDropsGenerationlessEventOnRollback)$' ./internal/orchestrator` passed.
- `go test -trimpath -tags fts5 -p 2 -race -count=1 -run '^(TestNativeAsyncCompletion.*|TestAgentReadyRetainsDurableTerminalIdentity|TestAgentEventHandling)$' ./internal/agent/runtime/lifecycle ./internal/orchestrator/watcher` passed.
- `go test -trimpath -tags fts5 -p 2 -race -count=1 -v -run '^Test(Postgres)?StepCompletionOutcome_(NewerTurnRejectsAsyncCommit|ReplacementWinsCommitRace|ReentryRejectsOldSource)$' ./internal/task/repository/sqlite` passed on SQLite. The PostgreSQL cases skipped because `KANDEV_TEST_POSTGRES_DSN` is unset.
- `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`, and `git diff --check` passed.
- `golangci-lint run` on the changed packages with `--new-from-rev=17cba5371f821084a3097b93399eae8676a8276c` passed.

Static-review follow-up added the companion stream terminal binding, ordinary
readiness preservation, pinned source authorization, and Office scoping. The
focused race suites and changed-package lint passed again.

## Risks

- A delayed unnumbered terminal can arrive while a different turn is active.
  Match the stream and sequence before the terminal can close a turn.
- A new output turn or workflow entry can appear during evaluation. Check the
  expected turn and entry again in the move transaction.
- The new path and the signal subscriber can both see a pending signal. The
  exact signal guard and committed receipt govern which transition wins.
