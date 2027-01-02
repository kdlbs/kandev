---
id: "02-branch-recovery"
specification_version: 1
title: "Report every task branch with an accurate status"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-UNARCHIVE-002
  - REQ-TASKS-UNARCHIVE-003
acceptance_criteria:
  - AC-TASKS-UNARCHIVE-003.1
  - AC-TASKS-UNARCHIVE-003.2
  - AC-TASKS-UNARCHIVE-003.3
  - AC-TASKS-UNARCHIVE-003.4
system_design:
  - ../../specs/tasks/system-design/task-unarchive.md
---

# Task 02: Report every task branch with an accurate status

## Summary

Recovery reports each repository and branch identity. It separates missing, changed, and unchecked branches, and adds repository names.

## In scope

- Statuses `changed` and `unknown`, and removal of the duplicate probe.
- Grouping by repository and branch slug, with a stable order.
- Base-branch lookup per attachment in session recovery.
- Starting a worktree from a recovered branch that has no remote ref.

## Out of scope

- Toast text (order 03).
- Any fetch during unarchive.
- Checkout rules for user-selected branches and pull requests.

## Acceptance

- Two branches of one repository give two results.
- A Git error never gives `missing`.
- Only a repository attached once can have `checkout_branch` written back.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/worktree/manager_git.go",
    "apps/backend/internal/worktree/manager_cleanup_recovery_test.go",
    "apps/backend/internal/worktree/manager_recreate_recovery_test.go",
    "apps/backend/internal/worktree/branch_cleanup_interruption_test.go",
    "apps/backend/internal/task/service/service_branch_recovery.go",
    "apps/backend/internal/task/service/service_branch_recovery_test.go",
    "apps/backend/internal/task/handlers/task_http_unarchive.go",
    "apps/backend/internal/orchestrator/session_branch_recovery.go",
    "apps/backend/internal/orchestrator/session_branch_recovery_test.go",
    "apps/backend/internal/worktree/store.go",
    "apps/backend/internal/worktree/store_test.go",
    "apps/backend/internal/worktree/manager.go",
    "apps/backend/internal/worktree/manager_state.go",
    "apps/backend/internal/task/service/service.go",
    "apps/backend/internal/worktree/manager_lifecycle.go",
    "apps/backend/internal/worktree/recovered_branch_checkout_test.go"
  ],
  "scenarios": [
    {
      "id": "statuses",
      "ac": ["AC-TASKS-UNARCHIVE-003.1"],
      "owner": "02-branch-recovery",
      "setup": "temporary Git repositories with a local, remote-only, absent, and moved compacted branch, and a cancelled check",
      "action": "call RecoverBranchStatus",
      "expected": "local, remote, missing, changed, unknown",
      "check": "TestRecoverBranchStatusClassifiesResults",
      "surfaces": []
    },
    {
      "id": "multi-branch",
      "ac": ["AC-TASKS-UNARCHIVE-003.1", "AC-TASKS-UNARCHIVE-003.3"],
      "owner": "02-branch-recovery",
      "setup": "one repository attached twice and a second attached once, with older records",
      "action": "call RecoverTaskBranches",
      "expected": "three named results from the newest records; neither double attachment changes",
      "check": "TestRecoverTaskBranches_ReportsEachBranchIdentity",
      "surfaces": []
    },
    {
      "id": "write-back",
      "ac": ["AC-TASKS-UNARCHIVE-003.2"],
      "owner": "02-branch-recovery",
      "setup": "single attachments with each status",
      "action": "call RecoverTaskBranches",
      "expected": "checkout_branch is set for local and remote only",
      "check": "extend TestRecoverTaskBranches_*",
      "surfaces": []
    },
    {
      "id": "base-branch",
      "ac": ["AC-TASKS-UNARCHIVE-003.4"],
      "owner": "02-branch-recovery",
      "setup": "two attachments of one repository with different base branches, and one that cannot be matched",
      "action": "build the branch recovery error",
      "expected": "the matching base branch, or none when unmatched",
      "check": "TestBranchRecoveryBaseBranchPerAttachment",
      "surfaces": []
    },
    {
      "id": "after-cleanup",
      "ac": ["AC-TASKS-UNARCHIVE-003.1", "AC-TASKS-UNARCHIVE-003.2"],
      "owner": "02-branch-recovery",
      "setup": "a real SQLite store and Git repositories, with two repositories whose worktrees archive cleanup removed and marked deleted, one compacted branch, an older empty-slug record beside a newer named-slug record of a repository attached once, and one record of a repository that is no longer attached",
      "action": "call RecoverTaskBranches",
      "expected": "one result for each attached repository, taken from the newer record where there are two, the compacted branch is restored, checkout_branch is set, and GetWorktreesByTaskID still returns no deleted record",
      "check": "TestRecoverTaskBranches_AfterArchiveCleanup and TestSQLiteStore_ListBranchHistoryByTaskIDIncludesDeletedWorktrees",
      "surfaces": []
    },
    {
      "id": "read-errors",
      "ac": ["AC-TASKS-UNARCHIVE-003.1", "AC-TASKS-UNARCHIVE-003.2"],
      "owner": "02-branch-recovery",
      "setup": "one attached repository with an unreadable branch history or attachment list",
      "action": "call RecoverTaskBranches",
      "expected": "an explicit error, no branch result or probe, and no checkout_branch write",
      "check": "TestRecoverTaskBranchesReturnsErrorWhenInputsCannotBeRead",
      "surfaces": []
    },
    {
      "id": "branch-only-records",
      "ac": ["AC-TASKS-UNARCHIVE-003.1", "AC-TASKS-UNARCHIVE-003.2"],
      "owner": "02-branch-recovery",
      "setup": "an attached SSH repository and an attached local-executor repository, each with a branch-tracking row and no worktree_id",
      "action": "call RecoverTaskBranches",
      "expected": "no branch result, probe, or checkout_branch write for either branch-only row",
      "check": "TestRecoverTaskBranchesIgnoresRowsWithoutWorktreeID",
      "surfaces": []
    },
    {
      "id": "local-adopted-worktree",
      "ac": ["AC-TASKS-UNARCHIVE-003.1", "AC-TASKS-UNARCHIVE-003.2"],
      "owner": "02-branch-recovery",
      "setup": "an attached local-executor repository with an adopted worktree record carrying a nonempty worktree_id",
      "action": "call RecoverTaskBranches",
      "expected": "the adopted worktree branch is reported and written back to checkout_branch",
      "check": "TestRecoverTaskBranchesIncludesLocalWorktreeID",
      "surfaces": []
    },
    {
      "id": "start-recovered",
      "ac": ["AC-TASKS-UNARCHIVE-003.2"],
      "owner": "02-branch-recovery",
      "setup": "a recovered kandev-owned branch with one local commit: never pushed, pushed and then deleted from the remote, and pushed with the remote unreachable; also a user-selected branch and a PR head without a remote ref",
      "action": "create and recreate the worktree with pull-before-worktree enabled, with and without a provider refresh, then archive and restore a second time",
      "expected": "each recovered branch starts at its local commit and keeps the owner kandev, also in the second cycle; the user-selected branch and the PR head still fail as today",
      "check": "TestCreateWorktree_RecoveredBranch, TestRecreate_RecoveredBranchKeepsManagedOwnerAcrossCycles, and the unchanged TestRecreate_ManagedRefreshRequiresSelectedRemoteRef",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

- statuses (AC-TASKS-UNARCHIVE-003.1): temporary Git repositories with a local, remote-only, absent, and moved compacted branch, and a cancelled check; call RecoverBranchStatus; expect local, remote, missing, changed, unknown. Check: TestRecoverBranchStatusClassifiesResults.
- multi-branch (AC-TASKS-UNARCHIVE-003.1, AC-TASKS-UNARCHIVE-003.3): one repository attached twice and a second attached once, with older records; call RecoverTaskBranches; expect three named results from the newest records; neither double attachment changes. Check: TestRecoverTaskBranches_ReportsEachBranchIdentity.
- write-back (AC-TASKS-UNARCHIVE-003.2): single attachments with each status; call RecoverTaskBranches; expect `checkout_branch` is set for local and remote only. Check: extend TestRecoverTaskBranches\_\*.
- base-branch (AC-TASKS-UNARCHIVE-003.4): two attachments of one repository with different base branches, and one that cannot be matched; build the branch recovery error; expect the matching base branch, or none when unmatched. Check: TestBranchRecoveryBaseBranchPerAttachment.
- after-cleanup (AC-TASKS-UNARCHIVE-003.1, AC-TASKS-UNARCHIVE-003.2): a real SQLite store and Git repositories, with two repositories whose worktrees archive cleanup removed and marked deleted, one compacted branch, an older empty-slug record beside a newer named-slug record of a repository attached once, and one record of a repository that is no longer attached; call RecoverTaskBranches; expect one result for each attached repository, taken from the newer record where there are two, the compacted branch is restored, `checkout_branch` is set, and GetWorktreesByTaskID still returns no deleted record. Check: TestRecoverTaskBranches_AfterArchiveCleanup and TestSQLiteStore_ListBranchHistoryByTaskIDIncludesDeletedWorktrees.
- read-errors (AC-TASKS-UNARCHIVE-003.1, AC-TASKS-UNARCHIVE-003.2): one attached repository with an unreadable branch history or attachment list; call RecoverTaskBranches; expect an explicit error, no branch result or probe, and no checkout_branch write. Check: TestRecoverTaskBranchesReturnsErrorWhenInputsCannotBeRead.
- branch-only-records (AC-TASKS-UNARCHIVE-003.1, AC-TASKS-UNARCHIVE-003.2): attached SSH and local-executor repositories with branch-tracking rows that have no `worktree_id`; call RecoverTaskBranches; expect no branch result, probe, or checkout_branch write. Check: TestRecoverTaskBranchesIgnoresRowsWithoutWorktreeID.
- local-adopted-worktree (AC-TASKS-UNARCHIVE-003.1, AC-TASKS-UNARCHIVE-003.2): an attached local-executor repository with an adopted worktree record carrying a nonempty `worktree_id`; call RecoverTaskBranches; expect the branch reported and written back to checkout_branch. Check: TestRecoverTaskBranchesIncludesLocalWorktreeID.
- start-recovered (AC-TASKS-UNARCHIVE-003.2): a recovered kandev-owned branch with one local commit: never pushed, pushed and then deleted from the remote, and pushed with the remote unreachable; also a user-selected branch and a PR head without a remote ref; create and recreate the worktree with pull-before-worktree enabled, with and without a provider refresh, then archive and restore a second time; expect each recovered branch starts at its local commit and keeps the owner kandev, also in the second cycle; the user-selected branch and the PR head still fail as today. Check: TestCreateWorktree_RecoveredBranch, TestRecreate_RecoveredBranchKeepsManagedOwnerAcrossCycles, and the unchanged TestRecreate_ManagedRefreshRequiresSelectedRemoteRef.

```bash
for name in $(env | sed -n 's/^\(KANDEV_[A-Z0-9_]*\)=.*/\1/p'); do unset "$name"; done
go -C apps/backend test -trimpath ./internal/worktree -run 'RecoverBranchStatus|BranchRecovery|Compact|BranchHistory|RecoveredBranch|Recreate|CreateWorktree|RequiredRefresh' -count=1
go -C apps/backend test -c -trimpath -gcflags='-c=3 -N -l' -o /tmp/task-service.test ./internal/task/service
(cd apps/backend/internal/task/service && /tmp/task-service.test -test.run 'RecoverTaskBranches')
go -C apps/backend test -trimpath ./internal/orchestrator -run 'BranchRecovery' -count=1
```

## Files likely touched

- `apps/backend/internal/worktree/manager_git.go`
- `apps/backend/internal/worktree/manager_cleanup_recovery_test.go`
- `apps/backend/internal/worktree/manager_recreate_recovery_test.go`
- `apps/backend/internal/worktree/branch_cleanup_interruption_test.go`
- `apps/backend/internal/task/service/service_branch_recovery.go`
- `apps/backend/internal/task/service/service_branch_recovery_test.go`
- `apps/backend/internal/orchestrator/session_branch_recovery.go`
- `apps/backend/internal/orchestrator/session_branch_recovery_test.go`
- `apps/backend/internal/worktree/store.go`
- `apps/backend/internal/worktree/store_test.go`
- `apps/backend/internal/worktree/manager.go`
- `apps/backend/internal/worktree/manager_state.go`
- `apps/backend/internal/task/service/service.go`
- `apps/backend/internal/worktree/manager_lifecycle.go`
- `apps/backend/internal/worktree/recovered_branch_checkout_test.go`

## Dependencies

None.

## Risks

- External clients that test only for `missing` now see `changed` or `unknown` in those cases. The schema already allows any string.
- The earlier service tests use a fake worktree provider that returns records the
  real store hides after cleanup. The `after-cleanup` scenario must use the real store.
- Orders 01 and 02 both edit `httpUnarchiveTask`.

## Parallelism

`sequential`

## Inputs

- Design: [task-unarchive.md](../../specs/tasks/system-design/task-unarchive.md).
- `manager_git.go`: `BranchRecoveryStatus`, `RecoverBranchStatus`, `existingRecoveredBranchStatus`, `branchExists`.
- `service_branch_recovery.go`: `latestWorktreePerBranch`, `taskRepositoryRecoveryTargets`, `restoreCheckoutBranch`.
- `session_branch_recovery.go`: `branchRecoveryBaseBranches`, `branchRecoveryRepoSnapshots`.
- `worktree.SanitizeBranchSlug`, the slug rule to reuse.

## Resume

```json
{
  "progress": "All nine branch-status, history, write-back, read-error, and recovered-start scenarios pass on the final implementation commit.",
  "files": "Branch history requires a worktree_id, excludes executor-type filtering, and preserves recovered branch provenance through recreate cycles.",
  "evidence": ".kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log",
  "remaining": "Independent reviewer recheck and PR Delivery checks remain.",
  "next": "Keep this order done while Delivery completes reviewer recheck, CI, and thread resolution."
}
```

## Results

```json
[
  {
    "id": "statuses",
    "attempt": 1,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "52afb57488f93ae5cc6d2447e0931048a7cefa23c4e9609921103e4ee29f7df0",
    "observed": "Local, remote-only, missing, changed, and canceled Git checks returned local, remote, missing, changed, and unknown respectively.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-02-worktree.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-02-worktree.log": "a77b589f327990d2813dedcb32a1ea95031cad0c3c67c695aa8d2d1df7c92035"
    },
    "verdict": "pass"
  },
  {
    "id": "multi-branch",
    "attempt": 1,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "52afb57488f93ae5cc6d2447e0931048a7cefa23c4e9609921103e4ee29f7df0",
    "observed": "The service reported the newest worktree for each repository and branch slug, included repository names in stable order, and did not update a doubly attached repository.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-02-service.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-02-service.log": "c26de83abdc9496cd1301470918ec39ecca1cf389ef0ae1c6504da1800d1c431"
    },
    "verdict": "pass"
  },
  {
    "id": "write-back",
    "attempt": 1,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "52afb57488f93ae5cc6d2447e0931048a7cefa23c4e9609921103e4ee29f7df0",
    "observed": "Only the newest singly attached local or remote branch was written to checkout_branch; missing, changed, and unknown branches were not written back, and the exact recovery probe ran once per branch.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-02-service.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-02-service.log": "c26de83abdc9496cd1301470918ec39ecca1cf389ef0ae1c6504da1800d1c431"
    },
    "verdict": "pass"
  },
  {
    "id": "base-branch",
    "attempt": 1,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "52afb57488f93ae5cc6d2447e0931048a7cefa23c4e9609921103e4ee29f7df0",
    "observed": "Each matching worktree attachment used its own base branch, while an unmatched branch in a multiply attached repository had no base branch.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-02-orchestrator.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-02-orchestrator.log": "136f60f83e67e1dfe36b29e40c70118f574abeecc9463b45ea29a81d7eebe74b"
    },
    "verdict": "pass"
  },
  {
    "id": "statuses",
    "attempt": 2,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "4b8f67ce8e13d6274ab686199632e7951b1a51d36d68ebb78cbe5c585eaee6b2",
    "observed": "Local, remote-only, missing, changed, and canceled Git checks returned local, remote, missing, changed, and unknown respectively.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-02-worktree-resumed.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-02-worktree-resumed.log": "02bf5b1ed7bdc0baf0cfd5855c75522b8636e31df2845e746d4a804b7675b5c6"
    },
    "verdict": "pass",
    "resolution": "Refreshed the stale receipt by rerunning the exact verification against the current work order and shared plan inputs."
  },
  {
    "id": "multi-branch",
    "attempt": 2,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "4b8f67ce8e13d6274ab686199632e7951b1a51d36d68ebb78cbe5c585eaee6b2",
    "observed": "The service reported the newest worktree for each repository and branch slug, included repository names in stable order, and did not update a doubly attached repository.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-02-service-resumed.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-02-service-resumed.log": "c26de83abdc9496cd1301470918ec39ecca1cf389ef0ae1c6504da1800d1c431"
    },
    "verdict": "pass",
    "resolution": "Refreshed the stale receipt by rerunning the exact verification against the current work order and shared plan inputs."
  },
  {
    "id": "write-back",
    "attempt": 2,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "4b8f67ce8e13d6274ab686199632e7951b1a51d36d68ebb78cbe5c585eaee6b2",
    "observed": "Only the newest singly attached local or remote branch was written to checkout_branch; missing, changed, and unknown branches were not written back, and the exact recovery probe ran once per branch.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-02-service-resumed.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-02-service-resumed.log": "c26de83abdc9496cd1301470918ec39ecca1cf389ef0ae1c6504da1800d1c431"
    },
    "verdict": "pass",
    "resolution": "Refreshed the stale receipt by rerunning the exact verification against the current work order and shared plan inputs."
  },
  {
    "id": "base-branch",
    "attempt": 2,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "4b8f67ce8e13d6274ab686199632e7951b1a51d36d68ebb78cbe5c585eaee6b2",
    "observed": "Each matching worktree attachment used its own base branch, while an unmatched branch in a multiply attached repository had no base branch.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-02-orchestrator-resumed.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-02-orchestrator-resumed.log": "2c411133fb3ed6b8bcc6b9cb63c44835c87942c1159fa17b94997a41cccd2d8a"
    },
    "verdict": "pass",
    "resolution": "Refreshed the stale receipt by rerunning the exact verification against the current work order and shared plan inputs."
  },
  {
    "id": "statuses",
    "command": "go -C apps/backend test -trimpath ./internal/worktree -run RecoverBranchStatus -count=1",
    "observed": "Local, remote-only, missing, changed, and canceled Git checks returned local, remote, missing, changed, and unknown respectively.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/worktree-focused-green.log"
    ],
    "attempt": 3,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "226dadda13367a5baa125e72505633c23f9f007e1a95a885153c45d953d86fea",
    "verdict": "pass",
    "resolution": "Reran this scenario against the current work order and shared design inputs after the recovery contract updates.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/worktree-focused-green.log": "4909ce20c4f69694975d7448966c79f145446b91e3b6dd1bbfdaa65666643cd9"
    }
  },
  {
    "id": "multi-branch",
    "command": "service focused RecoverTaskBranches tests",
    "observed": "Recovery reported each named branch identity in stable repository/branch order and left a multiply attached repository checkout unchanged.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-focused-green.log"
    ],
    "attempt": 3,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "226dadda13367a5baa125e72505633c23f9f007e1a95a885153c45d953d86fea",
    "verdict": "pass",
    "resolution": "Reran this scenario against the current work order and shared design inputs after the recovery contract updates.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-focused-green.log": "e32776c8ba703d56ebca964913ad7f2a541787b83228eae264ae586a59ce8e4e"
    }
  },
  {
    "id": "write-back",
    "command": "service focused RecoverTaskBranches and real SQLite branch-history tests",
    "observed": "Only the selected newest branch for a single attachment was written to checkout_branch; missing, changed, and unknown branches were not written back.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-focused-green.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-branch-history.log"
    ],
    "attempt": 3,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "226dadda13367a5baa125e72505633c23f9f007e1a95a885153c45d953d86fea",
    "verdict": "pass",
    "resolution": "Reran this scenario against the current work order and shared design inputs after the recovery contract updates.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-branch-history.log": "50a1a6ec8f834d30267a8829e7584ae99959d715cef83627fa7d611725ba92b0",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-focused-green.log": "e32776c8ba703d56ebca964913ad7f2a541787b83228eae264ae586a59ce8e4e"
    }
  },
  {
    "id": "base-branch",
    "command": "go -C apps/backend test -trimpath ./internal/orchestrator -run BranchRecovery -count=1",
    "observed": "Each matching worktree attachment used its own base branch, while an unmatched branch in a multiply attached repository had no base branch.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/orchestrator-focused-green.log"
    ],
    "attempt": 3,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "226dadda13367a5baa125e72505633c23f9f007e1a95a885153c45d953d86fea",
    "verdict": "pass",
    "resolution": "Reran this scenario against the current work order and shared design inputs after the recovery contract updates.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/orchestrator-focused-green.log": "5d80a7f5f35234ae9e39a1211d0999e2ff8aaf7a287c8b3576f9aebfacf71b64"
    }
  },
  {
    "id": "after-cleanup",
    "command": "real-store and SQLite RecoverTaskBranches tests after archive cleanup",
    "observed": "Deleted history restored one result for every attached repository, selected the newer named-slug record for the single attachment, restored the compacted branch, wrote checkout_branch, and kept ordinary inventory free of deleted rows.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-focused-green.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-branch-history.log"
    ],
    "attempt": 1,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "226dadda13367a5baa125e72505633c23f9f007e1a95a885153c45d953d86fea",
    "verdict": "pass",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-branch-history.log": "50a1a6ec8f834d30267a8829e7584ae99959d715cef83627fa7d611725ba92b0",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-focused-green.log": "e32776c8ba703d56ebca964913ad7f2a541787b83228eae264ae586a59ce8e4e"
    }
  },
  {
    "id": "start-recovered",
    "command": "go -C apps/backend test -trimpath ./internal/worktree -run RecoveredBranch -count=1 plus strict recreation regression",
    "observed": "Recovered managed local branches with never-pushed, deleted-remote, and unreachable-remote states started at the local commit and retained owner kandev; selected branches and PR heads without remote refs remained strict failures.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/worktree-focused-green.log"
    ],
    "attempt": 1,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "226dadda13367a5baa125e72505633c23f9f007e1a95a885153c45d953d86fea",
    "verdict": "pass",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/worktree-focused-green.log": "4909ce20c4f69694975d7448966c79f145446b91e3b6dd1bbfdaa65666643cd9"
    }
  },
  {
    "id": "statuses",
    "command": "go -C apps/backend test -trimpath ./internal/worktree -run RecoverBranchStatus -count=1",
    "observed": "Local, remote-only, missing, changed, and canceled Git checks returned local, remote, missing, changed, and unknown respectively.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/worktree-final.log"
    ],
    "attempt": 4,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "710c3d4c4edf82fa3a29b1f347fb71d5bd470ec4e5a40ac8ad388bf8a436399b",
    "verdict": "pass",
    "resolution": "Reran the affected checks after the plan formatter canonicalized the scenario blocks; implementation files were unchanged.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/worktree-final.log": "f06120e60b0606d1da863524d6a89bbab00ced99b57fba08d5fb16735ea0a2d5"
    }
  },
  {
    "id": "multi-branch",
    "command": "service focused RecoverTaskBranches tests",
    "observed": "Recovery reported each named branch identity in stable repository/branch order and left a multiply attached repository checkout unchanged.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-final.log"
    ],
    "attempt": 4,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "710c3d4c4edf82fa3a29b1f347fb71d5bd470ec4e5a40ac8ad388bf8a436399b",
    "verdict": "pass",
    "resolution": "Reran the affected checks after the plan formatter canonicalized the scenario blocks; implementation files were unchanged.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-final.log": "b848a4be999069984bb1c5f14b4cffba443445011478c549f764d663fe4c3b74"
    }
  },
  {
    "id": "write-back",
    "command": "service focused RecoverTaskBranches tests",
    "observed": "Only the selected newest branch for a single attachment was written to checkout_branch; missing, changed, and unknown branches were not written back.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-final.log"
    ],
    "attempt": 4,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "710c3d4c4edf82fa3a29b1f347fb71d5bd470ec4e5a40ac8ad388bf8a436399b",
    "verdict": "pass",
    "resolution": "Reran the affected checks after the plan formatter canonicalized the scenario blocks; implementation files were unchanged.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-final.log": "b848a4be999069984bb1c5f14b4cffba443445011478c549f764d663fe4c3b74"
    }
  },
  {
    "id": "base-branch",
    "command": "go -C apps/backend test -trimpath ./internal/orchestrator -run BranchRecovery -count=1",
    "observed": "Each matching worktree attachment used its own base branch, while an unmatched branch in a multiply attached repository had no base branch.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/orchestrator-final.log"
    ],
    "attempt": 4,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "710c3d4c4edf82fa3a29b1f347fb71d5bd470ec4e5a40ac8ad388bf8a436399b",
    "verdict": "pass",
    "resolution": "Reran the affected checks after the plan formatter canonicalized the scenario blocks; implementation files were unchanged.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/orchestrator-final.log": "253a76edae0b823a1831378d78847c0ff35b301b8794bfaab279db83b07e3ff5"
    }
  },
  {
    "id": "after-cleanup",
    "command": "service RecoverTaskBranches after-cleanup test plus worktree BranchHistory tests",
    "observed": "Deleted history restored one result for every attached repository, selected the newer named-slug record for the single attachment, restored the compacted branch, wrote checkout_branch, and kept ordinary inventory free of deleted rows.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-final.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/worktree-final.log"
    ],
    "attempt": 2,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "710c3d4c4edf82fa3a29b1f347fb71d5bd470ec4e5a40ac8ad388bf8a436399b",
    "verdict": "pass",
    "resolution": "Reran the affected checks after the plan formatter canonicalized the scenario blocks; implementation files were unchanged.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-final.log": "b848a4be999069984bb1c5f14b4cffba443445011478c549f764d663fe4c3b74",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/worktree-final.log": "f06120e60b0606d1da863524d6a89bbab00ced99b57fba08d5fb16735ea0a2d5"
    }
  },
  {
    "id": "start-recovered",
    "command": "worktree recovered-branch and strict recreation tests",
    "observed": "Recovered managed local branches with never-pushed, deleted-remote, and unreachable-remote states started at the local commit and retained owner kandev; selected branches and PR heads without remote refs remained strict failures.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/worktree-final.log"
    ],
    "attempt": 2,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "710c3d4c4edf82fa3a29b1f347fb71d5bd470ec4e5a40ac8ad388bf8a436399b",
    "verdict": "pass",
    "resolution": "Reran the affected checks after the plan formatter canonicalized the scenario blocks; implementation files were unchanged.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/worktree-final.log": "f06120e60b0606d1da863524d6a89bbab00ced99b57fba08d5fb16735ea0a2d5"
    }
  },
  {
    "id": "statuses",
    "attempt": 5,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "f46bfd17ff6b895c6cd92975992ed0909452cef359c15bb7c42cd99559896c43",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "Branch status classification and recovery status mapping passed the focused worktree and service checks.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-worktree.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-service.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-service.log": "96ac87ce118fb0555a6af644f6721e7c473166e3dbdec4c176069d377be77132",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-worktree.log": "6ef310818a2fa67f593412ce3af004488063359e817f9451f51cbba2f9368f28"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current linked design and work-order contract; all assertions passed."
  },
  {
    "id": "multi-branch",
    "attempt": 5,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "f46bfd17ff6b895c6cd92975992ed0909452cef359c15bb7c42cd99559896c43",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "Recovery returned one result for each attached repository branch identity, including separate recorded slugs for multi-attachment repositories.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-service.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-worktree.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-service.log": "96ac87ce118fb0555a6af644f6721e7c473166e3dbdec4c176069d377be77132",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-worktree.log": "6ef310818a2fa67f593412ce3af004488063359e817f9451f51cbba2f9368f28"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current linked design and work-order contract; all assertions passed."
  },
  {
    "id": "write-back",
    "attempt": 5,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "f46bfd17ff6b895c6cd92975992ed0909452cef359c15bb7c42cd99559896c43",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "The selected recovered branch was written back and reused for session launch.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-service.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-orchestrator.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-orchestrator.log": "89e3088e45e01375736693b4cd750bc1c135eca9634f0cf62350ce413ee28acc",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-service.log": "96ac87ce118fb0555a6af644f6721e7c473166e3dbdec4c176069d377be77132"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current linked design and work-order contract; all assertions passed."
  },
  {
    "id": "base-branch",
    "attempt": 5,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "f46bfd17ff6b895c6cd92975992ed0909452cef359c15bb7c42cd99559896c43",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "Recovery used each attachment’s configured base branch.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-service.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-orchestrator.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-orchestrator.log": "89e3088e45e01375736693b4cd750bc1c135eca9634f0cf62350ce413ee28acc",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-service.log": "96ac87ce118fb0555a6af644f6721e7c473166e3dbdec4c176069d377be77132"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current linked design and work-order contract; all assertions passed."
  },
  {
    "id": "after-cleanup",
    "attempt": 3,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "f46bfd17ff6b895c6cd92975992ed0909452cef359c15bb7c42cd99559896c43",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "Using the real SQLite history read, deleted rows remained recoverable after cleanup; a single attachment selected the newest recorded branch, restored a compacted branch, ignored detached and unattached rows, and wrote back checkout_branch.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-worktree.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-service.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-service.log": "96ac87ce118fb0555a6af644f6721e7c473166e3dbdec4c176069d377be77132",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-worktree.log": "6ef310818a2fa67f593412ce3af004488063359e817f9451f51cbba2f9368f28"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current linked design and work-order contract; all assertions passed."
  },
  {
    "id": "start-recovered",
    "attempt": 3,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "f46bfd17ff6b895c6cd92975992ed0909452cef359c15bb7c42cd99559896c43",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "Create and recreate used a provenance-verified recovered local branch, including a second archive cycle; provider refresh retained fallback behavior and the strict selected-remote-ref case passed unchanged.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-worktree.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-orchestrator.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-orchestrator.log": "89e3088e45e01375736693b4cd750bc1c135eca9634f0cf62350ce413ee28acc",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-worktree.log": "6ef310818a2fa67f593412ce3af004488063359e817f9451f51cbba2f9368f28"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current linked design and work-order contract; all assertions passed."
  },
  {
    "id": "statuses",
    "attempt": 6,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "4ef053190cd73d3cdd3854a49a43b5738679eaf020b8d614686ab512b85ca2c5",
    "command": "go -C apps/backend test -trimpath ./internal/worktree -run 'RecoverBranchStatus|BranchRecovery|Compact|BranchHistory|RecoveredBranch|Recreate|CreateWorktree|RequiredRefresh' -count=1; go -C apps/backend test -trimpath ./internal/task/service -run 'RecoverTaskBranches' -count=1; go -C apps/backend test -trimpath ./internal/orchestrator -run 'BranchRecovery' -count=1",
    "observed": "Branch checks distinguished local, remote, missing, changed, and unknown, including canceled checks.",
    "evidence": [
      "apps/backend/internal/worktree/manager_cleanup_recovery_test.go"
    ],
    "sha256": {
      "apps/backend/internal/worktree/manager_cleanup_recovery_test.go": "1b43219c4443976e95ae8fc56390f2596bd53188392f9fbff7eefdd09eb4adea"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing receipt to committed head aeecae09a57cd25bd480675cc39ab4471882507a with repository-accessible test evidence."
  },
  {
    "id": "multi-branch",
    "attempt": 6,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "4ef053190cd73d3cdd3854a49a43b5738679eaf020b8d614686ab512b85ca2c5",
    "command": "go -C apps/backend test -trimpath ./internal/worktree -run 'RecoverBranchStatus|BranchRecovery|Compact|BranchHistory|RecoveredBranch|Recreate|CreateWorktree|RequiredRefresh' -count=1; go -C apps/backend test -trimpath ./internal/task/service -run 'RecoverTaskBranches' -count=1; go -C apps/backend test -trimpath ./internal/orchestrator -run 'BranchRecovery' -count=1",
    "observed": "Recovery returned one stable result per attached branch identity and ignored detached or unattached history.",
    "evidence": [
      "apps/backend/internal/task/service/service_branch_recovery_test.go"
    ],
    "sha256": {
      "apps/backend/internal/task/service/service_branch_recovery_test.go": "a9723ff8cc246e3eb027f657bb909cd69d7d5e064b0263de22dba5d79963eac8"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing receipt to committed head aeecae09a57cd25bd480675cc39ab4471882507a with repository-accessible test evidence."
  },
  {
    "id": "write-back",
    "attempt": 6,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "4ef053190cd73d3cdd3854a49a43b5738679eaf020b8d614686ab512b85ca2c5",
    "command": "go -C apps/backend test -trimpath ./internal/worktree -run 'RecoverBranchStatus|BranchRecovery|Compact|BranchHistory|RecoveredBranch|Recreate|CreateWorktree|RequiredRefresh' -count=1; go -C apps/backend test -trimpath ./internal/task/service -run 'RecoverTaskBranches' -count=1; go -C apps/backend test -trimpath ./internal/orchestrator -run 'BranchRecovery' -count=1",
    "observed": "Local and remote recovered branches wrote checkout_branch; absent or changed branches did not.",
    "evidence": [
      "apps/backend/internal/task/service/service_branch_recovery_test.go"
    ],
    "sha256": {
      "apps/backend/internal/task/service/service_branch_recovery_test.go": "a9723ff8cc246e3eb027f657bb909cd69d7d5e064b0263de22dba5d79963eac8"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing receipt to committed head aeecae09a57cd25bd480675cc39ab4471882507a with repository-accessible test evidence."
  },
  {
    "id": "base-branch",
    "attempt": 6,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "4ef053190cd73d3cdd3854a49a43b5738679eaf020b8d614686ab512b85ca2c5",
    "command": "go -C apps/backend test -trimpath ./internal/worktree -run 'RecoverBranchStatus|BranchRecovery|Compact|BranchHistory|RecoveredBranch|Recreate|CreateWorktree|RequiredRefresh' -count=1; go -C apps/backend test -trimpath ./internal/task/service -run 'RecoverTaskBranches' -count=1; go -C apps/backend test -trimpath ./internal/orchestrator -run 'BranchRecovery' -count=1",
    "observed": "Recovery errors used the matching attachment base branch, including the empty-checkout fallback, and left unmatched identity empty.",
    "evidence": [
      "apps/backend/internal/orchestrator/session_branch_recovery_test.go"
    ],
    "sha256": {
      "apps/backend/internal/orchestrator/session_branch_recovery_test.go": "2e64a0a670fdd5103658bf60c2c69f5751d1adf24be48b821b9b9f995a926d43"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing receipt to committed head aeecae09a57cd25bd480675cc39ab4471882507a with repository-accessible test evidence."
  },
  {
    "id": "after-cleanup",
    "attempt": 4,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "4ef053190cd73d3cdd3854a49a43b5738679eaf020b8d614686ab512b85ca2c5",
    "command": "go -C apps/backend test -trimpath ./internal/worktree -run 'RecoverBranchStatus|BranchRecovery|Compact|BranchHistory|RecoveredBranch|Recreate|CreateWorktree|RequiredRefresh' -count=1; go -C apps/backend test -trimpath ./internal/task/service -run 'RecoverTaskBranches' -count=1; go -C apps/backend test -trimpath ./internal/orchestrator -run 'BranchRecovery' -count=1",
    "observed": "Real SQLite history retained deleted worktrees; single attachments selected the newest record, restored a compacted branch, and wrote checkout_branch.",
    "evidence": [
      "apps/backend/internal/task/service/service_branch_recovery_test.go",
      "apps/backend/internal/worktree/store_test.go"
    ],
    "sha256": {
      "apps/backend/internal/task/service/service_branch_recovery_test.go": "a9723ff8cc246e3eb027f657bb909cd69d7d5e064b0263de22dba5d79963eac8",
      "apps/backend/internal/worktree/store_test.go": "0af1c3b1d144208d9a42eb7f7376118ef1ebec493990dadd0f6a0bf576ade0c2"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing receipt to committed head aeecae09a57cd25bd480675cc39ab4471882507a with repository-accessible test evidence."
  },
  {
    "id": "read-errors",
    "attempt": 1,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "4ef053190cd73d3cdd3854a49a43b5738679eaf020b8d614686ab512b85ca2c5",
    "command": "go -C apps/backend test -trimpath ./internal/worktree -run 'RecoverBranchStatus|BranchRecovery|Compact|BranchHistory|RecoveredBranch|Recreate|CreateWorktree|RequiredRefresh' -count=1; go -C apps/backend test -trimpath ./internal/task/service -run 'RecoverTaskBranches' -count=1; go -C apps/backend test -trimpath ./internal/orchestrator -run 'BranchRecovery' -count=1",
    "observed": "Attachment-list and branch-history failures returned explicit errors with no probe, result, or checkout_branch write.",
    "evidence": [
      "apps/backend/internal/task/service/service_branch_recovery_test.go"
    ],
    "sha256": {
      "apps/backend/internal/task/service/service_branch_recovery_test.go": "a9723ff8cc246e3eb027f657bb909cd69d7d5e064b0263de22dba5d79963eac8"
    },
    "verdict": "pass"
  },
  {
    "id": "start-recovered",
    "attempt": 4,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "4ef053190cd73d3cdd3854a49a43b5738679eaf020b8d614686ab512b85ca2c5",
    "command": "go -C apps/backend test -trimpath ./internal/worktree -run 'RecoverBranchStatus|BranchRecovery|Compact|BranchHistory|RecoveredBranch|Recreate|CreateWorktree|RequiredRefresh' -count=1; go -C apps/backend test -trimpath ./internal/task/service -run 'RecoverTaskBranches' -count=1; go -C apps/backend test -trimpath ./internal/orchestrator -run 'BranchRecovery' -count=1",
    "observed": "Managed unpushed branches started from the local commit through create, recreate, provider refresh, and a second cycle; strict selected-branch cases stayed strict.",
    "evidence": [
      "apps/backend/internal/worktree/recovered_branch_checkout_test.go",
      "apps/backend/internal/worktree/manager_recreate_refresh_test.go"
    ],
    "sha256": {
      "apps/backend/internal/worktree/recovered_branch_checkout_test.go": "a85321a9795609d0206a73b9a954175713885d34ef7b5b4b0eeaf94658449b41",
      "apps/backend/internal/worktree/manager_recreate_refresh_test.go": "96ae35eea278121e37dc7195a3e9e1849aa570c8773dba1b7f80b4c269129bc2"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing receipt to committed head aeecae09a57cd25bd480675cc39ab4471882507a with repository-accessible test evidence."
  },
  {
    "id": "statuses",
    "attempt": 7,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "39a1b331a96bee8c8afe5ae327164fe9e3970e70d791a3c8cc9f51e625050462",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p=1 -count=1 -v -timeout=3m ./internal/task/handlers ./internal/task/service ./internal/orchestrator ./internal/worktree -run '<targeted unarchive and branch-recovery test regex>'",
    "observed": "Local, remote-only, missing, changed, and canceled probes produced local, remote, missing, changed, and unknown statuses.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log": "5b804f6915c0a2729f2ffc6dad15d1f791d6bec7d8e329f41225db39997acdeb"
    },
    "verdict": "pass",
    "resolution": "Rechecked the final implementation after correcting the recovery boundary and branch-history eligibility; this supersedes the earlier candidate receipt."
  },
  {
    "id": "multi-branch",
    "attempt": 7,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "39a1b331a96bee8c8afe5ae327164fe9e3970e70d791a3c8cc9f51e625050462",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p=1 -count=1 -v -timeout=3m ./internal/task/handlers ./internal/task/service ./internal/orchestrator ./internal/worktree -run '<targeted unarchive and branch-recovery test regex>'",
    "observed": "Recovery returned the newest record for each repository and recorded branch-slug identity, including separate branches for a multiply attached repository.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log": "5b804f6915c0a2729f2ffc6dad15d1f791d6bec7d8e329f41225db39997acdeb"
    },
    "verdict": "pass",
    "resolution": "Rechecked the final implementation after correcting the recovery boundary and branch-history eligibility; this supersedes the earlier candidate receipt."
  },
  {
    "id": "write-back",
    "attempt": 7,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "39a1b331a96bee8c8afe5ae327164fe9e3970e70d791a3c8cc9f51e625050462",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p=1 -count=1 -v -timeout=3m ./internal/task/handlers ./internal/task/service ./internal/orchestrator ./internal/worktree -run '<targeted unarchive and branch-recovery test regex>'",
    "observed": "Only the newest singly attached local or remote branch was written to checkout_branch; missing, changed, unknown, and multiply attached branches were not written.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log": "5b804f6915c0a2729f2ffc6dad15d1f791d6bec7d8e329f41225db39997acdeb"
    },
    "verdict": "pass",
    "resolution": "Rechecked the final implementation after correcting the recovery boundary and branch-history eligibility; this supersedes the earlier candidate receipt."
  },
  {
    "id": "base-branch",
    "attempt": 7,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "39a1b331a96bee8c8afe5ae327164fe9e3970e70d791a3c8cc9f51e625050462",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p=1 -count=1 -v -timeout=3m ./internal/task/handlers ./internal/task/service ./internal/orchestrator ./internal/worktree -run '<targeted unarchive and branch-recovery test regex>'",
    "observed": "Session recovery used the matching attachment base branch and did not infer one for an unmatched branch in a multiply attached repository.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log": "5b804f6915c0a2729f2ffc6dad15d1f791d6bec7d8e329f41225db39997acdeb"
    },
    "verdict": "pass",
    "resolution": "Rechecked the final implementation after correcting the recovery boundary and branch-history eligibility; this supersedes the earlier candidate receipt."
  },
  {
    "id": "after-cleanup",
    "attempt": 5,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "39a1b331a96bee8c8afe5ae327164fe9e3970e70d791a3c8cc9f51e625050462",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p=1 -count=1 -v -timeout=3m ./internal/task/handlers ./internal/task/service ./internal/orchestrator ./internal/worktree -run '<targeted unarchive and branch-recovery test regex>'",
    "observed": "Real SQLite history after cleanup returned one result per attached repository; the newer branch identity and compacted recovery head were written back, and detached repositories were omitted.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log": "5b804f6915c0a2729f2ffc6dad15d1f791d6bec7d8e329f41225db39997acdeb"
    },
    "verdict": "pass",
    "resolution": "Rechecked the final implementation after correcting the recovery boundary and branch-history eligibility; this supersedes the earlier candidate receipt."
  },
  {
    "id": "read-errors",
    "attempt": 2,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "39a1b331a96bee8c8afe5ae327164fe9e3970e70d791a3c8cc9f51e625050462",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p=1 -count=1 -v -timeout=3m ./internal/task/handlers ./internal/task/service ./internal/orchestrator ./internal/worktree -run '<targeted unarchive and branch-recovery test regex>'",
    "observed": "Attachment-read and branch-history-read failures returned an error before probing or writing checkout_branch.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log": "5b804f6915c0a2729f2ffc6dad15d1f791d6bec7d8e329f41225db39997acdeb"
    },
    "verdict": "pass",
    "resolution": "Rechecked the final implementation after correcting the recovery boundary and branch-history eligibility; this supersedes the earlier candidate receipt."
  },
  {
    "id": "branch-only-records",
    "attempt": 1,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "39a1b331a96bee8c8afe5ae327164fe9e3970e70d791a3c8cc9f51e625050462",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p=1 -count=1 -v -timeout=3m ./internal/task/handlers ./internal/task/service ./internal/orchestrator ./internal/worktree -run '<targeted unarchive and branch-recovery test regex>'",
    "observed": "SSH and local-executor branch-only rows without worktree_id produced no recovery result, no probe, and no checkout_branch write.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log": "5b804f6915c0a2729f2ffc6dad15d1f791d6bec7d8e329f41225db39997acdeb"
    },
    "verdict": "pass"
  },
  {
    "id": "local-adopted-worktree",
    "attempt": 1,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "39a1b331a96bee8c8afe5ae327164fe9e3970e70d791a3c8cc9f51e625050462",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p=1 -count=1 -v -timeout=3m ./internal/task/handlers ./internal/task/service ./internal/orchestrator ./internal/worktree -run '<targeted unarchive and branch-recovery test regex>'",
    "observed": "A local-executor row with a nonempty worktree_id was reported and wrote the recovered checkout branch.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log": "5b804f6915c0a2729f2ffc6dad15d1f791d6bec7d8e329f41225db39997acdeb"
    },
    "verdict": "pass"
  },
  {
    "id": "start-recovered",
    "attempt": 5,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "39a1b331a96bee8c8afe5ae327164fe9e3970e70d791a3c8cc9f51e625050462",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p=1 -count=1 -v -timeout=3m ./internal/task/handlers ./internal/task/service ./internal/orchestrator ./internal/worktree -run '<targeted unarchive and branch-recovery test regex>'",
    "observed": "Create and recreate used an unpublished recovered local branch, kept managed ownership through a second cycle, restored a compacted branch, and retained strict selected-remote-ref behavior for user-selected branches and PR snapshots.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log": "5b804f6915c0a2729f2ffc6dad15d1f791d6bec7d8e329f41225db39997acdeb"
    },
    "verdict": "pass",
    "resolution": "Rechecked the final implementation after correcting the recovery boundary and branch-history eligibility; this supersedes the earlier candidate receipt."
  },
  {
    "id": "statuses",
    "attempt": 8,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "3a3f86c736a931a0848fd9ba37a0c611843e1ece4574ddd84208955ef7a2ffb0",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p=1 -count=1 -v -timeout=3m ./internal/task/handlers ./internal/task/service ./internal/orchestrator ./internal/worktree -run '<targeted unarchive and branch-recovery test regex>'",
    "observed": "Local, remote-only, missing, changed, and canceled probes produced local, remote, missing, changed, and unknown statuses.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log": "5b804f6915c0a2729f2ffc6dad15d1f791d6bec7d8e329f41225db39997acdeb"
    },
    "verdict": "pass",
    "resolution": "Prettier normalized the work-order scenario JSON only; reusing the final verbose backend pass because production and test inputs are unchanged."
  },
  {
    "id": "multi-branch",
    "attempt": 8,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "3a3f86c736a931a0848fd9ba37a0c611843e1ece4574ddd84208955ef7a2ffb0",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p=1 -count=1 -v -timeout=3m ./internal/task/handlers ./internal/task/service ./internal/orchestrator ./internal/worktree -run '<targeted unarchive and branch-recovery test regex>'",
    "observed": "Recovery returned the newest record for each repository and recorded branch-slug identity, including separate branches for a multiply attached repository.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log": "5b804f6915c0a2729f2ffc6dad15d1f791d6bec7d8e329f41225db39997acdeb"
    },
    "verdict": "pass",
    "resolution": "Prettier normalized the work-order scenario JSON only; reusing the final verbose backend pass because production and test inputs are unchanged."
  },
  {
    "id": "write-back",
    "attempt": 8,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "3a3f86c736a931a0848fd9ba37a0c611843e1ece4574ddd84208955ef7a2ffb0",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p=1 -count=1 -v -timeout=3m ./internal/task/handlers ./internal/task/service ./internal/orchestrator ./internal/worktree -run '<targeted unarchive and branch-recovery test regex>'",
    "observed": "Only the newest singly attached local or remote branch was written to checkout_branch; missing, changed, unknown, and multiply attached branches were not written.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log": "5b804f6915c0a2729f2ffc6dad15d1f791d6bec7d8e329f41225db39997acdeb"
    },
    "verdict": "pass",
    "resolution": "Prettier normalized the work-order scenario JSON only; reusing the final verbose backend pass because production and test inputs are unchanged."
  },
  {
    "id": "base-branch",
    "attempt": 8,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "3a3f86c736a931a0848fd9ba37a0c611843e1ece4574ddd84208955ef7a2ffb0",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p=1 -count=1 -v -timeout=3m ./internal/task/handlers ./internal/task/service ./internal/orchestrator ./internal/worktree -run '<targeted unarchive and branch-recovery test regex>'",
    "observed": "Session recovery used the matching attachment base branch and did not infer one for an unmatched branch in a multiply attached repository.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log": "5b804f6915c0a2729f2ffc6dad15d1f791d6bec7d8e329f41225db39997acdeb"
    },
    "verdict": "pass",
    "resolution": "Prettier normalized the work-order scenario JSON only; reusing the final verbose backend pass because production and test inputs are unchanged."
  },
  {
    "id": "after-cleanup",
    "attempt": 6,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "3a3f86c736a931a0848fd9ba37a0c611843e1ece4574ddd84208955ef7a2ffb0",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p=1 -count=1 -v -timeout=3m ./internal/task/handlers ./internal/task/service ./internal/orchestrator ./internal/worktree -run '<targeted unarchive and branch-recovery test regex>'",
    "observed": "Real SQLite history after cleanup returned one result per attached repository; the newer branch identity and compacted recovery head were written back, and detached repositories were omitted.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log": "5b804f6915c0a2729f2ffc6dad15d1f791d6bec7d8e329f41225db39997acdeb"
    },
    "verdict": "pass",
    "resolution": "Prettier normalized the work-order scenario JSON only; reusing the final verbose backend pass because production and test inputs are unchanged."
  },
  {
    "id": "read-errors",
    "attempt": 3,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "3a3f86c736a931a0848fd9ba37a0c611843e1ece4574ddd84208955ef7a2ffb0",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p=1 -count=1 -v -timeout=3m ./internal/task/handlers ./internal/task/service ./internal/orchestrator ./internal/worktree -run '<targeted unarchive and branch-recovery test regex>'",
    "observed": "Attachment-read and branch-history-read failures returned an error before probing or writing checkout_branch.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log": "5b804f6915c0a2729f2ffc6dad15d1f791d6bec7d8e329f41225db39997acdeb"
    },
    "verdict": "pass",
    "resolution": "Prettier normalized the work-order scenario JSON only; reusing the final verbose backend pass because production and test inputs are unchanged."
  },
  {
    "id": "branch-only-records",
    "attempt": 2,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "3a3f86c736a931a0848fd9ba37a0c611843e1ece4574ddd84208955ef7a2ffb0",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p=1 -count=1 -v -timeout=3m ./internal/task/handlers ./internal/task/service ./internal/orchestrator ./internal/worktree -run '<targeted unarchive and branch-recovery test regex>'",
    "observed": "SSH and local-executor branch-only rows without worktree_id produced no recovery result, no probe, and no checkout_branch write.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log": "5b804f6915c0a2729f2ffc6dad15d1f791d6bec7d8e329f41225db39997acdeb"
    },
    "verdict": "pass",
    "resolution": "Prettier normalized the work-order scenario JSON only; reusing the final verbose backend pass because production and test inputs are unchanged."
  },
  {
    "id": "local-adopted-worktree",
    "attempt": 2,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "3a3f86c736a931a0848fd9ba37a0c611843e1ece4574ddd84208955ef7a2ffb0",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p=1 -count=1 -v -timeout=3m ./internal/task/handlers ./internal/task/service ./internal/orchestrator ./internal/worktree -run '<targeted unarchive and branch-recovery test regex>'",
    "observed": "A local-executor row with a nonempty worktree_id was reported and wrote the recovered checkout branch.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log": "5b804f6915c0a2729f2ffc6dad15d1f791d6bec7d8e329f41225db39997acdeb"
    },
    "verdict": "pass",
    "resolution": "Prettier normalized the work-order scenario JSON only; reusing the final verbose backend pass because production and test inputs are unchanged."
  },
  {
    "id": "start-recovered",
    "attempt": 6,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "3a3f86c736a931a0848fd9ba37a0c611843e1ece4574ddd84208955ef7a2ffb0",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p=1 -count=1 -v -timeout=3m ./internal/task/handlers ./internal/task/service ./internal/orchestrator ./internal/worktree -run '<targeted unarchive and branch-recovery test regex>'",
    "observed": "Create and recreate used an unpublished recovered local branch, kept managed ownership through a second cycle, restored a compacted branch, and retained strict selected-remote-ref behavior for user-selected branches and PR snapshots.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log": "5b804f6915c0a2729f2ffc6dad15d1f791d6bec7d8e329f41225db39997acdeb"
    },
    "verdict": "pass",
    "resolution": "Prettier normalized the work-order scenario JSON only; reusing the final verbose backend pass because production and test inputs are unchanged."
  }
]
```
