---
status: active
system: office
created: 2026-12-02
owners:
  - kandev
---

# Updating Office tasks

### REQ-OFFICE-TASK-ORGANIZATION-001: Maintain a task from a signed Office run

- **AC-OFFICE-TASK-ORGANIZATION-001.1:** The agent permission editor offers Off, Status only (default) and Status and properties. Existing agents retain status-only access.
- **AC-OFFICE-TASK-ORGANIZATION-001.2:** The signed task update command accepts a new title, a parent ID, or both. An explicit empty parent detaches the task.
- **AC-OFFICE-TASK-ORGANIZATION-001.3:** Changing the permission affects the next signed request, including requests from an existing run. Status changes observe the current workflow and approval gates.
- **AC-OFFICE-TASK-ORGANIZATION-001.4:** Edits require the existing run scope and workspace. A new parent must also be in the signed run scope. Changing the parent requires eligible cards in the same project.
- **AC-OFFICE-TASK-ORGANIZATION-001.5:** Title and parent changes commit together. A failed move preserves the previous title and parent.
