---
created: 2026-12-02
status: implemented
requirements:
  - REQ-TASKS-KEYBOARD-ACTIONS-002
system_design:
  - ../../specs/tasks/system-design/task-keyboard-actions.md
legacy_specs: []
---

# Restore Create Task in the task palette

## Overview

Open a task directly in Dockview, press Cmd/Ctrl+K, and search for
`create task`. The current registry has no independent task creation command
on this route. `HomepageCommands` registers `task-create` from `KanbanBoard`.
`useRegisterCommands` removes the registration when that component unmounts.
`TaskPageCommandSurfaces` registers session commands, and its sibling
`TaskCommands` handles actions on the current task. Neither registers
`task-create`. Both browser tests reproduced the missing row.

## Scope

Restore the palette entry on regular task detail pages on desktop and phones.
Reuse the existing independent task creation flow and the Kanban palette label.
Kanban keeps its current handler. Office and Improve Kandev creation flows,
other routes, and standalone keyboard bindings are outside the repair.

## Technical approach

Register the command at the task-detail command surface in
`apps/web/components/task/task-page-inner.tsx`. Use the existing task creation
request and sidebar listener. The listener remains mounted for collapsed
sidebar, hidden New Task row, and phone navigation configurations. Check the
overlay focus handoff in Chromium before deciding if timing needs adjustment.

## ASCII UI preview

UI-01 covers the Commands result list on a regular task detail page.

```text
Desktop, Cmd/Ctrl+K
  Search [create task]          Commands
  Create New Task

Phone, Search tasks > Commands
  Search [create task]
  Commands | Tasks | ...
  Create New Task               [tap row]
```

In the current task palette, the creation row is absent. Both previews show
the new row inside the existing scroll region below the fixed search controls.
With an empty query, the row appears in Tasks. Selection closes the palette
and opens the existing creation form, a desktop dialog or a full-height phone
surface. The phone row reuses the 48px coarse-pointer minimum. The sketch
shows hierarchy and behavior. Spacing is illustrative.

## Work orders

1. [Restore the task-detail command](task-01-task-detail-create-command.md)
   implements AC-TASKS-KEYBOARD-ACTIONS-002.6 and verifies UI-01.

## Verification

The desktop regression opens the palette in Dockview and activates the row
with Enter. The phone regression opens it from the navigation menu and taps
the row. Both tests should fail at the missing command before the repair.
Run the work order's two targeted Playwright commands.

## Verification results

The documentation catalog and specification lint passed. The desktop and phone
regressions failed at the missing row before the fix and passed afterward.
Both ran against the rebuilt Vite app and isolated backend. The local browser
run skipped the global artifact preflight for an unrelated Go fixture.

## Risks

The palette and creation form both manage focus. Verify focus reaches the form
and that only one creation dialog opens. Preserve the active workspace and
workflow defaults by using the existing creation request. Keep the command
registration outside viewport-specific layouts to avoid duplicate rows.
