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

**Upgrade.** When `cards.json` does not exist, convert `card.json` and save it on that first load: the live card, or a waiting first card, becomes the only entry with its previous version, Undo, pending change, revision and last outcome. Approvals and receipts carry over. A journal with neither, such as after undoing a first card, keeps its revision and last outcome in an empty entry, which is not a card for listing or the limit. Conversion is deterministic, so loading twice gives the same result. An unreadable, empty or unknown-version `cards.json` fails closed and never falls back. Tests read files written by the released single-card build and by the approval build.

**Crash safety.** The old build's files are a frozen snapshot: the new code never writes or deletes `card.json` or its `<digest>.js` modules. New modules are `<digest>.mod`, which the old build's cleanup ignores. A save runs in this order: write each referenced `.mod` (copying a converted `.js` after checking its digest), flush; write `cards.json` to a temporary file, flush, rename, flush the directory; only then delete unreferenced `.mod` files. A crash before the rename leaves the previous journal, or none, so conversion runs again. A crash after it leaves only unused files. A downgrade shows the single card as it was at upgrade time, and returning shows the new list.

The card `id` is its current draft id. An upgraded Previous from another draft keeps working, and Undo is refused while that draft is another card.

## Remove and Undo

Remove is immediate and runs no code, so it is allowed after a second person joins. It moves `current` to `previous`, clears `current`, sets `canUndo`, and drops `pending`, including an approval request or a claimed trial. A never-live card is deleted. Undo on a removed card uses the existing browser trial and keeps its position. Approvals stay while the card can return. At most six removed cards are kept; dropping one also drops its approvals and bytes. Remove is one level: after a card returns there is no earlier version to undo.

## Limit

Six live or waiting-new cards. Apply or restore beyond it returns: "Home already has 6 cards, the most it can hold. Ask the person which one to remove, or change an existing card with its id."

## Tools

Add `remove_home_card_kandev {requestId, id, baseSelection}`. `list_home_cards_kandev` returns each card's `id`, `title`, `revision`, `canUndo`, `pending`, `removed`, `titleShared` when another card has the same title, `latestFromThisChat` on at most one card, and its own publication `state` plus optional action `next`. Its top-level `next` only explains how to add a card or change one by id and complete source; it does not report a list-wide state. Descriptions tell the agent: change a card by checking the same draft id with the per-card revision from List; create an additional card with one create call; "that card" is the latest from this chat; ask when there is none and several exist. When the person names a title that two cards share, ask which one, even if one is the latest. The chat identity comes from the authoring context, never from tool arguments. No tool approves.

## Browser

`state` returns `cards[]`. `POST remove` takes `workspaceId`, `id`, `revision` and `requestId`, with the same administrator check as Undo. Claim, approval and confirm stay per operation. The store holds one phase and module per card, loads each independently and runs one trial at a time. Selected-chat and task reads accept any live or trialing card that may read them.

## Home

A 20rem column sits 24px right of chat at the current wide threshold, centred with chat as today, so chat shifts sideways when the first card appears. Its height never changes where chat sits. On narrow containers and phones, cards and then recent chats sit in one block below chat, with 24px both above the first card and above recent chats, outside the vertical centring, and the page scrolls. Phones keep one title row per card that opens the full view. With no cards the Home markup is unchanged.

Each card header has its title and one menu button using the shared DropdownMenu, 32px visible and 44px for touch, with Undo when available and Remove. Phone full view uses the same menu. "Open larger" stays where the task card has it. After Remove, the slot shows "Card removed" with Undo, in the normal card border, until dismissed, reload or another change in that tab; chat can undo it later.
