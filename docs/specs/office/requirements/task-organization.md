---
status: active
system: office
created: 2026-12-02
owners:
  - kandev
---

# Updating Office tasks

## Overview

An Office agent can update an existing task only with an operator-granted permission and within the task scope of its signed run.

## Terminology

- **Task-bound run:** A run that names one task. Its task scope contains that task only.
- **Taskless run:** A run without a task ID. Its task scope contains the eligible tasks assigned to that agent when the run starts.

### REQ-OFFICE-TASK-ORGANIZATION-001: Maintain a task from a signed Office run

- **AC-OFFICE-TASK-ORGANIZATION-001.1:** The agent permission editor offers Off, Status only (default) and Status and properties. Existing agents retain status-only access.
- **AC-OFFICE-TASK-ORGANIZATION-001.2:** The signed task update command accepts a new title, a parent ID, or both. An explicit empty parent detaches the task.
- **AC-OFFICE-TASK-ORGANIZATION-001.3:** Changing the permission affects the next signed request, including requests from an existing run. It does not change that run's task scope. Status changes observe the current workflow and approval gates.
- **AC-OFFICE-TASK-ORGANIZATION-001.4:** Edits require the existing run scope and workspace. A task-bound run can rename or detach its task. A new parent must also be in the signed run scope. Changing the parent requires eligible cards in the same project. A taskless run can update only tasks in its signed scope.
- **AC-OFFICE-TASK-ORGANIZATION-001.5:** Title and parent changes commit together. A failed move preserves the previous title and parent.
- **AC-OFFICE-TASK-ORGANIZATION-001.6:** After a successful title or parent change, an open Office task list shows the new values from the live update. An omitted parent field preserves the current relationship. An explicit empty or null parent detaches the task.
- **AC-OFFICE-TASK-ORGANIZATION-001.7:** A human can create or change an Office agent permission map only with `workspace.manage` access to that workspace. Agent callers remain subject to the existing permission and escalation checks.
- **AC-OFFICE-TASK-ORGANIZATION-001.8:** An unrelated agent profile update does not restore a task-update permission that changed after the profile was read. A stale permission replacement is rejected and leaves the current permission unchanged.
