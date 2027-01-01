---
id: "01-task-detail-create-command"
title: "Restore the task-detail creation command"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-KEYBOARD-ACTIONS-002
acceptance_criteria:
  - AC-TASKS-KEYBOARD-ACTIONS-002.6
system_design:
  - ../../specs/tasks/system-design/task-keyboard-actions.md
---

# Task 01. Restore the task-detail creation command

## Summary

Expose **Create New Task** in the regular task-detail command palette. Route
selection through the existing independent task creation entry point.

## Scope

- Register `task-create` once from the shared task-detail command surface.
  Reuse `common:commandCreateNewTask` and its keywords, the Tasks group,
  the plus icon, and priority 0 from `HomepageCommands`. Keep the shortcut
  display consistent with the shortcut actually available on this surface.
- Call `requestNewTaskCreation` after the palette starts closing. Keep the
  existing dialog and use its workspace, workflow, and focus handling.
- Add the desktop and phone regressions. Add the palette entry point to
  **Create a task** in `docs/public/tasks-and-workflows.md`.

The work order covers regular task detail. Kanban, Office, Improve Kandev,
shortcut dispatch, and task creation semantics keep their existing paths.

## Acceptance

1. On a regular task route, the Commands scope shows one creation row in the
   Tasks group with an empty query. Searching `create task` finds the row.
2. On desktop, open Dockview with a collapsed sidebar and select the result
   with Enter. The palette closes. Exactly one creation form opens and owns
   focus. Cancel leaves the source task open. Opening the form performs no
   creation request.
3. On phone, open **Search tasks** from the navigation menu, select **Commands**,
   and tap the creation row. The row meets the 44px touch minimum. The palette
   closes and the existing phone creation form opens with focus and without
   horizontal overflow.

## ASCII UI preview

UI-01 maps to AC-TASKS-KEYBOARD-ACTIONS-002.6.

```text
Desktop, Cmd/Ctrl+K
  Search [create task]          Commands
  Create New Task

Phone, Search tasks > Commands
  Search [create task]
  Commands | Tasks | ...
  Create New Task               [tap row]
```

The result sits in the existing scroll region. Both entry paths replace the
palette with the standard creation form for that viewport. See the [complete
preview](plan.md#ascii-ui-preview).

## Verification

Use the isolated regular-mode fixture. Seed a task in the active workspace
and open its detail URL. Check `dockview-task-layout` on desktop and the
mobile task header on phone before opening the palette. Run both cases before
the change to confirm that the result row is missing. Run them again after
the change. The tests target the palette entry and focus handoff. Existing task
creation suites cover form submission.

```bash
pnpm --dir apps install --frozen-lockfile
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/command-palette-create-task.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-command-palette-create-task.spec.ts
```

## Files likely touched

- `apps/web/components/task/task-page-inner.tsx`
- `apps/web/e2e/tests/task/command-palette-create-task.spec.ts`
- `apps/web/e2e/tests/task/mobile-command-palette-create-task.spec.ts`
- `docs/public/tasks-and-workflows.md`

## Dependencies

None.

## Risks

- Verify focus after the palette exit and creation form entrance. Keep overlay
  timing changes local to the command if the test demonstrates a conflict.
- Confirm that workspace eligibility matches the regular creation route.
  Avoid queuing a creation request when the active workspace cannot handle it.

## Parallelism

`sequential`

## Inputs

- [Task keyboard actions](../../specs/tasks/requirements/task-keyboard-actions.md)
- [Independent task creation design](../../specs/tasks/system-design/task-keyboard-actions.md#independent-task-creation)
- `HomepageCommands`, `AppSidebarNewTaskItem`, and the existing
  `mobile-command-palette-task-actions.spec.ts` interaction pattern.

## Results

Both cases reproduced the missing row before the fix. Chromium and mobile
Chromium each passed with the rebuilt app. The desktop case confirmed focus
transfer, a single dialog, and cancellation without task creation. The phone
case confirmed tap activation, focus transfer, touch sizing, and viewport fit.

The local run used the same Playwright projects and test fixtures with a
temporary config that omitted the global artifact preflight. The unrelated
send-now fixture build reached the 8 GB process limit. The palette tests
used the normal backend and the production Vite E2E build.
