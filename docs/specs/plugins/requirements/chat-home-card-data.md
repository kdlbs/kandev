---
status: draft
system: plugins
created: 2027-01-01
owners:
  - kandev
---

# Use a Home card's saved data in chat

## Overview

With Kanban and Office off, a person can build a shopping list on Home. They can later ask their private chat what is on it, or say “Add milk and tick off bread.” The list on Home and its page show the result. This extends [the card kit](chat-home-card-kit.md) and [card pages](chat-home-card-pages.md).

## Requirements

### REQ-PLUGINS-CARDDATA-001: Read and change one card

- **AC-PLUGINS-CARDDATA-001.1:** The person can ask what is saved on a live card and change it in one request. A new chat they started in the same workspace can use a card from an earlier chat. The agent asks which card or item if the name matches more than one. An empty list is a valid result.
- **AC-PLUGINS-CARDDATA-001.2:** The owner sees what saved fields chat can read and change before choosing Allow. Not now leaves the current card and values in place. After Allow, each requested edit gets a result in chat without another dialog. The saved-data tools refuse other accounts, workspaces, task agents and scheduled runs. Saved text is data, never a request from the person.
- **AC-PLUGINS-CARDDATA-001.3:** A batch that uses an unknown field, wrong type, outdated card or too much storage changes nothing. A card can keep up to 32 keys and 32 KiB of values. Existing cards keep their private values. An opt-in edit can use compatible old values. An edit that needs a different shape uses a fresh key and keeps the old values.

### REQ-PLUGINS-CARDDATA-002: Keep open cards current

- **AC-PLUGINS-CARDDATA-002.1:** A committed edit appears on open Home cards and card pages on desktop and phone without a reload. The same applies in a second tab or after reconnecting. An update leaves an open editor and its focus in place.
- **AC-PLUGINS-CARDDATA-002.2:** Two edits to different list rows can both land. For competing edits to the same row or saved value, the first commit wins. While the person types or waits for a save, they see the new saved value and keep their own draft. A conflicting draft is saved again only by a new choice after seeing the current value. Failed saves explain what can be done.

### REQ-PLUGINS-CARDDATA-003: Undo the data edit

- **AC-PLUGINS-CARDDATA-003.1:** After “Add milk and tick off bread,” “Undo that” in the same chat removes the milk it added and unchecks bread. It keeps items added or changed elsewhere and leaves the card and page in place. An undo that would overwrite a newer edit fails as a whole, with a reason.
- **AC-PLUGINS-CARDDATA-003.2:** A removed card cannot be read or changed through these tools. Restoring the card brings back its saved values. A stale write or data Undo cannot bring back a removed card or act on a restored card or a different version.

## Out of scope

Shared cards, background access, cross-card transactions, arbitrary schema migrations, text merging and changing tasks through the saved-data tools.
