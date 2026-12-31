---
created: 2026-12-31
status: implemented
requirements:
  - REQ-UI-COMPOSER-SEND-NOW-001
system_design:
  - ../../specs/ui/system-design/composer-send-now.md
legacy_specs: []
---

# Implementation Plan: Send now from the composer

## Overview

Add [#6522](https://github.com/kdlbs/kandev/issues/6522). While an agent works, the send
button queues the message. Stopping the agent with it takes a second step on the queue row.
Offer [both choices where the message is written](../../specs/ui/requirements/composer-send-now.md#req-ui-composer-send-now-001-send-a-message-at-once-while-the-agent-works),
in a menu on the send button and with a shortcut, in one vertical change of the web client.

## Scope

### In scope

- The menu on the send button of every composer, for mouse, touch and keyboard.
- The shortcut **Send Message Now**, its settings row and its display in the menu.
- Queue admission followed by turn-fenced replacement, with feedback when the second step
  fails or the active turn changes.
- Texts in every supported locale and paragraphs in the public docs.

### Out of scope

- Queue storage and replacement rules. The existing queue operation owns these rules.
- Delivery of composer messages into the running turn.
- The queue rows and their **Send Now**.

## Technical approach

**Delivery.** The composer payload gets `sendNow`. `useMessageHandler` admits such a message
to the queue while a turn can be replaced. `useQueueAdmissionAction` then sends the entry that
the server named, through `message.queue.send_now`, with the turn id captured at submit time.
The backend checks this id before replacement and again under the cancellation guard. The
draft is settled by admission, so a failed second step leaves a queued entry and a notice if
the entry is still pending; normal queue delivery can win if the old turn ends first.

**Availability.** `hasReplaceableTurn` reads the session. `ChatInputArea` also requires the
active turn id and applies the rule that already disables **Send Now** on queue rows. It
leaves out hosts with their own delivery.

**Menu.** `send-options-menu.tsx` combines the shared dropdown menu with the hover and
long-press helpers of the button that moves a task to the next step. The button keeps its
click, and its plugin decoration keeps its place.

**Shortcut.** `SEND_NOW` joins the configurable shortcuts. The editor plugin that catches
Ctrl/Cmd+Enter handles it, so it also works during IME composition. The recorder, stored
override reader and keymap reject printable shortcuts that could submit while the person types.

## ASCII UI preview

UI-01. Desktop, a turn is running, the pointer is on the send button. Covers
AC-UI-COMPOSER-SEND-NOW-001.1, AC-UI-COMPOSER-SEND-NOW-001.2 and AC-UI-COMPOSER-SEND-NOW-001.4.

```text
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
```

UI-02. Phone, after holding the send button. A bottom sheet over the dimmed page. Covers
AC-UI-COMPOSER-SEND-NOW-001.1 and AC-UI-COMPOSER-SEND-NOW-001.8.

```text
 +------------------------------------+
 | (o) Add to queue                   |
 |     Runs after the current turn.   |
 | (>) Send now                       |
 |     Stops the agent and starts     |
 |     again with this message.       |
 +------------------------------------+
```

Required: the menu stands above the button and never covers it, each choice has one line
that says what happens to the running turn, and rows on a phone are at least 44px high.

## Tests

| Criterion | Evidence |
| --- | --- |
| 001.1, 001.2, 001.7 | `send-options-menu.test.tsx`, `use-message-handler.test.ts` |
| 001.3 | `use-message-handler.test.ts`, `use-queue-send-now.test.ts` |
| 001.4 | `use-tiptap-editor.test.ts`, `shortcut-overrides.test.ts` |
| 001.5 | `use-queue-send-now.test.ts` |
| 001.6 | `use-message-handler.test.ts`, `chat-input-area.test.tsx`, `use-chat-input-container.test.ts` |
| 001.8 | `send-options-menu.test.tsx` for the focus, `chat-input-toolbar.test.tsx` for the decoration slot |

## E2E tests

| Criterion | Test |
| --- | --- |
| 001.1 to 001.6 | `composer-send-now.spec.ts` (`chromium`) |
| 001.1, 001.2, 001.8 | `mobile-composer-send-now.spec.ts` (`mobile-chrome`) |
| 001.4 | `keyboard-shortcuts.spec.ts` (`chromium`) for the settings row |
| 001.7 | `mid-turn-steering.spec.ts` (`chromium`) for queue-first delivery |

The existing queue, focus and IME tests stay as controls.

## Work orders

- [x] [Task 01: Add Send now to the composer](task-01-composer-send-now.md)

## Verification results

The results below describe the initial implementation before the latest `main` merge.
Current fixup checks are recorded in the task work order and the Kandev task plan.

- 6,713 web tests passed, with typecheck, lint and locale checks.
- Seven new browser tests passed, six on desktop and one on the emulated phone. The hover
  test passed five more times in a row.
- The existing queue, steering, shortcut, focus, IME and phone menu tests passed as
  controls: 43 on desktop and 15 on the emulated phone.
- A test by hand found that in a mouse window narrower than 640px the menu opened as a
  bottom sheet over the send button, so a click there chose from the menu. The menu now
  stays at the button, and a browser test covers it.

## Risks

- A menu that opens on hover can get in the way. It opens above the button, takes no focus,
  and needs pointer movement, so it does not open while a person types.
- A follow-up sent in the moment between the stopped turn and its replacement is refused, as
  it is today after **Send Now** on a queue row. The text stays in the composer.
