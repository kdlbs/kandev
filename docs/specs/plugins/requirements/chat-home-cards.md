---
status: draft
system: plugins
created: 2026-12-31
owners:
  - kandev
---

# Several cards on Home, and removing one

## Overview

A person can ask chat for more than one card and can take any card off Home. This extends [a live view from chat](chat-plugins.md). Its authoring, approval and one-person rules stay as they are.

## Requirements

### REQ-PLUGINS-HOMECARD-001: Remove a card

- **AC-PLUGINS-HOMECARD-001.1:** The person shall remove any card from chat or from the card's menu, whatever its history or state. Removal shall take effect at once and drop any change or approval request waiting for that card. Undo shall bring a removed card back once. No agent tool shall approve data access.

### REQ-PLUGINS-HOMECARD-002: Several cards

- **AC-PLUGINS-HOMECARD-002.1:** A chat shall create up to six cards and change, undo or remove exactly one of them. Listing shall identify each card and the one this chat created or changed last. A title shared by two cards shall make the agent ask which one. Reaching the limit shall give the agent a clear message. A card saved before this change shall keep its content, approvals and Undo.
- **AC-PLUGINS-HOMECARD-002.2:** Cards shall form one column, newest last, beside chat while it fits and below chat otherwise. Adding cards shall not move chat vertically or resize it. An empty Home shall look as before. One failing card shall not stop another.

## Out of scope

Drag and drop, resizing, reordering and sharing.
