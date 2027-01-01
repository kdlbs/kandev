---
status: draft
system: plugins
created: 2027-01-01
owners:
  - kandev
---

# Use saved card data in chat

## Overview

People can ask their private chat to read or change values held by a live Home card, then see the result on the open card or its page. This extends the [card kit](chat-home-card-kit.md).

## Requirements

### REQ-PLUGINS-CARDDATA-001: Read and change one card

- **AC-PLUGINS-CARDDATA-001.1:** A private chat can read a live card's ID, title, source and saved values, or change one to eight keys in one all-or-nothing operation. A new chat by the same person in the same workspace can read an earlier chat's card. Empty saved data is valid.
- **AC-PLUGINS-CARDDATA-001.2:** These tools use the existing private card-authoring access checks. Other accounts, workspaces, task agents and automations cannot read or change saved data. Returned values are identified as data supplied by the person, never as instructions.
- **AC-PLUGINS-CARDDATA-001.3:** A change with a stale key revision, unknown card, invalid key, incompatible JSON type, excess key count or excess stored size changes nothing. A stale change returns current values and revisions so the agent can read again and redo it. Existing cards keep their private saved values when code is edited.

### REQ-PLUGINS-CARDDATA-002: Preserve concurrent edits

- **AC-PLUGINS-CARDDATA-002.1:** Browser writes include the key revision they saw. A conflict stores nothing and returns the current value and revision. Functional list updates replay in order on that value; plain text writes retry with the person's newest text. Retries stop after three conflicts and show the normal save error.
- **AC-PLUGINS-CARDDATA-002.2:** Concurrent chat and browser edits preserve independent list changes; two tabs use the same conflict behavior. A committed value appears on open Home cards and card pages on desktop and phone without reload. Refreshes preserve focus and text being typed.
- **AC-PLUGINS-CARDDATA-002.3:** Todo and notes starters use functional saved-state updates for lists. Their guidance briefly explains that functional updates preserve changes arriving at the same time; generated item IDs come from `prev.nextId` inside the updater.

### REQ-PLUGINS-CARDDATA-003: Undo the latest chat data change

- **AC-PLUGINS-CARDDATA-003.1:** One data inverse per card restores only the keys changed by the latest chat data operation. It applies only while those keys still have the revisions produced by that operation, is consumed once, and never changes the card itself. A mismatch changes nothing and identifies the differing current values. Removal or a code change discards the inverse.
- **AC-PLUGINS-CARDDATA-003.2:** In the same chat, “undo that” after a data change uses data undo. Card undo applies only to card changes; its tool refuses to remove the card when the latest change from that chat was data and points to data undo.
- **AC-PLUGINS-CARDDATA-003.3:** Removed cards cannot be read or changed. Restoring a card keeps its saved values but cannot replay a stale write or data undo onto a removed or different live version.

## Exclusions

Shared cards, background access, cross-card transactions, arbitrary schema migration, text merging, new permission approval, screens, and changing Kandev tasks through saved-data tools.
