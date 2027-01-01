---
id: "02-web"
specification_version: 1
title: "Task 02 · Card footer and actions"
status: pending
wave: 1
depends_on: []
finishes_after: ["01-server"]
plan: plan.md
requirements:
  - REQ-PLUGINS-CARDREFRESH-002
acceptance_criteria:
  - AC-PLUGINS-CARDREFRESH-002.1
system_design:
  - ../../specs/plugins/system-design/chat-home-card-refresh.md
---

# Task 02 · Card footer and actions

## Summary

A scheduled card shows its footer and can be paused, resumed and stopped. Web only. Paths below are
under `apps/web/`.

## Steps

One commit each, with its test written first and seen failing.

1. Type `CardRefresh` from the design in `lib/plugins/chat-card-types.ts`, on both the entry and the
   snapshot. Copy `entry.refresh` wherever `lib/plugins/chat-card-view.ts` builds a live snapshot.
   Include `timezone=<IANA name>` from the browser on the existing card state read; the server
   stores the latest valid value as its daily schedule default.
2. `postCardRefresh` in `lib/plugins/chat-card-api.ts`, and `refreshChatCard(id, action)` in
   `lib/plugins/chat-card-refresh.ts` (new), applying the returned state the way Undo does
   (`chat-card-undo.ts`). Export it through `chat-card.ts`.
3. `components/plugins/chat-card-refresh-footer.tsx` (new, +`.test.tsx`): the layout and text in the
   design. Format both daily and next times from the same `nextAt` in the browser's timezone. There
   is no daily-limit state or text. Add `"refresh"` and `"id"` to `ChatCardPanelBodyProps`' `Pick` and
   render the footer under the component in the `live` case of `PanelBody` (`chat-card-panel.tsx`).
   No other edit there.
4. Strings in `src/locales/*/plugins.json` for every locale; regenerate pseudo.
5. After merging task 01: `e2e/tests/plugins/card-refresh.spec.ts` (new; reuse the setup of
   `card-kit.spec.ts`) and screenshots at 1440 and 390, light and dark: scheduled, paused, failed.

## Out of scope

Go files. `chat-card-page.tsx`, `chat-card-expand.tsx`, Home layout, sidebar.

## Acceptance

- Footer states: never updated, updated, updating, paused, failed, paused by failures and chat gone.
  A card without `refresh` renders exactly as before.
- Buttons are 44px on phone and disabled while the request runs or the card is offline.

## Scenarios

```json
{"version":1,"inputs":["apps/web/lib/plugins/chat-card-types.ts","apps/web/lib/plugins/chat-card-view.ts","apps/web/lib/plugins/chat-card-api.ts","apps/web/lib/plugins/chat-card-refresh.ts","apps/web/lib/plugins/chat-card.ts","apps/web/components/plugins/chat-card-refresh-footer.tsx","apps/web/components/plugins/chat-card-refresh-footer.test.tsx","apps/web/components/plugins/chat-card-panel.tsx","apps/web/e2e/tests/plugins/card-refresh.spec.ts"],"scenarios":[{"id":"footer","ac":["AC-PLUGINS-CARDREFRESH-002.1"],"setup":"scheduled card","action":"pause, reload, resume, stop","expected":"footer follows state on desktop and phone","check":"card-refresh.spec.ts","surfaces":[],"owner":"02-web"}]}
```

## Verification

```bash
cd apps/web && pnpm exec vitest run components/plugins lib/plugins
cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check
cd apps/web && pnpm e2e:run tests/plugins/card-refresh.spec.ts
```

## Files likely touched

- `apps/web/lib/plugins/chat-card-types.ts`
- `apps/web/lib/plugins/chat-card-view.ts`
- `apps/web/lib/plugins/chat-card-api.ts`
- `apps/web/lib/plugins/chat-card-refresh.ts`
- `apps/web/lib/plugins/chat-card.ts`
- `apps/web/components/plugins/chat-card-refresh-footer.tsx`
- `apps/web/components/plugins/chat-card-refresh-footer.test.tsx`
- `apps/web/components/plugins/chat-card-panel.tsx`
- `apps/web/src/locales/*/plugins.json`
- `apps/web/e2e/tests/plugins/card-refresh.spec.ts`
