---
status: active
system: ui
created: 2026-12-03
owners:
  - kandev
---

# Mobile Sidebar Task Actions Requirements

## Overview

Phone users need to reach every available action for a sidebar task, even in a short viewport. UI owns this presentation contract. Task, workflow, and integration systems own action availability and outcomes.

### REQ-UI-MOBILE-SIDEBAR-TASK-ACTIONS-001: Reachable phone task actions

**Intent:** A user can identify the task, scroll its actions with a finger, and return to the same place after reviewing nested choices.

#### Acceptance criteria

- **AC-UI-MOBILE-SIDEBAR-TASK-ACTIONS-001.1:** Below 768 CSS pixels, the task-row **Task actions** button opens an inset bottom sheet from both the Tasks drawer and the main navigation sidebar. Long-press on the row can open the same sheet without moving the task. Releasing that press leaves the top-level list open without choosing an action. The button, actions, Back, and Close have active targets at least 44 CSS pixels high. Standalone icon buttons also have targets at least 44 CSS pixels wide. Tablet and desktop keep the existing anchored menu.
- **AC-UI-MOBILE-SIDEBAR-TASK-ACTIONS-001.2:** The sheet has a fixed header with the task title and Close. On a long list, a visible cue indicates more actions below. An upward finger swipe exposes the last available action, including Archive or Delete when present. The header stays visible. The sidebar stays still, the task row does not drag, and the sheet clears the safe area without horizontal overflow.
- **AC-UI-MOBILE-SIDEBAR-TASK-ACTIONS-001.3:** Nested choices, including Priority, Link, and Move to, replace the list within the same sheet. Back or Escape returns to the preceding list and restores its scroll position and focus to the originating choice when it remains available. If that choice disappears, focus moves to the heading. Close dismisses the entire sheet from any level and returns focus to the task button if it remains visible. Otherwise, focus returns to the control that opened the sidebar when available.
- **AC-UI-MOBILE-SIDEBAR-TASK-ACTIONS-001.4:** The phone sheet exposes the same applicable actions, selection scope, current values, and disabled states as the sidebar menu. Navigation and dismissal leave task state untouched. Choosing an action invokes the existing action once for the intended task or selection. Existing confirmation and form steps continue to apply. If the task disappears while the sheet is open, the sheet closes without applying an action.

## Out of scope

- Changes to task mutations, permissions, workflow rules, provider forms, or the actions themselves.
- Presentation changes to other shared context and dropdown menus. Their responsive contract remains in [Mobile Task Navigation](mobile-task-navigation.md).
