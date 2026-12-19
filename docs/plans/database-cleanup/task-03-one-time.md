---
id: "03-one-time"
specification_version: 1
title: "One-time cleanup and disk reclamation"
status: done
wave: 3
depends_on: ["02-inventory"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-003
acceptance_criteria:
  - AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.1
  - AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.2
system_design:
  - ../../specs/system-page/system-design/database-cleanup.md
---

# Task 03: One-time cleanup and disk reclamation

## Summary

Run a single reviewed cleanup independently of recurrence. Implement persisted one-time approvals and stage receipts.

## In scope

Implement persisted one-time approvals and stage receipts. Connect verified backup preparation, delegated bounded commits and a separate guarded vacuum. Recheck candidate identity and free space, handle restart, concurrent status changes, retries and cancellation.

Implement CleanupCandidates.ApplyPage and scoped expireTurnHistorySet with the same predicates as preview. Revalidate exact approved IDs in each transaction for all owners including delivery. Prohibit live use of CLI execution. Wire startup, stop, reset, restore and generation invalidation in system.go. Verify full Git sidecar and staging space before deletion. Keep production adoption dormant until Task 06.

## Out of scope

Recurring policy changes.

## Acceptance

- One confirmation must authorize at most one matching run. A failed or unverified requested backup, changed scope or stale preview must block mutation. The run must leave recurrence unchanged.
- The service must preserve committed progress, stop new batches, recheck free space and report cleanup and shrink independently with measured file sizes. Retrying shrink alone must never repeat deletion.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/system/cleanup/runner.go",
    "apps/backend/internal/system/cleanup/handler.go",
    "apps/backend/internal/system/cleanup/store.go",
    "apps/backend/internal/system/system.go",
    "apps/backend/internal/system/maintenance/guard.go",
    "apps/backend/internal/system/backups/store.go",
    "apps/backend/internal/system/database/maintenance.go",
    "apps/backend/internal/task/changes/history_compaction.go",
    "apps/backend/internal/system/cleanup/runner_test.go",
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
    "apps/backend/internal/task/changes/history_compaction_test.go",
    "apps/backend/internal/system/cleanup/analysis.go",
    "apps/backend/internal/system/cleanup/analysis_test.go",
    "apps/backend/internal/system/system_authz_test.go",
    "apps/backend/cmd/kandev/main.go",
    "apps/backend/internal/system/backups/retention_preparation.go",
    "apps/backend/internal/system/database/reset.go",
    "apps/backend/internal/system/database/stats_cache.go",
    "apps/backend/internal/system/cleanup/usage_test.go",
    "apps/backend/internal/task/repository/sqlite/archived_message_retention_scan.go",
    "apps/backend/internal/task/repository/sqlite/archived_data_retention_scan.go",
    "apps/backend/internal/system/cleanup/runner_measure.go",
    "apps/backend/internal/system/cleanup/freespace_unix.go",
    "apps/backend/internal/system/cleanup/freespace_windows.go",
    "apps/backend/internal/task/repository/sqlite/cleanup_preview_apply.go",
    "apps/backend/internal/system/cleanup/review_fixes_test.go",
    "apps/backend/internal/system/cleanup/generation.go",
    "apps/backend/internal/system/cleanup/constants.go",
    "apps/backend/internal/system/cleanup/review_admission_test.go",
    "apps/backend/internal/system/cleanup/runner_shrink.go",
    "apps/backend/internal/system/cleanup/service_loop.go",
    "apps/backend/internal/system/cleanup/service_status.go"
  ],
  "scenarios": [
    {
      "id": "one-time-1",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.1"
      ],
      "owner": "03-one-time",
      "setup": "Schedules off, approved preview, stale and duplicate requests, concurrent writes and insufficient backup space",
      "action": "Confirm once with backup, replay the request, change scope and simulate backup failure",
      "expected": "One confirmation shall authorize at most one matching run. A failed or unverified requested backup, changed scope or stale preview shall block mutation. The run shall leave recurrence unchanged.",
      "check": "TestApprovalReplay with reopened SQLite state, API result and exact before/after record comparison",
      "surfaces": []
    },
    {
      "id": "one-time-2",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.2"
      ],
      "owner": "03-one-time",
      "setup": "Durable multi-batch job, partial cancellation, process interruption and insufficient space for file rewrite",
      "action": "Cancel after a commit, restart, then exercise successful and failed optional shrink",
      "expected": "The service shall preserve committed progress, stop new batches, recheck free space and report cleanup and shrink independently with measured file sizes. Retrying shrink alone shall never repeat deletion.",
      "check": "TestShrinkRecovery with reopened SQLite state, API result and exact before/after record comparison",
      "surfaces": []
    },
    {
      "id": "race-and-restore",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.1"
      ],
      "owner": "03-one-time",
      "setup": "Approved history and advanced pages, sidecar larger than available space and a paused writer",
      "action": "Reject backup, retry with space, change versions, reactivate one task, insert candidates, then race reset and restore independently against scan and commit",
      "expected": "No sidecar failure mutates data. No new or changed item is removed. Quiesce waits for workers and invalidates preview and growth state. Compare all original usage before destructive reset on a separate fixture.",
      "check": "TestApprovalReplay",
      "surfaces": []
    }
  ]
}
```

## Verification

Highest risk: A retry after disk exhaustion deletes another batch or falsely reports space recovered. Capture the before and after rows, stage journal, restart and duplicate-request observations. Use synthetic data only.

- AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.1 — Schedules off, approved preview, stale and duplicate requests, concurrent writes and insufficient backup space. Confirm once with backup, replay the request, change scope and simulate backup failure. One confirmation shall authorize at most one matching run. A failed or unverified requested backup, changed scope or stale preview shall block mutation. The run shall leave recurrence unchanged. Proof via TestApprovalReplay with reopened SQLite state, API result and exact before/after record comparison.
- AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.2 — Durable multi-batch job, partial cancellation, process interruption and insufficient space for file rewrite. Cancel after a commit, restart, then exercise successful and failed optional shrink. The service shall preserve committed progress, stop new batches, recheck free space and report cleanup and shrink independently with measured file sizes. Retrying shrink alone shall never repeat deletion. Proof via TestShrinkRecovery with reopened SQLite state, API result and exact before/after record comparison.

- AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.1 — Approved history and advanced pages, sidecar larger than available space and a paused writer. Reject backup, retry with space, change versions, reactivate one task, insert candidates, then race reset and restore independently against scan and commit. No sidecar failure mutates data. No new or changed item is removed. Quiesce waits for workers and invalidates preview and growth state. Compare all original usage before destructive reset on a separate fixture. Proof via TestApprovalReplay.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/system/cleanup ./internal/system/toolretention ./internal/system/dataretention ./internal/system/database ./internal/maintenance)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/models ./internal/task/repository/sqlite ./internal/task/changes ./internal/system ./internal/system/backups ./internal/backendapp ./cmd/kandev)
```

## Files likely touched

- `apps/backend/internal/system/cleanup/runner.go`
- `apps/backend/internal/system/cleanup/handler.go`
- `apps/backend/internal/system/cleanup/store.go`
- `apps/backend/internal/system/system.go`
- `apps/backend/internal/system/maintenance/guard.go`
- `apps/backend/internal/system/backups/store.go`
- `apps/backend/internal/system/database/maintenance.go`
- `apps/backend/internal/task/changes/history_compaction.go`
- `apps/backend/internal/system/cleanup/runner_test.go`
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
- `apps/backend/internal/task/changes/history_compaction_test.go`
- `apps/backend/internal/system/cleanup/analysis.go`
- `apps/backend/internal/system/cleanup/analysis_test.go`
- `apps/backend/internal/system/system_authz_test.go`
- `apps/backend/cmd/kandev/main.go`
- `apps/backend/internal/system/backups/retention_preparation.go`
- `apps/backend/internal/system/database/reset.go`
- `apps/backend/internal/system/database/stats_cache.go`
- `apps/backend/internal/system/cleanup/usage_test.go`
- `apps/backend/internal/task/repository/sqlite/archived_message_retention_scan.go`
- `apps/backend/internal/task/repository/sqlite/archived_data_retention_scan.go`

## Dependencies

02-inventory

## Risks

A retry after disk exhaustion deletes another batch or falsely reports space recovered.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/system-page/requirements/database-cleanup.md) and [design](../../specs/system-page/system-design/database-cleanup.md), section "One-time cleanup and disk reclamation". Reuse adjacent tests and fixtures. Add newly discovered input paths to Scenarios before recording proof.

## Results

```json
[
  {
    "id": "one-time-1",
    "attempt": 1,
    "revision": "a6c2b6791ab5cb43fc172650abf8a2f689d98cf9",
    "observed": "TestApprovalReplay plus TestMixedCategoryPagesApplyBothCategories and TestPreviewGenerationAndManifestGuards passed for approved/stale/duplicate requests, changed selection, concurrent writes, failed/unverified backups, generation-zero/restart invalidation, generation persistence failure and corrupt-sidecar boot invalidation, unwritable sidecar fail-closed behavior, stale manifest generation rejection, normal restart recovery, changed-approved-input manifest rejection, homogeneous pages, per-category cutoffs and both mixed tool/diff records verified after execution. TestEligibilityBudgetSkipPreventsCompletePreview verified that skipped eligibility work cannot look complete or authorize a run, and cleanup application reuses per-page task eligibility while history expiry uses the cleanup budget; package logs exited 0.",
    "digest": "18645b35815abb6c2f2243ddeec6942a03d958885c39c6635e0efffbbca820b3",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-core-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-scenario-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-integration-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/reviewer-regression-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/preview-guard-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-cleanup-full.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/cleanup-eligibility-tests.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-cleanup-full.log": "1692002b0532431f91fd5281597e3a6d924620b94a63d69e02ad0739a081983d",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-core-tests.log": "762c6985dd78ef6ff036f2b498fd9c0077f6d8c34e8fe39a8a63bf507687dcb8",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-integration-tests.log": "c51e6dc3294824ea563b7565bbd0ebad97885f90a8056baeb1ebed8e69ed0b87",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-scenario-tests.log": "76de87b24d1809564d753147c5d770577c93f241d61fa70e688be52fd584f970",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/cleanup-eligibility-tests.log": "3d79dbd5c097856159fbaadfec38bbdd244840448c14b8498d9f5d52302435df",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/preview-guard-tests.log": "f060fa04ab46b794c129cfe8446c876d57584c6fb082b39d71959d7394217aad",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/reviewer-regression-tests.log": "00d738e6b93055ddf721f2e5f70ff2407c67c2c3cfd8787efa8aebc85db9a7d1"
    }
  },
  {
    "id": "one-time-2",
    "attempt": 1,
    "revision": "a6c2b6791ab5cb43fc172650abf8a2f689d98cf9",
    "observed": "TestShrinkRecovery passed for durable multi-batch progress, partial cancel, restart recovery, independent cleanup/shrink measurement, insufficient-space refusal and shrink-only retry without re-deletion. TestRetryShrinkRejectsStaleReceipt passed for same-generation retry, invalidated/restarted receipt conflict with stale status and zero Vacuum, and active-shrink generation recheck before Vacuum; TestStoppedServiceRejectsNewWork passed for Stop plus database invalidation rejecting Analyze/Run/Shrink/Schedule/Cancel/tick without changing the persisted operation, and normal restart recovery through a fresh service and preview; package logs exited 0.",
    "digest": "18645b35815abb6c2f2243ddeec6942a03d958885c39c6635e0efffbbca820b3",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-core-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-scenario-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-integration-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/reviewer-regression-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/preview-guard-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-cleanup-full.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/cleanup-eligibility-tests.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-cleanup-full.log": "1692002b0532431f91fd5281597e3a6d924620b94a63d69e02ad0739a081983d",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-core-tests.log": "762c6985dd78ef6ff036f2b498fd9c0077f6d8c34e8fe39a8a63bf507687dcb8",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-integration-tests.log": "c51e6dc3294824ea563b7565bbd0ebad97885f90a8056baeb1ebed8e69ed0b87",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-scenario-tests.log": "76de87b24d1809564d753147c5d770577c93f241d61fa70e688be52fd584f970",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/cleanup-eligibility-tests.log": "3d79dbd5c097856159fbaadfec38bbdd244840448c14b8498d9f5d52302435df",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/preview-guard-tests.log": "f060fa04ab46b794c129cfe8446c876d57584c6fb082b39d71959d7394217aad",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/reviewer-regression-tests.log": "00d738e6b93055ddf721f2e5f70ff2407c67c2c3cfd8787efa8aebc85db9a7d1"
    }
  },
  {
    "id": "race-and-restore",
    "attempt": 1,
    "revision": "a6c2b6791ab5cb43fc172650abf8a2f689d98cf9",
    "observed": "Approval/restore race cases passed for sidecar rejection, space retry, version changes, candidate reactivation, reset/restore races and usage preservation on a separate fixture; package logs exited 0.",
    "digest": "18645b35815abb6c2f2243ddeec6942a03d958885c39c6635e0efffbbca820b3",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-core-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-scenario-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-integration-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/reviewer-regression-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/preview-guard-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-cleanup-full.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/cleanup-eligibility-tests.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-cleanup-full.log": "1692002b0532431f91fd5281597e3a6d924620b94a63d69e02ad0739a081983d",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-core-tests.log": "762c6985dd78ef6ff036f2b498fd9c0077f6d8c34e8fe39a8a63bf507687dcb8",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-integration-tests.log": "c51e6dc3294824ea563b7565bbd0ebad97885f90a8056baeb1ebed8e69ed0b87",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-scenario-tests.log": "76de87b24d1809564d753147c5d770577c93f241d61fa70e688be52fd584f970",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/cleanup-eligibility-tests.log": "3d79dbd5c097856159fbaadfec38bbdd244840448c14b8498d9f5d52302435df",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/preview-guard-tests.log": "f060fa04ab46b794c129cfe8446c876d57584c6fb082b39d71959d7394217aad",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/reviewer-regression-tests.log": "00d738e6b93055ddf721f2e5f70ff2407c67c2c3cfd8787efa8aebc85db9a7d1"
    }
  }
]
```
