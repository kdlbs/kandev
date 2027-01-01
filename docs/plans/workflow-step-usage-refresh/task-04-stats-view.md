---
id: "04-stats-view"
specification_version: 1
title: "Redesign Stats Workflows"
status: done
wave: 4
depends_on:
  - "03-full-breakdown"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-COSTS-STEP-USAGE-002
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

# Task 04: Redesign Stats Workflows

## Summary

Join the charts and the table in one card, and add the completion and rework cards.

## In scope

- Metric tiles, step card, expanded details, completion card and rework card.
- Copy Stats text, public documentation and all locales.
- The final journey from Stats to the task breakdown.

## Out of scope

- Alerts, budgets and cross-workspace reports.

## Acceptance

- Typical and slow visit keep their values under an agent or model filter.
- Nothing reads Unknown because a range has no completed task or no return.
- The copied text and the public page name no elapsed or waiting time.

## ASCII UI preview

From the [full preview](plan.md#ascii-ui-preview). Covers AC-COSTS-STEP-USAGE-004.1, AC-COSTS-STEP-USAGE-004.2, AC-COSTS-STEP-USAGE-004.4, AC-COSTS-STEP-USAGE-004.5, AC-COSTS-STEP-USAGE-004.6, AC-COSTS-STEP-USAGE-004.7, AC-COSTS-STEP-USAGE-004.10.

```text
UI-07: Stats > Workflows (desktop)
+--------------------------------------------------------------------+
| [Workflow v] [Repository v] [Agent v] [Model v] Last month, 41 tasks|
| [EST. COST $198.20] [Agent time 34h] [Tokens 337.7M] [Turns 1,399] |
| Cost by step                         # Model A  # Model B  # Model C|
|   Step                 Est. cost Share Per task Typical Slow  Tasks |
| > Analysis  [bbbbc]    $31.40    16%   $0.77    8m      19m   41    |
| v Implement [aaaaaabb] $96.20    49%   $2.53    21m     58m   38    |
|     other metrics, visits, sample size, coverage                    |
|     Move settings to the sidebar   3 visits, 1h 12m    $9.10  >     |
| Cost per completed task  $5.97 [bars] | Rework  $34.60, 17% of cost |
+--------------------------------------------------------------------+
No data: "No completed tasks yet"       | "No rework"
```

```text
UI-08: Stats > Workflows (phone)
+------------------------------+
| [Workflow Feature2 v][Filter]|
| [EST. COST   ][Agent time   ]|
| [Tokens      ][Turns        ]|
| Cost by step        41 tasks |
| Implement        49% $96.20 >|
| [aaaaaaaaaaaaaaaaaaaaa|bbbb] |
| Cost per completed task $5.97|
| Rework  $34.60, 17% of cost  |
+------------------------------+
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/stepusage/report.go",
    "apps/backend/internal/task/stepusage/measure.go",
    "apps/backend/internal/task/stepusage/input.go",
    "apps/backend/internal/task/stepusage/aggregate.go",
    "apps/backend/internal/task/stepusage/intervals.go",
    "apps/backend/internal/task/stepusage/report_test.go",
    "apps/backend/internal/task/stepusage/aggregate_test.go",
    "apps/backend/internal/task/stepusage/stepusagetest/dataset.go",
    "apps/backend/internal/task/repository/sqlite/step_usage_read.go",
    "apps/backend/internal/task/repository/sqlite/step_usage_read_test.go",
    "apps/backend/internal/task/repository/sqlite/step_usage_read_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/step_usage_bench_test.go",
    "apps/backend/internal/task/dto/step_usage.go",
    "apps/backend/internal/task/handlers/task_usage_workflow_test.go",
    "apps/backend/internal/analytics/dto/workflow_usage.go",
    "apps/backend/internal/analytics/handlers/workflow_usage_test.go",
    "apps/backend/internal/analytics/repository/sqlite/workflow_usage.go",
    "apps/backend/internal/analytics/repository/sqlite/workflow_usage_test.go",
    "apps/backend/internal/analytics/repository/sqlite/workflow_usage_postgres_test.go",
    "apps/backend/internal/analytics/repository/sqlite/workflow_usage_bench_test.go",
    "apps/web/hooks/domains/session/use-workflow-usage.ts",
    "apps/web/hooks/domains/session/use-workflow-usage.test.ts",
    "apps/web/lib/types/workflow-usage.ts",
    "apps/web/lib/utils/workflow-usage.ts",
    "apps/web/lib/utils/workflow-usage.test.ts",
    "apps/web/components/task/usage/usage-metric-tiles.tsx",
    "apps/web/components/task/usage/workflow-usage-bar.tsx",
    "apps/web/components/task/usage/usage-colors.ts",
    "apps/web/components/task/usage/usage-colors.test.ts",
    "apps/web/components/task/usage/workflow-usage-bar.test.tsx",
    "apps/web/components/task/usage/usage-activity.tsx",
    "apps/web/components/task/usage/workflow-usage-split.tsx",
    "apps/web/app/stats/workflow-usage-page-client.tsx",
    "apps/web/app/stats/workflow-usage-page-client.test.tsx",
    "apps/web/app/stats/workflow-usage-charts.tsx",
    "apps/web/app/stats/workflow-usage-table.tsx",
    "apps/web/app/stats/workflow-usage-tasks.tsx",
    "apps/web/app/stats/workflow-usage-format.ts",
    "apps/web/app/stats/workflow-usage-format.test.ts",
    "apps/web/app/stats/workflow-usage-copy.ts",
    "apps/web/app/stats/workflow-usage-data.ts",
    "apps/web/e2e/tests/layout/stats-workflows.spec.ts",
    "apps/web/e2e/tests/layout/mobile-stats-workflows.spec.ts",
    "apps/web/src/locales/en/stats.json",
    "apps/web/src/locales/fr/stats.json",
    "apps/web/src/locales/ja/stats.json",
    "apps/web/src/locales/ko/stats.json",
    "apps/web/src/locales/pseudo/stats.json",
    "apps/web/src/locales/pt-pt/stats.json",
    "apps/web/src/locales/zh-cn/stats.json",
    "apps/web/src/locales/zh-hk/stats.json",
    "apps/web/src/locales/zh-tw/stats.json",
    "apps/web/src/locales/fr/_verbatim.json",
    "apps/web/src/locales/pt-pt/_verbatim.json",
    "docs/public/workflow-usage.md",
    "docs/plans/workflow-step-usage/plan.md",
    "apps/web/components/task/usage/workflow-usage-panel.tsx",
    "apps/web/components/task/usage/workflow-usage-table.tsx",
    "apps/web/components/task/usage/mobile-workflow-usage.tsx",
    "apps/web/e2e/tests/chat/workflow-usage-panel.spec.ts",
    "apps/web/e2e/tests/chat/mobile-workflow-usage-panel.spec.ts",
    "apps/web/components/task/chat/conversation-usage-display.tsx",
    "apps/web/components/task/chat/conversation-usage-display.test.tsx",
    "apps/web/components/task/usage/usage-tabs.tsx",
    "apps/web/components/task/usage/workflow-usage-summary.tsx",
    "apps/web/components/task/usage/workflow-usage-steps.tsx",
    "apps/web/components/task/usage/workflow-usage-visit.tsx",
    "apps/web/components/task/usage/workflow-usage-unresolved.test.tsx",
    "apps/web/components/task/usage/conversation-usage-charts.tsx",
    "apps/web/components/task/usage/conversation-usage-details.tsx",
    "apps/web/components/task/mobile/mobile-picker-sheet.tsx",
    "apps/web/lib/api/domains/conversation-usage-api.test.ts",
    "apps/web/hooks/domains/session/use-conversation-usage.ts",
    "apps/web/lib/api/domains/conversation-usage-api.ts",
    "apps/web/lib/utils/conversation-usage.ts",
    "apps/web/e2e/tests/chat/workflow-usage.spec.ts",
    "apps/web/e2e/tests/chat/mobile-workflow-usage.spec.ts",
    "apps/web/e2e/tests/chat/workflow-usage-helpers.ts",
    "apps/web/e2e/tests/chat/conversation-usage.spec.ts",
    "apps/web/e2e/tests/chat/mobile-conversation-usage.spec.ts",
    "apps/web/e2e/tests/chat/conversation-usage-helpers.ts",
    "apps/backend/internal/analytics/models/workflow_usage.go",
    "apps/backend/internal/task/service/service_usage.go",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json"
  ],
  "deleted": [
    "apps/backend/internal/task/repository/sqlite/workflow_wait_end_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_end_postgres_test.go",
    "apps/web/components/task/usage/workflow-usage-timeline.tsx",
    "apps/web/components/task/usage/workflow-usage-timeline.test.tsx",
    "apps/web/components/task/usage/workflow-usage-visit-time.ts"
  ],
  "scenarios": [
    {
      "id": "refresh-journey",
      "ac": [
        "AC-COSTS-STEP-USAGE-004.1",
        "AC-COSTS-STEP-USAGE-004.2",
        "AC-COSTS-STEP-USAGE-004.4",
        "AC-COSTS-STEP-USAGE-004.5",
        "AC-COSTS-STEP-USAGE-004.6",
        "AC-COSTS-STEP-USAGE-004.7",
        "AC-COSTS-STEP-USAGE-004.10"
      ],
      "setup": "workspace with returns, two models, one completed task and one task with $2 inside a model filter and $3 outside it",
      "action": "choose each tile, filter by model, expand Implement, then open the task breakdown",
      "expected": "rows and drill-down agree, typical and slow visit stay filled, and the panel reads Whole task with $5",
      "check": "stats-workflows.spec.ts in chromium and mobile-stats-workflows.spec.ts in mobile-chrome",
      "surfaces": [
        "desktop/stats",
        "desktop/expanded",
        "phone/stats",
        "phone/filters"
      ],
      "cadence": "integrated",
      "owner": "04-stats-view"
    },
    {
      "id": "stats-no-data",
      "ac": [
        "AC-COSTS-STEP-USAGE-004.4",
        "AC-COSTS-STEP-USAGE-004.5"
      ],
      "setup": "a range with work, no completed task and no return",
      "action": "open Stats Workflows",
      "expected": "the cards read No completed tasks yet and No rework, with no Unknown headline",
      "check": "workflow-usage-page-client.test.tsx",
      "surfaces": [],
      "owner": "04-stats-view"
    }
  ]
}
```

## Verification

Each scenario above names its setup, action, effect and check.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath -tags fts5 -run '^TestStepUsageReport|^TestWorkflowUsageAggregate' ./internal/task/stepusage)
(cd apps/backend && go test -trimpath -tags fts5 -run '^TestStepUsage|^TestPostgresStepUsage|WorkflowWait' ./internal/task/repository/sqlite)
(cd apps/backend && go test -trimpath -tags fts5 -run '^TestTaskWorkflowUsage' ./internal/task/handlers)
(cd apps/backend && go test -trimpath -tags fts5 -run '^TestWorkflowUsage' ./internal/analytics/...)
(cd apps/web && pnpm vitest run app/stats components/task/usage lib/utils/workflow-usage.test.ts)
(cd apps/web && pnpm e2e:run tests/layout/stats-workflows.spec.ts --project=chromium)
(cd apps/web && pnpm e2e:run tests/layout/mobile-stats-workflows.spec.ts --project=mobile-chrome)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm run typecheck)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Files likely touched

The scenario inputs above are the full list.

## Dependencies

Task 03.

## Risks

- The table is wide. Check long translations and the phone layout.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/costs/requirements/workflow-step-usage.md)
- [System design](../../specs/costs/system-design/workflow-step-usage.md)

## Results

```json
[
  {
    "id": "refresh-journey",
    "attempt": 1,
    "observed": "Rows and drill-down agreed, typical and slow visit stayed filled under a model filter, and the task opened whole.",
    "revision": "53d38ba051 plus uncommitted changes",
    "digest": "bad0be221a44c15890b3afdde998455b3f971a9e9a96aeffc4f6211cb24872f0",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/e2e-desktop.log",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/e2e-phone.log"
    ],
    "review": {
      "desktop/stats": {
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/shots/stats-workflows--stats-workflows-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "One card joins chart and table.",
        "visual_verdict": "pass",
        "visual": "Model colors match the legend and the table fits."
      },
      "desktop/expanded": {
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/shots/stats-workflows--stats-workflows-drilldown.png",
        "simplicity_verdict": "pass",
        "simplicity": "Other metrics and tasks open under the step.",
        "visual_verdict": "pass",
        "visual": "Tooltip names the model; empty cards use words."
      },
      "phone/stats": {
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/shots/mobile-stats-workflows--stats-workflows-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Two tiles per row and one value per step.",
        "visual_verdict": "pass",
        "visual": "Bars use the full width without overflow."
      },
      "phone/filters": {
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/shots/mobile-stats-workflows--stats-workflows-phone-filters.png",
        "simplicity_verdict": "pass",
        "simplicity": "Secondary filters sit in one drawer.",
        "visual_verdict": "pass",
        "visual": "Full-width touch targets."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/e2e-desktop.log": "93ab42e4299bdb2df9d9aa0247beac95a6349f9623f5b68eb69b515b0efa49fb",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/e2e-phone.log": "8ccd8fdd51ec80b36e461b208414ceccbda1120bc10c9452760a2a4e4cc3943e",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/shots/stats-workflows--stats-workflows-desktop.png": "b4d7a8ebd58419a0851a9f73bed57e0503b6a78e3a2d899a1032c471e7767675",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/shots/stats-workflows--stats-workflows-drilldown.png": "ed9f3ab4c0e3c4bfa301333db67fb791a7f1b54ab1695f724c58767b6afd6122",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/shots/mobile-stats-workflows--stats-workflows-phone.png": "4944f076257504bfce3b264530c397d6e4eeff82293713267e20794c121a3c7b",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/shots/mobile-stats-workflows--stats-workflows-phone-filters.png": "86f54836ac926394d83d2c80be7a283b0bd40b86d6d58fd18460567780e85275"
    }
  },
  {
    "id": "stats-no-data",
    "attempt": 1,
    "observed": "Cards read No completed tasks yet and No rework, with no Unknown headline.",
    "revision": "53d38ba051 plus uncommitted changes",
    "digest": "bad0be221a44c15890b3afdde998455b3f971a9e9a96aeffc4f6211cb24872f0",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/vitest.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/vitest.log": "6b41cc5adc09cf1f7b61efa58315a9b8d6abfc8bcc70b4ebc5849de805689104"
    }
  }
]
```
