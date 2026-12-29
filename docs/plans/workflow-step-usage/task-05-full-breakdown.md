---
id: "05-full-breakdown"
specification_version: 1
title: "Add the full breakdown panel"
status: done
wave: 4
depends_on:
  - "04-usage-tab"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-COSTS-STEP-USAGE-003
acceptance_criteria:
  - AC-COSTS-STEP-USAGE-003.3
  - AC-COSTS-STEP-USAGE-003.4
  - AC-COSTS-STEP-USAGE-003.5
  - AC-COSTS-STEP-USAGE-003.7
  - AC-COSTS-STEP-USAGE-003.8
system_design:
  - ../../specs/costs/system-design/workflow-step-usage.md
---

# Task 05: Add the full breakdown panel

## Summary

Open a wide task panel with a visit timeline, every metric and visit details. Phones get a full-height view of the same data.

## In scope

- `workflow-usage` dock panel and phone surface.
- Timeline, step table, visit details, token categories, child cost and waiting reasons.
- Load earlier visits, with the hidden count.
- Whole task, all time label in the header.
- Task links that open the panel. Links carry no Stats filters.

## Out of scope

- Workspace statistics.

## Acceptance

- The button and `?panel=workflow-usage` both open one panel.
- Totals match the popover.
- Timeline segments have text equivalents and correct positions.

## ASCII UI preview

From the [full preview](plan.md#ascii-ui-preview). Covers AC-COSTS-STEP-USAGE-003.3, AC-COSTS-STEP-USAGE-003.4, AC-COSTS-STEP-USAGE-003.5, AC-COSTS-STEP-USAGE-003.7, AC-COSTS-STEP-USAGE-003.8.

```text
UI-03: Full breakdown (desktop dock panel)
+--------------------------------------------------------------------+
| Chat | Changes | WORKFLOW USAGE x                                  |
| Feature2 - Whole task, all time                                    |
|                          Elapsed  Active  Turns  Tokens  Est. cost |
| Visit timeline                             # Active  / Waiting     |
| Analysis     ####/###                                              |
| Implement            #####/####/##              ###/##             |
| Review & QA                        ##/////#////#      #////#       |
|              09:02      09:40      10:19      10:57      11:36     |
| Step          Elapsed Active Waiting Turns Tokens Est. cost Share  |
| v Implement   56m     47m    9m      32    8.40M  $3.42     40.6%  |
|     Visit 1   38m     33m    5m      21    5.90M  $2.46     29.2%  |
|       agent, model, token categories, child cost, waiting reasons  |
|     Visit 2 Return ...                                             |
| 40 earlier visits not shown  [Load earlier visits]                 |
| Unattributed (only when present)                                   |
| Task total    2h 34m  1h 30m 1h 04m  63    13.2M  $8.42     100%   |
+--------------------------------------------------------------------+
```

```text
UI-04: Full breakdown (phone, full height)
+------------------------------+
| <- Workflow usage            |
| Whole task, all time         |
| Elapsed Active Turns Tok Cost|
| [ Steps ] [ TIMELINE ]       |
| Delivery [Now]         $0.16 |
| #/#/                         |
| 11:28-now, 4m active, 4m wait|
| Review & QA  Return    $0.89 |
| #////#                       |
+------------------------------+
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/usage/workflow-usage-panel.tsx",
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
    "apps/web/components/task/usage/workflow-usage-visit.tsx",
    "apps/web/components/task/usage/workflow-usage-visit-time.ts",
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
    "apps/web/lib/state/layout-manager/renderable-components.ts"
  ],
  "scenarios": [
    {
      "id": "panel-desktop",
      "ac": [
        "AC-COSTS-STEP-USAGE-003.3",
        "AC-COSTS-STEP-USAGE-003.4",
        "AC-COSTS-STEP-USAGE-003.5",
        "AC-COSTS-STEP-USAGE-003.8"
      ],
      "owner": "05-full-breakdown",
      "setup": "seeded two-visit task with child usage and a pause, plus a response with 40 hidden visits",
      "action": "open the panel from the popover and from a link, then load earlier visits",
      "expected": "one panel reads Whole task, all time, with matching totals, the waiting reason and the older visits",
      "check": "workflow-usage-panel.spec.ts in chromium",
      "surfaces": [
        "desktop/panel",
        "desktop/visit-details"
      ]
    },
    {
      "id": "panel-phone",
      "ac": [
        "AC-COSTS-STEP-USAGE-003.3",
        "AC-COSTS-STEP-USAGE-003.4",
        "AC-COSTS-STEP-USAGE-003.7"
      ],
      "owner": "05-full-breakdown",
      "setup": "the same task on Pixel 5",
      "action": "open the breakdown, switch to Timeline and go back",
      "expected": "all metrics and Load earlier visits are reachable, and Back returns to the task",
      "check": "mobile-workflow-usage-panel.spec.ts in mobile-chrome",
      "surfaces": [
        "phone/steps",
        "phone/timeline"
      ]
    }
  ]
}
```

## Verification

Each scenario above names its setup, action, effect and check.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm vitest run components/task/usage/workflow-usage-timeline.test.tsx)
(cd apps/web && pnpm e2e:run tests/chat/workflow-usage-panel.spec.ts --project=chromium)
(cd apps/web && pnpm e2e:run tests/chat/mobile-workflow-usage-panel.spec.ts --project=mobile-chrome)
```

## Files likely touched

- `apps/web/components/task/usage/workflow-usage-panel.tsx`
- `apps/web/components/task/usage/workflow-usage-timeline.tsx`
- `apps/web/components/task/usage/workflow-usage-timeline.test.tsx`
- `apps/web/components/task/usage/workflow-usage-table.tsx`
- `apps/web/components/task/usage/mobile-workflow-usage.tsx`
- `apps/web/components/task/DockviewLayout.tsx`
- `apps/web/lib/state/dockview-panel-actions.ts`
- `apps/web/lib/state/slices/ui/types.ts`
- `apps/web/lib/links.ts`
- `apps/web/src/locales/en/task.json`
- `apps/web/e2e/tests/chat/workflow-usage-panel.spec.ts`
- `apps/web/e2e/tests/chat/mobile-workflow-usage-panel.spec.ts`

## Dependencies

Task 04.

## Risks

- Saved layouts must tolerate the new panel ID after a downgrade.

## Parallelism

`parallel-safe with 06`

## Inputs

- [Requirements](../../specs/costs/requirements/workflow-step-usage.md)
- [System design](../../specs/costs/system-design/workflow-step-usage.md)

## Results

```json
[
  {
    "id": "panel-desktop",
    "attempt": 1,
    "observed": "Panel opened from the popover and a link, with timeline, details and older visits.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "052a0ac7887c037fc1ac3ca10cb50aecdf41bf94f488a577e7bc45c42ca35b1d",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/e2e-chromium.log"
    ],
    "review": {
      "desktop/panel": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/workflow-usage-panel--workflow-usage-panel.png",
        "simplicity": "Totals, timeline and table in one scroll area.",
        "visual": "Columns align; active and waiting differ by fill and pattern."
      },
      "desktop/visit-details": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/workflow-usage-panel--workflow-usage-panel.png",
        "simplicity": "Details list under the visit row.",
        "visual": "Labels and values align."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/e2e-chromium.log": "5a310cc7aa7d45e45d22ef441be12ea2f976e06595134b8fbbbd014a45f2b20c",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/workflow-usage-panel--workflow-usage-panel.png": "4ffbd02ef3fc1632018734d30185a00e20d95dbd05bbc3755284ac841cef04cc"
    }
  },
  {
    "id": "panel-phone",
    "attempt": 1,
    "observed": "Full-height view showed Steps and Timeline with a Back button.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "052a0ac7887c037fc1ac3ca10cb50aecdf41bf94f488a577e7bc45c42ca35b1d",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/e2e-mobile.log"
    ],
    "review": {
      "phone/steps": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/mobile-zz-capture--capture-phone-steps.png",
        "simplicity": "Steps tab reuses the drawer layout.",
        "visual": "Full height, readable, no overflow."
      },
      "phone/timeline": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/mobile-workflow-usage-panel--workflow-usage-phone-panel.png",
        "simplicity": "Newest visit first, bar plus text.",
        "visual": "Bars and text are readable."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/e2e-mobile.log": "68c2466e6314f24e555887f9de355896e5cdaa469d252801d59ccb3766d840ae",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/mobile-zz-capture--capture-phone-steps.png": "d0820e500f9e56397b60e4583c0e14947a1125d11e5decd0af0d844c4b82817e",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/mobile-workflow-usage-panel--workflow-usage-phone-panel.png": "58399637133c30f5e5636ccd15c0a8a770838ce58a84fd4cb5a8460b09aa8f97"
    }
  }
]
```
