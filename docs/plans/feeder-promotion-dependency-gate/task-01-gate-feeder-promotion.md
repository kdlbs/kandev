---
id: "01-gate-feeder-promotion"
title: "Gate sessionless feeder promotion"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-TASK-DEPENDENCIES-001
acceptance_criteria:
  - AC-TASKS-TASK-DEPENDENCIES-001.1
system_design:
  - ../../specs/tasks/system-design/task-dependencies.md
---

# Task 01. Gate sessionless feeder promotion

## Summary

Prevent a feeder promotion from starting a blocked task in
[issue #5903](https://github.com/kdlbs/kandev/issues/5903). Preserve both the
pending promotion and the original start request so resolution can finish
the entry once.

## In scope

1. Add `TestHandleTaskMovedFeederPromotionWaitsForDependencies` and run the
   first verification command before editing production code. Use the
   existing SQLite and mock agent fixtures. Send a sessionless
   `watcher.TaskMovedEventData` with `QueuePromotion`, WIP admission, the
   current transition ID and a matching persisted promotion descriptor.
   Include the source step, an auto-start destination and a following step.
   Use `seedChainStepTask` or equivalent metadata with the flag intact.
   `newDeferredStartStepEntryFixture` removes the flag by default.
2. Exercise a blocked verdict and a dependency read error with
   `launchDependencyReader`. Before the fix the handler synchronously
   removes the marker and then launches asynchronously. Check the persisted
   descriptor immediately after return, including source and entry ID.
   Check the request, sessions and agent calls too. Use the durable claim
   as the proof that launch was skipped, without timing a negative wait.
3. In `handleTaskMoved`, after destination validation and before
   `claimMovedPromotion`, check the sessionless, nonqueued promotion
   branch with no manual barrier and an eligible loaded destination
   (`workflowmove.ShouldAutoStartAgent`). Use
   `dependencyBlocksAutoStart(ctx, task.ID, events.TaskMoved)`. Return on
   either kind of block. This path owns no create-time token. Keep the
   existing transition-specific claim for ready tasks and correct the
   comment describing `autoStartTaskForStep` as the sole gate.
4. For the blocked case, reopen the saved state through a fresh
   `newDeferredLaunchTestService` with the same repository and step getter.
   Use its resolved reader and `handleTaskDependenciesForTerminalState`
   with `TaskStateCompleted`. Join the launch via `counter.awaitLaunch`
   and `awaitLaunchedSession`. Replay the original move after success.
   For a transient lookup error, retry the same promotion with a clear gate.

## Out of scope

No new dependency query implementation, queue admission changes, session
launch flags, manual overrides, UI, database migrations or recovery workers.
Keep existing-session routing, queued moves and manual barriers intact.

## Acceptance

- With at least one unresolved predecessor or an unreadable gate, the task
  stays admitted with both records unchanged, zero sessions and zero starts.
- Once all predecessors succeed, the saved request produces one running
  session. Both records clear and duplicate delivery cannot start it again.
- A ready retry still uses the current promotion identity. Existing direct
  moves, same-step promotions and active-session routing retain their behavior.

## Verification

Run from the repository root. Expect the first command to fail on the lost
marker before the fix. Run the entire block after the change.

```bash
(cd apps/backend && go test -trimpath ./internal/orchestrator -run '^TestHandleTaskMovedFeederPromotionWaitsForDependencies$' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/orchestrator -run '^Test(HandleTaskMoved|ClaimMovedPromotion|QueuePromotion|FailedPromotedDeferredLaunch|DependencyResolution|TaskMovedInto|LoadedStepTaskMoved|RecoverTaskLifecycleAttemptConcurrentPromotion)' -count=1)
bash scripts/lint-go-changed apps/backend/internal/orchestrator/event_handlers_workflow.go apps/backend/internal/orchestrator/workflow_cross_step_promotion_identity_test.go
git diff --check
```

## Files likely touched

- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/orchestrator/workflow_cross_step_promotion_identity_test.go`

## Dependencies

None.

## Risks

Do not replace the entry-specific claim with a generic metadata removal.
A stale delivery could otherwise claim a later promotion. Avoid a second
dependency read on paths that already passed the gate.

## Parallelism

Sequential.

## Inputs

- [Dependency requirement](../../specs/tasks/requirements/task-dependencies.md)
  and [promotion and recovery design](../../specs/tasks/system-design/task-dependencies.md#relationship-to-existing-mechanisms).
- In `apps/backend/internal/orchestrator/`, see
  `deferred_launch_consume_test.go` for the same-step control
  `TestQueuePromotionOfBlockedWIPOverflowDoesNotLaunch` and
  `workflow_store_test.go` for `TestWorkflowStore_ApplyTransitionFeederPullClearsQueueMarker`.

## Results

Implemented `AC-TASKS-TASK-DEPENDENCIES-001.1` at the feeder promotion event
boundary. `handleTaskMoved` now checks `dependencyBlocksAutoStart` before
claiming the promotion marker for a sessionless, admitted, nonqueued
promotion into an eligible auto-start destination. A genuine block with a
saved deferred request or an unreadable gate returns before the claim,
preserving WIP admission, the pinned promotion descriptor and the deferred
launch request. A genuine block with no saved launch request settles the
current promotion entry without launching. The existing transition-specific
claim remains for ready promotions. A feeder event carrying a workspace-only
prepared primary is gated the same way and, when ready, resumes through the
saved deferred request and prepared-primary reuse. Settling an entry without a
launch clears its one-shot move options marker so later optioned moves are not
blocked.

`TestHandleTaskMovedFeederPromotionWaitsForDependencies` covers the blocked
verdict, dependency read error, fresh-service resolution, duplicate move
replay and clear-gate retry. It also covers a workspace-only prepared primary
that stays gated through recovery or a feeder promotion event while blocked and
later reuses the prepared primary with the saved deferred request, a promotion
without a saved request that settles before predecessor completion and startup
recovery and clears one-shot move options, and a stale feeder replay that
preserves a newer promotion entry. Before the fix it failed
because the descriptor was gone after the blocked return; after the fix it
passed. The focused race command passed, changed-file Go lint reported 0
issues, and `git diff --check` passed. The race run also covers stale entry
identity in `TestClaimMovedPromotionLegacyZeroIDPreservesPinnedEntry`,
same-step admission in `TestQueuePromotionOfBlockedWIPOverflowDoesNotLaunch`
and competing starts in
`TestRecoverTaskLifecycleAttemptConcurrentPromotionAndAutoStartOnCreateLaunchesOnce`.
No owner transfer or cancellation behavior changes. The test boundary runs
from the shared backend event through persisted session state to the agent
manager. Browser input and rendering do not participate in feeder promotion.
