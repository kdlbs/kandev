---
status: draft
system: plugins
created: 2026-12-31
owners:
  - kandev
---

# Cards that act, take input and remember

## Overview

A person should open an empty Kandev and build what they need by chatting.
Cards can show task data, act on tasks after a person's click, take input and
keep what was entered. This extends [live views from chat](chat-plugins.md)
and applies to [several cards](chat-home-cards.md) and [card pages](chat-home-card-pages.md).

## Requirements

### REQ-PLUGINS-CARDKIT-001: Act on tasks

#### Acceptance criteria

- **AC-PLUGINS-CARDKIT-001.1:** A card shall create a task with a title and optionally a prompt, workflow and step, and move a task to a named step, using the viewer's permissions and the existing task APIs. It shall show pending, success and error states, and work in a workspace with no tasks.
- **AC-PLUGINS-CARDKIT-001.2:** A card shall change tasks only from a person's click or submit, and only once it is live.
- **AC-PLUGINS-CARDKIT-001.3:** Allow shall name in plain words each thing the card may do. A later version that needs more shall ask again while the live version stays. One that needs the same or less shall not ask. No action asks again.
- **AC-PLUGINS-CARDKIT-001.4:** A card may send a message only to the chat that created it, through a user-clicked action. Sending shall require the live card's `chat.send` approval, reject empty text and text over 2,000 characters, and report a missing, busy or rate-limited chat. A card shall wait at least ten seconds between successful sends.

### REQ-PLUGINS-CARDKIT-002: Input, memory and display

#### Acceptance criteria

- **AC-PLUGINS-CARDKIT-002.1:** A card shall keep local state and offer labelled text, multi-line, number, date, checkbox, select, switch, button, confirmation, and form controls, plus progress, list, chart, table, tabs, and empty state, using the Kandev UI kit on desktop and phone.
- **AC-PLUGINS-CARDKIT-002.2:** A card shall save JSON values of its own, at most 32 keys and 256 KiB of values in total. They shall survive reload and edits, stay with a removed card for its Undo, go when the card is deleted, and appear in other open tabs. A failed or too large save shall be shown and shall not lose what is on screen.
- **AC-PLUGINS-CARDKIT-002.3:** A card shall render safe Markdown with raw HTML and images disabled. A card shall be able to import local CSV, JSON, TXT, or Markdown text files up to 256 KiB without uploading them, download text, CSV, or JSON files up to 1 MiB, and copy up to 128 KiB of plain text. Rejected types, oversized files or text, and failed reads, downloads, or copies shall produce a user-visible error.

### REQ-PLUGINS-CARDKIT-003: The agent can use it

#### Acceptance criteria

- **AC-PLUGINS-CARDKIT-003.1:** One card shall be able to use every building block. The agent shall receive the types with a draft, and working examples for status, task list, task board, to-do, notes and summary. Tool descriptions shall not grow.
- **AC-PLUGINS-CARDKIT-003.2:** Existing cards, drafts and approvals shall keep working unchanged.
- **AC-PLUGINS-CARDKIT-003.3:** By default, one create call shall create, check and apply a selected starter; it may instead receive the complete view source. A `draftOnly` option shall preserve the draft-only create and check flow, and `apply_home_card_kandev` shall remain available for those drafts.
- **AC-PLUGINS-CARDKIT-003.4:** A clean check shall apply the exact checked revision unless `draftOnly` is true. The server shall capture the per-card revision before an automatic check and preserve it in the check receipt; Apply shall reject a changed card under the journal lock. A removed card shall never be auto-applied. Create and check results shall report `live`, `needs_allow`, `waiting_for_window` or `not_on_home` with one next step. List shall report publication state and an optional action next per card, with a neutral top-level next. Checker diagnostics shall remain located.
- **AC-PLUGINS-CARDKIT-003.5:** Questions asking which, how many or to show a list shall receive a chat answer. Only something the user wants to keep and use shall become a Home card.

## Out of scope

Starting agents directly, messaging any chat other than the one that made the card, deleting or editing tasks, arbitrary network requests, raw timers, raw styling, sharing saved data between cards, and a sandbox are out of scope. The card may use the bounded `useInterval` and `useNow` hooks. Card code stays trusted code; Allow describes what a checked card may do.
