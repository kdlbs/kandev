---
created: 2026-12-20
status: implemented
requirements:
  - REQ-UI-PANEL-TOOLBARS-001
system_design:
  - ../../specs/ui/system-design/panel-toolbars.md
legacy_specs: []
---

# Mobile Plan toolbar alignment

## Overview

Open **Views > Plan** on a phone with a populated plan. The screenshot shows
Implement near the center with empty space before it. In
`apps/web/components/task/task-plan-panel-header.tsx`, `PlanPanelHeader` passes
an empty left slot and all three actions to the right slot of
`PanelHeaderBarSplit`. Its flexible spacer absorbs the available width before
Implement. A Chromium reproduction with estimated control widths at 393px
gave a 126px leading gap and a 10px trailing gap.

## Scope

UI owns [toolbar geometry](../../specs/ui/requirements/panel-toolbars.md).
Change only horizontal spacing in the main Plan header. Preserve desktop
grouping, dimensions, labels, menus, editor scrolling and all action handlers.
Exclude chat, task state, workflow routing and other panels.

## Technical approach

Extend the phone regression first. Then apply the
[Plan action alignment design](../../specs/ui/system-design/panel-toolbars.md#plan-action-alignment)
in one work order. Reuse the fixed header and trailing tools pattern from
`mobile/mobile-file-viewer-panel.tsx`. Keep frequent actions inline above the
plan so the user can read and act without opening another sheet.
The existing mobile layout owns viewport and safe areas. The editor remains
the vertical scroll region.

## ASCII UI preview

UI-01. Phone, Views > Plan. UI-02. Desktop, Plan panel.
Both show a saved plan. Brackets represent controls, including icon buttons.

```text
UI-01 before |            [Implement|v] [Download] [History]|
UI-01 after  |[Implement|v]             [Download] [History]|
UI-01 empty  |                          [Download] [History]|
UI-02        |                        [Implement|v] [Download] [History]|
```

The fixed row keeps its edges when Implement becomes disabled. An empty
unsent draft hides Implement. Spacing is illustrative. The edge positions
and grouping are required by AC-UI-PANEL-TOOLBARS-001.8.

## Tests

Use browser geometry for .8. The existing header tests cover save behavior.
The existing phone test checks vertical clearance and misses horizontal drift.

## E2E tests

- UI-01, mobile-chrome. Extend `marks the plan implemented and remains disabled after refresh`
  in `apps/web/e2e/tests/task/mobile-plan-toolbar-implement.spec.ts`.
- UI-01 and UI-02, chromium. Extend the geometry checks in
  `apps/web/e2e/tests/task/plan-download-helpers.ts` for phone and desktop.
  Run both download suites to check narrow panels and the desktop Implement
  case to check save and reload. See the [commands](task-01-align-plan-actions.md#verification).

## Work orders

- [x] [Task 01. Align Plan actions](task-01-align-plan-actions.md)

## Verification results

The initial browser test measured 112px of excess space before Implement.
The corrected toolbar matched both insets within 1px. The focused header
suite passed 11 tests. Chromium and mobile-chrome each passed 7 tests.
The narrow desktop test also checks Tab and Shift+Tab after a focus fix.
The tests used a local mock agent and browser emulation.
See the [work order](task-01-align-plan-actions.md#results) for evidence.

## Risks

A disabled tooltip changes the split button's parent. Separate scrolling
groups could hide History in narrow panels. Keep one row across states.
