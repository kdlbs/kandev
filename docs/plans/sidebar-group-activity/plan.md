---
created: 2026-12-27
status: implemented
requirements:
  - REQ-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002
system_design:
  - ../../specs/ui/system-design/sidebar-effective-task-tree-state.md
legacy_specs: []
---

# Implementation Plan: Sidebar group activity

## Overview

Show a slow yellow ring around a resting parent's check while any of its subtasks is running.

## Scope

### In scope

- A running-subtask count in sidebar pages and the local evaluator.
- The parent indicator, tooltip and accessible label on desktop and phone.

### Out of scope

- A visible running count in the row.
- Kanban cards, graphs and task headers.
- Changes to grouping, sorting or task state.

## Technical approach

Count running descendants in the existing server walk that already counts subtasks, and mirror it in the local evaluator. Pass the number to the row and render one new icon from the existing spinner and icon set. No new event, setting, dependency or migration is needed.

## ASCII UI preview

The icon behavior is required. Spacing is illustrative.

UI-01: Resting parent with running subtasks (002.1, 002.3, 002.4)

```text
Before, collapsed   (green ring + check)         Pi Roam   5m  > 16
After, collapsed    (yellow slow ring + check)   Pi Roam   5m  > 16
After, expanded     (yellow slow ring + check)   Pi Roam       v 16
                      -> (yellow 1s spinner)     Child, running
Not started         (yellow slow ring)           Parent    5m  > 3
Needs input         (question, no ring)          Parent    5m  > 3
```

Phone uses the same row and icon in the task switcher sheet.

## Tests

| Criterion | Evidence |
| --- | --- |
| 002.1, 002.4 (count) | SQLite and local conformance tests using the shared fixture; focused query test |
| 002.1, 002.2, 002.3, 002.5, 002.6 | `task-item-group-activity.test.tsx` |

## E2E tests

| Criterion | File | Project |
| --- | --- | --- |
| 002.1, 002.2, 002.4 | `sidebar-group-activity.spec.ts` | chromium |
| 002.4, 002.6 | `mobile-sidebar-group-activity.spec.ts` | mobile-chrome |

## Work orders

- [x] [Task 01: Show group activity on the parent](task-01-group-activity.md)

## Verification results

Passed: focused Go and web unit tests, typecheck, translation checks, lint, and one desktop and one phone browser test on macOS. On a 100,000-task SQLite database the first page took 418 ms before and 417 ms after with no grouping, and 994 ms before and 701 ms after when grouped by state. Cold runs of the grouped page took 711 ms and 700 ms, so the difference is cache noise. PostgreSQL and hosted CI were not run.

## Decisions

- 2026-12-27: Failed and cancelled parents get the ring too, because they show a check today. The system design already said so; the work order now tests it.

## Risks

- The extra flag check runs for every descendant of the visible page, so large trees need a query timing comparison.
- Counts follow the sidebar refresh, so the ring can start or stop up to about two seconds after the subtask under heavy updates.
- At 14 px the ring and check must remain legible in light and dark themes.
