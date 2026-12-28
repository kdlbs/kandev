---
id: "02-live-timer"
specification_version: 1
title: "Move the live timer beside its action"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-COMPACT-ACTIVITY-004
acceptance_criteria:
  - AC-UI-COMPACT-ACTIVITY-004.6
system_design:
  - ../../specs/ui/system-design/compact-chat-activity.md
---

# Task 02: Move the live timer beside its action

## Summary

Place elapsed time directly after the current action instead of at the far right of the row.

## In scope

- `TurnGroupHeader` layout for live rows.
- Truncation and full-row activation on desktop and phone.

## Out of scope

- Timer values, status ownership and the separate Working row.

## Acceptance

- The timer follows the action and detail with the row's normal gap, and long details truncate before it.
- Clicking empty space or the timer toggles the group. The timer stays outside the button.

## ASCII UI preview

See the [full preview](plan.md#ascii-ui-preview).

UI-02: Live activity header (AC-UI-COMPACT-ACTIVITY-004.6)

```text
Before  [x] 6 :: Running command                      2h 20m 53s
After   [x] 6 :: Running command  2h 20m 53s
Long    [x] 6 :: Running command pnpm run typec...  2h 20m 53s
```

Phone uses the same order. The whole row stays tappable.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/messages/turn-group-header.tsx",
    "apps/web/components/task/chat/messages/turn-group-live-activity.test.tsx",
    "apps/web/e2e/tests/chat/compact-activity-helpers.ts",
    "apps/web/e2e/tests/chat/compact-activity.spec.ts",
    "apps/web/e2e/tests/chat/mobile-compact-activity.spec.ts"
  ],
  "scenarios": [
    {
      "id": "timer-left",
      "setup": "Run a live command with short and long details",
      "action": "Compare text and timer bounds, then activate the row's empty right side",
      "expected": "The timer starts within 12px of the preceding text, stays fully visible, and the row toggles",
      "check": "Managed Playwright activityCases on both projects",
      "surfaces": [
        "desktop",
        "phone"
      ],
      "ac": [
        "AC-UI-COMPACT-ACTIVITY-004.6"
      ],
      "owner": "02-live-timer"
    }
  ]
}
```

## Verification

Run the new assertion before the change and confirm it fails for the expected reason. Then run:

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/chat/messages/turn-group-live-activity.test.tsx components/task/chat/messages/turn-group-message.test.tsx)
(cd apps/web && pnpm e2e:run -- e2e/tests/chat/compact-activity.spec.ts)
(cd apps/web && pnpm e2e:run --no-build --project mobile-chrome -- e2e/tests/chat/mobile-compact-activity.spec.ts)
```

## Files likely touched

- `apps/web/components/task/chat/messages/turn-group-header.tsx`
- `apps/web/components/task/chat/messages/turn-group-live-activity.test.tsx`
- `apps/web/e2e/tests/chat/compact-activity-helpers.ts`
- `apps/web/e2e/tests/chat/compact-activity.spec.ts`
- `apps/web/e2e/tests/chat/mobile-compact-activity.spec.ts`

## Dependencies

None.

## Risks

- The stretched hit area must stay within the header row.

## Parallelism

`parallel-safe`

## Inputs

- The [system design](../../specs/ui/system-design/compact-chat-activity.md) and the existing tests listed above.

## Results

The new gap assertion failed against the right-aligned timer. After the change, a focused capture showed the focus ring touching the text, so the button gained a small end inset. Verification passed.

```json
[
  {
    "id": "timer-left",
    "attempt": 1,
    "revision": "ac47e7a835+dirty",
    "digest": "548d4eefbbb7d1fe2dccb19b8ae80c08834fdb7ac68858bf2e637e4d72571015",
    "observed": "The timer followed short and truncated text within 12px and stayed inside the row. Activating the empty right side toggled the group.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/chat-settings-polish/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/chat-settings-polish/phone.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/chat-settings-polish/desktop.log": "c326383c2e3e2bb38cbe816ed3aa48f9adb1ca9b6f5187a57c213464fb5b6cf2",
      "/Users/cfl12/.cache/kdev-control/runs/chat-settings-polish/phone.log": "93a91977e5a603a373a440266ee908bc7c09f238d2739c01961d1369372c89a7",
      "/Users/cfl12/.cache/kdev-control/runs/chat-settings-polish/desktop-timer.png": "d76be2941d87ce8d61992b1acefd6973c1dc8800d66ec3320965d8c4cd226243",
      "/Users/cfl12/.cache/kdev-control/runs/chat-settings-polish/phone-timer-long.png": "f37f79b3ed59c01413ca1826d8d683ae2e4e071addb1c7b93c9e39eb2a310a49"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/chat-settings-polish/desktop-timer.png",
        "simplicity_verdict": "pass",
        "simplicity": "Action and time read together without crossing the row.",
        "visual_verdict": "pass",
        "visual": "Spacing is even and the focus ring clears the text."
      },
      "phone": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/chat-settings-polish/phone-timer-long.png",
        "simplicity_verdict": "pass",
        "simplicity": "Time stays visible beside long text and the full row is tappable.",
        "visual_verdict": "pass",
        "visual": "Text truncates cleanly before the time."
      }
    }
  }
]
```
