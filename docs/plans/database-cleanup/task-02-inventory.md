---
id: "02-inventory"
specification_version: 1
title: "Storage and cleanup estimates"
status: done
wave: 2
depends_on: ["01-protect-usage"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-002
acceptance_criteria:
  - AC-SYSTEM-PAGE-DATABASE-CLEANUP-002.1
  - AC-SYSTEM-PAGE-DATABASE-CLEANUP-002.2
system_design:
  - ../../specs/system-page/system-design/database-cleanup.md
---

# Task 02: Storage and cleanup estimates

## Summary

Locate the largest eligible categories without double counting. Add bounded inventory and analysis under system/cleanup.

## In scope

Add bounded inventory and analysis under system/cleanup. Wire source-specific freshness, growth samples, threshold warning, shared candidate cursor, frozen preview identity, capability checks and paged advanced categories. Compare query plans and write amplification on a synthetic 20 GiB fixture before recommending index changes.

Implement CleanupCandidates.PreviewPage in the live repository adapter composed in backendapp/main.go. Pass the selected scope through HistoryService and HistoryRepository. Persist the exact versioned manifest under the preview ID. Expose sanitized GET to authenticated members and restrict analysis to administrators. Reuse databasestore, default to the logical-only fallback, and implement status refresh and invalidation. Leave activation of writes to later orders.

## Out of scope

Mutating source rows or dropping indexes.

## Acceptance

- Analysis must leave source data untouched, count each eligible item once and distinguish allocated size, reusable pages, logical removal, external storage and unknown disk savings. Only eligible category totals may contribute to the selected estimate.
- The service must bound work, report partial coverage separately from zero, reject unauthorized access and forbid applying incomplete or unsupported results.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/system/database/stats.go",
    "apps/backend/internal/system/cleanup/analysis.go",
    "apps/backend/internal/system/system.go",
    "apps/backend/internal/system/toolretention/history.go",
    "apps/backend/internal/system/dataretention/scan_jobs.go",
    "apps/backend/internal/maintenance/report.go",
    "apps/backend/internal/system/cleanup/analysis_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_events.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_prompts.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_proof.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_preview.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_candidates.go",
    "apps/backend/internal/task/repository/sqlite/turn_change_preservation.go",
    "apps/backend/internal/task/repository/sqlite/tool_payload_retention_scan.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshot_digest.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshots.go",
    "apps/backend/internal/task/repository/sqlite/message_payload.go",
    "apps/backend/internal/task/repository/sqlite/plan.go",
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/backendapp/turn_changes_runtime.go",
    "apps/backend/internal/task/changes/history_compaction.go",
    "apps/backend/internal/task/changes/history_compaction_test.go",
    "apps/backend/internal/system/cleanup/handler.go",
    "apps/backend/internal/system/cleanup/store.go",
    "apps/backend/internal/system/system_authz_test.go",
    "apps/backend/cmd/kandev/main.go",
    "apps/backend/internal/system/database/stats_scanner.go",
    "apps/backend/internal/system/storage/databasestore/provider.go",
    "apps/backend/internal/system/cleanup/inventory_bench_test.go",
    "apps/backend/internal/task/repository/sqlite/archived_message_retention_scan.go",
    "apps/backend/internal/task/repository/sqlite/archived_data_retention_scan.go",
    "apps/backend/internal/system/cleanup/analysis_fixture_test.go",
    "apps/backend/internal/system/cleanup/doc.go",
    "apps/backend/internal/system/cleanup/measure.go",
    "apps/backend/internal/system/cleanup/service.go",
    "apps/backend/internal/system/cleanup/types.go",
    "apps/backend/internal/task/repository/sqlite/cleanup_preview.go",
    "apps/backend/internal/task/repository/sqlite/cleanup_preview_scanners.go",
    "apps/backend/internal/task/repository/sqlite/cleanup_preview_eligibility_test.go",
    "apps/backend/internal/system/cleanup/review_fixes_test.go",
    "apps/backend/internal/system/cleanup/preview_cache.go"
  ],
  "scenarios": [
    {
      "id": "inventory-1",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-002.1"
      ],
      "owner": "02-inventory",
      "setup": "Large SQLite fixture with shared tool candidates, history-only tasks, external Git objects, backups, WAL and fragmented pages",
      "action": "Compare 7, 30 and 90 days and custom cutoffs, including the exact boundary",
      "expected": "Analysis shall leave source data untouched, count each eligible item once and distinguish allocated size, reusable pages, logical removal, external storage and unknown disk savings. Only eligible category totals may contribute to the selected estimate.",
      "check": "TestDistinctEstimate with reopened SQLite state, API result and exact before/after record comparison",
      "surfaces": []
    },
    {
      "id": "inventory-2",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-002.2"
      ],
      "owner": "02-inventory",
      "setup": "Incomplete scan, exhausted statement budget and unsupported engine",
      "action": "Interrupt and resume a paged scan, then request the result without administrator rights",
      "expected": "The service shall bound work, report partial coverage separately from zero, reject unauthorized access and forbid applying incomplete or unsupported results.",
      "check": "TestIncompletePreview with reopened SQLite state, API result and exact before/after record comparison",
      "surfaces": []
    },
    {
      "id": "scope-and-storage",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-002.1"
      ],
      "owner": "02-inventory",
      "setup": "History-only TODO, REVIEW, BLOCKED, CREATED, completed and archived fixtures, overlapping backup names and a build without dbstat",
      "action": "Compare both scopes, query member status, attempt member analysis and cancel a bounded scan",
      "expected": "Only explicit inactive admits eligible open tasks. The frozen manifest has unique IDs. Backup and recovery bytes never overlap. Member read succeeds, write returns 403 and missing attribution stays unknown.",
      "check": "TestDistinctEstimate",
      "surfaces": []
    }
  ]
}
```

## Verification

Highest risk: A common message is credited twice or a partial sample looks complete. Capture the before and after rows, stage journal, restart and duplicate-request observations. Use synthetic data only.

- AC-SYSTEM-PAGE-DATABASE-CLEANUP-002.1 — Large SQLite fixture with shared tool candidates, history-only tasks, external Git objects, backups, WAL and fragmented pages. Compare 7, 30 and 90 days and custom cutoffs, including the exact boundary. Analysis shall leave source data untouched, count each eligible item once and distinguish allocated size, reusable pages, logical removal, external storage and unknown disk savings. Only eligible category totals may contribute to the selected estimate. Proof via TestDistinctEstimate with reopened SQLite state, API result and exact before/after record comparison.
- AC-SYSTEM-PAGE-DATABASE-CLEANUP-002.2 — Incomplete scan, exhausted statement budget and unsupported engine. Interrupt and resume a paged scan, then request the result without administrator rights. The service shall bound work, report partial coverage separately from zero, reject unauthorized access and forbid applying incomplete or unsupported results. Proof via TestIncompletePreview with reopened SQLite state, API result and exact before/after record comparison.

- AC-SYSTEM-PAGE-DATABASE-CLEANUP-002.1 — History-only TODO, REVIEW, BLOCKED, CREATED, completed and archived fixtures, overlapping backup names and a build without dbstat. Compare both scopes, query member status, attempt member analysis and cancel a bounded scan. Only explicit inactive admits eligible open tasks. The frozen manifest has unique IDs. Backup and recovery bytes never overlap. Member read succeeds, write returns 403 and missing attribution stays unknown. Proof via TestDistinctEstimate.

Run the following large benchmark separately on a disposable disk with sufficient headroom. It requires both the explicit environment value and benchmark selection. No normal Go test or CI run creates the large file. Record fixture size, query plans, wall time, WAL growth and bytes written under identical workloads before and after.

```bash
(cd apps/backend && KANDEV_CLEANUP_BENCH_GIB=20 go test -trimpath -tags fts5 ./internal/system/cleanup -run "^$" -bench "^BenchmarkCleanupInventory$" -benchtime=1x)
```

Standard checks

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/system/cleanup ./internal/system/toolretention ./internal/system/dataretention ./internal/system/database ./internal/maintenance)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/models ./internal/task/repository/sqlite ./internal/task/changes ./internal/system ./internal/system/backups ./internal/backendapp ./cmd/kandev)
```

## Files likely touched

- `apps/backend/internal/system/database/stats.go`
- `apps/backend/internal/system/cleanup/analysis.go`
- `apps/backend/internal/system/system.go`
- `apps/backend/internal/system/toolretention/history.go`
- `apps/backend/internal/system/dataretention/scan_jobs.go`
- `apps/backend/internal/maintenance/report.go`
- `apps/backend/internal/system/cleanup/analysis_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_events.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_prompts.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_proof.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_preview.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_candidates.go`
- `apps/backend/internal/task/repository/sqlite/turn_change_preservation.go`
- `apps/backend/internal/task/repository/sqlite/tool_payload_retention_scan.go`
- `apps/backend/internal/task/repository/sqlite/git_snapshot_digest.go`
- `apps/backend/internal/task/repository/sqlite/git_snapshots.go`
- `apps/backend/internal/task/repository/sqlite/message_payload.go`
- `apps/backend/internal/task/repository/sqlite/plan.go`
- `apps/backend/internal/backendapp/main.go`
- `apps/backend/internal/backendapp/turn_changes_runtime.go`
- `apps/backend/internal/task/changes/history_compaction.go`
- `apps/backend/internal/task/changes/history_compaction_test.go`
- `apps/backend/internal/system/cleanup/handler.go`
- `apps/backend/internal/system/cleanup/store.go`
- `apps/backend/internal/system/system_authz_test.go`
- `apps/backend/cmd/kandev/main.go`
- `apps/backend/internal/system/database/stats_scanner.go`
- `apps/backend/internal/system/storage/databasestore/provider.go`
- `apps/backend/internal/system/cleanup/inventory_bench_test.go`
- `apps/backend/internal/task/repository/sqlite/archived_message_retention_scan.go`
- `apps/backend/internal/task/repository/sqlite/archived_data_retention_scan.go`

## Dependencies

01-protect-usage

## Risks

A common message is credited twice or a partial sample looks complete.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/system-page/requirements/database-cleanup.md) and [design](../../specs/system-page/system-design/database-cleanup.md), section "Storage and cleanup estimates". Reuse adjacent tests and fixtures. Add newly discovered input paths to Scenarios before recording proof.

## Results

```json
[
  {
    "id": "inventory-1",
    "attempt": 1,
    "revision": "a6c2b6791ab5cb43fc172650abf8a2f689d98cf9",
    "observed": "TestDistinctEstimate passed with synthetic SQLite data for 7/30/90-day and custom boundary cutoffs, verifying read-only analysis, deduplicated eligible counts, allocated/logical/external/unknown savings and selected estimate totals. TestAnalysisContinuationBeyondLegacyBudgets also passed with 200,001 items across 1,001 pages, visible in-progress updates, elapsed time beyond the old 30-second budget, bounded manifest pages and a full 1,001-page applied run; package logs exited 0.",
    "digest": "5450a4ebb082c1f2088410e9a471087f7998370e2f4450a7fa3760774d948ef8",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-core-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-scenario-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-integration-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/preview-guard-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-1gib.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-20gib.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-cleanup-full.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/cleanup-eligibility-tests.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-cleanup-full.log": "1692002b0532431f91fd5281597e3a6d924620b94a63d69e02ad0739a081983d",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-core-tests.log": "762c6985dd78ef6ff036f2b498fd9c0077f6d8c34e8fe39a8a63bf507687dcb8",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-integration-tests.log": "c51e6dc3294824ea563b7565bbd0ebad97885f90a8056baeb1ebed8e69ed0b87",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-scenario-tests.log": "76de87b24d1809564d753147c5d770577c93f241d61fa70e688be52fd584f970",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-1gib.log": "73936323a67c6abadb0f377ce5aad40462a3ef7a221a3ae7cf1e58a0b0ec8261",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-20gib.log": "44371bb229a6713636e65b0e57554fe9d025781d3792f2f2b83d6dccddebfac6",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/cleanup-eligibility-tests.log": "3d79dbd5c097856159fbaadfec38bbdd244840448c14b8498d9f5d52302435df",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/preview-guard-tests.log": "f060fa04ab46b794c129cfe8446c876d57584c6fb082b39d71959d7394217aad"
    }
  },
  {
    "id": "inventory-2",
    "attempt": 1,
    "revision": "a6c2b6791ab5cb43fc172650abf8a2f689d98cf9",
    "observed": "TestIncompletePreview passed for bounded/paged scans, budget exhaustion, partial vs zero coverage, member authorization and rejection of incomplete/unsupported previews; TestPreviewGenerationAndManifestGuards also passed persistence across restart, generation-zero rejection and page/chain manifest tamper rejection; TestEligibilityBudgetSkipPreventsCompletePreview passed for marking an eligibility-budget skip partial and blocking application; TestCleanupEligibilityBudgetSupportsLargeTasks passed with a 700,000-message task, proving the default retention statement budget fails closed while cleanup eligibility completes under its larger bounded budget. Package logs exited 0. The explicit 1 GiB BenchmarkCleanupInventory smoke run completed 17476 rows and 39.68s of real analysis after the old 30s budget with a complete result (db 1099489280 bytes, WAL 13719632 bytes). The required 20 GiB BenchmarkCleanupInventory run on a disposable disk completed with complete coverage in 865.3s, checking 349525 rows with db 21973434368 bytes and WAL 67108864 bytes; both logs exited 0 and required full coverage with no partial result.",
    "digest": "5450a4ebb082c1f2088410e9a471087f7998370e2f4450a7fa3760774d948ef8",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-core-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-scenario-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-integration-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/preview-guard-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-1gib.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-20gib.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-cleanup-full.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/cleanup-eligibility-tests.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-cleanup-full.log": "1692002b0532431f91fd5281597e3a6d924620b94a63d69e02ad0739a081983d",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-core-tests.log": "762c6985dd78ef6ff036f2b498fd9c0077f6d8c34e8fe39a8a63bf507687dcb8",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-integration-tests.log": "c51e6dc3294824ea563b7565bbd0ebad97885f90a8056baeb1ebed8e69ed0b87",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-scenario-tests.log": "76de87b24d1809564d753147c5d770577c93f241d61fa70e688be52fd584f970",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-1gib.log": "73936323a67c6abadb0f377ce5aad40462a3ef7a221a3ae7cf1e58a0b0ec8261",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-20gib.log": "44371bb229a6713636e65b0e57554fe9d025781d3792f2f2b83d6dccddebfac6",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/cleanup-eligibility-tests.log": "3d79dbd5c097856159fbaadfec38bbdd244840448c14b8498d9f5d52302435df",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/preview-guard-tests.log": "f060fa04ab46b794c129cfe8446c876d57584c6fb082b39d71959d7394217aad"
    }
  },
  {
    "id": "scope-and-storage",
    "attempt": 1,
    "revision": "a6c2b6791ab5cb43fc172650abf8a2f689d98cf9",
    "observed": "TestDistinctEstimate scope/member/cancel cases passed for explicit inactive-only eligibility, frozen manifest IDs, non-overlapping backup/recovery bytes, 403 member writes and 200 member status; package logs exited 0.",
    "digest": "5450a4ebb082c1f2088410e9a471087f7998370e2f4450a7fa3760774d948ef8",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-core-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-scenario-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-integration-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/preview-guard-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-1gib.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-20gib.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-cleanup-full.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/cleanup-eligibility-tests.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-cleanup-full.log": "1692002b0532431f91fd5281597e3a6d924620b94a63d69e02ad0739a081983d",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-core-tests.log": "762c6985dd78ef6ff036f2b498fd9c0077f6d8c34e8fe39a8a63bf507687dcb8",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-integration-tests.log": "c51e6dc3294824ea563b7565bbd0ebad97885f90a8056baeb1ebed8e69ed0b87",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-scenario-tests.log": "76de87b24d1809564d753147c5d770577c93f241d61fa70e688be52fd584f970",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-1gib.log": "73936323a67c6abadb0f377ce5aad40462a3ef7a221a3ae7cf1e58a0b0ec8261",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-20gib.log": "44371bb229a6713636e65b0e57554fe9d025781d3792f2f2b83d6dccddebfac6",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/cleanup-eligibility-tests.log": "3d79dbd5c097856159fbaadfec38bbdd244840448c14b8498d9f5d52302435df",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/preview-guard-tests.log": "f060fa04ab46b794c129cfe8446c876d57584c6fb082b39d71959d7394217aad"
    }
  }
]
```
