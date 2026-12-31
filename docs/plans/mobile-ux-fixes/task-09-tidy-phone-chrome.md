---
id: "09-tidy-phone-chrome"
specification_version: 1
title: "Tidy phone headers and toolbars"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-MOBILE-TASK-NAVIGATION-005
acceptance_criteria:
  - AC-UI-MOBILE-TASK-NAVIGATION-005.2
  - AC-UI-MOBILE-TASK-NAVIGATION-005.3
  - AC-UI-MOBILE-TASK-NAVIGATION-005.4
  - AC-UI-MOBILE-TASK-NAVIGATION-005.5
system_design:
  - ../../specs/ui/system-design/phone-task-feedback.md
---

# Task 09: Tidy phone headers and toolbars

## Summary

The step navigator becomes one even row, header actions get quieter and the Changes toolbar gets even edges.

## In scope

- Phone layout of the step navigator, board header, navigation menu header and Changes toolbar.

## Out of scope

- Desktop layout, and removing or moving any action.

## Acceptance

- equal 36px faces, one text line and no page scroll.
- Select tasks visible and borderless, and the workspace name uses the free width.
- equal side space and no icon at or past the edge.

## UI mocks

View `ui-06` in `mocks.html`: one-row step navigator, borderless Select tasks and a compact menu header
(AC 005.2 to 005.4). The Changes toolbar (AC 005.5) has no mock: it keeps its layout and gains equal
side space.

## Scenarios

```json
{"version": 1, "inputs": ["apps/web/components/kanban/mobile-column-tabs.tsx", "apps/web/components/kanban-board.tsx", "apps/web/components/navigation/app-nav-sheet.tsx", "apps/web/components/navigation/mobile-sidebar-customization.tsx", "apps/web/components/task/changes-panel-header.tsx", "apps/web/e2e/tests/kanban/mobile-kanban-navigation.spec.ts", "apps/web/e2e/tests/layout/mobile-unified-navigation.spec.ts", "apps/web/e2e/tests/task/mobile-changes-panel.spec.ts"], "scenarios": [{"id": "navigator", "ac": ["AC-UI-MOBILE-TASK-NAVIGATION-005.2"], "owner": "09-tidy-phone-chrome", "setup": "a 320px phone board with long workflow and step names", "action": "measure the selector and arrows", "expected": "equal 36px faces, one text line and no page scroll", "check": "extend mobile-kanban-navigation.spec.ts", "surfaces": ["phone/board"]}, {"id": "headers", "ac": ["AC-UI-MOBILE-TASK-NAVIGATION-005.3", "AC-UI-MOBILE-TASK-NAVIGATION-005.4"], "owner": "09-tidy-phone-chrome", "setup": "the phone board and navigation menu", "action": "inspect Select tasks and the menu header", "expected": "Select tasks visible and borderless, and the workspace name uses the free width", "check": "extend mobile-unified-navigation.spec.ts", "surfaces": ["phone/navigation"]}, {"id": "toolbar", "ac": ["AC-UI-MOBILE-TASK-NAVIGATION-005.5"], "owner": "09-tidy-phone-chrome", "setup": "a 320px phone Changes view with every toolbar action", "action": "measure the toolbar icons", "expected": "equal side space and no icon at or past the edge", "check": "extend mobile-changes-panel.spec.ts", "surfaces": ["phone/changes"]}]}
```

## Verification

- navigator (AC-UI-MOBILE-TASK-NAVIGATION-005.2): a 320px phone board with long workflow and step names; measure the selector and arrows; expect equal 36px faces, one text line and no page scroll. Check: extend mobile-kanban-navigation.spec.ts.
- headers (AC-UI-MOBILE-TASK-NAVIGATION-005.3, AC-UI-MOBILE-TASK-NAVIGATION-005.4): the phone board and navigation menu; inspect Select tasks and the menu header; expect Select tasks visible and borderless, and the workspace name uses the free width. Check: extend mobile-unified-navigation.spec.ts.
- toolbar (AC-UI-MOBILE-TASK-NAVIGATION-005.5): a 320px phone Changes view with every toolbar action; measure the toolbar icons; expect equal side space and no icon at or past the edge. Check: extend mobile-changes-panel.spec.ts.

```bash
(cd apps && pnpm install --frozen-lockfile)
make build-backend build-web
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/kanban/mobile-kanban-navigation.spec.ts tests/layout/mobile-unified-navigation.spec.ts tests/task/mobile-changes-panel.spec.ts)
```

## Files likely touched

- `apps/web/components/kanban/mobile-column-tabs.tsx`
- `apps/web/components/kanban-board.tsx`
- `apps/web/components/navigation/app-nav-sheet.tsx`
- `apps/web/components/navigation/mobile-sidebar-customization.tsx`
- `apps/web/components/task/changes-panel-header.tsx`
- `apps/web/e2e/tests/kanban/mobile-kanban-navigation.spec.ts`
- `apps/web/e2e/tests/layout/mobile-unified-navigation.spec.ts`
- `apps/web/e2e/tests/task/mobile-changes-panel.spec.ts`

## Dependencies

None.

## Risks

- A one-line navigator truncates long workflow names; the drawer still shows them in full.

## Parallelism

`sequential`

## Inputs

- `.agents/skills/mobile-parity/references/control-sizing.md`.

## Results

Completed. Mobile Chrome E2E verified the one-row workflow/step navigator at 320px, compact navigation header, Changes toolbar, and the existing tablet-boundary board behavior. The final focused run passed all targeted cases.
