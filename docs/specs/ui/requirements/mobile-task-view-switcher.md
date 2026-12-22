---
status: active
system: ui
created: 2026-12-10
updated: 2026-12-13
owners:
  - kandev
---

# Phone task view switching

## Overview

Phone users need one visible control to switch among views of the same task.
A task Canvas can open when the user enters a task, so the Canvas host also
needs this control.

### REQ-UI-TASK-VIEW-SWITCHER-001: Phone task view switching

- **AC-UI-TASK-VIEW-SWITCHER-001.1:** Every phone task view shall show a labeled
  **Views** control in its header. A task Canvas shall show the control after
  manual entry, automatic entry, or a direct link. It shall remain available
  when the Canvas runtime is loading, needs approval, or fails, as soon as the
  host knows which authorized task owns the Canvas.
- **AC-UI-TASK-VIEW-SWITCHER-001.2:** The control shall open one bottom sheet
  with Chat, Plan, and Terminal first, followed by task Canvases and other
  eligible task views and tools. The sheet shall identify the current view.
  Selecting a view shall close the sheet and show that view for the same task.
  Dismissing the sheet shall keep the current view and return focus to Views.
- **AC-UI-TASK-VIEW-SWITCHER-001.3:** Selecting a task view from Canvas shall
  work without browser history and shall take precedence over automatic Canvas
  presentation for that entry. Normal task entry shall follow the
  [task Canvas presentation contract](../../canvases/system-design/task-entry-presentation.md).
- **AC-UI-TASK-VIEW-SWITCHER-001.4:** Phone task views shall use the existing
  header row and reserve no bottom space for persistent task navigation.
  The control and destination rows shall have at least 44 CSS-pixel touch
  targets. Long content shall scroll inside the sheet with safe-area clearance.
- **AC-UI-TASK-VIEW-SWITCHER-001.5:** Review, Files, Changes, Status, and eligible
  plugin and task tools shall remain reachable on a phone. Pending plan and
  connection feedback shall remain visible without requiring the sheet to open.

## Scope

This requirement covers phone task views. Workspace Canvases, shared Canvas pages,
tablet, and desktop are outside its scope.
