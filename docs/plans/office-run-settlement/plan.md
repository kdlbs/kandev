---
created: 2026-10-20
status: done
requirements:
  - REQ-OFFICE-RUN-SETTLE-001
  - REQ-OFFICE-RUN-SETTLE-002
  - REQ-OFFICE-RUN-SETTLE-003
system_design:
  - ../../specs/office/system-design/run-settlement-integrity.md
legacy_specs: []
---

# Implementation Plan: Office Run Settlement Integrity

## Overview

The original implementation settles parked per-launch sessions, resolves
inherited workspaces for parents run only by Office, surfaces unsafe workspace
reuse, and adds an opt-in guard for session failure verdicts. This follow-up
binds and fences run/session identity across delayed lifecycle events, keeps
inconclusive workspace errors retryable, and clarifies Office ownership of the
built-in Routine workflow.

## Root cause

- Run settlement depended on the Office `IDLE` teardown (`AgentStopped`) or a
  process exit (`AgentCompleted`). A user-owned Routine-workflow task is not an
  Office task, so its session follows the per-launch model and parks at
  `WAITING_FOR_INPUT` with the process alive. The same-workspace, system-owned
  built-in Routine workflow is Office-owned and keeps the teardown path.
- Inheritance read only the parent's primary session. Office sessions are never
  primary, so a parent run only by Office looked unresolvable. In addition,
  broad unsafe-reuse classification could permanently fail runs after
  inconclusive database reads or ownership races.
- `handleAgentFailed` made the run terminal and dispatched `on_agent_error`
  without waiting for the orchestrator's session verdict, while dynamic routing
  launched a successor in the same session.

## Scope

### In scope

- `REQ-OFFICE-RUN-SETTLE-001`: settle per-launch runs at a clean park and
  Office runs after their completing turn confirms runtime settlement. Keep
  successor ownership and completed business results intact.
- `REQ-OFFICE-RUN-SETTLE-002`: inheritance fallbacks and immediate escalation of
  unsafe workspace reuse.
- `REQ-OFFICE-RUN-SETTLE-003`: the default-off session verdict guard.

### Out of scope

- Changing the existing Office task classification, primary promotion of
  Office sessions, dynamic routing's failover decision, and restart persistence
  of deferred failures.

## Technical approach

- Bind each prepared task session to its claimed run before the first prompt on
  direct launches, routed launches, and ceiling replay. Match parks by the
  bound task session.
- Resolve failed stop events with their retained causing-run identity. Require
  an exact session match when a legacy event has no run identity.
- Compare a state event's committed timestamp with the deferred failure event
  timestamp. Ignore older `STARTING` events.
- Mark confirmed permanent workspace refusals explicitly. Propagate read errors
  and inconclusive ownership results without the permanent marker so the run
  keeps bounded retry backoff.

## Work orders

- [Task 01: Settle parked launched sessions](task-01-parked-session-settlement.md)
- [Task 02: Resolve primaryless inherited workspaces](task-02-primaryless-inheritance.md)
- [Task 03: Agent-error session verdict guard](task-03-agent-error-session-verdict.md)
- [Task 04: Preserve lifecycle run ownership](task-04-lifecycle-run-ownership.md)
- [Task 05: Retry inconclusive workspace refusals](task-05-workspace-refusal-retry.md)

All five work orders are complete.

## Risks

- Early settlement of an Office session can race delayed teardown
  and configure a process still owned by the previous turn. Office now waits
  for completion confirmation while non-Office per-launch park behavior remains.
  Failed stop is not success; immutable turn timing fences later claims.
- A pending inheritance (live parent, no environment yet) keeps the retry
  backoff and escalates only after `MaxRetryCount`, as before; its first
  deferral is now recorded on the run and in activity.
- A prepared-session binding error stops the launch before its first prompt.
  The run then follows the existing bounded retry or permanent-refusal policy.

## Verification

Targeted regression checks passed for the Office service, orchestrator,
run repository, and backend launch-context adapter. See Tasks 04 and 05 for
the exact test names.
