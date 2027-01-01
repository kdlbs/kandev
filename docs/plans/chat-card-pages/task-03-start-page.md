---
id: PLUGINS-CARDPAGE-003
title: Choose a workspace start page
status: in_progress
wave: 1
depends_on: []
plan: ./plan.md
requirements:
  - REQ-PLUGINS-CARDPAGE-003
acceptance_criteria:
  - AC-PLUGINS-CARDPAGE-003.1
  - AC-PLUGINS-CARDPAGE-003.2
  - AC-PLUGINS-CARDPAGE-003.3
system_design: ../../specs/plugins/system-design/chat-home-card-pages.md
---

# Task 03 · Workspace start page

## Summary

Let one person choose one existing card page as the start page for each workspace. Reuse the saved sidebar layout preference and existing page menu.

## Scope

- Add an optional page id to the persisted sidebar layout and toggle it from the page's existing menu.
- Route root startup, the workspace logo, and workspace selection to the chosen page while keeping Home and explicit page links unchanged.
- Validate automatic starts against the active workspace's loaded card snapshot; quietly return to normal Home when the page is missing or inaccessible.
- Cover desktop and phone menu, reload, workspace switch, and removal/Undo journeys.

## Mobile behavior

The existing page menu remains the only control surface. Its menu items retain the current phone hit targets. No new view, drawer, or content layout is introduced; the selected page continues to own its current scroll region and card layout.

## Verification

- `pnpm exec vitest run lib/plugins/chat-card-page-nav.test.ts lib/sidebar/sidebar-customization.test.ts lib/navigation/workspace-home.test.ts`
- `pnpm exec vitest run components/plugins/chat-card-page.test.tsx`
- `pnpm exec playwright test --config e2e/playwright.config.ts --workers=1 --project=auth e2e/tests/auth/chat-plugin-card-page.spec.ts`
- `pnpm exec playwright test --config e2e/playwright.config.ts --workers=1 --project=auth e2e/tests/auth/mobile-chat-plugin-card-page.spec.ts`
- The assigned web, i18n, Go and lint checks listed in the implementation handoff.

## Risks

The start-page id can outlive a removed or disabled page. The route must wait for the active workspace's card snapshot before falling back, while direct page addresses preserve their existing unavailable state.
