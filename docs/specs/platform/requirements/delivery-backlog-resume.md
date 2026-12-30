---
status: draft
system: platform
created: 2026-12-29
owners:
  - kandev
---

# Resuming sessions with retained delivery events

## Overview

Platform owns the shared recovery path between agentctl and the backend.
A user returning to a long conversation should be able to resume even if
the backend has saved the messages but agentctl still holds copies.
This covers the overlap between [delivery](durable-agent-delivery.md)
and [restart reconciliation](durable-restart-reconciliation.md).

## Terminology

A **backlog** consists of retained events that agentctl has yet to confirm
as acknowledged. Some or all may already be visible in the conversation.

## Requirements

### REQ-PLATFORM-BACKLOG-RESUME-001: Progress with retained output

**Intent:** A backlog must not prevent the checks needed to release it or
restore the original conversation.

#### Acceptance criteria

- **AC-PLATFORM-BACKLOG-RESUME-001.1:** For a compatible peer, increasing retained output alone shall add no payload reads to acknowledgment and startup replay cursor checks. An unreadable or empty status response shall never establish a legacy peer or authorize release. Full recovery shall still report active, uncertain and completed scheduled work, including evidence available only in retained output.
- **AC-PLATFORM-BACKLOG-RESUME-001.2:** When a temporary acknowledgment failure clears, a quiet session shall converge to the highest safely releasable cursor without another prompt. A timed-out release shall preserve previously committed progress and retry from verified state. Replacement, failed persistence or conflicting ownership shall never release unverified output.
- **AC-PLATFORM-BACKLOG-RESUME-001.3:** When the original conversation is resumable and delivery evidence agrees, reloading the native session after a process restart shall restore that conversation even if stream preflight takes longer than the connection allowance but fits the applicable recovery deadlines. Each message shall appear once. Pending instructions shall remain unsent until authorized and the next user message shall be accepted once.
- **AC-PLATFORM-BACKLOG-RESUME-001.4:** When startup preflight or connection exceeds its deadline and no automatic attempt remains, desktop and phone shall show one actionable startup timeout after reload. Cancellation shall remain distinct. Late completion shall neither admit work nor displace a retry. Successful retry shall restore sending and retain history.
- **AC-PLATFORM-BACKLOG-RESUME-001.5:** When a retained operation read is cancelled or expires, it shall stop before processing the next event, report cancellation or expiry without partial success and release its hold on shutdown.
- **AC-PLATFORM-BACKLOG-RESUME-001.6:** When all retained starts are covered by current operation records below the tracking limit, a compatible standalone helper shall supply complete scheduled evidence for a large backlog within the default two-second discovery read. Recovery and open work shall agree with reconstruction after restart, rollover, abandonment and mixed-version writes. Uncertain coverage shall preserve the existing evidence checks.
- **AC-PLATFORM-BACKLOG-RESUME-001.7:** While acknowledgment remains pending without verified progress for five minutes, operators shall receive one error per continuous stall on the owning worker. Progress shall rearm the alert. Repeated retries and new arrivals alone shall not rearm it.

### REQ-PLATFORM-BACKLOG-RESUME-002: Automatic retry of slow startups

**Intent:** Someone opening a saved conversation can wait briefly for a busy
runtime to recover or cancel without risking a duplicate agent or message.
The [Agents cancellation and recovery rules](../../agents/requirements/session-recovery-failures.md)
apply to every attempt.

#### Acceptance criteria

- **AC-PLATFORM-BACKLOG-RESUME-002.1:** An eligible task open or explicit Resume shall allow at most three attempts including the first within three minutes total. Retry only a typed startup deadline, SQLite busy or locked result, agentctl transport timeout or verified pending shutdown. Authentication, missing history, unsupported resume, ownership conflict, unreadable journal and unknown failures shall surface immediately.
- **AC-PLATFORM-BACKLOG-RESUME-002.2:** Desktop and phone shall show one status row inside the composer. The first attempt shall show “Resuming session” without row actions. Backoff and retries shall show progress, the upcoming or active try number and Cancel. Intermediate failures shall produce no failure surface, failed state or failure notification. Success shall remove the row. Permanent failure or exhaustion shall show one persisted actionable cause across reload.
- **AC-PLATFORM-BACKLOG-RESUME-002.3:** Views shall share one active round per session. A deliberate reopen after transient exhaustion may start a new round. Reload, reconnect, focus and backend restart shall neither start a round nor replenish attempts. A backend restart shall leave interrupted recovery available for the next authorized open or Resume.
- **AC-PLATFORM-BACKLOG-RESUME-002.4:** Every attempt shall recheck admission, archive, capacity, Office, automation and runtime ownership constraints. Automatic opening shall respect prevent-auto-start. Only the original native conversation may load. No attempt shall submit a prompt, create a conversation or launch with an unresolved previous owner.
- **AC-PLATFORM-BACKLOG-RESUME-002.5:** Cancel, Stop, archive, a new manual Resume or a superseding attempt shall invalidate the old round including pending timers and late callbacks. Cancellation shall leave history and queued work intact and provide a visible bounded outcome.
- **AC-PLATFORM-BACKLOG-RESUME-002.6:** Throughout interactive resume the draft shall remain visible, editable and intact. Recovery shall preserve focus in the editor and prevent every submission path until ready. Only a new user send action may submit the draft.
- **AC-PLATFORM-BACKLOG-RESUME-002.7:** A failed or cancelled restore shall offer Resume when permitted and explain its actual outcome. Only retained native identity permits reassurance about conversation safety. Sign-in requirements shall appear immediately. Existing specialized recovery actions, restrictions and explanations shall remain available. Technical details shall expand on request.
- **AC-PLATFORM-BACKLOG-RESUME-002.8:** Both layouts shall offer localized, politely announced status and keyboard-accessible actions. Phone controls shall have at least 44 px touch targets, inline Cancel and a separate primary action row beside the menu without horizontal scrolling.

## Out of scope

No takeover from a confirmed live owner, automatic fresh conversation, change to
[missing history handling](pruned-delivery-recovery.md), provider selection,
changes to [surviving process discovery](../../executors/requirements/agent-survival-across-restart.md) deadlines, a new timeout setting or manual journal repair.

## References

[System design](../system-design/delivery-backlog-resume.md) and
[implementation plan](../../../plans/delivery-backlog-resume/plan.md).
