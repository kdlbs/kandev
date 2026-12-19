---
id: "04-schedule"
specification_version: 1
title: "Schedule continuity"
status: done
wave: 4
depends_on: ["03-one-time"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-004
acceptance_criteria:
  - AC-SYSTEM-PAGE-DATABASE-CLEANUP-004.1
system_design:
  - ../../specs/system-page/system-design/database-cleanup.md
---

# Task 04: Schedule continuity

## Summary

Keep existing installations safe through migration. Transfer legacy approvals atomically behind a single durable scheduler claim.

## In scope

Transfer legacy approvals atomically behind a single durable scheduler claim. Exercise cold boot, old-client writes, disabled settings, paused work, replacement, interrupted backup and mixed cadences. Verify current owner and next due time after reopening the database.

Prepare adoption and rejection handlers using an injected adopted state in tests only. Do not activate production adoption yet. Test sanitized legacy GET, administrator conflict and member forbidden on both endpoint families, including the tool cancel-preparation compatibility route. Keep pre-adoption callers working.

## Out of scope

New retention categories or automatic vacuum.

## Acceptance

- Each prior approval must retain its original scope and cadence until replaced. No duplicate or broader cleanup must run. New schedules must default off and changing a one-time draft must leave them untouched.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/system/cleanup/schedule.go",
    "apps/backend/internal/system/cleanup/store.go",
    "apps/backend/internal/system/system.go",
    "apps/backend/internal/system/toolretention/scheduler.go",
    "apps/backend/internal/system/dataretention/scheduler.go",
    "apps/backend/internal/system/cleanup/schedule_test.go",
    "apps/backend/internal/system/toolretention/handler.go",
    "apps/backend/internal/system/toolretention/handler_test.go",
    "apps/backend/internal/system/toolretention/scheduler_test.go",
    "apps/backend/internal/system/dataretention/handler.go",
    "apps/backend/internal/system/dataretention/handler_test.go",
    "apps/backend/internal/system/dataretention/scheduler_test.go",
    "apps/backend/internal/system/system_authz_test.go",
    "apps/web/e2e/helpers/usage-history-native.ts",
    "apps/backend/internal/system/dataretention/operations.go",
    "apps/backend/internal/system/dataretention/service.go",
    "apps/backend/internal/system/toolretention/operations.go",
    "apps/backend/internal/system/toolretention/service.go",
    "apps/backend/internal/system/cleanup/review_fixes_test.go",
    "apps/backend/internal/system/cleanup/scheduled_run.go"
  ],
  "scenarios": [
    {
      "id": "schedule-1",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-004.1"
      ],
      "owner": "04-schedule",
      "setup": "Both legacy schedules with different scopes and backup choices, disabled installations and an interrupted legacy job",
      "action": "Upgrade twice, restart, trigger overlapping due checks and then explicitly replace the schedule",
      "expected": "Each prior approval shall retain its original scope and cadence until replaced. No duplicate or broader cleanup shall run. New schedules shall default off and changing a one-time draft shall leave them untouched.",
      "check": "TestScheduleAdoption with reopened SQLite state, API result and exact before/after record comparison",
      "surfaces": []
    },
    {
      "id": "legacy-conflict",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-004.1"
      ],
      "owner": "04-schedule",
      "setup": "Both legacy families before and after ownership transfer",
      "action": "Submit every retired mutation including cancellation with administrator and member credentials and read status",
      "expected": "Authorized retired mutations return 409 cleanup_policy_adopted with no work queued, member attempts return 403 and sanitized reads succeed.",
      "check": "TestScheduleAdoption",
      "surfaces": []
    }
  ]
}
```

## Verification

Highest risk: Two enabled schedules silently become one more aggressive rule. Capture the before and after rows, stage journal, restart and duplicate-request observations. Use synthetic data only.

- AC-SYSTEM-PAGE-DATABASE-CLEANUP-004.1 — Both legacy schedules with different scopes and backup choices, disabled installations and an interrupted legacy job. Upgrade twice, restart, trigger overlapping due checks and then explicitly replace the schedule. Each prior approval shall retain its original scope and cadence until replaced. No duplicate or broader cleanup shall run. New schedules shall default off and changing a one-time draft shall leave them untouched. Proof via TestScheduleAdoption with reopened SQLite state, API result and exact before/after record comparison.

- AC-SYSTEM-PAGE-DATABASE-CLEANUP-004.1 — Both legacy families before and after ownership transfer. Submit every retired mutation including cancellation with administrator and member credentials and read status. Authorized retired mutations return 409 cleanup_policy_adopted with no work queued, member attempts return 403 and sanitized reads succeed. Proof via TestScheduleAdoption.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/system/cleanup ./internal/system/toolretention ./internal/system/dataretention ./internal/system/database ./internal/maintenance)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/models ./internal/task/repository/sqlite ./internal/task/changes ./internal/system ./internal/system/backups ./internal/backendapp ./cmd/kandev)
```

## Files likely touched

- `apps/backend/internal/system/cleanup/schedule.go`
- `apps/backend/internal/system/cleanup/store.go`
- `apps/backend/internal/system/system.go`
- `apps/backend/internal/system/toolretention/scheduler.go`
- `apps/backend/internal/system/dataretention/scheduler.go`
- `apps/backend/internal/system/cleanup/schedule_test.go`
- `apps/backend/internal/system/toolretention/handler.go`
- `apps/backend/internal/system/toolretention/handler_test.go`
- `apps/backend/internal/system/toolretention/scheduler_test.go`
- `apps/backend/internal/system/dataretention/handler.go`
- `apps/backend/internal/system/dataretention/handler_test.go`
- `apps/backend/internal/system/dataretention/scheduler_test.go`
- `apps/backend/internal/system/system_authz_test.go`
- `apps/web/e2e/helpers/usage-history-native.ts`

## Dependencies

03-one-time

## Risks

Two enabled schedules silently become one more aggressive rule.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/system-page/requirements/database-cleanup.md) and [design](../../specs/system-page/system-design/database-cleanup.md), section "Schedule continuity". Reuse adjacent tests and fixtures. Add newly discovered input paths to Scenarios before recording proof.

## Results

```json
[
  {
    "id": "schedule-1",
    "attempt": 1,
    "revision": "a6c2b6791ab5cb43fc172650abf8a2f689d98cf9",
    "observed": "TestScheduleAdoption plus schedule execution regressions passed for dual legacy scopes/choices, disabled installations, interrupted jobs, repeated upgrades, restart, overlapping due checks and explicit replacement. TestScheduleRunsNewRuleCleanupOnce, TestScheduleBackupApprovalRunsCleanupWithoutRecreatingBackup and TestMigratedRulesExecuteTheirOwnCleanup verified due passes actually execute cleanup exactly once, preserve per-rule backup/receipt behavior and record terminal outcomes. TestScheduledIncompleteScanBlocksMutation verified eligibility-budget skips on first or later pages accumulate coverage and block all mutation for both new and migrated schedules with an actionable failed scan outcome and unchanged data; TestStoppedServiceRejectsNewWork verified quiesced Analyze/Run/Shrink/Schedule/Cancel/tick reject new work after Stop and database invalidation without changing the persisted operation, and a fresh service/preview resumes after restart; package logs exited 0.",
    "digest": "2a39e2eadf37e655714b06ca138f9ff9cb5da32098e55a723737b3728319c1e3",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-core-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-scenario-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-integration-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/reviewer-regression-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-cleanup-full.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-cleanup-full.log": "1692002b0532431f91fd5281597e3a6d924620b94a63d69e02ad0739a081983d",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-core-tests.log": "762c6985dd78ef6ff036f2b498fd9c0077f6d8c34e8fe39a8a63bf507687dcb8",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-integration-tests.log": "c51e6dc3294824ea563b7565bbd0ebad97885f90a8056baeb1ebed8e69ed0b87",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-scenario-tests.log": "76de87b24d1809564d753147c5d770577c93f241d61fa70e688be52fd584f970",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/reviewer-regression-tests.log": "00d738e6b93055ddf721f2e5f70ff2407c67c2c3cfd8787efa8aebc85db9a7d1"
    }
  },
  {
    "id": "legacy-conflict",
    "attempt": 1,
    "revision": "a6c2b6791ab5cb43fc172650abf8a2f689d98cf9",
    "observed": "Adopted compatibility and scheduler tests passed for every retired mutation (including cancel) returning 409 cleanup_policy_adopted with no queued work, member requests returning 403, and sanitized status reads succeeding; package logs exited 0.",
    "digest": "2a39e2eadf37e655714b06ca138f9ff9cb5da32098e55a723737b3728319c1e3",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-core-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-scenario-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-integration-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/reviewer-regression-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-cleanup-full.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-cleanup-full.log": "1692002b0532431f91fd5281597e3a6d924620b94a63d69e02ad0739a081983d",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-core-tests.log": "762c6985dd78ef6ff036f2b498fd9c0077f6d8c34e8fe39a8a63bf507687dcb8",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-integration-tests.log": "c51e6dc3294824ea563b7565bbd0ebad97885f90a8056baeb1ebed8e69ed0b87",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/backend-scenario-tests.log": "76de87b24d1809564d753147c5d770577c93f241d61fa70e688be52fd584f970",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/reviewer-regression-tests.log": "00d738e6b93055ddf721f2e5f70ff2407c67c2c3cfd8787efa8aebc85db9a7d1"
    }
  }
]
```
