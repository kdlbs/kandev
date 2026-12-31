---
id: "02-page-and-entry"
specification_version: 1
title: "Card page, sidebar entry and menus"
status: done
wave: 2
depends_on: ["01-journal-and-tool"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-CARDPAGE-001
  - REQ-PLUGINS-CARDPAGE-002
acceptance_criteria:
  - AC-PLUGINS-CARDPAGE-001.1
  - AC-PLUGINS-CARDPAGE-002.1
  - AC-PLUGINS-CARDPAGE-002.2
system_design:
  - ../../specs/plugins/system-design/chat-home-card-pages.md
---

# Task 02 · Card page, sidebar entry and menus

## Summary

Show a card with a page at `/pages/<card id>` and list it in the sidebar. Written against `bd07aff6cd78` (several cards web merged).

## In scope

Do the steps in this order. Steps 1 to 6 hardly touch files other work is editing.

1. `lib/plugins/chat-card-types.ts`: `page?: boolean` on `ChatCardEntry` and `ChatCardSnapshot`; `accessRefused: boolean` on `ChatCardSnapshot` and in `EMPTY_CHAT_CARD_SNAPSHOT`; `pageRemoved?: boolean` on the card snapshot; `loadFailed: boolean` for a failed first state read. `chat-card-view.ts`: `entryBase` copies `page`; `buildChatCardSnapshot` sets the flags (`input.fetchFailed && input.state === null` is `loadFailed`). The legacy branch of `normalizeCardEntries` has no page.
2. `lib/plugins/chat-card-page.ts` (new, beside `chat-card-remove.ts`): `requestPage` calls `postCardValue("page", {workspaceId, id, revision, requestId, page})`, with `id` the entry id. `page` is always sent; the route answers 400 without it. Retry rule as in `requestRemove`. `setChatCardPage(id, page)` in `chat-card.ts`, guarded like `removeChatCard`; set `removing`-style busy state so a second click does nothing.
3. Store flags in `chat-card.ts` and `chat-card-session.ts`. `loseAccess` publishes `accessRefused: true` (today it publishes the same empty snapshot as "not loaded"). "Page removed" is tracked per tab: a session map like `removedOperations`, filled in `applyServerState` when an id's `page` goes true to false, cleared when the page returns, the card leaves, or the workspace or account changes (a new session).
4. `components/plugins/chat-card-page.tsx` (new) inside `PageShell` (`title`, `backHref="/"`, `backLabel`, `actions`), and the route: `resolveSpaRoute` in `src/spa-routes.tsx` gets `/pages/:id` before `resolvePluginRoute` (decode with `safeDecodePathSegment`), with its own `SpaRoute` kind. Check that a reload of the address serves the app.

   | State | Page shows |
   | --- | --- |
   | `state === null`, no failure | the loading text |
   | `loadFailed` | the offline text with Retry |
   | `accessRefused`, unknown id, no page, card removed, other workspace | "This page is not available." and Back to Home |
   | `pageRemoved` | "Page removed. The card is still on Home." with Undo and Back to Home |
   | card with `page` | the same body as the Home card (live, loading, failed, offline, approval) |

   Title bar menu: Undo (when `canUndo`), Remove page. Reuse the panel body and the classes `PhoneFullPanel` uses to lift `tasks-frame-scroll`; export what is needed from `chat-card-panel.tsx` only in step 7. A `tasks` card uses the full width, others `max-w-2xl`. Retry calls `retryChatCard(id)`.
5. `lib/plugins/chat-card-page-nav.ts` (new), run from `ChatCardBridge`: one owner `kandev-card-page`, `pluginRegistry.registerNavItem(owner, {id, label: title, path: "/pages/<id>", icon})` for each card with `page && card`, icon `checklist` when `card.data === "tasks"`; `unregisterPlugin(owner)` to clear. No sidebar or title bar component changes. Keep entries while the same workspace and account are loading; drop them on workspace or account change and on refused access. Confirm `unregisterPlugin` is harmless for this owner.
6. Unit tests for steps 1 to 5.
7. `chat-card-panel.tsx` menu (`CardActionsMenu`), after merging the focus work the coordinator names. No page: Undo, Open as page, Remove. With page: Undo, Open page, Remove page, Remove. "Open as page" only when `snapshot.card`. Page items disabled when offline, undoing or removing. Same menu in the phone full view, 44px items. Do not change `canShowMenu`: its top-level `state.pending` check belongs to several cards.
8. Copy in every locale (`src/locales/*/plugins.json`), no em dashes; then desktop and phone browser specs and real screenshots.

## Out of scope

Edits to sidebar or title bar components. New recipes, data access or approval changes.

## Acceptance

- The card stays on Home and also has its page. The entry sits in the existing plugin group under Canvases.
- Removing the card removes its page and entry; one Undo restores both.
- Page Undo returns at once with no pending change and no browser trial, also with several cards. `undoChatCard` already accepts such a reply: test it, add no branch.
- A page change does not reload the card or lose what the person typed in it (same digest, stable React key).
- Entries do not flicker on reload and disappear on workspace or account change.
- On desktop and phone the result matches the approved mocks.

## Verification

```bash
pnpm --dir apps/web test -- components/plugins lib/plugins
pnpm --dir apps/web run typecheck && pnpm --dir apps/web run i18n:check
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --project auth -- auth/chat-plugin-card-page.spec.ts
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --project mobile-chrome -- auth/mobile-chat-plugin-card-page.spec.ts
```

Real screenshots from the running app in `/root/.cache/kdev-control/runs/workbench/page-view/real/`: desktop 1280 and 1440 and phone 390x844, light and dark, of the page, page menu, card menu on Home, sidebar entry, page removed and not available.

## Files likely touched

- `apps/web/src/spa-routes.tsx`
- `apps/web/components/plugins/chat-card-page.tsx` (new), `chat-card-panel.tsx`
- `apps/web/lib/plugins/chat-card{,-types,-view,-session,-page,-page-nav,-bridge}.ts(x)`

## Dependencies

01-journal-and-tool. Several cards web (merged).

## Risks

The entry must not flicker or linger when the workspace or account changes.

## Parallelism

sequential

## Inputs

[Design](../../specs/plugins/system-design/chat-home-card-pages.md) and the approved mocks in `runs/workbench/page-view/`.

## Results

The saved-layout loading gap is closed. A saved page entry stays in its layout position with a loading label until the current workspace and account snapshot settles; after that, a page that is really gone still projects as unavailable and remains filtered from normal navigation. Desktop, phone and the sidebar customizer use the same projection. Phone plugin rows now mark the current page with `aria-current="page"` and the standard subtle active treatment.

Focused checks passed: 24 tests across `chat-card-page-nav`, `layout-projection` and `use-sidebar-layout-navigation`, plus the `MobilePluginRow` regression. The desktop card-page browser spec and mobile card-page browser spec each passed (one case each). The desktop spec also checks the active sidebar page after reload; the mobile spec checks the active phone row after reload. Light and dark screenshots for desktop 1280×900 and 1440×900 and phone 390×844, including page menus, card menu, sidebar entry, removed and unavailable states, are in `/root/.cache/kdev-control/runs/workbench/followups/`.
