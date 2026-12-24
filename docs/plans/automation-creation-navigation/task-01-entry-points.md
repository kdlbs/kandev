---
id: "01-entry-points"
title: "Make automation creation discoverable"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-OFFICE-AUTOMATION-NAV-001
acceptance_criteria:
  - AC-OFFICE-AUTOMATION-NAV-001.1
  - AC-OFFICE-AUTOMATION-NAV-001.2
  - AC-OFFICE-AUTOMATION-NAV-001.3
  - AC-OFFICE-AUTOMATION-NAV-001.4
system_design:
  - ../../specs/office/system-design/automation-creation-navigation.md
---

# Task 01 – Make automation creation discoverable

## Summary

Keep creation visible after the first automation. Align the import trigger
and use the approved compact phone treatment.

## In scope

Extend the tests in the plan first, then implement the linked design and
localize the short label across supported locales.

## Out of scope

No shared button, routing infrastructure or server changes.

## Acceptance

- Sidebar and overview open the current workspace editor with zero or more rows.
- Phone shows + New at 28 px with separate 44 px tap areas and full accessible name.
- Settings buttons align on desktop and retain touch sizing.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview), AC-OFFICE-AUTOMATION-NAV-001.1 through .4.
[Overview](previews/overview.png) · [Workspace settings](previews/settings.png) · [Phone](previews/mobile.png) · [Compact phone](previews/mobile-compact.png)

    Desktop sidebar, expanded                  Overview, desktop
    Automations                                Automations   [Refresh] [+ New Automation]

## Verification

From a fresh checkout, install workspace dependencies and build the E2E
prerequisites described in `apps/web/e2e/README.md`:

```sh
pnpm --dir apps install --frozen-lockfile
make -C apps/backend build
pnpm --dir apps/web run build:e2e
make -C apps/backend e2e-plugin-ui e2e-plugin-package
```

Then run from apps/web.

```sh
pnpm test components/app-sidebar/sections/automations-section.test.tsx components/runs/runs-list-page.test.tsx
pnpm e2e:raw --project=chromium tests/automations-sidebar.spec.ts tests/plugins/managed-automation.spec.ts
pnpm e2e:raw --project=mobile-chrome tests/layout/mobile-navigation-hierarchy.spec.ts
pnpm run typecheck
pnpm run lint
```

Check keyboard focus, 320 and 390 px widths and a longer translation.

## Files likely touched

Under apps/web, components/app-sidebar/sections/automations-section.tsx,
components/runs/runs-list-page.tsx, components/automations/managed-automation-import-dialog.tsx,
src/locales/*/automations.json and the tests above.

## Dependencies

Existing editor route and shared sizing only.

## Risks

Replace the obsolete empty sidebar href assertion. Preserve live updates and
avoid overlap between the tap targets.

## Parallelism

One sequential work order.

## Inputs

[Requirements](../../specs/office/requirements/automation-creation-navigation.md)
and [design](../../specs/office/system-design/automation-creation-navigation.md).

## Resume

Start with the existing sidebar and workspace-switch tests.

## Results

Implemented the automation creation entry points and sizing changes:

- `components/app-sidebar/sections/automations-section.tsx` replaces the empty-only row with a permanent localized `New Automation` link after `Open automations`; it follows the live workspace and is omitted without one.
- `components/runs/runs-list-page.tsx` adds a primary creation link beside Refresh, routes the empty guidance to the same workspace editor, and renders a centered 28 px painted span in a touch-sized link with the full accessible name. Refresh uses the shared icon touch sizing.
- `components/automations/managed-automation-import-dialog.tsx` drops the unconditional `min-h-11`, so Export, Import YAML, and New Automation share the 28 px desktop height and 44 px touch minimum.
- Empty-state and mobile creation links (`runs-page-client.tsx`, mobile navigation sections) use the active workspace `/automations/new` destination; the settings list New button uses the shared workspace href helper.
- Added the localized short `new` label to all supported `automations.json` locales.

Extended tests:

- `automations-section.test.tsx`: keeps one create link as definitions change; follows active workspace; omits creation without a workspace.
- `runs-list-page.test.tsx`: creation href follows the live workspace, stays beside Refresh with existing automations, and is omitted without a workspace; empty CTA uses the workspace editor href.
- E2E: direct sidebar/overview navigation with one automation, desktop settings toolbar height, phone geometry at 320/393 px and settings touch sizing.

Verification evidence:

- Unit/component: 4 files, 66 tests passed (`automations-section`, `runs-list-page`, `runs-page-client`, `mobile-automations-section`).
- Typecheck, oxlint, i18n check, spec validation, and `git diff --check` passed.
- Chromium managed run: `tests/automations-sidebar.spec.ts` (7 passed) and `tests/plugins/managed-automation.spec.ts` (1 passed).
- Mobile-chrome managed run: `tests/layout/mobile-navigation-hierarchy.spec.ts` (7 passed), including 320 px and 393 px layouts.

Review remediation:

- Added causal `automation.list` waits and removed custom visibility budgets in the new sidebar and overview E2E cases.
- Extended the phone E2E to verify computed label display at 767 px and 768 px, hit-testing and creation navigation at 320 px, and awaited settings list data before sizing checks.
- Aligned French (`Nouvelle`), Korean (`새`), and European Portuguese (`Nova`) short labels with their full accessible names.
- Added fresh-checkout install and E2E prerequisite commands to this work order.
- Re-ran typecheck, oxlint, i18n check, docs validation, Chromium `automations-sidebar` (7 passed), and mobile-chrome `mobile-navigation-hierarchy` (7 passed).

Limitations: none known. No backend or persistence changes were required.
