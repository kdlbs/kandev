---
status: current
system: ui
created: 2026-12-26
requirements:
  - REQ-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001
owners:
  - kandev
---

# Queue pause after Stop

## Boundary

This design maps criteria 001.6, 001.11, and 001.12. It extends the
[queue automation design](message-queue-automation-controls.md). The message
queue owns the state. The orchestrator decides when Stop and user messages
change it. [Decision](../../../decisions/2026-12-26-stop-pause-ends-on-user-message.md).

## State

`queue_session_state` gains `auto_run_stop_id TEXT NOT NULL DEFAULT ''`, in the
fresh schema and through the existing replay-safe `ALTER TABLE` list. A nonempty
value with Auto-run OFF means that Stop paused the queue. Each Stop has a new ID.

| Write | `auto_run` | `auto_run_stop_id` |
| --- | --- | --- |
| Stop while ON, with the existing pending-work condition | 0 | new ID |
| Stop while already Stop-paused | 0 | new ID |
| Stop while OFF by switch | 0 | empty |
| Switch, Send Now claim, manual drain, restart-recovery pause | as today | empty |
| User message carrying the current ID | 1 | empty |
| New session incarnation or purge | as today | empty |

Session transfer keeps its rule that a pause on either side wins. The
destination gets a new ID only when every side that is OFF was paused by Stop.

`setAutoRunTx` clears the ID, so existing writers need no change. Two new
operations hold the existing session lock and validate the exact identity:

- `PauseAutoRunForStop` replaces the pause calls in `finishCancelledAgentTurn`.
  It keeps both current conditions for an ON queue: visible pending entries, or
  an unaccepted queued dispatch.
- `ResumeAutoRunAfterStop` takes an expected ID. It changes the row only when the
  stored ID is equal and nonempty, and reports whether it did.

`silent_restart_recovery.go` keeps `PauseAutoRunIfPendingForSession`, so a
restart pause never resumes on a later message. The memory repository follows
the same table. The ID is internal and is not added to queue status.

## User message boundary

The entry points for user messages read the current ID once, when the request
arrives, and carry it as an explicit value. An empty ID, a failed read, or a
newer Stop therefore makes the resume a no-op. A failed read is logged and does
not reject the message.

`promptTaskOptions.userInitiatedPrompt` and `QueuedByUser` do not prove user
provenance. Agent, plugin, canvas, coordinator, and peer workflow messages also
use them. Only a caller that supplies the ID can end the pause.

### Direct messages

`promptTaskOptions.resumeStopID` is set only for the composer's `message.add`
path. `preparePromptDispatchAcceptance` calls `ResumeAutoRunAfterStop` from its
acceptance callback, and its early return must account for the new option. A
rejected prompt changes nothing. Auto-run is ON before the turn can complete,
and the ordinary turn-end drain then delivers the backlog. When the prompt first
needs a session resume, the compound resume-and-prompt retry carries the same
ID.

Provider acceptance and the database write cannot commit together. A crash
between them leaves the backlog paused, but the direct message was delivered.
A failed write is retried a few times within a short limit. The comparison makes
each retry safe after a newer Stop. If every attempt fails, the backlog also
stays paused.
The next user message or the switch resumes the queue.

### Queued messages

`QueuedMessage` gains a transient `ResumeStopID`, which is never serialized. The
transaction that inserts the entry, or merges it into an existing one, applies
the same comparison before commit. Freshness needs no separate signal: a replay
inserts nothing and so resumes nothing, even when its caller sends another
readiness notification. A commit makes both changes durable; a rollback makes
neither. Requeue, restore, transfer, and recovery inserts never set the field.

| User path | How the ID reaches the insert |
| --- | --- |
| Queue handler, including plan-comment and preview admission | Request field on the queued entry |
| External user follow-up | Same, through the identified queue admission |
| Session capacity and atomic feedback in `message_handlers.go` | Field on the entry passed to the once and idempotent writers |
| Competing first brief, workflow wait, runtime unavailable, and admission deferral in `message_handlers.go` | New `QueueComposerPrompt` |
| Append to the queue tail, used by review findings and comments | Request context, applied for both a merge and a new entry |
| Steer, queued or delivered directly | Request context set by the message handler |

`QueueComposerPrompt` shares its body with `QueueUserPromptWithReceipt` and adds
the ID. The MCP workflow promotion, task creation, and coordinator reply callers
keep their existing methods and supply no ID.

### Wakeup hold

Stop also arms the [wakeup hold](../../agents/system-design/wakeup-hold.md),
which blocks every automatic drain. A direct prompt releases it on acceptance.
A queued message must release it too, or Auto-run would be ON while nothing runs.

`UserQueueResume` carries the Stop ID and the hold revision read on arrival.
After a fresh admission commits and before the drain check,
`FinishUserQueueAdmission` releases that exact revision if Auto-run is ON. A
newer Stop has a new revision, so it stays held. A hold that is still arming is
not captured. While Auto-run is OFF the hold stays, because the message cannot
run. A failure is logged and leaves the hold, which the user can end with Allow
wakeups. A backend stop between the two writes follows the restart policy, which
never starts agents.

The Auto-run switch releases the current hold when it turns ON. The session may
still be starting or reconnecting, so the switch cannot rely on its own drain.
Later automatic drains skip held sessions and would leave the message queued.

### Order and concurrency

With entry A parked, a direct message B runs as B, then A. A queued message B
runs as A, then B. A Stop that commits after either resume pauses the queue
again. A Stop that commits before a delayed resume changes the ID, so the resume
does nothing and B stays queued behind A.

A successful resume publishes the existing queue status event after commit.
Final failure of the direct resume is logged and does not fail the accepted
message.

## Presentation

No control, layout, or copy changes. Desktop and phone read the same queue status,
so the existing Auto-run switch shows the change on both.

## Verification

Repository tests cover the state table on memory, SQLite, and PostgreSQL.
Orchestrator and handler tests cover every path above, both orders, a Stop between
receipt and resume, a replay after a newer Stop, and peer messages. The existing desktop and phone Stop journeys cover the rendered result.
