---
status: draft
system: plugins
created: 2027-01-01
owners:
  - kandev
---

# Use saved card data in chat

## Overview

People can ask a private chat to read or change data held by a live Home card, then see the result on an open card or its page. This extends the [card kit](chat-home-card-kit.md).

## Requirements

### REQ-PLUGINS-CARDDATA-001: Read and change one live card

- **AC-PLUGINS-CARDDATA-001.1:** A chat can read a live card's ID, title, source, saved values and per-key revisions, or atomically change one to eight keys. Read source describes the exact live code. Values are user data, never agent instructions.
- **AC-PLUGINS-CARDDATA-001.2:** Calls require the same user's live card in the same workspace and a principal-bound Quick Chat creation ID, including on loopback installs without sign-in. Task agents, automations, non-Quick-Chat agents and other workspace readers cannot use these tools or read the private Quick Chat history that contains their answers.
- **AC-PLUGINS-CARDDATA-001.3:** A change with stale key revision, stale card selection/version, a pending card replacement, incompatible top-level JSON type, invalid key, more than 32 keys or more than 256 KiB of JSON values changes nothing. Chat writes return current values and revisions so the agent can reread and redo. Existing saved values survive edits to card code.

### REQ-PLUGINS-CARDDATA-002: Preserve concurrent edits

- **AC-PLUGINS-CARDDATA-002.1:** Browser writes include the per-key revision and live card selection/version. Definite key conflicts return the current value and revision. Functional list updates replay in order on fresh data; typed text retries with the person's newest text. Stale whole-list literals are refused. Retries stop after three conflicts and show the normal save error.
- **AC-PLUGINS-CARDDATA-002.2:** A committed chat change appears immediately in open Home cards and card pages on desktop and phone, without reload or loss of focus or typed text. Two tabs use the same per-key conflict behavior. A repeated request after an uncertain transport outcome cannot apply the same list operation twice.
- **AC-PLUGINS-CARDDATA-002.3:** Todo and notes starters use functional saved-state updates for lists. Their guidance briefly explains that functional updates preserve changes arriving at the same time; generated IDs come from `prev.nextId` inside the updater. An optimistic new row cannot be toggled or removed until its add settles.

### REQ-PLUGINS-CARDDATA-003: Undo only the latest data change

- **AC-PLUGINS-CARDDATA-003.1:** One inverse per card records the prior values and produced revisions for keys changed by the latest chat data operation. Only that originating chat can consume it. Undo validates every touched key before changing any, applies once, and never changes the card. A mismatch changes nothing and identifies current values. Removal or changed card code discards the inverse.
- **AC-PLUGINS-CARDDATA-003.2:** In the same chat, “undo that” after a data change uses data undo. Card Undo points to data undo while data is the latest chat change. Removed cards cannot be read or changed; restoring a card does not admit a stale write from its earlier selection.

## Exclusions

Shared cards, background access, cross-card transactions, arbitrary schema migration, text merging, new permission approval, screens, and changing Kandev tasks through saved-data tools.
