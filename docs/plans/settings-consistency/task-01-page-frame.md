---
id: "01-page-frame"
specification_version: 1
title: "Shared page width, headings, and rows"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-SETTINGS-COMPOSITION-006
  - REQ-UI-SETTINGS-TYPOGRAPHY-001
acceptance_criteria:
  - AC-UI-SETTINGS-COMPOSITION-006.1
  - AC-UI-SETTINGS-COMPOSITION-006.2
  - AC-UI-SETTINGS-COMPOSITION-006.3
  - AC-UI-SETTINGS-COMPOSITION-006.4
  - AC-UI-SETTINGS-COMPOSITION-006.5
  - AC-UI-SETTINGS-COMPOSITION-006.6
  - AC-UI-SETTINGS-COMPOSITION-006.7
  - AC-UI-SETTINGS-TYPOGRAPHY-001.4
  - AC-UI-SETTINGS-TYPOGRAPHY-001.5
system_design:
  - ../../specs/ui/system-design/settings-composition.md
---

# Task 01: Shared page width, headings, and rows

## Summary

Every settings page inherits one centered width, one heading scale, and one row layout from the shared shell and primitives. Later orders only remove page-specific exceptions.

## In scope

- The centered column and the wider column for Layouts.
- Revised text roles and removal of the heading divider.
- The 320px control column and reserved icon-action space in `SettingsRow`.
- Removal of page-level widths on Task behavior and Changelog.

## Out of scope

- Conversion of individual page bodies to rows.
- Pickers, dialogs, and errors.

## Acceptance

- Layouts uses 1280px and every other settings route uses 896px, including the frame around plugin-owned content.
- Heading, group gap, and row control geometry come from shared primitives only.

## UI mocks

`final-utility` and `width-b` show the frame: centered column, 24px bold heading without a divider, 14px section titles, and controls on the right.
The views are described in the [plan](plan.md#ui-mocks).

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/settings/changelog-settings.tsx","apps/web/components/settings/layouts/layout-settings.tsx","apps/web/components/settings/settings-card.tsx","apps/web/components/settings/settings-control.ts","apps/web/components/settings/settings-group.test.tsx","apps/web/components/settings/settings-group.tsx","apps/web/components/settings/settings-layout-client.tsx","apps/web/components/settings/settings-typography.tsx","apps/web/components/settings/task-behavior-settings.tsx","apps/web/e2e/helpers/plugin-fixture.ts","apps/web/e2e/tests/settings/mobile-settings-composition.spec.ts","apps/web/e2e/tests/settings/mobile-settings-typography.spec.ts","apps/web/e2e/tests/settings/settings-composition.spec.ts","apps/web/e2e/tests/settings/settings-typography.spec.ts","apps/web/lib/settings/settings-page-width.test.ts","apps/web/lib/settings/settings-page-width.ts"],"scenarios":[{"id":"frame-geometry","ac":["AC-UI-SETTINGS-COMPOSITION-006.1","AC-UI-SETTINGS-COMPOSITION-006.2","AC-UI-SETTINGS-COMPOSITION-006.3","AC-UI-SETTINGS-COMPOSITION-006.4","AC-UI-SETTINGS-COMPOSITION-006.5","AC-UI-SETTINGS-COMPOSITION-006.7","AC-UI-SETTINGS-TYPOGRAPHY-001.4","AC-UI-SETTINGS-TYPOGRAPHY-001.5"],"setup":"Seeded instance at 1800px width","action":"Open one standard page, Layouts, each workspace tab, and one plugin settings page","expected":"Columns are centered at 896px, or 1280px for Layouts; workspace tabs do not move; group gaps are 24px; row fields are 320px and share a right edge; no heading divider","check":"settings-composition.spec.ts and settings-typography.spec.ts measure bounding boxes","surfaces":["desktop/standard","desktop/wide"],"owner":"01-page-frame"},{"id":"frame-phone","ac":["AC-UI-SETTINGS-COMPOSITION-006.6"],"setup":"Pixel 5","action":"Open Task Behavior and Terminal & Editors","expected":"16px side padding, stacked fields, inline switches, no horizontal scrolling","check":"mobile-settings-composition.spec.ts","surfaces":["phone"],"owner":"01-page-frame"}]}
```

## Verification

- `frame-geometry`: Open one standard page, Layouts, each workspace tab, and one plugin settings page. Expected: Columns are centered at 896px, or 1280px for Layouts; workspace tabs do not move; group gaps are 24px; row fields are 320px and share a right edge; no heading divider. Check: settings-composition.spec.ts and settings-typography.spec.ts measure bounding boxes.
- `frame-phone`: Open Task Behavior and Terminal & Editors. Expected: 16px side padding, stacked fields, inline switches, no horizontal scrolling. Check: mobile-settings-composition.spec.ts.

```bash
(cd apps/web && pnpm exec vitest run lib/settings/settings-page-width.test.ts components/settings/settings-group.test.tsx)
(cd apps/web && pnpm e2e:run e2e/tests/settings/settings-composition.spec.ts e2e/tests/settings/settings-typography.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome e2e/tests/settings/mobile-settings-composition.spec.ts e2e/tests/settings/mobile-settings-typography.spec.ts)
```

## Files likely touched

The scenario inputs above.

## Dependencies

None.

## Risks

- Existing tests assert 18px section headings and left-aligned widths. Update each assertion to the amended criterion.
- The save bar and deep-link highlight are positioned against the same column.

## Parallelism

`sequential`

## Inputs

- `settings-layout-client.tsx`: `SettingsShell`.
- `settings-group.tsx`: `SettingsGroup`, `SettingsRow`.
- `settings-typography.tsx`: `SETTINGS_TYPOGRAPHY`, `SettingsPageHeader`.
- Design section "Page frame".

## Results

Pending.
