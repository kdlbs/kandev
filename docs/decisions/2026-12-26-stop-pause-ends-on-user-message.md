# ADR-2026-12-26-stop-pause-ends-on-user-message: End a Stop pause on the next user message

**Status:** accepted
**Date:** 2026-12-26
**Area:** backend, protocol
**Amends:** [Keep Queue Auto-run Server Owned](2026-08-16-server-owned-queue-auto-run.md), specifically how long the Auto-run OFF state written by explicit Cancel lasts.

## Context

Explicit Cancel (Stop) turns Auto-run OFF when messages are pending. The state
then lasted until the user found the switch in the collapsed queue panel.
Users stopped a turn, typed a new instruction, and continued working while
messages from other tasks stayed queued for hours.

One boolean cannot tell this side effect apart from a deliberate choice made
with the switch.

## Decision

Record durably, beside `auto_run`, the identity of the Stop that caused the OFF
state. The next accepted message from the user ends the pause that existed when
Kandev received the message. It does not end a pause chosen with the switch or
one made by a newer Stop. Messages from agents, workflows, and automations do not
end either pause, and neither does a restart.

## Consequences

- Stop still parks the backlog. A direct user message runs before that backlog.
  A user message that must queue keeps FIFO order and runs after it.
- A user who wants the backlog held after that message must turn Auto-run OFF.
- Queue insertion and the end of the pause commit together, so accepted queued
  work is not stranded by a crash.
- Queues paused before the upgrade have no recorded cause. They stay OFF until
  the user resumes them, which avoids overriding a deliberate choice.
- Every write to `auto_run` must also define the recorded cause.

## Alternatives Considered

1. **Resume on any accepted prompt, as the wakeup hold does.** Rejected because
   another agent could then restart a backlog that the user had stopped.
2. **Store the cause in the wakeup hold.** Rejected because the hold is session
   metadata with different release rules. The queue transaction could not
   update it atomically with `auto_run`.
3. **Stop pausing the queue on Stop.** Rejected because the next queued message
   would start immediately after the user asked the agent to stop.
4. **Let every parent message interrupt its child.** Rejected because many are
   informational. Explicit `delivery_mode="interrupt"` already covers urgent work.
5. **Store the cause as a boolean.** Rejected because a delayed resume could not
   tell the Stop it answers from a newer one.
6. **Move a queued user message ahead of the backlog.** Rejected because it breaks
   the queue's FIFO contract. Send Now already provides that choice.
