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

- **AC-PLUGINS-HOMECARD-002.1:** A workspace shall show up to six cards on Home and keep up to 20 active card records in total, including page-backed cards. A chat shall be able to create and change a card, undo it, or remove it. Listing shall identify each card and the one this chat created or changed last. A title shared by two cards shall make the agent ask which one. Reaching a limit shall give the agent a clear message. A card saved before this change shall keep its content, approvals and Undo.
- **AC-PLUGINS-HOMECARD-002.2:** Cards shall form one column, initially in creation order, beside chat while it fits and below chat otherwise. Adding cards shall not move chat vertically or resize it. An empty Home shall look as before. One failing card shall not stop another.
- **AC-PLUGINS-HOMECARD-002.3:** A person shall be able to move a visible Home card up or down, open its originating chat, and hide a card from Home only while it has a page. A hidden card shall remain available on its page and can be shown on Home again there.
- **AC-PLUGINS-HOMECARD-002.4:** Undo shall restore up to five earlier applied card versions. A failed trial shall keep the live version and expose retry and, when the originating chat is available, a way to open that chat. A removed card shall remain undoable until its bounded removed-card record is evicted.

## Out of scope

Drag and drop, resizing, reordering and sharing.
