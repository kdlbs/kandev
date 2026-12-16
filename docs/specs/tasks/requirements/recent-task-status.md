---
status: active
system: tasks
created: 2026-12-12
owners:
  - kandev
---

# Recent task status requirements

## Overview

The recent task switcher shows whether each task is still running. The task
system owns this behavior because the badge describes task and session state.

## Requirements

### REQ-TASKS-RECENT-STATUS-001: Current status in the recent task switcher

- **AC-TASKS-RECENT-STATUS-001.1:** When a recent task stops running after the
  user leaves it, opening the switcher shows its current status without
  requiring another visit. A status change also updates the open row when
  the browser receives the change.
- **AC-TASKS-RECENT-STATUS-001.2:** The switcher shows Running only when current
  task data confirms a running session. An active secondary session counts.
  When the current data confirms that no session remains, the row shows the
  task status. When status is unavailable, the row omits the status badge.
- **AC-TASKS-RECENT-STATUS-001.3:** Status updates preserve recent task order
  and selection. Users can switch tasks while status loads. The shortcut and
  the command palette show the same status, including on phone viewports.

## Out of scope

Session lifecycle changes, changes to recent task retention, and changes to
the switcher's navigation or layout are outside this work.
