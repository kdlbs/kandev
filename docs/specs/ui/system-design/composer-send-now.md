---
status: current
system: ui
created: 2026-12-31
requirements:
  - REQ-UI-COMPOSER-SEND-NOW-001
owners:
  - kandev
---

# Send Now from the Composer System Design

## Boundary

The change spans the web client and backend. The client joins identified queue admission
(`message.queue.add`) with replacement of one queue entry (`message.queue.send_now`). The
second request carries the turn id that was active when the person submitted the message.
The backend compares this id before replacement and checks it again under the existing
cancellation guard. A delayed request cannot replace a successor turn.

## Availability

`hasReplaceableTurn` in `hooks/domains/session/session-input-mode.ts` reads the session
row: `RUNNING`, foreground work, no pending cancellation. `ChatInputArea` also requires an
active turn id from `turns.activeBySession`. This id fences the later replacement request.

`ChatInputArea` combines it with `blocksQueueAutoDelivery`, the rule that also disables
**Send Now** on the queue rows, and with `hostOwnsDelivery`. Office Advanced passes that
prop, because its composer posts to the comment pipeline, which cannot replace a turn.

## Delivery

```mermaid
sequenceDiagram
  participant C as Composer
  participant Q as Queue admission
  participant S as Send Now
  C->>Q: message.queue.add (client id)
  Q-->>C: entry that holds the message
  C->>C: clear the draft
  C->>S: message.queue.send_now (entry id, expected turn id)
  S->>S: compare expected turn before and under cancellation guard
  alt replaced
    S-->>C: dispatched
  else refused
    S-->>C: error, the entry stays queued
    C->>C: refresh the queue, show why
  end
```

The payload carries `sendNow` from the composer to `useMessageHandler`. The handler captures
the active turn id before it starts asynchronous admission recovery. A normal send while a
turn runs always enters the queue. For **Send now**, the handler admits the message only
when a replaceable turn exists. Attachments, comments, references, context files and plan
mode travel with the admission, so they need no second path.

`useQueueAdmissionAction` replaces the turn after the admission succeeded:

- It sends the entry id from the admission response, not the client id. Auto-merge can
  fold the message into an older entry, which then holds both.
- It sends the captured turn id as `expected_turn_id`. The backend rejects a mismatch with
  `turn_changed` and checks again under the cancellation guard. The entry stays queued if
  the old turn ended and a successor started during admission.
- It does not keep the composer or the queue operation token busy. The turn can take up to
  30 seconds to stop, and the message is already safe.
- After an error it reads the queue again. A toast says that the message is still queued
  and gives the reason, unless the server confirms that the entry is gone: ordinary
  delivery can take it when the turn ends by itself. A queue that cannot be read counts
  as still queued.

A closed browser or a lost connection between the two requests leaves an ordinary queued
message, so no step can lose it.

## Shortcut

`SEND_NOW` is a configurable shortcut. The composer's `submitModEnter` ProseMirror plugin
handles it, because that is where Ctrl/Cmd+Enter is already caught during IME composition.
It works in both submit key modes. `isSendNowKey` gives way to the active submit key, so a
colliding recording never stops a turn by accident.

## Menu

`send-options-menu.tsx` adds the menu to `SendSubmitButton`, which every composer uses.

- The button is not the menu's trigger. An inert element over it is the anchor, so clicks
  reach the button and never toggle the menu.
- `useHoverPopover` opens it for a mouse and `useWorkflowMoveLongPress` for touch, as on
  the button that moves a task to the next step. The click that ends a long press is
  swallowed once.
- Hovering opens it without modality or focus. It needs pointer movement, because the
  button also appears under a resting pointer when a person starts to type.
- The arrow keys and a long press move the focus into it, and a leaving pointer does not
  close it then. When it closes, the focus returns to where it was before.
- While the pointer is on the button, the menu replaces the tooltip, which says less.
- Below 640px the shared menu styles turn it into a bottom sheet on touch screens. With a
  mouse the menu carries `data-anchored-menu` and stays at the button, because the sheet
  would open under the pointer, over the button, and a click would choose from it.

The decoration slot stays a sibling of the button in the same positioned element.

## Verification mapping

| Acceptance criteria | Evidence |
| --- | --- |
| .1, .2, .7, .8 | `send-options-menu.test.tsx`, browser tests on desktop and phone, `chat-input-toolbar.test.tsx` for the decoration slot |
| .3 | `use-message-handler.test.ts`, browser test with an attachment and a queued message |
| .4 | `use-tiptap-editor.test.ts`, browser test with both submit keys, settings browser test |
| .5 | `use-queue-send-now.test.ts`, browser test with a refused replacement |
| .6 | `use-message-handler.test.ts`, `chat-input-area.test.tsx`, `use-chat-input-container.test.ts` |
