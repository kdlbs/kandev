---
status: current
system: plugins
requirements:
  - REQ-PLUGINS-CARDPAGE-001
  - REQ-PLUGINS-CARDPAGE-002
---

# A card with its own page

Builds on the private card journal in [typed views built from chat](chat-plugins.md) and on `cards.json` from [several cards on Home](chat-home-cards.md). A page is a second place where one card is shown. It is not a copy, a package or a new recipe. The source, checker, compiled module, loader, frames and approval are the card's.

## Decisions

The user decided these on 31 December 2026. The reasons are part of the design.

| Decision | Instead of | Reason |
| --- | --- | --- |
| The card stays on Home and also has a page | Moving the card to the page | "Remove page" then loses nothing |
| Entry after Canvases when it exists | Directly under Home | Keep page links with workspace canvas tools while retaining saved positions |
| Any card can have a page | Task cards only | One rule for every card |
| Removing a card removes its page; one Undo restores both | A page that outlives its card | A page is a place for a card, not a second thing to manage |

## Journal

A card gains two optional fields.

- `page`: true while the card has a page.
- `homeHidden`: true while a page-backed card is omitted from Home. It stays
  live at its page and in the plugin sidebar. Only a card with a page can use
  this state; showing it on Home is refused when the six-card Home limit is full.
- `pageUndo`: `{page, canUndo}`, the values from before the last page change.

A page change sets `pageUndo`, sets `page` and `canUndo`, and raises the card's revision. It runs no code, so like Remove it takes effect at once and stays allowed after a second person joins. The browser route needs the same administrator check as Remove. A page change does not touch `current`, `previous`, `last` or approvals. A pending change stays; its recorded base moves to the new revision, so a claimed trial still confirms. Undo with `pageUndo` present restores both values and drops it, so the person is back exactly where they were, including any Undo of an earlier edit. A confirmed apply or rollback, or a removal, drops `pageUndo`.

A card waiting to go live for the first time may be given a page, so the agent need not wait for Allow. The page appears when the card does. Such a change records no `pageUndo`. A removed card refuses a page change until Undo restores it. An entry left with no current, previous or pending version loses `page`. Removing a card keeps `page` with it: the entry disappears while the card is off Home and returns with Undo. An older build that rewrites `cards.json` drops the page and keeps the card.

## Tools and browser

One new tool, `set_home_card_page_kandev {requestId, id, baseSelection, page}`, returns the card with `page` and `address`. `list_home_cards_kandev` returns both too. Its description says: use when the person asks for a page or a sidebar entry for a card, or to remove one; the card stays on Home; no new approval is involved; if the card still waits for Allow, say the page appears after Allow. Undo stays `undo_home_card_kandev`; undoing a page change takes effect at once, and its description says so. `POST page` takes `workspaceId`, `id`, `revision`, `requestId` and `page`, with the same checks as Remove.

## Address and route

The address is `/pages/<card id>`, resolved against the active workspace and the signed-in person's journal. The host adds one static route for `/pages/:id`. A plugin route cannot serve it: an unmatched plugin path falls through to the board before the cards have loaded. The route shows, inside the shared `PageShell`:

| Card state | Page shows |
| --- | --- |
| cards not loaded yet | the card loading state |
| first read failed | the offline state with Retry |
| access refused | "This page is not available" with Back to Home |
| live, loading, failed, offline, waiting for Allow | the same body as the card |
| page removed in this tab | "Page removed" with Undo and Back to Home |
| unknown id, no page, card removed, another workspace or person | "This page is not available" with Back to Home |

The title is the card title. The back link goes to Home. The title bar menu has Undo and Remove page. A task card uses the full content width and lifts the list height cap, as the phone full view does; other cards keep a `max-w-2xl` column. The card's container queries choose list or board layout from that width. The page has the same columns as the card: a step that completes a task on entry has none, because no open task can be there.

## Sidebar

The only extension point used is `pluginRegistry.registerNavItem`, with `unregisterPlugin` to take entries away. The card store already runs on every screen, so one function keeps the host-owned owner `kandev-card-page` equal to the live cards that have a page: `{id: card id, label: title, path: "/pages/<card id>", icon}`. The sidebar layout projection places new card page entries directly after Canvases, in page registration order. When Canvases is absent, the page follows the ordinary plugin insertion rule after New Task. Existing saved positions stay in place, and the same projected order is used by the desktop rail and phone menu. In a saved layout, a removed page follows the existing rule for a missing plugin destination and shows as unavailable.

The entries are per workspace and per person, like the cards. Switching workspace replaces them.

## Menus

The Home card menu includes Open chat, Undo when available, Move up and Move
down when there is another visible card, Open as page or Open page, Hide from
Home for a page-backed card, scheduled-refresh actions when configured, Remove
page, and Remove. Choosing Open as page also opens the page once the server has
accepted it, if the person is still on Home in the same workspace; a page made
from chat does not navigate. The page menu includes Open chat, Undo when
available, Show on Home or Hide from Home, the start-page toggle, scheduled
refresh actions when configured, and Remove page. Page visibility does not
remove the card or its sidebar entry. Phone full view uses the Home menu with
44px targets. "Open larger" on a task card is unchanged.

## Start page

The existing per-user, per-workspace sidebar layout stores the optional `start_page_id`. When the node list is still at its defaults, a start-page-only save stores an empty node list; server and client projection materialize the current defaults so future defaults still appear. The page menu toggles that field, so no second preference store or workspace-wide setting is needed. Opening `/`, the workspace logo, and workspace selection use the saved id with an automatic-start marker. The page route waits for the active workspace's card snapshot and accepts only a live page with access. If that automatic target is no longer available, the route returns to the workspace's normal Home. A direct `/pages/<id>` address has no marker and keeps the existing unavailable-page behavior. The sidebar Home destination remains unchanged. With no saved id, existing Kanban and Office startup routing remains unchanged.

On the card page, the action menu orders Undo, the start-page toggle, and Remove page, with the destructive item last. On phones, the existing page action menu is the entry point; its menu items retain the current 44px touch targets. The feature adds no second screen or extra navigation control. Page content, scroll ownership, and responsive card composition remain unchanged.

## Risks

- A card that changes id (only an upgraded single card whose Undo restores another draft) changes its address. The old address shows the unavailable state.
- A bookmark opened while another workspace is active shows the unavailable state.
