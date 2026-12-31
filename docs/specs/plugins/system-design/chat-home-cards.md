---
status: draft
system: plugins
requirements:
  - REQ-PLUGINS-HOMECARD-001
  - REQ-PLUGINS-HOMECARD-002
---

# Several cards on Home, and removing one

Builds on [typed views built from chat](chat-plugins.md) and its private card journal, including per-card approval.

## Journal

`card.json` holds one card. The new file `cards.json` is `{version: 2, owner, sequence, cards[], approvals[], receipts[]}`. Each card has `id`, `current`, `previous`, `canUndo`, `revision`, `pending`, `last`, `session` (the chat that changed it last) and `changed` (a sequence number). Array order is creation order. Revisions and pending changes are per card. A new card has `baseSelection` 0.

**Upgrade.** When `cards.json` is absent, convert `card.json` in memory: the live card, or a waiting first card, becomes the only entry with its previous version, Undo, pending change and revision. Approvals and receipts carry over. A journal with neither has no entry. The first save writes `cards.json` and leaves `card.json` untouched. An unreadable or unknown-version `cards.json` fails closed and never falls back. An older build would show the old single card. Tests read files written by the released single-card build and by the approval build.

The card `id` is its current draft id. An upgraded Previous from another draft keeps working, and Undo is refused while that draft is another card.

## Remove and Undo

Remove is immediate and runs no code, so it is allowed after a second person joins. It moves `current` to `previous`, clears `current`, sets `canUndo`, and drops `pending`, including an approval request or a claimed trial. A never-live card is deleted. Undo on a removed card uses the existing browser trial and keeps its position. Approvals stay while the card can return. At most six removed cards are kept; dropping one also drops its approvals and bytes. Remove is one level: after a card returns there is no earlier version to undo.

## Limit

Six live or waiting-new cards. Apply or restore beyond it returns: "Home already has 6 cards, the most it can hold. Ask the person which one to remove, or change an existing card with its id."

## Tools

Add `remove_home_card_kandev {requestId, id, baseSelection}`. `list_home_cards_kandev` returns each card's `id`, `title`, `revision`, `canUndo`, `pending`, `removed`, and `latestFromThisChat` on at most one card. Descriptions tell the agent: change a card by checking the same draft id; create a draft only for an additional card; "that card" is the latest from this chat; ask when there is none and several exist. The chat identity comes from the authoring context, never from tool arguments. No tool approves.

## Browser

`state` returns `cards[]`. `POST remove` takes `workspaceId`, `id`, `revision` and `requestId`, with the same administrator check as Undo. Claim, approval and confirm stay per operation. The store holds one phase and module per card, loads each independently and runs one trial at a time. Selected-chat and task reads accept any live or trialing card that may read them.

## Home

A 20rem column sits 24px right of chat at the current wide threshold, centred with chat as today. Its height never changes where chat sits. On narrow containers and phones, cards and then recent chats sit in one block below chat, outside the vertical centring, and the page scrolls. Phones keep one title row per card that opens the full view. With no cards the Home markup is unchanged.

Each card header has its title and one menu button using the shared DropdownMenu, 32px visible and 44px for touch, with Undo when available and Remove. Phone full view uses the same menu. "Open larger" stays where the task card has it. After Remove, the slot shows "Card removed" with Undo until dismissed, reload or another change in that tab; chat can undo it later.
