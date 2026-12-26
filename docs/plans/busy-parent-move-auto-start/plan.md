---
created: 2026-12-25
status: implemented
requirements:
  - REQ-TASKS-SUBTASK-COMPLETION-TRIGGER-005
  - REQ-TASKS-WORKFLOW-PR-EVENTS-001
system_design:
  - ../../specs/tasks/system-design/subtask-completion-busy-parent-wake.md
  - ../../specs/tasks/system-design/workflow-pr-lifecycle-events.md
legacy_specs: []
---

# Implementation Plan: Busy Parent Move Auto-Start

## Overview

Keep a parent's turn alive when an external trigger moves it to an auto-start
step, and deliver the step prompt after the turn
([issue #6189](https://github.com/kdlbs/kandev/issues/6189)). One work order,
because the state change and its queue race share one code path and one proof.

## Root cause

`applyEngineTransitionWithCommitResultMode`
(`apps/backend/internal/orchestrator/event_handlers_workflow.go`) sets a
`RUNNING` session to `WAITING_FOR_INPUT` for every trigger. That assumes the turn
has ended, which holds for `on_turn_complete` but not for external triggers.
`queueAutoStartPromptIfRunning` then does not queue. The direct prompt waits
`agentPromptReadyTimeout` (30 s), and `reapPromptUnreadyExecution` force-stops the
working agent.

## Evidence

Checked at `53e9dccbfb` with temporary tests and a prototype, both removed:

- With an active turn, `on_children_completed`, `on_pr_merged` and `on_pr_closed`
  each left the session `WAITING_FOR_INPUT` with nothing queued. The PR triggers
  share the defect.
- With the settlement skipped, each trigger kept `RUNNING` and queued one prompt.
- `handleAgentReady` then delivered the prompt once, and the task stayed on Report
  even though Report had an `on_turn_complete` move.
- The full `internal/orchestrator` package passed with that prototype.

The prototype did not include the destination and passthrough conditions or the
post-queue drain. The queue race and the WIP case come from reading the code.

## Scope

### In scope

- Moves by the three external triggers into an `auto_start_agent` step during an
  active ACP turn.
- Delivery when the turn ends while the prompt is being queued.

### Out of scope

- WIP-deferred moves, destinations without `auto_start_agent`, and passthrough
  sessions. The system design gives the reasons.
- The 30 s readiness timeout and its force-stop, which remain the recovery for an
  unresponsive agent.
- Publication is deferred to the assigned PR step.

## Technical approach

1. Add a small predicate for the four design conditions and use it to guard the
   existing settlement block. `on_turn_complete` and `on_agent_error` are
   untouched.
2. Move `autoStartAgentCallback.drainIfTurnEnded` to `Service` and also call it
   after a successful auto-start in the `case hasAutoStart` branch of
   `launchAfterOnEnterDispatchWithCompletion`.
3. Record the kept turn and skip the destination's `on_turn_complete` when that
   turn ends.

This reuses the queue path that manual mid-turn moves already use. The reporter's
trigger-only condition is not enough: it would skip the settlement for a parent
without an active turn, and it does not cover PR events.

## Tests

New file: `apps/backend/internal/orchestrator/event_handlers_external_move_busy_test.go`.

| Criterion | Test |
| --- | --- |
| `005.1`, `PR-EVENTS-001.10` | `TestExternalTriggerMove_KeepsActiveTurnAndQueuesPrompt` (one case per trigger) |
| `005.2` | `TestChildrenCompletedMove_DeliversPromptOnceAfterTurn`, `TestChildrenCompletedMove_DeliversPromptWhenTurnEndsWhileQueueing` |
| `005.3` | `TestChildrenCompletedMove_StaleRunningPromptsDirectly` |
| `005.2` (carried turn) | `TestExternalTriggerMove_EarlierTurnDoesNotCompleteDestinationStep` |
| Unchanged cases | `TestExternalTriggerMove_SettlesSessionWhenNothingIsQueued` (WIP-deferred, no auto-start, passthrough) |

The first test fails before the correction. No browser test is needed because no
rendered behavior changes.

## Work orders

- [x] [Task 01: Keep the active turn and queue the step prompt](task-01-keep-active-turn.md)

## Verification results

The work order's commands passed; see its Results. The full backend suite is
left to CI.

## Risks

- The carried-turn record is in memory. A backend restart drops it together with
  `activeTurns`, and recovery settles the interrupted turn.
- A stale `activeTurns` entry would queue the prompt until the next turn end or
  resume. `flipStaleRunningToWaiting` already relies on the same map.
- The post-queue drain also runs for manual moves. It acts only when the session
  is no longer in a turn, and the queue claim prevents double delivery.
