---
created: 2026-12-14
status: implemented
requirements:
  - REQ-TASKS-PRIORITY-VISIBILITY-001
  - REQ-TASKS-PRIORITY-VISIBILITY-005
  - REQ-TASKS-PRIORITY-VISIBILITY-006
system_design:
  - ../../specs/tasks/system-design/task-priority-visibility.md
legacy_specs: []
---

# Implementation plan for a distinct Critical priority icon

## Overview

Give Critical task priority a distinct shape so people can distinguish urgency
from session failure at a glance. One work order adds a regression test, swaps
the glyph in the shared priority indicator, and checks its desktop and phone
rendering.

The tasks system owns the indicator because it presents priority from the
durable task record. The
[task priority requirement](../../specs/tasks/requirements/task-priority-visibility.md)
already distinguished priority levels from one another.
`AC-TASKS-PRIORITY-VISIBILITY-001.11` captures the distinction from failed sessions.

## Root cause and reproduction

`TaskPriorityIndicator` maps `critical` to `IconAlertTriangle`.
`getSessionStateIcon` resolves `FAILED` to the same Tabler glyph.
The kanban title row and the session dropdown row each draw it in red.

1. Select **Priority → Critical** from a kanban task card's menu.
2. Open the session dropdown for a task with a failed session and compare the
   status glyph with the glyph beside the kanban card title.

A temporary Vitest render of `TaskPriorityIndicator` with `priority="critical"`
and `getSessionStateIcon("FAILED")` produced identical SVG child markup. A
second render confirmed that `IconChevronsUp` uses different paths in the same
view box. [GitHub issue #5877](https://github.com/kdlbs/kandev/issues/5877)

## Scope

### In scope

- Critical priority beside the title on kanban cards, in desktop and mobile
  task-switcher rows, and in compact and detailed task-list rows.
- A regression for shape and rendered checks at the existing desktop and
  phone entry points.

### Out of scope

- Task and session status mappings, Office priority controls, and priority
  write paths.

## Technical approach

Use the existing Tabler `IconChevronsUp` export for the Critical entry in
`PRIORITY_ICONS` in `apps/web/components/task/task-priority-indicator.tsx`. Keep
the badge's current 14-pixel slot, red theme classes, and localized accessible
name. `KanbanCardPriorityIndicator`, `TaskItemLeadingBadges`, and
`PrimaryTaskLine` already render the shared component, so one mapping supplies
the shape to all three surfaces.

## ASCII UI preview

### UI-01 Critical task card and failed session reference

Desktop board and phone kanban cards share the title row. The menu dots still
open **Priority**. The second row shows the reference status glyph in the
desktop chat toolbar's open **Sessions** menu.

~~~text
Before
  Task card     Fix checkout refresh  [/!\]           [...]
  Session row   #2   Claude                           [/!\]

After
  Task card     Fix checkout refresh  [^^]            [...]
  Session row   #2   Claude                           [/!\]
~~~

### UI-02 Critical task row

After the fix, the desktop sidebar and phone task picker show the same badge
in the shared task-switcher row. The List view shows it on the row's title line.

~~~text
  Task switcher   [state]  Fix checkout refresh  [^^]
  List view       [state]  Fix checkout refresh  [^^]
~~~

`[^^]` represents two stacked upward chevrons. `[/!\]` represents the warning
triangle. The drawings show shape and position. The badge stays inside the
existing inline content of the card or row. UI-01 maps to
`AC-TASKS-PRIORITY-VISIBILITY-001.11`. UI-02 maps to
`AC-TASKS-PRIORITY-VISIBILITY-005.3` and `AC-TASKS-PRIORITY-VISIBILITY-006.3`.

## Tests

- Add `renders a Critical priority glyph distinct from a failed session` to
  `apps/web/components/task/task-priority-indicator.test.tsx`. The SVG shape
  assertion fails on today's shared triangle and passes with the new glyph.
- Run the existing task-switcher priority and task-list row suites for
  placement and accessible labels.

## E2E tests

| Project | Existing scenario | Check |
| --- | --- | --- |
| `chromium` | `tests/kanban/task-priority.spec.ts`, Critical card first paint | The visible Critical icon is the double-up chevron. |
| `mobile-chrome` | `tests/kanban/mobile-task-priority.spec.ts`, phone priority flow | The phone card shows the same glyph and the existing dots menu changes priority. |

These scenarios cover the card wiring of `AC-TASKS-PRIORITY-VISIBILITY-001.11`.
The shared-indicator regression covers the comparison with the failed-session glyph.

## Work orders

1. [x] [Use a distinct Critical priority glyph](task-01-use-distinct-critical-priority-glyph.md)

## Verification results

- Red: the new shape comparison failed against the old mapping with identical
  `IconAlertTriangle` child markup for Critical priority and a failed session.
  Green: the same test passed after the mapping change.
- The three focused indicator and row suites passed 26 tests. Oxlint,
  typecheck, and `git diff --check` passed.
- The desktop `chromium` first-paint scenario and the phone `mobile-chrome`
  priority scenario each passed 1 test with the Critical
  `tabler-icon-chevrons-up` assertion.
- Implementation checks are complete in the work order.

## Risks

Critical and High both point upward. The double chevron and the existing
single upward arrow need to read distinctly in the 14-pixel slot. Review the
desktop and phone cards at their normal rendered size.
