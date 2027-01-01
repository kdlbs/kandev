---
id: "01-backend-delete"
specification_version: 1
title: "Stop and delete a session in any state"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-SESSION-SHUTDOWN-RECOVERY-001
acceptance_criteria:
  - AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.3
  - AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4
  - AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.7
  - AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.8
system_design:
  - ../../specs/tasks/system-design/session-shutdown-recovery.md
---

# Task 01: Stop and delete a session in any state

## Summary

Make session.delete cancel startup, gracefully stop a working agent and remove the session in one request.

## In scope

Deletion claim and drain, graceful stop under the claim, incarnation-only identity and handler errors.

## Out of scope

UI changes, Stop semantics and runtime cleanup policy.

## Acceptance

- One request deletes a running, starting, resuming or stopping session after confirmed shutdown, and no launch revives it.
- Unconfirmed shutdown keeps the session, releases the claim and permits a successful retry.
- A changed execution does not block deletion. A replaced incarnation does.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/session_shutdown.go",
    "apps/backend/internal/orchestrator/session_shutdown_delete.go",
    "apps/backend/internal/orchestrator/handlers/session_cleanup_failure_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_session_removed_stop_test.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/handlers/session_shutdown.go",
    "apps/backend/internal/orchestrator/session_delete_any_state_test.go",
    "apps/backend/internal/orchestrator/session_shutdown_delete_test.go",
    "apps/backend/internal/orchestrator/session_shutdown_recovery_test.go"
  ],
  "scenarios": [
    {
      "id": "delete-during-launch",
      "ac": ["AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.3", "AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.7"],
      "owner": "01-backend-delete",
      "risk": "high",
      "cadence": "early",
      "setup": "Resume held during agent startup, and separately a launch that ignores cancellation",
      "action": "Delete the session, then attempt another launch",
      "expected": "No deadlock. Startup unwinds, its execution stops, the row is removed once and the new launch is refused.",
      "check": "Go race test",
      "surfaces": []
    },
    {
      "id": "delete-running",
      "ac": ["AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.7"],
      "owner": "01-backend-delete",
      "setup": "Running session with a sibling, and separately a stop in progress",
      "action": "Delete the session",
      "expected": "One stop precedes removal and asks the agent to exit before the runtime is torn down. The sibling and workspace remain.",
      "check": "Go race test",
      "surfaces": []
    },
    {
      "id": "delete-unconfirmed",
      "ac": ["AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4"],
      "owner": "01-backend-delete",
      "setup": "Running session whose stop fails, and separately a drain that exceeds the budget",
      "action": "Delete, then retry after recovery",
      "expected": "First request reports unconfirmed and retains the session. Retry deletes it.",
      "check": "Go race test",
      "surfaces": []
    },
    {
      "id": "delete-identity",
      "ac": ["AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.8"],
      "owner": "01-backend-delete",
      "setup": "Request with an old execution ID, and separately an old incarnation",
      "action": "Delete the session",
      "expected": "Old execution succeeds. Old incarnation is refused as changed without stopping the agent.",
      "check": "Go race test",
      "surfaces": []
    }
  ]
}
```

## Verification

Run delete-during-launch before other work relies on the drain. The likeliest failure is a deadlock between deletion and resume admission, exposed by holding startup and bounding the test. Existing tests that expect busy or changed must be updated only where AC .7 or .8 changes the outcome.

```bash
(unset ${!KANDEV_FEATURES_@}; cd apps/backend && go test -trimpath -race ./internal/orchestrator -run 'TestSessionDeleteAnyState|TestSessionShutdown|TestQueuedDispatch' -count=1)
(unset ${!KANDEV_FEATURES_@}; cd apps/backend && go test -trimpath -race ./internal/orchestrator/handlers -run 'Session' -count=1)
(unset ${!KANDEV_FEATURES_@}; cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle -run 'StopAgent|SessionRemoved' -count=1)
```

## Files likely touched

- `apps/backend/internal/orchestrator/session_shutdown.go`
- `apps/backend/internal/orchestrator/session_shutdown_delete.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go`
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/handlers/session_shutdown.go`
- `apps/backend/internal/orchestrator/session_delete_any_state_test.go`

## Dependencies

None

## Risks

Startup failure callbacks can publish an error for a session being deleted. Assert that no notice or relaunch follows.

## Parallelism

sequential

## Inputs

[Deletion in any state](../../specs/tasks/system-design/session-shutdown-recovery.md#deletion-in-any-state-7-8), StopSessionAndWaitWithIdentity and TestSessionShutdownLaunchRace.

## Results

```json
[
  {
    "id": "delete-during-launch",
    "attempt": 1,
    "revision": "e2d84f654a+dirty",
    "digest": "70947da297b7acd7c47f91ee354e88cec762e22ec71d584977da41107fffe0bf",
    "observed": "Deletion cancelled a held resume and stopped a launch that ignored cancellation. The row was removed once and later launches were refused, without deadlock. The tests failed on the previous code.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/orchestrator-focused.log",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/full-suites.log",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/red-backend.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/orchestrator-focused.log": "25e9031ed86b43bcf7627fdd0ca114f15f28356f4e43443c461ec6f2ce7036db",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/full-suites.log": "0f38a8cc6fd0cee8041c4e210edfc22f7a7b79e9da0703df9dee1fa5ad894a62",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/red-backend.log": "7bf88d00b0e79ecc1877f7cea9059c8a0f51795a12bd34fae84df18b2066bd60"
    },
    "verdict": "pass"
  },
  {
    "id": "delete-running",
    "attempt": 1,
    "revision": "e2d84f654a+dirty",
    "digest": "70947da297b7acd7c47f91ee354e88cec762e22ec71d584977da41107fffe0bf",
    "observed": "Running and starting sessions were stopped once, then removed. A stop already in progress was awaited. The agent was asked to exit before the runtime teardown. A settling context reset still delays deletion.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/orchestrator-focused.log",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/full-suites.log",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/red-backend.log",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/lifecycle-focused.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/orchestrator-focused.log": "25e9031ed86b43bcf7627fdd0ca114f15f28356f4e43443c461ec6f2ce7036db",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/full-suites.log": "0f38a8cc6fd0cee8041c4e210edfc22f7a7b79e9da0703df9dee1fa5ad894a62",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/red-backend.log": "7bf88d00b0e79ecc1877f7cea9059c8a0f51795a12bd34fae84df18b2066bd60",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/lifecycle-focused.log": "3e91c2a27d9f9dc83405dd9da56084fc2845d734ac6c4756be8510d2dd9638dd"
    },
    "verdict": "pass"
  },
  {
    "id": "delete-unconfirmed",
    "attempt": 1,
    "revision": "e2d84f654a+dirty",
    "digest": "70947da297b7acd7c47f91ee354e88cec762e22ec71d584977da41107fffe0bf",
    "observed": "A failed stop and an exhausted budget both kept the session and reported it as unconfirmed. Retry deleted it.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/orchestrator-focused.log",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/full-suites.log",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/red-backend.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/orchestrator-focused.log": "25e9031ed86b43bcf7627fdd0ca114f15f28356f4e43443c461ec6f2ce7036db",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/full-suites.log": "0f38a8cc6fd0cee8041c4e210edfc22f7a7b79e9da0703df9dee1fa5ad894a62",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/red-backend.log": "7bf88d00b0e79ecc1877f7cea9059c8a0f51795a12bd34fae84df18b2066bd60"
    },
    "verdict": "pass"
  },
  {
    "id": "delete-identity",
    "attempt": 1,
    "revision": "e2d84f654a+dirty",
    "digest": "70947da297b7acd7c47f91ee354e88cec762e22ec71d584977da41107fffe0bf",
    "observed": "An old execution ID no longer blocks deletion. A replaced incarnation is refused as changed and nothing is stopped.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/orchestrator-focused.log",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/full-suites.log",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/red-backend.log",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/handlers.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/orchestrator-focused.log": "25e9031ed86b43bcf7627fdd0ca114f15f28356f4e43443c461ec6f2ce7036db",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/full-suites.log": "0f38a8cc6fd0cee8041c4e210edfc22f7a7b79e9da0703df9dee1fa5ad894a62",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/red-backend.log": "7bf88d00b0e79ecc1877f7cea9059c8a0f51795a12bd34fae84df18b2066bd60",
      "~/.cache/kdev-control/runs/session-delete-any-state-20261230/handlers.log": "0380c33cd5659ee3d9ab1d64736fafde43a0bf50f9b2be18d97b6523d93f214f"
    },
    "verdict": "pass"
  },
  {
    "id": "delete-during-launch",
    "attempt": 2,
    "revision": "d77a5c5e30",
    "digest": "f3f08a5969e5ac53343c7b055f6a95c8c65475ea0e59e500df58aa4a34d2d905",
    "observed": "After the rebase onto origin/main, the held resume and the launch that ignores cancellation both unwind under deletion. The row is removed once and later launches are refused, without deadlock.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/orch.log",
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/life.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/orch.log": "22f2ecc80c22f90ffae5b4fad8c771480cf2087bed2f7447dc6a916ae889bf8b",
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/life.log": "ec3eba9088c3410b5d30d8705d06e492be36f45c8b933b85449582a3c710bb99"
    },
    "verdict": "pass",
    "resolution": "Rechecked on the rebased commit after upstream changes to shared backend inputs changed the digest. Same assertions, fresh run."
  },
  {
    "id": "delete-running",
    "attempt": 2,
    "revision": "d77a5c5e30",
    "digest": "f3f08a5969e5ac53343c7b055f6a95c8c65475ea0e59e500df58aa4a34d2d905",
    "observed": "After the rebase, a running or starting session is stopped once and removed, the sibling remains, and the agent is asked to exit before runtime teardown.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/orch.log",
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/life.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/orch.log": "22f2ecc80c22f90ffae5b4fad8c771480cf2087bed2f7447dc6a916ae889bf8b",
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/life.log": "ec3eba9088c3410b5d30d8705d06e492be36f45c8b933b85449582a3c710bb99"
    },
    "verdict": "pass",
    "resolution": "Rechecked on the rebased commit after upstream changes to shared backend inputs changed the digest. Same assertions, fresh run."
  },
  {
    "id": "delete-unconfirmed",
    "attempt": 2,
    "revision": "d77a5c5e30",
    "digest": "f3f08a5969e5ac53343c7b055f6a95c8c65475ea0e59e500df58aa4a34d2d905",
    "observed": "After the rebase, an unconfirmed stop keeps the session and reports it unconfirmed; retry deletes it.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/orch.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/orch.log": "22f2ecc80c22f90ffae5b4fad8c771480cf2087bed2f7447dc6a916ae889bf8b"
    },
    "verdict": "pass",
    "resolution": "Rechecked on the rebased commit after upstream changes to shared backend inputs changed the digest. Same assertions, fresh run."
  },
  {
    "id": "delete-identity",
    "attempt": 2,
    "revision": "d77a5c5e30",
    "digest": "f3f08a5969e5ac53343c7b055f6a95c8c65475ea0e59e500df58aa4a34d2d905",
    "observed": "After the rebase, an old execution ID no longer blocks deletion, and a replaced incarnation is refused as changed.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/orch.log",
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/handlers.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/orch.log": "22f2ecc80c22f90ffae5b4fad8c771480cf2087bed2f7447dc6a916ae889bf8b",
      "~/.cache/kdev-control/runs/session-delete-any-state-rebased/handlers.log": "af520d4ca4758e6c5796c33d05081535ebfdc70fb7cf77b9a9ac417498aac285"
    },
    "verdict": "pass",
    "resolution": "Rechecked on the rebased commit after upstream changes to shared backend inputs changed the digest. Same assertions, fresh run."
  }
]
```
