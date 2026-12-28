---
id: "01-paused-chip"
specification_version: 1
title: "Show one paused control"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-WAKEUP-HOLD-004
acceptance_criteria:
  - AC-AGENTS-WAKEUP-HOLD-004.1
  - AC-AGENTS-WAKEUP-HOLD-004.2
  - AC-AGENTS-WAKEUP-HOLD-004.3
  - AC-AGENTS-WAKEUP-HOLD-004.4
  - AC-AGENTS-WAKEUP-HOLD-004.5
system_design:
  - ../../specs/agents/system-design/wakeup-hold.md
---

# Task 01: Show one paused control

## Summary

Replace the inline sentence and large button with one status item that opens the details.

## In scope

- The held state on desktop and phone, its copy and the public guide.

## Out of scope

- The blocked-wakeup alert, server behavior and hold rules.

## Acceptance

- The closed control matches the size and style of its neighbors.
- The explanation, action and failure text are together in the opened surface.
- Draft and focus survive opening, closing and allowing wakeups.

## ASCII UI preview

See the [full preview](plan.md#ascii-ui-preview).

UI-01: Held session (004.1, 004.2, 004.5)

```text
Row, desktop and phone
  (activity) 3 background   (pause) Wakeups paused   (stack) 1 queued

Opened, desktop popover              Opened, phone drawer
+-------------------------------+    +-------------------------------+
| Wakeups paused                |    |             ----              |
| Background jobs keep running  |    | Wakeups paused                |
| but won't restart the agent.  |    | Background jobs keep running  |
| Send a message to continue.   |    | but won't restart the agent.  |
| [Allow wakeups]               |    | Send a message to continue.   |
+-------------------------------+    | [       Allow wakeups       ] |
                                     +-------------------------------+
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/background-work/wakeup-hold.tsx",
    "apps/web/components/task/chat/background-work/wakeup-hold.test.tsx",
    "apps/web/components/task/chat/chat-status-bar.tsx",
    "apps/web/components/task/chat/chat-status-bar.test.tsx",
    "apps/web/hooks/domains/session/use-wakeup-hold-action.ts",
    "apps/web/lib/background-work/wakeup-hold.ts",
    "apps/web/e2e/tests/task/wakeup-hold.spec.ts",
    "apps/web/e2e/tests/task/mobile-wakeup-hold.spec.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "docs/public/agents-and-profiles.md"
  ],
  "scenarios": [
    {
      "id": "held-control",
      "ac": [
        "AC-AGENTS-WAKEUP-HOLD-004.1",
        "AC-AGENTS-WAKEUP-HOLD-004.2",
        "AC-AGENTS-WAKEUP-HOLD-004.4",
        "AC-AGENTS-WAKEUP-HOLD-004.5"
      ],
      "owner": "01-paused-chip",
      "setup": "A session stopped while a background shell runs, with a draft in the composer",
      "action": "Open the control by keyboard and pointer on desktop and by touch on phone, then allow wakeups",
      "expected": "The closed item is 24 px tall on desktop and at least 44 px on phone; the opened surface explains the pause; allowing ends the hold, keeps the draft and returns desktop focus to the composer",
      "check": "Managed Playwright wakeup-hold on both projects",
      "surfaces": [
        "desktop/light",
        "desktop/dark",
        "phone"
      ]
    },
    {
      "id": "failure-and-blocked",
      "ac": [
        "AC-AGENTS-WAKEUP-HOLD-004.3",
        "AC-AGENTS-WAKEUP-HOLD-004.4"
      ],
      "owner": "01-paused-chip",
      "setup": "A failed action, and a background shell that wakes a held agent",
      "action": "Allow wakeups, and let the shell finish",
      "expected": "The failure appears beside the action with a retry; the blocked alert and Resume agent work as before",
      "check": "Unit test and managed Playwright wakeup-hold",
      "surfaces": []
    }
  ]
}
```

## Verification

Write each regression first and confirm that it fails for the expected reason. Then run:

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm test components/task/chat/background-work/wakeup-hold.test.tsx components/task/chat/chat-status-bar.test.tsx)
(cd apps/web && pnpm typecheck && pnpm lint && pnpm i18n:check)
(cd apps/web && pnpm e2e:run --host e2e/tests/task/wakeup-hold.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --project mobile-chrome e2e/tests/task/mobile-wakeup-hold.spec.ts -- --retries=0)
```

## Files likely touched

- `apps/web/components/task/chat/background-work/wakeup-hold.tsx`
- `apps/web/components/task/chat/background-work/wakeup-hold.test.tsx`
- `apps/web/components/task/chat/chat-status-bar.tsx`
- `apps/web/e2e/tests/task/wakeup-hold.spec.ts`
- `apps/web/e2e/tests/task/mobile-wakeup-hold.spec.ts`
- `apps/web/src/locales/en/task.json`
- `apps/web/src/locales/fr/task.json`
- `apps/web/src/locales/ja/task.json`
- `apps/web/src/locales/ko/task.json`
- `apps/web/src/locales/pseudo/task.json`
- `apps/web/src/locales/pt-pt/task.json`
- `apps/web/src/locales/zh-cn/task.json`
- `apps/web/src/locales/zh-hk/task.json`
- `apps/web/src/locales/zh-tw/task.json`
- `docs/public/agents-and-profiles.md`

## Dependencies

None.

## Risks

- Removing an open drawer must leave the page usable by touch.

## Parallelism

`sequential`

## Inputs

- The [system design](../../specs/agents/system-design/wakeup-hold.md) and the existing tests listed above.

## Results

Four unit tests failed before the change because there was no control to open. The popover focus test was among them. All pass now.

```json
[
  {
    "id": "held-control",
    "attempt": 1,
    "revision": "ac47e7a835+dirty",
    "digest": "5c8f38251b07440052712eac02f56a10ca0eb0be08c4a42ca9f34d7a8447a3e5",
    "observed": "The closed item was 24 px tall on desktop and at least 44 px on phone. Keyboard and pointer opened the popover, and touch opened the drawer. Allowing wakeups ended the hold, kept the draft and moved desktop focus to the composer.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip/phone.log",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip/unit.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip/desktop.log": "c07f7021a57c233fd840b839e88683f7277c700df236c4c032186359ecd72ecf",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip/phone.log": "e7cbed60cfba476f6ef94179e3fa73f53f76bfcbcddb8f3ce85f211f8ca235b4",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip/unit.log": "4651665d39c341a83f3a7859ccb87244508dec5e7f893e17dcb61e0c6752acd8",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip/desktop.png": "baf4dca429469d3364a1c08d8a7b0a49a1fc56b43adf19d0e5d80f8f9c0c4b1f",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip/dark.png": "9ce2234808974763250fa75aa09c10d82bb5edd57c291f137e17a5987bef4fc8",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip/phone.png": "61cc690750420412fd80e738435e9edfd32fb75df650cab0450827eddc71f12b"
    },
    "verdict": "pass",
    "review": {
      "desktop/light": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip/desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "One quiet item replaces a sentence and a large button.",
        "visual_verdict": "pass",
        "visual": "The popover sits above its item and nothing is clipped."
      },
      "desktop/dark": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip/dark.png",
        "simplicity_verdict": "pass",
        "simplicity": "The amber label still marks the state without taking over the row.",
        "visual_verdict": "pass",
        "visual": "Label, text and button have clear contrast."
      },
      "phone": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip/phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "One tap shows the reason and the only action.",
        "visual_verdict": "pass",
        "visual": "The drawer text wraps cleanly and the button spans the width."
      }
    }
  },
  {
    "id": "failure-and-blocked",
    "attempt": 1,
    "revision": "ac47e7a835+dirty",
    "digest": "5c8f38251b07440052712eac02f56a10ca0eb0be08c4a42ca9f34d7a8447a3e5",
    "observed": "A failed action showed its message beside the button and could be retried. The blocked alert and Resume agent worked as before on both projects.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip/phone.log",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip/unit.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip/desktop.log": "c07f7021a57c233fd840b839e88683f7277c700df236c4c032186359ecd72ecf",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip/phone.log": "e7cbed60cfba476f6ef94179e3fa73f53f76bfcbcddb8f3ce85f211f8ca235b4",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip/unit.log": "4651665d39c341a83f3a7859ccb87244508dec5e7f893e17dcb61e0c6752acd8"
    },
    "verdict": "pass"
  },
  {
    "id": "held-control",
    "attempt": 2,
    "revision": "ac47e7a835+dirty",
    "digest": "be9c7ece490b11d0990059c337b858ffa91a4e1071b0c342d29de7e984ab5c99",
    "observed": "The closed item was 24 px tall on desktop and at least 44 px on phone. Keyboard and pointer opened the popover, and touch opened the drawer. Allowing wakeups ended the hold, kept the draft and moved desktop focus to the composer.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r2/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r2/phone.log",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r2/unit.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r2/desktop.log": "866a6ca7369c980b25935cb29c27db9de51a8a9e7958a4c2d98e38f2e342624b",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r2/phone.log": "e21742a5a737a3a842e52fa693530cc5331d807c5e6337d0b01dc761a039f8a6",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r2/unit.log": "ce2e84838460fed856214b012f1b77989a70232232c097e82456582cf0274a71",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r2/desktop.png": "abf4fe5a3e1d12112248466a0d2815552e07309f043de2d9c6be8638c9504790",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r2/dark.png": "aa657c47a81d3fc57a6312e33bc18c7b138038a84eb53de720550132a3154b3f",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r2/phone.png": "d219808e8d44402fdf6b0dace0a24634a1e01741e31551675cabe67d5a6d34f9"
    },
    "verdict": "pass",
    "review": {
      "desktop/light": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r2/desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "One quiet item replaces a sentence and a large button.",
        "visual_verdict": "pass",
        "visual": "The popover sits above its item and nothing is clipped."
      },
      "desktop/dark": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r2/dark.png",
        "simplicity_verdict": "pass",
        "simplicity": "The amber label still marks the state without taking over the row.",
        "visual_verdict": "pass",
        "visual": "Label, text and button have clear contrast."
      },
      "phone": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r2/phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "One tap shows the reason and the only action.",
        "visual_verdict": "pass",
        "visual": "The drawer text wraps cleanly and the button spans the width."
      }
    },
    "resolution": "The branch was rebased onto main, which changed a linked public page, so every check ran again."
  },
  {
    "id": "failure-and-blocked",
    "attempt": 2,
    "revision": "ac47e7a835+dirty",
    "digest": "be9c7ece490b11d0990059c337b858ffa91a4e1071b0c342d29de7e984ab5c99",
    "observed": "A failed action showed its message beside the button and could be retried. The blocked alert and Resume agent worked as before on both projects.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r2/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r2/phone.log",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r2/unit.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r2/desktop.log": "866a6ca7369c980b25935cb29c27db9de51a8a9e7958a4c2d98e38f2e342624b",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r2/phone.log": "e21742a5a737a3a842e52fa693530cc5331d807c5e6337d0b01dc761a039f8a6",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r2/unit.log": "ce2e84838460fed856214b012f1b77989a70232232c097e82456582cf0274a71"
    },
    "verdict": "pass",
    "resolution": "The branch was rebased onto main, which changed a linked public page, so every check ran again."
  },
  {
    "id": "held-control",
    "attempt": 3,
    "revision": "ac47e7a835+dirty",
    "digest": "d33dd6eafd5da7624e04f9515290c9f851ac0b228693f23e50f63b9a100c25c5",
    "observed": "The closed item was 24 px tall on desktop and at least 44 px on phone. Keyboard and pointer opened the popover, and touch opened the drawer. Allowing wakeups ended the hold, kept the draft and moved desktop focus to the composer.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r3/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r3/phone.log",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r3/unit.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r3/desktop.log": "903945ee9f2146ef6789fd5ec089ce4514791394d2174a2366a29fbfd58e9458",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r3/phone.log": "2b659e483bd65d19898df79ea54069738c3f964ae65d9081c1d10c1ecba26bce",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r3/unit.log": "5a698f79a5d7b136977164bd63e07b5f120703c9d37346d454f599b162413087",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r3/desktop.png": "c052c68d53ffdacb413122018b6e781f3c7d1053f858b2c457489deb7643d50d",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r3/dark.png": "9ce2234808974763250fa75aa09c10d82bb5edd57c291f137e17a5987bef4fc8",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r3/phone.png": "fc3cc9a315769055e0f2e3e29a1b02b3e09b5d22435ff2b0b10eddb59290d4c8"
    },
    "verdict": "pass",
    "review": {
      "desktop/light": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r3/desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "One quiet item replaces a sentence and a large button.",
        "visual_verdict": "pass",
        "visual": "The popover sits above its item and nothing is clipped."
      },
      "desktop/dark": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r3/dark.png",
        "simplicity_verdict": "pass",
        "simplicity": "The amber label still marks the state without taking over the row.",
        "visual_verdict": "pass",
        "visual": "Label, text and button have clear contrast."
      },
      "phone": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r3/phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "One tap shows the reason and the only action.",
        "visual_verdict": "pass",
        "visual": "The drawer text wraps cleanly and the button spans the width."
      }
    },
    "resolution": "The branch was rebased onto a newer main that changed shared chat and translation files, so the checks ran again."
  },
  {
    "id": "failure-and-blocked",
    "attempt": 3,
    "revision": "ac47e7a835+dirty",
    "digest": "d33dd6eafd5da7624e04f9515290c9f851ac0b228693f23e50f63b9a100c25c5",
    "observed": "A failed action showed its message beside the button and could be retried. The blocked alert and Resume agent worked as before on both projects.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r3/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r3/phone.log",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r3/unit.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r3/desktop.log": "903945ee9f2146ef6789fd5ec089ce4514791394d2174a2366a29fbfd58e9458",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r3/phone.log": "2b659e483bd65d19898df79ea54069738c3f964ae65d9081c1d10c1ecba26bce",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r3/unit.log": "5a698f79a5d7b136977164bd63e07b5f120703c9d37346d454f599b162413087"
    },
    "verdict": "pass",
    "resolution": "The branch was rebased onto a newer main that changed shared chat and translation files, so the checks ran again."
  },
  {
    "id": "held-control",
    "attempt": 4,
    "revision": "ac47e7a835+dirty",
    "digest": "45e6ac8e4343aeb98f2a33cedd3c89fe16244a2e33d41764ec42c321606aec10",
    "observed": "The closed item was 24 px tall on desktop and at least 44 px on phone. Keyboard and pointer opened the popover, and touch opened the drawer. Allowing wakeups ended the hold, kept the draft and moved desktop focus to the composer.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r4/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r4/phone.log",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r4/unit.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r4/desktop.log": "8a99283c65c56816bb639ae69a12b1bf6332fe68857b9dcbcdcb0f310101caa9",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r4/phone.log": "ae5c167f18d3611344998a500cc052bbd4d46f78fbb5d8033f6c3e83b83ef57c",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r4/unit.log": "3d30dac7e7c517a6758a582f2fc8164c24dc895001f86815436cf4ffad0ca8af",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r4/desktop.png": "3d7c75e8d15275c33cd7f68972fe7376abdd1de6090bf60e762075c1448ab0db",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r4/dark.png": "110c3b4622f5a25f8ccf093ff3772d5bef90671548d5558ad73f409f8badf743",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r4/phone.png": "ab1773501f262ba0c0260b2b19a0c365403a74b24ec97c3df832d101560baaed"
    },
    "verdict": "pass",
    "review": {
      "desktop/light": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r4/desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "One quiet item replaces a sentence and a large button.",
        "visual_verdict": "pass",
        "visual": "The popover sits above its item and nothing is clipped."
      },
      "desktop/dark": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r4/dark.png",
        "simplicity_verdict": "pass",
        "simplicity": "The amber label still marks the state without taking over the row.",
        "visual_verdict": "pass",
        "visual": "Label, text and button have clear contrast."
      },
      "phone": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r4/phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "One tap shows the reason and the only action.",
        "visual_verdict": "pass",
        "visual": "The drawer text wraps cleanly and the button spans the width."
      }
    },
    "resolution": "Pull request review fixes changed inputs or linked specs, so the checks ran again."
  },
  {
    "id": "failure-and-blocked",
    "attempt": 4,
    "revision": "ac47e7a835+dirty",
    "digest": "45e6ac8e4343aeb98f2a33cedd3c89fe16244a2e33d41764ec42c321606aec10",
    "observed": "A failed action showed its message beside the button and could be retried. The blocked alert and Resume agent worked as before on both projects.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r4/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r4/phone.log",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r4/unit.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r4/desktop.log": "8a99283c65c56816bb639ae69a12b1bf6332fe68857b9dcbcdcb0f310101caa9",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r4/phone.log": "ae5c167f18d3611344998a500cc052bbd4d46f78fbb5d8033f6c3e83b83ef57c",
      "/Users/cfl12/.cache/kdev-control/runs/wakeups-paused-chip-r4/unit.log": "3d30dac7e7c517a6758a582f2fc8164c24dc895001f86815436cf4ffad0ca8af"
    },
    "verdict": "pass",
    "resolution": "Pull request review fixes changed inputs or linked specs, so the checks ran again."
  }
]
```
