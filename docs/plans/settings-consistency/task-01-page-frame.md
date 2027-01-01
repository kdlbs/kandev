---
id: "01-page-frame"
specification_version: 1
title: "Shared page width, headings, and rows"
status: done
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

```json
[{"id":"frame-geometry","attempt":1,"revision":"87f48e3df8d4cb4a9af56a8c763ade85d632517d","digest":"f0b89e0315347ba05e0478311d3fe80ee0810938ae257dd88c66fb225b5567b0","observed":"The standard and wide page frames measured 896px and 1280px, two field columns measured 320px with a shared right edge, workspace tabs aligned, and plugin content stayed inside the frame.","evidence":["/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task01-evidence.json","apps/web/.pr-assets/manifest.json","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task01-unit.log","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task01-desktop-geometry-e2e.log","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task01-desktop-geometry-playwright.log","apps/web/.pr-assets/settings-composition-centers-standard-layouts-workspace-and-plugin-settings-in-their-page-frame--settings-frame-workspaces-repositories.png","apps/web/.pr-assets/settings-composition-centers-standard-layouts-workspace-and-plugin-settings-in-their-page-frame--settings-frame-workspaces-integrations.png","apps/web/.pr-assets/settings-composition-centers-standard-layouts-workspace-and-plugin-settings-in-their-page-frame--settings-frame-plugin-settings.png"],"sha256":{"/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task01-evidence.json":"81d39ed53837f5e424c07a1bde9c09965b2c33c23ca673ef008a0a2306919a89","apps/web/.pr-assets/manifest.json":"3ebcd1e3383e3d4c1d351799664575be360ccb663ee9987b6eeeb369ce97fce1","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task01-unit.log":"21e671ba74a1ccdf899043eae6fa3fd9faf6e3949e3ace079fe5d0be4020855a","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task01-desktop-geometry-e2e.log":"36d4e59def72a16025701dd8ab73596b16767242c8047797f61b3a1544389933","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task01-desktop-geometry-playwright.log":"df5993fec307113b43d6ca2c23cbb293277dd886baeac1b60720d56b68ed0ab8","apps/web/.pr-assets/settings-composition-centers-standard-layouts-workspace-and-plugin-settings-in-their-page-frame--settings-frame-workspaces-repositories.png":"1f21c14058d6f405dfcfa035b19a6fe1d09e50e8dd819b994795c6c2b0f4a733","apps/web/.pr-assets/settings-composition-centers-standard-layouts-workspace-and-plugin-settings-in-their-page-frame--settings-frame-workspaces-integrations.png":"0f5ba757446dd7bdc03750c06667f54895c598d0dfa9b8b2fbcfb9ba2f5a4fab","apps/web/.pr-assets/settings-composition-centers-standard-layouts-workspace-and-plugin-settings-in-their-page-frame--settings-frame-plugin-settings.png":"90e01794ad18f873b690cc03fdfb65334b07c3183ed5fe9851588756821b6392","apps/web/.pr-assets/settings-composition-centers-standard-layouts-workspace-and-plugin-settings-in-their-page-frame--settings-frame-standard.png":"b7f542e3068cb2f3e0e24ba93b4addbfd7915ff187366c5a663f8959816fd782","apps/web/.pr-assets/settings-composition-centers-standard-layouts-workspace-and-plugin-settings-in-their-page-frame--settings-frame-layouts.png":"0cbe4dd0580b7079a683b25e03a181c41a141bcd496d567d343dc7297d9b5b10"},"verdict":"pass","review":{"desktop/standard":{"capture":"apps/web/.pr-assets/settings-composition-centers-standard-layouts-workspace-and-plugin-settings-in-their-page-frame--settings-frame-standard.png","simplicity_verdict":"pass","simplicity":"The centered frame gives rows one consistent start and control edge without extra page-specific layout.","visual_verdict":"pass","visual":"The 896px frame, 24px page title and 14px section type match the approved utility mock; no clipping or divider remains."},"desktop/wide":{"capture":"apps/web/.pr-assets/settings-composition-centers-standard-layouts-workspace-and-plugin-settings-in-their-page-frame--settings-frame-layouts.png","simplicity_verdict":"pass","simplicity":"Layouts uses a wider frame to fit its profile list and workspace preview together.","visual_verdict":"pass","visual":"The 1280px frame matches the approved width mock and keeps its profile controls readable."}}},{"id":"frame-phone","attempt":1,"revision":"87f48e3df8d4cb4a9af56a8c763ade85d632517d","digest":"f0b89e0315347ba05e0478311d3fe80ee0810938ae257dd88c66fb225b5567b0","observed":"The phone view kept switch controls beside readable labels, stacked fields within the page frame and no horizontal overflow; all six mobile composition tests passed.","evidence":["/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task01-evidence.json","apps/web/.pr-assets/manifest.json","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task01-mobile-e2e.log","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task01-phone-capture-e2e.log","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task01-phone-capture-playwright.log"],"sha256":{"/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task01-evidence.json":"81d39ed53837f5e424c07a1bde9c09965b2c33c23ca673ef008a0a2306919a89","apps/web/.pr-assets/manifest.json":"3ebcd1e3383e3d4c1d351799664575be360ccb663ee9987b6eeeb369ce97fce1","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task01-mobile-e2e.log":"ab5e99ecbccade33d5aee6da3dc64b49ea3d49236b2a172d95e858ee53f1e60a","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task01-phone-capture-e2e.log":"e3d8c26613f4372e8398f5eb95b6595c93ed469ec095039b5ac4374086a83cf9","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task01-phone-capture-playwright.log":"4a92e1c8b73983759365d660143ab1eb3ad2b7863875b6942200c278c03526cb","apps/web/.pr-assets/mobile-settings-composition-task-behavior-keeps-grouped-rows-inside-one-phone-scroll-region--settings-frame-phone.png":"47e323d475c811808ce037627510e50e8dafffdf445b9999de013fd149d8ad49"},"verdict":"pass","review":{"phone":{"capture":"apps/web/.pr-assets/mobile-settings-composition-task-behavior-keeps-grouped-rows-inside-one-phone-scroll-region--settings-frame-phone.png","simplicity_verdict":"pass","simplicity":"Switches stay beside labels while other controls use the available row width.","visual_verdict":"pass","visual":"Labels and descriptions remain readable, switches align at the trailing edge, and the page has no horizontal overflow."}}}]
```
