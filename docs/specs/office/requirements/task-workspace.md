---
status: active
system: office
created: 2026-12-06
owners:
  - kandev
---

# Office task browsing and details

## Overview

Office users need to triage tasks and inspect the same task's work, properties, and review state.
Office owns the task workspace because it presents Office status, relationships, and participation.

## Requirements

### REQ-OFFICE-TASK-WORKSPACE-001: Readable task details

#### Acceptance criteria

- **AC-OFFICE-TASK-WORKSPACE-001.1:** One editable title shall lead the simple task detail. The detail shall show the description and one subtask list. Status shall be available in the desktop Properties rail and visible near the title on phones and in a task preview.
- **AC-OFFICE-TASK-WORKSPACE-001.2:** The task shall offer accessible property controls. Empty documents and related-task sections shall use their existing add actions. Pending review and approval details shall remain visible.
- **AC-OFFICE-TASK-WORKSPACE-001.3:** At a wide desktop viewport, opening a task from Office Tasks shall show detail beside the originating view. Closing detail shall restore list position, view settings, and focus.
- **AC-OFFICE-TASK-WORKSPACE-001.4:** On phones, opening a task shall navigate to its full page. The title, description, and activity shall use its full content width. A labeled Properties button shall open a bottom sheet.
- **AC-OFFICE-TASK-WORKSPACE-001.5:** A direct task link shall open its full detail. The user shall be able to open the existing advanced view and any accessible session or run linked from activity.
- **AC-OFFICE-TASK-WORKSPACE-001.6:** Detail and property controls shall follow the current task permissions and approval rules. Navigation and disclosure shall not change task state. Failed edits shall retain existing error feedback.

### REQ-OFFICE-TASK-WORKSPACE-002: Triage from the Office task list

#### Acceptance criteria

- **AC-OFFICE-TASK-WORKSPACE-002.1:** The Office list shall support None, Status, Priority, Assignee, Project, and Parent grouping. Group headings shall identify the group and count matching loaded tasks.
- **AC-OFFICE-TASK-WORKSPACE-002.2:** Groups shall collapse independently through disclosure controls in tinted heading bands. Wide lists shall align property columns and show labels as chips. Indent nested children beneath visible parents in the same group. Parent grouping shall list children under their parent and place unparented tasks in a separate group.
- **AC-OFFICE-TASK-WORKSPACE-002.3:** When a user filters, searches, or loads more tasks, the list shall recompute groups from matching loaded tasks. Counts shall identify their scope when more pages exist.
- **AC-OFFICE-TASK-WORKSPACE-002.4:** An authorized user shall be able to change priority or project from a row without opening the task. Success shall update the group. Failure shall show an error and restore the row.
- **AC-OFFICE-TASK-WORKSPACE-002.5:** An eligible group or board column shall offer Add task with its valid defaults. When required data is missing, the user shall supply it in the standard task form.
- **AC-OFFICE-TASK-WORKSPACE-002.6:** Switching views shall retain the Office search and filters. Board columns shall show matching task records independent of list group collapse. Board moves shall use existing Office rules.
- **AC-OFFICE-TASK-WORKSPACE-002.7:** On phones, compact task rows shall show the title and status. A visible, touch-sized row control shall expose the task's priority and project. The board shall show one focused status with a status picker and touch actions.
- **AC-OFFICE-TASK-WORKSPACE-002.8:** When a focused status becomes unavailable, the board shall choose the first available status with matches. If all statuses are empty, it shall select the first available status.

## Out of scope

- Changes to task, agent, or project permissions.
- Workspace-wide group totals, a new agent delegation model, and a new activity ledger.
