---
id: "07-stats-view"
specification_version: 1
title: "Add Stats Workflows and document the metrics"
status: done
wave: 5
depends_on:
  - "05-full-breakdown"
  - "06-stats-report"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-COSTS-STEP-USAGE-004
acceptance_criteria:
  - AC-COSTS-STEP-USAGE-004.1
  - AC-COSTS-STEP-USAGE-004.2
  - AC-COSTS-STEP-USAGE-004.4
  - AC-COSTS-STEP-USAGE-004.5
  - AC-COSTS-STEP-USAGE-004.6
  - AC-COSTS-STEP-USAGE-004.7
  - AC-COSTS-STEP-USAGE-004.10
system_design:
  - ../../specs/costs/system-design/workflow-step-usage.md
---

# Task 07: Add Stats Workflows and document the metrics

## Summary

Add the Workflows view with filters, charts, step table and drill-down. Document each metric and its limits.

## In scope

- Stats navigation, URL filters, summary, charts, table and contributing tasks.
- Phone filter drawer and metric rows.
- Copy Stats text, localized copy and public documentation.
- One integrated journey from Stats to the task breakdown.

## Out of scope

- Alerts, budgets and cross-workspace reports.

## Acceptance

- Workflows works with usage history on and off.
- A step opens its tasks, whose filtered values sum to the row.
- A task opens its unfiltered breakdown, labelled as the whole task on desktop and phone.
- Public docs define every metric, where filters stop and the limits of older data.

## ASCII UI preview

From the [full preview](plan.md#ascii-ui-preview). Covers AC-COSTS-STEP-USAGE-004.1, AC-COSTS-STEP-USAGE-004.2, AC-COSTS-STEP-USAGE-004.4, AC-COSTS-STEP-USAGE-004.5, AC-COSTS-STEP-USAGE-004.6, AC-COSTS-STEP-USAGE-004.7, AC-COSTS-STEP-USAGE-004.10.

```text
UI-05: Stats > Workflows (desktop)
+--------------------------------------------------------------------+
| Statistics   Overview  Token Usage  WORKFLOWS  [week|MONTH|all]    |
| [Workflow v] [Repository v] [Agent v] [Model v]                    |
| Cost in range | Per completed task | Repeat spend | Return | Wait  |
| Cost by step and model          | Active and waiting by step       |
| Cost per completed task over time (cohort size per point)          |
| Steps                                        [ TOTALS | Per task ] |
| Step  Tasks Visits Turns Tokens Cost Share Active Waiting Med P90 Cov |
| v Review & QA  39  63  702  128.4M  $112.30  31.6%  ...            |
|     Tasks matching filters                                         |
|     Migrate session tokens  $8.12     Open whole-task breakdown    |
| Unattributed ...                                                   |
| Total ...                                                          |
+--------------------------------------------------------------------+
```

```text
UI-06: Stats > Workflows (phone)
+------------------------------+
| Statistics      [Copy Stats] |
| Overview  Token  WORKFLOWS   |
| [week] [MONTH] [all]         |
| [Workflow Feature2 v][Filter]|  other filters open a drawer
| Cost $355.00 | Per task $7.96|
| [Cost][Tokens][Turns][TIME]  |
| Review & QA       74h 00m  > |  opens contributing tasks
| ##///////////                |
+------------------------------+
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/app/stats/stats-navigation.tsx",
    "apps/web/app/stats/workflow-usage-page-client.tsx",
    "apps/web/app/stats/workflow-usage-page-client.test.tsx",
    "apps/web/app/stats/workflow-usage-data.ts",
    "apps/web/app/stats/workflow-usage-filters.tsx",
    "apps/web/app/stats/workflow-usage-charts.tsx",
    "apps/web/app/stats/workflow-usage-table.tsx",
    "apps/web/app/stats/workflow-usage-copy.ts",
    "apps/web/src/spa-routes.tsx",
    "apps/web/src/locales/en/stats.json",
    "apps/web/e2e/tests/layout/stats-workflows.spec.ts",
    "apps/web/e2e/tests/layout/mobile-stats-workflows.spec.ts",
    "apps/backend/internal/task/stepusage/aggregate.go",
    "apps/backend/internal/analytics/handlers/stats_handlers.go",
    "apps/web/components/task/usage/workflow-usage-panel.tsx",
    "docs/public/workflow-usage.md",
    "docs/public/meta.json",
    "apps/web/components/task/usage/workflow-usage-timeline.tsx",
    "apps/web/components/task/usage/workflow-usage-timeline.test.tsx",
    "apps/web/components/task/usage/workflow-usage-table.tsx",
    "apps/web/components/task/usage/mobile-workflow-usage.tsx",
    "apps/web/components/task/DockviewLayout.tsx",
    "apps/web/lib/state/dockview-panel-actions.ts",
    "apps/web/lib/state/slices/ui/types.ts",
    "apps/web/lib/links.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/e2e/tests/chat/workflow-usage-panel.spec.ts",
    "apps/web/e2e/tests/chat/mobile-workflow-usage-panel.spec.ts",
    "apps/backend/internal/task/stepusage/aggregate_test.go",
    "apps/backend/internal/analytics/repository/interface.go",
    "apps/backend/internal/analytics/repository/sqlite/workflow_usage.go",
    "apps/backend/internal/analytics/repository/sqlite/workflow_usage_test.go",
    "apps/backend/internal/analytics/repository/sqlite/workflow_usage_postgres_test.go",
    "apps/backend/internal/analytics/repository/sqlite/workflow_usage_bench_test.go",
    "apps/backend/internal/analytics/handlers/workflow_usage_test.go",
    "apps/backend/internal/analytics/dto/workflow_usage.go",
    "apps/web/app/stats/workflow-usage-format.ts",
    "apps/web/app/stats/workflow-usage-tasks.tsx",
    "apps/web/components/task/usage/workflow-usage-visit.tsx",
    "apps/web/components/task/usage/workflow-usage-visit-time.ts",
    "apps/web/lib/api/domains/workflow-stats-api.ts",
    "apps/web/src/spa-top-level-routes.ts",
    "docs/public/coverage.json",
    "apps/web/src/locales/fr/stats.json",
    "apps/web/src/locales/ja/stats.json",
    "apps/web/src/locales/ko/stats.json",
    "apps/web/src/locales/pseudo/stats.json",
    "apps/web/src/locales/pt-pt/stats.json",
    "apps/web/src/locales/zh-cn/stats.json",
    "apps/web/src/locales/zh-hk/stats.json",
    "apps/web/src/locales/zh-tw/stats.json",
    "apps/web/components/task/usage/workflow-usage-panel-request.tsx",
    "apps/web/components/task-graph/task-graph-panel-request.tsx",
    "apps/web/components/task/dockview-panel-content.tsx",
    "apps/web/components/task/dockview-shared.tsx",
    "apps/web/components/task/task-layout.tsx",
    "apps/web/hooks/domains/task/use-open-workflow-usage.ts",
    "apps/web/hooks/domains/task/use-panel-request.ts",
    "apps/web/lib/state/dockview-extra-panel-actions.ts",
    "apps/web/lib/state/dockview-store.ts",
    "apps/web/lib/state/layout-manager/constants.ts",
    "apps/web/lib/state/layout-manager/renderable-components.ts",
    "apps/backend/internal/analytics/handlers/stats_authz_test.go",
    "apps/backend/internal/analytics/handlers/workflow_usage.go",
    "apps/backend/internal/analytics/models/workflow_usage.go",
    "apps/backend/internal/analytics/repository/sqlite/repository.go",
    "apps/backend/internal/backendapp/storage.go",
    "apps/web/lib/navigation/core-destinations.test.ts"
  ],
  "scenarios": [
    {
      "id": "step-usage-journey",
      "ac": [
        "AC-COSTS-STEP-USAGE-004.1",
        "AC-COSTS-STEP-USAGE-004.2",
        "AC-COSTS-STEP-USAGE-004.4",
        "AC-COSTS-STEP-USAGE-004.5",
        "AC-COSTS-STEP-USAGE-004.6",
        "AC-COSTS-STEP-USAGE-004.7",
        "AC-COSTS-STEP-USAGE-004.10"
      ],
      "owner": "07-stats-view",
      "setup": "seeded workspace with returns, partial prices and one task with $2 matching a model filter and $3 outside it, with history on and off",
      "action": "filter by workflow and model, open Review, then open a task breakdown",
      "expected": "the table and drill-down agree at $2 for that task, the panel reads Whole task, all time at $5, and unavailable time metrics are explained",
      "check": "stats-workflows.spec.ts in chromium and mobile-stats-workflows.spec.ts in mobile-chrome",
      "surfaces": [
        "desktop/stats",
        "desktop/drill-down",
        "phone/stats",
        "phone/filters"
      ],
      "cadence": "integrated"
    }
  ]
}
```

## Verification

Each scenario above names its setup, action, effect and check.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm vitest run app/stats/workflow-usage-page-client.test.tsx)
(cd apps/web && pnpm e2e:run tests/layout/stats-workflows.spec.ts --project=chromium)
(cd apps/web && pnpm e2e:run tests/layout/mobile-stats-workflows.spec.ts --project=mobile-chrome)
```

## Files likely touched

- `apps/web/app/stats/stats-navigation.tsx`
- `apps/web/app/stats/workflow-usage-page-client.tsx`
- `apps/web/app/stats/workflow-usage-page-client.test.tsx`
- `apps/web/app/stats/workflow-usage-data.ts`
- `apps/web/app/stats/workflow-usage-filters.tsx`
- `apps/web/app/stats/workflow-usage-charts.tsx`
- `apps/web/app/stats/workflow-usage-table.tsx`
- `apps/web/app/stats/workflow-usage-copy.ts`
- `apps/web/src/spa-routes.tsx`
- `apps/web/src/locales/en/stats.json`
- `apps/web/e2e/tests/layout/stats-workflows.spec.ts`
- `apps/web/e2e/tests/layout/mobile-stats-workflows.spec.ts`
- `apps/backend/internal/task/stepusage/aggregate.go`
- `apps/backend/internal/analytics/handlers/stats_handlers.go`
- `apps/web/components/task/usage/workflow-usage-panel.tsx`
- `docs/public/workflow-usage.md`
- `docs/public/meta.json`

## Dependencies

Task 05, Task 06.

## Risks

- Three Stats tabs plus ranges are tight at 393px. Check long translations.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/costs/requirements/workflow-step-usage.md)
- [System design](../../specs/costs/system-design/workflow-step-usage.md)

## Results

```json
[
  {
    "id": "step-usage-journey",
    "attempt": 1,
    "observed": "Stats filters, metrics, drill-down and task link worked on desktop and phone.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "0e2cbd79a8756983352bb08664df4a58a913d8429888714a6d0f065515bf2bea",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/e2e-stats.log",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/e2e-stats-mobile.log",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/vitest.log"
    ],
    "review": {
      "desktop/stats": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/stats-workflows--stats-workflows-desktop.png",
        "simplicity": "Filters, summary, charts and table follow the planned order.",
        "visual": "Model and time bars have legends; table fits 1280 px."
      },
      "desktop/drill-down": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/stats-workflows--stats-workflows-drilldown.png",
        "simplicity": "Matching tasks open under the step row.",
        "visual": "Task link and unknown values are clear."
      },
      "phone/stats": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/mobile-stats-workflows--stats-workflows-phone.png",
        "simplicity": "Metrics stack in two columns.",
        "visual": "No sideways overflow."
      },
      "phone/filters": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/mobile-stats-workflows--stats-workflows-phone-filters.png",
        "simplicity": "Secondary filters live in one drawer.",
        "visual": "Full-width touch targets."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/e2e-stats.log": "45d236572a0b37debda783ba6782ec0b673e1b5153f03dea1e535d024d20a5c0",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/e2e-stats-mobile.log": "9c66fa1535cbfeddb22d46da49ccd7dfd56d5089cee4ef45e723736873c3e97e",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/vitest.log": "4e5dc1a628f93163b0f54528a5de5d751d738e49f72a3acda642ccc7465b4632",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/stats-workflows--stats-workflows-desktop.png": "d100ed2e804e0653840a6c8c4a00b39bfff48e76ef481b81d53eb67938233b17",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/stats-workflows--stats-workflows-drilldown.png": "a789fc94c50fcafcd6ec1defe307c03989b2ed39bf165c56683b370f6c7179f0",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/mobile-stats-workflows--stats-workflows-phone.png": "ae5f202f6a6b25b29cc698c4f79990d6bbf4160540aee8978136f030014f57e3",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/mobile-stats-workflows--stats-workflows-phone-filters.png": "f368bbb221e8ce7d56e34a596df1fabb8ee3db429dae948cacaa208d05c2a65d"
    }
  }
]
```
