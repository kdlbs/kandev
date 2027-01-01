---
id: "02-progress-ui"
specification_version: 1
title: "Show maintenance progress"
status: done
wave: 2
depends_on:
  - "01-progress-status"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001
acceptance_criteria:
  - AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.1
  - AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.2
  - AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.3
  - AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.4
  - AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.5
  - AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.7
  - AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.8
system_design:
  - ../../specs/system-page/system-design/database-maintenance-progress.md
---

# Task 02: Show maintenance progress

## Summary

Users see a closable notice with progress during a long run of any operation. Its link opens the
database section, which shows the details to admins and members.

## In scope

- The query hook, the dismissal hook, the notice, the database section, and the copy map.
- Copy in all locale catalogs, and the delivery retention text in `operations.md`.
- Desktop and phone E2E tests.

## Out of scope

- Worker and endpoint behavior (task 01).
- Changes to the other application notices.
- The shrink suggestion (task 03).

## Acceptance

- The notice appears, updates, closes, and finishes as designed, and never hides a more important notice.
- A closed notice stays closed across a reload and a restart, and returns for a later run.
- The section shows every state on desktop and phone.
- A second or unknown operation renders with no new component. Only the copy map names an operation.

## ASCII UI preview

`UI-01: Progress notice` and `UI-02: Database section`. See the
[full preview](plan.md#ascii-ui-preview) for the other states. They cover
AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.1 to 001.5, 001.7,
and 001.8.

```text
UI-01 desktop
| (db) Cleaning up the database  Kandev may use more CPU until this finishes.    |
|                  [=====>       ] 42%, about 4 min left   [View progress]  [x]  |

UI-01 phone
| (db) Cleaning up the database    [x] |
|      Kandev may use more CPU until   |
|      this finishes.                  |
|      [====>     ] 42%, about 4 min   |
|      [View progress]                 |

UI-02 both
| Old delivery records                                     |
| Kandev removes these automatically. No action is needed. |
| Running since 12:46                 42%, about 4 min left|
| [===================>                                  ] |
| 561,612 processed                   775,000 remaining    |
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
      "id": "dismissal",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.4",
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.8"
      ],
      "owner": "02-progress-ui",
      "setup": "Render the hooks with two running operations and two user identities.",
      "action": "Close one operation, remount, then pass checking, running, idle, and running.",
      "expected": "Hidden for that user through checking and running, shown again after idle. The other operation and the other user are not affected. A storage error does not throw.",
      "check": "use-maintenance-progress.test.ts",
      "surfaces": []
    },
    {
      "id": "notice-content",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.1",
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.2",
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.7",
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.8"
      ],
      "owner": "02-progress-ui",
      "setup": "Render the notice region with checking, running, null estimate, a second operation of unknown kind, and a lost connection.",
      "action": "Change the status and expand the region.",
      "expected": "No notice for checking. No numbers for a null estimate. Changing values are outside the accessible live text. The lost connection comes first. The unknown kind shows general text and its progress.",
      "check": "app-notice-region.test.tsx",
      "surfaces": []
    },
    {
      "id": "progress-journey",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.1",
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.2",
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.3",
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.4",
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.5",
        "AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.7"
      ],
      "owner": "02-progress-ui",
      "setup": "Replace the status response with delivery cleanup running at 42 percent.",
      "action": "Open the board, wait for a higher value, follow the link, close the notice, reload, change to waiting, then to idle.",
      "expected": "The value updates without a reload. The link shows the database section. The notice stays closed after reload while the section shows progress, then paused, then up to date. Phone targets are at least 44px with no horizontal overflow.",
      "check": "Playwright chromium and mobile-chrome, with a UI review of each surface",
      "cadence": "integrated",
      "surfaces": [
        "desktop/notice",
        "desktop/section",
        "phone/notice",
        "phone/section"
      ]
    }
  ]
}
```

## Verification

The most likely failure is a notice that returns after a restart, because the new
process first reports `checking`. `dismissal` covers that order.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run hooks/domains/system/use-maintenance-progress.test.ts components/app-status-bar/app-notice-region.test.tsx components/settings/system/database-cleanup.test.tsx)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check && pnpm run i18n:parity)
(cd apps/web && pnpm e2e:run --project chromium e2e/tests/system/database-maintenance-progress.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome e2e/tests/system/mobile-database-maintenance-progress.spec.ts)
```

## Files likely touched

The web and documentation files in the scenario inputs. The backend files belong to
task 01 and are listed because the journey depends on them.

## Dependencies

Task 01 supplies the endpoint and its response fields.

## Risks

- `AppNoticeBar` is shared. Its new props must not change the other notices.
- `AppNoticeRegion` is on every page, so a query failure there must render nothing.
- The zh-tw, zh-hk, and pseudo catalogs are generated. Run their scripts.

## Parallelism

`sequential`

## Inputs

- System design: Notice, Database section.
- `ConnectionLostNotice`, `use-database-size-warning.ts`, and `use-database-stats.ts` as patterns.

## Results

In the disposable instance, a closed notice stayed closed across a reload and a
restart, and a second browser still showed it.

```json
[
  {
    "id": "dismissal",
    "attempt": 1,
    "revision": "24cff3edc3 plus uncommitted changes",
    "digest": "a2686b5828a9d5d190581f32ebdc27722f0adebc7e4ae350e041f13da9b736e6",
    "observed": "Closed state is per user and operation and clears only at idle",
    "evidence": [
      "apps/web/.pr-assets/evidence/web-unit.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/evidence/web-unit.log": "410c232f09ebb5aca2fbef99e2687a79d9b57ace475a3510f1909dce907945d9"
    },
    "verdict": "pass"
  },
  {
    "id": "notice-content",
    "attempt": 1,
    "revision": "24cff3edc3 plus uncommitted changes",
    "digest": "a2686b5828a9d5d190581f32ebdc27722f0adebc7e4ae350e041f13da9b736e6",
    "observed": "Checking shows no notice, null estimates show no numbers, unknown kinds use general text",
    "evidence": [
      "apps/web/.pr-assets/evidence/web-unit.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/evidence/web-unit.log": "410c232f09ebb5aca2fbef99e2687a79d9b57ace475a3510f1909dce907945d9"
    },
    "verdict": "pass"
  },
  {
    "id": "progress-journey",
    "attempt": 1,
    "revision": "24cff3edc3 plus uncommitted changes",
    "digest": "a2686b5828a9d5d190581f32ebdc27722f0adebc7e4ae350e041f13da9b736e6",
    "observed": "Notice updates, closes across reload, links to the section, pauses and finishes",
    "evidence": [
      "apps/web/.pr-assets/evidence/e2e-desktop.log",
      "apps/web/.pr-assets/evidence/e2e-phone.log"
    ],
    "sha256": {
      "apps/web/.pr-assets/evidence/e2e-desktop.log": "3bb38a5e9ba7c88a1e71fd08aabf5b0859418c891ca1000c7dde8dce72c286c3",
      "apps/web/.pr-assets/evidence/e2e-phone.log": "4d9f6cd20ff8e3260064fc808f7d2c89f45cd3f235263af15868e1d4a43f76db",
      "apps/web/.pr-assets/cleanup-impl/desktop-B.png": "dd2ff908cb38645f513b4adbe64a56b8e29a68f3da049f6dcf7929d6ed410446",
      "apps/web/.pr-assets/cleanup-impl/desktop-settings-after.png": "90ff2ebe288e6602578d3b9856c955a040a41e051ccc7e1e60d9cb4e158f9296",
      "apps/web/.pr-assets/cleanup-impl/phone-B.png": "53429cde17988fbb3de1feabc215d73201935e00150e0280c04b8ae809c67872",
      "apps/web/.pr-assets/cleanup-impl/phone-settings-after.png": "d155e3f014236ea079037de9971d57793afaa9620b290ff7af8f7fc9cce945be"
    },
    "verdict": "pass",
    "review": {
      "desktop/notice": {
        "capture": "apps/web/.pr-assets/cleanup-impl/desktop-B.png",
        "simplicity_verdict": "pass",
        "simplicity": "One row with one link and one close control",
        "visual_verdict": "pass",
        "visual": "Matches the approved mock in order, tone and size"
      },
      "desktop/section": {
        "capture": "apps/web/.pr-assets/cleanup-impl/desktop-settings-after.png",
        "simplicity_verdict": "pass",
        "simplicity": "State, bar and counts in one block",
        "visual_verdict": "pass",
        "visual": "Matches the approved mock"
      },
      "phone/notice": {
        "capture": "apps/web/.pr-assets/cleanup-impl/phone-B.png",
        "simplicity_verdict": "pass",
        "simplicity": "Title with close, body, bar, action in reading order",
        "visual_verdict": "pass",
        "visual": "Stacked like the mock without overflow"
      },
      "phone/section": {
        "capture": "apps/web/.pr-assets/cleanup-impl/phone-settings-after.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same information as desktop",
        "visual_verdict": "pass",
        "visual": "Counts and bar fit the card without overflow"
      }
    }
  }
]
```
