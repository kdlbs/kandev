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
  - AC-EXECUTORS-SSH-EXECUTOR-001.24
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
- A legacy no-match, a surviving child and an unknown outcome keep the guard.
  A deferred probe must prove absence for the original launch receipt.
- The startup recovery summary counts a recorded resource absence on its own, not as unknown.
- No change to the helper, explicit stops, other runtimes, or records without a receipt.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6110.json",
    "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_launch_receipt.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_directory_loss_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_disposition.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_disposition_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_ssh_absence_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_lifecycle.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_recovery_outcomes_test.go",
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/pending_remote_startup_reconciliation_test.go",
    "apps/backend/internal/orchestrator/repo_double_test.go",
    "apps/backend/internal/orchestrator/remote_recovery_absence.go",
    "apps/web/e2e/tests/chat/auto-scroll-toggle.spec.ts",
    "apps/web/e2e/tests/integrations/watcher-auto-start-flow.ts",
    "apps/web/e2e/tests/kubernetes/kubernetes-failure-recovery.spec.ts",
    "docs/public/executors.md"
  ],
  "scenarios": [
    {
      "id": "verified-absence",
      "owner": "01-settle-verified-absence",
      "ac": ["AC-EXECUTORS-SSH-EXECUTOR-001.9", "AC-EXECUTORS-SSH-EXECUTOR-001.23", "AC-EXECUTORS-SSH-EXECUTOR-001.24"],
      "verification_kind": "simulated",
      "setup": "A persisted resumable SSH owner whose reconcile helper reports the recorded launch absent.",
      "action": "Start the manager after a backend restart.",
      "expected": "The launch guard is released and the row is stopped with its resume token. A session that was mid-turn accepts prompts again. A legacy no-match stays guarded.",
      "check": "TestSSHRecoveryReportsAbsentController, TestSSHRecoveryRejectsAReplacementProcess, TestDeferredSSHRecoveryRejectsAbsenceForAnotherLaunch, TestRemoteRecoverySettlesReceiptVerifiedSSHAbsence, TestDeferredSSHRecoveryHandsOverInterruptedSession, TestSettleAbsentRemoteOwnerUnblocksInterruptedSession, TestSettleAbsentRemoteOwnerRetriesBeforeMakingSessionPromptable, TestSettleAbsentRemoteOwnerKeepsTaskInProgressWithWorkingSibling, TestRepoDoubleIsTheOnlyRepositoryEmbedding, TestRecoverySummaryCountsRecordedResourceAbsence and TestRemoteRecoveryAbsenceRequiresSupportedSuccessfulEvidence.",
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
  },
  {
    "id": "verified-absence",
    "attempt": 5,
    "revision": "8f8faeb09a + main b35c3f156b (merged working tree)",
    "digest": "6d47cfafaa4f040874d877f5fed9dcf2684f1013821b42102e8abdaea1049237",
    "proof_kind": "simulated",
    "observed": "After merging main's remote-recovery progress changes, the SSH absence settlement tests, upstream recovery tests, and orchestrator startup tests passed under the race detector. The backendapp recovery action integration selector also passed. No real SSH host was rebooted.",
    "commands": [
      "cd apps/backend && go test -race -trimpath -count=1 -run 'Test.*(RemoteRecovery|Remote.*Wake|Remote.*Reattach|SSHRecovery|SettleAbsentRemoteOwner|StartupReconciliation|RecoverySummary)' ./internal/agent/runtime/lifecycle ./internal/orchestrator",
      "cd apps/backend && go test -trimpath -count=1 -run '^TestRemoteRecoveryAbsencePublicRecoveryActions$' ./internal/backendapp"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/pr-6110-maintainer/merged-base-race.log",
      "~/.cache/kdev-control/runs/pr-6110-maintainer/merged-base-backendapp.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/pr-6110-maintainer/merged-base-race.log": "718d36cf8baf7a4404c0e01609dc87c9ab3c4f1534825b5136937254639f55bd",
      "~/.cache/kdev-control/runs/pr-6110-maintainer/merged-base-backendapp.log": "4850399269763caff6f961381fd44502762490c8af28612eaacc28a6a27f1e22"
    },
    "verdict": "pass",
    "resolution": "Merged the new recovery progress listener alongside the absence-settlement callback and used the progress-aware completion path to clear settled owners."
  },
  {
    "id": "verified-absence",
    "attempt": 6,
    "revision": "7a87e5dd62 + working tree",
    "digest": "c28b089d43afc108a99611b2d123d0a58ea8f7336d0948947d071d77ab087d2a",
    "proof_kind": "local",
    "observed": "Before this correction, TestRepoDoubleIsTheOnlyRepositoryEmbedding failed because failOnceRemoteWaitingWrite embedded the concrete SQLite repository. After using the Repository field through repoDouble's forwarding method, the guard passes and the injected state-write failure test remains green.",
    "commands": [
      "cd apps/backend && go test -trimpath -count=1 -run '^(TestRepoDoubleIsTheOnlyRepositoryEmbedding|TestSettleAbsentRemoteOwnerRetriesBeforeMakingSessionPromptable)$' ./internal/orchestrator"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/pr-6110-maintainer/repo-double-fix.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/pr-6110-maintainer/repo-double-fix.log": "6b1fa0a3d4f0ab5224af7114b2d371c3a2f6db0fd9cf5c44a8e2d63428cb1435"
    },
    "verdict": "pass",
    "resolution": "Changed the test double to a named Repository field and routed it through repoDouble, which now forwards the identity-fenced session-state update."
  },
  {
    "id": "verified-absence",
    "attempt": 7,
    "revision": "3761c36f26 + CI test fixes",
    "digest": "5870c1bd27cea8785fa99191af646731a6da5cbfec3629e6da0c756f38eb2df4",
    "proof_kind": "simulated",
    "observed": "After rebasing onto main ab12ac0282, the focused backend recovery tests and repository double guard passed. The mobile Sentry watcher tests and the desktop transcript scroll regression passed with retries disabled. No real SSH host was rebooted.",
    "commands": [
      "cd apps/backend && go test -trimpath -count=1 -run 'Test(SSHRecoveryReportsAbsentController|RemoteRecoveryAbsence|RemoteRecoverySettlesReceiptVerifiedSSHAbsence|DeferredSSHRecovery|SettleAbsentRemoteOwner|RepoDoubleIsTheOnlyRepositoryEmbedding|RecoverySummaryCountsRecordedResourceAbsence)' ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/backendapp",
      "scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --no-build --project mobile-chrome e2e/tests/integrations/mobile-watcher-auto-start-defaults.spec.ts -- --retries=0",
      "scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --no-build --project chromium e2e/tests/chat/auto-scroll-toggle.spec.ts -- --grep 'preserve reader position and live catch-up' --retries=0"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/pr-6110-maintainer/latest-main-recovery.log",
      "~/.cache/kdev-control/runs/pr-6110-maintainer/latest-main-sentry-mobile.log",
      "~/.cache/kdev-control/runs/pr-6110-maintainer/latest-main-auto-scroll.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/pr-6110-maintainer/latest-main-recovery.log": "daabab3c7a38f6fc6395c27eabca9f0f1ca5e8f11fa62e01983cefd094ee6827",
      "~/.cache/kdev-control/runs/pr-6110-maintainer/latest-main-sentry-mobile.log": "b63d3799c7007835814d9573b084d8a3487dd5f29c07d51115587857686e8398",
      "~/.cache/kdev-control/runs/pr-6110-maintainer/latest-main-auto-scroll.log": "876e89c7028188c0f38a1a443dc954b29e8723430bf03e7d2f8cbdc6ba1c183d"
    },
    "verdict": "pass",
    "resolution": "Observe Sentry auto-start failure regardless of which poll creates the task, and measure live transcript scroll drift from a settled pre-submit position."
  },
  {
    "id": "verified-absence",
    "attempt": 8,
    "revision": "53e9dccbfb7f plus local changes for #6182",
    "digest": "ac5172ef9cad6d1d3c9cc322ffacdb683f36e88456810343dd5c8e81dbb5ad77",
    "proof_kind": "local",
    "observed": "On fce2bb6e3, Resume refused both idle and interrupted sessions after the backend and OpenSSH host restarted. The starting branch already distinguished verified absence from a PID miss. It still accepted a refreshed launch generation under the original execution ID. The changed-generation and missing-receipt regressions failed before the edit. On Linux 6.18.49 with OpenSSH 10.5p1 and Go 1.26.6, the edited backend and real SSH executor preserved both histories and resume tokens. Each original session answered one follow-up through the ACP mock agent. A conflicting UID, a surviving child and a changed launch generation each kept the guard. The host restart replaced its PID namespace and kept the kernel boot ID.",
    "commands": [
      "cd apps/backend && go test -p 1 -trimpath -count=1 -run 'Test(SSHRecovery|SSHLaunchReceipt|SSHAbandonedReceipt|DeferredSSHRecovery|RemoteRecoveryAbsence|RemoteRecoverySettlesReceiptVerifiedSSHAbsence|RecoverySummaryCountsRecordedResourceAbsence|Reconcile)' ./internal/agent/runtime/lifecycle ./internal/agentctl/sshreconcile",
      "cd apps/backend && go test -p 1 -trimpath -count=1 -run 'Test(SettleAbsentRemoteOwner|StartupReconciliation|RepoDoubleIsTheOnlyRepositoryEmbedding|RemoteRecoveryAbsencePublicRecoveryActions)' ./internal/orchestrator ./internal/backendapp",
      "cd apps/backend && go test -trimpath -p 1 -race -count=1 -run 'TestSSHRecovery|TestRemoteRecovery|TestDeferredSSHRecovery|TestRecoverySummary' ./internal/agent/runtime/lifecycle",
      "From the worktree root, run systemd-run --user --scope -p MemoryMax=4G -p MemorySwapMax=0 -- bash .tmp/6182/guard bash .tmp/6182/launch MODE for each of base, after, guards, rotateBefore and rotate."
    ],
    "evidence": [
      ".tmp/6182/evidence.md",
      ".tmp/6182/readback.txt",
      ".tmp/6182/red.log",
      ".tmp/6182/green.log",
      ".tmp/6182/orch.log",
      ".tmp/6182/race.log",
      ".tmp/6182/binaries.sha256"
    ],
    "sha256": {
      ".tmp/6182/evidence.md": "d21dc6e1ac4caf13a8d8a7a62a30fdb70220bd090eb7faec5b4ef307b5778757",
      ".tmp/6182/readback.txt": "1f02c9803f1e35d16a45255a050d094c798f00edd082c1dda9ba7fe7b0170b62",
      ".tmp/6182/red.log": "1750faa93d48b46247ae4ad4edcf837155d6d3b54838ded63011dec5fe27a75c",
      ".tmp/6182/green.log": "5748ced6d231f59b695fe9538e7bdc87cb02020eb0955590a22b833ae86ac44a",
      ".tmp/6182/orch.log": "6b0d930ef3bc8fc08fd2af57c4724576502c7f70e433e5c600fa2d73257ac4e9",
      ".tmp/6182/race.log": "565e1a6646a0dd23aef8d46ba00a34b16a3b5b8aea24e3d700c40b6ef47f5bd8",
      ".tmp/6182/binaries.sha256": "4e5c51be5a53857225483aa7b59aca735e1ffe71fd3dfbd53becde2c2416a5d6"
    },
    "verdict": "pass",
    "resolution": "Retained the existing recorded_resource_absent outcome and separate startup count. Validated the probed launch against the original receipt before row repair. Preserved interrupted-turn settlement and the refusal to replace a process on a same-boot PID conflict."
  },
  {
    "id": "verified-absence",
    "attempt": 9,
    "revision": "432df56e7d12 plus SSH test file split",
    "digest": "980a2201599be442938a19355b09ed86462738fd3dbb6734f55494ada1038fc2",
    "proof_kind": "local",
    "observed": "The focused lifecycle race tests passed after moving the SSH absence tests. The test bodies and fixture are unchanged. The production code is identical to the code tested on the isolated SSH executor in attempt 8.",
    "commands": [
      "cd apps/backend && go test -trimpath -p 1 -race -count=1 -run 'TestSSHRecovery|TestRemoteRecovery|TestDeferredSSHRecovery|TestRecoverySummary' ./internal/agent/runtime/lifecycle"
    ],
    "evidence": [
      ".tmp/6182/race9.log"
    ],
    "sha256": {
      ".tmp/6182/race9.log": "6b5dda105bd5bc10f74f59bfd1ffdd626fceb148f7d307a350b9128cedb5f318"
    },
    "verdict": "pass",
    "resolution": "Grouped the SSH receipt fixture and its three tests in remote_recovery_ssh_absence_test.go to keep the shared recovery test file below the backend size limit."
  }
]
```
