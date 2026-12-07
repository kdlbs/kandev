---
created: 2026-12-02
status: in-progress
requirements:
  - REQ-OFFICE-CONTROL-WAIT-001
acceptance_criteria:
  - AC-OFFICE-CONTROL-WAIT-001.1
  - AC-OFFICE-CONTROL-WAIT-001.2
  - AC-OFFICE-CONTROL-WAIT-001.3
  - AC-OFFICE-CONTROL-WAIT-001.4
  - AC-OFFICE-CONTROL-WAIT-001.5
system_design:
  - ../../specs/tasks/system-design/control-wait-reasons.md
legacy_specs: []
---

# Control wait reasons plan

Extend the task-owned Workspace overview count read with a WIP waiting count.
Add a scoped task list with recorded wait reasons.

## Work order

1. [Task 01: Recorded wait reason and WIP waiting count](task-01-recorded-wait-reason.md)

## Verification strategy

Run the checks in the [work order](task-01-recorded-wait-reason.md).
