---
status: draft
system: tasks
created: 2026-12-17
owners:
  - kandev
---

# Task actions for command palette results

## Overview

Users can act on a task they find without leaving their current work. Tasks owns the choice of subject, action eligibility and consequences.
The [existing task commands](task-keyboard-actions.md) still act on the open task. Only an explicit request for result actions changes the subject.

## Terminology

A **result** is a task row in Commands or Tasks, including a conversation match or an [archived match](command-panel-archived-task-results.md).
**Mod** means Command on macOS and Control elsewhere. Desktop includes the desktop browser layout and the desktop app.

## Requirements

### REQ-TASKS-PALETTE-ACTIONS-001: Actions for one result

#### Acceptance criteria

- **AC-TASKS-PALETTE-ACTIONS-001.1:** Right-clicking a desktop result shall highlight that row and open its Actions panel in place. The panel shall identify the task. The palette shall suppress the native context menu for that row. Opening Actions shall leave the route, active task and sidebar selection unchanged. This shall also work from the board with no open task.
- **AC-TASKS-PALETTE-ACTIONS-001.2:** The desktop footer shall offer Actions for the highlighted result only. A primary click, ordinary Enter or the first action, Open task, shall retain normal navigation, including the matched conversation session. Other results and commands shall keep their existing behavior.
- **AC-TASKS-PALETTE-ACTIONS-001.3:** After Open task, users shall have every applicable single-task sidebar action in the same groups. This includes marking, editing, relationships, moves, eligible plugins and removal. Availability shall reflect archive state, permissions, workflow, pending operations and current plugin contributions. Duplicate shall remain disabled. No action shall use a sidebar multi-selection.
- **AC-TASKS-PALETTE-ACTIONS-001.4:** Opening Actions by any entry point shall focus action search immediately. Users shall be able to type to filter choices, use arrows to select and press Enter or click to choose. Nested choices shall replace the action list. No match shall show a localized empty state. A disabled or missing choice shall never execute. The panel shall expose the task name, search field and selection to assistive technology.
- **AC-TASKS-PALETTE-ACTIONS-001.5:** Back or Escape shall return one level with its filter and selection intact. At the action root, dismissal shall restore the palette query, scope, result highlight, scroll position and search focus. Clicking outside Actions shall dismiss it without activating anything underneath. A subsequent Escape at the palette root shall close the palette.
- **AC-TASKS-PALETTE-ACTIONS-001.6:** An enabled action shall run once for the named task. Forms shall receive focus after the palette closes. Existing confirmation preferences, cancellation, cleanup choices, failure feedback and [removal navigation](removal-navigation.md) shall apply. Cancellation shall make no change. Removing an unrelated result shall leave the open task in place.
- **AC-TASKS-PALETTE-ACTIONS-001.7:** Result reordering or renaming shall never redirect an action. While task details load, mutations shall remain unavailable. A failed lookup shall offer recovery. Loss of the result, access or workspace shall invalidate its choices. If the task disappears, focus shall return to the search field with a valid remaining selection or none. Late replies shall never replace another task's choices or form.
- **AC-TASKS-PALETTE-ACTIONS-001.8:** At every level, the desktop panel shall place search directly below the task title and above the choices. The title and search field shall stay fixed while the choices scroll. All new copy shall use the user's locale. Phones shall retain direct result navigation and the existing task picker action sheet. A layout change shall dismiss the desktop submenu without executing anything.

### REQ-TASKS-PALETTE-ACTIONS-002: Configurable keyboard entry

#### Acceptance criteria

- **AC-TASKS-PALETTE-ACTIONS-002.1:** With a desktop task result highlighted, a fresh Mod+K press shall open the same panel and focus action search by default. The shortcut shall take precedence over the palette toggle for this selection. Pressing it again inside Actions shall return to results. Holding the key, composing text or handling the event elsewhere shall never trigger another action.
- **AC-TASKS-PALETTE-ACTIONS-002.2:** Preferences > Keyboard Shortcuts shall let users record, clear, reset and save the result shortcut independently of the palette opener. The saved choice shall survive reload. Actions shall show the effective platform shortcut, or no key hint when cleared. Clearing shall retain pointer access. Editing the setting shall preserve normal typing, navigation and confirmation keys.
- **AC-TASKS-PALETTE-ACTIONS-002.3:** The intentional overlap with the palette opener shall cause no conflict warning. Other conflicting assignments shall retain existing warnings and precedence. Outside the eligible context the result binding shall claim no event. The existing opener shall still toggle Commands for a command selection and switch other scopes to Commands as before.

## Out of scope

Bulk actions, new task operations, shortcuts for individual actions, changes to search ranking, native operating system shortcuts and a new phone menu.

## Implementation plan

[Desktop task actions](../../../plans/palette-task-actions/plan.md)
