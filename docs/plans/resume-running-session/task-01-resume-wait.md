---
id: "01-resume-wait"
specification_version: 1
title: "Recognize a live turn during resume"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001
acceptance_criteria:
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.12
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.13
system_design:
  - ../../specs/agents/system-design/agent-resume-runtime-recovery.md
---

# Task 01: Recognize a live turn during resume

## Summary

Keep active work intact when resume observes it before idle. Distinguish
completion of startup from permission to submit another prompt.

## In scope

- First reproduce the duplicate timeout independently. Adapt the existing
  already-running fixture to seed a live RUNNING execution directly so a
  failed first launch cannot mask the duplicate path. Use a short launch
  budget spanning several polls, restored in cleanup without parallel tests.
- Select the plain wait when continuation is nil. Apply it after fresh launch,
  existing execution binding and prompt-dead replacement. Keep the native
  conversation guard, attempt validation, reservation consumption, route
  activation and state propagation. Avoid logging a busy agent as idle.
- In the plain wait, poll under the bounded launch context. Accept RUNNING
  only with positive current-session liveness. For WAITING_FOR_INPUT check
  prompt readiness immediately and keep checking session state during the
  shorter prompt budget. Recheck before classifying persistent idle failure.
  Keep bounded reads and probes, cancellation, passthrough reconciliation,
  terminal errors, ErrAgentNotReadyForPrompt and markSessionRuntimeWaitExpiry
  on the actual expired context. Reuse existing state handling where possible.

## Out of scope

No shared prompt admission change, new retries, storage, restart reconciliation,
UI or provider behavior. Restart and queue persistence use unchanged owners.
The service tests cover the common backend path used by recovery clients.

## Acceptance

1. Fresh and duplicate resumes return the same live execution and observed
   running state without waiting for completion or publishing failure.
2. Missing liveness, terminal outcomes and cancellation cannot produce busy
   success. Genuine idle prompt failure retains existing recovery.
3. A continuation cannot dispatch during another turn.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/event_handlers_test.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming_test.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_test.go",
    "apps/backend/internal/orchestrator/task_operations_test.go",
    "apps/backend/internal/orchestrator/task_operations_wait_test.go",
    "apps/backend/internal/orchestrator/turn_lifecycle_test.go",
    "apps/backend/internal/orchestrator/session_launch.go",
    "apps/backend/internal/orchestrator/resume_attempt.go",
    "apps/backend/internal/orchestrator/passthrough_resume_readiness.go",
    "apps/backend/internal/orchestrator/executor/executor_state.go",
    "apps/backend/internal/orchestrator/runtime_wait_error.go",
    "apps/backend/internal/orchestrator/resume_started_wait.go",
    "apps/backend/internal/orchestrator/resume_started_wait_test.go",
    "apps/backend/internal/orchestrator/task_operations_resume_test.go",
    "apps/backend/internal/orchestrator/task_operations_resume_cancellation_test.go",
    "apps/backend/internal/orchestrator/passthrough_resume_readiness_test.go",
    "apps/backend/internal/orchestrator/manual_recovery_turn_settlement_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go"
  ],
  "scenarios": [
    {
      "id": "duplicate",
      "owner": "01-resume-wait",
      "ac": ["AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.12"],
      "risk": "high", "cadence": "early",
      "setup": "Seed an in-progress task and live busy execution with no prompt readiness.",
      "action": "Call ResumeTaskSessionWithOptions again while keeping the turn busy beyond the budget.",
      "expected": "Return RUNNING with the existing ID. Reload task and session as still active. Observe no stop, launch, prompt, failure event or retry.",
      "check": "Orchestrator integration TestRepeatedResumeOfAWorkingSessionSucceeds",
      "surfaces": []
    },
    {
      "id": "queued-turn",
      "owner": "01-resume-wait",
      "ac": ["AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.12"],
      "setup": "Use synchronous startup and a controlled manager that starts one queued turn before the first poll or after the first idle probe.",
      "action": "Resume through the executor and hold the turn open.",
      "expected": "Resume returns RUNNING. Reload the same active turn and execution with one launch and no reap or duplicate dispatch.",
      "check": "Orchestrator integration TestResumeTaskSessionSucceedsWhileQueuedTurnIsRunning",
      "surfaces": []
    },
    {
      "id": "guards",
      "owner": "01-resume-wait",
      "ac": ["AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.13"],
      "setup": "Control liveness, terminal state, cancellation and idle readiness independently.",
      "action": "Resume stale RUNNING and terminal sessions through the wait helper. Exercise a busy continuation and existing idle, replacement and cancellation paths.",
      "expected": "Stale state expires with a marked wait error, terminal states fail promptly and cancellation wins. No busy continuation runs. Idle readiness succeeds and only persistent idle unavailability permits the existing reap and retry.",
      "check": "TestResumeStartedGuards, TestResumeWithContinuationStillWaitsForAnIdleAgent and adjacent service tests in Verification",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the duplicate case first and retain its baseline error. Then run the
combined selection on the completed change. Record test output, readbacks,
event and call counts by scenario. The main risk is reporting success on a
stale execution or killing a turn that began during the idle check.

```bash
(cd apps/backend && go test -trimpath -count=1 -run '^TestRepeatedResumeOfAWorkingSessionSucceeds$' ./internal/orchestrator)
(cd apps/backend && go test -trimpath -count=1 -v -run '^Test(RepeatedResumeOfAWorkingSessionSucceeds|ResumeTaskSessionSucceedsWhileQueuedTurnIsRunning|ResumeStartedGuards|ResumeWithContinuationStillWaitsForAnIdleAgent|ResumeTaskSession_(WaitsForPromptReady|ReapsPromptDeadExecutionAndRelaunches|AlreadyRunningReadyWaitSurvivesCancelledCallerContext|CancelDuringReadyWaitReturnsTypedCancellation|PredecessorTurnSettlesBeforeBootReadyStartsQueuedTurn)|WaitForSessionReadyAdoptsIdleTerminalWithoutCompletion|ReconcilePassthroughResumeReadyPreservesPromptOwnership)$' ./internal/orchestrator)
git diff --check
```

## Files likely touched

- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/resume_started_wait.go`
- `apps/backend/internal/orchestrator/resume_started_wait_test.go`

## Dependencies

None.

## Risks

Lifecycle startup grace alone cannot establish a running turn. Require the
persisted RUNNING state and preserve the existing execution ownership fences.

## Parallelism

Sequential.

## Inputs

Use the linked design's Resume preparation lifecycle and the existing
already-running and predecessor-turn fixtures listed above.

## Results

```json
[
  {
    "id": "duplicate",
    "attempt": 1,
    "revision": "5292bb9219da4b7b86107cfe478bbc5736319ca3 + workspace changes",
    "digest": "a86f78ac3efe500bcd4665eaa6cbf0f0cde3c3f41023455faa1bdd30906a2cd0",
    "observed": "The focused test first failed on the original code with a launch deadline. On the changed checkout it returned exec-old RUNNING. Persisted session and task stayed active with no failed transition, relaunch, stop or prompt.",
    "evidence": [
      "~/.cache/kdev-control/runs/resume6116/red.txt",
      "~/.cache/kdev-control/runs/resume6116/duplicate.txt",
      "~/.cache/kdev-control/runs/resume6116/final.txt",
      "~/.cache/kdev-control/runs/resume6116/race.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/resume6116/red.txt": "449e977f282229128c196c69de8fb311a0b211ab301cc5b1adbc3d521abe5e85",
      "~/.cache/kdev-control/runs/resume6116/duplicate.txt": "0c65ec08e297a60c272efef61c7b893a4601e043783d033b9ed0e3d611dd96e9",
      "~/.cache/kdev-control/runs/resume6116/final.txt": "6d1a0d2a07c9ec9d80393e7ee53c2e8f3f7fd9b9342db28ddc2519afe41f60f5",
      "~/.cache/kdev-control/runs/resume6116/race.txt": "60250c4b00489736ab99dd954531200cd79859ed4bf8016f24cafb9797a7a2b7"
    },
    "verdict": "pass"
  },
  {
    "id": "queued-turn",
    "attempt": 1,
    "revision": "5292bb9219da4b7b86107cfe478bbc5736319ca3 + workspace changes",
    "digest": "a86f78ac3efe500bcd4665eaa6cbf0f0cde3c3f41023455faa1bdd30906a2cd0",
    "observed": "Both synchronous boot and first idle probe orderings returned exec-new RUNNING with one launch, the same open turn, zero stops and zero extra prompts.",
    "evidence": [
      "~/.cache/kdev-control/runs/resume6116/final.txt",
      "~/.cache/kdev-control/runs/resume6116/race.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/resume6116/final.txt": "6d1a0d2a07c9ec9d80393e7ee53c2e8f3f7fd9b9342db28ddc2519afe41f60f5",
      "~/.cache/kdev-control/runs/resume6116/race.txt": "60250c4b00489736ab99dd954531200cd79859ed4bf8016f24cafb9797a7a2b7"
    },
    "verdict": "pass"
  },
  {
    "id": "guards",
    "attempt": 1,
    "revision": "5292bb9219da4b7b86107cfe478bbc5736319ca3 + workspace changes",
    "digest": "a86f78ac3efe500bcd4665eaa6cbf0f0cde3c3f41023455faa1bdd30906a2cd0",
    "observed": "Stale running and idle waits retained typed expiry. Terminal rows failed and the busy continuation never ran. Cancellation, passthrough reconciliation, replacement and prompt readiness checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/resume6116/final.txt",
      "~/.cache/kdev-control/runs/resume6116/race.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/resume6116/final.txt": "6d1a0d2a07c9ec9d80393e7ee53c2e8f3f7fd9b9342db28ddc2519afe41f60f5",
      "~/.cache/kdev-control/runs/resume6116/race.txt": "60250c4b00489736ab99dd954531200cd79859ed4bf8016f24cafb9797a7a2b7"
    },
    "verdict": "pass"
  }
]
```
