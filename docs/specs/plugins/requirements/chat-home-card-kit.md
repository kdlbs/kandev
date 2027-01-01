---
status: draft
system: plugins
created: 2026-12-31
owners:
  - kandev
---

# Cards that act, take input and remember

## Overview

A person should open an empty Kandev and build what they need by chatting. Cards can only show data today. They need a few building blocks to act on tasks, take input and keep what was entered. This amends [live views from chat](chat-plugins.md), whose task recipe is read-only, and keeps [several cards](chat-home-cards.md) and [card pages](chat-home-card-pages.md).

## Requirements

### REQ-PLUGINS-CARDKIT-001: Act on tasks

#### Acceptance criteria

- **AC-PLUGINS-CARDKIT-001.1:** A card shall create a task with a title and optionally a prompt, workflow and step, and move a task to a named step, using the viewer's permissions and the existing task APIs. It shall show pending, success and error states, and work in a workspace with no tasks.
- **AC-PLUGINS-CARDKIT-001.2:** A card shall change tasks only from a person's click or submit, and only once it is live.
- **AC-PLUGINS-CARDKIT-001.3:** Allow shall name in plain words each thing the card may do. A later version that needs more shall ask again while the live version stays. One that needs the same or less shall not ask. No action asks again.

### REQ-PLUGINS-CARDKIT-002: Input, memory and display

#### Acceptance criteria

- **AC-PLUGINS-CARDKIT-002.1:** A card shall keep local state and offer labelled text, multi-line, number, checkbox, select, button and form controls, plus progress, list row and empty state, using the Kandev UI kit on desktop and phone.
- **AC-PLUGINS-CARDKIT-002.2:** A card shall save small JSON values of its own, at most 32 keys and 32 KiB in total. They shall survive reload and edits, stay with a removed card for its Undo, go when the card is gone, and appear in other open tabs. A failed or too large save shall be shown and shall not lose what is on screen.

### REQ-PLUGINS-CARDKIT-003: The agent can use it

#### Acceptance criteria

- **AC-PLUGINS-CARDKIT-003.1:** One card shall be able to use every building block. The agent shall receive the types with a draft, and working examples for status, task list, task board, to-do, notes and summary. Tool descriptions shall not grow.
- **AC-PLUGINS-CARDKIT-003.2:** Existing cards, drafts and approvals shall keep working unchanged.
- **AC-PLUGINS-CARDKIT-003.3:** By default, one create call shall create, check and apply a selected starter; it may instead receive the complete view source. A `draftOnly` option shall preserve the draft-only create and check flow, and `apply_home_card_kandev` shall remain available for those drafts.
- **AC-PLUGINS-CARDKIT-003.4:** A clean check shall apply the exact checked revision unless `draftOnly` is true. The server shall capture the per-card revision before an automatic check and preserve it in the check receipt; Apply shall reject a changed card under the journal lock. A removed card shall never be auto-applied. Create and check results shall report `live`, `needs_allow`, `waiting_for_window` or `not_on_home` with one next step. List shall report publication state and an optional action next per card, with a neutral top-level next. Checker diagnostics shall remain located.
- **AC-PLUGINS-CARDKIT-003.5:** Questions asking which, how many or to show a list shall receive a chat answer. Only something the user wants to keep and use shall become a Home card.

## Out of scope

Starting or messaging agents, deleting or editing tasks, network requests, timers, raw styling, sharing saved data between cards and a sandbox. Card code stays trusted code; Allow describes what a checked card can do.
