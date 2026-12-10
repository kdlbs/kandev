---
created: 2026-12-02
status: implemented
requirements:
  - REQ-OFFICE-TASK-ORGANIZATION-001
  - REQ-TASKS-TITLE-LENGTH-LIMIT-001
system_design:
  - ../../specs/office/system-design/task-organization.md
  - ../../specs/tasks/system-design/title-length-limit.md
---

# Office task updates

Implement the [permission and command](task-01-update-office-tasks.md) agreed in [issue #5673](https://github.com/kdlbs/kandev/issues/5673#issuecomment-7375339921). The [requirements](../../specs/office/requirements/task-organization.md) define the three permission levels and the [design](../../specs/office/system-design/task-organization.md) describes the signed write.

[Task 02](task-02-report-title-validation.md) applies task title and subtask
nesting validation to the shared Office runtime error response. It follows the
[task title length design](../../specs/tasks/system-design/title-length-limit.md)
for the shared task-service check and its Office runtime response.

## UI preview

```text
Update tasks     [ Status only v ]   Role default
                   Off
                   Status only
                   Status and properties
```
