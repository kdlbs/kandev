---
id: "02-board-multi-select-controls"
specification_version: 1
title: "Board and phone multi-select controls and swimlanes"
status: pending
wave: 2
depends_on:
  - 01-workflow-selection-setting
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-BOARD-MULTI-SELECT-FILTERS-002
  - REQ-UI-BOARD-MULTI-SELECT-FILTERS-003
acceptance_criteria:
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-002.1
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-002.2
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-002.3
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-002.4
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-002.5
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-002.6
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-002.7
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-003.1
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-003.2
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-003.3
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-003.4
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-003.5
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-003.6
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-003.7
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-003.8
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-003.9
system_design:
  - ../../specs/ui/system-design/board-multi-select-filters.md
---

# Task 02: Board and phone multi-select controls and swimlanes

## Summary

Replace the single-select workflow and repository menus with All-plus-checkbox
sections on desktop and phone, update the filters summary, and make the board
render exactly the selected workflow lanes with subset-aware reordering.

## In scope

- `kanban-display-dropdown.tsx`, `mobile-display-options.tsx`, summary builder,
  `useKanbanDisplaySettings` handlers, locale keys in all nine locales.
- `workflow-swimlanes.ts`, `swimlane-container.tsx`, reorder merge, navigator
  bounding, demand limiting, one shared selection-apply rule for URL and focus,
  lane loading placeholder.
- Selection-apply rule scope (R3-04, R3-07, R3-10 to R3-13): URL only on the board route,
  user-initiated changes end an override and keep today's history call, automatic changes
  `replaceState` and leave an override alone; toggles compute from the raw selection;
  phone shown entry is local navigator state; focus re-derives on metadata load.

- Round-4 closure R4-01: every selection-written `workflowId` URL carries
  `history.state.workflowSelectionUrl`; only an unmarked, valid parameter is a route
  override; automatic changes rewrite a marked or invalid-parameter URL.

## Out of scope

List query (Task 03), settings contract (Task 01).

## Acceptance

- Two workflows and two repositories can be selected in one popover visit, the
  summary lists them in option order, and the board shows only those lanes.
- Exactly one workflow selected behaves as the single filter did; two or more
  allow reordering that persists without moving unselected workflows.
- Phone shows the same controls with 44px rows and no overflow.

## ASCII UI preview

See [plan UI-01](plan.md#ui-preview); covers `002.1`, `002.2`, `002.3`.

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/kanban-display-dropdown.tsx","apps/web/components/kanban/mobile-display-options.tsx","apps/web/components/display-settings-summary.ts","apps/web/lib/kanban/workflow-swimlanes.ts","apps/web/components/kanban/swimlane-container.tsx","apps/web/components/kanban-board.tsx","apps/web/e2e/tests/kanban/workflow-filter.spec.ts","apps/web/src/locales/en/kanban.json"],"scenarios":[{"id":"select-two-workflows","ac":["AC-UI-BOARD-MULTI-SELECT-FILTERS-002.1","AC-UI-BOARD-MULTI-SELECT-FILTERS-002.3","AC-UI-BOARD-MULTI-SELECT-FILTERS-003.2","AC-UI-BOARD-MULTI-SELECT-FILTERS-002.2","AC-UI-BOARD-MULTI-SELECT-FILTERS-002.5","AC-UI-BOARD-MULTI-SELECT-FILTERS-003.6","AC-UI-BOARD-MULTI-SELECT-FILTERS-003.7","AC-UI-BOARD-MULTI-SELECT-FILTERS-003.8"],"owner":"02-board-multi-select-controls","setup":"three workflows with tasks, two repositories","action":"tick two workflows and one repository, reload","expected":"two lanes only, summary lists names in option order, settings API readback matches, All row clears","check":"managed Playwright chromium and mobile-chrome","surfaces":["desktop","phone"]},{"id":"reorder-subset","ac":["AC-UI-BOARD-MULTI-SELECT-FILTERS-003.3","AC-UI-BOARD-MULTI-SELECT-FILTERS-003.1","AC-UI-BOARD-MULTI-SELECT-FILTERS-003.4","AC-UI-BOARD-MULTI-SELECT-FILTERS-003.5"],"owner":"02-board-multi-select-controls","setup":"workflows A,B,C with A and C selected","action":"drag C above A; then select only A","expected":"persisted order is C,B,A; B keeps its place; single selection disables drag","check":"vitest merge helper plus managed Playwright chromium","surfaces":["desktop"]},{"id":"summary-and-a11y","ac":["AC-UI-BOARD-MULTI-SELECT-FILTERS-002.4","AC-UI-BOARD-MULTI-SELECT-FILTERS-002.6","AC-UI-BOARD-MULTI-SELECT-FILTERS-002.7"],"owner":"02-board-multi-select-controls","setup":"selection with an unknown id and two same-named options","action":"render summary, toggle by keyboard, check locales","expected":"Unavailable shown, both names listed, checked state exposed, all locales carry new keys","check":"vitest plus pnpm run i18n:check","surfaces":["desktop","phone"]}]}
```

## Verification

Use `/tdd`, `/e2e` and `/mobile-parity`.

```bash
(cd apps/web && pnpm exec vitest run components/display-settings-summary components/kanban-display-dropdown components/kanban lib/kanban hooks/use-kanban-display-settings)
(cd apps/web && NODE_OPTIONS=--max-old-space-size=8192 pnpm run typecheck)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm run i18n:ratchet)
(cd apps/web && pnpm e2e:run --project chromium tests/kanban/workflow-filter.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/kanban/mobile-multi-select-board-filters.spec.ts)
```

## Files likely touched

- `apps/web/components/kanban-display-dropdown.tsx`, `kanban/mobile-display-options.tsx`, `display-settings-summary.ts`
- `apps/web/hooks/use-kanban-display-settings.ts`
- `apps/web/lib/kanban/workflow-swimlanes.ts`, `components/kanban/swimlane-container.tsx`, `components/kanban-board.tsx`
- `apps/web/src/locales/*/kanban.json`; E2E specs; `docs/public` if the display options are documented

## Dependencies

Task 01.

## Risks

- File and function size limits in `swimlane-container.tsx`; extract helpers.
- Phone navigator commits a one-element selection (as today) and offers only the
  selected set when two or more are selected (`003.6`).
- Other readers of the focused workflow: Columns control eligibility, bulk
  selection ordering, new-task default (`003.9`).

## Parallelism

`sequential`

## Inputs

- System design `Controls and summary` and `Board projection`.

## Results

Pending.
