---
status: active
system: ui
created: 2026-12-31
owners:
  - kandev
---

# Send Now from the Composer Requirements

## Overview

While an agent works, the composer puts a message into the queue. Sending it at once
takes a second step: find its row in the queue and select **Send Now** there. Someone
who corrects a running agent needs that choice where they write.

This document owns the choice in the composer. [Send Queued Messages Now](message-queue-send-now.md)
owns what replacing a turn means, and [queue admission](../../tasks/requirements/queue-admission.md)
owns how a message enters the queue.

## Terms

- **Replaceable turn:** a foreground turn that is running, is not already being
  cancelled, and whose session does not hold back queued messages, for example for a
  pending question or a recovery.

## Requirements

### REQ-UI-COMPOSER-SEND-NOW-001: Send a message at once while the agent works

As a person who follows a running agent, I want to stop it with my message in one
step, so that a correction does not wait behind work that is already wrong.

#### Acceptance criteria

- **AC-UI-COMPOSER-SEND-NOW-001.1:** When the draft can be sent and a replaceable turn
  is running, hovering over the send button with a mouse, holding it on a touch screen,
  or pressing an up or down arrow key on it shall open a menu with two choices: add to
  the queue, and **Send now**. Each choice shall say in a few words what happens to the
  running turn.
- **AC-UI-COMPOSER-SEND-NOW-001.2:** A normal click, tap or the submit key shall do what
  it does without the menu, also while the menu is open. The menu shall not cover the
  button, and it shall not open for a pointer that rests on the button while a person types.
- **AC-UI-COMPOSER-SEND-NOW-001.3:** When a person chooses **Send now**, the system shall
  stop the running turn and start a new one with that message, including its attachments,
  comments, references, context and plan mode. Messages that were already queued shall
  stay queued and run afterwards in their order, except those that Auto-merge joins with
  this message.
- **AC-UI-COMPOSER-SEND-NOW-001.4:** Ctrl+Shift+Enter, or Cmd+Shift+Enter on macOS, in the
  composer shall do the same as **Send now** with either Message Submit Key. The shortcut
  shall be listed and changeable with the other keyboard shortcuts, and the menu shall
  show the current one. A shortcut recorded over the active submit key shall leave that
  key to the ordinary send.
- **AC-UI-COMPOSER-SEND-NOW-001.5:** The queue shall hold the message before the running
  turn is stopped. If another turn becomes active before replacement starts, the message
  shall stay in the queue, that turn shall not be affected, and the person shall see that
  the message is still queued and why. If ordinary delivery takes the entry after the old
  turn ends, the message shall count as sent. When the queue refuses the message, the turn
  shall continue and the draft shall stay in the composer.
- **AC-UI-COMPOSER-SEND-NOW-001.6:** Without a replaceable turn there shall be no menu, and
  the shortcut shall do what the submit key does. This includes an idle or starting
  session, background work, a pending question, and a composer whose host delivers
  messages itself.
- **AC-UI-COMPOSER-SEND-NOW-001.7:** A normal send while a replaceable turn is running
  shall add the message to the queue. The menu shall describe this choice as queueing;
  **Send now** shall replace the active turn.
- **AC-UI-COMPOSER-SEND-NOW-001.8:** Opening the menu by hovering shall leave the focus in
  the draft. On a phone the choices shall be at least 44 CSS pixels high and stay inside
  the screen. Plugin decorations of the send button shall keep their place and props.

## Out of scope

- What replacing a turn does to the workflow step, the queue and Auto-run.
- Delivery of a composer message into the running turn. Other steering controls are outside
  this change.
- Remembering **Send now** as the default of the button.

## Related

- [System design](../system-design/composer-send-now.md)
- [Implementation plan](../../../plans/composer-send-now/plan.md)
