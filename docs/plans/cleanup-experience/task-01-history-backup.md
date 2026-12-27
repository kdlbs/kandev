---
id: "01-history-backup"
specification_version: 1
title: "Prepare history storage before backup"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-003
acceptance_criteria:
  - AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.3
system_design:
  - ../../specs/system-page/system-design/database-cleanup.md
---

# Task 01: Prepare history storage before backup

## Summary

Ensure the private history root exists on export. Exercise common Git backup, verification and restoration with a missing root and an unusable root.

## In scope

Ensure the private history root exists on export. Exercise common Git backup, verification and restoration with a missing root and an unusable root.

## Out of scope

No retention policy, schema or API changes. No web changes.

## Acceptance

- A first export restores without the original repository.
- A blocked root fails closed and leaves no pack.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/changes/git_history.go",
    "apps/backend/internal/task/changes/history_compaction.go",
    "apps/backend/internal/task/changes/history_compaction_test.go",
    "apps/backend/internal/system/cleanup/runner.go",
    "apps/backend/internal/system/cleanup/review_fixes_test.go",
    "apps/backend/internal/system/backups/retention_preparation.go"
  ],
  "scenarios": [
    {
      "id": "first-export",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.3"
      ],
      "owner": "01-history-backup",
      "setup": "Common Git fixture with a nonexistent child as history root",
      "action": "Publish and verify, remove fixture repository and restore",
      "expected": "Original Git content reads back and no temporary pack remains",
      "check": "TestHistoryCompactionBackupRestoresCommonSourceAfterRepositoryLoss",
      "surfaces": []
    },
    {
      "id": "blocked-export",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.3"
      ],
      "owner": "01-history-backup",
      "setup": "Regular file in place of root and eligible fixture data",
      "action": "Attempt export and a protected cleanup with failed preparation",
      "expected": "Retryable error, no listed snapshot, zero committed rows and original data intact",
      "check": "TestHistoryCompactionBackupBlockedRoot and TestApprovalReplay/failed backup blocks mutation",
      "surfaces": []
    }
  ]
}
```

## Verification

Record failing and passing test names, restored content and the failed run receipt. Nonvisual only.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/changes ./internal/system/cleanup -run 'TestHistoryCompactionBackup|TestApprovalReplay')
```

## Files likely touched

- `apps/backend/internal/task/changes/git_history.go`
- `apps/backend/internal/task/changes/history_compaction.go`
- `apps/backend/internal/task/changes/history_compaction_test.go`
- `apps/backend/internal/system/cleanup/runner.go`
- `apps/backend/internal/system/cleanup/review_fixes_test.go`
- `apps/backend/internal/system/backups/retention_preparation.go`

## Dependencies

None.

## Risks

A fixture using an existing temporary directory masks first use. A failed export must never authorize deletion.

## Parallelism

Independent within wave 1.

## Inputs

[Cleanup requirements](../../specs/system-page/requirements/database-cleanup.md) and [design](../../specs/system-page/system-design/database-cleanup.md). Reuse the fixtures listed above.

## Results

First-export and blocked-root regressions pass on the current working tree.
The RED run showed that a missing history root stopped common-source backup
publication, and an unconfigured root exported a 541-byte pack through the
system temporary directory. After `archivePack` began creating the configured
private root and rejecting an empty root, export, backup verification, source
repository removal, restore, and a read of the restored `+new` content passed.
The file-as-root case returns a retryable error and leaves no pack beside the
blocked root. The existing `TestApprovalReplay/failed backup blocks mutation`
case confirms cleanup keeps zero applied rows and both fixture payloads intact.

Verification passed:

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/changes ./internal/system/cleanup -run 'TestHistoryCompactionBackup|TestApprovalReplay' -count=1)
python3 scripts/verification_format.py apps/backend/internal/task/changes/git_history.go apps/backend/internal/task/changes/history_compaction_test.go
git diff --check
```

The focused RED command with the three backup regression names failed on the
missing-root publication and the unconfigured root returning a 541-byte pack
before production changes. The blocked file-root regression passed on the
original behavior because that path already failed closed.

```json
[
  {
    "id": "first-export",
    "attempt": 1,
    "revision": "0b859feca5c1d1e73233fca028958d0e922bd9e5",
    "digest": "eff4772d01626bf7de1b12f45cb4e769a7e66408f6d641cebfab38cfc42f2eaa",
    "observed": "With dirty git_history.go and history_compaction_test.go, the focused backup tests pass. Export creates a previously missing history root, and a retention backup restores readable +new content after the original repository is removed.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/01-history-backup.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/01-history-backup.md": "bacf4ab6a01eb22f67e3135c756f645986bcdc0eb30a3301d6ccb8435a0439fb"
    },
    "verdict": "pass"
  },
  {
    "id": "blocked-export",
    "attempt": 1,
    "revision": "0b859feca5c1d1e73233fca028958d0e922bd9e5",
    "digest": "eff4772d01626bf7de1b12f45cb4e769a7e66408f6d641cebfab38cfc42f2eaa",
    "observed": "With dirty git_history.go and history_compaction_test.go, a regular file in place of the history root returns a retryable error with no pack left beside it, and an unconfigured root is rejected. TestApprovalReplay's failed-backup case keeps zero rows applied and leaves both payloads unchanged.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/01-history-backup.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/01-history-backup.md": "bacf4ab6a01eb22f67e3135c756f645986bcdc0eb30a3301d6ccb8435a0439fb"
    },
    "verdict": "pass"
  },
  {
    "id": "first-export",
    "attempt": 2,
    "revision": "7f848f276260ce8f3970200d78dbd2e1b0c2d087",
    "digest": "c10ce609bc54f4285f162a8b1262d7025e7486b50fdd05fcb36b3aad9b26a5e4",
    "observed": "The current candidate passes the focused backup and approval replay regressions. Export and restore pass, failed backup blocks mutation, and the failed-backup case preserves zero applied rows and both fixture payloads.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-review-20261227/01-history-backup-review.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-review-20261227/01-history-backup-review.md": "f2ed7d2cc760b4a309be8c3b442174dca524e33066fcbc0137d69b45b18d43f0"
    },
    "verdict": "pass",
    "resolution": "Refreshed the implementation proof after the UI review fix so this attempt is bound to the current candidate and current work-order digest."
  },
  {
    "id": "blocked-export",
    "attempt": 2,
    "revision": "7f848f276260ce8f3970200d78dbd2e1b0c2d087",
    "digest": "c10ce609bc54f4285f162a8b1262d7025e7486b50fdd05fcb36b3aad9b26a5e4",
    "observed": "A file occupying the configured history root returns a retryable error without a pack beside it; an unconfigured root is rejected. Failed backup keeps the cleanup row count at zero and the fixture payloads intact.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-review-20261227/01-history-backup-review.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-review-20261227/01-history-backup-review.md": "f2ed7d2cc760b4a309be8c3b442174dca524e33066fcbc0137d69b45b18d43f0"
    },
    "verdict": "pass",
    "resolution": "Refreshed the implementation proof after the UI review fix so this attempt is bound to the current candidate and current work-order digest."
  }
]
```
