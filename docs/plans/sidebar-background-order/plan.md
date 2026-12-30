---
created: 2026-12-30
status: implemented
requirements:
  - REQ-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-003
system_design:
  - ../../specs/ui/system-design/sidebar-effective-task-tree-state.md
legacy_specs: []
---

# Implementation Plan: Sidebar background ordering

## Overview

Extend the [sidebar tree contract](../../specs/ui/requirements/sidebar-effective-task-tree-state.md)
in one vertical change. Pin down matching local and server order before exercising live updates.

## Scope

### In scope

Status in existing saved views, filtered trees, paging, desktop and phone.

### Out of scope

Running sort, counts, new preferences, icons and lifecycle changes.
Publication is deferred to the assigned PR step.

## Technical approach

Extend the tree aggregate in `effective-task-tree-state.ts` with a sort-only
priority. Both `compareLocalRule` and `compareSortState` call `stateSortRank`. Feed the same
activity facts into `sidebarStateCTEs` via the authorized service before page
selection. Reuse existing invalidations. No migration or new client option.

## ASCII UI preview

UI-01. Desktop sidebar and phone task list, Status descending then newest activity.
Covers AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-003.1, AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-003.2, AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-003.3 in the desktop and phone live-order tests.

```text
Before                      After                       After tests finish
(yellow) Build    45m       (yellow) Build    45m       (yellow) Build    45m
(green)  Review    1m       (purple) Tests     5m       (green)  Review    1m
(purple) Tests     5m       (green)  Review    1m       (green)  Tests     5m
```

Only row order changes. Parentheses stand for existing icons. Times and names
are illustrative, with no newer activity on job exit. Keep the selected row
and its current styling on both layouts.

## Tests

- AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-003.1 and AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-003.2 use `TestSidebarLocalViewSQLiteConformance` in
  `sidebar_task_query_conformance_test.go`, matching cases in
  `sidebar-local-conformance.test.ts` and “ranks background trees” in
  `apply-view-effective-state.test.ts`.
- AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-003.3 uses `TestSidebarBackgroundPageRefresh` in
  `sidebar_task_query_running_test.go` and the live checks below.

## E2E tests

All three criteria use “live Status order” in
`parked-background-work.spec.ts` (chromium) and
`mobile-parked-background-work.spec.ts` (mobile-chrome).
Compare UI-01 before and after job exit. Check the same tasks through the two-row server page. Exercise filtered descendants in the effective tree suite and keep the Running sort browser cases as controls.

## Work orders

- [x] [Task 01: Rank background tasks in Status views](task-01-status-order.md)

## Verification results

The lint-only test refactor was followed by fresh implementation checks on `6b005bfdda`. The Go suites passed on SQLite and PostgreSQL, all 205 focused web tests and typecheck passed, and six desktop and phone E2E cases passed with four fresh screenshots.

The shared fixture covers parked-only tasks, prompt and generating precedence, and a parked child under an idle parent. All 135 web conformance cases passed in the focused run and again in the five-file run. The matching SQLite suite passed.

The [work order](task-01-status-order.md#verification) records the focused commands.
Frozen dependency installation, typecheck, changed-file Oxlint, formatting, spec validation,
spec lint and diff checks passed. After review corrections, Vitest passed 205 tests in five files. Go conformance
passed with the SQLite fixture and both ranking checks passed on SQLite and PostgreSQL 17.
The focused orchestrator and task service tests verified snapshot cleanup and authorization.
Six Playwright checks passed on the updated inputs, including both live foreground
resume and re-parking journeys and four existing Running controls. The phone journey uses mobile
Chrome emulation. Desktop and phone captures showed the selected row preserved
through the live change. The phone projection now passes parked status to the existing icon.

## Risks

Sorting only loaded rows hides promoted tasks. A stale page can also undo a live move.
