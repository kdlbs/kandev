---
status: active
system: agents
created: 2026-11-03
owners:
  - kandev
---

# Profile Delete Conflict Workspaces Requirements

## Overview

Deleting an agent profile that still has open tasks or quick chats shows a
conflict dialog. The dialog explains what blocks the deletion, where each
affected item lives, and whether it is still active. The user can then cancel,
delete the profile anyway, or archive the affected tasks with it.

The agents system owns this contract because it owns agent profile lifecycle,
including the delete-conflict inventory returned when a profile is in use. The
task system only supplies task facts to that inventory.

## Terminology

- **Delete conflict dialog:** The dialog shown when a profile deletion request
  reports that the profile is still in use.
- **Affected item:** A task or quick chat listed by the delete conflict dialog
  because one of its sessions uses the profile.
- **Affected task:** An affected item that is a task, not a quick chat.
- **Running task:** An affected task with any session that is starting or
  running, whichever profile that session uses.
- **Workspace group:** A sub-heading in the delete conflict dialog that names
  one workspace and lists the affected items that belong to it.

## Requirements

### REQ-AGENTS-PROFILE-DELETE-WORKSPACES-001: Locate affected items by workspace

**Intent:** Let the user find every task and quick chat that blocks a profile
deletion without searching each workspace.

**User story:** As a user deleting an agent profile, I want the in-use warning
to group affected tasks by workspace, so that I can open the right workspace
and deal with them.

#### Acceptance criteria

- **AC-AGENTS-PROFILE-DELETE-WORKSPACES-001.1:** When the delete conflict
  dialog lists tasks, the system shall group them under the existing Tasks
  section into workspace groups, each headed by the name of the workspace that
  contains its tasks, and each task shall appear in exactly one group.
- **AC-AGENTS-PROFILE-DELETE-WORKSPACES-001.2:** When the delete conflict
  dialog lists quick chats, the system shall group them under the existing
  Quick Chats section into workspace groups in the same way.
- **AC-AGENTS-PROFILE-DELETE-WORKSPACES-001.3:** The system shall order
  workspace groups by workspace name (case-insensitive, then workspace ID) and
  items within a group by title (case-insensitive, then task ID), so repeated
  attempts show the same order.
- **AC-AGENTS-PROFILE-DELETE-WORKSPACES-001.4:** When an affected item's
  workspace name is unavailable, the system shall place it in a group headed by
  a localized "Unknown workspace" label instead of hiding the item or showing
  an empty heading.
- **AC-AGENTS-PROFILE-DELETE-WORKSPACES-001.5:** The workspace headings shall
  be localized in every shipped locale, render on desktop and phone layouts,
  and wrap long workspace names inside the dialog's existing scrollable
  conflict body without moving the Cancel or Delete anyway actions out of view.
- **AC-AGENTS-PROFILE-DELETE-WORKSPACES-001.6:** Grouping shall not change
  which items are listed, whether deletion is blocked, or what Delete anyway
  does.

### REQ-AGENTS-PROFILE-DELETE-WORKSPACES-002: Resolve conflicts where deletion starts

**Intent:** Explain a blocked deletion at once, wherever the user started it.

**User story:** As a user deleting a profile from an agents list, I want to see
what blocks the deletion, so that I can decide without repeating the request
on another page.

#### Acceptance criteria

- **AC-AGENTS-PROFILE-DELETE-WORKSPACES-002.1:** When a deletion confirmed from
  a profile row reports a conflict, the system shall open the delete conflict
  dialog on the current page, without an error toast and without navigation.
- **AC-AGENTS-PROFILE-DELETE-WORKSPACES-002.2:** The delete conflict dialog
  shall show the same blockers and offer the same actions from a profile row
  and from the profile page, and its title shall name the profile.
- **AC-AGENTS-PROFILE-DELETE-WORKSPACES-002.3:** When the user cancels the
  dialog opened from a profile row, the system shall keep the profile, stay on
  the current page, and return focus to that row's delete control or to the
  control that opens it.
- **AC-AGENTS-PROFILE-DELETE-WORKSPACES-002.4:** When deletion succeeds from a
  profile row, the system shall remove only that profile from the page and from
  profile selectors, without a page reload.
- **AC-AGENTS-PROFILE-DELETE-WORKSPACES-002.5:** When a routing tier mapping
  blocks deletion, the dialog shall identify the mapping and offer neither
  Delete anyway nor the archive option.

### REQ-AGENTS-PROFILE-DELETE-WORKSPACES-003: Judge affected tasks

**Intent:** Let the user tell stale tasks from tasks in use.

#### Acceptance criteria

- **AC-AGENTS-PROFILE-DELETE-WORKSPACES-003.1:** The dialog shall show each
  affected task's most active session status, in the order running, starting,
  waiting for input, created. For a task that is not a running task, it shall
  also show when a session of that task was last active.
- **AC-AGENTS-PROFILE-DELETE-WORKSPACES-003.2:** When the user activates an
  affected task, the system shall open that task in a new browser tab and keep
  the dialog open.
- **AC-AGENTS-PROFILE-DELETE-WORKSPACES-003.3:** When status or last activity
  is unavailable, the dialog shall still list and link the task and omit the
  missing fact.

### REQ-AGENTS-PROFILE-DELETE-WORKSPACES-004: Archive affected tasks

**Intent:** Let the user retire tasks they no longer need together with the
profile, without risking tasks they want to keep.

#### Acceptance criteria

- **AC-AGENTS-PROFILE-DELETE-WORKSPACES-004.1:** When the dialog lists at least
  one affected task and no hard blocker, it shall offer to archive those tasks.
  The option shall be off each time the dialog opens and shall not include
  quick chats.
- **AC-AGENTS-PROFILE-DELETE-WORKSPACES-004.2:** The option shall state that
  archiving deletes the tasks' Git worktrees and local changes, stops their
  sessions, and leaves subtasks active. When the option is on, the confirm
  action shall state how many tasks it archives, and the dialog shall warn how
  many running tasks will stop.
- **AC-AGENTS-PROFILE-DELETE-WORKSPACES-004.3:** When the user confirms with the
  option on, the system shall archive every affected task listed and delete the
  profile only after all of them are archived. A task that is already archived
  counts as archived.
- **AC-AGENTS-PROFILE-DELETE-WORKSPACES-004.4:** When any task cannot be
  archived, the system shall keep the profile, keep the dialog open, remove
  archived tasks from the list, and identify each task that failed. The user
  shall be able to retry, or turn the option off and delete anyway.
- **AC-AGENTS-PROFILE-DELETE-WORKSPACES-004.5:** While tasks are archived or the
  profile is deleted, the dialog shall show progress, reject repeated
  confirmation, and remain open.
- **AC-AGENTS-PROFILE-DELETE-WORKSPACES-004.6:** When the user confirms with the
  option off, the system shall delete the profile without archiving any task.
- **AC-AGENTS-PROFILE-DELETE-WORKSPACES-004.7:** The dialog's new content and
  actions shall be localized in every shipped locale and usable by keyboard and
  touch on desktop and phone layouts, with the actions visible while the
  conflict body scrolls.

## Out of scope

- Deleting affected tasks from the dialog.
- Selecting individual tasks to archive, and archiving subtasks.
- Reassigning affected tasks to another profile.
- Status or links for quick chats.
- Workspace labels for watcher, automation, routing tier, utility agent, or
  dynamic profile conflict sections; automation and routing tier rows already
  name their workspace.
- Office workspace agent deletion flows.
- Changing which sessions count as using a profile.
