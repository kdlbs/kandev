---
id: "01-priority-rule"
specification_version: 1
title: "Sort sidebar tasks by priority"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-SIDEBAR-PRIORITY-SORT-001
acceptance_criteria:
  - AC-UI-SIDEBAR-PRIORITY-SORT-001.1
  - AC-UI-SIDEBAR-PRIORITY-SORT-001.2
  - AC-UI-SIDEBAR-PRIORITY-SORT-001.3
  - AC-UI-SIDEBAR-PRIORITY-SORT-001.4
  - AC-UI-SIDEBAR-PRIORITY-SORT-001.5
  - AC-UI-SIDEBAR-PRIORITY-SORT-001.6
system_design:
  - ../../specs/ui/system-design/sidebar-running-first-activity-sort.md
---

# Task 01: Sort sidebar tasks by priority

## Summary

Add Priority to the sidebar sort chain. Local data and server pages rank critical,
high, medium, then low, and the editor offers the rule on desktop and phone.

## In scope

- The `priority` key in the stored view, the server query and local evaluation.
- The rule and its two directions in the sort editor, in every supported locale.
- One row in the sort table of `docs/public/tasks-and-workflows.md`.

## Out of scope

- Default views, board sorting, priority icons and priority filters.
- Subtree aggregation, schema and migration changes.

## Acceptance

- Local and server evaluation return the same order for the shared cases.
- Server ranking admits a critical task from outside the first page.
- Desktop and phone keep the rule after a reload and follow a live priority change.

## ASCII UI preview

See the [full preview](plan.md#ascii-ui-preview). UI-01 covers
AC-UI-SIDEBAR-PRIORITY-SORT-001.2 and AC-UI-SIDEBAR-PRIORITY-SORT-001.5. UI-02 covers
AC-UI-SIDEBAR-PRIORITY-SORT-001.1 and AC-UI-SIDEBAR-PRIORITY-SORT-001.6.

```text
UI-01, desktop and phone
Before (Newest first)       After (Priority, then Title)
  Todo                        Todo
    rename a label   low        payment outage    critical
    update the guide medium     update the guide  medium
    payment outage   critical   rename a label    low

UI-02
  Sort                         desktop, one line per rule
  [ Priority  v ] [ Highest first v ] ... x
  [ Title     v ] [ Ascending     v ] ... x
  + Add sort

  Sort                         phone, fields stacked in each rule
  Sort field 1          ... x
  [ Priority       v ]
  [ Highest first  v ]
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/models/sidebar_task_view.go",
    "apps/backend/internal/task/models/sidebar_task_view_test.go",
    "apps/backend/internal/task/repository/sqlite/sidebar_task_query.go",
    "apps/backend/internal/task/repository/sqlite/sidebar_task_query_base.go",
    "apps/backend/internal/task/repository/sqlite/sidebar_task_query_page_sql.go",
    "apps/backend/internal/task/repository/sqlite/sidebar_task_query_priority_test.go",
    "apps/backend/internal/task/repository/testdata/sidebar-local-conformance.json",
    "apps/web/components/task/sidebar-filter/sort-chain-editor.test.tsx",
    "apps/web/components/task/sidebar-filter/sort-chain-editor.tsx",
    "apps/web/components/task/sidebar-filter/sort-chain-rule-card.tsx",
    "apps/web/components/task/sidebar-filter/sort-picker.tsx",
    "apps/web/e2e/tests/task/mobile-sidebar-priority-sort.spec.ts",
    "apps/web/e2e/tests/task/sidebar-priority-sort-helpers.ts",
    "apps/web/e2e/tests/task/sidebar-priority-sort.spec.ts",
    "apps/web/lib/kanban/task-order.ts",
    "apps/web/lib/sidebar/apply-view.ts",
    "apps/web/lib/sidebar/sidebar-local-order.ts",
    "apps/web/lib/sidebar/sidebar-sort-chain.test.ts",
    "apps/web/lib/sidebar/sidebar-sort-chain.ts",
    "apps/web/lib/sidebar/sidebar-task-source.ts",
    "apps/web/lib/state/slices/task-overview-coverage.test.ts",
    "apps/web/lib/state/slices/task-overview-coverage.ts",
    "apps/web/lib/state/slices/ui/sidebar-view-types.ts",
    "apps/web/lib/state/slices/ui/ui-slice-migration.test.ts",
    "apps/web/lib/state/slices/ui/ui-slice.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "docs/public/tasks-and-workflows.md"
  ],
  "scenarios": [
    {
      "id": "same-order",
      "ac": [
        "AC-UI-SIDEBAR-PRIORITY-SORT-001.2",
        "AC-UI-SIDEBAR-PRIORITY-SORT-001.3",
        "AC-UI-SIDEBAR-PRIORITY-SORT-001.4"
      ],
      "owner": "01-priority-rule",
      "setup": "Seed all four priorities, equal priorities, a critical subtask under a low parent, a pinned task and step groups.",
      "action": "Evaluate Priority in both directions, first and as a later rule, locally and in SQL.",
      "expected": "Both paths return the same IDs. Equal priorities follow the next rule. The subtask leads its siblings and its parent keeps its place.",
      "check": "Run the shared priority cases in TestSidebarLocalViewSQLiteConformance and sidebar-local-conformance.test.ts.",
      "surfaces": []
    },
    {
      "id": "rank-before-paging",
      "ac": [
        "AC-UI-SIDEBAR-PRIORITY-SORT-001.3"
      ],
      "owner": "01-priority-rule",
      "setup": "Use a page smaller than the list, with the critical task last by activity. Remove the priority field from one local snapshot.",
      "action": "Fetch every page in both directions. Ask the coverage check for a Priority view.",
      "expected": "The critical task is on the first page and every ID appears once. The incomplete snapshot is not used locally.",
      "check": "Run TestSidebarPriorityRanksBeforePaging on SQLite and PostgreSQL, and task-overview-coverage.test.ts.",
      "surfaces": []
    },
    {
      "id": "saved-rule",
      "ac": [
        "AC-UI-SIDEBAR-PRIORITY-SORT-001.1",
        "AC-UI-SIDEBAR-PRIORITY-SORT-001.6"
      ],
      "owner": "01-priority-rule",
      "setup": "Stored views and drafts with Priority as first and later rule, plus existing views without it.",
      "action": "Load and migrate the views. Add Priority in the editor and reverse it.",
      "expected": "The rule keeps its position and direction, duplicates are refused and other views are unchanged. A new rule starts as Highest first.",
      "check": "Run sidebar_task_view_test.go, sidebar-sort-chain.test.ts, ui-slice-migration.test.ts and sort-chain-editor.test.tsx.",
      "surfaces": []
    },
    {
      "id": "sort-journey",
      "ac": [
        "AC-UI-SIDEBAR-PRIORITY-SORT-001.1",
        "AC-UI-SIDEBAR-PRIORITY-SORT-001.2",
        "AC-UI-SIDEBAR-PRIORITY-SORT-001.3",
        "AC-UI-SIDEBAR-PRIORITY-SORT-001.5",
        "AC-UI-SIDEBAR-PRIORITY-SORT-001.6"
      ],
      "owner": "01-priority-rule",
      "setup": "Two step groups whose newest tasks have the lowest priorities, and an open conversation. Desktop runs once with local data and once with server pages.",
      "action": "Choose Priority, add Title, save the view, reload, raise one task to high, then choose Lowest first on desktop.",
      "expected": "UI-01 and UI-02 order appears in each group, survives the reload and follows the priority change without a reload. The conversation stays open.",
      "check": "Run both priority Playwright specs with the running-first specs as controls. Inspect the captures against UI-01, UI-02 and the shared UI review.",
      "surfaces": [
        "desktop/rule",
        "desktop/order",
        "phone/rule",
        "phone/order"
      ]
    }
  ]
}
```

## Verification

Run from the repository root. The server tests also need
`KANDEV_TEST_POSTGRES_DSN` to cover PostgreSQL.

```bash
(cd apps/backend && go test -trimpath ./internal/task/models ./internal/task/repository/sqlite -run Sidebar -count=1)
(cd apps/web && pnpm exec vitest run components/task/sidebar-filter lib/sidebar lib/kanban lib/state/slices/task-overview-coverage.test.ts lib/state/slices/ui)
(cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/task/sidebar-priority-sort.spec.ts e2e/tests/task/sidebar-running-first-activity-sort.spec.ts -- --retries=0)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/task/mobile-sidebar-priority-sort.spec.ts e2e/tests/task/mobile-sidebar-running-first-activity-sort.spec.ts -- --retries=0)
git diff --check
```

## Files likely touched

- The files in the scenario inputs.

## Dependencies

None.

## Risks

- Ranking after paging hides a critical task on a long list. The paging test
  covers both SQL dialects.

## Parallelism

`sequential`

## Inputs

- [Priority sort rule](../../specs/ui/requirements/sidebar-running-first-activity-sort.md#req-ui-sidebar-priority-sort-001-priority-sort-rule)
  and [Priority rank](../../specs/ui/system-design/sidebar-running-first-activity-sort.md#priority-rank).
- `apps/backend/internal/task/repository/sqlite/sidebar_task_query_base.go`: the
  color rank projection, the pattern for `priority_rank`.
- `apps/web/lib/kanban/task-order.ts`: `priorityRank`, the board's order.
- `apps/web/e2e/tests/task/sidebar-running-first-activity-sort-helpers.ts`: the
  sort editor helpers used by both browser specs.

## Results

```json
[
  {
    "id": "same-order",
    "attempt": 1,
    "revision": "f2c9b7a96c + working tree",
    "digest": "ee522bf80b6bb07c596f3dc3288e4e2d25d0daff2c71aa121ef4707d692915df",
    "command": "cd apps/backend && go test -trimpath ./internal/task/models ./internal/task/repository/sqlite -run Sidebar -count=1 -v\ncd apps/web && pnpm exec vitest run components/task/sidebar-filter lib/sidebar lib/kanban lib/state/slices/task-overview-coverage.test.ts lib/state/slices/ui",
    "observed": "SQL and local evaluation returned the same IDs in all seven priority cases. Highest first gave critical, high, medium-new, medium-old, low with critical-child before low-child. Lowest first gave the reverse ranks.",
    "evidence": [
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/go.log",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/web.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/go.log": "2ffa2ca1f3568d61353d693eacb33e49f457c77e7fe3c2a3e90e8aa5d397fc9b",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/web.log": "451866988de5ae8905ef6fdbf316b71acd2e7b8345de047e4ce595a9257266ea"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "rank-before-paging",
    "attempt": 1,
    "revision": "f2c9b7a96c + working tree",
    "digest": "ee522bf80b6bb07c596f3dc3288e4e2d25d0daff2c71aa121ef4707d692915df",
    "command": "cd apps/backend && go test -trimpath ./internal/task/models ./internal/task/repository/sqlite -run Sidebar -count=1 -v\ncd apps/web && pnpm exec vitest run components/task/sidebar-filter lib/sidebar lib/kanban lib/state/slices/task-overview-coverage.test.ts lib/state/slices/ui",
    "observed": "SQLite and PostgreSQL 17 put the critical task on the first page and returned every ID once. A snapshot without the priority field was refused for local evaluation.",
    "evidence": [
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/go.log",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/web.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/go.log": "2ffa2ca1f3568d61353d693eacb33e49f457c77e7fe3c2a3e90e8aa5d397fc9b",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/web.log": "451866988de5ae8905ef6fdbf316b71acd2e7b8345de047e4ce595a9257266ea"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "saved-rule",
    "attempt": 1,
    "revision": "f2c9b7a96c + working tree",
    "digest": "ee522bf80b6bb07c596f3dc3288e4e2d25d0daff2c71aa121ef4707d692915df",
    "command": "cd apps/backend && go test -trimpath ./internal/task/models ./internal/task/repository/sqlite -run Sidebar -count=1 -v\ncd apps/web && pnpm exec vitest run components/task/sidebar-filter lib/sidebar lib/kanban lib/state/slices/task-overview-coverage.test.ts lib/state/slices/ui",
    "observed": "1233 web tests and the Go view tests passed. The rule kept its position and direction, a second Priority rule was refused and a new rule started as Highest first.",
    "evidence": [
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/go.log",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/web.log",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/static.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/go.log": "2ffa2ca1f3568d61353d693eacb33e49f457c77e7fe3c2a3e90e8aa5d397fc9b",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/web.log": "451866988de5ae8905ef6fdbf316b71acd2e7b8345de047e4ce595a9257266ea",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/static.log": "d7fb47266048b3cafc59c13290926e0fb3dd5b18ded76339269460a6d34c58ea"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "sort-journey",
    "attempt": 1,
    "revision": "f2c9b7a96c + working tree",
    "digest": "ee522bf80b6bb07c596f3dc3288e4e2d25d0daff2c71aa121ef4707d692915df",
    "command": "cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/task/sidebar-priority-sort.spec.ts -- --retries=0 && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/task/mobile-sidebar-priority-sort.spec.ts -- --retries=0",
    "observed": "Both desktop runs and the phone run showed the expected order in each step, after a reload and after a live change to high. The conversation stayed open. The step that holds the first task leads, as with other rules. All four running-first control tests passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/e2e-desktop.log",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/e2e-phone.log",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/control-desktop.log",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/control-phone.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/e2e-desktop.log": "30cbdf98cf9cdb6646738ba219355373657b661edc15ea7d8bb68c67f2943904",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/e2e-phone.log": "2e877c4a3aac37719a2d4270435c9484979b7e6b619ff1ebe84e7f536f7d989c",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/control-desktop.log": "7d9ea092ec5aaed4c870337b4a9dbb82fcf4145c3bf4f06bc2f6eb7f08b35705",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/control-phone.log": "d924095979a467d1da624cbb8782ef15baa32f3d3ea558f28ec1cab7806cebff",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/desktop-rule.png": "8931cdfc36e0f2a232debf5781a71c20cf466cc0351f8a73bfd03199c3a373d7",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/desktop-order.png": "dc6ebb845ed56180a59001b73a854fbaf2115314399b07ffd5db3834b96600e9",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/phone-rule.png": "0228b9211a2445b1c552fbbda722d22eb8a84d21c2953efac23908d20678d613",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/phone-order.png": "19b1b3eddffec1a16837862052d6b35f7138f31fc9129ad54ca99b2cd953dbd4"
    },
    "verdict": "pass",
    "review": {
      "desktop/rule": {
        "capture": "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/desktop-rule.png",
        "simplicity_verdict": "pass",
        "simplicity": "One more field in the existing picker, with a direction that names its effect.",
        "visual_verdict": "pass",
        "visual": "Both rule rows fit on one line. The summary reads Priority: Highest first, then Title: Ascending."
      },
      "desktop/order": {
        "capture": "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/desktop-order.png",
        "simplicity_verdict": "pass",
        "simplicity": "No new row element. The order matches the existing priority icons.",
        "visual_verdict": "pass",
        "visual": "Critical leads, medium follows, low is last inside the step. The conversation stays open beside the list."
      },
      "phone/rule": {
        "capture": "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/phone-rule.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same fields and words as desktop.",
        "visual_verdict": "pass",
        "visual": "The fields stack inside each rule without clipping. The direction control is at least 44 px high."
      },
      "phone/order": {
        "capture": "~/.cache/kdev-control/runs/sidebar-priority-sort/a1/phone-order.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same order as desktop in the task drawer.",
        "visual_verdict": "pass",
        "visual": "Titles, icons and menus stay aligned. The second step starts with its high task."
      }
    }
  },
  {
    "id": "same-order",
    "attempt": 2,
    "revision": "85ec97a2ba + working tree",
    "digest": "ed5c1e68a28e9ea638bbef101a0ae5338267914bc3c81c13705564baa3a09bc3",
    "command": "cd apps/backend && go test -trimpath ./internal/task/models ./internal/task/repository/sqlite -run Sidebar -count=1 -v\ncd apps/web && pnpm exec vitest run components/task/sidebar-filter lib/sidebar lib/kanban lib/state/slices/task-overview-coverage.test.ts lib/state/slices/ui",
    "observed": "SQL and local evaluation returned the same IDs in all seven priority cases. Highest first gave critical, high, medium-new, medium-old, low with critical-child before low-child. Lowest first gave the reverse ranks.",
    "evidence": [
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/go.log",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/web.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/go.log": "4c6be1ff33e7f936331d86b2edead887237753458af1196061a4fd1ab63aea34",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/web.log": "5d187d8da82519885086223f6f6a577f523229ca7306fef53fd4ed215fd7e941"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "Review found that the local browser run opened the task directly and used server pages. It now starts on the board. All checks were repeated."
  },
  {
    "id": "rank-before-paging",
    "attempt": 2,
    "revision": "85ec97a2ba + working tree",
    "digest": "ed5c1e68a28e9ea638bbef101a0ae5338267914bc3c81c13705564baa3a09bc3",
    "command": "cd apps/backend && go test -trimpath ./internal/task/models ./internal/task/repository/sqlite -run Sidebar -count=1 -v\ncd apps/web && pnpm exec vitest run components/task/sidebar-filter lib/sidebar lib/kanban lib/state/slices/task-overview-coverage.test.ts lib/state/slices/ui",
    "observed": "SQLite and PostgreSQL 17 put the critical task on the first page and returned every ID once. A snapshot without the priority field was refused for local evaluation.",
    "evidence": [
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/go.log",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/web.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/go.log": "4c6be1ff33e7f936331d86b2edead887237753458af1196061a4fd1ab63aea34",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/web.log": "5d187d8da82519885086223f6f6a577f523229ca7306fef53fd4ed215fd7e941"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "Review found that the local browser run opened the task directly and used server pages. It now starts on the board. All checks were repeated."
  },
  {
    "id": "saved-rule",
    "attempt": 2,
    "revision": "85ec97a2ba + working tree",
    "digest": "ed5c1e68a28e9ea638bbef101a0ae5338267914bc3c81c13705564baa3a09bc3",
    "command": "cd apps/backend && go test -trimpath ./internal/task/models ./internal/task/repository/sqlite -run Sidebar -count=1 -v\ncd apps/web && pnpm exec vitest run components/task/sidebar-filter lib/sidebar lib/kanban lib/state/slices/task-overview-coverage.test.ts lib/state/slices/ui",
    "observed": "1233 web tests and the Go view tests passed. The rule kept its position and direction, a second Priority rule was refused and a new rule started as Highest first.",
    "evidence": [
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/go.log",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/web.log",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/static.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/go.log": "4c6be1ff33e7f936331d86b2edead887237753458af1196061a4fd1ab63aea34",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/web.log": "5d187d8da82519885086223f6f6a577f523229ca7306fef53fd4ed215fd7e941",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/static.log": "d7fb47266048b3cafc59c13290926e0fb3dd5b18ded76339269460a6d34c58ea"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "Review found that the local browser run opened the task directly and used server pages. It now starts on the board. All checks were repeated."
  },
  {
    "id": "sort-journey",
    "attempt": 2,
    "revision": "85ec97a2ba + working tree",
    "digest": "ed5c1e68a28e9ea638bbef101a0ae5338267914bc3c81c13705564baa3a09bc3",
    "command": "cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/task/sidebar-priority-sort.spec.ts -- --retries=0 && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/task/mobile-sidebar-priority-sort.spec.ts -- --retries=0",
    "observed": "The local desktop and phone runs sent no priority query to the server, the server run did. All three showed the expected order in both directions or as Highest first on phone, followed a received task.updated event, and kept the order after a reload. The saved view held the full chain and no draft. The conversation stayed open. All four running-first control tests passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/e2e-desktop.log",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/e2e-phone.log",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/control-desktop.log",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/control-phone.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/e2e-desktop.log": "9444da14a6335f33fd1889ea1cb1fcb01e0632e544229582fab5b2867cf6131c",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/e2e-phone.log": "34d49ed8600d0186b9a4352e54e34183b0cfa9ea80485d4d2536baccb0862866",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/control-desktop.log": "79c773b981707a72ace115cd05a1e1cb8078a662dcf21ee59b7a2e46cf1ef880",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/control-phone.log": "4a915cc41c2d8a035b66c25bfe5d2442b5b18e29b755a5faf72b1bb18ed40f7d",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/desktop-rule.png": "803f4181bdd1925bbf3c091f9a015e3575a1a03f365537ee897939aa64331124",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/desktop-order.png": "975691e5c54186986dc5619d6c17951da67ae161832ad7e98fa77b0d1b77900b",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/phone-rule.png": "a4beb52e804d692300af0f1fe6964fe7792012a12cad9125f39d949577d4c03f",
      "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/phone-order.png": "19b1b3eddffec1a16837862052d6b35f7138f31fc9129ad54ca99b2cd953dbd4"
    },
    "verdict": "pass",
    "review": {
      "desktop/rule": {
        "capture": "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/desktop-rule.png",
        "simplicity_verdict": "pass",
        "simplicity": "One more field in the existing picker, with a direction that names its effect.",
        "visual_verdict": "pass",
        "visual": "Both rule rows fit on one line. The summary reads Priority: Highest first, then Title: Ascending."
      },
      "desktop/order": {
        "capture": "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/desktop-order.png",
        "simplicity_verdict": "pass",
        "simplicity": "No new row element. The order matches the existing priority icons.",
        "visual_verdict": "pass",
        "visual": "Critical leads, medium follows, low is last inside the step. The conversation stays open beside the list."
      },
      "phone/rule": {
        "capture": "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/phone-rule.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same fields and words as desktop.",
        "visual_verdict": "pass",
        "visual": "The fields stack inside each rule without clipping. The direction control is at least 44 px high."
      },
      "phone/order": {
        "capture": "~/.cache/kdev-control/runs/sidebar-priority-sort/a2/phone-order.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same order as desktop in the task drawer.",
        "visual_verdict": "pass",
        "visual": "Titles, icons and menus stay aligned. The second step starts with its high task."
      }
    },
    "resolution": "Review found that the local browser run opened the task directly and used server pages. It now starts on the board. All checks were repeated."
  }
]
```
