---
status: active
system: tasks
created: 2026-12-04
owners:
  - kandev
---

# Workspace Overview Counts Requirements

## Overview

Workspace overview helps an operator find tasks that wait for input across their
workspaces. The task system owns the count because it owns task and session state.

## Terminology

- **Waiting for input:** The recorded state of an unfinished task's primary session.
- **Partial:** The overview has fewer successful count results than visible workspaces.

## Requirements

### REQ-TASKS-WORKSPACE-OVERVIEW-COUNTS-001: Scoped waiting-input counts

**Intent:** An operator can compare recorded waiting-input counts from the workspace picker on desktop and phone.

#### Acceptance criteria

- **AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.1:** Kanban overview shall obtain counts independently of the Coordinator and Office settings, including on local installs.
- **AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.2:** A browser caller shall receive rows only for workspaces it can read. With Organizations enabled, rows shall belong to the signed-in account's organization. A workspace access lookup failure shall return an unavailable result. The read shall reject agent callers.
- **AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.3:** Each row shall count eligible unfinished tasks whose recorded primary session waits for input. A successful read with no matching tasks shall return zero. Archived, ephemeral, and automation-run tasks are ineligible.
- **AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.4:** Each overview refresh shall obtain counts for all visible Kanban workspaces in one bounded request. The request shall report failed workspace reads as unavailable.
- **AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.5:** After a count read finishes, Workspace overview shall explain when workspace data could not be loaded and offer a retry if a workspace count is unavailable. The total shall include successful counts only. If all counts are unavailable, Workspace overview shall show **Unknown** for the total.
- **AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.6:** The desktop and phone workspace pickers shall offer Kanban overview when the current identity can read at least two Kanban workspaces in its active organization or local installation. Office workspaces do not count toward the threshold or appear in this overview. The broader Integrated Control dashboard requires running Coordinator Proposals or higher. The count read shall use existing state only.

- **AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.7:** The first section shall list tasks needing attention across eligible boards, with each task’s title, board, recorded reason and original task link. When every eligible board reports no matching tasks, show one quiet-state message with the board count. Incomplete reads shall retain available tasks and offer retry.
- **AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.8:** Below attention, show the distinct running-task count and number of eligible boards with running work. Expansion shall expose matching task links using the navigation running-task definition.
- **AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.9:** Idle board rows shall be collapsed initially. When Office activity is available, recent activity shall follow the attention and running sections on desktop and phone.

## Related scope

- [Office Workspace Overview](../../office/requirements/workspace-overview.md) owns Office agent, approval, and activity data.
- [Workspace overview discussion](https://github.com/kdlbs/kandev/issues/5683#issuecomment-7390165726) assigns task-level reasons to [#5636](https://github.com/kdlbs/kandev/pull/5636) and picker delivery to [#5682](https://github.com/kdlbs/kandev/pull/5682).

## Running tasks in workspace navigation

### REQ-TASKS-WORKSPACE-RUNNING-COUNTS-001: Live running task counts

- **AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.1:** The Tasks group heading shows the selected workspace’s running-task count on desktop and phone. The closed workspace selector reserves its available text width for the workspace name. Opening the picker shows each workspace's count, including zero, independently of Integrated Control and Office.
- **AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.2:** Count each visible task once while at least one of its sessions is RUNNING, including a secondary session. A workflow column, a waiting session, or a queued start alone contributes zero. Sidebar filters and pagination do not affect counts.
- **AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.3:** A start or final running session stop updates the affected workspace row and, when selected, the Tasks badge automatically after the change, including changes in an unopened workspace. Reconnection restores accurate counts.
- **AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.4:** At zero, hide the Tasks heading badge and retain zero in the open workspace picker. An unavailable workspace shows an unknown count. Other ready rows remain usable. Hide the Tasks badge when no workspace is selected. Permission changes remove inaccessible data. Digits have reserved space and a localized accessible description. Picker rows retain their activity icon and count. Hover and keyboard focus reveal a localized description of what the count measures and its scope.
- **AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.5:** For a positive count, the desktop and phone Tasks headings show only a small amber dot and the running count beside the heading label. The dot and digits share a vertical center for single and multiple digits. When motion is allowed, the amber halo smoothly expands and recedes, with a visible change in size and brightness at the normal heading size in both light and dark themes. The dot, count, and controls hold their positions throughout the pulse. Reduced motion keeps the dot static. An unknown count shows a stationary placeholder without an active dot.
