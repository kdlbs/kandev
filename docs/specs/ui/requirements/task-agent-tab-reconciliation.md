---
status: active
system: ui
created: 2026-08-26
owners:
  - kandev
---

# Task Agent Tab Reconciliation Requirements

## Overview

A desktop task can have several agent sessions. The task system owns session
membership, while the UI owns the projection of those sessions into task
workbench tabs. Every current session must appear without requiring a page
refresh, regardless of whether session hydration or workbench readiness
finishes first.

## Requirements

### REQ-UI-TASK-AGENT-TAB-RECONCILIATION-001: Task Agent Tab Reconciliation

**Intent:** Show a complete and current set of agent chats whenever a desktop
task workbench becomes usable.

#### Acceptance criteria

- **AC-UI-TASK-AGENT-TAB-RECONCILIATION-001.1:** When the active task's session
  list and desktop workbench become ready in either order, the workbench shall
  show one Agent tab for every current task session. A page refresh shall not
  be necessary.
- **AC-UI-TASK-AGENT-TAB-RECONCILIATION-001.2:** The effective active session
  shall own the active Agent tab. Other current sessions shall appear as
  inactive sibling tabs without taking focus from a valid selected non-Agent
  panel.
- **AC-UI-TASK-AGENT-TAB-RECONCILIATION-001.3:** When session membership changes
  after workbench readiness, the UI shall add new session tabs and remove stale
  session tabs from the active task.
- **AC-UI-TASK-AGENT-TAB-RECONCILIATION-001.4:** When Cmd+K opens a task that
  already has multiple sessions, all Agent tabs shall appear during the first
  task render without a manual reload.
- **AC-UI-TASK-AGENT-TAB-RECONCILIATION-001.5:** Phone and tablet task surfaces
  shall continue to project the same task session membership through their
  existing session controls without mounting desktop workbench tabs.
- **AC-UI-TASK-AGENT-TAB-RECONCILIATION-001.6:** When a desktop user selects an
  Agent tab and reloads the same task, the selected current session shall remain
  the effective active session and Agent tab without creating a user pin. The
  restored selection must belong to the active task and current environment.
  If the selection is invalid or ambiguous, Kandev shall use the normal
  active-session fallback.

### REQ-UI-TASK-AGENT-TAB-RECONCILIATION-002: Agent Tab Rename Isolation

**Intent:** Keep inline Agent-tab name editing independent from the desktop
workbench commands attached to the surrounding tab.

#### Acceptance criteria

- **AC-UI-TASK-AGENT-TAB-RECONCILIATION-002.1:** When a fine-pointer user
  chooses **Rename** for an Agent tab, the tab shall show a focused inline input
  with its current name selected.
- **AC-UI-TASK-AGENT-TAB-RECONCILIATION-002.2:** While the inline rename input
  is active, double-clicking its text shall preserve native text selection and
  shall not maximize or restore the surrounding Dockview group.
- **AC-UI-TASK-AGENT-TAB-RECONCILIATION-002.3:** Outside rename mode,
  double-clicking an eligible desktop workbench tab shall retain the existing
  maximize-or-restore behavior.
- **AC-UI-TASK-AGENT-TAB-RECONCILIATION-002.4:** Phone and tablet session
  controls shall retain their existing rename and navigation behavior without
  exposing desktop Dockview maximize gestures.

- **AC-UI-TASK-AGENT-TAB-RECONCILIATION-002.5:** Desktop task and preview
  session rename controls shall accept up to 120 Unicode code points, matching
  the server session-name limit. Opening a legal existing name and submitting
  it unchanged shall preserve it without a rename request. Truncation of edited
  names shall preserve complete surrogate pairs; the limit counts code points,
  not grapheme clusters. Insertions at the limit shall preserve existing text
  outside the edited range.
- **AC-UI-TASK-AGENT-TAB-RECONCILIATION-002.6:** Session rename shall retain
  trimming, empty-name reset, Enter and internal-blur commit, Escape cancel,
  at-most-once completion, and failure behavior. The submitted name and local
  store update shall agree. Terminal-tab name limits shall remain unchanged.

### REQ-UI-TASK-AGENT-TAB-RECONCILIATION-003: Return to the last focused Agent tab

**Intent:** Let a user move between tasks and find each task's Agent tabs as
they left them.

#### Acceptance criteria

- **AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.1:** When a user returns to a task
  without naming a session, Kandev shall activate the session they last focused
  in that task. This applies to every in-app entry point, including the
  sidebar, board, command panel and phone task switcher, and also after the page
  was reloaded while another task was open. If that session has a default
  replacement, Kandev shall activate the replacement, as it does for the primary
  session.
- **AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.2:** When a user returns to a
  desktop task, its Agent tabs shall keep their previous relative order and
  split placement, whichever Agent tab is active and however many Agent tabs the
  previously shown task had. Agent tabs for sessions created since the last
  visit shall follow the restored Agent tabs in their group.
- **AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.3:** An explicitly requested session,
  a pending action that needs a particular session, and an admitted workflow
  focus request shall take precedence over the last focused session. If that
  session no longer exists or does not belong to the task, Kandev shall use the
  normal active-session fallback without an error.
- **AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.4:** Restoring a session shall not
  take focus from a non-Agent panel, such as Plan, that was selected when the
  user left the desktop task. Hidden Agent tabs shall stay hidden.
- **AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.5:** The last focused session shall
  be remembered for the browser on that device. It shall survive reload, a new
  browser tab and a browser or app relaunch, and shall be removed when the task
  is deleted. A page that is already open shall keep its own selection when
  another tab selects a different session. The saved desktop tab layout keeps
  its per-tab lifetime.
- **AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.6:** When a user opens a task for
  which this device has no usable remembered session, Kandev shall activate the
  most recently active session on desktop and phone, including on a direct page
  load. A session whose agent is working now ranks first. Otherwise the latest
  turn or user message decides. Renames and other bookkeeping changes shall not
  count. When no session has activity, the primary session shall open. The
  precedence in criterion 003.3 and the default-replacement rule are unchanged.
  The opened session then counts as the last focused one.

## Out of scope

- Changing session creation, lifecycle, or list ordering.
- Backend API changes other than the read-only per-session activity time that
  criterion 003.6 needs.
- Changing the initial tab order of a task that has no saved layout.
- Sharing the last focused session between devices, or tab order between
  browser tabs or devices.
- Changing saved desktop layout geometry or the active-panel rules for valid
  non-Agent panels.
- Changing server session-name authority or rename delivery ordering.
- Redesigning phone or tablet task navigation and session controls.

## Implementation plan

- [Command-center task focus repair](../../../plans/command-center-task-focus/plan.md)
- [Agent tab rename double-click isolation](../../../plans/agent-tab-rename-double-click/plan.md)

- [Unicode session rename parity](../../../plans/unicode-session-rename/plan.md)

- [Stable session tabs](../../../plans/stable-session-tabs/plan.md)
