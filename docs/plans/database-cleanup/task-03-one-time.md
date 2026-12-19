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
    "apps/backend/internal/system/cleanup/service_status.go",
    "apps/backend/internal/task/changes/history_cleanup_expired.go",
    "apps/backend/internal/system/cleanup/review_followups_test.go",
    "apps/backend/internal/system/cleanup/goleak_test.go",
    "apps/backend/internal/system/cleanup/runner_remove.go"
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
[{"id":"one-time-1","attempt":1,"revision":"db48d4295eebc2f06f8dd5f001eadc91464488c3","observed":"TestApprovalReplay, TestMixedCategoryPagesApplyBothCategories, TestPreviewGenerationAndManifestGuards, TestStoppedServiceRejectsNewWork and new follow-up tests passed. Review fixes preserve verified backups through the first destructive commit (including resumed runs), recheck plan revision versions with content-sensitive same-length detection, delete newly unreferenced diff payloads before crediting freed bytes, and dispose preview manifests with retry after transient delete failures. Message updates publish ChangedMessageIDs after commit and history cleanup runs through the durable callback.","digest":"1674b58629eefcb592e4c07af491a74e024714572b7ebb366923b6d544aa1fe6","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-cleanup-full.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-package-tests.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-sqlite-tests.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-followup-tests.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-build.log"],"sha256":{"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-build.log":"007ebd03b4528f53fd3bbc93f08f2fbaad8b32d2777b3c8cb8adea47e88fa2aa","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-cleanup-full.log":"dfcfc288e7ab899471822a9bb32d44ff3aeca71fbf00a14961398c986ce7e09a","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-followup-tests.log":"d9bdaaa4c39a4b8acbf58ba6900c8539a3c5a49a459636988e5cbb27e3db2a04","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-package-tests.log":"23eea11a7ff892d32769392390930b653db025ab461804127fbcd9c09eed9143","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-sqlite-tests.log":"a4f0efd18bea729de4c072ec0e8533b2711298aaae99c13a3e97df34e4aa8a11"}},{"id":"one-time-2","attempt":1,"revision":"db48d4295eebc2f06f8dd5f001eadc91464488c3","observed":"TestShrinkRecovery, TestRetryShrinkRejectsStaleReceipt and TestStoppedServiceRejectsNewWork passed with durable progress, partial cancel, restart recovery, independent deltas, stale-shrink 409 with zero VACUUM, active-shrink generation recheck and quiet shutdown admission. The standalone database VACUUM hook now advances cleanup generation, and manifest disposal retries after transient failures.","digest":"1674b58629eefcb592e4c07af491a74e024714572b7ebb366923b6d544aa1fe6","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-cleanup-full.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-package-tests.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-sqlite-tests.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-followup-tests.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-build.log"],"sha256":{"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-build.log":"007ebd03b4528f53fd3bbc93f08f2fbaad8b32d2777b3c8cb8adea47e88fa2aa","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-cleanup-full.log":"dfcfc288e7ab899471822a9bb32d44ff3aeca71fbf00a14961398c986ce7e09a","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-followup-tests.log":"d9bdaaa4c39a4b8acbf58ba6900c8539a3c5a49a459636988e5cbb27e3db2a04","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-package-tests.log":"23eea11a7ff892d32769392390930b653db025ab461804127fbcd9c09eed9143","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-sqlite-tests.log":"a4f0efd18bea729de4c072ec0e8533b2711298aaae99c13a3e97df34e4aa8a11"}},{"id":"race-and-restore","attempt":1,"revision":"db48d4295eebc2f06f8dd5f001eadc91464488c3","observed":"Approval/restore race cases passed including occupied preview-cache release on Stop/Invalidate, generation invalidation, restored usage evidence and the goleak cleanup test. New review-followup tests cover manifest disposal retry and standalone VACUUM generation fencing while preserving validation data.","digest":"1674b58629eefcb592e4c07af491a74e024714572b7ebb366923b6d544aa1fe6","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-cleanup-full.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-package-tests.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-sqlite-tests.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-followup-tests.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-build.log"],"sha256":{"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-build.log":"007ebd03b4528f53fd3bbc93f08f2fbaad8b32d2777b3c8cb8adea47e88fa2aa","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-cleanup-full.log":"dfcfc288e7ab899471822a9bb32d44ff3aeca71fbf00a14961398c986ce7e09a","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-followup-tests.log":"d9bdaaa4c39a4b8acbf58ba6900c8539a3c5a49a459636988e5cbb27e3db2a04","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-package-tests.log":"23eea11a7ff892d32769392390930b653db025ab461804127fbcd9c09eed9143","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-sqlite-tests.log":"a4f0efd18bea729de4c072ec0e8533b2711298aaae99c13a3e97df34e4aa8a11"}}]
```

