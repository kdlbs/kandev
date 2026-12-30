---
status: active
system: ui
created: 2026-09-09
owners:
  - kandev
---

# Sidebar Effective Task Tree State Requirements

## Overview

Saved sidebar views render a parent task and its nested child tasks as one tree. When a view
groups or sorts by state, the tree must remain discoverable as active while any included member
is running, even when the parent itself is ready for review, waiting for input, or complete.

The UI system owns this derived presentation contract. The task system remains authoritative for
each task's persisted state and each session's runtime state.

## Terminology

- **Included task tree:** A root task and every nested descendant that remains in the active
  sidebar view after filtering.
- **Effective tree state:** The derived state used only to place and sort an included task tree.
  It does not replace any member's own state.

## Requirements

### REQ-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-001: Active Task Tree Placement

**Intent:** Users can find all active delegated work in the sidebar without mistaking an active
task tree for completed work.

**User story:** As a user, I want a task tree with running child work to remain in progress, so
that parent readiness or completion does not hide active delegated work.

#### Acceptance criteria

- **AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-001.1:** When an included descendant is in progress,
  state grouping shall place the root and its included descendants in the **In progress** group,
  even when the root is ready for review, waiting for input, failed, cancelled, or completed.
- **AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-001.2:** When no included member is in progress but an
  included member is scheduling, state grouping shall place the tree in the **Scheduling** group.
- **AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-001.3:** State grouping shall place a task tree in the
  **Completed** group only when the root and every included descendant are completed.
- **AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-001.4:** Each parent and descendant row shall retain
  its own state indicator and accessible state label; effective tree state shall change only tree
  placement and state sorting. The group activity cue in requirement 002 supplements a resting
  parent's indicator without changing its state.
- **AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-001.5:** State sorting shall use the same effective
  tree state as state grouping.
- **AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-001.6:** Desktop and mobile task sidebars shall derive
  the same effective state for the same included task tree.
- **AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-001.7:** A descendant excluded by the active sidebar
  filters shall not affect the visible tree's effective state.

### REQ-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002: Group activity on the parent row

**Intent:** A parent that is at rest shows when work continues beneath it, even while collapsed.

**User story:** As a user, I want to see on a parent row that its subtasks are working, so that a
collapsed group does not look finished.

#### Acceptance criteria

- **AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002.1:** While at least one included descendant at any
  depth has a running session, a parent whose own indicator is a check shall keep the green check
  and show a rotating yellow dashed ring in place of the check's outline. A parent that has not
  started shall show the same ring without a check.
- **AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002.2:** The ring shall take 3 seconds per turn, compared
  with 1 second for a task that is itself running.
- **AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002.3:** A parent that is running, preparing, being
  removed, interrupted, waiting, or requesting input or permission shall keep its existing indicator
  without the ring.
- **AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002.4:** The cue shall be the same whether the parent is
  expanded, collapsed, or has descendants on another sidebar page. When the last included running
  descendant stops, the parent's ordinary indicator shall return without a reload.
- **AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002.5:** The indicator's tooltip and accessible label
  shall state the parent's own state and the number of running subtasks, in every supported locale.
- **AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002.6:** Desktop and phone sidebars shall show the same
  cue without changing row height or alignment. With reduced motion the ring shall be static, and
  hidden rows shall pause it under the persistent status motion contract.
- **AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002.7:** Phone plugin groups shall apply the same
  activity rule to nested parent rows. If running state is unknown in local data, the cue shall
  use authoritative server results rather than counting the unknown task as stopped.

### REQ-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-003: Background work in Status order

**Intent:** Users can find tasks that still have jobs running even when idle tasks have newer activity.

#### Acceptance criteria

- **AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-003.1:** For Status descending, foreground work
  shall precede background-only work (purple), which shall precede idle review rows.
  Ascending shall reverse this priority. Other sort criteria retain their position, so
  Last activity descending as the second rule orders peers newest first within each tier.
- **AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-003.2:** The strongest included activity shall
  determine tree priority even when collapsed. A filtered child shall have no effect.
  Status grouping, individual indicators, running counts and the separate Running sort
  shall retain their existing meanings.
- **AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-003.3:** Desktop and phone shall show the same
  order across local and paginated lists. Starting or finishing background work or resuming
  foreground work shall reposition the tree without a manual reload. Missing activity data
  shall preserve ordinary state ordering until a fresh update restores the correct position.

## Out of scope

- Changing persisted task or session states.
- Changing row icons or labels beyond requirement 002, task-tree nesting, or group-header layout.
- Showing group activity on kanban cards, graphs, or task headers.
- Changing grouping dimensions other than state.
- Making a filtered-out descendant visible solely because it affects the unfiltered tree.
