---
status: draft
system: tasks
requirements:
  - REQ-TASKS-WORKFLOW-EARLY-STOP-001
  - REQ-TASKS-WORKFLOW-EARLY-STOP-002
  - REQ-TASKS-WORKFLOW-EARLY-STOP-003
---

# Workflow Early Stop System Design

## Purpose and boundaries

The orchestrator detects an early stop where it already refuses to complete a step
without a signal. It reuses the subscription evaluator's settled predicate and the
lifecycle queue. It adds no scheduler, table or transport.

## Requirement mapping

| Requirement                         | Design section                                        |
| ----------------------------------- | ----------------------------------------------------- |
| `REQ-TASKS-WORKFLOW-EARLY-STOP-001` | [Step policy](#step-policy)                           |
| `REQ-TASKS-WORKFLOW-EARLY-STOP-002` | [Detection and evaluation](#detection-and-evaluation) |
| `REQ-TASKS-WORKFLOW-EARLY-STOP-003` | [Limit and recipient](#limit-and-recipient)           |

## Step policy

`workflow_steps.early_stop` is a nullable JSON text column on SQLite and PostgreSQL.
Null means off. `models.EarlyStopPolicy` holds:

| Field           | Values                    |
| --------------- | ------------------------- |
| `max_continues` | integer, 1 to 20          |
| `then`          | `user` or `initial_agent` |

It follows `completion_conditions` through `StepDefinition`, `WorkflowStep`, DTOs, step
events, portable export, sync, clone, task transfer, templates and the web types.
Unknown fields and invalid values fail in one `Validate` method. Unlike
`completion_conditions`, configuration MCP tools can write it.

The policy applies only when `auto_advance_requires_signal` is true and the step has a
completion move. Other steps keep the stored value but ignore it.

In web settings, `STEP_OPTIONS` gains `continue-early-stop` in the Agent group. Its
control has a number field and a recipient select, and wraps on narrow screens.

## Detection and evaluation

`prepareEngineTurnCompletion` refuses a missing signal in two places: the owner guard
and `allowEngineSignalCompletion`. Both exclude user cancellation. Failed turns do not
reach them. One helper records the stop there, before the session changes to waiting.

`task_sessions.metadata.early_stop` holds `step_id`, `entry_id`, `turn_id`, `pending`,
`count` and `asked_initial`. A new step entry replaces the record.
Recording is idempotent by `(step_id, entry_id, turn_id)`: once a stopped turn has
been claimed, another completion event for that same turn must not make it pending
again.

`onAgentSubscriptionSignal` already runs for every state, queue, question, permission
and activity change. It also calls `evaluateEarlyStop(taskID)`, which loads the step
owner's record and continues only when all of these hold:

1. The record is pending, and its step and entry are current.
2. `agentSubscriptionSessionSettled` is true and returns the recorded turn.
3. No completion signal or completion evaluation exists for this entry.
4. `HasWorkflowWaitForTurn` is false, and queue auto-run is on.
5. No message sent by this session since the turn started went to another task, and each
   recipient session in this task is settled. `sender_session_id` in message metadata
   identifies these messages in transcripts and queues. A busy recipient's message
   reaches its transcript after the stopped turn, so delivery time has no upper bound.
   A message taken from a queue that has not opened the recipient's turn also holds.

Evaluating the whole task lets a recipient's settlement release the stop. A read error
keeps the stop pending and sends nothing.

After the compare-and-swap claim and durable lifecycle queue write, early-stop
continuation and help prompts drain from a tracked service worker detached from the
event callback. Turn completion can publish a synchronous session-state event while
holding the per-session queue guard; draining on that callback's stack would wait on
the guard held by its own caller. The worker waits for the guard and then rechecks the
session, route and queue gates through the shared drain.

A conditional metadata update that matches `turn_id` and `pending` clears `pending` and
increments `count`. Its winner queues one lifecycle prompt with the workflow step label
and coalesce key `early-stop:<session>`. The dispatch guard drops the prompt when the
step, entry or latest turn changed, or when marked direct user input arrived.

## Limit and recipient

Any message a person sends to the session is direct user input, whether it arrives
through the composer, queue add, queue append, or a queue held for capacity or provider
availability. Those paths persist `direct_user_input: true`; queue appends and merges
preserve it, and dispatch copies it to the transcript row. Automated queue entries,
workflow continuations, subscription wakes, step auto-starts, CI/PR automation and peer
messages never receive the marker. Both the message-added handler and
`HasDirectUserMessageAfter` use this positive marker. User-authored rows without it
leave `count` unchanged. Direct user input resets `count` to zero and clears
`asked_initial`, and makes any still-queued continuation stale.

When `count` equals `max_continues`, the evaluator clears `pending` and selects a
recipient. For `initial_agent` it reads `LoadWorkflowInitialSessionSnapshot`. It queues
the request when that session is promptable, is not the step owner, and `asked_initial`
is false. Otherwise it adds one status message to the step agent's conversation.
Continuation and help prompts carry the workflow step metadata, so the conversation
shows the step badge.

## Failure and recovery

- **Restart before the update:** the stop is still pending. One startup query lists
  sessions with a pending stop and evaluates their tasks.
- **Restart between the update and the queue write:** the continuation is lost and the
  step waits for the user, as it does today. This avoids a duplicate prompt.
- **Queue failure:** the update is reverted if the record is unchanged.

## Observability

Log each decision with task, session, step, turn, count and reason. Count
continuations, limit events and holds by reason, without task labels.

## Related decisions

- [Continue steps that stop early](../../../decisions/2026-12-31-continue-steps-that-stop-early.md)
- [Explicit completion signal](../../../decisions/0015-explicit-completion-signal-for-auto-advance.md)
