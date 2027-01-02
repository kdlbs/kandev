---
status: draft
system: tasks
created: 2026-12-21
owners:
  - kandev
---

# Clear All Task Repositories Requirements

## Overview

A task draft can hold many selected rows: local checkouts, saved and remote
repositories, and host folders. Removing them one chip at a time is slow when a
user changes their mind about the whole selection. This capability adds one
action that removes every selected row from the task-creation repository picker
in a single step and leaves the draft in the same explicit empty state as
removing the last row.

Tasks owns this contract because the rows are task-creation input. Workspaces
owns stored repositories and sets; this action does not modify them.

## Terminology

- **Selected row:** One entry of the ordered task draft: a local repository, a
  remote repository, or a host folder, as defined in
  [mixed repository selection](mixed-repository-selection.md).
- **Clear all:** The single action that removes every selected row from the
  current draft.
- **Scratch state:** The explicit empty-selection state in which task creation
  uses an empty scratch workspace, per AC-TASKS-MIXED-REPOSITORIES-004.4.

## Requirements

### REQ-TASKS-CLEAR-REPOSITORIES-001: One action clears the draft

**Intent:** A user who wants to discard the whole selection removes every row
without pressing each chip's removal control.

**User story:** As a user creating a task, I want to clear all selected
repositories and folders in one click, so that I can start over without
removing rows one by one.

#### Acceptance criteria

- **AC-TASKS-CLEAR-REPOSITORIES-001.1:** When two or more rows are selected,
  the system shall offer a clear-all action that removes every selected row,
  including local rows, remote rows, and folder rows, in one step without a
  confirmation dialog.
- **AC-TASKS-CLEAR-REPOSITORIES-001.2:** After a clear, the draft shall be
  explicitly empty: the scratch state shall apply, the full Add label shall
  return, and the empty-state presentation shall follow
  AC-TASKS-MIXED-REPOSITORIES-004.4.
- **AC-TASKS-CLEAR-REPOSITORIES-001.3:** A cleared draft shall be marked as a
  deliberate user edit. Delayed defaults such as last-used restoration,
  repository autopick, and branch discovery shall not repopulate the cleared
  rows.
- **AC-TASKS-CLEAR-REPOSITORIES-001.4:** Clearing shall apply the same
  executor adjustment as removing the final row, which is the existing
  all-sources-removed behavior. It shall not otherwise change the executor,
  saved repositories, repository sets, or stored last-used contents.
- **AC-TASKS-CLEAR-REPOSITORIES-001.5:** The clear-all action shall not be
  offered when fewer than two rows are selected. Removing a single remaining
  row keeps its existing per-row removal control.

### REQ-TASKS-CLEAR-REPOSITORIES-002: Consistent creation surfaces

**Intent:** Desktop and phone users get the same outcome through controls that
match their surface, and the action is discoverable and accessible.

#### Acceptance criteria

- **AC-TASKS-CLEAR-REPOSITORIES-002.1:** New Task and editable New Subtask
  shall show a labeled clear-all control next to the Add control on desktop
  when two or more rows are selected, and shall hide it when the selection is
  empty, holds a single row, or the sources are locked.
- **AC-TASKS-CLEAR-REPOSITORIES-002.2:** On phones, the repository management
  sheet shall offer the clear-all action as a touch target of at least 44 CSS
  pixels when two or more rows are selected, and shall hide it under the same
  conditions.
- **AC-TASKS-CLEAR-REPOSITORIES-002.3:** The control shall be keyboard
  reachable, carry an accessible name, and disclose through its label,
  tooltip, or hint that all selected repositories and folders are removed.
  When the control disappears as a result of the action, focus shall move to
  the Add control instead of being lost.
- **AC-TASKS-CLEAR-REPOSITORIES-002.4:** All clear-all copy shall be
  localized for every supported locale.

## Compatibility and exclusions

- Quick Chat keeps its existing repository picker without a clear-all action.
- The legacy remote/local compatibility branches of the picker row are not
  extended; current creation surfaces always use the unified selection list.
- Clearing is draft-local: no server state, saved set, or last-used preference
  is written by the action itself.
- Undo of a clear is out of scope; cleared rows can be re-added from the
  picker.

## Related contracts

- [Mixed repository selection](mixed-repository-selection.md)
- [System design](../system-design/task-create-clear-repositories.md)
- [Implementation plan](../../../plans/task-create-clear-repositories/plan.md)