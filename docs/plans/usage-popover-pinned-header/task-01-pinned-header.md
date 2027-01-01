---
id: "01-pinned-header"
specification_version: 1
title: "Cover the popover edges with the Usage header"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-COSTS-STEP-USAGE-003
acceptance_criteria:
  - AC-COSTS-STEP-USAGE-003.1
  - AC-COSTS-STEP-USAGE-003.7
system_design:
  - ../../specs/costs/system-design/workflow-step-usage.md
---

# Task 01: Cover the popover edges with the Usage header

## Summary

No scrolled content shows above or beside the pinned Usage header.

## In scope

- `usage-tabs.tsx`: the header takes the container's side padding with negative
  margins (`-mx-3 px-3` in the popover, `-mx-2 px-2` in the drawer) and owns the
  popover's top padding (`pt-3`).
- `conversation-usage-display.tsx`: the popover's `p-3` becomes `px-3 pb-3`, with
  no top padding.
- Regression assertions in the existing desktop and phone workflow usage specs.

## Out of scope

- Shared `PopoverContent` and `MobilePickerSheet`.
- The full breakdown panel and Stats.

## Acceptance

- With the popover scrolled, the header's top edge meets the popover's top edge
  and its sides meet the popover's sides, on both tabs.
- At rest, the header sits where it does today.
- In the phone drawer, the header background spans the scroll body's width, with
  no horizontal scrolling.

## ASCII UI preview

UI-01 from the [plan](plan.md#ascii-ui-preview), after state:

```text
+-------------------------------+
| Conversation WORKFLOW     [x] |  fixed, full width
| Cost by step       3 sessions |  scrolls
| # Analysis      100%   $2.12  |
+-------------------------------+
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/usage/usage-tabs.tsx",
    "apps/web/components/task/chat/conversation-usage-display.tsx",
    "apps/web/e2e/tests/chat/workflow-usage.spec.ts",
    "apps/web/e2e/tests/chat/workflow-usage-helpers.ts",
    "apps/web/e2e/tests/chat/mobile-workflow-usage.spec.ts"
  ],
  "scenarios": [
    {
      "id": "pinned-header-desktop",
      "ac": ["AC-COSTS-STEP-USAGE-003.1"],
      "setup": "seeded task in a viewport short enough for the Workflow tab to scroll",
      "action": "open Workflow, expand a visit and scroll the popover to the bottom",
      "expected": "the header's top, left and right edges match the popover's",
      "check": "workflow-usage.spec.ts in chromium",
      "surfaces": ["desktop/workflow-scrolled"],
      "owner": "01-pinned-header"
    },
    {
      "id": "pinned-header-phone",
      "ac": ["AC-COSTS-STEP-USAGE-003.7"],
      "setup": "the seeded task at a phone viewport",
      "action": "open Usage, choose Workflow and scroll the drawer body",
      "expected": "the header spans the scroll body and nothing scrolls sideways",
      "check": "mobile-workflow-usage.spec.ts in mobile-chrome",
      "surfaces": ["phone/workflow-scrolled"],
      "owner": "01-pinned-header"
    }
  ]
}
```

## Verification

Write the assertions first and confirm that they fail.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run tests/chat/workflow-usage.spec.ts --project=chromium)
(cd apps/web && pnpm e2e:run tests/chat/mobile-workflow-usage.spec.ts --project=mobile-chrome)
```

## Files likely touched

The scenario inputs above are the full list.

## Dependencies

None.

## Results

```json
[
  {
    "id": "pinned-header-desktop",
    "attempt": 1,
    "revision": "4efa800ddc plus uncommitted changes",
    "digest": "e5750d2c0567c3e7c9174331afcba8300188548bc7c7a1da66ef2a9c5abe681e",
    "verdict": "pass",
    "observed": "Failed first with 12px insets on top and both sides; 0px after the change. 6 tests passed.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/usage-popover-pinned-header/e2e-desktop.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/usage-popover-pinned-header/e2e-desktop.log": "dbb7a640b7e11c3021139f3f8c6c88edba587f4808db0523f4133f1cfa64cef3",
      "/Users/cfl12/.cache/kdev-control/runs/usage-popover-pinned-header/desktop.png": "a048f2350958bc7b2593b5de38ee48b68b6b48d654b6f750df850d65a8c89b8b"
    },
    "review": {
      "desktop/workflow-scrolled": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/usage-popover-pinned-header/desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "No new controls.",
        "visual_verdict": "pass",
        "visual": "Rows end under the header with nothing above or beside it."
      }
    }
  },
  {
    "id": "pinned-header-phone",
    "attempt": 1,
    "revision": "4efa800ddc plus uncommitted changes",
    "digest": "e5750d2c0567c3e7c9174331afcba8300188548bc7c7a1da66ef2a9c5abe681e",
    "verdict": "pass",
    "observed": "Failed first with 8px side insets; 0px after the change. 6 tests passed.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/usage-popover-pinned-header/e2e-phone.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/usage-popover-pinned-header/e2e-phone.log": "12538b0251e4f8f205f6febb55f928360f5628a6ad15fb030ab1f22391500612",
      "/Users/cfl12/.cache/kdev-control/runs/usage-popover-pinned-header/phone.png": "5a86675caf771decd2db5394ba213e46410eb9f09c8acaaa6db84846c47a570e"
    },
    "review": {
      "phone/workflow-scrolled": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/usage-popover-pinned-header/phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "No new controls.",
        "visual_verdict": "pass",
        "visual": "Header spans the drawer body and its layout is unchanged."
      }
    }
  }
]
```
