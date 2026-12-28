---
id: "04-usage-tab"
specification_version: 1
title: "Add the Workflow tab to Usage"
status: done
wave: 3
depends_on:
  - "03-task-report"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-COSTS-STEP-USAGE-003
acceptance_criteria:
  - AC-COSTS-STEP-USAGE-003.1
  - AC-COSTS-STEP-USAGE-003.2
  - AC-COSTS-STEP-USAGE-003.3
  - AC-COSTS-STEP-USAGE-003.5
  - AC-COSTS-STEP-USAGE-003.6
  - AC-COSTS-STEP-USAGE-003.7
  - AC-COSTS-STEP-USAGE-003.8
system_design:
  - ../../specs/costs/system-design/workflow-step-usage.md
---

# Task 04: Add the Workflow tab to Usage

## Summary

Add the compact Workflow view to the existing popover and phone drawer. It covers the whole task and updates live.

## In scope

- Conversation and Workflow tabs, metric selector, step rows and visit expansion.
- Task-keyed hook with coalesced refresh, reconnect refresh, stale-response guard and local elapsed time.
- Load earlier visits.
- Empty, partial, unknown, loading and failed states.
- Copy in every supported locale.

## Out of scope

- The wide panel and its timeline.
- Changes to Conversation content.

## Acceptance

- Conversation stays the default and keeps its current content.
- Switching sessions leaves Workflow data unchanged.
- Keyboard and touch reach every step and visit, including older pages.
- A stale or failed response never replaces newer values.

## ASCII UI preview

From the [full preview](plan.md#ascii-ui-preview). Covers AC-COSTS-STEP-USAGE-003.1, AC-COSTS-STEP-USAGE-003.2, AC-COSTS-STEP-USAGE-003.3, AC-COSTS-STEP-USAGE-003.5, AC-COSTS-STEP-USAGE-003.6, AC-COSTS-STEP-USAGE-003.7, AC-COSTS-STEP-USAGE-003.8.

```text
UI-01: Usage > Workflow (desktop popover, task running)
+--------------------------------------------+
| Usage                                  [x] |
| [ Conversation ]  [ WORKFLOW ]             |
| Feature2              Whole task, 3 sess.  |
| Elapsed  Active  Turns  Tokens  Est. cost  |
| 2h 34m   1h 30m  63     13.2M   $8.42      |
| [ COST ] [ Tokens ] [ Turns ] [ Time ]     |
| > Analysis                          $1.82  |
|   ##########                          22%  |
| v Implement  (2 visits)             $3.42  |
|   ###################                 41%  |
|   | Visit 1  09:26-10:04            $2.46  |
|   | 33m active, 5m waiting, 21 turns       |
|   | Visit 2  Return                 $0.96  |
| > Review & QA  (2 visits)           $2.84  |
| > Delivery  [Now]                   $0.16  |
| i Costs are list-price estimates           |
| [         View full breakdown            ] |
+--------------------------------------------+
```

```text
UI-02: Phone drawer (same data, one metric per row)
+------------------------------+
| Usage                    [x] |
| [Conversation][ WORKFLOW ]   |
| Elapsed Active Turns Tok Cost|
| [COST][Tokens][Turns][Time]  |  44px targets
| > Implement (2 visits) $3.42 |  drawer body scrolls
|   ##############         41% |
| [   View full breakdown    ] |
+------------------------------+
```

```text
UI-07: States
Empty:    "No workflow usage yet"  This task has been in Analysis for 3m.
Partial:  Implement    $2.46+   11 of 32 turns have no price
Unknown:  Review & QA  Unknown  No price for this model
No turns: Manual check $0.00    25m waiting, no turns
Failed:   last values stay visible, with [Retry]
Legacy:   Implement    Elapsed unknown  Closing time was not recorded
Long:     40 earlier visits not shown  [Load earlier visits]
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/conversation-usage-display.tsx",
    "apps/web/components/task/chat/conversation-usage-display.test.tsx",
    "apps/web/components/task/mobile/phone-task-navigation.tsx",
    "apps/web/components/task/usage/workflow-usage-summary.tsx",
    "apps/web/components/task/usage/workflow-usage-steps.tsx",
    "apps/web/hooks/domains/session/use-workflow-usage.ts",
    "apps/web/hooks/domains/session/use-workflow-usage.test.ts",
    "apps/web/lib/api/domains/workflow-usage-api.ts",
    "apps/web/lib/types/workflow-usage.ts",
    "apps/web/lib/utils/workflow-usage.ts",
    "apps/web/lib/utils/workflow-usage.test.ts",
    "apps/web/lib/ws/handlers/prompt-usage.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/e2e/tests/chat/workflow-usage.spec.ts",
    "apps/web/e2e/tests/chat/mobile-workflow-usage.spec.ts",
    "apps/web/components/task/usage/workflow-usage-visit.tsx",
    "apps/web/components/task/usage/workflow-usage-visit-time.ts",
    "apps/web/components/task/usage/usage-tabs.tsx",
    "apps/web/components/task/usage/workflow-usage-bar.tsx",
    "apps/web/lib/types/backend.ts",
    "apps/web/components/task/mobile/session-mobile-top-bar.test.tsx",
    "apps/web/e2e/tests/chat/mobile-conversation-usage.spec.ts",
    "apps/web/e2e/tests/chat/workflow-usage-helpers.ts",
    "apps/web/hooks/domains/kanban/plan-implementation-draft.test-helpers.tsx",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/src/locales/fr/_verbatim.json",
    "apps/web/src/locales/pt-pt/_verbatim.json",
    "apps/web/components/task/usage/workflow-usage-unresolved.test.tsx"
  ],
  "scenarios": [
    {
      "id": "tab-desktop",
      "ac": [
        "AC-COSTS-STEP-USAGE-003.1",
        "AC-COSTS-STEP-USAGE-003.2",
        "AC-COSTS-STEP-USAGE-003.3",
        "AC-COSTS-STEP-USAGE-003.5",
        "AC-COSTS-STEP-USAGE-003.8"
      ],
      "owner": "04-usage-tab",
      "setup": "seeded two-visit task with two sessions and usage in the running step",
      "action": "open Workflow by keyboard, expand Implement, switch session, then move the task to Review",
      "expected": "both visits show, data survives the switch and Now moves to Review without a reload",
      "check": "workflow-usage.spec.ts in chromium",
      "surfaces": [
        "desktop/popover",
        "desktop/expanded",
        "desktop/partial"
      ]
    },
    {
      "id": "tab-phone",
      "ac": [
        "AC-COSTS-STEP-USAGE-003.3",
        "AC-COSTS-STEP-USAGE-003.6",
        "AC-COSTS-STEP-USAGE-003.7"
      ],
      "owner": "04-usage-tab",
      "setup": "the same task on Pixel 5",
      "action": "open Usage from the task menu and expand a step",
      "expected": "drawer scrolls internally, targets are at least 44px and the page has no sideways scroll",
      "check": "mobile-workflow-usage.spec.ts in mobile-chrome",
      "surfaces": [
        "phone/drawer",
        "phone/expanded"
      ]
    },
    {
      "id": "tab-stale",
      "ac": [
        "AC-COSTS-STEP-USAGE-003.5"
      ],
      "owner": "04-usage-tab",
      "setup": "a refresh whose response is held back",
      "action": "start a newer refresh, resolve it, then release the older one; repeat across a task change",
      "expected": "the newer values for the current task remain",
      "check": "use-workflow-usage.test.ts",
      "surfaces": []
    },
    {
      "id": "tab-reconnect",
      "ac": [
        "AC-COSTS-STEP-USAGE-003.5"
      ],
      "owner": "04-usage-tab",
      "setup": "an open tab on a running task",
      "action": "drop the socket, start a turn without usage, then reconnect",
      "expected": "the turn count and active state update without a reload",
      "check": "workflow-usage.spec.ts in chromium",
      "surfaces": [
        "desktop/popover"
      ]
    },
    {
      "id": "tab-failed-refresh",
      "ac": [
        "AC-COSTS-STEP-USAGE-003.6"
      ],
      "owner": "04-usage-tab",
      "setup": "loaded values",
      "action": "fail the next refresh, then select Retry",
      "expected": "values stay visible with Retry, then update",
      "check": "workflow-usage.spec.ts in chromium",
      "surfaces": [
        "desktop/failed"
      ]
    },
    {
      "id": "tab-no-turns",
      "ac": [
        "AC-COSTS-STEP-USAGE-003.6"
      ],
      "owner": "04-usage-tab",
      "setup": "one task before its first turn and one that left a step without any turn",
      "action": "open Workflow on each",
      "expected": "the first explains the empty state and the second lists the step with waiting time and no turns",
      "check": "workflow-usage.spec.ts in chromium",
      "surfaces": [
        "desktop/empty",
        "desktop/no-turns"
      ]
    },
    {
      "id": "tab-older-visits",
      "ac": [
        "AC-COSTS-STEP-USAGE-003.3"
      ],
      "owner": "04-usage-tab",
      "setup": "a task response with 40 hidden visits",
      "action": "select Load earlier visits",
      "expected": "the notice states 40, then the visits appear and totals do not change",
      "check": "conversation-usage-display.test.tsx",
      "surfaces": [
        "desktop/expanded"
      ]
    }
  ]
}
```

## Verification

Each scenario above names its setup, action, effect and check.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm vitest run components/task/chat/conversation-usage-display.test.tsx hooks/domains/session/use-workflow-usage.test.ts lib/utils/workflow-usage.test.ts)
(cd apps/web && pnpm e2e:run tests/chat/workflow-usage.spec.ts --project=chromium)
(cd apps/web && pnpm e2e:run tests/chat/mobile-workflow-usage.spec.ts --project=mobile-chrome)
```

## Files likely touched

- `apps/web/components/task/chat/conversation-usage-display.tsx`
- `apps/web/components/task/chat/conversation-usage-display.test.tsx`
- `apps/web/components/task/mobile/phone-task-navigation.tsx`
- `apps/web/components/task/usage/workflow-usage-summary.tsx`
- `apps/web/components/task/usage/workflow-usage-steps.tsx`
- `apps/web/hooks/domains/session/use-workflow-usage.ts`
- `apps/web/hooks/domains/session/use-workflow-usage.test.ts`
- `apps/web/lib/api/domains/workflow-usage-api.ts`
- `apps/web/lib/types/workflow-usage.ts`
- `apps/web/lib/utils/workflow-usage.ts`
- `apps/web/lib/utils/workflow-usage.test.ts`
- `apps/web/lib/ws/handlers/prompt-usage.ts`
- `apps/web/src/locales/en/task.json`
- `apps/web/e2e/tests/chat/workflow-usage.spec.ts`
- `apps/web/e2e/tests/chat/mobile-workflow-usage.spec.ts`

## Dependencies

Task 03.

## Risks

- Conversation tests open the popover directly. Default-tab behavior must stay the same.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/costs/requirements/workflow-step-usage.md)
- [System design](../../specs/costs/system-design/workflow-step-usage.md)

## Results

```json
[
  {
    "id": "tab-desktop",
    "attempt": 1,
    "observed": "Desktop Workflow tab showed both visits, totals and partial cost.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "414b7ac2cc37d44a3b7e015938de87c82b433b34d3eab20881e0e34b32af496a",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/e2e-chromium.log"
    ],
    "review": {
      "desktop/popover": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/workflow-usage--workflow-usage-desktop.png",
        "simplicity": "Tabs, five totals, metric switch and one row per step.",
        "visual": "No clipping; values and bars align."
      },
      "desktop/expanded": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/workflow-usage--workflow-usage-expanded.png",
        "simplicity": "Visit details stay inside the step row.",
        "visual": "Long content scrolls inside the popover."
      },
      "desktop/partial": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/zz-capture--capture-partial.png",
        "simplicity": "Partial cost uses one marker and one note.",
        "visual": "$2.00+ and the unpriced turn note are readable."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/e2e-chromium.log": "5a310cc7aa7d45e45d22ef441be12ea2f976e06595134b8fbbbd014a45f2b20c",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/workflow-usage--workflow-usage-desktop.png": "2681b6dd546624b0abe42493b6b6803dd90cfe4ecf1c887d75613f45b9d53186",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/workflow-usage--workflow-usage-expanded.png": "5322e886901a8b337fd372c4194214d05d0ce45a1e7c3cbc0cb980a5af3c293b",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/zz-capture--capture-partial.png": "d265466893eb83eb5eaf8188daa25d6ed99bf285146ef38a3b4eec6024a9274f"
    }
  },
  {
    "id": "tab-phone",
    "attempt": 1,
    "observed": "Phone drawer showed visits with 44 px targets and no sideways scroll.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "414b7ac2cc37d44a3b7e015938de87c82b433b34d3eab20881e0e34b32af496a",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/e2e-mobile.log"
    ],
    "review": {
      "phone/drawer": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/mobile-workflow-usage--workflow-usage-phone.png",
        "simplicity": "Same data in one column.",
        "visual": "Large targets, no sideways overflow."
      },
      "phone/expanded": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/mobile-workflow-usage--workflow-usage-phone.png",
        "simplicity": "Visits show range and cost only.",
        "visual": "Visit rows are readable and spaced."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/e2e-mobile.log": "68c2466e6314f24e555887f9de355896e5cdaa469d252801d59ccb3766d840ae",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/mobile-workflow-usage--workflow-usage-phone.png": "20110f4bbdd5c191494585c626986098484ff66ce1fcf7bb202d23b2f0af28e0"
    }
  },
  {
    "id": "tab-stale",
    "attempt": 1,
    "observed": "Stale and late responses did not replace the current task view.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "414b7ac2cc37d44a3b7e015938de87c82b433b34d3eab20881e0e34b32af496a",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/vitest.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/vitest.log": "4e5dc1a628f93163b0f54528a5de5d751d738e49f72a3acda642ccc7465b4632"
    }
  },
  {
    "id": "tab-reconnect",
    "attempt": 1,
    "observed": "Totals refreshed after a socket reconnect.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "414b7ac2cc37d44a3b7e015938de87c82b433b34d3eab20881e0e34b32af496a",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/e2e-chromium.log"
    ],
    "review": {
      "desktop/popover": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/workflow-usage--workflow-usage-desktop.png",
        "simplicity": "Tabs, five totals, metric switch and one row per step.",
        "visual": "No clipping; values and bars align."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/e2e-chromium.log": "5a310cc7aa7d45e45d22ef441be12ea2f976e06595134b8fbbbd014a45f2b20c",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/workflow-usage--workflow-usage-desktop.png": "2681b6dd546624b0abe42493b6b6803dd90cfe4ecf1c887d75613f45b9d53186"
    }
  },
  {
    "id": "tab-failed-refresh",
    "attempt": 1,
    "observed": "A failed refresh kept values and Retry recovered.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "414b7ac2cc37d44a3b7e015938de87c82b433b34d3eab20881e0e34b32af496a",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/e2e-chromium.log"
    ],
    "review": {
      "desktop/failed": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/workflow-usage--workflow-usage-failed.png",
        "simplicity": "One error line with Retry above the last values.",
        "visual": "Error is distinct and values remain."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/e2e-chromium.log": "5a310cc7aa7d45e45d22ef441be12ea2f976e06595134b8fbbbd014a45f2b20c",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/workflow-usage--workflow-usage-failed.png": "56d6fbc99b7e487686a8b187cc05eb57750a09201101621732a6c48d0ce2ece8"
    }
  },
  {
    "id": "tab-no-turns",
    "attempt": 1,
    "observed": "Empty and no-turn states were explained.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "414b7ac2cc37d44a3b7e015938de87c82b433b34d3eab20881e0e34b32af496a",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/e2e-chromium.log"
    ],
    "review": {
      "desktop/empty": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/workflow-usage--workflow-usage-empty.png",
        "simplicity": "Short empty state with time in step.",
        "visual": "Popover sizes to its content."
      },
      "desktop/no-turns": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/workflow-usage--workflow-usage-no-turns.png",
        "simplicity": "Waiting without turns is one note.",
        "visual": "Zero cost row is clear."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/e2e-chromium.log": "5a310cc7aa7d45e45d22ef441be12ea2f976e06595134b8fbbbd014a45f2b20c",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/workflow-usage--workflow-usage-empty.png": "22bb0825477b04f36adeb5e56cd9da7484db7e7340e76c27da92d3ebbcd69fb9",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/workflow-usage--workflow-usage-no-turns.png": "20bfe0da1af261ab8259e1ca83c5b0382302af00190730f805c0840898196ff3"
    }
  },
  {
    "id": "tab-older-visits",
    "attempt": 1,
    "observed": "Conversation usage display tests passed with the tabbed view.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "414b7ac2cc37d44a3b7e015938de87c82b433b34d3eab20881e0e34b32af496a",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/vitest.log"
    ],
    "review": {
      "desktop/expanded": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/workflow-usage--workflow-usage-expanded.png",
        "simplicity": "Visit details stay inside the step row.",
        "visual": "Long content scrolls inside the popover."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/vitest.log": "4e5dc1a628f93163b0f54528a5de5d751d738e49f72a3acda642ccc7465b4632",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/shots/workflow-usage--workflow-usage-expanded.png": "5322e886901a8b337fd372c4194214d05d0ce45a1e7c3cbc0cb980a5af3c293b"
    }
  }
]
```
