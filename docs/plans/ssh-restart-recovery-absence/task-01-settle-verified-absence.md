---
id: "01-settle-verified-absence"
specification_version: 1
title: "Settle receipt-verified SSH absence"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SSH-EXECUTOR-001
acceptance_criteria:
  - AC-EXECUTORS-SSH-EXECUTOR-001.9
  - AC-EXECUTORS-SSH-EXECUTOR-001.23
system_design:
  - ../../specs/executors/system-design/ssh-agentctl-reconciliation.md
---

# Task 01: Settle receipt-verified SSH absence

## Scope and acceptance

- Startup recovery releases the session guard and marks the runtime row stopped
  when the receipt proves the controller absent. The resume token survives.
- A session that was mid-turn stops being busy: its open turn is abandoned and it
  waits for input before the guard is released.
- A legacy no-match and an unknown outcome keep the guard.
- No change to the helper, explicit stops, other runtimes, or records without a receipt.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_directory_loss_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_disposition.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_disposition_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager.go",
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/pending_remote_startup_reconciliation_test.go"
  ],
  "scenarios": [
    {
      "id": "verified-absence",
      "owner": "01-settle-verified-absence",
      "ac": ["AC-EXECUTORS-SSH-EXECUTOR-001.9", "AC-EXECUTORS-SSH-EXECUTOR-001.23"],
      "verification_kind": "simulated",
      "setup": "A persisted resumable SSH owner whose reconcile helper reports the recorded launch absent.",
      "action": "Start the manager after a backend restart.",
      "expected": "The launch guard is released and the row is stopped with its resume token. A session that was mid-turn accepts prompts again. A legacy no-match stays guarded.",
      "check": "TestSSHRecoveryReportsAbsentController, TestRemoteRecoverySettlesReceiptVerifiedSSHAbsence, TestDeferredSSHRecoveryHandsOverInterruptedSession, TestSettleAbsentRemoteOwnerUnblocksInterruptedSession and TestRemoteRecoveryAbsenceRequiresSupportedSuccessfulEvidence.",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
cd apps/backend
go test -trimpath -count=1 -run 'TestSSHRecovery|TestRemoteRecovery|TestDeferredSSHRecovery' ./internal/agent/runtime/lifecycle
go test -trimpath -count=1 -run 'TestSettleAbsentRemoteOwner' ./internal/orchestrator
```

## Results

```json
[
  {
    "id": "verified-absence",
    "attempt": 1,
    "revision": "3e59dca7c + working tree",
    "digest": "8b3a28332a1e20beb15e480fbc591be697112e5f6d9554b9c9ecef476c744d9a",
    "proof_kind": "simulated",
    "observed": "Both changed tests failed before the fix: recovery reported no_matching_instance and the session stayed guarded. With the fix, the SSH, remote and recovery tests of the lifecycle package pass, and go vet is clean. No real host was rebooted.",
    "commands": [
      "go test -trimpath -count=1 -run 'TestSSH|TestRemote|Test.*Recover|TestPending|TestExplicitStop|TestStop|Test.*Absen' ./internal/agent/runtime/lifecycle",
      "go vet ./internal/agent/runtime/lifecycle"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ssh-restart-recovery-absence/lifecycle-tests.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ssh-restart-recovery-absence/lifecycle-tests.log": "a81149f168d237e4e4dcaa37fe77cb320e43706852866258fa27328bf881ba24"
    },
    "verdict": "pass"
  },
  {
    "id": "verified-absence",
    "attempt": 2,
    "revision": "4ff5a9c3b + working tree",
    "digest": "282f264eb2eae1852b60add754d4be72169fa9a7201567ab66c84c6c4703ca29",
    "proof_kind": "simulated",
    "observed": "Without the hand-over the interrupted session still refused prompts as busy, kept its open turn and left the task in progress. With it, both new tests and the related lifecycle and orchestrator tests pass. No real host was rebooted.",
    "commands": [
      "go test -trimpath -count=1 -run 'TestSSH|TestRemote|TestDeferred|Test.*Recover|TestPending|TestExplicitStop|TestStop|Test.*Absen' ./internal/agent/runtime/lifecycle",
      "go test -trimpath -count=1 -run 'Test.*(Startup|Reconcil|Remote|Retracked|Settle|Interrupt|Restart)' ./internal/orchestrator",
      "go build ./..."
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ssh-restart-recovery-absence/interrupted-turn.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ssh-restart-recovery-absence/interrupted-turn.log": "da2e1eb6551e2339a3bcab7749edd968aad006c6969931b66041e3fd3360f047"
    },
    "verdict": "pass",
    "resolution": "Added the settlement of an interrupted turn once the remote owner is proven absent."
  }
]
```
