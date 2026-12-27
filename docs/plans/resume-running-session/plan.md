---
created: 2026-12-23
status: implemented
requirements:
  - REQ-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001
system_design:
  - ../../specs/agents/system-design/agent-resume-runtime-recovery.md
legacy_specs: []
---

# Resume a session during a live turn

## Overview

[Issue 6116](https://github.com/kdlbs/kandev/issues/6116) concerns how the
orchestrator recognizes a successful resume. One backend change covers both
entry paths under the [agent recovery requirement](../../specs/agents/requirements/agent-resume-runtime-recovery.md)
and [resume preparation design](../../specs/agents/system-design/agent-resume-runtime-recovery.md#resume-preparation-lifecycle).

## Scope

Cover fresh, reused and replacement executions after admission. Preserve
prompt submission, queue ordering, route activation and existing failure
handling. Exclude browser request deduplication, provider changes, new
timeouts and repair of historical failures. Publication is deferred to the
assigned PR step.

## Technical approach

Read-only trace at `5292bb9219` in
`apps/backend/internal/orchestrator/task_operations.go`:

1. Resume a live, busy session. On `ErrExecutionAlreadyRunning`,
   `recoverAlreadyRunningResume` binds it and calls `waitForResumedSessionReady`.
2. Each 500 ms poll in `waitForSessionReady` skips `RUNNING`. If the turn
   outlasts the launch budget, the deadline bypasses the prompt-unready
   fallback and reaches `handleSessionLaunchFailure` on the duplicate path.
   The report records a 50-minute gap from admission to failure.
3. A fresh launch uses the same wait. A queued turn can consume the idle
   interval before the first poll. Here the timeout returns a resume error
   through a different branch.

Select the wait once in `resumeTaskSessionWithContinuationAndReservation`.
Pass it through reuse and relaunch. Check current state and runtime together
for plain resume. Keep the existing strict wait for continuations. A single
precheck misses queue dispatch during polling. Relaxing the shared prompt
wait could admit concurrent prompts.

## Tests

In `apps/backend/internal/orchestrator/resume_started_wait_test.go`, cover
AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.13 with
`TestRepeatedResumeOfAWorkingSessionSucceeds` and
`TestResumeTaskSessionSucceedsWhileQueuedTurnIsRunning`, plus
`TestResumedSessionReloadsStateAfterLivenessProbe`. Cover
AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.14 with
`TestResumeStartedGuards`, `TestResumedIdlePromptReadinessKeepsItsOwnTimeout`
and `TestResumeWithContinuationStillWaitsForAnIdleAgent`.
Exercise the service through the executor to persisted state and failure
events. No rendered surface changes. The test controls boot ordering inside
the backend, independent of browser timing.

## Work orders

- [x] [Task 01: Recognize a live turn during resume](task-01-resume-wait.md)

## Verification results

The duplicate regression first failed with `context deadline exceeded`.
The PR's `Run golangci-lint` failure was reproduced as cognitive complexity 31
in `waitForResumedIdleAgent` against the limit of 30. Extracting timeout and
cancellation error selection lowered that complexity; targeted lint then
reported `0 issues.` All 16 focused orchestrator tests passed both normally and
with race detection after the refactor, including queued-turn orderings,
fresh-state reload, independent prompt timeout, and three active-startup status
tests.

```bash
bash scripts/lint-go-changed apps/backend/internal/orchestrator/resume_started_wait.go
(cd apps/backend && go test -trimpath -race -count=1 -run '^Test(RepeatedResumeOfAWorkingSessionSucceeds|ResumeTaskSessionSucceedsWhileQueuedTurnIsRunning|ResumeStartedGuards|ResumedIdlePromptReadinessKeepsItsOwnTimeout|ResumedSessionReloadsStateAfterLivenessProbe|ResumeWithContinuationStillWaitsForAnIdleAgent|ResumeTaskSession_(WaitsForPromptReady|ReapsPromptDeadExecutionAndRelaunches|AlreadyRunningReadyWaitSurvivesCancelledCallerContext|CancelDuringReadyWaitReturnsTypedCancellation|PredecessorTurnSettlesBeforeBootReadyStartsQueuedTurn)|WaitForSessionReadyAdoptsIdleTerminalWithoutCompletion|ReconcilePassthroughResumeReadyPreservesPromptOwnership|GetTaskSessionStatusDoesNotRequestResumeDuringActiveAttempt|GetTaskSessionStatusDoesNotHealStartingDuringActiveAttempt|GetTaskSessionStatusCancelledAttemptAllowsResume)$' ./internal/orchestrator)
```

Specification catalog validation, specification lint, formatting and
`git diff --check` passed. Verification used the orchestrator and SQLite
with controlled agent callbacks. No live provider or browser was required.

## Risks

A stale running row can hide a dead agent. An idle observation can also go
stale while checking prompt readiness, leading to an erroneous reap. Test
both orderings before relying on the result.
