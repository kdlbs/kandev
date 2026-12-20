---
id: "06-review"
specification_version: 1
title: "Review, execution and recovery"
status: done
wave: 6
depends_on: ["05-workspace"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-005
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-006
acceptance_criteria:
  - AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.1
  - AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.2
  - AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.1
  - AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.2
system_design:
  - ../../specs/system-page/system-design/database-cleanup.md
---

# Task 06: Review, execution and recovery

## Summary

Make irreversible choices and actual outcomes visible. Connect review, irreversible choices, progress, terminal receipts, schedule editing and safe recovery.

## In scope

Connect review, irreversible choices, progress, terminal receipts, schedule editing and safe recovery. Mount the integrated flow in DataLogsSettings. Replace legacy card E2E selectors and retain their old versus recent message and backup readbacks. Update public Data & Logs guidance and every supported locale.

Enable production adoption and mount DataLogsSettings together. Move BackupsTable to Backups. Update redirects, discovery, hash aliases, tab order, member gating and native usage helpers. Keep database metadata and all original maintenance selectors, confirmation dialogs and permissions. Run the entire workspace journey in both browser projects. Update operations and coverage, mark only the replaced controls in prior specs and the shared-cutoff decision as superseded, preserving owner safeguards and historic references.

## Out of scope

Changing backend eligibility or adding reporting dashboards.

## Acceptance

- The interface must disclose scope, permanent losses, protected usage, space needs and backup choice before confirmation. It must reconnect to the running job, show phase-specific cancellation and report actual database and net disk changes separately.
- The page must retain completed work and expose only safe retries, retire consumed estimates, require separate authorization for schedule changes and prevent unauthorized actions. Desktop and phone must expose equivalent controls without clipping or obscured focus.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview) for AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.1, AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.2.

UI-05: Review cleanup, desktop dialog / phone bottom drawer
```text
Review one-time cleanup          | Review one-time cleanup
Scope, ages, categories, losses  | Scope, ages and losses
Always kept: chat and all usage  | Always kept: chat and usage
[x] Verified backup              | [x] Verified backup
[x] Shrink after cleanup         | [x] Shrink after cleanup
Space check and restore warning  | Space and restore warning
[Back]       [Run cleanup once]  | [Back] [Run cleanup once]
```

UI-06: Database, progress and terminal receipts on both layouts
```text
Verifying backup... [Cancel]
Removing details... [Stop cleanup]
Shrinking... [Cannot cancel]
Cleanup saved. Low space. [Retry shrink]
Database down 2.68 GiB / Disk use up 20.10 GiB [Manage backups]
Automatic cleanup: off [Set schedule]
```

Keep title and actions fixed around scrolling review content on phones. Stack results by stage. The checked shrink box illustrates an explicit choice.


UI-07: Database, scope and maintenance (desktop / phone)
```text
[Finished or archived v] [Custom v] | [Task scope v]
Tool results [30 days]             | [Custom ages v]
Diffs [90 days]  Jobs [7 days]     | Bottom drawer: ages / apply
Details > Driver, Path, WAL, Schema, Logical totals [Retry]
[Set size warning]   Size warning [Edit] [Disable]
Database maintenance: [Run vacuum] [Run optimize]
Danger area: [Factory reset]
```

Stack actions on phones. Inactive scope warns about unfinished tasks. Review repeats scope and each age. The Details drawer keeps a scrollable body.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/settings/system/data-logs-settings.tsx",
    "apps/web/components/settings/system/database-cleanup.tsx",
    "apps/web/components/settings/system/cleanup-review.tsx",
    "apps/web/hooks/domains/system/use-database-cleanup.ts",
    "apps/web/lib/api/domains/system-api.ts",
    "apps/web/components/settings/system/cleanup-review.test.tsx",
    "apps/web/src/locales/en/system.json",
    "apps/web/src/locales/fr/system.json",
    "apps/web/src/locales/ja/system.json",
    "apps/web/src/locales/ko/system.json",
    "apps/web/src/locales/pseudo/system.json",
    "apps/web/src/locales/pt-pt/system.json",
    "apps/web/src/locales/zh-cn/system.json",
    "apps/web/src/locales/zh-hk/system.json",
    "apps/web/src/locales/zh-tw/system.json",
    "apps/web/e2e/tests/system/database-cleanup.spec.ts",
    "apps/web/e2e/tests/system/mobile-database-cleanup.spec.ts",
    "apps/web/e2e/tests/system/tool-payload-retention.spec.ts",
    "apps/web/e2e/tests/system/archived-data-retention.spec.ts",
    "apps/web/e2e/tests/system/mobile-tool-payload-retention.spec.ts",
    "apps/web/src/settings-routes.tsx",
    "apps/web/src/settings-routes.test.ts",
    "apps/web/src/settings-route-helpers.test.ts",
    "apps/web/lib/settings-discovery/catalog/system.ts",
    "apps/web/components/settings/system/backups-table.tsx",
    "apps/web/components/settings/system/database-stats-card.tsx",
    "apps/web/components/settings/system/database-stats-card.test.tsx",
    "apps/web/e2e/helpers/usage-history-native.ts",
    "apps/web/e2e/helpers/tool-payload-retention.ts",
    "apps/web/e2e/tests/auth/data-storage-gating-helpers.ts",
    "apps/web/e2e/tests/system/backups-page.spec.ts",
    "apps/web/e2e/tests/system/restore-dialog.spec.ts",
    "apps/web/e2e/tests/system/restore-reconnect.spec.ts",
    "apps/web/e2e/tests/system/mobile-restore-reconnect.spec.ts",
    "apps/web/e2e/tests/system/settings-header-tabs.spec.ts",
    "apps/web/e2e/tests/system/mobile-settings-header-tabs.spec.ts",
    "apps/web/e2e/tests/system/database-page.spec.ts",
    "apps/web/e2e/tests/system/mobile-database-page.spec.ts",
    "apps/web/e2e/tests/system/mobile-archived-data-retention.spec.ts",
    "apps/web/e2e/tests/auth/system-data-storage-member-gating.spec.ts",
    "apps/web/e2e/tests/auth/mobile-system-data-storage-member-gating.spec.ts",
    "apps/web/e2e/tests/layout/stats-usage-history.spec.ts",
    "apps/web/e2e/tests/layout/mobile-stats-usage-history.spec.ts",
    "docs/public/operations.md",
    "docs/public/coverage.json",
    "docs/decisions/2026-10-28-git-turn-history-and-unified-compaction.md",
    "docs/specs/system-page/requirements/tool-payload-retention.md",
    "docs/specs/system-page/requirements/archived-data-retention.md",
    "docs/specs/system-page/system-design/tool-payload-retention.md",
    "docs/specs/system-page/system-design/archived-data-retention.md",
    "docs/specs/system-page/system-design/history-compaction.md",
    "docs/specs/system-page/system-design/system-data-storage-pages.md",
    "apps/backend/internal/system/system.go",
    "apps/backend/internal/system/cleanup/schedule.go",
    "apps/backend/internal/system/cleanup/schedule_test.go",
    "apps/web/components/settings/system/database-cleanup.test.tsx",
    "apps/web/e2e/helpers/archived-data-retention.ts",
    "apps/backend/internal/backendapp/cleanup_candidates.go",
    "apps/web/e2e/helpers/tool-payload-retention.test.ts",
    "apps/web/e2e/helpers/database-stats.ts",
    "apps/web/e2e/helpers/restore-reconnect.ts",
    "docs/public/organizations.md",
    "docs/public/remote-cloud-environment.md",
    "docs/decisions/2026-12-17-database-cleanup.md",
    "apps/web/components/settings/settings-target-provider.tsx",
    "apps/web/lib/settings-discovery/target.ts",
    "apps/web/lib/types/system.ts",
    "docs/plans/database-cleanup/previews/analyzing.png",
    "docs/plans/database-cleanup/previews/backup-error.png",
    "docs/plans/database-cleanup/previews/backup.png",
    "docs/plans/database-cleanup/previews/before.png",
    "docs/plans/database-cleanup/previews/cleanup.png",
    "docs/plans/database-cleanup/previews/complete.png",
    "docs/plans/database-cleanup/previews/custom.png",
    "docs/plans/database-cleanup/previews/details.png",
    "docs/plans/database-cleanup/previews/empty.png",
    "docs/plans/database-cleanup/previews/error.png",
    "docs/plans/database-cleanup/previews/idle.png",
    "docs/plans/database-cleanup/previews/loading.png",
    "docs/plans/database-cleanup/previews/offline.png",
    "docs/plans/database-cleanup/previews/partial.png",
    "docs/plans/database-cleanup/previews/phone-analyzing.png",
    "docs/plans/database-cleanup/previews/phone-before.png",
    "docs/plans/database-cleanup/previews/phone-complete.png",
    "docs/plans/database-cleanup/previews/phone-custom.png",
    "docs/plans/database-cleanup/previews/phone-details.png",
    "docs/plans/database-cleanup/previews/phone-ready.png",
    "docs/plans/database-cleanup/previews/phone-review.png",
    "docs/plans/database-cleanup/previews/ready.png",
    "docs/plans/database-cleanup/previews/review.png",
    "docs/plans/database-cleanup/previews/schedule.png",
    "docs/plans/database-cleanup/previews/shrink.png",
    "docs/plans/database-cleanup/previews/stale.png",
    "docs/plans/database-cleanup/previews/warning.png",
    "docs/plans/database-cleanup/previews.md",
    "apps/backend/internal/system/cleanup/review_fixes_test.go",
    "apps/web/components/settings/system/cleanup-review-capacity.test.tsx",
    "apps/backend/internal/system/cleanup/goleak_test.go",
    "apps/backend/internal/task/changes/history_cleanup_expired.go",
    "apps/backend/internal/system/cleanup/runner_remove.go",
    "apps/web/lib/types/system-maintenance.ts",
    ".changelog/pr-6020.json",
    "apps/backend/internal/db/sqlguard/exemptions.json",
    "apps/web/components/settings/system/cleanup-workspace-hooks.ts",
    "apps/web/components/settings/system/database-details.tsx"
  ],
  "scenarios": [
    {
      "id": "review-1",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.1"
      ],
      "owner": "06-review",
      "setup": "Eligible and excluded tasks, manual draft, schedule off and protected usage",
      "action": "Review selections, choose backup and optional shrink, confirm by keyboard or touch, navigate away and return",
      "expected": "The interface shall disclose scope, permanent losses, protected usage, space needs and backup choice before confirmation. It shall reconnect to the running job, show phase-specific cancellation and report actual database and net disk changes separately.",
      "check": "confirm one time in Chromium and mobile Chrome with screenshots, focus checks and independent persisted readback",
      "surfaces": [
        "desktop/review",
        "desktop/backup",
        "desktop/cleanup",
        "desktop/shrink",
        "desktop/complete",
        "phone/review",
        "phone/backup",
        "phone/cleanup",
        "phone/shrink",
        "phone/complete"
      ]
    },
    {
      "id": "review-2",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.2"
      ],
      "owner": "06-review",
      "setup": "Backup failure, partial cleanup, shrink failure, saved legacy schedule and a read-only user",
      "action": "Retry the failed phase, reload results and independently edit recurrence",
      "expected": "The page shall retain completed work and expose only safe retries, retire consumed estimates, require separate authorization for schedule changes and prevent unauthorized actions. Desktop and phone shall expose equivalent controls without clipping or obscured focus.",
      "check": "recover each stage in Chromium and mobile Chrome with screenshots, focus checks and independent persisted readback",
      "surfaces": [
        "desktop/backup-error",
        "desktop/partial",
        "desktop/shrink-error",
        "desktop/schedule",
        "desktop/read-only",
        "phone/backup-error",
        "phone/partial",
        "phone/shrink-error",
        "phone/schedule",
        "phone/read-only"
      ]
    },
    {
      "id": "mounted-workspace-1",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.1"
      ],
      "owner": "06-review",
      "setup": "Cold load, cached measurements, partial failure, unavailable engine and slow refresh",
      "action": "Open Data & Logs, retry one failed source and switch between database and backups",
      "expected": "The page shall show usable data progressively with source timestamps, preserve draft choices and distinguish unavailable data from zero. It shall show growth since comparable samples, separate recovery copies and expose backup management without automatically deleting copies.",
      "check": "database-cleanup.spec.ts and mobile-database-cleanup.spec.ts with screenshots and server readback",
      "surfaces": [
        "desktop/loading",
        "desktop/refresh",
        "desktop/source-error",
        "desktop/unsupported",
        "desktop/details",
        "phone/loading",
        "phone/refresh",
        "phone/source-error",
        "phone/unsupported",
        "phone/details"
      ]
    },
    {
      "id": "mounted-workspace-2",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.2"
      ],
      "owner": "06-review",
      "setup": "Overlapping stale and live scans, no matches and interrupted network",
      "action": "Change the period, analyze, reconnect, cancel and retry with matching data",
      "expected": "The page shall show one current result, clearly identify partial progress, reject late responses, disable review until fresh and explain empty, stale and error states with the next action. Both former settings links shall reach the new page.",
      "check": "database-cleanup.spec.ts and mobile-database-cleanup.spec.ts with screenshots and server readback",
      "surfaces": [
        "desktop/analyzing",
        "desktop/stale",
        "desktop/empty",
        "desktop/error",
        "desktop/offline",
        "desktop/ready",
        "phone/analyzing",
        "phone/stale",
        "phone/empty",
        "phone/error",
        "phone/offline",
        "phone/ready"
      ]
    },
    {
      "id": "route-cutover",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.2",
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.1",
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.2"
      ],
      "owner": "06-review",
      "setup": "Authenticated member and administrator fixtures with both historical deep links and previous backup URLs",
      "action": "Navigate through discovery, legacy links and keyboard tabs. Inspect Details, customize ages and scope, invoke maintenance confirmations, then run cleanup and reload usage history.",
      "expected": "Links land on correct tabs, Logs goes left to Backups, members cannot mutate, maintenance actions retain intended dialogs and status, and recorded usage is identical.",
      "check": "database-cleanup, member gating and stats usage history browser suites",
      "surfaces": [
        "desktop/warning",
        "desktop/custom",
        "desktop/maintenance",
        "desktop/legacy-links",
        "desktop/backups",
        "desktop/member",
        "desktop/details-retry",
        "phone/warning",
        "phone/custom",
        "phone/maintenance",
        "phone/legacy-links",
        "phone/backups",
        "phone/member",
        "phone/details-retry"
      ]
    }
  ]
}
```

## Verification

Highest risk: A backup increases disk usage while the receipt claims overall savings. Capture each named surface in both themes at desktop and 320/390 px phone widths. Verify touch, keyboard, 200% zoom, long translations, focus return, safe areas and no horizontal overflow. Record simplicity and visual quality separately. Check the persisted result after reload.

- AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.1 — Eligible and excluded tasks, manual draft, schedule off and protected usage. Review selections, choose backup and optional shrink, confirm by keyboard or touch, navigate away and return. The interface shall disclose scope, permanent losses, protected usage, space needs and backup choice before confirmation. It shall reconnect to the running job, show phase-specific cancellation and report actual database and net disk changes separately. Proof via confirm one time in Chromium and mobile Chrome with screenshots, focus checks and independent persisted readback.
- AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.2 — Backup failure, partial cleanup, shrink failure, saved legacy schedule and a read-only user. Retry the failed phase, reload results and independently edit recurrence. The page shall retain completed work and expose only safe retries, retire consumed estimates, require separate authorization for schedule changes and prevent unauthorized actions. Desktop and phone shall expose equivalent controls without clipping or obscured focus. Proof via recover each stage in Chromium and mobile Chrome with screenshots, focus checks and independent persisted readback.

- AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.1 — Cold load, cached measurements, partial failure, unavailable engine and slow refresh. Open Data & Logs, retry one failed source and switch between database and backups. The page shall show usable data progressively with source timestamps, preserve draft choices and distinguish unavailable data from zero. It shall show growth since comparable samples, separate recovery copies and expose backup management without automatically deleting copies. Proof via database-cleanup.spec.ts and mobile-database-cleanup.spec.ts with screenshots and server readback.

- AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.2 — Overlapping stale and live scans, no matches and interrupted network. Change the period, analyze, reconnect, cancel and retry with matching data. The page shall show one current result, clearly identify partial progress, reject late responses, disable review until fresh and explain empty, stale and error states with the next action. Both former settings links shall reach the new page. Proof via database-cleanup.spec.ts and mobile-database-cleanup.spec.ts with screenshots and server readback.

- AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.2 — Authenticated member and administrator fixtures with both historical deep links and previous backup URLs. Navigate through discovery, legacy links and keyboard tabs. Inspect Details, customize ages and scope, invoke maintenance confirmations, then run cleanup and reload usage history.. Links land on correct tabs, Logs goes left to Backups, members cannot mutate, maintenance actions retain intended dialogs and status, and recorded usage is identical. Proof via database-cleanup, member gating and stats usage history browser suites.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/settings/system/cleanup-review.test.tsx)
(cd apps/web && pnpm e2e:run tests/system/database-cleanup.spec.ts)
(cd apps/web && pnpm e2e:run --no-build --project mobile-chrome tests/system/mobile-database-cleanup.spec.ts)
(cd apps/web && pnpm e2e:run --no-build tests/system/{tool-payload-retention,archived-data-retention}.spec.ts)
(cd apps/web && pnpm e2e:run --no-build --project mobile-chrome tests/system/mobile-tool-payload-retention.spec.ts)
(cd apps/web && pnpm exec vitest run src/settings-routes.test.ts src/settings-route-helpers.test.ts components/settings/system/database-stats-card.test.tsx components/settings/system/database-cleanup.test.tsx)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/system/... ./internal/backendapp ./cmd/kandev)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
node scripts/validate-public-docs.mjs
(cd apps/web && pnpm e2e:run --no-build --project chromium tests/system/backups-page.spec.ts tests/system/restore-dialog.spec.ts tests/system/restore-reconnect.spec.ts tests/system/settings-header-tabs.spec.ts tests/system/database-page.spec.ts tests/layout/stats-usage-history.spec.ts)
(cd apps/web && pnpm e2e:run --no-build --project mobile-chrome tests/system/mobile-restore-reconnect.spec.ts tests/system/mobile-settings-header-tabs.spec.ts tests/system/mobile-database-page.spec.ts tests/system/mobile-archived-data-retention.spec.ts tests/auth/mobile-system-data-storage-member-gating.spec.ts tests/layout/mobile-stats-usage-history.spec.ts)
(cd apps/web && pnpm e2e:run --no-build --project auth tests/auth/system-data-storage-member-gating.spec.ts)
```

## Files likely touched

- `apps/web/components/settings/system/data-logs-settings.tsx`
- `apps/web/components/settings/system/database-cleanup.tsx`
- `apps/web/components/settings/system/cleanup-review.tsx`
- `apps/web/hooks/domains/system/use-database-cleanup.ts`
- `apps/web/lib/api/domains/system-api.ts`
- `apps/web/components/settings/system/cleanup-review.test.tsx`
- `apps/web/src/locales/en/system.json`
- `apps/web/src/locales/fr/system.json`
- `apps/web/src/locales/ja/system.json`
- `apps/web/src/locales/ko/system.json`
- `apps/web/src/locales/pseudo/system.json`
- `apps/web/src/locales/pt-pt/system.json`
- `apps/web/src/locales/zh-cn/system.json`
- `apps/web/src/locales/zh-hk/system.json`
- `apps/web/src/locales/zh-tw/system.json`
- `apps/web/e2e/tests/system/database-cleanup.spec.ts`
- `apps/web/e2e/tests/system/mobile-database-cleanup.spec.ts`
- `apps/web/e2e/tests/system/tool-payload-retention.spec.ts`
- `apps/web/e2e/tests/system/archived-data-retention.spec.ts`
- `apps/web/e2e/tests/system/mobile-tool-payload-retention.spec.ts`
- `apps/web/src/settings-routes.tsx`
- `apps/web/src/settings-routes.test.ts`
- `apps/web/src/settings-route-helpers.test.ts`
- `apps/web/lib/settings-discovery/catalog/system.ts`
- `apps/web/components/settings/system/backups-table.tsx`
- `apps/web/components/settings/system/database-stats-card.tsx`
- `apps/web/components/settings/system/database-stats-card.test.tsx`
- `apps/web/e2e/helpers/usage-history-native.ts`
- `apps/web/e2e/helpers/tool-payload-retention.ts`
- `apps/web/e2e/tests/auth/data-storage-gating-helpers.ts`
- `apps/web/e2e/tests/system/backups-page.spec.ts`
- `apps/web/e2e/tests/system/restore-dialog.spec.ts`
- `apps/web/e2e/tests/system/restore-reconnect.spec.ts`
- `apps/web/e2e/tests/system/mobile-restore-reconnect.spec.ts`
- `apps/web/e2e/tests/system/settings-header-tabs.spec.ts`
- `apps/web/e2e/tests/system/mobile-settings-header-tabs.spec.ts`
- `apps/web/e2e/tests/system/database-page.spec.ts`
- `apps/web/e2e/tests/system/mobile-database-page.spec.ts`
- `apps/web/e2e/tests/system/mobile-archived-data-retention.spec.ts`
- `apps/web/e2e/tests/auth/system-data-storage-member-gating.spec.ts`
- `apps/web/e2e/tests/auth/mobile-system-data-storage-member-gating.spec.ts`
- `apps/web/e2e/tests/layout/stats-usage-history.spec.ts`
- `apps/web/e2e/tests/layout/mobile-stats-usage-history.spec.ts`
- `docs/public/operations.md`
- `docs/public/coverage.json`
- `docs/decisions/2026-10-28-git-turn-history-and-unified-compaction.md`
- `docs/specs/system-page/requirements/tool-payload-retention.md`
- `docs/specs/system-page/requirements/archived-data-retention.md`
- `docs/specs/system-page/system-design/tool-payload-retention.md`
- `docs/specs/system-page/system-design/archived-data-retention.md`
- `docs/specs/system-page/system-design/history-compaction.md`
- `docs/specs/system-page/system-design/system-data-storage-pages.md`
- `apps/backend/internal/system/system.go`
- `apps/backend/internal/system/cleanup/schedule.go`
- `apps/backend/internal/system/cleanup/schedule_test.go`
- `apps/web/components/settings/system/database-cleanup.test.tsx`
- `apps/web/e2e/helpers/archived-data-retention.ts`

## Dependencies

05-workspace

## Risks

A backup increases disk usage while the receipt claims overall savings.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/system-page/requirements/database-cleanup.md) and [design](../../specs/system-page/system-design/database-cleanup.md), section "Review, execution and recovery". Reuse adjacent tests and fixtures. Add newly discovered input paths to Scenarios before recording proof.

## Results

```json
[{"id":"review-1","attempt":1,"revision":"09f59dfcefbdaeca4b12fc319e91c97dd9f661e1","observed":"Desktop Chromium, mobile-chrome and auth browser suites passed against rebuilt backend/web/plugin artifacts after the merge and review fixes (desktop 38, mobile 25, auth 2). Fresh captures cover all 56 named surfaces and the updated review selected/skipped backup copy, backup destination, space needs and recovery guidance. All 23 unresolved review threads were addressed with targeted regression tests.","digest":"7af1ccec47563de89b42f0a0edb3f9910f0c6544c916b2cf316f4256e635b0b3","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/web-build.log"]},{"id":"review-1","attempt":2,"revision":"625b5a7ce8bd736088702199d3df2f189fd07664","resolution":"Refreshed for database cleanup review-fix batch; prior passing attempt retained.","observed":"Fresh affected browser suites passed against the rebuilt backend and web bundles, and fresh desktop/mobile PR screenshots were recaptured from the final build; the 56-surface mounted capture set from the prior candidate was retained because rendered layout/copy did not change. The review follow-ups cover shrink replay/capacity, snapshot upper bounds, WAL/recovery measurement, stats generation/WAL errors, Details freshness and stats refresh on settled runs.","digest":"a175e77222e80ff76051204e4955b8d2e4d08bebec69441811e573157c39ee73","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/web-build.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/backend-build.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-desktop-final.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-mobile-final.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-auth-final.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/pr-assets-desktop.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/pr-assets-mobile.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/frontend-unit-tests.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/frontend-typecheck.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/frontend-lint.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/i18n-check.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/docs-validation.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/manifest.json","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/sha256sums.txt","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-review-light-space.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-review-light-skip.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-backup-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-cleanup-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-shrink-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-complete-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-review-390-light-space.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-review-390-light-skip.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-backup-390-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-cleanup-390-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-shrink-390-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-complete-390-light.png"],"review":{"desktop/review":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-review-light-space.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"One bounded dialog presents scope, losses, protected usage, backup/shrink choices, actual backup destination, measured space needs or unknown, and recovery guidance without duplicating controls.","visual":"Light and dark 1440x900 captures show an opaque dialog, clear section hierarchy, wrapped loss rows, destination/space/recovery text, checked and skipped backup variants and unclipped actions."},"desktop/backup":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-backup-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Running backup state keeps progress, phase, stage summary and cancellation in one bounded run panel above the editable draft.","visual":"Captures show the verifying-backup phase with Cancel, stage status lines and readable summary cards in both themes."},"desktop/cleanup":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-cleanup-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Removing state uses the same progress surface with a phase-specific Stop cleanup action and per-stage status.","visual":"Captures show enabled Stop cleanup, live rows/bytes progress and clear separation from the editable selection."},"desktop/shrink":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-shrink-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Shrinking state communicates that cancellation is unavailable and omits the cancel button while keeping progress visible.","visual":"Captures show the non-cancellable note and clean stage ordering with no misleading cancel control."},"desktop/complete":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-complete-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Completed receipt stacks backup, cleanup and shrink outcomes plus separately labeled database and net disk changes; schedule remains independent.","visual":"Captures show the verified backup, removed rows, shrink result, separate deltas, backup caveat and saved heading without clipping."},"phone/review":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-review-390-light-space.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The review drawer keeps title and actions fixed around one scrolling body and uses full-width touch rows with explicit skip acknowledgement and conditional backup/recovery guidance.","visual":"390 and 320 px light/dark captures show wrapped loss text, destination/space/recovery copy for both selected and skipped backup, large checkbox rows, stacked actions and no horizontal overflow or clipped footer."},"phone/backup":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-backup-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone backup progress stays in the same run panel with a full-width tap-friendly Cancel action.","visual":"390 and 320 px captures show wrapped status lines, visible Cancel and no card overflow."},"phone/cleanup":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-cleanup-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone removing state preserves the phase-specific Stop cleanup action and stage lines in a narrow layout.","visual":"390 and 320 px captures show the action and progress lines wrap cleanly without clipping."},"phone/shrink":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-shrink-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone shrinking state shows the cannot-cancel message and keeps progress readable without a misleading action.","visual":"390 and 320 px captures show the non-cancellable note and progress wrapping within the card."},"phone/complete":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-complete-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone completed receipt shows the same stage stack and separate deltas in one readable card, with schedule controls left independent.","visual":"390 and 320 px captures show wrapped receipt lines, readable deltas and no horizontal overflow."}},"sha256":{"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/backend-build.log":"60653ca5e653102cba55fe9a653aac0d5fad5fad471de629d822e465c9aea32f","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-backup-light.png":"10f73bab67dd35bb6389f783b22e538a900f50635d650e5ca25c0cf0fed67c83","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-cleanup-light.png":"259eb20a233a9fdbf382deeba15575436837744a664ee5a0d21d4dabac945d3a","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-complete-light.png":"63ca5c5940ee0a388939232c04582b6a1299bc6002096360dddaef5be7b8ae43","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-review-light-skip.png":"a833b6fc61d797235a4740d49f9682558a31732c38779d411fdf455ea281fd5d","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-review-light-space.png":"486a825d90a837b0b8b08ad0304b943b6c06458bdddf38a357f8c9e0dff1f548","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-shrink-light.png":"a2039a1e159ee8370bf7c3ea226885233b13adec95d03332ad7200cee0f9ec64","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/manifest.json":"e27a83d392892bb71972b4a32435cd873654b4164db9f36814d8ef72c7d99e7c","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-backup-390-light.png":"7270687ede878ba4c9ca1163d0694f30c21beecfb5874981b7aef52f95693c41","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-cleanup-390-light.png":"efa48eebd27ecab27cc3fa69a079dbcd6795ced1e200276c3da178a3f1700709","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-complete-390-light.png":"b34c2004510844013a3d35a79ca6aa68c4d2ed0fcc9edb55143f7937bb1a0053","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-review-390-light-skip.png":"18afeed13d714e92fa244965b1357067e42dce7215393a670f6dac229390c360","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-review-390-light-space.png":"eb8197aefd3090cb6c9ccbcf9a7685174950a2ad3d3c75f78cfc4a8841e06a00","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-shrink-390-light.png":"645da41d180eeaf5788446f5cd4c64a683e883cbd33cbd878e4c80cb5510eadb","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/sha256sums.txt":"9a7b66c7ecd81832cc309a900232d5f2471135ab9185619f2d5408a79e4ea19a","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/docs-validation.log":"54cefd1fef12a30ef9d169d34fa6ff6f7ee5ce1868804e13b6f9dc8562e66e38","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-auth-final.log":"9928bf5f5fddbdaebcf4f8dde86c0c5939c6781a04971f5ac7d4d06062c5cc59","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-desktop-final.log":"168e665732cb422c21ea121f2a7e4cc157e83f696cf631110561f2f5e7484e99","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-mobile-final.log":"9c3413d652ed2093fc3ad3f8b718cfe5d4995018eaae595337d36f632531b526","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/frontend-lint.log":"2daf7e445f32a14d0e209baac99cf383731d68651e82b5b42688f46fdba2b70c","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/frontend-typecheck.log":"f65c538a07a9546a9a216e8df233dca22c035b32ff39eaaa185ea5b36db17b5a","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/frontend-unit-tests.log":"7f429f5111196e24e2f63d357b601312d45a157440de26040a0e6fd5c51b6c18","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/i18n-check.log":"2b6587de332da8c3d9a802bd14dd30d4dc41f95239ff6fb3c72b579970447f3c","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/pr-assets-desktop.log":"06a96145c97ed6ae3dea020d7f298c553d3d8f6383fe39cdcd775e4a84d0dcda","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/pr-assets-mobile.log":"d14dfd68b212b8150e740b6b8b8be0127938e9ca65f74f4ca4058fa1ce372067","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/web-build.log":"5cddfdbb5b5354a5cb8a779322f4415b1409edbc2f4c9de55ea03106f972662e"}},{"id":"review-2","attempt":1,"revision":"09f59dfcefbdaeca4b12fc319e91c97dd9f661e1","observed":"Recovery and schedule flows passed fresh desktop/mobile/auth browser suites plus Vitest: backup failure, stale shrink retry (409 with zero VACUUM), schedule preparation polling, superseded analysis recovery, dialog footer Enter action, focus restoration, manifest cleanup retry and read-only member behavior. Fresh screenshots were recaptured after the UI copy and Details changes.","digest":"7af1ccec47563de89b42f0a0edb3f9910f0c6544c916b2cf316f4256e635b0b3","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/web-build.log"]},{"id":"review-2","attempt":2,"revision":"625b5a7ce8bd736088702199d3df2f189fd07664","resolution":"Refreshed for database cleanup review-fix batch; prior passing attempt retained.","observed":"Fresh affected browser suites passed against the rebuilt backend and web bundles, and fresh desktop/mobile PR screenshots were recaptured from the final build; the 56-surface mounted capture set from the prior candidate was retained because rendered layout/copy did not change. The review follow-ups cover shrink replay/capacity, snapshot upper bounds, WAL/recovery measurement, stats generation/WAL errors, Details freshness and stats refresh on settled runs.","digest":"a175e77222e80ff76051204e4955b8d2e4d08bebec69441811e573157c39ee73","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/web-build.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/backend-build.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-desktop-final.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-mobile-final.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-auth-final.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/pr-assets-desktop.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/pr-assets-mobile.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/frontend-unit-tests.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/frontend-typecheck.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/frontend-lint.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/i18n-check.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/docs-validation.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/manifest.json","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/sha256sums.txt","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-backup-error-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-partial-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-shrink-error-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-schedule-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-read-only-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-backup-error-390-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-partial-390-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-shrink-error-390-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-schedule-390-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-read-only-390-light.png"],"review":{"desktop/backup-error":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-backup-error-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Backup failure isolates the failed stage, states no details were removed, and offers only Analyze again rather than unsafe mutation.","visual":"Captures show prominent failure copy, no misleading receipt totals and a clear next action."},"desktop/partial":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-partial-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Partial cleanup reports completed-with-issues status, preserved committed changes, removed rows and safe Analyze again recovery.","visual":"Captures show visible warning, exact partial counts, separate deltas and no misleading success wording."},"desktop/shrink-error":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-shrink-error-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Shrink failure keeps cleanup saved, warns about low space and exposes only Retry shrink without offering repeat deletion.","visual":"Captures show low-space warning, failed shrink line, preserved cleanup result, measured deltas and Retry shrink."},"desktop/schedule":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-schedule-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Schedule editing is a separate confirmation surface with explicit enable choice, preserved legacy rule warning and independent save/cancel actions.","visual":"Captures show an opaque bounded dialog, replacement warning, disabled save state and clear separate actions."},"desktop/read-only":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-read-only-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Read-only view keeps storage facts, Details and backup navigation while removing admin mutation sections and explaining the restriction.","visual":"Captures show the member note, read-only maintenance explanation and no analyze/review/schedule controls."},"phone/backup-error":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-backup-error-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone backup failure keeps the failed stage, untouched cleanup state and safe next action readable in one card.","visual":"390 and 320 px captures show wrapped failure text and unclipped Analyze again button."},"phone/partial":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-partial-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone partial receipt exposes the same interruption warning, partial counts and safe Analyze again action.","visual":"390 and 320 px captures show wrapped warning text, readable deltas and unclipped recovery action."},"phone/shrink-error":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-shrink-error-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone shrink failure presents the low-space warning, saved cleanup result and single Retry shrink action.","visual":"390 and 320 px captures show wrapped warning/delta text and a visible Retry shrink button."},"phone/schedule":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-schedule-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone schedule editing stacks the form in a bounded drawer with fixed actions and an explicit replacement warning.","visual":"390 and 320 px captures show wrapped description/warning, large enable row and unclipped Save/Cancel actions."},"phone/read-only":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-read-only-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone read-only view preserves storage facts and navigation while replacing mutation controls with a clear member note.","visual":"390 and 320 px captures show wrapped restriction copy and no admin-only controls."}},"sha256":{"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/backend-build.log":"60653ca5e653102cba55fe9a653aac0d5fad5fad471de629d822e465c9aea32f","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-backup-error-light.png":"f28e2c62221dfdf8b17de9eede42e9405e5c911e258a1d51f2e2f8b7aaeb0a6d","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-partial-light.png":"5d0b1a114f87b6eeb6e19b56bef67aa3ba16fc143ce045038a059a7ad38be29c","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-read-only-light.png":"33f2eded8e3de05628658d865a4a71f1d2620b2116fa70a1522c7993f791f9c4","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-schedule-light.png":"fd6cc0ca397def3116fc34e637aeb0e90c1a126e591afa6718be857a194f1d3e","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-shrink-error-light.png":"aee602ca59296b28330e621b9c7bd8c6718b2fdcfc16d5bb13a58996d58a2a52","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/manifest.json":"e27a83d392892bb71972b4a32435cd873654b4164db9f36814d8ef72c7d99e7c","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-backup-error-390-light.png":"19339d7037472bfa16d96516841ab68b73a8a322cc92481a77d0ac8aeb7f1372","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-partial-390-light.png":"7afe866457a961f00d3aa4d5573c3b206cdfbd27ba094f0d5852df75de5e491c","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-read-only-390-light.png":"fd333963489530989ccb49347c8922aba00bbb025b4ed89979a446baff91c4a3","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-schedule-390-light.png":"5c125da678fa23fb1791b38dd1add34d00816c9029289a619f62ca941637bf0d","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-shrink-error-390-light.png":"c7c12e60c0437a582b3846acaab177592ea78216055454cf67c937f34b77fdb6","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/sha256sums.txt":"9a7b66c7ecd81832cc309a900232d5f2471135ab9185619f2d5408a79e4ea19a","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/docs-validation.log":"54cefd1fef12a30ef9d169d34fa6ff6f7ee5ce1868804e13b6f9dc8562e66e38","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-auth-final.log":"9928bf5f5fddbdaebcf4f8dde86c0c5939c6781a04971f5ac7d4d06062c5cc59","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-desktop-final.log":"168e665732cb422c21ea121f2a7e4cc157e83f696cf631110561f2f5e7484e99","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-mobile-final.log":"9c3413d652ed2093fc3ad3f8b718cfe5d4995018eaae595337d36f632531b526","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/frontend-lint.log":"2daf7e445f32a14d0e209baac99cf383731d68651e82b5b42688f46fdba2b70c","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/frontend-typecheck.log":"f65c538a07a9546a9a216e8df233dca22c035b32ff39eaaa185ea5b36db17b5a","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/frontend-unit-tests.log":"7f429f5111196e24e2f63d357b601312d45a157440de26040a0e6fd5c51b6c18","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/i18n-check.log":"2b6587de332da8c3d9a802bd14dd30d4dc41f95239ff6fb3c72b579970447f3c","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/pr-assets-desktop.log":"06a96145c97ed6ae3dea020d7f298c553d3d8f6383fe39cdcd775e4a84d0dcda","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/pr-assets-mobile.log":"d14dfd68b212b8150e740b6b8b8be0127938e9ca65f74f4ca4058fa1ce372067","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/web-build.log":"5cddfdbb5b5354a5cb8a779322f4415b1409edbc2f4c9de55ea03106f972662e"}},{"id":"mounted-workspace-1","attempt":1,"revision":"09f59dfcefbdaeca4b12fc319e91c97dd9f661e1","observed":"Mounted progressive storage, loading/refresh, source failure, unsupported engine and Details/retry journeys passed in the fresh desktop/mobile browser suites and fresh mounted captures; Details now shows content, metadata, payload and Git totals with unavailable states.","digest":"7af1ccec47563de89b42f0a0edb3f9910f0c6544c916b2cf316f4256e635b0b3","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/e2e-desktop-final.log"]},{"id":"mounted-workspace-1","attempt":2,"revision":"625b5a7ce8bd736088702199d3df2f189fd07664","resolution":"Refreshed for database cleanup review-fix batch; prior passing attempt retained.","observed":"Fresh affected desktop/mobile browser suites passed against the rebuilt artifacts; the 56-surface mounted capture set from the prior candidate was retained because rendered layout/copy did not change. Details sample freshness and settled-run stats refresh are covered by unit tests; the mounted workspace and route cutover journeys remain passing.","digest":"a175e77222e80ff76051204e4955b8d2e4d08bebec69441811e573157c39ee73","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-desktop-final.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-mobile-final.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-auth-final.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/manifest.json","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/sha256sums.txt","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/frontend-unit-tests.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/frontend-typecheck.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/docs-validation.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-loading-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-refresh-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-source-error-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-unsupported-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-details-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-loading-390-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-refresh-390-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-source-error-390-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-unsupported-390-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-details-390-light.png"],"review":{"desktop/loading":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-loading-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Cold load shows measured database content immediately and bounded skeleton placeholders for still-loading sources.","visual":"Captures show progressive disclosure without layout shift and distinguish loading placeholders from zero values."},"desktop/refresh":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-refresh-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Refreshed storage view shows source timestamps, growth history, WAL size and separate backup/recovery totals.","visual":"Captures show consistent timestamp treatment, aligned metric cards and clear backup separation."},"desktop/source-error":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-source-error-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"A failed source is labeled Unavailable instead of zero while other measured sources and backup navigation remain usable.","visual":"Captures show the unavailable backup card maintaining grid alignment and clear differentiation from numeric zero."},"desktop/unsupported":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-unsupported-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Unsupported database engine shows an explicit capability notice and suppresses cleanup mutations while retaining storage facts and maintenance controls.","visual":"Captures show a clear notice above storage cards and no misleading cleanup controls."},"desktop/details":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-details-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Details dialog groups driver, path, WAL, schema, logical totals, source status and local size warning in a scrollable bounded modal with safe initial focus.","visual":"Captures show an opaque modal, wrapped path/schema values, no stray tooltip and visible close button in both themes."},"phone/loading":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-loading-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone cold load uses the same progressive storage card with compact placeholders and readable measured values.","visual":"390 and 320 px captures show placeholders fitting the summary grid without overflow."},"phone/refresh":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-refresh-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone refreshed storage keeps the same timestamps, growth and WAL facts in a two-column card.","visual":"390 and 320 px captures show readable timestamps and metrics without clipping."},"phone/source-error":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-source-error-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone source failure marks only that source Unavailable while preserving other metric cards.","visual":"390 and 320 px captures show the unavailable label wrapping cleanly inside the grid."},"phone/unsupported":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-unsupported-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone unsupported state keeps the same capability notice and read-only storage facts without admin cleanup controls.","visual":"390 and 320 px captures show wrapped notice text and clean card stacking."},"phone/details":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-details-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone Details drawer keeps title/close fixed while its body scrolls through facts, sources and threshold controls.","visual":"390 and 320 px captures show wrapped paths, aligned values, visible close control and no horizontal overflow."}},"sha256":{"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-details-light.png":"905de4deac165e9b7c45ce5b36344c9d1d02ae0246ff8a91e3edbdd717c339e9","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-loading-light.png":"2b9e8bfb9d429ce130fae75a0b71e5a3378bd0d454dc84d249794b82c4df9e65","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-refresh-light.png":"12c335c8641ec6080770ab44317fb5ade8f22b4ab4e1ce887d5069352e2fbb2e","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-source-error-light.png":"ec5e1a15c1e3684b87ac71f618b6da23025cb7036f935b545e936e808608100c","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-unsupported-light.png":"808dc88b55fc4d12b2fab2a568f3fa843f28b72b4329f662283ff91fc49f9cc1","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/manifest.json":"e27a83d392892bb71972b4a32435cd873654b4164db9f36814d8ef72c7d99e7c","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-details-390-light.png":"119d72e03cd133f1b96f1352e7a066ade0e1a228cf0863f59dc33bb59a37a23d","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-loading-390-light.png":"4df05df19f00fffc36c864043683af2a2472f823a0d7561e95f7c5fbc4723382","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-refresh-390-light.png":"a08505adb40d504c5ad341bab3973345c9de20b7816a39e6d8cac0a05558f6f9","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-source-error-390-light.png":"63ba4eff5b3a7933dad02f30647470802f79901004130296425ef87bbfcb390c","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-unsupported-390-light.png":"fe480f4fd4316c5855d4a3a2fb3297c0fe8cc4be6e1bed21b5d5fe555b0a4d87","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/sha256sums.txt":"9a7b66c7ecd81832cc309a900232d5f2471135ab9185619f2d5408a79e4ea19a","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/docs-validation.log":"54cefd1fef12a30ef9d169d34fa6ff6f7ee5ce1868804e13b6f9dc8562e66e38","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-auth-final.log":"9928bf5f5fddbdaebcf4f8dde86c0c5939c6781a04971f5ac7d4d06062c5cc59","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-desktop-final.log":"168e665732cb422c21ea121f2a7e4cc157e83f696cf631110561f2f5e7484e99","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-mobile-final.log":"9c3413d652ed2093fc3ad3f8b718cfe5d4995018eaae595337d36f632531b526","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/frontend-typecheck.log":"f65c538a07a9546a9a216e8df233dca22c035b32ff39eaaa185ea5b36db17b5a","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/frontend-unit-tests.log":"7f429f5111196e24e2f63d357b601312d45a157440de26040a0e6fd5c51b6c18"}},{"id":"mounted-workspace-2","attempt":1,"revision":"09f59dfcefbdaeca4b12fc319e91c97dd9f661e1","observed":"Mounted stale/empty/partial/error/offline/ready estimate states passed fresh desktop/mobile browser suites and captures; old estimates retire after period changes or run consumption and replaced tracked analyses release waiting state.","digest":"7af1ccec47563de89b42f0a0edb3f9910f0c6544c916b2cf316f4256e635b0b3","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/e2e-desktop-final.log"]},{"id":"mounted-workspace-2","attempt":2,"revision":"625b5a7ce8bd736088702199d3df2f189fd07664","resolution":"Refreshed for database cleanup review-fix batch; prior passing attempt retained.","observed":"Fresh affected desktop/mobile browser suites passed against the rebuilt artifacts; the 56-surface mounted capture set from the prior candidate was retained because rendered layout/copy did not change. Details sample freshness and settled-run stats refresh are covered by unit tests; the mounted workspace and route cutover journeys remain passing.","digest":"a175e77222e80ff76051204e4955b8d2e4d08bebec69441811e573157c39ee73","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-desktop-final.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-mobile-final.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-auth-final.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/manifest.json","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/sha256sums.txt","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/frontend-unit-tests.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/frontend-typecheck.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/docs-validation.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-analyzing-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-stale-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-empty-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-error-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-offline-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-ready-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-analyzing-390-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-stale-390-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-empty-390-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-error-390-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-offline-390-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-ready-390-light.png"],"review":{"desktop/analyzing":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-analyzing-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Running analysis shows one progress state with checked count, Cancel analysis and disabled Review until fresh.","visual":"Captures show progress row, disabled primary action and no duplicate estimate."},"desktop/stale":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-stale-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Stale estimate explains the problem, leaves Review disabled and offers Analyze again.","visual":"Captures show explicit stale status, disabled review and intact draft controls."},"desktop/empty":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-empty-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Zero-match estimate explains the empty result and offers Change period while keeping Review disabled.","visual":"Captures show zero values, distinct empty copy and clear Change period action."},"desktop/error":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-error-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Failed analysis states the failure and enables Analyze again while keeping Review unavailable.","visual":"Captures show error copy aligned with the analysis section and an unclipped retry action."},"desktop/offline":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-offline-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Offline state shows a reconnect banner and disables network-dependent mutation controls while keeping stored facts visible.","visual":"Captures show the offline banner, dimmed/inactive actions and readable storage metrics."},"desktop/ready":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-ready-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Fresh analysis presents one selected removable estimate and enabled Review cleanup while preserving draft controls.","visual":"Captures show the estimate summary, primary action and readable category amounts with no duplication."},"phone/analyzing":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-analyzing-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone analysis progress uses a compact status line with Cancel analysis and disabled Review plus explanation.","visual":"390 and 320 px captures show wrapped progress copy and unclipped Cancel analysis button."},"phone/stale":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-stale-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone stale state preserves the clear stale copy, disabled review and Analyze again action.","visual":"390 and 320 px captures show wrapped status and reachable recovery action."},"phone/empty":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-empty-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone empty estimate keeps the explanation and Change period action visible with disabled Review.","visual":"390 and 320 px captures show compact empty-state copy and unclipped action."},"phone/error":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-error-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone failed analysis keeps the failure message and Analyze again action in the scrolling page.","visual":"390 and 320 px captures show readable error copy and disabled review."},"phone/offline":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-offline-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone offline state surfaces the reconnect notice above storage facts and disables mutations.","visual":"390 and 320 px captures show the banner and disabled controls without layout shift."},"phone/ready":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-ready-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone fresh estimate stacks the removable total and full-width Review cleanup action with clear category rows.","visual":"390 and 320 px captures show wrapped category labels, unobstructed primary action and no overflow."}},"sha256":{"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-analyzing-light.png":"530cf5fea06ce7716df75803dfe91f3f53c498c6bd0e582363b294fd9e68f065","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-empty-light.png":"bbff487c7839d99ac981d95a27dd5fd19cbbbd9c92de80c6acb5bc5714141274","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-error-light.png":"54cac2c93c5d8f4abfd3ca10bd03e2e1ae3b24dc9ed2d3e0862754ae110d0e1a","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-offline-light.png":"620fccffe536c19a2ba1bfa27e8cf83115f5415ee7589d38ef2201d3b6e4380d","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-ready-light.png":"1fe77c2cacf83141df3492b310440e7d6d8ef6427e203f281beedd9d9f625477","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-stale-light.png":"697d6187fbb846a3a594d5671f0e17d1aee90ab4a4171f85f5adeb4f2c1c666f","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/manifest.json":"e27a83d392892bb71972b4a32435cd873654b4164db9f36814d8ef72c7d99e7c","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-analyzing-390-light.png":"223033be2beed29b90357e252a7e811d1b618e9f827895dac98792a3a33c952e","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-empty-390-light.png":"e45ff53d75b943cbcddf28f7941fde76f73b7dcded0a7873bd50f643c508ac6b","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-error-390-light.png":"84ed3c9cffe4422f9b3ea82357ad57a93a18c033ed26f51d5ef2fc27efa118b2","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-offline-390-light.png":"25d38a915fb38670ab47d584818e09c2de279d9e4507de9ab6e1d2722d097782","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-ready-390-light.png":"c8b76b6c8d449b0b5623f9cae68ad69224fd2b045c2ed0070708eae3d04861c7","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-stale-390-light.png":"6dfc45d63b5cefaf433c249c1c2dac06701b9a1b48bae82ac8dfbff3ef70a600","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/sha256sums.txt":"9a7b66c7ecd81832cc309a900232d5f2471135ab9185619f2d5408a79e4ea19a","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/docs-validation.log":"54cefd1fef12a30ef9d169d34fa6ff6f7ee5ce1868804e13b6f9dc8562e66e38","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-auth-final.log":"9928bf5f5fddbdaebcf4f8dde86c0c5939c6781a04971f5ac7d4d06062c5cc59","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-desktop-final.log":"168e665732cb422c21ea121f2a7e4cc157e83f696cf631110561f2f5e7484e99","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-mobile-final.log":"9c3413d652ed2093fc3ad3f8b718cfe5d4995018eaae595337d36f632531b526","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/frontend-typecheck.log":"f65c538a07a9546a9a216e8df233dca22c035b32ff39eaaa185ea5b36db17b5a","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/frontend-unit-tests.log":"7f429f5111196e24e2f63d357b601312d45a157440de26040a0e6fd5c51b6c18"}},{"id":"route-cutover","attempt":1,"revision":"09f59dfcefbdaeca4b12fc319e91c97dd9f661e1","observed":"Legacy redirects, Database/Backups/Logs tab order, Backups tab, maintenance controls, member gating (desktop/mobile/auth), new local size-warning/review copy and run receipt lookup passed fresh browser suites and mounted captures.","digest":"7af1ccec47563de89b42f0a0edb3f9910f0c6544c916b2cf316f4256e635b0b3","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-verification/e2e-desktop-final.log"]},{"id":"route-cutover","attempt":2,"revision":"625b5a7ce8bd736088702199d3df2f189fd07664","resolution":"Refreshed for database cleanup review-fix batch; prior passing attempt retained.","observed":"Fresh affected desktop/mobile browser suites passed against the rebuilt artifacts; the 56-surface mounted capture set from the prior candidate was retained because rendered layout/copy did not change. Details sample freshness and settled-run stats refresh are covered by unit tests; the mounted workspace and route cutover journeys remain passing.","digest":"a175e77222e80ff76051204e4955b8d2e4d08bebec69441811e573157c39ee73","verdict":"pass","evidence":["/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-desktop-final.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-mobile-final.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-auth-final.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/manifest.json","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/sha256sums.txt","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/frontend-unit-tests.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/frontend-typecheck.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/docs-validation.log","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-warning-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-custom-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-maintenance-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-legacy-links-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-backups-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-member-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-details-retry-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-warning-390-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-custom-390-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-maintenance-390-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-legacy-links-390-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-backups-390-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-member-390-light.png","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-details-retry-390-light.png"],"review":{"desktop/warning":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-warning-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Saved size warning appears as a bounded amber alert with Edit and Disable actions and never triggers cleanup automatically.","visual":"Captures show the warning banner, clear action buttons and normal draft controls unchanged."},"desktop/custom":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-custom-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Custom ages dialog presents independent category ages in one bounded scrollable form with Apply/Cancel actions.","visual":"Captures show aligned inputs/unit selects, visible action row and clean backdrop in both themes."},"desktop/maintenance":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-maintenance-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Maintenance card preserves Vacuum, Optimize and danger-zone reset descriptions and confirmations below the cleanup workspace.","visual":"Captures show separated maintenance rows, danger accent and unclipped actions."},"desktop/legacy-links":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-legacy-links-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Legacy retention hash resolves to the unified Database workspace and highlights the single cleanup card.","visual":"Captures show the highlighted bounded card replacing both old cards with maintenance still below."},"desktop/backups":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-backups-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Backups live in their own tab with create/manage actions and empty-state guidance, while Database keeps cleanup.","visual":"Captures show Database/Backups/Logs tab order, selected Backups state and a clean bounded backup card."},"desktop/member":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-member-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Authenticated member view exposes only sanitized storage facts and backup navigation with no mutation controls.","visual":"Captures show member note, read-only maintenance copy and no admin buttons."},"desktop/details-retry":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-details-retry-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Unavailable logical totals show an inline Retry measurement action and stale-metadata warning inside Details.","visual":"Captures show clear warning hierarchy, visible retry action and accurate separation of unavailable totals from stored facts."},"phone/warning":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-warning-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone active size warning keeps the amber alert, threshold text and Edit/Disable actions readable and separate from cleanup.","visual":"390 and 320 px captures show wrapped warning text and touch-sized controls without clipping."},"phone/custom":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-custom-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone custom ages drawer keeps fixed actions around a scrollable list of category age inputs.","visual":"390 and 320 px captures show readable labels and aligned number/unit controls without horizontal overflow."},"phone/maintenance":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-maintenance-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone maintenance keeps all original maintenance and reset controls readable and reachable in stacked cards.","visual":"390 and 320 px captures show wrapped descriptions and touch-sized actions without clipping."},"phone/legacy-links":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-legacy-links-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone legacy hash resolves to the same unified cleanup card with visible highlight and intact tabs.","visual":"390 and 320 px captures show the highlighted card stacking cleanly below the Database tab."},"phone/backups":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-backups-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone Backups tab exposes the same backup listing/actions with full-width stacked layout and no Database duplication.","visual":"390 and 320 px captures show selected Backups tab, wrapped directory path and unclipped Create snapshot action."},"phone/member":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-member-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone member view preserves the same read-only facts, navigation and explanation without admin controls.","visual":"390 and 320 px captures show member note wrapping below storage cards and no hidden overflow."},"phone/details-retry":{"capture":"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-details-retry-390-light.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Phone stale Details maintains the retry action and warning copy within the scrolling drawer body.","visual":"390 and 320 px captures show wrapped warning text and reachable Retry measurement control."}},"sha256":{"/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-backups-light.png":"be7a288539d8c330edfeda22a8dbac80bdf92216e9eac1a64320fc8ff6453af4","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-custom-light.png":"0a0023901df40a5ac56acfc9e24e0b0bea042ade45f1724cf8f7326b60b49b20","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-details-retry-light.png":"14a35ffc914ac97f6edea1c6cdafb4ff361cac9c3981420c9f478773b602e7eb","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-legacy-links-light.png":"f6b59e8c12167682e6934b6201930728505668c97790a6dcf2142861e21c30c4","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-maintenance-light.png":"1e1681bba1ad0dc766ccb8de0ccee340bc1d29e1636b1219c9bb5af0487fd94d","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-member-light.png":"b3622055fef0113b09802dc94f0685c3243cd5decf2eb0b751fce68739212e75","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/desktop-warning-light.png":"c6089d74c125f350d97a6239f37a352afe93757e94da7479f733857b0e13c9a6","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/manifest.json":"e27a83d392892bb71972b4a32435cd873654b4164db9f36814d8ef72c7d99e7c","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-backups-390-light.png":"a7db7e71d92ccfe03d7879ba89de8149953d2670c8c5c7d27abbe3735f5ce351","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-custom-390-light.png":"ce48518dc3d99f475ad717d4ed02eb9ab4c358e286804ae10a1130745c2760ae","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-details-retry-390-light.png":"aab3707cf2356b1ecd2ff7c2f1eb40b7bccd88aa6ca92a073b5d77492d31716c","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-legacy-links-390-light.png":"ef74d44badd870ee51b9279162e11908a6f033baddc3cea1c8319027a649744b","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-maintenance-390-light.png":"db153651475f9416b17486d08253b8bf8e577d83e5186ff365838805232e07a1","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-member-390-light.png":"074d7fac7e7411e6a9acb6d59f2449f418c1af7daddd4a178e830691022837ba","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/phone-warning-390-light.png":"779ca1705b5706d9e48625096d55920f52abec81cbd78ea92566e8279710b89e","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/captures/sha256sums.txt":"9a7b66c7ecd81832cc309a900232d5f2471135ab9185619f2d5408a79e4ea19a","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/docs-validation.log":"54cefd1fef12a30ef9d169d34fa6ff6f7ee5ce1868804e13b6f9dc8562e66e38","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-auth-final.log":"9928bf5f5fddbdaebcf4f8dde86c0c5939c6781a04971f5ac7d4d06062c5cc59","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-desktop-final.log":"168e665732cb422c21ea121f2a7e4cc157e83f696cf631110561f2f5e7484e99","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/e2e-mobile-final.log":"9c3413d652ed2093fc3ad3f8b718cfe5d4995018eaae595337d36f632531b526","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/frontend-typecheck.log":"f65c538a07a9546a9a216e8df233dca22c035b32ff39eaaa185ea5b36db17b5a","/root/.cache/kdev-control/runs/20261219-cleanup-fixup-r2/frontend-unit-tests.log":"7f429f5111196e24e2f63d357b601312d45a157440de26040a0e6fd5c51b6c18"}}]
```

