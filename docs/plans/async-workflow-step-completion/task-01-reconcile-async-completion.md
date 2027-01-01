---
id: "01-reconcile-async-completion"
title: "Reconcile workflow completion for asynchronous turns"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001
  - REQ-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-003
acceptance_criteria:
  - AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.4
  - AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.6
  - AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-003.7
system_design:
  - ../../specs/tasks/system-design/workflow-explicit-completion-signal.md
---

# Task 01. Reconcile workflow completion for asynchronous turns

## Summary

Use the native idle terminal and the closed turn's accepted signal to evaluate
a signal-gated move. Drive the existing workflow transition and review
handoff during the original turn's settlement.

## In scope

1. Add `TestNativeAsyncStepCompletionAdvancesOnce` first. Use the projected
   turn setup from `TestDeliveryFallbackStepCompletionAdvancesOnce`.
   Claim the signal with the real turn ID and workflow entry. Deliver the
   captured `agent.ready` shape through the normal handler. Confirm that
   it fails at the workflow step assertion because the source stays on
   Implement. Use `WorkflowStepID` and the ledger to assert movement.
   Runtime status can show `REVIEW` while the workflow step stays on Implement.
2. Carry a typed native idle completion indicator from the unnumbered
   lifecycle completion branch through the watcher. Derive it from a live,
   successful `async_turn_idle` event. Use its stream and sequence to verify
   the canonical turn before settlement. Extend the existing lifecycle test
   to check which readiness events carry the indicator.
3. After the readiness handler closes that turn and checks pending work,
   evaluate its exact signal through the existing workflow path. Pass the
   expected closed turn to the signal guard. Reuse the latest-turn lookup
   within the existing task transaction. Check the source signal and
   workflow entry at commit. Use the receipt and normal destination
   lifecycle to carry the review handoff.
4. Exercise duplicate, stale, and blocked completion in the same fixture.
   Use repository tests for the race in which a later turn wins before the
   guarded move commits.

## Out of scope

- Provider prompts, ACP idle timing, transport delivery, and schema changes.
- Office escalation, manual moves, and rendered controls.
- Backfill or recovery actions on the reported task.

## Acceptance

1. The source turn settles and its accepted signal records one transition
   receipt. Review receives one prompt with the signal's handoff.
2. Replay, a later turn, a different entry, and missing evidence keep
   successor work intact. A pending question or a queued prompt retains
   its existing priority.
3. The exact-turn commit check rejects a newer turn on SQLite and PostgreSQL.
   The ordinary prompt and later verification scenarios pass their focused
   regression checks.

## Verification

Run the first command before implementation. Confirm that the test fails
because the task stays on Implement. Run each command after implementation
from the repository root.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -p 2 -count=1 -run '^TestNativeAsyncStepCompletionAdvancesOnce$' ./internal/orchestrator)
(cd apps/backend && go test -trimpath -tags fts5 -p 2 -race -count=1 -run '^(TestNativeAsyncStepCompletion.*|TestDeliveryFallbackStepCompletionAdvancesOnce|TestPartialDeliveryWorkflowIdentityRemainsBlocked|TestStepCompletionOutcome_(NativeVerificationKeepsAcceptedSource|QueuedReviewAndPromotion|ProofFailureRetriesSameSignal)|TestAgentReadyWaitsForReservedTurnThenDropsGenerationlessEventOnRollback)$' ./internal/orchestrator)
(cd apps/backend && go test -trimpath -tags fts5 -p 2 -race -count=1 -run '^(TestNativeAsyncCompletion.*|TestAgentReadyRetainsDurableTerminalIdentity|TestAgentEventHandling)$' ./internal/agent/runtime/lifecycle ./internal/orchestrator/watcher)
(cd apps/backend && go test -trimpath -tags fts5 -p 2 -race -count=1 -v -run '^Test(Postgres)?StepCompletionOutcome_(NewerTurnRejectsAsyncCommit|ReplacementWinsCommitRace|ReentryRejectsOldSource)$' ./internal/task/repository/sqlite)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

Use a disposable `KANDEV_TEST_POSTGRES_DSN` for the PostgreSQL cases. Record
their results or skips separately. Run `scripts/lint-go-changed` with the
exact Go paths from the implementation diff. Record the expanded command.

## Lifecycle cases

| Criterion | Scenario and invariant | Evidence |
| --- | --- | --- |
| AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.4, AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.6 | Native output resumes after a closed prompt. The next step starts when that native turn settles. | `TestNativeAsyncStepCompletionAdvancesOnce` |
| AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.6, AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-003.7 | Duplicate delivery and replay after reopening the store leave one move, one receipt, and one review prompt. A terminal from the earlier turn cannot close a successor. | `TestNativeAsyncStepCompletionAdvancesOnce` and `TestNativeAsyncStepCompletionPreservesSuccessor` |
| AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-003.7 | A new turn wins after evaluation, or the task leaves and re-enters the step. The stale move cannot consume the signal. | `TestStepCompletionOutcome_NewerTurnRejectsAsyncCommit`, its PostgreSQL counterpart, and the existing re-entry tests |
| AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.6 | Pending clarification, a newer reserved prompt, or unavailable ownership evidence blocks immediate advancement. | `TestNativeAsyncStepCompletionRespectsBarriers` and the existing generationless readiness test |

The recovery paths already own a restart before the workflow move commits.
Keep the accepted signal available for their retry. The proof failure
regression exercises the move transaction's rollback.

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/manager_events.go` and
  `event_types.go` in the same directory.
- `apps/backend/internal/orchestrator/watcher/watcher.go` and its test.
- `apps/backend/internal/orchestrator/event_handlers_agent.go` and
  `step_completion_entry.go` in the same directory.
- `apps/backend/internal/task/models/workflow_step_transition_guard.go`
  and `apps/backend/internal/task/repository/sqlite/step_completion_entry.go`.
- `apps/backend/internal/orchestrator/native_async_step_completion_test.go`,
  `apps/backend/internal/agent/runtime/lifecycle/native_async_turn_identity_test.go`,
  and the repository's `step_completion_outcomes*_test.go` pair.

## Dependencies

None. The existing canonical turn stamps and completion receipts are inputs.

## Risks

- Validate the end event before it can close a newer turn. A check at move
  commit alone would come too late to protect that turn's runtime state.
- Keep the latest-turn check scoped to the asynchronous completion attempt.
  The ordinary reconciler can still use an earlier accepted signal after a
  native verification turn.
- Use the existing task lock. Canonical turn projection also takes that lock,
  so a new session-lock acquisition under it can create a lock cycle.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/tasks/requirements/workflow-explicit-completion-signal.md)
  and [settlement design](../../specs/tasks/system-design/workflow-explicit-completion-signal.md#asynchronous-acp-turn-settlement).
- [Completion outcomes and receipt proof](../../specs/tasks/system-design/workflow-completion-outcomes.md#commit-guard-and-proof).
- [Native ACP readiness](../../specs/platform/system-design/session-recovery-convergence.md#native-async-turn-ownership).
- `TestDeliveryFallbackStepCompletionAdvancesOnce` for canonical output
  projection and `TestStepCompletionOutcome_ReviewRecipientGetsLatestHandoffOnce`
  for reviewer dispatch.

## Results

Implemented native asynchronous turn settlement for signal-gated workflow
steps.

- Lifecycle marks a live, successful `async_turn_idle` completion on the
  internal `agent.ready` payload. Recovered terminals, dispatched completions,
  and terminals without stream identity keep the submission-bound path.
- Readiness records a stream-identity-bound decision for the companion complete
  frame. A stale terminal records a rejection so the stream consumer neither
  infers nor closes a successor.
- The readiness handler verifies the canonical output turn's stream and first
  sequence before settlement. A valid ordinary turn still settles normal
  readiness even without canonical proof, while a delayed terminal is dropped.
- Lazily started ordinary turns record their opening stream position, so a
  later native idle terminal can prove ownership without a canonical turn ID.
- After the existing deferred-move, clarification, and queue checks, the handler
  pins the task, session, step, entry, signal, and closed turn through workflow
  evaluation and commit. A changed source step or gate is rejected before any
  transition, and Office tasks keep their existing deferred-completion path.
- Added `TestNativeAsyncStepCompletionAdvancesOnce`,
  `TestNativeAsyncStepCompletionPreservesSuccessor` (including the companion
  stream frame), `TestNativeAsyncStepCompletionRespectsBarriers`,
  `TestNativeAsyncStepCompletionPreservesOrdinaryReadiness`,
  `TestNativeAsyncStepCompletionRejectsSourceMoveBetweenQualificationAndEvaluation`,
  `TestNativeAsyncStepCompletionDefersOfficeTask`,
  `TestNativeAsyncCompletionCarriesSettlementIdentity`, and the SQLite and
  PostgreSQL `Test(Postgres)?StepCompletionOutcome_NewerTurnRejectsAsyncCommit`
  pair.

The red regression failed on `step-a` before the change.

Commands:

```bash
(cd apps/backend && go test -trimpath -tags fts5 -p 2 -count=1 -run '^TestNativeAsyncStepCompletionAdvancesOnce$' ./internal/orchestrator)
(cd apps/backend && go test -trimpath -tags fts5 -p 2 -race -count=1 -run '^(TestNativeAsyncStepCompletion.*|TestDeliveryFallbackStepCompletionAdvancesOnce|TestPartialDeliveryWorkflowIdentityRemainsBlocked|TestStepCompletionOutcome_(NativeVerificationKeepsAcceptedSource|QueuedReviewAndPromotion|ProofFailureRetriesSameSignal)|TestAgentReadyWaitsForReservedTurnThenDropsGenerationlessEventOnRollback)$' ./internal/orchestrator)
(cd apps/backend && go test -trimpath -tags fts5 -p 2 -race -count=1 -run '^(TestNativeAsyncCompletion.*|TestAgentReadyRetainsDurableTerminalIdentity|TestAgentEventHandling)$' ./internal/agent/runtime/lifecycle ./internal/orchestrator/watcher)
(cd apps/backend && go test -trimpath -tags fts5 -p 2 -race -count=1 -v -run '^Test(Postgres)?StepCompletionOutcome_(NewerTurnRejectsAsyncCommit|ReplacementWinsCommitRace|ReentryRejectsOldSource)$' ./internal/task/repository/sqlite)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
(cd apps/backend && golangci-lint run ./internal/orchestrator ./internal/agent/runtime/lifecycle ./internal/task/models ./internal/task/repository/sqlite ./internal/orchestrator/watcher ./internal/agentctl/types/streams --new-from-rev=17cba5371f821084a3097b93399eae8676a8276c --timeout=15m --concurrency=2)
```

The focused orchestrator, lifecycle, watcher, and SQLite repository suites
passed. The PostgreSQL cases skipped because `KANDEV_TEST_POSTGRES_DSN` is
unset. Documentation validation, specification lint, and the diff check passed.
`scripts/lint-go-changed` timed out while loading the full package graph, so the
expanded changed-package `golangci-lint` command above was run directly and
reported no issues after the helper split removed one cyclomatic-complexity
finding.

Static-review follow-up:

- The companion complete stream now carries the same delivery identity and
  consumes the readiness decision, including explicit rejection, before it can
  infer an active turn.
- Ordinary readiness is preserved for valid non-canonical turns and still
  drains auto-run queue work. Office tasks remain on the deferred-completion
  path.
- Workflow evaluation pins the qualified task, session, step, entry, signal,
  and closed turn, and rejects a changed source or gate before applying.
- Turn-origin stamping happens once when a stream frame creates its turn, not
  on every event.
- Canonical completions also give an auto-run queued prompt priority over the
  workflow transition.
- A complete stream frame that arrives before its readiness mark resolves its
  owner from stored turn state instead of dropping completion and Git refresh.
- The follow-up focused race suites and changed-package lint passed again.
