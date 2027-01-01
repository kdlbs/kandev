---
id: "01-web"
specification_version: 1
title: "Task 01 · Room for task cards that write"
status: pending
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-CARDLARGE-001
acceptance_criteria:
  - AC-PLUGINS-CARDLARGE-001.1
  - AC-PLUGINS-CARDLARGE-001.2
system_design:
  - ../../specs/plugins/system-design/chat-home-card-larger-views.md
---

# Task 01 · Room for task cards that write

## Summary

Treat `"tasks tasks.write"` like `"tasks"` for the page width, "Open larger" and the sidebar icon.
Paths below are under `apps/web/`.

## Steps

One commit each, with its test written first and seen failing.

1. `lib/plugins/chat-card-data-access.ts` (+`.test.ts`): `cardReadsTasks`. Cases: undefined, `""`,
   `"tasks"`, `"tasks tasks.write"`, `"tasks.write"` alone (false).
2. Use it in `components/plugins/chat-card-expand.tsx`, `components/plugins/chat-card-page.tsx`
   and `lib/plugins/chat-card-page-nav.ts`. Add cases to `chat-card-page.test.tsx` and
   `chat-card-page-nav.test.ts`, and to a new `chat-card-expand.test.tsx`.
3. The two scroll classes on the dialog body in `chat-card-expand.tsx`, with a class test.
4. `e2e/tests/plugins/card-larger.spec.ts` (new; reuse the board setup of `card-kit.spec.ts`) and
   screenshots at 1440 and 390, light and dark: dialog, page, and an empty board.

## Out of scope

`chat-card-panel.tsx`, locales, Go files, Home layout, sidebar. Do not edit existing assertions.

## Acceptance

- The board card has "Open larger" on desktop, none on phone, and a full-width page.
- Status, notes and summary cards look as before.

## Scenarios

```json
{"version":1,"inputs":["apps/web/lib/plugins/chat-card-data-access.ts","apps/web/lib/plugins/chat-card-data-access.test.ts","apps/web/components/plugins/chat-card-expand.tsx","apps/web/components/plugins/chat-card-expand.test.tsx","apps/web/components/plugins/chat-card-page.tsx","apps/web/components/plugins/chat-card-page.test.tsx","apps/web/lib/plugins/chat-card-page-nav.ts","apps/web/lib/plugins/chat-card-page-nav.test.ts","apps/web/e2e/tests/plugins/card-larger.spec.ts"],"scenarios":[{"id":"room","ac":["AC-PLUGINS-CARDLARGE-001.1","AC-PLUGINS-CARDLARGE-001.2"],"setup":"board card that writes tasks","action":"open larger and open its page","expected":"full width and uncapped list","check":"card-larger.spec.ts","surfaces":[],"owner":"01-web"}]}
```

## Verification

```bash
cd apps/web && pnpm exec vitest run components/plugins lib/plugins
cd apps/web && pnpm run typecheck && pnpm run lint
cd apps/web && pnpm e2e:run tests/plugins/card-larger.spec.ts
```

## Files likely touched

- `apps/web/lib/plugins/chat-card-data-access.ts`
- `apps/web/lib/plugins/chat-card-data-access.test.ts`
- `apps/web/components/plugins/chat-card-expand.tsx`
- `apps/web/components/plugins/chat-card-expand.test.tsx`
- `apps/web/components/plugins/chat-card-page.tsx`
- `apps/web/components/plugins/chat-card-page.test.tsx`
- `apps/web/lib/plugins/chat-card-page-nav.ts`
- `apps/web/lib/plugins/chat-card-page-nav.test.ts`
- `apps/web/e2e/tests/plugins/card-larger.spec.ts`
