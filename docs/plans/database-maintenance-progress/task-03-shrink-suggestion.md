---
id: "03-shrink-suggestion"
specification_version: 1
title: "Suggest shrinking after maintenance"
status: done
wave: 3
depends_on:
  - "01-progress-status"
  - "02-progress-ui"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002
acceptance_criteria:
  - AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.1
  - AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.2
  - AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.3
  - AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.4
system_design:
  - ../../specs/system-page/system-design/database-maintenance-progress.md
---

# Task 03: Suggest shrinking after maintenance

## Summary

When a long run of any operation leaves much unused space, administrators see how much and can
shrink the file with one confirmed action. Kandev never starts it by itself.

## In scope

- The last finish time in the registry, the file-space read, the limits, and the `shrink` response field.
- The finished notice, the section action, and its confirmation.
- Copy in all locale catalogs, and the shrink advice in `operations.md`.

## Out of scope

- Automatic or scheduled shrinking.
- Changes to the vacuum job, the Vacuum row, or the user-started cleanup.

## Acceptance

- The suggestion appears only above both limits, only for administrators, and clears after a shrink.
- No shrink starts without the confirmation or without enough known disk space.

## ASCII UI preview

`UI-03: Shrink suggestion`. See the [full preview](plan.md#ascii-ui-preview). It
covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.1 to 002.4.

```text
| (db) Database cleanup finished  5.1 GB of the file is now unused.               |
|                                                        [Shrink database]  [x]   |

| Cleanup finished                                         |
| 5.1 GB of the database file is unused.                   |
| Kandev reuses this space. Shrink the file to give it     |
| back to your disk.                      [Shrink database]|
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/system/cleanup/measure.go",
    "apps/backend/internal/system/cleanup/measure_cache_test.go",
    "apps/backend/internal/system/database/sqlite_file_space_test.go",
    "apps/backend/internal/system/database/stats.go",
    "apps/backend/internal/system/maintenance/progress.go",
    "apps/backend/internal/system/maintenance/progress_test.go",
    "apps/backend/internal/system/maintenance_shrink.go",
    "apps/backend/internal/system/maintenance_shrink_test.go",
    "apps/backend/internal/system/system.go",
    "apps/backend/internal/system/system_routes_test.go",
    "apps/backend/internal/task/deliveryretention/worker.go",
    "apps/backend/internal/task/deliveryretention/worker_progress_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_backlog.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_backlog_test.go",
    "apps/web/components/app-status-bar/app-notice-bar.tsx",
    "apps/web/components/app-status-bar/app-notice-region.test.tsx",
    "apps/web/components/app-status-bar/app-notice-region.tsx",
    "apps/web/components/app-status-bar/app-status-surface-provider.test.tsx",
    "apps/web/components/app-status-bar/maintenance-progress-notice.tsx",
    "apps/web/components/app-status-bar/shrink-suggestion-notice.tsx",
    "apps/web/components/settings/system/cleanup-test-fixtures.tsx",
    "apps/web/components/settings/system/database-cleanup.tsx",
    "apps/web/components/settings/system/database-shrink.test.tsx",
    "apps/web/components/settings/system/database-shrink.tsx",
    "apps/web/components/settings/system/maintenance-progress-section.tsx",
    "apps/web/components/system-info-query-provider.tsx",
    "apps/web/e2e/helpers/database-maintenance-progress.ts",
    "apps/web/e2e/tests/system/database-maintenance-progress.spec.ts",
    "apps/web/e2e/tests/system/mobile-database-maintenance-progress.spec.ts",
    "apps/web/hooks/domains/system/system-info-query.ts",
    "apps/web/hooks/domains/system/use-maintenance-progress.test.ts",
    "apps/web/hooks/domains/system/use-maintenance-progress.ts",
    "apps/web/hooks/domains/system/use-maintenance-text.ts",
    "apps/web/lib/api/domains/system-api.ts",
    "apps/web/lib/system/maintenance-operation-copy.ts",
    "apps/web/lib/system/maintenance-shrink.test.ts",
    "apps/web/lib/system/maintenance-shrink.ts",
    "apps/web/lib/types/system.ts",
    "apps/web/src/locales/en/system.json",
    "apps/web/src/locales/fr/system.json",
    "apps/web/src/locales/ja/system.json",
    "apps/web/src/locales/ko/system.json",
    "apps/web/src/locales/pseudo/system.json",
    "apps/web/src/locales/pt-pt/system.json",
    "apps/web/src/locales/zh-cn/system.json",
    "apps/web/src/locales/zh-hk/system.json",
    "apps/web/src/locales/zh-tw/system.json",
    "docs/public/operations.md",
    "docs/specs/ui/requirements/application-recovery-notices.md",
    "docs/specs/ui/system-design/application-recovery-notices.md"
  ],
  "scenarios": [
    {
      "id": "shrink-limits",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.1"
      ],
      "owner": "03-shrink-suggestion",
      "setup": "Use a fake file-space reader below and above each limit, one that fails, and none for PostgreSQL.",
      "action": "Finish a short run and a long run of two operations, read the endpoint, then lower the unused size and read again.",
      "expected": "A suggestion only when both limits are met after a long run of either operation. It clears on the next read. File space is never read before a long run finishes. A read error gives null.",
      "check": "TestMaintenanceShrinkSuggestion",
      "surfaces": []
    },
    {
      "id": "shrink-action",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.1",
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.3",
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.4"
      ],
      "owner": "03-shrink-suggestion",
      "setup": "Render the notice and section as an administrator and a member, with enough, too little, and unknown disk space.",
      "action": "Close each notice, open the confirmation, cancel, confirm, and return a job failure.",
      "expected": "Members get no suggestion. Cancel starts nothing. The action is disabled with a reason without enough known space. A failure shows an error and allows a retry.",
      "check": "database-shrink.test.tsx",
      "surfaces": []
    },
    {
      "id": "shrink-journey",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.1",
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.2",
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.4"
      ],
      "owner": "03-shrink-suggestion",
      "setup": "Replace the status responses with a finished run and 5 GB unused. Use the real vacuum job of the test database.",
      "action": "Follow the notice link, confirm the shrink, and wait for the job.",
      "expected": "No job starts before confirmation. The confirmation states the write block. After success the notice disappears without a reload. Phone targets are at least 44px with no horizontal overflow.",
      "check": "Playwright chromium and mobile-chrome, with a UI review of each surface",
      "surfaces": [
        "desktop/finished-notice",
        "desktop/confirmation",
        "phone/finished-notice",
        "phone/confirmation"
      ]
    }
  ]
}
```

## Verification

The most serious failure is a shrink that starts without a clear decision while
agents work. `shrink-journey` checks that no job starts before confirmation.

```bash
(cd apps/backend && go test -trimpath -race ./internal/system -run '^TestMaintenanceShrinkSuggestion$')
(cd apps/web && pnpm exec vitest run components/settings/system/database-shrink.test.tsx components/app-status-bar/app-notice-region.test.tsx)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check && pnpm run i18n:parity)
(cd apps/web && pnpm e2e:run --project chromium e2e/tests/system/database-maintenance-progress.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome e2e/tests/system/mobile-database-maintenance-progress.spec.ts)
```

## Files likely touched

The registry, database, route, notice, section, shrink, locale, documentation, and
E2E files in the scenario inputs.

## Dependencies

Task 01 supplies the registry and endpoint. Task 02 supplies the notice and section.

## Risks

- The file-space read uses the reader pool. During a shrink it can fail, so the
  suggestion can disappear until the next read.

## Parallelism

`sequential`

## Inputs

- System design: Shrink suggestion.
- `readSQLitePageFactsContext`, `reviewCapacity`, `CleanupDialogShell`, and `vacuumDatabase` as patterns.

## Results

In the disposable instance, the shrink reduced the file from 2.6 GB to 7 MB, and
the notice cleared without a reload. That run found two defects, now fixed with
regression tests: a cancelled storage request was cached for 15 seconds, and an
open settings page kept a status from before the end of the run. Both hid the
shrink action.

```json
[
  {
    "id": "shrink-limits",
    "attempt": 1,
    "revision": "24cff3edc3 plus uncommitted changes",
    "digest": "264014564a7babff51822e38d3ec125da5d3fa7a4934fc73b917d9bb57047f25",
    "observed": "Suggestion needs both limits after a long run and clears after a shrink; the real SQLite reader is covered",
    "evidence": [
      "apps/web/.pr-assets/evidence/go-system.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/evidence/go-system.log": "4e2158b0b30c88a73f3044997a79cd79ed1d0a64f94327d8739146e2eb91c9c4"
    },
    "verdict": "pass"
  },
  {
    "id": "shrink-action",
    "attempt": 1,
    "revision": "24cff3edc3 plus uncommitted changes",
    "digest": "264014564a7babff51822e38d3ec125da5d3fa7a4934fc73b917d9bb57047f25",
    "observed": "Members see nothing, cancel starts nothing, missing space disables with a reason, failure allows a retry",
    "evidence": [
      "apps/web/.pr-assets/evidence/web-unit.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/evidence/web-unit.log": "410c232f09ebb5aca2fbef99e2687a79d9b57ace475a3510f1909dce907945d9"
    },
    "verdict": "pass"
  },
  {
    "id": "shrink-journey",
    "attempt": 1,
    "revision": "24cff3edc3 plus uncommitted changes",
    "digest": "264014564a7babff51822e38d3ec125da5d3fa7a4934fc73b917d9bb57047f25",
    "observed": "No job before confirmation; the notice clears after success without a reload",
    "evidence": [
      "apps/web/.pr-assets/evidence/e2e-desktop.log",
      "apps/web/.pr-assets/evidence/e2e-phone.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/evidence/e2e-desktop.log": "3bb38a5e9ba7c88a1e71fd08aabf5b0859418c891ca1000c7dde8dce72c286c3",
      "apps/web/.pr-assets/evidence/e2e-phone.log": "4d9f6cd20ff8e3260064fc808f7d2c89f45cd3f235263af15868e1d4a43f76db",
      "apps/web/.pr-assets/cleanup-impl/desktop-D.png": "1943aa9dd8b53b6b68f57c12c04f1eb2b3a7ed1b062f61615d370f75f43abfdf",
      "apps/web/.pr-assets/cleanup-impl/desktop-dialog.png": "d9ed356da5c43915ac623d378dce80d7e2933c2020111ee29052d2ab74244281",
      "apps/web/.pr-assets/cleanup-impl/phone-D.png": "01b4bc4ccc0c31edfbadda92803e743d988b02151c66928dc9369840f62eaaab",
      "apps/web/.pr-assets/cleanup-impl/phone-dialog.png": "b9dc3cb8de8d64e2df67c0ee261391471b9bc8543cf462c00c355ae411ef9768"
    },
    "verdict": "pass",
    "review": {
      "desktop/finished-notice": {
        "capture": "apps/web/.pr-assets/cleanup-impl/desktop-D.png",
        "simplicity_verdict": "pass",
        "simplicity": "One sentence, one link, one close control",
        "visual_verdict": "pass",
        "visual": "Matches the approved mock"
      },
      "desktop/confirmation": {
        "capture": "apps/web/.pr-assets/cleanup-impl/desktop-dialog.png",
        "simplicity_verdict": "pass",
        "simplicity": "Two-line question with two choices",
        "visual_verdict": "pass",
        "visual": "Compact dialog like the mock"
      },
      "phone/finished-notice": {
        "capture": "apps/web/.pr-assets/cleanup-impl/phone-D.png",
        "simplicity_verdict": "pass",
        "simplicity": "Title with close, body, action",
        "visual_verdict": "pass",
        "visual": "Stacked like the mock without overflow"
      },
      "phone/confirmation": {
        "capture": "apps/web/.pr-assets/cleanup-impl/phone-dialog.png",
        "simplicity_verdict": "pass",
        "simplicity": "Two equal actions in reach",
        "visual_verdict": "pass",
        "visual": "Content-sized sheet, left-aligned like the mock"
      }
    }
  }
]
```
