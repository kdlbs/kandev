---
id: "01-composer-send-now"
specification_version: 1
title: "Add Send now to the composer"
status: in_progress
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

While an agent works, let a person choose at the send button between the queue and
**Send now**, which stops the running turn and starts again with the message.

## In scope

- The payload, queue admission and replacement of the running turn, with feedback.
- The menu on the send button for mouse, touch and keyboard, and the shortcut with its settings row.
- Texts in every supported locale, and paragraphs in `docs/public/sessions-and-review.md` and
  `docs/public/coordination.md`.

## Out of scope

- Server and protocol changes, queue rules and the queue rows.
- Another default for the send button.

## Acceptance

- A click, a tap and the submit key work as before, and an idle agent shows no difference.
- **Send now** replaces the running turn with the whole message and leaves other queued messages in order.
- A message is never lost between the two steps. If the second one fails, it is in the queue and a notice says so.

## ASCII UI preview

See the [full preview](plan.md#ascii-ui-preview). UI-01 covers AC-UI-COMPOSER-SEND-NOW-001.1,
AC-UI-COMPOSER-SEND-NOW-001.2 and AC-UI-COMPOSER-SEND-NOW-001.4. UI-02
covers AC-UI-COMPOSER-SEND-NOW-001.1 and AC-UI-COMPOSER-SEND-NOW-001.8. UI-03 covers
AC-UI-COMPOSER-SEND-NOW-001.7.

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

UI-03, a click goes into the running turn
 | (>) Add to running turn            |
 |     Delivered without stopping     |
 |     the agent.                     |
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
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
      "expected": "UI-01 and UI-03. The menu opens only for a moving pointer, a long press or an arrow key, takes no focus on hover, and never swallows a normal click. The shortcut follows its setting and never takes the submit key.",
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
      "setup": "A turn that works for 90 seconds, one queued message, an image attachment, the steering toggle on, and an emulated phone.",
      "action": "Queue with a click, then send now from the menu, with the arrow keys and with the shortcut under both submit keys. Refuse the replacement once.",
      "expected": "UI-01 and UI-02 are shown. The new message starts the next turn long before the first one would have ended, and the queued message follows. After a refusal the message is in the queue and a notice says so.",
      "check": "Run composer-send-now.spec.ts, mobile-composer-send-now.spec.ts, mid-turn-steering.spec.ts and keyboard-shortcuts.spec.ts, with the existing queue, focus and IME tests as controls. Inspect the captures against UI-01, UI-02 and the shared UI review.",
      "surfaces": [
        "desktop/send-menu",
        "phone/send-menu"
      ]
    }
  ]
}
```

## Verification

Run from the repository root.

```bash
(cd apps/web && TZ=UTC pnpm exec vitest run --maxWorkers=3 components/task/chat components/task/task-chat-panel components/task/workflow-move components/quick-chat components/runs components/settings/keyboard components/keyboard hooks/domains/session hooks/domains/comments hooks/domains/kanban hooks/use-message-handler lib/keyboard lib/plugins lib/api/domains/queue app/office/tasks)
(cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/chat/composer-send-now.spec.ts -- --retries=0)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/chat/mobile-composer-send-now.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project chromium e2e/tests/chat/message-queue.spec.ts e2e/tests/chat/mid-turn-steering.spec.ts e2e/tests/settings/keyboard-shortcuts.spec.ts e2e/tests/chat/composer-focus-after-send.spec.ts e2e/tests/chat/composer-ime-submit.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/chat/mobile-message-queue-management.spec.ts e2e/tests/chat/mobile-composer-focus-after-send.spec.ts -- --retries=0)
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
[]
```
