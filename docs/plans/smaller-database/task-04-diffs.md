---
id: "04-diffs"
specification_version: 1
title: "Compress saved diffs of quiet tasks"
status: done
wave: 2
depends_on: 
  - "03-indexes"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-RETAINED-DETAIL-STORAGE-001
acceptance_criteria:
  - AC-TASKS-RETAINED-DETAIL-STORAGE-001.1
  - AC-TASKS-RETAINED-DETAIL-STORAGE-001.2
  - AC-TASKS-RETAINED-DETAIL-STORAGE-001.3
  - AC-TASKS-RETAINED-DETAIL-STORAGE-001.4
system_design:
  - ../../specs/tasks/system-design/retained-detail-storage.md
---

# Task 04: Compress saved diffs of quiet tasks

## Summary

Add the background worker and use it to compress archive diffs. Reads return the original diff, and statistics keep their readable summary.

## In scope

- The packed column, its checked decoder and the summary form.
- The session record table, eligibility, batch limits, pauses and shutdown.
- Storage statistics and store conformance for the new schema.

## Out of scope

- Command output, which task 05 owns.
- Compression on PostgreSQL. Its schema and reads stay compatible.

## Acceptance

- Every diff reader returns the original object, and line-change statistics match.
- Active and recent work stays unchanged, also when it resumes during a batch.
- A kill leaves each row complete, and restart continues without a full message scan.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/analytics/repository/sqlite/stats.go",
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/maintenance/report.go",
    "apps/backend/internal/persistence/requiredstores/catalog.go",
    "apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json",
    "apps/backend/internal/system/cleanup/service_status.go",
    "apps/backend/internal/system/database/stats_scanner.go",
    "apps/backend/internal/system/database/stats_scanner_test.go",
    "apps/backend/internal/system/database/stats_test.go",
    "apps/backend/internal/system/system.go",
    "apps/backend/internal/task/detailpacking/worker.go",
    "apps/backend/internal/task/detailpacking/worker_lifecycle_test.go",
    "apps/backend/internal/task/detailpacking/worker_test.go",
    "apps/backend/internal/task/models/detail_packing.go",
    "apps/backend/internal/task/repository/sqlite/base.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/task/repository/sqlite/cleanup_preview_scanners.go",
    "apps/backend/internal/task/repository/sqlite/detail_pack_store.go",
    "apps/backend/internal/task/repository/sqlite/detail_pack_store_test.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshot_digest.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshot_environment_migration.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshot_pack.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshot_pack_cleanup_test.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshot_pack_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshot_pack_test.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshots.go",
    "apps/backend/internal/task/repository/sqlite/task_status_summary.go",
    "docs/decisions/2026-12-30-compress-quiet-task-detail.md"
  ],
  "scenarios": [
    {
      "id": "diff-content",
      "ac": [
        "AC-TASKS-RETAINED-DETAIL-STORAGE-001.1",
        "AC-TASKS-RETAINED-DETAIL-STORAGE-001.2"
      ],
      "owner": "04-diffs",
      "setup": "Store archive diffs for quiet, active, queued and recent tasks, with multi-repository and empty diffs.",
      "action": "Run the worker to idle and read each diff, status list and statistic.",
      "expected": "Quiet diffs use less space and read back equal. Other rows are byte-identical. Statistics, ranks and activity times match.",
      "check": "TestDetailPackingDiffContent and TestPackedGitSnapshotPostgresRead",
      "surfaces": []
    },
    {
      "id": "diff-recovery",
      "ac": [
        "AC-TASKS-RETAINED-DETAIL-STORAGE-001.3"
      ],
      "owner": "04-diffs",
      "setup": "Use a subprocess that stops before and after a batch commit, and a damaged packed value.",
      "action": "Restart, finish the work and read the damaged row.",
      "expected": "Each row is complete in one form, work resumes, and the damaged row returns an error.",
      "check": "TestDetailPackingCrash and TestPackedGitSnapshotCorrupt",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "worker-yield",
      "ac": [
        "AC-TASKS-RETAINED-DETAIL-STORAGE-001.4"
      ],
      "owner": "04-diffs",
      "setup": "Queue many rows with concurrent writers, then start an estimate, a cleanup, a backup, a shrink and a restore.",
      "action": "Observe the worker, end each operation and stop the backend during a batch.",
      "expected": "Writers proceed between batches. The worker waits for each operation and an open estimate. Shutdown joins it.",
      "check": "TestDetailPackingYieldsAndPauses",
      "surfaces": []
    }
  ]
}
```

## Verification

The most likely failure is a diff reader that bypasses the decoder and shows a file without hunks. Search every read of `files` and list the result here.

```bash
cd apps/backend
: "${KANDEV_TEST_POSTGRES_DSN:?set it to a disposable PostgreSQL database}"
go test -trimpath -race ./internal/task/detailpacking -count=1
go test -trimpath -race ./internal/task/repository/sqlite -run 'GitSnapshot|DetailPack|Environment' -count=1
go test -trimpath -race ./internal/system/database ./internal/system/cleanup ./internal/analytics/repository/sqlite -count=1
go test -trimpath -race ./internal/persistence/storeconformance ./internal/persistence/requiredstores -count=1
go run ./cmd/sqlguard ./internal
```

## Files likely touched

- `apps/backend/internal/analytics/repository/sqlite/stats.go`
- `apps/backend/internal/backendapp/main.go`
- `apps/backend/internal/maintenance/report.go`
- `apps/backend/internal/persistence/requiredstores/catalog.go`
- `apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json`
- `apps/backend/internal/system/cleanup/service_status.go`
- `apps/backend/internal/system/database/stats_scanner.go`
- `apps/backend/internal/system/database/stats_scanner_test.go`
- `apps/backend/internal/system/database/stats_test.go`
- `apps/backend/internal/system/system.go`
- `apps/backend/internal/task/detailpacking/worker.go`
- `apps/backend/internal/task/detailpacking/worker_lifecycle_test.go`
- `apps/backend/internal/task/detailpacking/worker_test.go`
- `apps/backend/internal/task/models/detail_packing.go`
- `apps/backend/internal/task/repository/sqlite/base.go`
- `apps/backend/internal/task/repository/sqlite/base_migrations.go`
- `apps/backend/internal/task/repository/sqlite/cleanup_preview_scanners.go`
- `apps/backend/internal/task/repository/sqlite/detail_pack_store.go`
- `apps/backend/internal/task/repository/sqlite/detail_pack_store_test.go`
- `apps/backend/internal/task/repository/sqlite/git_snapshot_digest.go`
- `apps/backend/internal/task/repository/sqlite/git_snapshot_environment_migration.go`
- `apps/backend/internal/task/repository/sqlite/git_snapshot_pack.go`
- `apps/backend/internal/task/repository/sqlite/git_snapshot_pack_cleanup_test.go`
- `apps/backend/internal/task/repository/sqlite/git_snapshot_pack_postgres_test.go`
- `apps/backend/internal/task/repository/sqlite/git_snapshot_pack_test.go`
- `apps/backend/internal/task/repository/sqlite/git_snapshots.go`
- `apps/backend/internal/task/repository/sqlite/task_status_summary.go`
- `docs/decisions/2026-12-30-compress-quiet-task-detail.md`

## Dependencies

03-indexes.

## Risks

- A downgrade hides hunks until the next upgrade.

## Parallelism

`sequential`

## Inputs

- The linked requirements and the matching design sections.
- The existing tests beside the listed files.

## Results

Implemented as designed, with these safeguards from review:

- The packed copy is decoded and compared before the original is replaced.
- Discovery reads outside the write transaction and keeps its position between batches.
- The full eligibility check runs once per session. Each write confirms that the task did not change.
- Damaged rows and rows that would not get smaller stay unchanged and are skipped once.
- A batch also stops at its time budget when sessions contain nothing to compress.

The repository package passes on SQLite and PostgreSQL. One case,
`TestPostgresClearRecoveredAgentErrors`, fails the same way on unmodified `main`.

```json
[
  {
    "id": "diff-content",
    "attempt": 1,
    "revision": "a5b074fcfdd6",
    "digest": "7ba80c022a2f7ee0acc6c140725df17a54ce9b0c00c2a16dff420328bf4f92be",
    "observed": "Packed diffs read the same on SQLite, and PostgreSQL read a packed row.",
    "evidence": [
      "/root/.cache/kdev-control/runs/smaller-database/backend-indexes-diffs.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/smaller-database/backend-indexes-diffs.log": "631c8a8207df5dca76203ea90c59eedd769d17d6baf0c2f613c4c01bee730928"
    },
    "verdict": "pass"
  },
  {
    "id": "diff-recovery",
    "attempt": 1,
    "revision": "a5b074fcfdd6",
    "digest": "7ba80c022a2f7ee0acc6c140725df17a54ce9b0c00c2a16dff420328bf4f92be",
    "observed": "Kills on both sides of the commit left complete rows, and corrupt copies returned an error.",
    "evidence": [
      "/root/.cache/kdev-control/runs/smaller-database/backend-indexes-diffs.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/smaller-database/backend-indexes-diffs.log": "631c8a8207df5dca76203ea90c59eedd769d17d6baf0c2f613c4c01bee730928"
    },
    "verdict": "pass"
  },
  {
    "id": "worker-yield",
    "attempt": 1,
    "revision": "a5b074fcfdd6",
    "digest": "7ba80c022a2f7ee0acc6c140725df17a54ce9b0c00c2a16dff420328bf4f92be",
    "observed": "The worker yielded, paused for cleanup and maintenance, and stopped cleanly.",
    "evidence": [
      "/root/.cache/kdev-control/runs/smaller-database/backend-indexes-diffs.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/smaller-database/backend-indexes-diffs.log": "631c8a8207df5dca76203ea90c59eedd769d17d6baf0c2f613c4c01bee730928"
    },
    "verdict": "pass"
  }
]
```
