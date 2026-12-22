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
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_disposition_test.go"
  ],
  "scenarios": [
    {
      "id": "verified-absence",
      "owner": "01-settle-verified-absence",
      "ac": ["AC-EXECUTORS-SSH-EXECUTOR-001.9", "AC-EXECUTORS-SSH-EXECUTOR-001.23"],
      "verification_kind": "simulated",
      "setup": "A persisted resumable SSH owner whose reconcile helper reports the recorded launch absent.",
      "action": "Start the manager after a backend restart.",
      "expected": "The launch guard is released and the row is stopped with its resume token. A legacy no-match stays guarded.",
      "check": "TestSSHRecoveryReportsAbsentController, TestRemoteRecoverySettlesReceiptVerifiedSSHAbsence and TestRemoteRecoveryAbsenceRequiresSupportedSuccessfulEvidence.",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
cd apps/backend
go test -trimpath -count=1 -run 'TestSSHRecovery|TestRemoteRecovery' ./internal/agent/runtime/lifecycle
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
  }
]
```
