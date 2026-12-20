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
    "apps/backend/internal/system/cleanup/preview_cache.go",
    "apps/backend/internal/system/cleanup/review_followups_test.go",
    "apps/backend/internal/db/sqlguard/exemptions.json",
    "apps/backend/internal/system/database/stats_scanner_test.go",
    "apps/backend/internal/system/database/stats_test.go"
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
[{"id":"inventory-1","attempt":1,"revision":"09f59dfcefbdaeca4b12fc319e91c97dd9f661e1","observed":"TestDistinctEstimate and TestAnalysisContinuationBeyondLegacyBudgets passed in the fresh cleanup suite: dated 7/30/90-day and custom cutoffs, read-only analysis, deduplicated eligible counts, logical/allocated/external/unknown savings and 200,001 items over 1,001 pages with visible progress and a complete applied run. The 1 GiB and 20 GiB benchmark logs remain the prior inventory-only runs used for scale evidence; inventory/benchmark code was not rewritten in this review-fix pass.","digest":"916807ffbd646a5c3ce97b8854ab184f18008fff824d9bb08f84396f43988500","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-package-tests.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-sqlite-tests.log","/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-1gib.log","/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-20gib.log"],"sha256":{"/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-1gib.log":"73936323a67c6abadb0f377ce5aad40462a3ef7a221a3ae7cf1e58a0b0ec8261","/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-20gib.log":"44371bb229a6713636e65b0e57554fe9d025781d3792f2f2b83d6dccddebfac6","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-package-tests.log":"53cf8b3cf7a96eeae39cfe7fe01504206934ea48e7f84b54f95f863ccadceaaf","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-sqlite-tests.log":"3a3618b596938bbb71a26c0f9da979e409b151d4b46799154a52d92c27240ce6"}},{"id":"inventory-1","attempt":2,"revision":"625b5a7ce8bd736088702199d3df2f189fd07664","resolution":"Refreshed for database cleanup review-fix batch; prior passing attempt retained.","observed":"Fresh cleanup and targeted SQLite suites passed. Preview pagination now honors an empty duplicate-snapshot upper bound with no unbounded fallthrough; eligibility budget handling includes cleanup-job snapshot timeouts; recovery measurement requires the exact database prefix and honors the measurement context; WAL/source failures remain unavailable rather than measured zero. Historical 1 GiB and 20 GiB benchmark logs remain prior scale evidence.","digest":"edf1f184afe8ac19dae9b1d9af1753ee67231848432853336cd63b8b6983e1fc","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/backend-package-tests.log","/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-1gib.log","/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-20gib.log"],"sha256":{"/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-1gib.log":"73936323a67c6abadb0f377ce5aad40462a3ef7a221a3ae7cf1e58a0b0ec8261","/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-20gib.log":"44371bb229a6713636e65b0e57554fe9d025781d3792f2f2b83d6dccddebfac6","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/backend-package-tests.log":"c3e80f3cfeb2856a38bec8bec5e25f091afde36e283998252636578ee4390b24"}},{"id":"inventory-1","attempt":3,"revision":"799e106a318d56f6744dee7654cc115b773f448a","resolution":"Refresh task 02 after the CI lint-fix commit; prior passing attempts retained.","observed":"Fresh follow-up verification after replacing the bare unavailable string with logicalStatsStateUnavailable in database stats; database package tests passed and the final lint-fix commit hook passed golangci-lint. Prior cleanup, model, SQLite and measurement verification remains green for the same inputs.","digest":"6c9c2fda872907a307b422b0bf7bc75f32214058122898a8884762d9bf392dfb","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/database-tests-lintfix.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/commit-hook-lintfix.log"],"sha256":{"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/database-tests-lintfix.log":"5f9cb198c24ccaee13cb90da4d2b062ea099beb9c8f14679ba3d819d41eb1b55","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/commit-hook-lintfix.log":"253d5be427d731ff062f7bf463f8fd01529db4aa4dcbaa9e39f330a92aa43f1c"}},{"id":"inventory-2","attempt":1,"revision":"09f59dfcefbdaeca4b12fc319e91c97dd9f661e1","observed":"TestIncompletePreview, TestPreviewGenerationAndManifestGuards, TestEligibilityBudgetSkipPreventsCompletePreview and TestCleanupEligibilityBudgetSupportsLargeTasks passed. Review fixes additionally verified plan scanning advances after slow eligibility checks (plan progress marker), targeted history cleanup, and stale/complete plan guards in TestPlanRevisionSameLengthRewriteSkipsApply and TestUnifiedApplyRechecksEligibility. The 20 GiB benchmark remains the earlier analysis-only scale run.","digest":"916807ffbd646a5c3ce97b8854ab184f18008fff824d9bb08f84396f43988500","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-package-tests.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-sqlite-tests.log","/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-1gib.log","/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-20gib.log"],"sha256":{"/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-1gib.log":"73936323a67c6abadb0f377ce5aad40462a3ef7a221a3ae7cf1e58a0b0ec8261","/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-20gib.log":"44371bb229a6713636e65b0e57554fe9d025781d3792f2f2b83d6dccddebfac6","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-package-tests.log":"53cf8b3cf7a96eeae39cfe7fe01504206934ea48e7f84b54f95f863ccadceaaf","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-sqlite-tests.log":"3a3618b596938bbb71a26c0f9da979e409b151d4b46799154a52d92c27240ce6"}},{"id":"inventory-2","attempt":2,"revision":"625b5a7ce8bd736088702199d3df2f189fd07664","resolution":"Refreshed for database cleanup review-fix batch; prior passing attempt retained.","observed":"Fresh cleanup and targeted SQLite suites passed. Preview pagination now honors an empty duplicate-snapshot upper bound with no unbounded fallthrough; eligibility budget handling includes cleanup-job snapshot timeouts; recovery measurement requires the exact database prefix and honors the measurement context; WAL/source failures remain unavailable rather than measured zero. Historical 1 GiB and 20 GiB benchmark logs remain prior scale evidence.","digest":"edf1f184afe8ac19dae9b1d9af1753ee67231848432853336cd63b8b6983e1fc","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/backend-package-tests.log","/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-1gib.log","/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-20gib.log"],"sha256":{"/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-1gib.log":"73936323a67c6abadb0f377ce5aad40462a3ef7a221a3ae7cf1e58a0b0ec8261","/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-20gib.log":"44371bb229a6713636e65b0e57554fe9d025781d3792f2f2b83d6dccddebfac6","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/backend-package-tests.log":"c3e80f3cfeb2856a38bec8bec5e25f091afde36e283998252636578ee4390b24"}},{"id":"inventory-2","attempt":3,"revision":"799e106a318d56f6744dee7654cc115b773f448a","resolution":"Refresh task 02 after the CI lint-fix commit; prior passing attempts retained.","observed":"Fresh follow-up verification after replacing the bare unavailable string with logicalStatsStateUnavailable in database stats; database package tests passed and the final lint-fix commit hook passed golangci-lint. Prior cleanup, model, SQLite and measurement verification remains green for the same inputs.","digest":"6c9c2fda872907a307b422b0bf7bc75f32214058122898a8884762d9bf392dfb","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/database-tests-lintfix.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/commit-hook-lintfix.log"],"sha256":{"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/database-tests-lintfix.log":"5f9cb198c24ccaee13cb90da4d2b062ea099beb9c8f14679ba3d819d41eb1b55","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/commit-hook-lintfix.log":"253d5be427d731ff062f7bf463f8fd01529db4aa4dcbaa9e39f330a92aa43f1c"}},{"id":"scope-and-storage","attempt":1,"revision":"09f59dfcefbdaeca4b12fc319e91c97dd9f661e1","observed":"Scope, member authorization and storage tests passed: explicit inactive-only eligibility, frozen manifests, non-overlapping backup/recovery counts, 403 member mutations and 200 read status. TestHistoryOnlyAnalysisHonorsScope passed for the updated scope handling.","digest":"916807ffbd646a5c3ce97b8854ab184f18008fff824d9bb08f84396f43988500","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-package-tests.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-sqlite-tests.log"],"sha256":{"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-package-tests.log":"53cf8b3cf7a96eeae39cfe7fe01504206934ea48e7f84b54f95f863ccadceaaf","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-sqlite-tests.log":"3a3618b596938bbb71a26c0f9da979e409b151d4b46799154a52d92c27240ce6"}},{"id":"scope-and-storage","attempt":2,"revision":"625b5a7ce8bd736088702199d3df2f189fd07664","resolution":"Refreshed for database cleanup review-fix batch; prior passing attempt retained.","observed":"Fresh cleanup and targeted SQLite suites passed. Preview pagination now honors an empty duplicate-snapshot upper bound with no unbounded fallthrough; eligibility budget handling includes cleanup-job snapshot timeouts; recovery measurement requires the exact database prefix and honors the measurement context; WAL/source failures remain unavailable rather than measured zero. Historical 1 GiB and 20 GiB benchmark logs remain prior scale evidence.","digest":"edf1f184afe8ac19dae9b1d9af1753ee67231848432853336cd63b8b6983e1fc","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/backend-package-tests.log","/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-1gib.log","/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-20gib.log"],"sha256":{"/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-1gib.log":"73936323a67c6abadb0f377ce5aad40462a3ef7a221a3ae7cf1e58a0b0ec8261","/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/benchmark-20gib.log":"44371bb229a6713636e65b0e57554fe9d025781d3792f2f2b83d6dccddebfac6","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/backend-package-tests.log":"c3e80f3cfeb2856a38bec8bec5e25f091afde36e283998252636578ee4390b24"}},{"id":"scope-and-storage","attempt":3,"revision":"799e106a318d56f6744dee7654cc115b773f448a","resolution":"Refresh task 02 after the CI lint-fix commit; prior passing attempts retained.","observed":"Fresh follow-up verification after replacing the bare unavailable string with logicalStatsStateUnavailable in database stats; database package tests passed and the final lint-fix commit hook passed golangci-lint. Prior cleanup, model, SQLite and measurement verification remains green for the same inputs.","digest":"6c9c2fda872907a307b422b0bf7bc75f32214058122898a8884762d9bf392dfb","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/database-tests-lintfix.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/commit-hook-lintfix.log"],"sha256":{"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/database-tests-lintfix.log":"5f9cb198c24ccaee13cb90da4d2b062ea099beb9c8f14679ba3d819d41eb1b55","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/commit-hook-lintfix.log":"253d5be427d731ff062f7bf463f8fd01529db4aa4dcbaa9e39f330a92aa43f1c"}}]
```

