---
created: 2026-12-26
status: implemented
requirements:
  - REQ-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001
system_design:
  - ../../specs/agents/system-design/agent-resume-runtime-recovery.md
legacy_specs: []
---
# Implementation plan for fresh start after reset

## Overview

[Issue #6252](https://github.com/kdlbs/kandev/issues/6252) reports an attempted
restore after explicit fresh start, followed by a stuck recovery. Agents owns
native conversation selection and recovery state. The [active requirement](../../specs/agents/requirements/agent-resume-runtime-recovery.md)
already covers intentional discard and rollback. One order tests both outcomes
at the same launch boundary.

## Scope

### In scope

Skip every native token source during fresh start and return a failed process
start to the waiting session's recovery caller.

### Out of scope

Keep the existing readiness timeout for retiring a locked execution. Leave
Office scheduling, passthrough policy, reset setting validation and UI unchanged.
In-place correction needs separate evidence that the provider has settled,
which setting failed and which values are safe to display. The reset fence
in `execution_context_reset.go` protects against uncertain provider effects.

## Technical approach

Read-only trace under `apps/backend/internal/orchestrator/` at `d6a48f3b1afa`:

1. In `session_launch.go`, `applySessionRecoveryAction` clears the running
   token via `event_handlers_agent.go`. Start with a waiting session, no
   running row and `acp.session_id=old`.
2. In `executor/executor_resume.go`, `applyRunningRecordToResumeRequest`
   sees an eligible state and false `ForceContextContinuation`. It copies
   `old` into `ACPSessionID`, matching the reporter's fallback log. Gate both
   branches by the action. This avoids destructive edits to route metadata.
3. Fresh start normally launches asynchronously. The executor observes the
   startup result directly only on selected paths. State polling in
   `resume_started_wait.go` cannot see the error while the row stays
   `STARTING`. The report does not identify which async projection failed.
   Reuse synchronous start and fenced rollback for waiting fresh starts.
   In `task_operations.go`, return the error directly after the executor
   handles startup. The generic launch failure path can otherwise replace
   the restored waiting state with failure. `executor/fresh_start.go`
   keeps authentication and route callbacks scoped to the owning attempt.

| Provider and transport | Identity | Expected behavior | Proof |
| --- | --- | --- | --- |
| Claude Code and other ACP launches | Running, route or metadata token | Fresh start sends no old ID | Request matrix |
| Same ACP path | No token or committed generation | First launch stays fresh | Service capture |
| Ordinary Resume | Eligible native token | Existing precedence and retry survive | Paired controls |
| Non-ACP | No ACP identity | Existing adapter behavior | No new restore capability claimed |

## Tests

AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.2 uses
`executor/executor_fresh_start_test.go`, `TestApplyRunningRecordToResumeRequest_FreshStart`.
AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.5 uses
`fresh_start_replacement_generation_test.go`, `TestRecoverSessionFreshStartAfterReset`.

## E2E tests

Exercise recovery through the service, real test repository and fake provider
in the latter test. Capture the launch, returned error and reloaded state.
This is a nonvisual backend fix. The existing controls and WS payload stay
unchanged. No browser layout or provider account is required.

## Work orders

- [x] [Task 01 – Isolate fresh start and settle launch errors](task-01-recover.md)

## Verification results

Both focused Go commands in Task 01 passed, including ordinary resume,
replacement persistence, startup rollback, cancellation and supersession.
The changed Go files passed formatting and the diff check passed. The focused suites passed again after covering shutdown interruption.

## Risks

A blanket early return could lose workspace routing or send a task description.
Bypassing async startup can skip cleanup or authentication handling. Require
the existing auth retry and generation tests alongside the new cases.
