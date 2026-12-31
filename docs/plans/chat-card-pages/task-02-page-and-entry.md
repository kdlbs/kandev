---
id: "02-page-and-entry"
specification_version: 1
title: "Card page, sidebar entry and menus"
status: pending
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

Show a card with a page at `/pages/<card id>` and list it in the sidebar.

## In scope

The `/pages/:id` route, the page states, entry sync through `registerNavItem`, the menu items and copy in every locale.

## Out of scope

Edits to sidebar or title bar components.

## Acceptance

On desktop and phone the person opens a task card as a page, reaches it from the sidebar or menu after a reload, removes it and undoes that. An unknown address offers Back to Home. Light and dark screenshots are reviewed.

## Verification

```bash
pnpm --dir apps/web test -- components/plugins lib/plugins
pnpm --dir apps/web run typecheck && pnpm --dir apps/web run i18n:check
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --project auth -- auth/chat-plugin-card-page.spec.ts
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --project mobile-chrome -- auth/mobile-chat-plugin-card-page.spec.ts
```

## Files likely touched

- `apps/web/src/spa-routes.tsx`
- `apps/web/components/plugins/chat-card-page.tsx` (new)
- `apps/web/lib/plugins/chat-card-page-nav.ts` (new)
- `apps/web/components/plugins/chat-card-panel.tsx`

## Dependencies

01-journal-and-tool.

## Risks

The entry must not flicker or linger when the workspace or account changes.

## Parallelism

sequential

## Inputs

[Design](../../specs/plugins/system-design/chat-home-card-pages.md) and the mocks supplied with it.

## Results

Pending.
