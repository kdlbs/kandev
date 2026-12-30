---
id: "03-full-breakdown"
specification_version: 1
title: "Redesign the full breakdown"
status: done
wave: 3
depends_on:
  - "02-usage-popover"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-COSTS-STEP-USAGE-003
acceptance_criteria:
  - AC-COSTS-STEP-USAGE-003.3
  - AC-COSTS-STEP-USAGE-003.4
  - AC-COSTS-STEP-USAGE-003.7
  - AC-COSTS-STEP-USAGE-003.8
system_design:
  - ../../specs/costs/system-design/workflow-step-usage.md
---

# Task 03: Redesign the full breakdown

## Summary

Use the same tiles, split and step colors in the panel. Replace the clock timeline with the path of the task by agent time, and lay visit details out in groups.

## In scope

- Panel header, tiles, split, path and table without elapsed or waiting.
- Visit details in three groups.
- One phone page in place of the Steps and Timeline tabs.

## Out of scope

- The popover and Stats.

## Acceptance

- The path shows visits in order sized by agent time, with a text equivalent and date for each. Its bar has the same height, gaps and corners as the split above it.
- Loading earlier visits extends the path and the table.
- Phone shows the same facts on one page.

## ASCII UI preview

From the [full preview](plan.md#ascii-ui-preview). Covers AC-COSTS-STEP-USAGE-003.3, AC-COSTS-STEP-USAGE-003.4, AC-COSTS-STEP-USAGE-003.7, AC-COSTS-STEP-USAGE-003.8.

```text
UI-05: Full breakdown (desktop panel)
+--------------------------------------------------------------+
| Feature2  Whole task, 3 sessions                 (o) Running |
| [EST. COST $8.42] [Agent time 1h 30m] [Tokens 13.2M] [Turns 63]
| Cost by step                                                 |
| [aaaaaaa|bbbbbbbbbbbbbbbbb|c|dddddddddddddd|e]               |
| Path of the task                           Agent time only   |
| [aaaaaa|bbbbbbbbbbb|c|dddd|bbbbbb|dd|e]                      |
| Step                  Agent time Turns Tokens Est. cost Share|
| v # Implement (2)     47m        32    8.40M  $3.42     41%  |
|     v Visit 1 7:59 PM 31m        21    5.40M  $2.31     27%  |
|       | agent, model | token categories | own, child, source ||
|     > Visit 2 8:52 PM, returned  11    3.00M  $1.11     13%  |
| 40 earlier visits not shown  [Load earlier visits]           |
+--------------------------------------------------------------+
```

```text
UI-06: Full breakdown (phone, one page, no tabs)
+------------------------------+
| <- Feature2  Whole task  (o) |
| [COST ][Time ][Tokens][Turns]|
| Cost by step                 |
| [aaaa|bbbbbbbbb|c|ddddddd|e] |
| Path of the task             |
| [aaa|bbbbbb|c|dd|bbb|d|e]    |
| # Implement (2)   41% $3.42 v|
|   Visit 1  31m        $2.31 >|
+------------------------------+
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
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
    "apps/web/components/task/usage/workflow-usage-panel.tsx",
    "apps/web/components/task/usage/workflow-usage-table.tsx",
    "apps/web/components/task/usage/mobile-workflow-usage.tsx",
    "apps/web/e2e/tests/chat/workflow-usage-panel.spec.ts",
    "apps/web/e2e/tests/chat/mobile-workflow-usage-panel.spec.ts",
    "apps/web/components/task/usage/workflow-usage-visit.tsx",
    "apps/web/components/task/usage/workflow-usage-steps.tsx",
    "apps/web/components/task/usage/workflow-usage-summary.tsx",
    "apps/web/e2e/tests/chat/workflow-usage-helpers.ts",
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
    "apps/web/components/task/usage/workflow-usage-timeline.tsx",
    "apps/web/components/task/usage/workflow-usage-timeline.test.tsx",
    "apps/web/components/task/usage/workflow-usage-visit-time.ts"
  ],
  "scenarios": [
    {
      "id": "breakdown-desktop",
      "ac": [
        "AC-COSTS-STEP-USAGE-003.3",
        "AC-COSTS-STEP-USAGE-003.4",
        "AC-COSTS-STEP-USAGE-003.8"
      ],
      "setup": "seeded task with returns, child usage and hidden visits",
      "action": "open the panel from the popover, open a visit and load earlier visits",
      "expected": "both bars have the same height, the path keeps visit order without waiting space, details show child cost and tokens, and older visits appear",
      "check": "workflow-usage-panel.spec.ts in chromium",
      "surfaces": [
        "desktop/panel",
        "desktop/visit-open"
      ],
      "owner": "03-full-breakdown"
    },
    {
      "id": "breakdown-phone",
      "ac": [
        "AC-COSTS-STEP-USAGE-003.4",
        "AC-COSTS-STEP-USAGE-003.7"
      ],
      "setup": "the same task at a phone viewport",
      "action": "open the breakdown and expand a visit",
      "expected": "one page shows tiles, split, path and steps without sideways scroll",
      "check": "mobile-workflow-usage-panel.spec.ts in mobile-chrome",
      "surfaces": [
        "phone/panel"
      ],
      "owner": "03-full-breakdown"
    }
  ]
}
```

## Verification

Each scenario above names its setup, action, effect and check.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm vitest run components/task/usage)
(cd apps/web && pnpm e2e:run tests/chat/workflow-usage-panel.spec.ts --project=chromium)
(cd apps/web && pnpm e2e:run tests/chat/mobile-workflow-usage-panel.spec.ts --project=mobile-chrome)
(cd apps/web && pnpm run i18n:check)
```

## Files likely touched

The scenario inputs above are the full list.

## Dependencies

Task 02.

## Risks

- Many short visits can become too thin to point at. Keep a minimum width and the table as the full list.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/costs/requirements/workflow-step-usage.md)
- [System design](../../specs/costs/system-design/workflow-step-usage.md)

## Results

```json
[
  {
    "id": "breakdown-desktop",
    "attempt": 1,
    "observed": "Both bars had equal height, visits kept their order, and child usage and earlier visits appeared.",
    "revision": "53d38ba051 plus uncommitted changes",
    "digest": "65b9b795cc75ef27a184ef533491abf52e7df8c292c57495a37cd85867d13802",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/e2e-desktop.log"
    ],
    "review": {
      "desktop/panel": {
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/shots/workflow-usage-panel--workflow-usage-path-hover.png",
        "simplicity_verdict": "pass",
        "simplicity": "Split, path and table read from top to bottom.",
        "visual_verdict": "pass",
        "visual": "Equal bars; tooltip gives visit, time and date."
      },
      "desktop/visit-open": {
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/shots/workflow-usage-panel--workflow-usage-panel.png",
        "simplicity_verdict": "pass",
        "simplicity": "Details open in place under the visit.",
        "visual_verdict": "pass",
        "visual": "Three groups align in two columns."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/e2e-desktop.log": "93ab42e4299bdb2df9d9aa0247beac95a6349f9623f5b68eb69b515b0efa49fb",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/shots/workflow-usage-panel--workflow-usage-path-hover.png": "c13bd4b108186db031d90369fea59fc10ce52a3fac7e9e1c71c8717180e54dfb",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/shots/workflow-usage-panel--workflow-usage-panel.png": "ef6f1d93bc9dbb9e273b8cfa971e4903d03615944df48ea4b1fa7910beaf06fe"
    }
  },
  {
    "id": "breakdown-phone",
    "attempt": 1,
    "observed": "One page showed tiles, split, path and steps without sideways scroll.",
    "revision": "53d38ba051 plus uncommitted changes",
    "digest": "65b9b795cc75ef27a184ef533491abf52e7df8c292c57495a37cd85867d13802",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/e2e-phone.log"
    ],
    "review": {
      "phone/panel": {
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/shots/mobile-workflow-usage-panel--workflow-usage-phone-panel.png",
        "simplicity_verdict": "pass",
        "simplicity": "One page without tabs.",
        "visual_verdict": "pass",
        "visual": "Both bars match in height and rows stay readable."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/e2e-phone.log": "8ccd8fdd51ec80b36e461b208414ceccbda1120bc10c9452760a2a4e4cc3943e",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/shots/mobile-workflow-usage-panel--workflow-usage-phone-panel.png": "f4188d01492d52ffc45dd276d5ceb22442f09ff90ad18e8fd6db7622728020d0"
    }
  }
]
```
