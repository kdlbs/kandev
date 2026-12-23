---
created: 2026-12-22
status: complete
requirements:
  - REQ-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001
  - REQ-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-002
system_design:
  - ../../specs/agents/system-design/agent-resume-runtime-recovery.md
legacy_specs: []
---

# Implementation Plan: Resume attempt ownership during passive status and fallback

## Overview

An automatic workflow transition can reuse an existing session and start
resuming it while the browser is switching to that session. The browser's
passive session status check can still see the idle-suspended runtime and issue
a duplicate resume. That request can time out after the workflow-owned resume
has already made the session `RUNNING`; the browser then falls back to
`restore_workspace`, displays a false read-only notice, and leaves workspace
restoration pending.

Keep the authorized resume attempt visible to passive status readers and stop
the browser fallback when another owner has already made the session `RUNNING`.
The existing read-only fallback remains for genuine failures with no running
owner.

## Scope

### In scope

- Session status while a non-cancelled resume attempt owns startup.
- Late automatic-resume failure after the live session becomes `RUNNING`.
- Focused backend and frontend regression coverage.

### Out of scope

- Changing resume locking, provider identity, workflow routing, or workspace
  recovery semantics.
- Changing rendered recovery surfaces, copy, or layout.
- Adding timers, retry loops, or a new API field.

## Technical approach

`GetTaskSessionStatus` already prefers a live execution. Between that check and
the idle-suspension/resume-eligibility branches, inspect the existing
`resumeAttemptStore`. A non-cancelled current attempt reports
`needs_resume=false`, `is_idle_suspended=false`, and
`resume_reason=launch_in_progress`, while retaining resumability metadata and
leaving `is_agent_running=false`. The same active-attempt result gates
stale-`STARTING` healing before it can rewrite session or task state. After the
attempt settles, status falls through to the live execution or ordinary
eligibility logic.

`finishSilentResume` in the web resumption hook compares the pre-attempt session
state with the live session before starting `restore_workspace`. Only a session
that newly reaches `RUNNING` from a non-running baseline settles as running,
clears transient feedback and the resume-skipped marker, and skips restoration.
A persisted stale `RUNNING` row still falls back; a late attempt cannot
downgrade the authoritative state.

## Tests

- `TestGetTaskSessionStatusDoesNotRequestResumeDuringActiveAttempt` activates a
  resume attempt over an idle-suspended runtime, checks the status projection
  while active, then finishes the attempt and checks ordinary resume
  eligibility returns.
- `TestGetTaskSessionStatusDoesNotHealStartingDuringActiveAttempt` verifies an
  active attempt prevents stale `STARTING` healing from rewriting the session
  or task state, even past the startup grace period.
- `TestGetTaskSessionStatusCancelledAttemptAllowsResume` verifies a cancelled
  attempt no longer suppresses normal resume eligibility.
- `does not restore read-only workspace when another owner resumed the session`
  rejects the passive resume after the live session transitions to `RUNNING`
  and asserts no `restore_workspace`, read-only feedback, or skipped marker
  remains.
- `keeps read-only fallback when a stale RUNNING session fails to resume`
  verifies that a persisted `RUNNING` state without a live owner still restores
  the workspace in read-only mode.

## E2E tests

No new Playwright journey is added. This nonvisual fix changes existing
session-status and resumption hooks without altering a route, control, or
component tree. The backend status test and the frontend hook tests exercise
both race boundaries; the rendered recovery surfaces are unchanged.

## Work orders

- [x] [Task 01: Keep active resume ownership across status and fallback](task-01-resume-attempt-ownership.md)

## Verification results

- Backend status, healing, cancellation, and related eligibility tests pass.
- Frontend resumption and workspace-restoration tests pass (68 tests).
- Changed frontend lint and web typecheck pass.
- Specification lint and documentation validation pass.
- Work-order scenarios and evidence hashes are recorded in the task file.

## Risks

A cancelled attempt is excluded from the status guard, so ownership can hand
off to the next launch or recovery decision. The browser fallback requires a
non-running baseline and a newly `RUNNING` live session, not the optimistic
`STARTING` projection, so a persisted stale `RUNNING` or genuine failed resume
retains its read-only fallback.
