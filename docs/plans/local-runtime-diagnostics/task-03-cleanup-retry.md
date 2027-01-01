---
id: "03-cleanup-retry"
specification_version: 1
title: "Respect durable conflict deadlines"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-TASKS-LOCAL-RUNTIME-001
acceptance_criteria:
  - AC-TASKS-LOCAL-RUNTIME-001.3
system_design:
  - ../../specs/tasks/system-design/local-runtime-diagnostics.md
---

# Task 03: Respect durable conflict deadlines

## Summary

No early claim or unsafe deletion occurs. Each due conflict retains one scheduled retry and reports the comparison and safe inspection action. Current ownership permits recovery and stale claims cannot mutate it.

## In scope

Trace startup and scheduled claims against next attempt time. Preserve the existing twelve-hour cap for critical cascades without consent and bounded behavior elsewhere. Reuse typed inspection fields for directory identity. Keep first or changed conflicts visible and consolidate duplicate reports within one attempt.

## Out of scope

Live instance mutations, global timeout increases and unrelated refactors.

## Acceptance

- AC-TASKS-LOCAL-RUNTIME-001.3 must hold under the scenario below.
- Preserve the negative control and record the before and after results.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/service/resource_cleanup_archive_runtime_test.go",
    "apps/backend/internal/task/service/resource_cleanup_jobs.go",
    "apps/backend/internal/task/service/resource_cleanup_unverified.go",
    "apps/backend/internal/task/service/resource_cleanup_inspection_test.go",
    "apps/backend/internal/task/service/resource_cleanup_conflicts_test.go",
    "apps/backend/internal/task/repository/interface.go",
    "apps/backend/internal/task/repository/sqlite/resource_cleanup.go",
    "apps/backend/internal/task/repository/sqlite/resource_cleanup_test.go",
    "apps/backend/internal/worktree/manager_cleanup_audit.go",
    "apps/backend/internal/worktree/manager_cleanup_taskdir.go",
    "apps/backend/internal/worktree/manager_archive_taskdir_test.go",
    "apps/backend/internal/task/service/resource_cleanup_archive_inspection_test.go"
  ],
  "scenarios": [
    {
      "id": "cleanup-retry",
      "ac": [
        "AC-TASKS-LOCAL-RUNTIME-001.3"
      ],
      "owner": "03-cleanup-retry",
      "setup": "Seed competing registration, changed commit and replaced task directory jobs past the normal retry schedule",
      "action": "Restart twice before the stored deadline, advance a fake clock to expiry, then repair ownership and replay a stale claim",
      "expected": "No early claim or unsafe deletion occurs. Each due conflict retains one scheduled retry and reports the comparison and safe inspection action. Current ownership permits recovery and stale claims cannot mutate it.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestArchiveInspectionFailureKeepsDirectory|TestArchiveReclaimPreservesCheckoutAfterOwnerStopFails|TestArchiveTaskDirectoryRetriesAfterRestart|TestCleanupConflictDeadline|TestCleanupConflictDiagnosticsIncludeTaskDirectoryIdentity|TestCleanupConflictsExposeEveryAffectedResource|TestCleanupConflictRetainsCascadeRetryAcrossRestart|TestTaskLifecycleCleanup_MissingWorktree_ReplacementCheckoutStaysRetryable' ./internal/task/service)\n(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestCleanupTaskDirectoryIdentityConflictIsTyped|TestCleanupTaskDirectoryOwnerConflictIsTyped|TestCleanupTaskDirectoryIdentityAndNoFollow|TestCleanupConflictsExposeEveryAffectedResource|TestCleanupWorktrees_RefusesUnrelatedReplacementAtRecordedPath' ./internal/worktree)\n(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestMarkTaskResourceCleanupJobRunningAtRequiresDueRetry|TestTaskResourceCleanupJobClaimAndRetry|TestListDueTaskResourceCleanupJobsIncludesOnlyDueWaitingForClean' ./internal/task/repository/sqlite)",
      "surfaces": []
    }
  ]
}
```

## Verification

For archive and reclaim retries, drive each job at its stored deadline and verify the stopped owner’s checkout is reclaimed only after the archive job captures its manifest.

Seed competing registration, changed commit and replaced task directory jobs past the normal retry schedule. Restart twice before the stored deadline, advance a fake clock to expiry, then repair ownership and replay a stale claim. No early claim or unsafe deletion occurs. Each due conflict retains one scheduled retry and reports the comparison and safe inspection action. Current ownership permits recovery and stale claims cannot mutate it.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestArchiveInspectionFailureKeepsDirectory|TestArchiveReclaimPreservesCheckoutAfterOwnerStopFails|TestArchiveTaskDirectoryRetriesAfterRestart|TestCleanupConflictDeadline|TestCleanupConflictDiagnosticsIncludeTaskDirectoryIdentity|TestCleanupConflictsExposeEveryAffectedResource|TestCleanupConflictRetainsCascadeRetryAcrossRestart|TestTaskLifecycleCleanup_MissingWorktree_ReplacementCheckoutStaysRetryable' ./internal/task/service)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestCleanupTaskDirectoryIdentityConflictIsTyped|TestCleanupTaskDirectoryOwnerConflictIsTyped|TestCleanupTaskDirectoryIdentityAndNoFollow|TestCleanupConflictsExposeEveryAffectedResource|TestCleanupWorktrees_RefusesUnrelatedReplacementAtRecordedPath' ./internal/worktree)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestMarkTaskResourceCleanupJobRunningAtRequiresDueRetry|TestTaskResourceCleanupJobClaimAndRetry|TestListDueTaskResourceCleanupJobsIncludesOnlyDueWaitingForClean' ./internal/task/repository/sqlite)
```

Save the failing baseline and passing assertions. Verify at the service boundary. No rendered surface changes. Confirm the named tests execute. Record any new inputs before collecting final evidence.

## Files likely touched

- `apps/backend/internal/task/service/resource_cleanup_archive_inspection_test.go`
- `apps/backend/internal/task/service/resource_cleanup_jobs.go`
- `apps/backend/internal/task/service/resource_cleanup_unverified.go`
- `apps/backend/internal/task/service/resource_cleanup_inspection_test.go`
- `apps/backend/internal/task/service/resource_cleanup_conflicts_test.go`
- `apps/backend/internal/task/repository/interface.go`
- `apps/backend/internal/task/repository/sqlite/resource_cleanup.go`
- `apps/backend/internal/task/repository/sqlite/resource_cleanup_test.go`
- `apps/backend/internal/worktree/manager_cleanup_audit.go`
- `apps/backend/internal/worktree/manager_cleanup_taskdir.go`
- `apps/backend/internal/worktree/manager_archive_taskdir_test.go`

## Dependencies

None.

## Risks

Deleting a replacement directory after restart. Exercise the paired failure case before accepting the change.

## Parallelism

Independent. Run managed browser projects sequentially.

## Inputs

[REQ-TASKS-LOCAL-RUNTIME-001](../../specs/tasks/requirements/local-runtime-diagnostics.md) and [control flow](../../specs/tasks/system-design/local-runtime-diagnostics.md).

## Results

```json
[
  {
    "id": "cleanup-retry",
    "attempt": 1,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e (HEAD; dirty worktree before cleanup-deadline fix)",
    "digest": "5085efd60e8389042506e73c566f05974265f2caad72e54484321ceec2e7c68f",
    "observed": "The baseline regression failed because a restart claimed a retry before its stored deadline, incrementing Attempts from 3 to 4 and moving NextAttemptAt forward. The fixture and failure are retained.",
    "evidence": [
      ".local-proof/03/baseline-red_test.go",
      ".local-proof/03/backend-baseline-red-second.log"
    ],
    "sha256": {
      ".local-proof/03/baseline-red_test.go": "4faf234181944e54ec2c71d1badb01dac63b3b59c21507192afd3bd9989b6155",
      ".local-proof/03/backend-baseline-red-second.log": "3fead0ec385bc688fda538ca29782629ed70f107dd2f668b6a937b2596ff52e9"
    },
    "verdict": "fail",
    "resolution": "Claims now use an explicit current-time cutoff and only claim due retries. Startup reconciliation no longer uses its stale prepared-job cutoff for general due work."
  },
  {
    "id": "cleanup-retry",
    "attempt": 2,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e (HEAD; dirty worktree before typed task-directory diagnostics)",
    "digest": "5085efd60e8389042506e73c566f05974265f2caad72e54484321ceec2e7c68f",
    "observed": "The replacement-directory identity test failed because the cleanup error did not expose a typed inspection diagnostic with a comparison and safe action.",
    "evidence": [
      ".local-proof/03/taskdir-typed-red.log"
    ],
    "sha256": {
      ".local-proof/03/taskdir-typed-red.log": "9eec8acab974f3bf71fb799831605631964f0f88dc8ac9fff8b894f77389211c"
    },
    "verdict": "fail",
    "resolution": "Replacement identity and owner conflicts now return bounded typed inspection fields without exposing filesystem paths; service and worktree tests cover the diagnostic and deletion boundary."
  },
  {
    "id": "cleanup-retry",
    "attempt": 3,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e (HEAD; current dirty worktree includes the declared 03 inputs)",
    "digest": "5085efd60e8389042506e73c566f05974265f2caad72e54484321ceec2e7c68f",
    "observed": "All three declared checks passed: service tests verified no restart claim before the due deadline, one scheduled due retry, diagnostic comparison/action, recovery, and stale completion isolation; worktree tests verified typed identity/owner conflicts and refusal to delete an unrelated replacement; SQLite tests verified the atomic due-time claim. The exact commands are the three commands in Verification.",
    "evidence": [
      ".local-proof/03/backend-service-final.log",
      ".local-proof/03/backend-worktree-final.log",
      ".local-proof/03/backend-sqlite-final.log"
    ],
    "sha256": {
      ".local-proof/03/backend-service-final.log": "c6b2331c3adee8c1a17720ac0deb7213f73d8b9dcdc641d72a91c4b615e038bc",
      ".local-proof/03/backend-worktree-final.log": "37722b6fc14fb1592194b35bb3db791ab934e07b5fd2df4919ff3295fa47afd4",
      ".local-proof/03/backend-sqlite-final.log": "827f20fead45d6a783d93ebdf444500aea99735b6c1cc1020cbe7a0646138322"
    },
    "verdict": "pass",
    "resolution": "The two failures identified the deadline and typed-diagnostic gaps; the final focused service, worktree, and SQLite checks pass with the due-time claim and safe typed inspection behavior."
  },
  {
    "id": "cleanup-retry",
    "attempt": 4,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e (HEAD; dirty worktree includes the declared 03 inputs after complexity refactor)",
    "digest": "89360fea5def46398c41d5e5dbd17bcfb5619e00839d31e32d3164c48075e8cb",
    "observed": "After extracting the claimed-job stages to meet the Go complexity limit, the service, worktree, and SQLite checks passed again. They confirm no retry is claimed before its deadline, due conflicts retain one retry with typed inspection details, safe ownership recovery succeeds, and stale completions cannot mutate the current owner. Changed-Go lint reported zero issues.",
    "evidence": [
      ".local-proof/03/backend-service-final-refactor.log",
      ".local-proof/03/backend-worktree-final-refactor.log",
      ".local-proof/03/backend-sqlite-final-refactor.log",
      ".local-proof/02/lint-go-changed-final.log"
    ],
    "sha256": {
      ".local-proof/03/backend-service-final-refactor.log": "7891afd5e138084820d97287221ea3a80ffccf545e31c0d90bf8be4d76966a96",
      ".local-proof/03/backend-worktree-final-refactor.log": "56c77eff9f7ff1d9b23d0804de4e5bed002dcb1dbe4d84e46017eebbcc10469d",
      ".local-proof/03/backend-sqlite-final-refactor.log": "c18e60e392eaefce24daa4d554aa5043998bf9240cd3b461189e279c9397e84f",
      ".local-proof/02/lint-go-changed-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "The prior pass became stale when the service function was decomposed for complexity. The re-run covers the current declared inputs and includes the changed-Go lint result."
  },
  {
    "id": "cleanup-retry",
    "attempt": 5,
    "revision": "6b7d24416e517aa8f067a2af304a576becd210ef",
    "digest": "bef3cf6b773acf1e378fcfc9292a2b009898d883d5166b5e481783e4ae46862e",
    "observed": "Both early and due claims and the directory restart case passed with a physical macOS temp root.",
    "evidence": [
      ".local-proof/final/03.log"
    ],
    "sha256": {
      ".local-proof/final/03.log": "30249b64aa62cdacd44f1b35466da0876efad07e780db6da272f784aa1dec691"
    },
    "verdict": "pass",
    "resolution": "Rechecked after integrating main and addressing PR review findings."
  },
  {
    "id": "cleanup-retry",
    "attempt": 6,
    "revision": "a276b623edfac14e6ed09f595a68430cb044b127",
    "digest": "ee1a0d9e8187ba7b515ebc12be13d3835472dae2455bcb524e8cd996436eb220",
    "observed": "The failing archive and reclaim integration test passed at the recorded retry deadlines. The archive job remained unclaimed before the deadline and captured a manifest once due. Reclaim then removed the stopped owner\u2019s checkout. The broader cleanup checks also passed.",
    "evidence": [
      ".local-proof/fixup/03.log"
    ],
    "sha256": {
      ".local-proof/fixup/03.log": "9aeca89963f3bce04e71675943b268696d2fe2f77207747af4649435d6d4bba3"
    },
    "verdict": "pass",
    "resolution": "Verified the CI and review fixes."
  }
]
```
