---
created: 2026-12-15
status: implemented
requirements:
  - REQ-OFFICE-AUTOMATION-NAV-001
system_design:
  - ../../specs/office/system-design/automation-creation-navigation.md
legacy_specs: []
---

# Implementation plan for automation creation navigation

## Overview

Deliver the approved navigation and sizing together. Start with destination
tests, then render responsive controls and check their geometry in Chromium.

## Scope

### In scope

Desktop sidebar, overview header and empty links, compact phone presentation,
localized labels and workspace settings import trigger.

### Out of scope

Editor, backend, global sizing and unrelated settings controls.

## Technical approach

In automations-section.tsx replace EmptyRow with an unconditional workspace
link after OpenAutomationsLink. In runs-list-page.tsx pass effectiveWorkspaceId
to the empty action and add the same destination beside Refresh. Build the
destination using workspaceSettingsHref and /new. Use the existing Button
and Link composition and localized accessible name. Remove min-h-11 from
the external trigger in managed-automation-import-dialog.tsx.

## ASCII UI preview

    Desktop sidebar, expanded                  Overview, desktop
    Automations                                Automations   [Refresh] [+ New Automation]
      Daily issue triage (when present)        Up next or empty guidance
      Open automations
      + New Automation                         Overview, phone
                                               Automations   [Refresh] [+ New]
    Workspace settings
    Automations                [Export] [Import YAML] [+ New Automation]

The sidebar actions stay when the last row disappears. Keep the phone action
visually compact inside a full touch target. Settings actions wrap together.

[Overview preview](previews/overview.png) · [Workspace settings preview](previews/settings.png) · [Phone preview](previews/mobile.png) · [Compact phone preview](previews/mobile-compact.png)

## Tests

Under apps/web/components, extend app-sidebar/sections/automations-section.test.tsx
with “keeps one create link as definitions change” (001.1). Extend
runs/runs-list-page.test.tsx “follows the active workspace” to verify creation
hrefs and add “omits creation without a workspace” (001.2).

## E2E tests

Under apps/web/e2e/tests, verify direct navigation with one existing automation
in automations-sidebar.spec.ts (chromium, 001.1–2), touch geometry and editor
navigation in layout/mobile-navigation-hierarchy.spec.ts (mobile-chrome, 001.3),
and toolbar height before opening import in plugins/managed-automation.spec.ts
(chromium, 001.4). Check touch settings sizing in the mobile flow.

## Work orders

- [x] [Task 01 – Automation entry points](task-01-entry-points.md)

## Verification results

Implemented and verified on 2026-12-15:

- `pnpm test components/app-sidebar/sections/automations-section.test.tsx components/runs/runs-list-page.test.tsx components/runs/runs-page-client.test.tsx components/navigation/mobile-automations-section.test.tsx` — 4 files, 66 tests passed.
- `pnpm run typecheck` and `pnpm run lint` — passed.
- `pnpm run i18n:check` — passed for all supported locales and the pseudo locale.
- Managed host Chromium run for `tests/automations-sidebar.spec.ts` and `tests/plugins/managed-automation.spec.ts` — 8 tests passed (sidebar/overview direct navigation, one create link across definition changes, and 28 px settings toolbar actions).
- Managed host mobile-chrome run for `tests/layout/mobile-navigation-hierarchy.spec.ts` — 7 tests passed (320/393 px compact `+ New`, 28 px painted span, separate 44 px targets, direct editor navigation, touch-sized settings actions).
- `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`, and `git diff --check` — passed.

Rendered geometry matches the preview intent: desktop shows `New Automation`, phones show the localized short label in a centered 28 px primary span inside a 44 px link.

Review follow-up passed after adding causal E2E waits, 320 px hit-testing,
767/768 px label breakpoint checks, matching French/Korean/Portuguese short
labels, and fresh-checkout E2E prerequisites in the work order.

## Risks

Long translations and stale workspace selection. Verify narrow widths and switch
workspaces before following a link.

## Open questions

None.
