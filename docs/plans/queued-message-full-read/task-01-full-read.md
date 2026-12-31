---
id: "01-full-read"
specification_version: 1
title: "Show the complete opened message"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-MESSAGE-QUEUE-MANAGEMENT-001
acceptance_criteria:
  - AC-UI-MESSAGE-QUEUE-MANAGEMENT-001.9
  - AC-UI-MESSAGE-QUEUE-MANAGEMENT-001.11
  - AC-UI-MESSAGE-QUEUE-MANAGEMENT-001.12
system_design:
  - ../../specs/ui/system-design/message-queue-row-controls.md
---

# Task 01: Show the complete opened message

## Summary

Remove the height limit of an opened queued message, so that the queue list scrolls
through all of it, and keep the row readable and closable while it does.

## In scope

- The expanded layout of the row, its actions and its drag handle in `queued-ghost-row.css`.
- The fit measurement in `useQueuedMessageOverflow`.
- One sentence in `docs/public/coordination.md`.

## Out of scope

- The collapsed row, the actions, dragging, merging, editing and the preview limit.

## Acceptance

- The last line of an opened message can be reached with the wheel, by touch and with the keyboard.
- The queue list stays the only vertical scroll area.
- The arrow stays in view while reading, and the closed row is in view.

## ASCII UI preview

See the [full preview](plan.md#ascii-ui-preview).

UI-01. An opened message while the list scrolls, desktop. Covers
AC-UI-MESSAGE-QUEUE-MANAGEMENT-001.11 and AC-UI-MESSAGE-QUEUE-MANAGEMENT-001.12.

```text
| #2  Step 22: check this   > / ^ x  |  <- stays
|     Step 23: check this            |
|     Step 24: check this            |
|     This is the last line          |
```

UI-02. The same message on a phone. Covers the same criteria.

```text
| #2      >    Y    /    ^    x      |  <- stays
| Step 24: check this part of the    |
| plan.                              |
| This is the last line              |
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/queued-ghost-message-overflow.test.tsx",
    "apps/web/components/task/chat/queued-ghost-message.tsx",
    "apps/web/components/task/chat/queued-ghost-row-actions.tsx",
    "apps/web/components/task/chat/queued-ghost-row.css",
    "apps/web/components/task/chat/use-queued-message-overflow.ts",
    "apps/web/e2e/tests/chat/mobile-queued-message-full-read.spec.ts",
    "apps/web/e2e/tests/chat/queued-message-full-read.helpers.ts",
    "apps/web/e2e/tests/chat/queued-message-full-read.spec.ts",
    "docs/public/coordination.md"
  ],
  "scenarios": [
    {
      "id": "fit-by-collapsed-layout",
      "ac": [
        "AC-UI-MESSAGE-QUEUE-MANAGEMENT-001.9",
        "AC-UI-MESSAGE-QUEUE-MANAGEMENT-001.11",
        "AC-UI-MESSAGE-QUEUE-MANAGEMENT-001.12"
      ],
      "owner": "01-full-read",
      "setup": "Rows whose text overflows, fits, or fits only in the wider expanded layout.",
      "action": "Open and close the row, and resize the window while it is open.",
      "expected": "The arrow follows the collapsed fit. A row that fits only when open stays open. The closed row is scrolled into view, the opened one is not.",
      "check": "Run queued-ghost-message-overflow.test.tsx with the other queue tests in components/task/chat.",
      "surfaces": []
    },
    {
      "id": "read-to-the-end",
      "ac": [
        "AC-UI-MESSAGE-QUEUE-MANAGEMENT-001.11",
        "AC-UI-MESSAGE-QUEUE-MANAGEMENT-001.12"
      ],
      "owner": "01-full-read",
      "setup": "A queue with a message of 25 paragraphs between two short ones, on desktop and on an emulated phone.",
      "action": "Open the message, read to its last line with the wheel, the reading keys and by touch, make the window shorter while reading on the phone, and close it.",
      "expected": "UI-01 and UI-02 are shown. The last line comes into view, only the list scrolls, the actions stay in view, the shorter window keeps the reading position, and the closed row is in view at its old height.",
      "check": "Run queued-message-full-read.spec.ts and mobile-queued-message-full-read.spec.ts, with the existing queue specs as controls. Inspect the captures against UI-01, UI-02 and the shared UI review.",
      "surfaces": [
        "desktop/end-of-message",
        "phone/end-of-message"
      ]
    }
  ]
}
```

## Verification

Run from the repository root.

```bash
(cd apps/web && pnpm exec vitest run components/task/chat/queued-ghost components/task/chat/chat-input-area.test.tsx)
(cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/chat/queued-message-full-read.spec.ts -- --retries=0)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/chat/mobile-queued-message-full-read.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project chromium e2e/tests/chat/message-queue.spec.ts e2e/tests/chat/message-queue-reorder.spec.ts e2e/tests/chat/message-queue-pin.spec.ts e2e/tests/chat/oversized-user-message.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project mobile-chrome e2e/tests/chat/mobile-message-queue-management.spec.ts e2e/tests/chat/mobile-message-queue-reorder.spec.ts e2e/tests/chat/mobile-oversized-user-message.spec.ts -- --retries=0)
git diff --check
```

## Files likely touched

- The files in the scenario inputs.

## Dependencies

None.

## Risks

- The measurement switches an attribute that React also writes. It restores the value
  in the same synchronous step.

## Parallelism

`sequential`

## Inputs

- [Queue requirement](../../specs/ui/requirements/message-queue-management.md#req-ui-message-queue-management-001-manage-pending-message-queues)
  and the [expanded row design](../../specs/ui/system-design/message-queue-row-controls.md#expanded-row).
- `apps/web/components/task/chat/queued-ghost-list.tsx`: `queue-scroll-region`, the scroll area that stays the only one.
- `apps/web/components/task/chat/messages/bounded-message-preview.tsx`: the preview limit and the download, unchanged.

## Results

```json
[
  {
    "id": "fit-by-collapsed-layout",
    "attempt": 1,
    "revision": "9686a13635 + working tree",
    "digest": "9d26025f786e8690290bfbcfca2f4277c97789eb5c85005d2102977a517dede3",
    "command": "cd apps/web && pnpm exec vitest run --shard=1/4 (to 4/4)\ncd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check",
    "observed": "37,736 tests passed. A row that fits only when opened stayed open after a resize, and closing a row scrolled it into view while opening did not. The existing fit cases passed unchanged. 24 tests and 7 files outside this change fail on this machine on the main version too. The suite ran before one redundant line was removed from the desktop browser spec, which it does not load.",
    "evidence": [
      "~/.cache/kdev-control/runs/queued-message-full-read/a1/web1.log",
      "~/.cache/kdev-control/runs/queued-message-full-read/a1/web2.log",
      "~/.cache/kdev-control/runs/queued-message-full-read/a1/web3.log",
      "~/.cache/kdev-control/runs/queued-message-full-read/a1/web4.log",
      "~/.cache/kdev-control/runs/queued-message-full-read/a1/static.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/queued-message-full-read/a1/web1.log": "ecb1356eb3db0a6c1de136da991b4db616d529326326866af8ae16e07fddd122",
      "~/.cache/kdev-control/runs/queued-message-full-read/a1/web2.log": "ce84b6b630cbe828f45eab65dbd3db5b9b4edf71b67142bcf9d43c479a7faf45",
      "~/.cache/kdev-control/runs/queued-message-full-read/a1/web3.log": "74c0fa234fbd120365ed73e6aacb7d98a0ccd1263cafdb8996eaa9b6449b68f8",
      "~/.cache/kdev-control/runs/queued-message-full-read/a1/web4.log": "3da46689d3cba89bfdefc3804f4156bc23dee266edde15d066c3bcdf360b3692",
      "~/.cache/kdev-control/runs/queued-message-full-read/a1/static.log": "342a2e4df59c06cdb20c7daeb34b0d872cd99c9f9a7824000ef63f88c6332e33"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "read-to-the-end",
    "attempt": 1,
    "revision": "9686a13635 + working tree",
    "digest": "9d26025f786e8690290bfbcfca2f4277c97789eb5c85005d2102977a517dede3",
    "command": "cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/chat/queued-message-full-read.spec.ts -- --retries=0\ncd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/chat/mobile-queued-message-full-read.spec.ts -- --retries=0\ncd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project chromium e2e/tests/chat/message-queue.spec.ts e2e/tests/chat/message-queue-reorder.spec.ts e2e/tests/chat/message-queue-pin.spec.ts e2e/tests/chat/oversized-user-message.spec.ts -- --retries=0\ncd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project mobile-chrome e2e/tests/chat/mobile-message-queue-management.spec.ts e2e/tests/chat/mobile-message-queue-reorder.spec.ts e2e/tests/chat/mobile-oversized-user-message.spec.ts -- --retries=0",
    "observed": "The last line came into view with the wheel, Page Down and touch. Only the queue list scrolled, the actions stayed in view, and the closed row was in view at its old height. At 360 pixels the position and five actions shared the first line. The control files passed: 22 tests on desktop and 11 on the emulated phone.",
    "evidence": [
      "~/.cache/kdev-control/runs/queued-message-full-read/a1/e2e-new-desktop.log",
      "~/.cache/kdev-control/runs/queued-message-full-read/a1/e2e-new-phone.log",
      "~/.cache/kdev-control/runs/queued-message-full-read/a1/control-desktop.log",
      "~/.cache/kdev-control/runs/queued-message-full-read/a1/control-phone.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/queued-message-full-read/a1/e2e-new-desktop.log": "c8fe946282079e83da286489daf34736977aad66a066f4f0482aec0983e616a7",
      "~/.cache/kdev-control/runs/queued-message-full-read/a1/e2e-new-phone.log": "a821b342bee6a532bc55b9abd78f872803cee4d61df69e2a44bfd41c8d000a58",
      "~/.cache/kdev-control/runs/queued-message-full-read/a1/control-desktop.log": "7976bf9d8f0427ddea7afc758f03bb0083cca9f4f237cff31bd9530e85a091e4",
      "~/.cache/kdev-control/runs/queued-message-full-read/a1/control-phone.log": "24ebca3d9470d312d29b8aea928d9311c5ed72e80f3f361c54a73b605f4a7138",
      "~/.cache/kdev-control/runs/queued-message-full-read/a1/desktop-end.png": "007f921ea3c3af39cb2202efb971a937d84a824856242fecf13c004a73cedbbb",
      "~/.cache/kdev-control/runs/queued-message-full-read/a1/phone-end.png": "b5f732d525033fc1f8774c16807b7738a040b53873ed6b22ce9056760375956b"
    },
    "verdict": "pass",
    "review": {
      "desktop/end-of-message": {
        "capture": "~/.cache/kdev-control/runs/queued-message-full-read/a1/desktop-end.png",
        "simplicity_verdict": "pass",
        "simplicity": "No new element. The list that already scrolled now reaches the whole message.",
        "visual_verdict": "pass",
        "visual": "The last line, the time and the next row are visible, with #2 and its actions at the top of the list."
      },
      "phone/end-of-message": {
        "capture": "~/.cache/kdev-control/runs/queued-message-full-read/a1/phone-end.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same actions, on their own line above the text.",
        "visual_verdict": "pass",
        "visual": "The text uses the full row width and disappears cleanly below the line with #2 and the five actions."
      }
    }
  },
  {
    "id": "fit-by-collapsed-layout",
    "attempt": 2,
    "revision": "5aa300fb95 + working tree",
    "digest": "be2ad7e1b6cdf3fcdadb5122bde4457472a85cfe53047b560b2e17f546a62966",
    "command": "cd apps/web && pnpm exec vitest run components/task/chat/queued-ghost components/task/chat/chat-input-area.test.tsx\ncd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check",
    "observed": "191 tests in 7 files passed. A row that fits only when opened stayed open after a resize, and closing a row scrolled it into view while opening did not.",
    "evidence": [
      "~/.cache/kdev-control/runs/queued-message-full-read/a2/web-focused.log",
      "~/.cache/kdev-control/runs/queued-message-full-read/a2/static.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/queued-message-full-read/a2/web-focused.log": "b515a454c44882e074f346c85cab741a56a7494c2b0130349253269c85b3cc54",
      "~/.cache/kdev-control/runs/queued-message-full-read/a2/static.log": "342a2e4df59c06cdb20c7daeb34b0d872cd99c9f9a7824000ef63f88c6332e33"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "After a review, the public docs name the preview limit, the phone test checks the reading position after a resize, and the unit check is the focused run the verification policy asks for. The components did not change since attempt 1, so its control runs still apply."
  },
  {
    "id": "read-to-the-end",
    "attempt": 2,
    "revision": "5aa300fb95 + working tree",
    "digest": "be2ad7e1b6cdf3fcdadb5122bde4457472a85cfe53047b560b2e17f546a62966",
    "command": "cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/chat/queued-message-full-read.spec.ts -- --retries=0\ncd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/chat/mobile-queued-message-full-read.spec.ts -- --retries=0",
    "observed": "The last line came into view with the wheel, Page Down and touch. Only the queue list scrolled, the actions stayed in view, a shorter window kept the reading position, and the closed row was in view. At 360 pixels the position and five actions shared the first line.",
    "evidence": [
      "~/.cache/kdev-control/runs/queued-message-full-read/a2/e2e-new-desktop.log",
      "~/.cache/kdev-control/runs/queued-message-full-read/a2/e2e-new-phone.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/queued-message-full-read/a2/e2e-new-desktop.log": "b27e7f9ecee6407f6b970b78794cfc662d10d37077f452a5db147fe883a7e9bb",
      "~/.cache/kdev-control/runs/queued-message-full-read/a2/e2e-new-phone.log": "db86d71c7b138376d5a83ef9c710ced1c3e566fe5dd1d8ab9ff559b61c6093f5",
      "~/.cache/kdev-control/runs/queued-message-full-read/a2/desktop-end.png": "c3fa74251b146e2a157ef9d7dc8901a3e2b16227ce31bdebfd33b073bbdeb64a",
      "~/.cache/kdev-control/runs/queued-message-full-read/a2/phone-end.png": "b5f732d525033fc1f8774c16807b7738a040b53873ed6b22ce9056760375956b"
    },
    "verdict": "pass",
    "review": {
      "desktop/end-of-message": {
        "capture": "~/.cache/kdev-control/runs/queued-message-full-read/a2/desktop-end.png",
        "simplicity_verdict": "pass",
        "simplicity": "No new element. The list that already scrolled now reaches the whole message.",
        "visual_verdict": "pass",
        "visual": "The last line, the time and the next row are visible, with #2 and its actions at the top of the list."
      },
      "phone/end-of-message": {
        "capture": "~/.cache/kdev-control/runs/queued-message-full-read/a2/phone-end.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same actions, on their own line above the text.",
        "visual_verdict": "pass",
        "visual": "The text uses the full row width and disappears cleanly below the line with #2 and the five actions."
      }
    },
    "resolution": "After a review, the public docs name the preview limit, the phone test checks the reading position after a resize, and the unit check is the focused run the verification policy asks for. The components did not change since attempt 1, so its control runs still apply."
  }
]
```
