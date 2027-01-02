---
status: active
system: tasks
created: 2026-07-15
updated: 2027-01-01
owners:
  - kandev
---

# Task Archive Confirmation Requirements

## Overview

Users can choose whether user-initiated task archiving requires confirmation.
The safer confirmed behavior remains the default, while experienced users can
archive quickly without changing deletion or programmatic archive behavior.

## Requirements

### REQ-TASKS-ARCHIVE-CONFIRMATION-001: Task Archive Confirmation

**Intent:** Let a user control archive confirmation without changing the
meaning of archive, deletion, or agent-driven operations.

#### Acceptance criteria

- **AC-TASKS-ARCHIVE-CONFIRMATION-001.1:** When the preference is missing or
  enabled, a user archive action shall show the existing confirmation summary
  and optional subtask-cascade control.
- **AC-TASKS-ARCHIVE-CONFIRMATION-001.2:** When the preference is disabled, an
  archive action from any desktop or mobile task surface shall archive only the
  requested task without showing the confirmation dialog or cascading to
  subtasks.
- **AC-TASKS-ARCHIVE-CONFIRMATION-001.3:** When a confirmed archive uses the
  cascade option, the system shall exclude the archived tree from replacement
  task selection.
- **AC-TASKS-ARCHIVE-CONFIRMATION-001.4:** When an active task is archived
  successfully, the rendered task and URL shall change together to a surviving
  task or the task overview.
- **AC-TASKS-ARCHIVE-CONFIRMATION-001.5:** When preference persistence fails,
  the control and subsequent archive behavior shall remain at the previously
  persisted value.
- **AC-TASKS-ARCHIVE-CONFIRMATION-001.6:** When archive execution fails after
  temporary navigation, the system shall restore the available original task
  and URL unless the user has since navigated. Restoration shall not undo an
  archive that the server completed despite an uncertain response.
- **AC-TASKS-ARCHIVE-CONFIRMATION-001.7:** Delete confirmations and
  programmatic, API, CLI, MCP, or agent-driven archive operations shall remain
  unchanged.

### REQ-TASKS-ARCHIVE-CONFIRMATION-002: Archive impact details

**Intent:** Show what an archive of this task will lose or block, so that the
user can cancel in time. The generic cleanup warning stays the baseline.

#### Acceptance criteria

- **AC-TASKS-ARCHIVE-CONFIRMATION-002.1:** When the confirmation for one task is
  open, and archive would delete a worktree with uncommitted files, the
  confirmation shall list its repository and the number of changed files. It
  shall also name the branch when a repository has several worktrees.
- **AC-TASKS-ARCHIVE-CONFIRMATION-002.2:** The list shall omit clean worktrees
  and worktrees that stay because another active task uses them.
- **AC-TASKS-ARCHIVE-CONFIRMATION-002.3:** When a worktree cannot be checked,
  the confirmation shall say so for that repository and still list the others.
- **AC-TASKS-ARCHIVE-CONFIRMATION-002.4:** The details shall never delay or
  disable Cancel or Archive, and shall add no extra consent. When they are late,
  empty, or unavailable, the existing warning shall remain as it is today.
- **AC-TASKS-ARCHIVE-CONFIRMATION-002.5:** When active subtasks depend on this
  task's workspace and have not started, the confirmation shall state how many
  cannot start while this task is archived. It shall hide that statement while
  the user selects "Also archive all subtasks".
- **AC-TASKS-ARCHIVE-CONFIRMATION-002.6:** Reading the details shall not change
  any task, worktree, or repository. It shall be available only to a user who
  can access the task, and shall not reveal host paths or file names.
- **AC-TASKS-ARCHIVE-CONFIRMATION-002.7:** Desktop and phone confirmations shall
  show the same details. They shall remain readable without horizontal
  scrolling.

## Out of scope

- Impact details for bulk archive, or for the subtasks of a cascade.
- Listing unpushed commits. Archive keeps or records the task branch, so those
  commits are not lost.

- Disabling confirmation for deletion or other destructive actions.
- Adding a cascade default when confirmation is disabled.
- Changing the archive request or task-switcher composition.

## System design

- [Task Archive Confirmation System Design](../system-design/archive-confirmation.md)
- [Task removal navigation](removal-navigation.md) defines immediate departure,
  destination eligibility, and conditional recovery for local archive/delete.

## Implementation plans

- [Archive Confirmation Preference](../../../plans/archive-confirmation-preference/plan.md)
- [Cascade Archive Navigation](../../../plans/cascade-archive-navigation/plan.md)
- [Task removal navigation](../../../plans/task-removal-navigation/plan.md)
