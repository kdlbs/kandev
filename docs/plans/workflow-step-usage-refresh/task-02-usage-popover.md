---
id: "02-usage-popover"
specification_version: 1
title: "Redesign the Usage popover and drawer"
status: done
wave: 2
depends_on:
  - "01-agent-time"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-COSTS-STEP-USAGE-001
  - REQ-COSTS-STEP-USAGE-003
acceptance_criteria:
  - AC-COSTS-STEP-USAGE-001.4
  - AC-COSTS-STEP-USAGE-003.1
  - AC-COSTS-STEP-USAGE-003.2
  - AC-COSTS-STEP-USAGE-003.3
  - AC-COSTS-STEP-USAGE-003.5
  - AC-COSTS-STEP-USAGE-003.6
  - AC-COSTS-STEP-USAGE-003.7
  - AC-COSTS-STEP-USAGE-003.8
  - AC-COSTS-STEP-USAGE-003.9
system_design:
  - ../../specs/costs/system-design/workflow-step-usage.md
---

# Task 02: Redesign the Usage popover and drawer

## Summary

Replace the title, full-width tabs, totals and metric selector with one header row, four metric tiles and a colored split by step. Give Conversation a token mix and a chart of recent turns.

## In scope

- Shared metric tiles, split bar and color list.
- Compact header with tabs, activity and Close.
- Workflow and Conversation tabs, with every state in UI-03.
- Ticking agent time only while `activity` is `running`.
- Phone drawer, keyboard use, text equivalents and all locales.

## Out of scope

- The full breakdown and Stats.
- Changes to how conversation usage is recorded.

## Acceptance

- The header takes one row, and agent time stands still while the task waits.
- A task without cost opens on agent time. Every part of a bar shows its name, value and share on hover, focus and tap.
- Last turn details, coverage, price source and subscription notes stay reachable.

## ASCII UI preview

From the [full preview](plan.md#ascii-ui-preview). Covers AC-COSTS-STEP-USAGE-001.4, AC-COSTS-STEP-USAGE-003.1, AC-COSTS-STEP-USAGE-003.2, AC-COSTS-STEP-USAGE-003.3, AC-COSTS-STEP-USAGE-003.5, AC-COSTS-STEP-USAGE-003.6, AC-COSTS-STEP-USAGE-003.7, AC-COSTS-STEP-USAGE-003.8, AC-COSTS-STEP-USAGE-003.9.

```text
UI-01: Usage popover, Workflow (desktop)
+------------------------------------------------+
| Conversation  WORKFLOW          (o) Running [x]|
|               ========                         |
| [EST. COST] [Agent time] [Tokens]  [Turns]     |  tiles choose the metric
| [$8.42    ] [1h 30m    ] [13.2M ]  [63   ]     |
| Cost by step               Feature2, 3 sessions|
| [aaaaa|bbbbbbbbbbbb|c|dddddddddd|e]            |  one color per step
| # Analysis                       22%   $1.82 > |
| # Implement  (2 visits)          41%   $3.42 v |
|   | Visit 1  31m agent time            $2.31   |
|   | Visit 2  16m, returned             $1.11   |
| # Draft PR                        2%   $0.18 > |
| # Review & QA  (2 visits)        34%   $2.84 > |
| # Delivery  (o) Now               2%   $0.16 > |
| List-price estimates         Full breakdown -> |
+------------------------------------------------+
```

```text
UI-02: Usage popover, Conversation (desktop)
+------------------------------------------------+
| CONVERSATION  Workflow          (o) Running [x]|
| [Est. cost $3.42] [Tokens 8.40M] [From cache 87%]
| Token mix                         This session |
| [cached input............|input|write|output]  |
| # Cached input 7.10M     # Input        620K   |
| # Cache write  410K      # Output       270K   |
| Tokens per turn                  Last 12 turns |
|       _ #       _                              |
|  _ _ _# # # _ _ # _ _ @                        |
| @ Last turn              412K tokens    $0.21  |
| List-price estimates       Last turn details v |
+------------------------------------------------+
```

```text
UI-03: States
Running:   (o) Running           agent time counts up
Waiting:   || Waiting for you    agent time stands still, step reads "Now, paused"
No cost:   opens on agent time; tiles keep $0.00 and 0
No work:   # Review  Now, paused            No agent work yet
Empty:     No agent work yet. Cost and time appear here after the first turn.
Failed:    last values stay, with [Retry]
```

```text
UI-04: Usage drawer (phone)
+------------------------------+
|             ----             |
| Conversation  WORKFLOW (o) [x]|  44px targets
| [COST ][Time ][Tokens][Turns]|
| Cost by step      3 sessions |
| [aaaa|bbbbbbbbb|c|ddddddd|e] |
| # Implement (2)   41% $3.42 >|  drawer body scrolls
| # Delivery  Now    2% $0.16 >|
| Estimates    Full breakdown->|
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
  "scenarios": [
    {
      "id": "popover-desktop",
      "ac": [
        "AC-COSTS-STEP-USAGE-003.1",
        "AC-COSTS-STEP-USAGE-003.2",
        "AC-COSTS-STEP-USAGE-003.3",
        "AC-COSTS-STEP-USAGE-003.8"
      ],
      "setup": "seeded task with a returned step",
      "action": "open Workflow, choose each tile, point at each part of the bar, then expand Implement by keyboard",
      "expected": "bar, rows and shares follow the tile, each part names itself in a tooltip, each step keeps its color and visits show agent time",
      "check": "workflow-usage.spec.ts in chromium",
      "surfaces": [
        "desktop/workflow",
        "desktop/expanded"
      ],
      "owner": "02-usage-popover"
    },
    {
      "id": "popover-waiting",
      "ac": [
        "AC-COSTS-STEP-USAGE-001.4",
        "AC-COSTS-STEP-USAGE-003.5",
        "AC-COSTS-STEP-USAGE-003.6"
      ],
      "setup": "one finished turn without cost, now in Review with an idle agent",
      "action": "open Workflow, record agent time and read it again after five seconds",
      "expected": "it opens on agent time, reads Waiting for you, the value is unchanged and Review reads No agent work yet",
      "check": "workflow-usage.spec.ts in chromium",
      "surfaces": [
        "desktop/waiting"
      ],
      "owner": "02-usage-popover"
    },
    {
      "id": "popover-ticking",
      "ac": [
        "AC-COSTS-STEP-USAGE-003.5"
      ],
      "setup": "running and waiting snapshots with fake timers",
      "action": "advance ten seconds, then deliver a late older response",
      "expected": "agent time grows by ten seconds only when running and the late response is ignored",
      "check": "use-workflow-usage.test.ts",
      "surfaces": [],
      "owner": "02-usage-popover"
    },
    {
      "id": "conversation-tab",
      "ac": [
        "AC-COSTS-STEP-USAGE-003.9"
      ],
      "setup": "a session with 15 turns, then one without recorded tokens",
      "action": "open Conversation and open Last turn details",
      "expected": "the mix sums to the total, the chart shows 12 turns, details remain and missing values do not read as zero",
      "check": "conversation-usage-display.test.tsx and conversation-usage.spec.ts in chromium",
      "surfaces": [
        "desktop/conversation"
      ],
      "owner": "02-usage-popover"
    },
    {
      "id": "drawer-phone",
      "ac": [
        "AC-COSTS-STEP-USAGE-003.7",
        "AC-COSTS-STEP-USAGE-003.9"
      ],
      "setup": "the seeded task at a phone viewport",
      "action": "open Usage and use both tabs",
      "expected": "same facts, targets of at least 44px and no sideways scroll",
      "check": "mobile-workflow-usage.spec.ts and mobile-conversation-usage.spec.ts in mobile-chrome",
      "surfaces": [
        "phone/workflow",
        "phone/conversation"
      ],
      "owner": "02-usage-popover"
    }
  ]
}
```

## Verification

Each scenario above names its setup, action, effect and check.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm vitest run components/task/chat/conversation-usage-display.test.tsx components/task/usage hooks/domains/session/use-workflow-usage.test.ts lib/utils/workflow-usage.test.ts)
(cd apps/web && pnpm e2e:run tests/chat/workflow-usage.spec.ts tests/chat/conversation-usage.spec.ts --project=chromium)
(cd apps/web && pnpm e2e:run tests/chat/mobile-workflow-usage.spec.ts tests/chat/mobile-conversation-usage.spec.ts --project=mobile-chrome)
(cd apps/web && pnpm run i18n:check)
```

## Files likely touched

The scenario inputs above are the full list.

## Dependencies

Task 01.

## Risks

- The header is tight with long translations. Check the pseudo locale at 360px.
- A path can put two similar colors side by side. Names and gaps must carry the difference.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/costs/requirements/workflow-step-usage.md)
- [System design](../../specs/costs/system-design/workflow-step-usage.md)

## Results

```json
[
  {
    "id": "popover-desktop",
    "attempt": 1,
    "observed": "Bar, rows and shares followed each tile, and each part named itself on hover.",
    "revision": "53d38ba051 plus uncommitted changes",
    "digest": "a399f93d7a9ce9861d6592ec03875687dded7eaa56188946222e55e1a2f334d9",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/e2e-desktop.log"
    ],
    "review": {
      "desktop/workflow": {
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/shots/workflow-usage--workflow-usage-hover.png",
        "simplicity_verdict": "pass",
        "simplicity": "One header row, then tiles that choose the metric.",
        "visual_verdict": "pass",
        "visual": "Tooltip names the step, and the other part dims."
      },
      "desktop/expanded": {
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/shots/workflow-usage--workflow-usage-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Visits open under their step.",
        "visual_verdict": "pass",
        "visual": "Details stay in groups inside the scrolling popover."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/e2e-desktop.log": "93ab42e4299bdb2df9d9aa0247beac95a6349f9623f5b68eb69b515b0efa49fb",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/shots/workflow-usage--workflow-usage-hover.png": "f9ec2032d4820c0f7fb4a65ac5bf90051903f6cb363ee86b1b80b4211d476022",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/shots/workflow-usage--workflow-usage-expanded.png": "9162fad37c1471a17740eaf3cf2ddb9e6b417038735f443f8c95e98673e3dccc"
    }
  },
  {
    "id": "popover-waiting",
    "attempt": 1,
    "observed": "Opened on agent time, read Waiting for you, and the value stood still after ten seconds.",
    "revision": "53d38ba051 plus uncommitted changes",
    "digest": "a399f93d7a9ce9861d6592ec03875687dded7eaa56188946222e55e1a2f334d9",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/e2e-desktop.log"
    ],
    "review": {
      "desktop/waiting": {
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/shots/workflow-usage--workflow-usage-waiting.png",
        "simplicity_verdict": "pass",
        "simplicity": "Agent time is chosen when there is no cost.",
        "visual_verdict": "pass",
        "visual": "Waiting and Now, paused share one color and wording."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/e2e-desktop.log": "93ab42e4299bdb2df9d9aa0247beac95a6349f9623f5b68eb69b515b0efa49fb",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/shots/workflow-usage--workflow-usage-waiting.png": "0b46080cd7185d12f4ce17a06f0810a57bd4e653651ef7be90f66cb84c742e7a"
    }
  },
  {
    "id": "popover-ticking",
    "attempt": 1,
    "observed": "Agent time grew only while running and a late response was ignored.",
    "revision": "53d38ba051 plus uncommitted changes",
    "digest": "a399f93d7a9ce9861d6592ec03875687dded7eaa56188946222e55e1a2f334d9",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/vitest.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/vitest.log": "6b41cc5adc09cf1f7b61efa58315a9b8d6abfc8bcc70b4ebc5849de805689104"
    }
  },
  {
    "id": "conversation-tab",
    "attempt": 1,
    "revision": "53d38ba051 plus uncommitted changes",
    "digest": "not recorded",
    "verdict": "fail",
    "observed": "Escape was pressed while a chart tooltip was closing, so it closed the tooltip and the popover stayed open.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/e2e-desktop-first-attempt.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/e2e-desktop-first-attempt.log": "2a2ca88709a1b46312386fe69fa9512374d5bb2b8e96531980e724878d63b0bf"
    }
  },
  {
    "id": "conversation-tab",
    "attempt": 2,
    "observed": "Mix summed to the total, 12 turns were shown, details remained and missing values read Not available.",
    "revision": "53d38ba051 plus uncommitted changes",
    "digest": "a399f93d7a9ce9861d6592ec03875687dded7eaa56188946222e55e1a2f334d9",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/vitest.log",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/e2e-desktop.log"
    ],
    "review": {
      "desktop/conversation": {
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/shots/conversation-usage--conversation-usage-chart.png",
        "simplicity_verdict": "pass",
        "simplicity": "Totals, mix and turns answer the main questions before details.",
        "visual_verdict": "pass",
        "visual": "Last turn is the only strong column."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/vitest.log": "6b41cc5adc09cf1f7b61efa58315a9b8d6abfc8bcc70b4ebc5849de805689104",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/e2e-desktop.log": "93ab42e4299bdb2df9d9aa0247beac95a6349f9623f5b68eb69b515b0efa49fb",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/shots/conversation-usage--conversation-usage-chart.png": "a0031a2fdf9c9eab321545028a1c35f593f8def9d06185bd75a29085d10c5276"
    },
    "resolution": "The test waits until the tooltip is gone. It passed five repeats and the full rerun."
  },
  {
    "id": "drawer-phone",
    "attempt": 1,
    "observed": "Both tabs showed the same facts with 44px targets and no sideways scroll.",
    "revision": "53d38ba051 plus uncommitted changes",
    "digest": "a399f93d7a9ce9861d6592ec03875687dded7eaa56188946222e55e1a2f334d9",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/e2e-phone.log"
    ],
    "review": {
      "phone/workflow": {
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/shots/mobile-workflow-usage--workflow-usage-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same order as the popover.",
        "visual_verdict": "pass",
        "visual": "Tap shows the same tooltip; rows are easy to hit."
      },
      "phone/conversation": {
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/shots/mobile-conversation-usage--mobile-conversation-usage.png",
        "simplicity_verdict": "pass",
        "simplicity": "Details stay behind one control.",
        "visual_verdict": "pass",
        "visual": "Mix and columns use the full width."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/e2e-phone.log": "8ccd8fdd51ec80b36e461b208414ceccbda1120bc10c9452760a2a4e4cc3943e",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/shots/mobile-workflow-usage--workflow-usage-phone.png": "4fc704934d37f21bbf26043a421756ae2b3d003d0b7b13ca8deda9fa6468209b",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/shots/mobile-conversation-usage--mobile-conversation-usage.png": "4fb5b3a9c98ba0501a65e5c9911f5a483a208380216daa103833826e09abc047"
    }
  }
]
```
