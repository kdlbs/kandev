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
  waits for input before the guard is released. Failed settlement retries
  under the guard, and a working sibling keeps the task in progress.
- A legacy no-match and an unknown outcome keep the guard.
- The startup recovery summary counts a recorded resource absence on its own, not as unknown.
- No change to the helper, explicit stops, other runtimes, or records without a receipt.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6110.json",
    "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_directory_loss_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_disposition.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_disposition_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_lifecycle.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_recovery_outcomes_test.go",
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/pending_remote_startup_reconciliation_test.go",
    "apps/backend/internal/orchestrator/remote_recovery_absence.go",
    "docs/public/executors.md"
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
      "check": "TestSSHRecoveryReportsAbsentController, TestRemoteRecoverySettlesReceiptVerifiedSSHAbsence, TestDeferredSSHRecoveryHandsOverInterruptedSession, TestSettleAbsentRemoteOwnerUnblocksInterruptedSession, TestSettleAbsentRemoteOwnerRetriesBeforeMakingSessionPromptable, TestSettleAbsentRemoteOwnerKeepsTaskInProgressWithWorkingSibling, TestRecoverySummaryCountsRecordedResourceAbsence and TestRemoteRecoveryAbsenceRequiresSupportedSuccessfulEvidence.",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
cd apps/backend
go test -trimpath -count=1 -run 'TestSSHRecovery|TestRemoteRecovery|TestDeferredSSHRecovery|TestRecoverySummary' ./internal/agent/runtime/lifecycle
go test -trimpath -count=1 -run 'TestSettleAbsentRemoteOwner' ./internal/orchestrator
go test -trimpath -count=1 -run 'Test(SettleAbsentRemoteOwner|StartupReconciliation|DeferredSSHRecovery|RemoteRecoveryAbsence|SSHRecoveryReportsAbsentController|RecoverySummaryCountsRecordedResourceAbsence)' ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp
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
  },
  {
    "id": "verified-absence",
    "attempt": 3,
    "revision": "25a5866a3 + working tree",
    "digest": "d4b65f3ccb179445e537b788712fb54e7a6f2ba41e0cc6e660f175a4fe014523",
    "proof_kind": "simulated",
    "observed": "Without the counter the new summary test failed for SSH and remote Docker: the absence was reported as not_retracked_unknown. With it, 795 of the 820 selected lifecycle tests pass and 25 skip. The tests ran from one compiled binary in five parallel parts. The orchestrator tests were not rerun because their code did not change. No real host was rebooted.",
    "commands": [
      "go test -c -vet=off -trimpath ./internal/agent/runtime/lifecycle, then the binary with -test.count=1 on every test matching 'TestSSH|TestRemote|TestDeferred|Test.*Recover|TestPending|TestExplicitStop|TestStop|Test.*Absen|TestManagerStart'",
      "go vet ./internal/agent/runtime/lifecycle"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/ssh-restart-recovery-absence/summary-count.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ssh-restart-recovery-absence/summary-count.log": "b246f9c49735debdb0bd693d871ca012c1959c83cfd7fecb009eae48ce6a4b30"
    },
    "verdict": "pass",
    "resolution": "Counted the recorded resource absence separately in the startup recovery summary."
  },
  {
    "id": "verified-absence",
    "attempt": 4,
    "revision": "a5d517ff29 + maintainer fixup working tree",
    "digest": "f1b88f6e68584db8ed9b9da50d440a3d43784b12290a71c4217660aac976d167",
    "proof_kind": "simulated",
    "observed": "Before the fix, failed turn abandonment left a promptable session with an open turn, and an active sibling did not prevent the task moving to review. After the fix, failures leave recovery pending, a retry completes settlement, and a working sibling keeps the task in progress. The lifecycle, orchestrator, and bootstrap selectors passed; race-enabled lifecycle and orchestrator selectors passed. No real host was rebooted.",
    "commands": [
      "go test -trimpath -count=1 -run '^TestSettleAbsentRemoteOwner' ./internal/orchestrator (expected failure before fixup)",
      "go test -trimpath -count=1 -run 'Test(SettleAbsentRemoteOwner|StartupReconciliation|DeferredSSHRecovery|RemoteRecoveryAbsence|SSHRecoveryReportsAbsentController|RecoverySummaryCountsRecordedResourceAbsence)' ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp",
      "go test -race -trimpath -count=1 -run 'Test(SettleAbsentRemoteOwner|StartupReconciliation|DeferredSSHRecovery|RemoteRecoveryAbsence|SSHRecoveryReportsAbsentController|RecoverySummaryCountsRecordedResourceAbsence)' ./internal/agent/runtime/lifecycle ./internal/orchestrator",
      "From the repository root, node scripts/validate-public-docs.mjs and node scripts/release/pr-changelog.mjs validate 6110 3e59dca7cdd31fa50141f6134e7d07cbaf3c4fd2 HEAD (passed)"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/pr-6110-maintainer/recovery-race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/pr-6110-maintainer/recovery-race.log": "3d8f010a92f05c0a55bfc6ed4d42a357eebe1f9bf8776509bf5d240045194e83"
    },
    "verdict": "pass",
    "resolution": "Close the interrupted turn before committing the waiting state, propagate failures to the guarded recovery attempt, and use the normal sibling-aware task reconciliation."
  }
]
```
