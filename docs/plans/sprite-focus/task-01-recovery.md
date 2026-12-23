---
id: "01-recovery"
specification_version: 1
title: "Recover the original Sprite on authorized focus"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-SPRITE-FOCUS-001
system_design:
  - ../../specs/platform/system-design/sprite-focus.md
acceptance_criteria:
  - AC-PLATFORM-SPRITE-FOCUS-001.2
  - AC-PLATFORM-SPRITE-FOCUS-001.3
  - AC-PLATFORM-SPRITE-FOCUS-001.4
  - AC-PLATFORM-SPRITE-FOCUS-001.5
  - AC-PLATFORM-SPRITE-FOCUS-001.6
---

# Task 01: Recover the original Sprite on authorized focus

## Summary

Bind provider lookup, private wake and session verification to promptless foreground recovery. Preserve explicit recovery gates.

## In scope

Verify managed recovery under competing reads, reversible rollback and sibling checkpoint consistency.

Bind provider lookup, private wake and session verification to promptless foreground recovery. Preserve explicit recovery gates.

## Out of scope

Rendered controls and localization.

## Acceptance

- One private wake and original attachment, intact edits and untracked file, one output, zero prompt sends
- One shared wake for concurrent eligible requests, no stale owner and zero wakes for excluded requests
- Managed recovery preserves prior state on recoverable failure and rejects unverified attachment or incomplete sibling checkpoints.



## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_backend.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_network.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_lifecycle.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery_test.go",
    "apps/backend/internal/orchestrator/session_launch.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/idle_session_focus_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_execution.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_controller.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_journal.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_resume_guard.go",
    "apps/backend/internal/agent/runtime/lifecycle/cleanup_execution_coalescing_test.go",
    "apps/backend/internal/orchestrator/executor/executor_resume.go",
    "apps/backend/internal/orchestrator/executor/executor_resume_test.go",
    "apps/backend/internal/orchestrator/silent_restart_recovery_inputs.go",
    "apps/backend/internal/orchestrator/silent_restart_recovery_boundaries_test.go",
    "apps/backend/internal/task/repository/sqlite/silent_restore.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_resume_guard_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_remote_status.go",
    "apps/backend/internal/agent/runtime/lifecycle/recovery_launch_coalescing.go",
    "apps/backend/internal/agent/runtime/lifecycle/recovery_launch_coalescing_test.go",
    "apps/backend/internal/orchestrator/idle_session_focus.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_remote_status_test.go",
    "apps/backend/internal/orchestrator/ceiling_seam4.go",
    "apps/backend/internal/orchestrator/ceiling_seam4_test.go",
    "apps/backend/internal/orchestrator/ceiling_session_keyed_reservation.go",
    "apps/backend/internal/orchestrator/task_operations_resume_test.go"
  ],
  "scenarios": [
    {
      "id": "recover",
      "ac": [
        "AC-PLATFORM-SPRITE-FOCUS-001.2"
      ],
      "owner": "01-recovery",
      "setup": "Both backend fixtures, warm and cold, retained session and pending output",
      "action": "Focus after rebuilding manager and breaking transport",
      "expected": "One private wake and original attachment, intact edits and untracked file, one output, zero prompt sends",
      "check": "TestSpriteFocusRecovery",
      "surfaces": []
    },
    {
      "id": "guards",
      "ac": [
        "AC-PLATFORM-SPRITE-FOCUS-001.3"
      ],
      "owner": "01-recovery",
      "setup": "Two tabs and sibling sessions on one Sprite",
      "action": "Race focus, stop, switch and stale completion. Repeat with passive polling, healthy agent and workflow hold",
      "expected": "One shared wake for concurrent eligible requests, no stale owner and zero wakes for excluded requests",
      "check": "TestSpriteFocusGuards",
      "surfaces": []
    },
    {
      "id": "uncertain",
      "ac": [
        "AC-PLATFORM-SPRITE-FOCUS-001.4"
      ],
      "owner": "01-recovery",
      "setup": "Unknown, denied, missing, mismatched and timed out fixtures",
      "action": "Focus and retry",
      "expected": "Bounded safe outcome, no replacement or unverified attachment",
      "check": "TestSpriteFocusRecovery",
      "surfaces": []
    },
    {
      "id": "managed-race",
      "ac": [
        "AC-PLATFORM-SPRITE-FOCUS-001.5"
      ],
      "owner": "01-recovery",
      "setup": "Both generations with absent controller, stale execution and retained idle native history",
      "action": "Race focus with Git, files and restore in both orders. Repeat with denied, active, stopped and stale owners",
      "expected": "One authorized recovery and no prompt. Recoverable errors preserve task state. Unsafe owners remain untouched. Genuine fatal errors still fail",
      "check": "TestSpriteFocusManagedRace and TestSpriteFocusRollback",
      "surfaces": []
    },
    {
      "id": "sibling-source",
      "ac": [
        "AC-PLATFORM-SPRITE-FOCUS-001.6"
      ],
      "owner": "01-recovery",
      "setup": "SQLite sibling sessions with missing stream, missing submission and conflicting generations",
      "action": "Run two recovery passes, restart, correct the source and retry",
      "expected": "No invalid write or retry loop, sibling unaffected, one valid restoration after correction",
      "check": "TestSpriteFocusSiblingSource",
      "surfaces": []
    }
  ]
}
```

## Verification

Record each scenario with backend generation, sanitized wake and attachment counts and session identity. Capture Go assertions and the race ordering. No visual changes.

```bash
(cd apps/backend && go test -trimpath -run '^(TestSpriteFocus|TestRemoteContinuitySprites|TestGetTaskSessionStatus|TestGetRemoteStatusBySessionID|TestFocusTaskSession|TestAdmitOrDeferSeam4)' ./internal/agent/runtime/lifecycle ./internal/orchestrator)
```

## Files likely touched

- apps/backend/internal/agent/runtime/lifecycle/executor_sprites_backend.go
- apps/backend/internal/agent/runtime/lifecycle/executor_sprites_network.go
- apps/backend/internal/agent/runtime/lifecycle/executor_sprites_lifecycle.go
- apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery.go
- apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery_test.go
- apps/backend/internal/orchestrator/session_launch.go
- apps/backend/internal/orchestrator/task_operations.go
- apps/backend/internal/orchestrator/idle_session_focus_test.go
- apps/backend/internal/agent/runtime/lifecycle/manager_execution.go
- apps/backend/internal/agent/runtime/lifecycle/executor_sprites_controller.go
- apps/backend/internal/agent/runtime/lifecycle/executor_sprites_journal.go
- apps/backend/internal/agent/runtime/lifecycle/executor_sprites_resume_guard.go
- apps/backend/internal/agent/runtime/lifecycle/cleanup_execution_coalescing_test.go
- apps/backend/internal/orchestrator/executor/executor_resume.go
- apps/backend/internal/orchestrator/executor/executor_resume_test.go
- apps/backend/internal/orchestrator/silent_restart_recovery_inputs.go
- apps/backend/internal/orchestrator/silent_restart_recovery_boundaries_test.go
- apps/backend/internal/task/repository/sqlite/silent_restore.go
- apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go
- apps/backend/internal/agent/runtime/lifecycle/executor_sprites_resume_guard_test.go
- apps/backend/internal/agent/runtime/lifecycle/manager_remote_status.go
- apps/backend/internal/agent/runtime/lifecycle/recovery_launch_coalescing.go
- apps/backend/internal/agent/runtime/lifecycle/recovery_launch_coalescing_test.go
- apps/backend/internal/orchestrator/idle_session_focus.go

## Dependencies

None

## Risks

A stale completion can take ownership after stop. Delay the provider response across cancellation.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/platform/requirements/sprite-focus.md) and [design](../../specs/platform/system-design/sprite-focus.md). Extend existing recovery and session status tests.

## Results

```json
[
  {
    "id": "recover",
    "attempt": 1,
    "revision": "954139563b74133f5317547a4ab5dbd3195f6dff with local changes",
    "digest": "c4d2ab86f801fbe8bd8f3da186bd472deace984fbbdeebdf0666ece51a574bb7",
    "observed": "Versioned HTTP fixtures returned warm, cold and running for sprites_1 and sprites_2. The retained controller fixture rebuilt the manager, recovered the original execution, projected sequences 1, 2 and 3 once and preserved dirty files, untracked files and journal bytes. The private v2 relay and saved attachment tests passed separately.",
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/sfgreen2.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/sfgreen2.log": "dd051010a28b7eeb5d545df7755898883e9f22c72c9310ffbe8816c6eb984eae"
    },
    "verdict": "pass"
  },
  {
    "id": "guards",
    "attempt": 1,
    "revision": "954139563b74133f5317547a4ab5dbd3195f6dff with local changes",
    "digest": "c4d2ab86f801fbe8bd8f3da186bd472deace984fbbdeebdf0666ece51a574bb7",
    "observed": "Concurrent sibling controller checks shared a single start. Passive access stopped before private connection for warm, cold, unknown, missing and denied states. Focus eligibility rejected stopped, parked, foreign, incomplete and terminal owners. Workflow and manual stop checks passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/sfgreen2.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/sfgreen2.log": "dd051010a28b7eeb5d545df7755898883e9f22c72c9310ffbe8816c6eb984eae"
    },
    "verdict": "pass"
  },
  {
    "id": "uncertain",
    "attempt": 1,
    "revision": "954139563b74133f5317547a4ab5dbd3195f6dff with local changes",
    "digest": "c4d2ab86f801fbe8bd8f3da186bd472deace984fbbdeebdf0666ece51a574bb7",
    "observed": "Bad binding, wrong name, failed provider status, cancelled health checks, unreadable journals and lost acknowledgements all failed closed in lifecycle and focus tests. Missing retained workspaces require an explicit fresh start.",
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/sfgreen2.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/sfgreen2.log": "dd051010a28b7eeb5d545df7755898883e9f22c72c9310ffbe8816c6eb984eae"
    },
    "verdict": "pass"
  },
  {
    "id": "managed-race",
    "attempt": 1,
    "revision": "954139563b74133f5317547a4ab5dbd3195f6dff with local changes",
    "digest": "c4d2ab86f801fbe8bd8f3da186bd472deace984fbbdeebdf0666ece51a574bb7",
    "observed": "Before the change the reader error escaped. The serialized launch now reaches its own runtime admission after a failed reader. Separate managed-controller and owner checks verified one managed start, no unverified owner reclaim, and preservation of prior state for retryable failures.",
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/sfgreen2.log",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/sfred2.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/sfgreen2.log": "dd051010a28b7eeb5d545df7755898883e9f22c72c9310ffbe8816c6eb984eae",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/sfred2.log": "0ecb0678ac4d2cd2e93a5cb1915cd30d6e809b97978019847eb468f5f9b94dc5"
    },
    "verdict": "pass"
  },
  {
    "id": "sibling-source",
    "attempt": 1,
    "revision": "954139563b74133f5317547a4ab5dbd3195f6dff with local changes",
    "digest": "c4d2ab86f801fbe8bd8f3da186bd472deace984fbbdeebdf0666ece51a574bb7",
    "observed": "The SQLite fixture reproduced an accepted empty submission. Source checks now reject missing stream or submission, a foreign session and a conflicting generation, then accept the complete checkpoint. Rescan, independent candidate progress, crash recovery and atomic commit were checked in separate SQLite and orchestrator tests.",
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/sfgreen2.log",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/sfred2.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/sfgreen2.log": "dd051010a28b7eeb5d545df7755898883e9f22c72c9310ffbe8816c6eb984eae",
      "/root/.cache/kdev-control/runs/sprite-focus-6c96954a/sfred2.log": "0ecb0678ac4d2cd2e93a5cb1915cd30d6e809b97978019847eb468f5f9b94dc5"
    },
    "verdict": "pass"
  }
]
```
