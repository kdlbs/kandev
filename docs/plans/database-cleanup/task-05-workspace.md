---
id: "05-workspace"
specification_version: 1
title: "Storage and analysis workspace"
status: done
wave: 5
depends_on: ["04-schedule"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-005
acceptance_criteria:
  - AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.1
  - AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.2
system_design:
  - ../../specs/system-page/system-design/database-cleanup.md
---

# Task 05: Storage and analysis workspace

## Summary

Verify the proposed Database workspace in isolation. Preserve the running UI through this order.

## In scope

Build an isolated component and route fixture only. Prepare the replacement tab composition, Details, size warnings, custom scope and ages, maintenance controls and backup mapping without modifying production navigation or discovery. Treat routing and browser files as compatibility inputs only. Use Vitest for this order. Task 06 owns actual mounting, legacy link resolution and all Playwright proof.

## Out of scope

Authorizing a destructive run.

## Acceptance

- The page must show usable data progressively with source timestamps, preserve draft choices and distinguish unavailable data from zero. It must show growth since comparable samples, separate recovery copies and expose backup management without automatically deleting copies.
- The page must show one current result, clearly identify partial progress, reject late responses, disable review until fresh and explain empty, stale and error states with the next action. Both old target IDs must resolve in the isolated fixture.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview) for AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.1, AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.2.

UI-01: Settings > Data & Logs > Database, current desktop and phone
```text
History compaction    [Analyze savings]
Old estimate / running estimate
Automatic compaction OFF    [Compact history now: disabled]
History retention     [separate settings]
```

UI-02: Database, proposed desktop
```text
Database | Backups | Logs
Storage & cleanup                        Updated just now
Database   Reusable   Backups   Recovery copies   [Details]
Clean up old details                 [30 days / Custom v]
[Finished or archived tasks v]
[x] Tool results and terminal output              2.14 GiB
[x] Historical diffs                              0.49 GiB
[x] Completed cleanup job details                 0.12 GiB
> Advanced cleanup
Always kept: conversations, costs, models and token usage
2.75 GiB removable content                [Review cleanup]
Automatic cleanup: off                      [Set schedule]
```

UI-03: Database, proposed phone
```text
Database | Backups | Logs
Database       Reusable
Backups        Recovery copies
Clean up old details [Period v]
[Finished or archived tasks v]
[x] Tool results          2.14 GiB
[x] Diffs                 0.49 GiB
[x] Job details           0.12 GiB
> Advanced cleanup
Always kept: chat and all usage
[        Review cleanup          ]
Automatic cleanup [Set schedule]
```

UI-04: Database, replace the summary in place on both layouts
```text
Loading sizes... [skeletons]
Analyzing... 482 checked [Cancel analysis]
Offline. Reconnecting... [Review disabled]
Selection changed [Analyze again]
No matching details [Change period]
Analysis interrupted [Retry analysis]
```

Use a scrolling page below the settings header. Stack estimates and full-width actions on phones. Show a picker drawer for custom ages.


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
    "apps/web/components/settings/system/database-stats-card.tsx",
    "apps/web/components/settings/system/tool-payload-retention-card.tsx",
    "apps/web/components/settings/system/archived-data-retention-card.tsx",
    "apps/web/components/settings/system/database-cleanup.tsx",
    "apps/web/lib/api/domains/system-api.ts",
    "apps/web/hooks/domains/system/use-database-cleanup.ts",
    "apps/web/components/settings/system/database-cleanup.test.tsx",
    "apps/web/src/locales/en/system.json",
    "apps/web/src/locales/fr/system.json",
    "apps/web/src/locales/ja/system.json",
    "apps/web/src/locales/ko/system.json",
    "apps/web/src/locales/pseudo/system.json",
    "apps/web/src/locales/pt-pt/system.json",
    "apps/web/src/locales/zh-cn/system.json",
    "apps/web/src/locales/zh-hk/system.json",
    "apps/web/src/locales/zh-tw/system.json",
    "apps/web/e2e/tests/system/tool-payload-retention.spec.ts",
    "apps/web/e2e/tests/system/archived-data-retention.spec.ts",
    "apps/web/e2e/tests/system/mobile-tool-payload-retention.spec.ts",
    "apps/web/src/settings-routes.tsx",
    "apps/web/src/settings-routes.test.ts",
    "apps/web/src/settings-route-helpers.test.ts",
    "apps/web/lib/settings-discovery/catalog/system.ts",
    "apps/web/components/settings/system/backups-table.tsx",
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
    "apps/web/e2e/helpers/archived-data-retention.ts",
    "apps/web/components/settings/system/cleanup-analysis-panel.tsx",
    "apps/web/components/settings/system/cleanup-custom-ages.tsx",
    "apps/web/components/settings/system/cleanup-dialog-shell.tsx",
    "apps/web/components/settings/system/cleanup-model.ts",
    "apps/web/components/settings/system/cleanup-review.test.tsx",
    "apps/web/components/settings/system/cleanup-run-panel.tsx",
    "apps/web/components/settings/system/cleanup-schedule.tsx",
    "apps/web/components/settings/system/cleanup-selection-controls.tsx",
    "apps/web/components/settings/system/cleanup-storage-summary.tsx",
    "apps/web/components/settings/system/cleanup-test-fixtures.tsx",
    "apps/web/components/settings/system/cleanup-workspace-hooks.ts",
    "apps/web/components/settings/system/database-details.tsx",
    "apps/web/hooks/domains/system/use-database-size-warning.ts",
    "apps/web/lib/types/database-cleanup.ts",
    "apps/web/components/settings/system/system-route-copy.test.ts",
    "apps/backend/internal/system/cleanup/review_fixes_test.go",
    "apps/web/components/settings/system/cleanup-review-capacity.test.tsx"
  ],
  "scenarios": [
    {
      "id": "workspace-1",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.1"
      ],
      "owner": "05-workspace",
      "setup": "Cold load, cached measurements, partial failure, unavailable engine and slow refresh",
      "action": "In the component fixture, Open Data & Logs, retry one failed source and switch between database and backups",
      "expected": "The page shall show usable data progressively with source timestamps, preserve draft choices and distinguish unavailable data from zero. It shall show growth since comparable samples, separate recovery copies and expose backup management without automatically deleting copies.",
      "check": "progressive storage in the isolated Vitest fixture with mocked reads and focus assertions",
      "surfaces": []
    },
    {
      "id": "workspace-2",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.2"
      ],
      "owner": "05-workspace",
      "setup": "Overlapping stale and live scans, no matches and interrupted network",
      "action": "In the component fixture, Change the period, analyze, reconnect, cancel and retry with matching data",
      "expected": "The page shall show one current result, clearly identify partial progress, reject late responses, disable review until fresh and explain empty, stale and error states with the next action. Both old target IDs shall resolve in the fixture.",
      "check": "single current estimate in the isolated Vitest fixture with mocked reads and focus assertions",
      "surfaces": []
    },
    {
      "id": "storage-controls",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.1"
      ],
      "owner": "05-workspace",
      "setup": "Mocked logical-only status, isolated storage keys and a finished-only draft",
      "action": "Open Details, set a threshold, remount above it, disable it and edit ages and scope",
      "expected": "Only the same user and database see the warning. Logical totals have retry, and every edit invalidates review.",
      "check": "progressive storage",
      "surfaces": []
    }
  ]
}
```

## Verification

Highest risk: A late successful response re-enables review for a different cutoff. Nonvisual component state checks only. Capture and interaction evidence belongs to Task 06.

- AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.1 — Cold load, cached measurements, partial failure, unavailable engine and slow refresh. Open Data & Logs, retry one failed source and switch between database and backups. The page shall show usable data progressively with source timestamps, preserve draft choices and distinguish unavailable data from zero. It shall show growth since comparable samples, separate recovery copies and expose backup management without automatically deleting copies. Proof via progressive storage in the isolated Vitest fixture with mocked reads and focus assertions.
- AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.2 — Overlapping stale and live scans, no matches and interrupted network. Change the period, analyze, reconnect, cancel and retry with matching data. The page shall show one current result, clearly identify partial progress, reject late responses, disable review until fresh and explain empty, stale and error states with the next action. Both old target IDs shall resolve in the fixture. Proof via single current estimate in the isolated Vitest fixture with mocked reads and focus assertions.

- AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.1 — Mocked logical-only status, isolated storage keys and a finished-only draft. Open Details, set a threshold, remount above it, disable it and edit ages and scope. Only the same user and database see the warning. Logical totals have retry, and every edit invalidates review. Proof via progressive storage.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/settings/system/database-cleanup.test.tsx)
```

## Files likely touched

- `apps/web/components/settings/system/data-logs-settings.tsx`
- `apps/web/components/settings/system/database-stats-card.tsx`
- `apps/web/components/settings/system/tool-payload-retention-card.tsx`
- `apps/web/components/settings/system/archived-data-retention-card.tsx`
- `apps/web/components/settings/system/database-cleanup.tsx`
- `apps/web/lib/api/domains/system-api.ts`
- `apps/web/hooks/domains/system/use-database-cleanup.ts`
- `apps/web/components/settings/system/database-cleanup.test.tsx`
- `apps/web/src/locales/en/system.json`
- `apps/web/src/locales/fr/system.json`
- `apps/web/src/locales/ja/system.json`
- `apps/web/src/locales/ko/system.json`
- `apps/web/src/locales/pseudo/system.json`
- `apps/web/src/locales/pt-pt/system.json`
- `apps/web/src/locales/zh-cn/system.json`
- `apps/web/src/locales/zh-hk/system.json`
- `apps/web/src/locales/zh-tw/system.json`
- `apps/web/e2e/tests/system/tool-payload-retention.spec.ts`
- `apps/web/e2e/tests/system/archived-data-retention.spec.ts`
- `apps/web/e2e/tests/system/mobile-tool-payload-retention.spec.ts`
- `apps/web/src/settings-routes.tsx`
- `apps/web/src/settings-routes.test.ts`
- `apps/web/src/settings-route-helpers.test.ts`
- `apps/web/lib/settings-discovery/catalog/system.ts`
- `apps/web/components/settings/system/backups-table.tsx`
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
- `apps/web/e2e/helpers/archived-data-retention.ts`

## Dependencies

04-schedule

## Risks

A late successful response re-enables review for a different cutoff.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/system-page/requirements/database-cleanup.md) and [design](../../specs/system-page/system-design/database-cleanup.md), section "Storage and analysis workspace". Reuse adjacent tests and fixtures. Add newly discovered input paths to Scenarios before recording proof.

## Results

```json
[
  {
    "id": "workspace-1",
    "attempt": 1,
    "revision": "a6c2b6791ab5cb43fc172650abf8a2f689d98cf9",
    "observed": "The isolated Vitest fixture passed progressive storage, drag/draft preservation, source retry, unavailable-engine, backup navigation and review capacity/choice assertions across database-cleanup.test.tsx, cleanup-review-capacity.test.tsx and related settings tests (86 files / 776 tests).",
    "digest": "12905064d5a539aaa40ea1d1b5b44ddbda75f17781f7754ed774c5ed97d6c82f",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/frontend-unit-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/frontend-typecheck.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/frontend-lint.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/i18n-check.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/frontend-lint.log": "b33bc7875acdf12558fc7e3b868b247c33843536a06331a80dc5ccdf99745e44",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/frontend-typecheck.log": "4274de44adc6235712091bbaa582a20b71b5603f09c0ab22e5ccf07cd3bfbc8d",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/frontend-unit-tests.log": "017d0d7512afe43c04d62d3d11317f3f1e85710f4a38fcbd3fc8726815c270d7",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/i18n-check.log": "68176d8cac08c6fdc9f5d0dec81949d7efca319821b8e37c289ef7cc20eb6325"
    }
  },
  {
    "id": "workspace-2",
    "attempt": 1,
    "revision": "a6c2b6791ab5cb43fc172650abf8a2f689d98cf9",
    "observed": "The isolated Vitest fixture passed single current estimate, stale/empty/partial/error/offline states, late-response rejection, disabled review until fresh, hiding old category estimates on selection mismatch and consumed runs, cancel and legacy target resolver assertions (86 files / 776 tests).",
    "digest": "12905064d5a539aaa40ea1d1b5b44ddbda75f17781f7754ed774c5ed97d6c82f",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/frontend-unit-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/frontend-typecheck.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/frontend-lint.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/i18n-check.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/frontend-lint.log": "b33bc7875acdf12558fc7e3b868b247c33843536a06331a80dc5ccdf99745e44",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/frontend-typecheck.log": "4274de44adc6235712091bbaa582a20b71b5603f09c0ab22e5ccf07cd3bfbc8d",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/frontend-unit-tests.log": "017d0d7512afe43c04d62d3d11317f3f1e85710f4a38fcbd3fc8726815c270d7",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/i18n-check.log": "68176d8cac08c6fdc9f5d0dec81949d7efca319821b8e37c289ef7cc20eb6325"
    }
  },
  {
    "id": "storage-controls",
    "attempt": 1,
    "revision": "a6c2b6791ab5cb43fc172650abf8a2f689d98cf9",
    "observed": "The isolated Vitest fixture passed Details logical stats retry, per-user/database local threshold keys, remount warning, disable, draft invalidation and review destination/space/recovery controls (86 files / 776 tests).",
    "digest": "12905064d5a539aaa40ea1d1b5b44ddbda75f17781f7754ed774c5ed97d6c82f",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/frontend-unit-tests.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/frontend-typecheck.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/frontend-lint.log",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/i18n-check.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/frontend-lint.log": "b33bc7875acdf12558fc7e3b868b247c33843536a06331a80dc5ccdf99745e44",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/frontend-typecheck.log": "4274de44adc6235712091bbaa582a20b71b5603f09c0ab22e5ccf07cd3bfbc8d",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/frontend-unit-tests.log": "017d0d7512afe43c04d62d3d11317f3f1e85710f4a38fcbd3fc8726815c270d7",
      "/root/.cache/kdev-control/runs/20261218-cleanup-fix2-verification/i18n-check.log": "68176d8cac08c6fdc9f5d0dec81949d7efca319821b8e37c289ef7cc20eb6325"
    }
  }
]
```
