---
created: 2026-12-12
status: implemented
requirements:
  - REQ-TASKS-RECENT-STATUS-001
system_design:
  - ../../specs/tasks/system-design/recent-task-status.md
legacy_specs: []
---

# Implementation plan for recent task status

## Overview

One work order connects the recent task switcher to the current task status.
It covers resolution, recovery, and both existing entry points.

## Scope

Read current status for recent rows, resolve live updates, and keep the
switcher usable while status is unavailable. Session lifecycle, workflow
semantics, visit order, and navigation changes are outside the scope.

## Technical approach

Update `recent-task-switcher-model.ts` to resolve task status from the compact
projection. Update `recent-task-switcher-hooks.ts` to wire current store data
and the open-scoped refresh. Use the existing `fetchTask` API for uncovered
rows and the established `Badge` for current status. Keep visit metadata
compatible with existing entries in `lib/recent-tasks.ts`.

## ASCII UI preview

**UI-01. Recent task row after a turn finishes**

Desktop opens the existing dialog with the task-switch shortcut. On phones,
tap Search tasks in the navigation sheet, select Commands, and tap Open
Recent Task Switcher. The phone uses the same stacked row. Its badge group
wraps to fit, and the list owns vertical scrolling.

```text
Before                    After status arrives
Fix import                Fix import
[Running] [Repository]    [Turn Finished] [Repository]

Status pending or unavailable
Fix import
[Repository]
```

The title stays above the badges. The row stays selectable in all states.
Spacing is illustrative. The badge texts use the existing labels.
Covers `AC-TASKS-RECENT-STATUS-001.1` through `.3`.

## Tests

- Extend `recent-task-switcher-model.test.ts` to cover a compact update
  replacing a cached Running state, no primary session, and a running
  secondary session. Covers `.1` and `.2`.
- Test the refresh hook with a deferred older read and a newer live summary.
  Cover close, reopen, and a failed row alongside a successful row.
  Covers `.1` through `.3`.

## E2E tests

- `recent-task-switcher.spec.ts`, Chromium. Seed legacy Running history for a
  previous visit. Open the shortcut while viewing another task. Assert the
  corrected status and selection. Assert that an open row follows the next
  compact update. Covers `.1` through `.3`.
- `mobile-recent-task-status.spec.ts`, Mobile Chrome. Reach the same switcher
  through Search tasks and Commands. Assert the corrected badge and tap
  the row to navigate. Covers `.1` and `.3`.

## Work orders

- [x] [Task 01. Resolve current recent task status](task-01-resolve-status.md)

## Verification results

The focused Vitest run passed 32 tests. Chromium passed five switcher tests,
and Mobile Chrome passed the phone command test. Both browser regressions
reproduced the saved Running badge on the old build. The work order records
the verification commands and the local fixture limits.

## Risks

- The reported instance was not inspected. Both browser tests reproduced
  the stale badge on the baseline build.
- A task can belong to a workspace whose live feed is absent. Its
  open-scoped read must go through the existing authorization checks.
