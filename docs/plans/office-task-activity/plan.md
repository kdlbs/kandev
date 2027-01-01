---
created: 2026-12-01
status: done
requirements:
  - REQ-OFFICE-TASKS-001
system_design:
  - ../../specs/office/system-design/tasks-01.md
legacy_specs: []
---

# Accurate Office task badges

[Work order 01](task-01-show-task-activity.md) connects the existing
task activity projection to the list and advanced header and verifies
initial load and live updates.

## ASCII UI preview

UI-01: Office task list

```text
                                                 Before      After
Idle milestone marked In progress                Live        -
Review task with no active sessions              Ready       In review
Review task with a running session               Ready       Live
```

The phone list truncates long titles and keeps the badge readable.
The advanced header uses the same badge rules (AC-OFFICE-TASKS-001.10 through .12).
