---
id: "01-composer-send-now"
specification_version: 1
title: "Add Send now to the composer"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-COMPOSER-SEND-NOW-001
acceptance_criteria:
  - AC-UI-COMPOSER-SEND-NOW-001.1
  - AC-UI-COMPOSER-SEND-NOW-001.2
  - AC-UI-COMPOSER-SEND-NOW-001.3
  - AC-UI-COMPOSER-SEND-NOW-001.4
  - AC-UI-COMPOSER-SEND-NOW-001.5
  - AC-UI-COMPOSER-SEND-NOW-001.6
  - AC-UI-COMPOSER-SEND-NOW-001.7
  - AC-UI-COMPOSER-SEND-NOW-001.8
system_design:
  - ../../specs/ui/system-design/composer-send-now.md
---

# Task 01: Add Send now to the composer

## Summary

While an agent works, normal sends enter the queue. A person can choose **Send now** at
the send button to stop the active turn and start again with the message.

## In scope

- The payload, queue admission and turn-fenced replacement of the active turn, with feedback.
- The `expected_turn_id` request field and backend comparison under the cancellation guard.
- The menu on the send button for mouse, touch and keyboard, and the shortcut with its settings row.
- Texts in every supported locale, and paragraphs in `docs/public/sessions-and-review.md` and
  `docs/public/coordination.md`.

## Out of scope

- Queue storage rules and the queue rows.
- Another default for the send button.

## Acceptance

- A click, a tap and the submit key work as before, and an idle agent shows no difference.
- **Send now** replaces the running turn with the whole message and leaves other queued messages in order.
- A message is never lost between the two steps. If replacement fails while the entry is
  still queued, it stays queued and a notice says why. If ordinary delivery took the entry
  after the old turn ended, the message counts as sent.

## ASCII UI preview

See the [full preview](plan.md#ascii-ui-preview). UI-01 covers AC-UI-COMPOSER-SEND-NOW-001.1,
AC-UI-COMPOSER-SEND-NOW-001.2 and AC-UI-COMPOSER-SEND-NOW-001.4. UI-02
covers AC-UI-COMPOSER-SEND-NOW-001.1 and AC-UI-COMPOSER-SEND-NOW-001.8.

```text
UI-01, desktop
                              +-----------------------------------------+
                              | (o) Add to queue           [Ctrl][Enter]|
                              |     Runs after the current turn.        |
                              | (>) Send now        [Ctrl][Shift][Enter]|
                              |     Stops the agent and starts again    |
                              |     with this message.                  |
 +----------------------------+-----------------------------------------+
 | stop, use the other file                                             |
 | ...                                                      ( || ) ( ^ )|
 +----------------------------------------------------------------------+

UI-02, phone
 +------------------------------------+
 | (o) Add to queue                   |
 |     Runs after the current turn.   |
 | (>) Send now                       |
 |     Stops the agent and starts     |
 |     again with this message.       |
 +------------------------------------+

```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/app/globals.css",
    "apps/web/components/keyboard-shortcut-tooltip.tsx",
    "apps/web/components/task/chat/chat-input-area.test.tsx",
    "apps/web/components/task/chat/chat-input-area.tsx",
    "apps/web/components/task/chat/chat-input-body.test.tsx",
    "apps/web/components/task/chat/chat-input-body.tsx",
    "apps/web/components/task/chat/chat-input-container.tsx",
    "apps/web/components/task/chat/chat-input-toolbar-desktop.tsx",
    "apps/web/components/task/chat/chat-input-toolbar-mobile.tsx",
    "apps/web/components/task/chat/chat-input-toolbar-primitives.tsx",
    "apps/web/components/task/chat/chat-input-toolbar.tsx",
    "apps/web/components/task/chat/composer-submit-handlers.ts",
    "apps/web/components/task/chat/queued-ghost-list.tsx",
    "apps/web/components/task/chat/send-options-menu.test.tsx",
    "apps/web/components/task/chat/send-options-menu.tsx",
    "apps/web/components/task/chat/tiptap-input.tsx",
    "apps/web/components/task/chat/tiptap-submit-keymap.ts",
    "apps/web/components/task/chat/use-chat-input-container.test.ts",
    "apps/web/components/task/chat/use-chat-input-container.ts",
    "apps/web/components/task/chat/use-chat-input-state.ts",
    "apps/web/components/task/chat/use-tiptap-editor.test.ts",
    "apps/web/components/task/chat/use-tiptap-editor.ts",
    "apps/web/components/task/task-chat-panel.tsx",
    "apps/web/e2e/tests/chat/composer-send-now-helpers.ts",
    "apps/web/e2e/tests/chat/composer-send-now.spec.ts",
    "apps/web/e2e/tests/chat/mid-turn-steering.spec.ts",
    "apps/web/e2e/tests/chat/mobile-composer-send-now.spec.ts",
    "apps/web/e2e/tests/settings/keyboard-shortcuts.spec.ts",
    "apps/web/hooks/domains/session/session-input-mode.ts",
    "apps/web/hooks/domains/session/use-queue-admission.ts",
    "apps/web/hooks/domains/session/use-queue-send-now.test.ts",
    "apps/web/hooks/domains/session/use-queue-types.ts",
    "apps/web/hooks/use-message-handler.test.ts",
    "apps/web/hooks/use-message-handler.ts",
    "apps/web/lib/keyboard/constants.ts",
    "apps/web/lib/keyboard/shortcut-overrides.test.ts",
    "apps/web/lib/keyboard/shortcut-overrides.ts",
    "apps/web/lib/queue-mutation-error.ts",
    "apps/web/src/locales/en/chat.json",
    "apps/web/src/locales/en/settings.json",
    "apps/web/src/locales/fr/chat.json",
    "apps/web/src/locales/fr/settings.json",
    "apps/web/src/locales/ja/chat.json",
    "apps/web/src/locales/ja/settings.json",
    "apps/web/src/locales/ko/chat.json",
    "apps/web/src/locales/ko/settings.json",
    "apps/web/src/locales/pseudo/chat.json",
    "apps/web/src/locales/pseudo/settings.json",
    "apps/web/src/locales/pt-pt/chat.json",
    "apps/web/src/locales/pt-pt/settings.json",
    "apps/web/src/locales/zh-cn/chat.json",
    "apps/web/src/locales/zh-cn/settings.json",
    "apps/web/src/locales/zh-hk/chat.json",
    "apps/web/src/locales/zh-hk/settings.json",
    "apps/web/src/locales/zh-tw/chat.json",
    "apps/web/src/locales/zh-tw/settings.json",
    "docs/public/coordination.md",
    "docs/public/sessions-and-review.md"
  ],
  "scenarios": [
    {
      "id": "safe-delivery",
      "ac": [
        "AC-UI-COMPOSER-SEND-NOW-001.3",
        "AC-UI-COMPOSER-SEND-NOW-001.5",
        "AC-UI-COMPOSER-SEND-NOW-001.6"
      ],
      "owner": "01-composer-send-now",
      "setup": "Sessions that run, are idle, start, wait for an answer, are being cancelled or work in the background. A queue that accepts or refuses the message, and a replacement that succeeds, is refused, or comes after ordinary delivery.",
      "action": "Submit a draft with Send now.",
      "expected": "Only a replaceable turn is replaced, with the entry the queue named. A refused replacement keeps the message queued and says so. A refused admission leaves the turn alone.",
      "check": "Run the web tests of the message handler, the queue hooks, the input area and the composer hooks.",
      "surfaces": []
    },
    {
      "id": "menu-and-key",
      "ac": [
        "AC-UI-COMPOSER-SEND-NOW-001.1",
        "AC-UI-COMPOSER-SEND-NOW-001.2",
        "AC-UI-COMPOSER-SEND-NOW-001.4",
        "AC-UI-COMPOSER-SEND-NOW-001.7",
        "AC-UI-COMPOSER-SEND-NOW-001.8"
      ],
      "owner": "01-composer-send-now",
      "setup": "The send button on a fine pointer and on touch, with and without a turn to replace, and the editor with both submit keys.",
      "action": "Hover, click, hold, press the arrow keys and the shortcut, and record other shortcuts.",
      "expected": "UI-01. Normal sends stay queued while a turn runs. The menu opens only for a moving pointer, a long press or an arrow key, stays off the button in a narrow mouse window, takes no focus on hover, and never swallows a normal click. The shortcut follows its setting and never takes the submit key.",
      "check": "Run the web tests of the menu, the toolbar, the editor and the shortcut settings, with typecheck, lint and locale checks.",
      "surfaces": []
    },
    {
      "id": "correct-a-running-agent",
      "ac": [
        "AC-UI-COMPOSER-SEND-NOW-001.1",
        "AC-UI-COMPOSER-SEND-NOW-001.2",
        "AC-UI-COMPOSER-SEND-NOW-001.3",
        "AC-UI-COMPOSER-SEND-NOW-001.4",
        "AC-UI-COMPOSER-SEND-NOW-001.5",
        "AC-UI-COMPOSER-SEND-NOW-001.6",
        "AC-UI-COMPOSER-SEND-NOW-001.7",
        "AC-UI-COMPOSER-SEND-NOW-001.8"
      ],
      "owner": "01-composer-send-now",
      "setup": "A turn that works for 90 seconds, one queued message, an image attachment, and an emulated phone.",
      "action": "Queue with a click, then send now from the menu, with the arrow keys and with the shortcut under both submit keys. Repeat in a mouse window narrower than 640px. Refuse the replacement once.",
      "expected": "UI-01 and UI-02 are shown. The new message starts the next turn long before the first one would have ended, and the queued message follows. After a refusal the message is in the queue and a notice says so.",
      "check": "Run composer-send-now.spec.ts, mobile-composer-send-now.spec.ts, mid-turn-steering.spec.ts and keyboard-shortcuts.spec.ts, with the existing queue, focus and IME tests as controls. Inspect the captures against UI-01 and UI-02 and the shared UI review.",
      "surfaces": [
        "desktop/send-menu",
        "phone/send-menu"
      ]
    }
  ]
}
```

## Verification

The CI follow-up uses a switch for the existing dispatch branches while preserving their
order. Verify the affected handler with the `TestWsSendNow` cases and changed-file Go lint.

Run from the repository root.

```bash
pnpm --dir apps install --frozen-lockfile
(cd apps/web && TZ=UTC pnpm exec vitest run --maxWorkers=3 components/task/chat components/task/task-chat-panel components/task/workflow-move components/quick-chat components/runs components/settings/keyboard components/keyboard hooks/domains/session hooks/domains/comments hooks/domains/kanban hooks/use-message-handler lib/keyboard lib/plugins lib/api/domains/queue app/office/tasks)
(cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/chat/composer-send-now.spec.ts -- --retries=0)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/chat/mobile-composer-send-now.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project chromium e2e/tests/chat/message-queue.spec.ts e2e/tests/chat/mid-turn-steering.spec.ts e2e/tests/settings/keyboard-shortcuts.spec.ts e2e/tests/chat/composer-focus-after-send.spec.ts e2e/tests/chat/composer-ime-submit.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/chat/mobile-message-queue-management.spec.ts e2e/tests/chat/mobile-composer-focus-after-send.spec.ts e2e/tests/kanban/mobile-card-archive-confirmation.spec.ts e2e/tests/git/mobile-local-base-operations.spec.ts -- --retries=0)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- The files in the scenario inputs.

## Dependencies

None.

## Risks

- The two steps are two requests. The first one is durable, so the worst outcome is an
  ordinary queued message.

## Parallelism

`sequential`

## Inputs

- [Requirement](../../specs/ui/requirements/composer-send-now.md) and
  [design](../../specs/ui/system-design/composer-send-now.md).
- [Send Queued Messages Now](../../specs/ui/requirements/message-queue-send-now.md): what replacing a turn means.
- `apps/web/components/task/workflow-move-proceed-button.tsx`: the pattern for hover and long press.

## Results

```json
[
  {
    "id": "safe-delivery",
    "attempt": 1,
    "revision": "0091f89de, then line breaks in globals.css",
    "digest": "aa41483562f1dd194570b38773299e183747738ac0eb31d050b66e43504d0442",
    "command": "cd apps/web && TZ=UTC pnpm exec vitest run --maxWorkers=3 components/task/chat components/task/task-chat-panel components/task/workflow-move components/quick-chat components/runs components/settings/keyboard components/keyboard hooks/domains/session hooks/domains/comments hooks/domains/kanban hooks/use-message-handler lib/keyboard lib/plugins lib/api/domains/queue app/office/tasks",
    "observed": "6,713 web tests passed, among them the cases for every session state, the order of the two requests, a refused replacement, a refused admission and ordinary delivery winning the race. The last change only re-wraps two selectors: the built stylesheets are byte-identical.",
    "evidence": [
      "~/.cache/kdev-control/runs/composer-send-now/a4/unit.log",
      "~/.cache/kdev-control/runs/composer-send-now/a4/css-before.sha256",
      "~/.cache/kdev-control/runs/composer-send-now/a4/css-after.sha256"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/composer-send-now/a4/unit.log": "26eeffbf86076036b62a66a630ceda74758f1516780f0a9e1995cedc74951f98",
      "~/.cache/kdev-control/runs/composer-send-now/a4/css-before.sha256": "ff200b6fbaad663ee57df6b180fec87d54bf1e7a51477e7b4a218fc2a01a5f05",
      "~/.cache/kdev-control/runs/composer-send-now/a4/css-after.sha256": "ff200b6fbaad663ee57df6b180fec87d54bf1e7a51477e7b4a218fc2a01a5f05"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "menu-and-key",
    "attempt": 1,
    "revision": "0091f89de, then line breaks in globals.css",
    "digest": "aa41483562f1dd194570b38773299e183747738ac0eb31d050b66e43504d0442",
    "command": "cd apps/web && TZ=UTC pnpm exec vitest run --maxWorkers=3 components/task/chat components/task/task-chat-panel components/task/workflow-move components/quick-chat components/runs components/settings/keyboard components/keyboard hooks/domains/session hooks/domains/comments hooks/domains/kanban hooks/use-message-handler lib/keyboard lib/plugins lib/api/domains/queue app/office/tasks\ncd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check",
    "observed": "6,713 web tests passed, among them the menu on mouse and touch, the arrow keys and the shortcut under both submit keys. Typecheck, lint and locale checks passed. The last change only re-wraps two selectors: the built stylesheets are byte-identical.",
    "evidence": [
      "~/.cache/kdev-control/runs/composer-send-now/a4/unit.log",
      "~/.cache/kdev-control/runs/composer-send-now/a4/typecheck.log",
      "~/.cache/kdev-control/runs/composer-send-now/a4/lint.log",
      "~/.cache/kdev-control/runs/composer-send-now/a4/i18n.log",
      "~/.cache/kdev-control/runs/composer-send-now/a4/css-before.sha256",
      "~/.cache/kdev-control/runs/composer-send-now/a4/css-after.sha256"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/composer-send-now/a4/unit.log": "26eeffbf86076036b62a66a630ceda74758f1516780f0a9e1995cedc74951f98",
      "~/.cache/kdev-control/runs/composer-send-now/a4/typecheck.log": "ffa5638df22a182d992e9c08f078e694de6938618165e5163c14beac2825b85c",
      "~/.cache/kdev-control/runs/composer-send-now/a4/lint.log": "19c7b46ce30f2dd6ffee33a6cf04f0707aa50e503a58e051a614ffe55b023a04",
      "~/.cache/kdev-control/runs/composer-send-now/a4/i18n.log": "33080d58d2276f1680d460790a96f0d577a567d077123a8432bc525fd261d189",
      "~/.cache/kdev-control/runs/composer-send-now/a4/css-before.sha256": "ff200b6fbaad663ee57df6b180fec87d54bf1e7a51477e7b4a218fc2a01a5f05",
      "~/.cache/kdev-control/runs/composer-send-now/a4/css-after.sha256": "ff200b6fbaad663ee57df6b180fec87d54bf1e7a51477e7b4a218fc2a01a5f05"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "correct-a-running-agent",
    "attempt": 1,
    "revision": "34dd40079",
    "digest": "44153a6bc91497aa5facb39383e29e82000bd29e9ba018849efb18ff2ba6ce7f",
    "command": "cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/chat/composer-send-now.spec.ts -- --retries=0",
    "observed": "The browser tests passed, but by hand in a mouse window 600px wide the menu opened as a bottom sheet over the send button, and a click at the button chose Send now, which stopped the agent. The new test for it failed.",
    "evidence": [
      "~/.cache/kdev-control/runs/composer-send-now/a3/narrow-before-fix.log",
      "~/.cache/kdev-control/runs/composer-send-now/a3/hand/narrow.cjs",
      "~/.cache/kdev-control/runs/composer-send-now/a3/hand/narrow-600.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/composer-send-now/a3/narrow-before-fix.log": "a21bfcc9a915b0ffab8a34c00b6f2e315400f89a1b8c3bcc34f32b10e51c9360",
      "~/.cache/kdev-control/runs/composer-send-now/a3/hand/narrow.cjs": "cc5226f5f01415ac34805c1285257a63866dd5eec0163e4330ae8b074348b257",
      "~/.cache/kdev-control/runs/composer-send-now/a3/hand/narrow-600.png": "92afbb5dbcc3a4a7a81173d5bf7ce46c1cf7582b3026ab1314acabca08cf0edf"
    },
    "verdict": "fail",
    "review": {}
  },
  {
    "id": "correct-a-running-agent",
    "attempt": 2,
    "revision": "0091f89de, then line breaks in globals.css",
    "digest": "aa41483562f1dd194570b38773299e183747738ac0eb31d050b66e43504d0442",
    "command": "cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/chat/composer-send-now.spec.ts -- --retries=0\ncd apps/web && pnpm e2e:run --host --reuse-build --project chromium e2e/tests/chat/composer-send-now.spec.ts -- --retries=0 --repeat-each=5 --grep hovering\ncd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/chat/mobile-composer-send-now.spec.ts -- --retries=0\ncd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project chromium e2e/tests/chat/message-queue.spec.ts e2e/tests/chat/mid-turn-steering.spec.ts e2e/tests/settings/keyboard-shortcuts.spec.ts e2e/tests/chat/composer-focus-after-send.spec.ts e2e/tests/chat/composer-ime-submit.spec.ts -- --retries=0\ncd apps/web && pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/chat/mobile-message-queue-management.spec.ts e2e/tests/chat/mobile-composer-focus-after-send.spec.ts e2e/tests/kanban/mobile-card-archive-confirmation.spec.ts e2e/tests/git/mobile-local-base-operations.spec.ts -- --retries=0",
    "observed": "Seven new browser tests passed, six on desktop and one on the emulated phone, the hover test five more times, and the controls: 43 on desktop and 15 on the phone. By hand on desktop, tablet and phone, light and dark, with the keyboard alone, in Quick Chat, in plan mode, with a file, with comments on a reply and on the plan, with a changed shortcut, with a pending question, in four other languages, from two tabs and with mid-turn steering on, the choices did what they say. A second message sent in the moment between the stopped turn and the new one stayed in the composer with a notice, or its letters were lost while the composer was locked, as with any send. The last change only re-wraps two selectors: the built stylesheets are byte-identical.",
    "evidence": [
      "~/.cache/kdev-control/runs/composer-send-now/a4/e2e-desktop.log",
      "~/.cache/kdev-control/runs/composer-send-now/a4/e2e-repeat.log",
      "~/.cache/kdev-control/runs/composer-send-now/a4/e2e-phone.log",
      "~/.cache/kdev-control/runs/composer-send-now/a4/control-desktop.log",
      "~/.cache/kdev-control/runs/composer-send-now/a4/control-phone.log",
      "~/.cache/kdev-control/runs/composer-send-now/a4/hand/final.log",
      "~/.cache/kdev-control/runs/composer-send-now/a4/hand/steer.log",
      "~/.cache/kdev-control/runs/composer-send-now/a4/hand/rest.log",
      "~/.cache/kdev-control/runs/composer-send-now/a4/css-before.sha256",
      "~/.cache/kdev-control/runs/composer-send-now/a4/css-after.sha256",
      "~/.cache/kdev-control/runs/composer-send-now/a4/final-desktop.log",
      "~/.cache/kdev-control/runs/composer-send-now/a4/final-phone.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/composer-send-now/a4/e2e-desktop.log": "668bcf811deffab6646c0e802d0ba2e4333990a4adccad5cf14d899b85ea5d73",
      "~/.cache/kdev-control/runs/composer-send-now/a4/e2e-repeat.log": "d62091eed07a586cf11b2da1ea7add508e0f37e050da988616f6610a0b41a228",
      "~/.cache/kdev-control/runs/composer-send-now/a4/e2e-phone.log": "40da7a648f6b571b904743eb2f46f94e55bc82994879116838d4617f02348dcb",
      "~/.cache/kdev-control/runs/composer-send-now/a4/control-desktop.log": "e58d6a08cea038897822a06f5ec0eeb2ce446ff15e61f56d41e09f92cc1f6d9b",
      "~/.cache/kdev-control/runs/composer-send-now/a4/control-phone.log": "d266d8bfe79e9b6301a26af02067f56ad2a71b8d43eb48e359b7953ac2a98cdf",
      "~/.cache/kdev-control/runs/composer-send-now/a4/hand/final.log": "58cf782a2c8f5f7f60e078f02f50d7386a2fc602c3435cfe9dade2a0386fc96a",
      "~/.cache/kdev-control/runs/composer-send-now/a4/hand/steer.log": "341950220d8b939ebfdba0e54bd7bb04a25b03399e48145f347163e46e5d06ba",
      "~/.cache/kdev-control/runs/composer-send-now/a4/hand/rest.log": "3456781e89dd44c4be4abebd66f85dc107b44d4d51f3fcbe5b5bf4eb6a1f70c2",
      "~/.cache/kdev-control/runs/composer-send-now/a4/desktop.png": "460a51d44f2d96b6f39d0e900d69d6ef42ba761cfb9a978058eaff4d1baa953e",
      "~/.cache/kdev-control/runs/composer-send-now/a4/phone.png": "3d419313c5a71add3cfba710e5cfbd2c8181c6aca6ac3e1b3497fdf5dbb60cde",
      "~/.cache/kdev-control/runs/composer-send-now/a4/css-before.sha256": "ff200b6fbaad663ee57df6b180fec87d54bf1e7a51477e7b4a218fc2a01a5f05",
      "~/.cache/kdev-control/runs/composer-send-now/a4/css-after.sha256": "ff200b6fbaad663ee57df6b180fec87d54bf1e7a51477e7b4a218fc2a01a5f05",
      "~/.cache/kdev-control/runs/composer-send-now/a4/final-desktop.log": "21ed9e06c072a378b6661dc945087028e7b863e66e6d358b3b1003e7ced6c284",
      "~/.cache/kdev-control/runs/composer-send-now/a4/final-phone.log": "e952ba2e93b481f32115eb05d01e98a2b4a0d33d53bfb9b0a7cb1671b87795c6"
    },
    "verdict": "pass",
    "review": {
      "desktop/send-menu": {
        "capture": "~/.cache/kdev-control/runs/composer-send-now/a4/desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Two entries, each with one line that says what happens and its keys.",
        "visual_verdict": "pass",
        "visual": "The menu stands above the send button, aligned with its right edge, and leaves the draft readable."
      },
      "phone/send-menu": {
        "capture": "~/.cache/kdev-control/runs/composer-send-now/a4/phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same two entries without key hints, in the bottom sheet that other menus use.",
        "visual_verdict": "pass",
        "visual": "Full-width rows over a dimmed page. The row under the finger keeps a light highlight after release, which chooses nothing."
      }
    },
    "resolution": "The menu now stays at the button when a mouse opens it (0091f89de), with a browser test at 600px. Tried again at 600px and 420px: the menu stands above the button and a click queues. The phone keeps its sheet."
  },
  {
    "id": "safe-delivery",
    "attempt": 2,
    "revision": "797a6260f",
    "digest": "ed687775ac0fd1a90eb35b005016d42bc7c083070724b27a6a6f64acfc99fa39",
    "command": "cd apps/web && TZ=UTC pnpm exec vitest run --maxWorkers=3 components/task/chat components/task/task-chat-panel components/task/workflow-move components/quick-chat components/runs components/settings/keyboard components/keyboard hooks/domains/session hooks/domains/comments hooks/domains/kanban hooks/use-message-handler lib/keyboard lib/plugins lib/api/domains/queue app/office/tasks",
    "observed": "6,728 web tests passed, among them a send fenced to the turn seen at submit time, and a failed send that warns when the queue cannot be read and stays quiet when the server no longer holds the message. The server's Send Now tests passed, as did the document checks.",
    "evidence": [
      "~/.cache/kdev-control/runs/composer-send-now/a5/unit.log",
      "~/.cache/kdev-control/runs/composer-send-now/a5/go.log",
      "~/.cache/kdev-control/runs/composer-send-now/a5/docs-gates.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/composer-send-now/a5/unit.log": "a33492e5692447eb93f4b19fb826a05bfcf8592bef3f8f63dce5e06293fde7c5",
      "~/.cache/kdev-control/runs/composer-send-now/a5/go.log": "d83512c765b249fb91c83b34c64efbc12f6b0d775efc3de3511e028f9b4d06f3",
      "~/.cache/kdev-control/runs/composer-send-now/a5/docs-gates.log": "d7bd17142e453a966770081310e9b57db620534248bca89fed69945faa4e7a44"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "Run again after the turn fence and shortcut rules (f0b15d98d) and the review fixes that followed."
  },
  {
    "id": "menu-and-key",
    "attempt": 2,
    "revision": "797a6260f",
    "digest": "ed687775ac0fd1a90eb35b005016d42bc7c083070724b27a6a6f64acfc99fa39",
    "command": "cd apps/web && TZ=UTC pnpm exec vitest run --maxWorkers=3 components/task/chat components/task/task-chat-panel components/task/workflow-move components/quick-chat components/runs components/settings/keyboard components/keyboard hooks/domains/session hooks/domains/comments hooks/domains/kanban hooks/use-message-handler lib/keyboard lib/plugins lib/api/domains/queue app/office/tasks\ncd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check",
    "observed": "6,728 web tests passed, among them the menu on mouse and touch, a hold that outlasts the turn, and the rules for which keys can be recorded. Typecheck, lint and locale checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/composer-send-now/a5/unit.log",
      "~/.cache/kdev-control/runs/composer-send-now/a5/static.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/composer-send-now/a5/unit.log": "a33492e5692447eb93f4b19fb826a05bfcf8592bef3f8f63dce5e06293fde7c5",
      "~/.cache/kdev-control/runs/composer-send-now/a5/static.log": "4a9992e0f3df6d10e988cbd5fa289af48ad7c15078a838257bebbfc36c347b6a"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "Run again after the turn fence and shortcut rules (f0b15d98d) and the review fixes that followed."
  },
  {
    "id": "correct-a-running-agent",
    "attempt": 3,
    "revision": "797a6260f",
    "digest": "ed687775ac0fd1a90eb35b005016d42bc7c083070724b27a6a6f64acfc99fa39",
    "command": "cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/chat/composer-send-now.spec.ts -- --retries=0\ncd apps/web && pnpm e2e:run --host --reuse-build --project chromium e2e/tests/chat/composer-send-now.spec.ts -- --retries=0 --repeat-each=5 --grep hovering\ncd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/chat/mobile-composer-send-now.spec.ts -- --retries=0\ncd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project chromium e2e/tests/chat/message-queue.spec.ts e2e/tests/chat/mid-turn-steering.spec.ts e2e/tests/settings/keyboard-shortcuts.spec.ts e2e/tests/chat/composer-focus-after-send.spec.ts e2e/tests/chat/composer-ime-submit.spec.ts -- --retries=0\ncd apps/web && pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/chat/mobile-message-queue-management.spec.ts e2e/tests/chat/mobile-composer-focus-after-send.spec.ts e2e/tests/kanban/mobile-card-archive-confirmation.spec.ts e2e/tests/git/mobile-local-base-operations.spec.ts -- --retries=0",
    "observed": "Seven browser tests of this change passed, six on desktop and one on the emulated phone, and the queue, shortcut, focus, IME and running-input tests as controls. One control, Send Now interrupts a running FIFO turn, failed once in the first run and then passed three times in a row. Delivery into the running turn no longer exists, so that case was dropped. No new test by hand.",
    "evidence": [
      "~/.cache/kdev-control/runs/composer-send-now/a5/final-desktop.log",
      "~/.cache/kdev-control/runs/composer-send-now/a5/final-phone.log",
      "~/.cache/kdev-control/runs/composer-send-now/a5/control-desktop.log",
      "~/.cache/kdev-control/runs/composer-send-now/a5/e2e-running-input.log",
      "~/.cache/kdev-control/runs/composer-send-now/a5/e2e-phone.log",
      "~/.cache/kdev-control/runs/composer-send-now/a5/e2e-desktop.log",
      "~/.cache/kdev-control/runs/composer-send-now/a5/fifo.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/composer-send-now/a5/final-desktop.log": "e2c4f12746d7a0d17c01ca9a61932fa027713046848cb47cb1b63aea4ab02338",
      "~/.cache/kdev-control/runs/composer-send-now/a5/final-phone.log": "e047c7891527d3d7da010ee7788b111b5bb041344c0f0c79f71a5d62399f9ce0",
      "~/.cache/kdev-control/runs/composer-send-now/a5/control-desktop.log": "ae45550a645111885fa746968fd8487e83be7054bd3c6c469cc03fa93c5c5aee",
      "~/.cache/kdev-control/runs/composer-send-now/a5/e2e-running-input.log": "fe34d21ebcf44b107b856cab91f417d892a7e17bdd5b4caf0239105da29d4005",
      "~/.cache/kdev-control/runs/composer-send-now/a5/e2e-phone.log": "862164518da0e4949396af32711435128c8dfdd4686baf1ab0c5bd5760b4b771",
      "~/.cache/kdev-control/runs/composer-send-now/a5/e2e-desktop.log": "ad1a11971bb98ec94aeefecf0e5cd672e561e7c5036ed50232923b92213fdd8b",
      "~/.cache/kdev-control/runs/composer-send-now/a5/fifo.log": "4b403196ad74c60357866ebc2d6790ea064b7e2fcfedc2a0a7b3ead47c7b346d",
      "~/.cache/kdev-control/runs/composer-send-now/a5/desktop.png": "93ca01cf3b150ea77dd00e51fd05952a94872c2d34341c519ef60dc68bdda1d4",
      "~/.cache/kdev-control/runs/composer-send-now/a5/phone.png": "abc1e69bd92bfdaa2ce64cbce324b3fe39a02a70651451ee30455cc2f6b3db60"
    },
    "verdict": "pass",
    "review": {
      "desktop/send-menu": {
        "capture": "~/.cache/kdev-control/runs/composer-send-now/a5/desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Two entries, each with one line that says what happens and its keys.",
        "visual_verdict": "pass",
        "visual": "The menu stands above the send button and leaves the draft readable."
      },
      "phone/send-menu": {
        "capture": "~/.cache/kdev-control/runs/composer-send-now/a5/phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same two entries in the bottom sheet that other menus use.",
        "visual_verdict": "pass",
        "visual": "Full-width rows over a dimmed page. The row under the finger keeps a light highlight, which chooses nothing."
      }
    },
    "resolution": "Run again after the turn fence and shortcut rules (f0b15d98d) and the review fixes that followed."
  }
]
```
