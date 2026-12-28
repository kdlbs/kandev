---
id: "01-shared-packs"
specification_version: 1
title: "Back up each repository once"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-003
acceptance_criteria:
  - AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.3
  - AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.4
system_design:
  - ../../specs/system-page/system-design/database-cleanup.md
---

# Task 01: Back up each repository once

## Summary

Store retained Git content as one pack per repository, so the backup completes on large repositories with many turns. Report content that was already gone, and leave nothing behind on failure.

## In scope

- Repository grouping, tree-closure listing, streamed packs and manifest version 3.
- Version 2 verify and restore, and pack-level verify and restore for version 3.
- Endpoint check before the database copy and an unavailable count in the receipt and run status.
- Staged sidecar publication and a capacity check that includes repository content.

## Out of scope

Web changes, retention rules, Import limits and removing side files left by earlier runs.

## Acceptance

- Turns whose separate packs would exceed 32 MiB back up, verify and restore after the original repository is removed. Shared content is stored once.
- A turn with missing commits is counted and does not block. An unreadable repository still fails before the database copy.
- Every failure leaves the backups folder exactly as it was.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/changes/git_history.go",
    "apps/backend/internal/task/changes/history_compaction.go",
    "apps/backend/internal/task/changes/history_backup_pack.go",
    "apps/backend/internal/task/changes/history_backup_pack_test.go",
    "apps/backend/internal/task/changes/history_retention_size_test.go",
    "apps/backend/internal/task/changes/history_compaction_test.go",
    ".changelog/pr-6366.json",
    "apps/backend/internal/system/backups/retention_preparation.go",
    "apps/backend/internal/system/backups/retention_sources_test.go",
    "apps/backend/internal/system/backups/store.go",
    "apps/backend/internal/system/system.go",
    "apps/backend/internal/system/cleanup/runner.go",
    "apps/backend/internal/system/cleanup/service.go",
    "apps/backend/internal/system/cleanup/schedule.go",
    "apps/backend/internal/system/cleanup/scheduled_run.go",
    "apps/backend/internal/task/changes/git_history_read.go",
    "apps/backend/internal/system/cleanup/types.go",
    "apps/backend/internal/system/cleanup/runner_test.go"
  ],
  "scenarios": [
    {
      "id": "large-shared-history",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.4"
      ],
      "setup": "Repository with more than 32 MiB of incompressible files and three turns sharing most content, plus a second repository",
      "action": "Publish, verify, delete the source repositories and restore",
      "expected": "Two packs, total size near one copy of the content, and every turn reads back its original diff",
      "check": "TestHistoryBackupSharesOnePackPerRepository",
      "risk": "high",
      "cadence": "early",
      "surfaces": [],
      "owner": "01-shared-packs"
    },
    {
      "id": "missing-content",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.4"
      ],
      "setup": "One turn with deleted endpoint commits, one with an incomplete tree and one intact turn; separately an unreadable repository",
      "action": "Prepare a backup in each setup",
      "expected": "The first succeeds with two unavailable turns and rejects a manifest that omits them; the second fails before any database copy",
      "check": "TestHistoryBackupReportsMissingContent and TestHistoryBackupRejectsUnreadableRepository",
      "surfaces": [],
      "owner": "01-shared-packs"
    },
    {
      "id": "version-two",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.4"
      ],
      "setup": "Version 2 sidecar fixture",
      "action": "Verify and restore it",
      "expected": "Original content reads back",
      "check": "TestHistoryBackupRestoresVersionTwo",
      "surfaces": [],
      "owner": "01-shared-packs"
    },
    {
      "id": "clean-failure",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.3"
      ],
      "setup": "Snapshot in WAL mode and a source publisher that fails after opening it; separately too little free space for repository content",
      "action": "Create a retention backup and start a cleanup run",
      "expected": "Backups folder unchanged, no rows removed, and insufficient_space reported before copying",
      "check": "TestRetentionBackupFailureLeavesNoFiles and the repository-content capacity case in runner_test.go",
      "surfaces": [],
      "owner": "01-shared-packs"
    }
  ]
}
```

## Verification

Highest risk: a backup that verifies but cannot restore. The first scenario deletes the source repositories before reading content back.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/task/changes -run 'History')
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/system/backups ./internal/system/cleanup)
bash scripts/lint-go-changed $(git diff --name-only origin/main -- 'apps/backend/*.go')
```

Before delivery, time packing and verification against a scratch copy of the largest local repository. Never run it against live backups or the live database.

## Files likely touched

- `apps/backend/internal/task/changes/git_history.go`
- `apps/backend/internal/task/changes/history_compaction.go`
- `apps/backend/internal/task/changes/history_backup_pack.go`
- `apps/backend/internal/task/changes/history_backup_pack_test.go`
- `apps/backend/internal/task/changes/history_retention_size_test.go`
- `apps/backend/internal/task/changes/history_compaction_test.go`
- `.changelog/pr-6366.json`
- `apps/backend/internal/system/backups/retention_preparation.go`
- `apps/backend/internal/system/backups/retention_sources_test.go`
- `apps/backend/internal/system/backups/store.go`
- `apps/backend/internal/system/system.go`
- `apps/backend/internal/system/cleanup/runner.go`
- `apps/backend/internal/system/cleanup/service.go`
- `apps/backend/internal/system/cleanup/schedule.go`
- `apps/backend/internal/system/cleanup/scheduled_run.go`
- `apps/backend/internal/task/changes/git_history_read.go`
- `apps/backend/internal/system/cleanup/types.go`
- `apps/backend/internal/system/cleanup/runner_test.go`

## Dependencies

None.

## Risks

- `git rev-list` over hundreds of trees took from 7 to 69 seconds in measurements, so the per-repository deadline must allow for slow disks.
- Restored history can exceed the 1 GiB archive limit, which then refuses new archives. Restore must log this.

## Parallelism

`sequential`

## Inputs

- [Shared repository packs](../../specs/system-page/system-design/database-cleanup.md#shared-repository-packs)
- Existing restore fixture `TestHistoryCompactionBackupRestoresCommonSourceAfterRepositoryLoss`.

## Results

Done on 2026-12-28.

- `go test -tags fts5` passes for `./internal/task/changes -run History`, `./internal/system/backups` and `./internal/system/cleanup`. The full `internal/task/changes` and `internal/system/...` packages also pass.
- `scripts/lint-go-changed` on the changed Go files reports no issues.
- A code review then found three defects, now fixed with tests: identical repository copies listed one pack twice, a sidecar was first verified after publication, and backend archives counted twice against free space.
- Removed two tests that only covered the deleted per-turn `ExportPackAt`.
- In `internal/backendapp`, the cleanup, backup, history and retention tests pass. The two usage-history toggle tests need an environment without Kandev agent variables. The whole package did not finish locally.
- Timing on scratch copies of the two largest repositories, using the retained turn commits (1,537 of 1,610 turns): 51 s for 921 turns (213 MB) and 34 s for 616 turns (338 MB), then 12 s to verify both. One turn was reported as unavailable.

```json
[
  {
    "id": "large-shared-history",
    "attempt": 1,
    "observed": "Two packs for four turns over more than 32 MiB of shared content; every turn read back after the sources were deleted.",
    "revision": "54634b9a5260fe437c326025fc08a8fb5cdcfbef + uncommitted changes",
    "digest": "e94206200e10b64e50e755dbb8f4e943e9ac91ca1655b87f1ced76127f79788b",
    "verdict": "pass",
    "evidence": [
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence/go-history.log"
    ],
    "sha256": {
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence/go-history.log": "228fcf20876e41d8a562fe28e0a8e03ebcd3d4e876c6db13b91e37348b4af5ff"
    }
  },
  {
    "id": "missing-content",
    "attempt": 1,
    "observed": "Two damaged turns reported unavailable and a manifest omitting them rejected; an unreadable repository failed the early check and publication.",
    "revision": "54634b9a5260fe437c326025fc08a8fb5cdcfbef + uncommitted changes",
    "digest": "e94206200e10b64e50e755dbb8f4e943e9ac91ca1655b87f1ced76127f79788b",
    "verdict": "pass",
    "evidence": [
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence/go-history.log",
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence/go-system.log"
    ],
    "sha256": {
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence/go-history.log": "228fcf20876e41d8a562fe28e0a8e03ebcd3d4e876c6db13b91e37348b4af5ff",
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence/go-system.log": "511826ac3b7c42878ad8a1af4c5fdec9966da2a0aebb828ee03e3f75e635acef"
    }
  },
  {
    "id": "version-two",
    "attempt": 1,
    "observed": "The version 2 sidecar restored and its refs verified.",
    "revision": "54634b9a5260fe437c326025fc08a8fb5cdcfbef + uncommitted changes",
    "digest": "e94206200e10b64e50e755dbb8f4e943e9ac91ca1655b87f1ced76127f79788b",
    "verdict": "pass",
    "evidence": [
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence/go-history.log"
    ],
    "sha256": {
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence/go-history.log": "228fcf20876e41d8a562fe28e0a8e03ebcd3d4e876c6db13b91e37348b4af5ff"
    }
  },
  {
    "id": "clean-failure",
    "attempt": 1,
    "observed": "A failed backup left the folder empty; a run short of space reported insufficient_space without copying or removing rows.",
    "revision": "54634b9a5260fe437c326025fc08a8fb5cdcfbef + uncommitted changes",
    "digest": "e94206200e10b64e50e755dbb8f4e943e9ac91ca1655b87f1ced76127f79788b",
    "verdict": "pass",
    "evidence": [
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence/go-system.log"
    ],
    "sha256": {
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence/go-system.log": "511826ac3b7c42878ad8a1af4c5fdec9966da2a0aebb828ee03e3f75e635acef"
    }
  },
  {
    "id": "large-shared-history",
    "attempt": 2,
    "resolution": "Rerun after fixing four code review findings.",
    "observed": "Two packs for four turns over more than 32 MiB of shared content; every turn read back after the sources were deleted.",
    "revision": "54634b9a5260fe437c326025fc08a8fb5cdcfbef + uncommitted changes",
    "digest": "fc69bcc5d3d43e93b506a53bae716b1c3deac4dc84c17b761d1e67059098b0d2",
    "verdict": "pass",
    "evidence": [
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence-2/go-history.log"
    ],
    "sha256": {
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence-2/go-history.log": "c27ab315872a56a4b0b16c359da9f08ffc4e60afc5f0dd8633886d673f43de16"
    }
  },
  {
    "id": "missing-content",
    "attempt": 2,
    "resolution": "Rerun after fixing four code review findings.",
    "observed": "Two damaged turns reported unavailable and a manifest omitting them rejected; an unreadable repository failed the early check and publication.",
    "revision": "54634b9a5260fe437c326025fc08a8fb5cdcfbef + uncommitted changes",
    "digest": "fc69bcc5d3d43e93b506a53bae716b1c3deac4dc84c17b761d1e67059098b0d2",
    "verdict": "pass",
    "evidence": [
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence-2/go-history.log",
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence-2/go-system.log"
    ],
    "sha256": {
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence-2/go-history.log": "c27ab315872a56a4b0b16c359da9f08ffc4e60afc5f0dd8633886d673f43de16",
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence-2/go-system.log": "29c3642e5c45a5e9ea22c59aa2ebbf17ea9b5799948c2f2aef3da83425230fc0"
    }
  },
  {
    "id": "version-two",
    "attempt": 2,
    "resolution": "Rerun after fixing four code review findings.",
    "observed": "The version 2 sidecar restored and its refs verified.",
    "revision": "54634b9a5260fe437c326025fc08a8fb5cdcfbef + uncommitted changes",
    "digest": "fc69bcc5d3d43e93b506a53bae716b1c3deac4dc84c17b761d1e67059098b0d2",
    "verdict": "pass",
    "evidence": [
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence-2/go-history.log"
    ],
    "sha256": {
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence-2/go-history.log": "c27ab315872a56a4b0b16c359da9f08ffc4e60afc5f0dd8633886d673f43de16"
    }
  },
  {
    "id": "clean-failure",
    "attempt": 2,
    "resolution": "Rerun after fixing four code review findings.",
    "observed": "A failed backup left the folder empty; a run short of space reported insufficient_space without copying or removing rows.",
    "revision": "54634b9a5260fe437c326025fc08a8fb5cdcfbef + uncommitted changes",
    "digest": "fc69bcc5d3d43e93b506a53bae716b1c3deac4dc84c17b761d1e67059098b0d2",
    "verdict": "pass",
    "evidence": [
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence-2/go-system.log"
    ],
    "sha256": {
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence-2/go-system.log": "29c3642e5c45a5e9ea22c59aa2ebbf17ea9b5799948c2f2aef3da83425230fc0"
    }
  },
  {
    "id": "large-shared-history",
    "attempt": 3,
    "resolution": "Rerun after fixing the delta-expanded space estimate found in PR review.",
    "observed": "Two packs for four turns over more than 32 MiB of shared content; every turn read back after the sources were deleted. The capacity estimate bounds a pack whose delta base lies outside the retained set.",
    "revision": "e55da5c62264c040d9a12a51755c41f9288ad97f + uncommitted changes",
    "digest": "f6968265423da391e92649a8243199e5215e8c3d5e0e49ac059361137a6c7ea6",
    "verdict": "pass",
    "evidence": [
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence-2/go-history.log"
    ],
    "sha256": {
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence-2/go-history.log": "3cf7899c9ccccf72378646aeae09b1d8ae6423606e845259e498faaed97977ae"
    }
  },
  {
    "id": "missing-content",
    "attempt": 3,
    "resolution": "Rerun after fixing the delta-expanded space estimate found in PR review.",
    "observed": "Two damaged turns reported unavailable and a manifest omitting them rejected; an unreadable repository failed the early check and publication.",
    "revision": "e55da5c62264c040d9a12a51755c41f9288ad97f + uncommitted changes",
    "digest": "f6968265423da391e92649a8243199e5215e8c3d5e0e49ac059361137a6c7ea6",
    "verdict": "pass",
    "evidence": [
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence-2/go-history.log",
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence-2/go-system.log"
    ],
    "sha256": {
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence-2/go-history.log": "3cf7899c9ccccf72378646aeae09b1d8ae6423606e845259e498faaed97977ae",
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence-2/go-system.log": "4cd84a2454f26fc91a7fa9fe8df3d9fcd0d97b46c53b5c699c9b68deacd127fd"
    }
  },
  {
    "id": "version-two",
    "attempt": 3,
    "resolution": "Rerun after fixing the delta-expanded space estimate found in PR review.",
    "observed": "The version 2 sidecar restored and its refs verified.",
    "revision": "e55da5c62264c040d9a12a51755c41f9288ad97f + uncommitted changes",
    "digest": "f6968265423da391e92649a8243199e5215e8c3d5e0e49ac059361137a6c7ea6",
    "verdict": "pass",
    "evidence": [
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence-2/go-history.log"
    ],
    "sha256": {
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence-2/go-history.log": "3cf7899c9ccccf72378646aeae09b1d8ae6423606e845259e498faaed97977ae"
    }
  },
  {
    "id": "clean-failure",
    "attempt": 3,
    "resolution": "Rerun after fixing the delta-expanded space estimate found in PR review.",
    "observed": "A failed backup left the folder empty; a run short of space reported insufficient_space without copying or removing rows.",
    "revision": "e55da5c62264c040d9a12a51755c41f9288ad97f + uncommitted changes",
    "digest": "f6968265423da391e92649a8243199e5215e8c3d5e0e49ac059361137a6c7ea6",
    "verdict": "pass",
    "evidence": [
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence-2/go-system.log"
    ],
    "sha256": {
      "/root/.kandev/tasks/i-merged-a-recent-pr_d7maezla/kandev/apps/web/.pr-assets/cleanup-evidence-2/go-system.log": "4cd84a2454f26fc91a7fa9fe8df3d9fcd0d97b46c53b5c699c9b68deacd127fd"
    }
  }
]
```
