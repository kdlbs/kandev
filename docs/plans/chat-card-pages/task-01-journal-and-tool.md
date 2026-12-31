---
id: "01-journal-and-tool"
specification_version: 1
title: "Card page state and agent tool"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-CARDPAGE-001
  - REQ-PLUGINS-CARDPAGE-002
acceptance_criteria:
  - AC-PLUGINS-CARDPAGE-001.2
  - AC-PLUGINS-CARDPAGE-002.1
system_design:
  - ../../specs/plugins/system-design/chat-home-card-pages.md
---

# Task 01 · Card page state and agent tool

## Summary

Store a page flag on one card and let chat change it. Written against `9d97940cca38` on `feature/chat-plugins-typed-d-czk` (up to six cards). Start once that commit is on your branch, and read the files again if it moved on.

## In scope

`card_store.go`:

- Add `Page bool` and `PageUndo *cardPageUndo{Page, CanUndo bool}` (both `omitempty`) to `cardEntry`. Add the same to the working view `cardRecord`, and copy them in `entryFromRecord` and `selectEntry`. Missing one of the three loses the flag on the next save. The journal stays version 2.

`card.go`:

- `CardPageRequest{RequestID, ID, BaseSelection, Page}` and `CardStore.Page`. Follow `Remove`: `validateDraftAuthor`, lock, `load`, `replayed` with `draftPayloadHash("page", id, base, flag)`, `findEntryByID`, revision check with `cardBusyEntry`, `selectEntry`, `save`, `notify`. No `requireSolo`.
- Unknown id: `ErrDraftNotFound`. Removed card: conflict "this card is removed; undo it first". Flag already as asked: return the state and change nothing.
- On change: set `Page`; record `PageUndo` and set `CanUndo` only when `Current != nil`; `Revision++`; if `Pending != nil` set `Pending.Base = Revision` (`Claim` and `trial` compare the two). Leave `Last` alone: `committedOperation` reads it. Bump `sequence`, `changed` and `session` when the author has a chat.
- `Rollback`: after its pending and `CanUndo` checks, if `PageUndo != nil`, restore `Page` and `CanUndo`, clear `PageUndo`, `Revision++`, save and return. No pending change, no browser trial.
- `Remove` clears `PageUndo` and keeps `Page`. An entry left with no `Current`, `Previous` or `Pending` clears both.
- `CardView` gets `Page bool json:"page,omitempty"`.

`card_trial.go`: `Confirm` clears `PageUndo` when it commits a version.

`card_handlers.go`: `POST page` beside `POST remove`, through `cardMutation`; add `Page bool json:"page"` to `cardRequest`.

MCP, mirroring `remove_home_card_kandev` in every place it appears:

- `set_home_card_page_kandev {requestId, id, baseSelection, page: boolean}`; `page` is required.
- `ws.ActionMCPSetPluginPage = "mcp.set_home_card_page"` in `pkg/websocket/actions.go`; server tool and handler in `mcp/server/plugin_tools.go`; `mcp/handlers/plugin_authoring.go`; `mcp/profile/builtin_catalog.go`.
- `pluginCardSummary` gets `page` and `address` (`/pages/<id>`, only when `page`).
- Descriptions: the new tool as in the design; `undo_home_card_kandev` adds "If the last change added or removed the card's page, Undo reverses that at once."; the guidance line in `sysprompt/sysprompt.go` (`homeCardGuidanceSection`) names giving a card its own page.

## Out of scope

Web screens. Any change to approval, data reads, recipes or the checker.

## Acceptance

`TestCardPage` (new, `card_page_test.go`) covers: add, remove, replay, stale revision; Undo of add and of remove, with the earlier Undo still working afterwards; a page change between Claim and Confirm, and before a lost-reply Confirm; a waiting first card; a removed card refused; Remove then Undo brings the page back; the flag survives a reload and a change to another card; approvals and data reads unchanged. Tool listing and handler tests include the new tool.

## Verification

```bash
go test -trimpath -tags fts5 ./internal/plugins ./internal/mcp/... ./internal/sysprompt -count=1
go test -trimpath -tags fts5 ./internal/orchestrator -run 'Prompt|HomeCard' -count=1
```

## Files likely touched

The files named above and their tests.

## Dependencies

Chat plugins task 09 (`9d97940cca38`). Task 08 is on the shared branch.

## Risks

The three-way field copy, and a claimed trial stranded by the revision change.

## Parallelism

sequential

## Inputs

[Design](../../specs/plugins/system-design/chat-home-card-pages.md).

## Results

Done in `fb90e539e26a` on `feature/chat-plugins-task-li-dvm` (based on `9c0e015e3057`). `cardEntry` and `cardRecord` carry `Page` and `PageUndo`, copied in `entryFromRecord`, `selectEntry` and journal saving; empty entries clear both, `Confirm` and `Remove` drop `PageUndo`, and `Remove` keeps `Page`. `CardStore.Page` adds/removes a page at once with replay, stale-selection and removed-card checks; it moves `Pending.Base`, bumps `revision` and bumps `sequence`/`changed`/`session` when a chat is present, leaving `Last` alone. `Rollback` reverses a page change before the earlier Undo. `CardView` exposes `page`; `POST /chat-card/v1/page` and MCP `set_home_card_page_kandev` (`ws.ActionMCPSetPluginPage`) are wired with strict arguments, `pluginCardSummary` adds `page` and `address` (`/pages/<id>` when page), the Undo description adds the page sentence, and the Home card guidance names giving a card its own page.

Tests: `TestCardPage` in `card_page_test.go` covers add/remove, replay, stale revision, Undo of add and remove with the earlier Undo kept, page changes between Claim/Confirm and before a lost-reply Confirm, waiting first card, removed-card refusal, Remove then Undo restoring the page, empty-entry cleanup, reload and another card change, and unchanged approvals/data reads. `TestCardPageLegacyCardsJSONWithoutPageFields` loads a version-2 `cards.json` with page fields stripped and proves cards, versions, Undo and approvals still load and work. Handler, tool listing, forwarding, strict parsing and builtin-action tests include the new tool.

Verified:
- `go test -trimpath -tags fts5 ./internal/plugins ./internal/mcp/... ./internal/sysprompt -count=1` passed (plugins 77.955s, mcp/server 22.973s, mcp/handlers 261.031s, sysprompt 0.050s).
- `go test -trimpath -tags fts5 ./internal/orchestrator -run 'Prompt|HomeCard' -count=1` passed (64.499s).
Follow-up fix: `POST /api/plugins/chat-card/v1/page` now requires the `page` boolean; a missing or null field returns 400 and changes nothing (`TestCardHandlersPageRouteRequiresPageField`, with `cardRequest.Page` as `*bool` checked in `cardPage`). The other routes are unchanged. Verified with `go test -trimpath -tags fts5 ./internal/plugins -run 'TestCard' -count=1` -> ok (10.976s).

No web code, approval, data gate, recipe or checker changes. No known unfinished items in this work order.

**Open (31 December 2026, 07:42 UTC).** Several cards (task 09) is getting journal changes that had not landed: keep a declined, failed or expired new card visible to the agent and bound those leftovers; stop an unknown draft id from replacing the only live card; refuse an empty id when several cards match. Merge them when they land and rerun the focused tests. Then check that setting a page on a never-live entry that was only declined is refused, and that Undo of a page works with several cards. Today such an entry loses its page flag on save, and no test covers asking for a page on it.
