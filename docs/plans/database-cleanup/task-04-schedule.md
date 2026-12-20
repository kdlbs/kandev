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
    "apps/backend/internal/system/cleanup/scheduled_run.go",
    "apps/backend/internal/system/dataretention/store.go",
    "apps/backend/internal/system/toolretention/store.go"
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
[{"id":"schedule-1","attempt":1,"revision":"09f59dfcefbdaeca4b12fc319e91c97dd9f661e1","observed":"TestScheduleAdoption and scheduled-run suites passed for dual legacy scopes, disabled installs, interrupted jobs, repeated upgrades, restart, overlapping due checks and explicit replacement. Review fixes defer pending legacy preparation, apply legacy defaults before age validation, preserve first-mutation/aged-out receipt state, honor Replaced schedules, block analysis workers only when adoption blocks work, and poll schedule preparation to completion; regression tests in the cleanup and retention store suites passed.","digest":"1382537de2f77cef985a965831f6f880674d3d09d2b7c87a7c105868c6b0cf37","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-package-tests.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-sqlite-tests.log"],"sha256":{"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-package-tests.log":"53cf8b3cf7a96eeae39cfe7fe01504206934ea48e7f84b54f95f863ccadceaaf","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-sqlite-tests.log":"3a3618b596938bbb71a26c0f9da979e409b151d4b46799154a52d92c27240ce6"}},{"id":"schedule-1","attempt":2,"revision":"625b5a7ce8bd736088702199d3df2f189fd07664","resolution":"Refreshed for database cleanup review-fix batch; prior passing attempt retained.","observed":"Fresh cleanup, database, changes and targeted SQLite suites passed; schedule adoption, due ticks, legacy 409 conflicts and member gating remain covered by the passing suites.","digest":"7a3c5e61059d3e73a7addeef8b50811309aa6ba700441e5ef4cb92d9c84e7369","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/backend-package-tests.log"],"sha256":{"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/backend-package-tests.log":"c3e80f3cfeb2856a38bec8bec5e25f091afde36e283998252636578ee4390b24"}},{"id":"legacy-conflict","attempt":1,"revision":"09f59dfcefbdaeca4b12fc319e91c97dd9f661e1","observed":"Adopted compatibility and scheduler tests passed for both retired retention endpoints returning 409 cleanup_policy_adopted with no queued work, member 403 responses and sanitized read status. Legacy ownership is now checked inside mutation transactions using the updated legacy store probes, and desktop E2E confirms legacy writes remain read-only after adoption.","digest":"1382537de2f77cef985a965831f6f880674d3d09d2b7c87a7c105868c6b0cf37","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-package-tests.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-sqlite-tests.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/e2e-desktop-final.log"],"sha256":{"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-package-tests.log":"53cf8b3cf7a96eeae39cfe7fe01504206934ea48e7f84b54f95f863ccadceaaf","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/backend-sqlite-tests.log":"3a3618b596938bbb71a26c0f9da979e409b151d4b46799154a52d92c27240ce6","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/e2e-desktop-final.log":"f93d8491ffd97df3365161d2723afe09697101c430f65b896a2e555a4eabf9a2"}},{"id":"legacy-conflict","attempt":2,"revision":"625b5a7ce8bd736088702199d3df2f189fd07664","resolution":"Refreshed for database cleanup review-fix batch; prior passing attempt retained.","observed":"Fresh cleanup, database, changes and targeted SQLite suites passed; schedule adoption, due ticks, legacy 409 conflicts and member gating remain covered by the passing suites.","digest":"7a3c5e61059d3e73a7addeef8b50811309aa6ba700441e5ef4cb92d9c84e7369","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/backend-package-tests.log"],"sha256":{"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/backend-package-tests.log":"c3e80f3cfeb2856a38bec8bec5e25f091afde36e283998252636578ee4390b24"}}]
```

