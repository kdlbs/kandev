---
status: active
system: platform
created: 2026-07-21
updated: 2026-09-04
owners:
  - kandev
---
# Background Work Liveness Requirements

## Overview

ACP providers do not yet expose a consistent, accountable lifecycle for subagents and other background work. Kandev can account for recognized work, but that best-effort signal is not reliable enough to decide whether a `RUNNING` agent can safely receive another prompt by default. Prompt admission and operator-visible busy state therefore always use the durable coarse session lifecycle; adapter attestation informs accounting only.

## Requirements

### REQ-PLATFORM-BACKGROUND-WORK-LIVENESS-001: Background Work Liveness

**Intent:** ACP providers do not yet expose a consistent, accountable lifecycle for subagents and other background work. Kandev can account for recognized work, but that best-effort signal is not reliable enough to decide whether a `RUNNING` agent can safely receive another prompt by default. Prompt admission and operator-visible busy state therefore always use the durable coarse session lifecycle; adapter attestation informs accounting only.

#### Acceptance criteria

- **AC-PLATFORM-BACKGROUND-WORK-LIVENESS-001.1:** Every `RUNNING` session is busy, rejects direct prompt admission, and routes composer input through the queued-message path by default.
- **AC-PLATFORM-BACKGROUND-WORK-LIVENESS-001.2:** Every `RUNNING` session is shown as generating. Background-work accounting does not select a separate operator-visible activity tier by default.
- **AC-PLATFORM-BACKGROUND-WORK-LIVENESS-001.3:** A settled session follows its coarse state and does not remain visually busy solely because detached work is still registered.
- **AC-PLATFORM-BACKGROUND-WORK-LIVENESS-001.4:** Session status surfaces do not infer that an agent needs an answer from the coarse `WAITING_FOR_INPUT` state alone. A clarification question or permission indicator requires the corresponding pending input record; an idle session that is merely ready for another prompt does not show either indicator.
- **AC-PLATFORM-BACKGROUND-WORK-LIVENESS-001.5:** The runtime retains one registration per recognized live subagent and derives `active_subagent_count` from those registrations. Background shells and Monitor watches may remain internally tracked but do not contribute to the subagent count.
- **AC-PLATFORM-BACKGROUND-WORK-LIVENESS-001.6:** Adapter attestation is accounting evidence only and never grants prompt admission or selects an operator-visible activity tier.
- **AC-PLATFORM-BACKGROUND-WORK-LIVENESS-001.7:** Every `RUNNING` session, including Claude sessions after foreground yield or a prompt-queueing advertisement, rejects direct concurrent prompt admission and queues input in submission order.
- **AC-PLATFORM-BACKGROUND-WORK-LIVENESS-001.8:** Non-Claude and Claude providers share the same coarse admission and activity rule; adapter differences affect only recognized workload accounting and inspection.
- **AC-PLATFORM-BACKGROUND-WORK-LIVENESS-001.9:** After a backend restart or reconnect, opening or refreshing a settled session removes any pre-restart background-work status retained by the client. A live activity event received after a refresh starts remains authoritative over the older refresh snapshot.

## Migrated source detail

## Why

ACP providers do not yet expose a consistent, accountable lifecycle for
subagents and other background work. Kandev can account for recognized work,
but that best-effort signal is not reliable enough to decide whether a
`RUNNING` agent can safely receive another prompt by default. Prompt admission
and operator-visible busy state therefore use the durable coarse session
lifecycle unless a deployment deliberately enables the Claude-only experiment.

## What

- Every `RUNNING` session is busy, rejects direct prompt admission, and routes
  composer input through the queued-message path by default.
- Every `RUNNING` session is shown as generating. Background-work accounting
  does not select a separate operator-visible activity tier by default.
- A settled session follows its coarse state and does not remain visually busy
  solely because detached work is still registered. It may remain visually
  busy only when a positive out-of-band liveness sample supports it — never on
  registration alone (see `disambiguate-waiting`'s parked-on-background-work
  projection).
- Session status surfaces do not infer that an agent needs an answer from the
  coarse `WAITING_FOR_INPUT` state alone. A clarification question or permission
  indicator requires the corresponding pending input record; an idle session
  that is merely ready for another prompt does not show either indicator.
- The runtime retains one registration per recognized live subagent and derives
  `active_subagent_count` from those registrations. Background shells and
  Monitor watches may remain internally tracked but do not contribute to the
  subagent count.
- Adapter attestation is accounting evidence only and never grants prompt
  admission or selects an operator-visible activity tier.
- Every `RUNNING` session, including Claude sessions after foreground yield or
  a prompt-queueing advertisement, rejects direct concurrent prompt admission
  and queues input in submission order.
- Non-Claude and Claude providers share the same coarse admission and activity
  rule; adapter differences affect only recognized workload accounting and
  inspection.
- After a backend restart or reconnect, a settled session cannot retain a
  background-work status from the previous backend process. A newer live
  activity event still wins over an older session-list response.
- Terminal execution teardown retires every tool-ownership and background-work
  entry owned by that execution. It releases the whole session activity record
  when no successor execution or in-flight prompt/dispatch token still owns it.

## API surface

- A `RUNNING` session record, boot payload, activity notification, or state
  notification exposes `foreground_activity=generating`. A settled session
  omits it.
- Settled session records omit `foreground_activity`; task records aggregate
  only coarse running activity.
- `session.activity_changed` carries `task_id`, `session_id`,
  `foreground_activity`, and `active_subagent_count`. Its activity is
  `generating` while the session is running; count-only changes may publish
  without an activity-tier change.
- Session records, boot payloads, activity/state notifications, task records,
  and `task.updated` expose `active_subagent_count` as an integer. It is zero
  when no adapter-attested subagent is live.

## State machine

| Coarse state | Prompt admission | Operator activity |
| --- | --- | --- |
| `RUNNING` | Queue/reject in submission order | generating |
| `WAITING_FOR_INPUT`, `COMPLETED`, or `IDLE` | Accept | omitted |
| `STARTING`, `CREATED`, `FAILED`, or `CANCELLED` | Reject as not promptable | omitted |

The background-work tracker may still transition internally between foreground
ownership and recognized background liveness. Those transitions do not change
the table above.

## Failure modes

- Missing, delayed, duplicated, or provider-specific background lifecycle
  frames cannot make a `RUNNING` session promptable.
- Adapter attestation affects accounting and inspection only; missing provider
  identity fails closed to no recognized background work.
- A normalized tool-card shape cannot attest to workload liveness or
  promptability.
- Codex child thread/session identity and Claude task notifications may be used
  for presentation or accounting, but neither changes the coarse admission
  rule.
- Count drift is prevented by deriving `active_subagent_count` from the live
  registration map rather than maintaining an independent counter.
- Execution completion, stop, failure, cancellation, crash cleanup, forced
  cleanup, and session removal retire activity owned by that execution.

## Persistence guarantees

Background-work accounting is in memory and authoritative only while the owning
agent execution remains connected. A restart does not reconstruct detached work
or active subagent counts. Durable coarse session state remains the source of
truth for prompt admission and operator-visible activity.

## Scenarios

- **GIVEN** a `RUNNING` session's tracker reports foreground-idle with
  recognized background work or a queueing advertisement, **WHEN** the operator
  submits a prompt, **THEN** Kandev queues it in submission order.
- **GIVEN** the same session is rendered or freshly reloaded, **WHEN** its
  activity is serialized, **THEN** it is shown as generating rather than
  background-running.
- **GIVEN** a settled session retains detached work, **WHEN** the operator
  submits a prompt, **THEN** the settled session remains promptable while the
  detached work stays inspectable.
- **GIVEN** two adapter-attested subagents and one background shell are live,
  **WHEN** activity is serialized, **THEN** `active_subagent_count` is two while
  the session's operator activity still follows its coarse state.
- **GIVEN** the session leaves `RUNNING`, **WHEN** its DTO or task aggregate is
  serialized, **THEN** foreground activity is omitted even if detached work
  remains registered.
- **GIVEN** a session is `WAITING_FOR_INPUT` with no pending clarification or
  permission, **WHEN** the user opens the task add-panel menu, **THEN** the
  session row shows neither the clarification-question icon nor the
  permission-question icon.
- **GIVEN** an input-capable session has a pending clarification or permission,
  **WHEN** the user opens the task add-panel menu, **THEN** its session row shows
  the corresponding question or shield-question indicator.
- **GIVEN** an execution terminates with orphaned tool ownership and background
  work, **WHEN** teardown runs, **THEN** its owned accounting state is released.
- **GIVEN** the client retained `background` for a session before the backend
  restarted, **WHEN** the resumed session is settled and its authoritative
  session record omits `foreground_activity`, **THEN** opening or refreshing
  the task clears the stale background-work status.
- **GIVEN** a session-list request is in flight, **WHEN** a newer activity event
  reaches the client before the response is applied, **THEN** the response does
  not overwrite that newer activity projection.

## Out of scope

- Delivering input into a turn that is still generating. Running input queues
  in submission order; the withdrawn historical steering contract is recorded
  in [mid-turn-steering](mid-turn-steering.md).
- Reconstructing detached-work liveness after restart.
- Rendering active subagent counts or individual subagent details in the UI.
- Renaming the generic `WAITING_FOR_INPUT` lifecycle state or redesigning status
  labels and icons outside the task add-panel menu.

## Decision record

[ADR-2026-07-28 — Restore Coarse Running Prompt Admission](../../../decisions/2026-07-28-coarse-running-busy-signal.md)
supersedes the operator policy in
[ADR 0049 — Fine-grained foreground-idle busy signal](../../../decisions/0049-fine-grained-foreground-idle-busy-signal.md).

## System design

[Background Work Liveness System Design](../system-design/background-work-liveness.md)

## Implementation plan

[Coarse running busy signal fix plan](../../../plans/coarse-running-busy-signal/plan.md)

[Settled session activity reconciliation fix plan](../../../plans/settled-session-activity-reconciliation/plan.md)
