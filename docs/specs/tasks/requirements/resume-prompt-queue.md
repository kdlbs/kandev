---
status: active
system: tasks
created: 2026-09-09
updated: 2026-12-26
owners:
  - kandev
---

# Resume Prompt Queue Requirements

## Overview

Users can submit a prompt while an agent resumes. Kandev stores the prompt
and runs it after the session becomes ready.

The task system owns this contract because it owns session identity, prompt
admission, and deferred dispatch. The shared composer exposes this behavior.

## Requirements

### REQ-TASKS-RESUME-PROMPT-QUEUE-001: Submit during resume

**Intent:** Users can finish their next instruction without waiting for resume.

#### Acceptance criteria

- **AC-TASKS-RESUME-PROMPT-QUEUE-001.1:** During resume, a session that can
  accept queued prompts shall enable Send and the configured submission shortcut
  for valid composer content.
- **AC-TASKS-RESUME-PROMPT-QUEUE-001.2:** After successful admission, the
  composer shall clear the submitted draft and show the accepted prompt through
  the existing queue presentation.
- **AC-TASKS-RESUME-PROMPT-QUEUE-001.3:** Before readiness, the accepted prompt
  shall remain pending. After readiness, Auto-run ON shall dispatch eligible
  queued work without another user action.
- **AC-TASKS-RESUME-PROMPT-QUEUE-001.4:** A readiness transition concurrent
  with admission shall neither strand the prompt nor dispatch it twice.
- **AC-TASKS-RESUME-PROMPT-QUEUE-001.5:** Auto-run OFF shall keep accepted
  prompts pending. Submission shall preserve queue order, merge policy, and
  existing clarification, cancellation, and workflow admission barriers.
- **AC-TASKS-RESUME-PROMPT-QUEUE-001.6:** If admission fails or cannot start,
  the composer shall preserve its draft and attachments. It shall show the
  existing applicable error or disabled state.
- **AC-TASKS-RESUME-PROMPT-QUEUE-001.7:** If resume fails after admission,
  Kandev shall preserve accepted prompts and show recovery feedback. A later
  successful resume shall retry eligible work under existing queue policy.
- **AC-TASKS-RESUME-PROMPT-QUEUE-001.8:** Accepted prompts shall retain their
  session identity and payload across navigation and reload. Switching sessions
  shall not redirect an in-flight submission.
- **AC-TASKS-RESUME-PROMPT-QUEUE-001.9:** Task chat and Quick Chat shall expose
  the same behavior on desktop and mobile. Mobile Send shall remain reachable
  by touch above the existing safe-area inset.
- **AC-TASKS-RESUME-PROMPT-QUEUE-001.10:** When a submitted message triggers a
  workflow transition during resume, that transition shall not end startup or
  cause a resume failure. Accepted input shall wait for readiness and retain
  existing queue policy. The transition and prompt delivery shall each occur once.
- **AC-TASKS-RESUME-PROMPT-QUEUE-001.11:** Concurrent cancellation, terminal
  settlement, or a genuine resume failure shall retain its outcome. A
  message-triggered transition shall not revive the session, clear its error,
  or dispatch input before the applicable recovery and admission barriers permit it.

### REQ-TASKS-RESUME-PROMPT-QUEUE-002: Expired runtime waits keep queued work

**Intent:** A queued prompt is not lost because a bounded wait for its session's
runtime ran out.

#### Acceptance criteria

- **AC-TASKS-RESUME-PROMPT-QUEUE-002.1:** When dispatch of a reserved queued
  entry fails because a bounded wait for its session's runtime or readiness
  expired, Kandev shall return the entry to the head of its session queue with
  its identity, payload, and order unchanged.
- **AC-TASKS-RESUME-PROMPT-QUEUE-002.2:** The returned entry shall be eligible
  on the next existing delivery trigger. Kandev shall not add a timer, retry
  loop, or new resume attempt for it.
- **AC-TASKS-RESUME-PROMPT-QUEUE-002.3:** A dispatch failure that is not a
  wait expiry or another existing retryable case shall keep its current
  disposition, so a permanent error cannot block the head of the queue.

### REQ-TASKS-RESUME-PROMPT-QUEUE-003: A restart starts no agent

**Intent:** Restarting Kandev never starts agent work on its own. Queued work
stays safe until a user returns to the task.

#### Acceptance criteria

- **AC-TASKS-RESUME-PROMPT-QUEUE-003.1:** After a backend restart, pending queued
  messages shall not start or resume any agent, regardless of Auto-run.
- **AC-TASKS-RESUME-PROMPT-QUEUE-003.2:** Across the restart, those messages shall
  stay pending with their identity, payload, order, and Auto-run setting unchanged.
- **AC-TASKS-RESUME-PROMPT-QUEUE-003.3:** When a user opens the task and the
  session resumes and becomes ready, Auto-run ON shall deliver eligible queued
  work under existing queue policy, and each message shall be delivered once.

### REQ-TASKS-RESUME-PROMPT-QUEUE-004: A cancelled resume keeps queued work

**Intent:** Stopping or restarting Kandev while a queued prompt waits for its
session to resume never drops the prompt. The entry returns to its session
queue as soon as the cancelled resume is observed, or, when shutdown wins the
race, is retained and returned to the queue when explicit session recovery
completes.

#### Acceptance criteria

- **AC-TASKS-RESUME-PROMPT-QUEUE-004.1:** When dispatch of a reserved queued
  entry fails because the resume attempt it waited on was cancelled, and no
  part of the prompt reached the agent, Kandev shall return the entry to its
  session queue with its identity, payload, and order unchanged and settle its
  dispatch claim. A reservation for an exact session incarnation shall restore
  onto that incarnation. While the backend is shutting down, if Stop reaches
  the reserved-prompt callback teardown before the restore runs, the restore is
  refused and the dispatch claim is retained; the existing startup
  reconciliation then parks the session for explicit recovery and returns the
  same entry to its queue when that recovery completes. The entry is not lost.
- **AC-TASKS-RESUME-PROMPT-QUEUE-004.2:** The returned entry shall wait for the
  next delivery trigger under the existing queue policy. The idle-session queue
  drain of REQ-TASKS-IDLE-QUEUE-DRAIN-001 is one such trigger: a restored entry
  is offered like any other queued entry when its session is promptable and
  Auto-run is on. Kandev shall not add a timer, retry loop, or resume attempt
  specific to a cancelled resume, and a cancelled resume after a delivery
  attempt shall keep its current disposition.
- **AC-TASKS-RESUME-PROMPT-QUEUE-004.3:** A dispatch failure that matches no
  retained or retryable case shall be logged as dropped, not as lost.

### REQ-TASKS-RESUME-PROMPT-QUEUE-005: Recover a queued prompt delivered during startup

A user returning after a backend restart shall be able to continue a session
whose queued message was verifiably delivered, without repeating that work.

#### Acceptance criteria

- **AC-TASKS-RESUME-PROMPT-QUEUE-005.1:** When a queued message starts or
  resumes an agent, its completed delivery shall settle the same reservation.
  Restarting before or after cleanup, including a second restart, shall
  leave one delivered turn, no duplicate queue entry and no recovery block
  for that delivery. Startup alone shall start no agent.
- **AC-TASKS-RESUME-PROMPT-QUEUE-005.2:** When delivery cannot be confirmed
  for that exact attempt, Kandev shall retain the unresolved message and
  require explicit recovery before replay. Identical content, timing or a
  completion in another session generation shall never establish delivery.
  Explicit resume shall make the retained entry available once under the
  existing queue policy.
- **AC-TASKS-RESUME-PROMPT-QUEUE-005.3:** On desktop and phone, a user
  opening the affected task shall see that delivery of a queued message is
  uncertain, why automatic retry stopped and how to continue. The warning
  shall disappear after resolution and stay absent on reload. Other failure
  reasons shall retain their existing explanations and actions.

### REQ-TASKS-RESUME-PROMPT-QUEUE-006: Queued messages during a deferred session switch

**Intent:** A workflow move and the end of a turn must agree on who receives pending work.

**User story:** As a task owner, I want a queued follow-up to reach the next
step once, even when I request the move while the previous agent is busy.

#### Acceptance criteria

- **AC-TASKS-RESUME-PROMPT-QUEUE-006.1:** When a deferred move switches
  conversations, Kandev shall prevent automatic dispatch of pending messages
  to the outgoing session from settlement through transfer. With Auto-run
  enabled and a ready destination, each eligible message shall reach the
  destination once in queue order with its attachments. The deliberate stop
  shall leave no uncertain delivery warning or outstanding claim for that work.
- **AC-TASKS-RESUME-PROMPT-QUEUE-006.2:** When a dispatch has already started,
  Kandev shall preserve its delivery identity and prevent a second delivery.
  Verified completion shall settle once. An unknown outcome shall remain
  recoverable against the original attempt across restart without automatic replay.
- **AC-TASKS-RESUME-PROMPT-QUEUE-006.3:** A failed switch shall retain pending
  work under one owner. A move retaining the same session shall allow normal
  draining. Auto-run off shall keep ordinary follow-ups pending. A late event
  from an earlier move shall not release a newer move's protection.

## Compatibility and exclusions

This behavior uses the existing startup queue capability. It also applies to
an existing session during initial startup when that session can accept queued
prompts. Environment preparation alone does not establish that capability.

There is no new scheduler, timer, queue type, resume action, or automatic retry
of a failed resume. Provider terminal input, fresh-session creation without
an existing identity, and changes to Auto-run policy are outside this scope.

Existing movement, failure, recovery, executor, upload, and empty-content gates
still apply. A prompt that dispatches immediately can appear directly in the
conversation without a lasting queue row.

## Related requirements

- [Composer readiness](../../ui/requirements/session-start-composer-readiness.md)
- [Queue automation](../../ui/requirements/message-queue-automation-controls.md)
- [Agent recovery](../../agents/requirements/agent-resume-runtime-recovery.md)
