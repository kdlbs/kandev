---
id: "01-use-distinct-critical-priority-glyph"
title: "Use a distinct Critical priority glyph"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-PRIORITY-VISIBILITY-001
  - REQ-TASKS-PRIORITY-VISIBILITY-005
  - REQ-TASKS-PRIORITY-VISIBILITY-006
acceptance_criteria:
  - AC-TASKS-PRIORITY-VISIBILITY-001.4
  - AC-TASKS-PRIORITY-VISIBILITY-001.5
  - AC-TASKS-PRIORITY-VISIBILITY-001.11
  - AC-TASKS-PRIORITY-VISIBILITY-005.3
  - AC-TASKS-PRIORITY-VISIBILITY-006.3
system_design:
  - ../../specs/tasks/system-design/task-priority-visibility.md
---

# Task 01. Use a distinct Critical priority glyph

## Summary

Render the shared Critical priority badge with `IconChevronsUp`. The kanban,
task switcher, and task list already consume that badge.

## In scope

- Change the Critical entry in `TaskPriorityIndicator` and reuse its color,
  size, position, and accessible name.
- Add the SVG shape comparison and extend the existing desktop and phone
  kanban priority assertions.

## Out of scope

- Session and task state resolution, Office priority, and priority persistence.

## Acceptance

- On desktop and phone, a Critical card has a red double-up chevron beside
  its title. The failed session's warning triangle and High priority's single
  upward arrow are distinguishable from it by shape.
- Task-switcher and task-list Critical badges use the same component, glyph,
  and localized name as the card.

## ASCII UI preview

[Full plan preview](plan.md#ascii-ui-preview)

### UI-01 Critical task card and failed session reference

~~~text
Before
  Task card     Fix checkout refresh  [/!\]           [...]
  Session row   #2   Claude                           [/!\]

After
  Task card     Fix checkout refresh  [^^]            [...]
  Session row   #2   Claude                           [/!\]
~~~

The phone card uses the same inline `title [^^]` group and existing dots
menu. `[^^]` represents stacked up chevrons. This is the rendered check for
`AC-TASKS-PRIORITY-VISIBILITY-001.11`.

### UI-02 Critical task row

~~~text
  Task switcher   [state]  Fix checkout refresh  [^^]
  List view       [state]  Fix checkout refresh  [^^]
~~~

Check the badge in the existing desktop sidebar, phone task picker, and List
view title rows (`AC-TASKS-PRIORITY-VISIBILITY-005.3`,
`AC-TASKS-PRIORITY-VISIBILITY-006.3`).

## Verification

In a fresh worktree, install workspace dependencies before any package command:

~~~bash
pnpm --dir apps install --frozen-lockfile
~~~

First add `renders a Critical priority glyph distinct from a failed session`.
Render `TaskPriorityIndicator` with `priority="critical"` and
`getSessionStateIcon("FAILED")`. Assert both SVGs exist and compare their child
markup to check shape independently of CSS colors and dimensions. Run the
focused check before the mapping change. Its expected failure is the identical
triangle geometry.

~~~bash
(cd apps/web && pnpm exec vitest run components/task/task-priority-indicator.test.tsx -t 'renders a Critical priority glyph distinct from a failed session')
~~~

After the mapping change, assert the visible Critical SVG has Tabler's
`tabler-icon-chevrons-up` class in the existing first-paint desktop and phone
priority scenarios. Compare the rendered card with UI-01 in each viewport.

~~~bash
(cd apps/web && pnpm exec vitest run components/task/task-priority-indicator.test.tsx components/task/task-item-priority.test.tsx app/tasks/rich-task-list-row.test.tsx --reporter=dot)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/kanban/task-priority.spec.ts -- --grep 'renders for critical/high/low')
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/kanban/mobile-task-priority.spec.ts)
git diff --check
~~~

## Files likely touched

- `apps/web/components/task/task-priority-indicator.tsx`
- `apps/web/components/task/task-priority-indicator.test.tsx`
- `apps/web/e2e/tests/kanban/task-priority.spec.ts`
- `apps/web/e2e/tests/kanban/mobile-task-priority.spec.ts`

## Dependencies

The Tabler package and all three badge consumers are present. This work order
has no predecessor.

## Risks

Review the two upward priority glyphs at the normal card size. The existing
High arrow has a shaft and Critical has two stacked chevrons.

## Parallelism

Sequential.

## Inputs

- [Task priority visibility requirements](../../specs/tasks/requirements/task-priority-visibility.md)
- [Task priority visibility system design](../../specs/tasks/system-design/task-priority-visibility.md)

## Results

Implemented the distinct Critical priority glyph.

- Red: the new shape comparison failed with identical `IconAlertTriangle` child
  markup for Critical priority and a failed session. Green: the same test passed
  after the mapping change.
- `TaskPriorityIndicator` now renders `critical` with `IconChevronsUp`. Its red
  theme, 14-pixel slot, position, and localized accessible name are unchanged,
  so the kanban card, task switcher, and task list surfaces share the glyph.
- The three focused indicator and row suites passed 26 tests. Oxlint,
  typecheck, and `git diff --check` passed.
- The desktop `chromium` first-paint scenario and the phone `mobile-chrome`
  priority scenario each passed 1 test with the Critical
  `tabler-icon-chevrons-up` assertion.
