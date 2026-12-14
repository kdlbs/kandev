---
id: "02-regular-task-views"
title: "Align regular Board and List controls"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-UI-TASK-VIEW-CONTROLS-001
  - REQ-UI-TASK-VIEW-CONTROLS-002
acceptance_criteria:
  - AC-UI-TASK-VIEW-CONTROLS-001.1
  - AC-UI-TASK-VIEW-CONTROLS-001.2
  - AC-UI-TASK-VIEW-CONTROLS-001.3
  - AC-UI-TASK-VIEW-CONTROLS-001.4
  - AC-UI-TASK-VIEW-CONTROLS-001.5
  - AC-UI-TASK-VIEW-CONTROLS-002.1
  - AC-UI-TASK-VIEW-CONTROLS-002.2
  - AC-UI-TASK-VIEW-CONTROLS-002.3
  - AC-UI-TASK-VIEW-CONTROLS-002.4
system_design:
  - ../../specs/ui/system-design/task-view-controls.md
---

# Task 02 Align regular Board and List controls

## Summary

Make Board and List easy to switch and keep the supported scope. Give regular cards space for the task title.

## In scope

- Build the small shared Board/List, Filter, and Display presentation using the existing menu and navigation primitives.
- Retain shared search, valid workflow scope, and compatible repository scope on explicit view changes.
- Add two-line titles and one card details choice. Reuse variable-height card measurement.
- Keep other listing modes, plugin filters, active view state, and archived tasks reachable.

## Out of scope

- Office data grouping and changes to the task move, selection, or archive rules.

## Acceptance

- Board to List to Board keeps search and supported scope. Returning restores a view-specific selection.
- A card can wrap its title with the action and status indicators still visible. The details choice survives reload.
- Phone users can enter a search, reach Filter and Display, and keep the listing within the viewport.

## ASCII UI preview

See [UI-02 Regular Board and List](plan.md#ui-02-regular-board-and-list) and the acceptance IDs above.

```text
Desktop: [Board | List] [Search____________] [Filter] [Display]
         Backlog 2               In progress 2
         Add incident            Update the email templates
         filters by service
Phone:   [Search] [View settings] then [Backlog 2 v]
```

## Verification

Run from the repository root with the dependencies in the plan.

```bash
pnpm --dir apps/web exec vitest run lib/task-listing/view-navigation.test.ts components/kanban-display-dropdown.test.tsx components/kanban-card-title.test.tsx
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/task-listing-view-preferences.spec.ts tests/task/task-list-filters.spec.ts tests/kanban/display-settings-groups.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --no-build --project mobile-chrome tests/task/mobile-task-listing-display.spec.ts tests/task/mobile-task-list-search.spec.ts tests/kanban/mobile-display-settings-groups.spec.ts
```

## Files likely touched

- `apps/web/components/kanban/kanban-header.tsx`
- `apps/web/components/kanban/kanban-header-mobile.tsx`
- `apps/web/components/kanban/mobile-menu-sheet.tsx`
- `apps/web/components/kanban-display-dropdown.tsx`
- `apps/web/components/kanban-card-title.tsx`
- `apps/web/components/kanban-card-content.tsx`
- `apps/web/app/tasks/tasks-list-controls.tsx`
- `apps/web/lib/task-listing/view-navigation.ts`
- `apps/web/e2e/tests/task/task-listing-view-preferences.spec.ts`

Update the relevant English and translated labels in the existing locale namespaces.

## Dependencies

None.

## Risks

- A List query represents one repository. Verify that returning to Board restores a multi-repository selection.
- The existing mobile menu owns presentation and scroll. Verify the List search debounce still admits the latest query once.

## Parallelism

Sequential in the primary session.

## Inputs

- Read the task-view system design and the existing display preferences contract.
- Follow the active mobile view and task search tests.

## Results

Desktop and phone checks passed for the shared controls, search, scope across Board and List, and card details. Existing Pipeline, Graph, Threads, and startup paths were exercised.
