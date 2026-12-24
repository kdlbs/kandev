---
status: draft
system: platform
created: 2026-12-22
updated: 2026-12-22
requirements:
  - REQ-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005
---

# Low disk space automatic resume

## Purpose and boundaries

Resume a session that Kandev stopped for low disk space.
[Storage diagnostics](delivery-storage-diagnostics.md) owns observations and
[delivery failure handling](durable-delivery-failure.md) owns terminal settlement.
This design adds no journal threshold, table, setting, or browser timer.

| Requirement | Design sections |
| --- | --- |
| REQ-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005 | Stop cause; Pending resume; Resume |

## Stop cause

The disk guard in `refreshDeliveryPressure` cancels the active submission without recording a storage cause.
Its terminal therefore looks like an ordinary cancellation.

`Manager` shall capture a `DeliveryStorageDiagnostic` when it begins a pressure cancellation, keyed by submission ID.
Attach it to that submission's actual terminal through the existing `AgentEvent.Storage` field, on both the normal and drain paths.
A physical guard uses `disk_space_low`. `ENOSPC` and `EDQUOT` keep `filesystem_full` and `disk_quota_exceeded`.
Logical journal and stream limits keep their own reasons and never qualify for this resume.
A user cancellation that already owns the turn receives no storage cause.

## Pending resume

`handleAgentReady` and the completion path receive the cause through the existing lifecycle payload.
For a qualifying cause, settle the turn as interrupted, skip workflow completion, and store one session metadata record:
submission ID, execution ID, workflow step, resume count, and dispatch state (`waiting` or `sending`).
Store it before any later handler can advance the workflow or drain the queue.
Use the existing metadata compare-and-set operations, so SQLite and PostgreSQL share behavior and need no migration.

Clear the record when a user prompt is accepted, or on Stop, archive, deletion, reset, or a workflow step change.
A normally completed turn clears the record and its count.

## Resume

The orchestrator already subscribes to runtime storage observations.
An observation without write pressure or a failure starts one 60-second timer per pending session. Renewed pressure cancels it.
A missing or stale observation never counts as recovered.
When the timer fires, take the existing per-session guard and check again:

1. The record is still `waiting` and matches the session, step, and count limit.
2. The current observation is fresh and healthy, and the runtime is live and idle.
3. The stopped submission has a settled terminal, and no recovery block, question, or permission is open.

If a user message is queued, clear the record and drain that queue.
Otherwise change the record to `sending`, increment its count, queue one server-owned message, and drain through the normal prompt path.
The queue entry uses an identity derived from the submission ID, so a duplicate trigger cannot add another message.

The fixed English message is:

> You were stopped because disk space ran low. Space is available again. Check the state of any command that was running, then continue.

Tool outcomes can be unknown after the stop. The agent inspects them; Kandev never repeats them.

## Failure and restart

If the terminal could not be saved, the existing recovery block remains and no automatic resume occurs.
A definite refusal before dispatch returns the record to `waiting`. An uncertain dispatch stays `sending` and requires manual recovery.
When the three-resume limit is reached, keep the record at the limit and write one idempotent chat status that explains how to continue manually. If a settled low-disk terminal cannot save its continuation record, write the same manual-recovery guidance with an unavailable status.
If a settled low-disk terminal leaves the session waiting without an automatic continuation, publish the existing turn-failure notification after releasing the session guard. Pending automatic continuations and queued user work do not produce that alert. See the [resumable turn notification design](resumable-turn-notifications.md).
At startup, load waiting records and evaluate them on the next observation from a restored runtime.
This feature does not launch a missing runtime or substitute backend-host capacity for an executor filesystem.
Shutdown cancels and joins all timers.

## Observability

Log the session, submission, reason, count, and result for each scheduled, sent, or refused resume.
Do not log message content or add identifiers as metric labels.
