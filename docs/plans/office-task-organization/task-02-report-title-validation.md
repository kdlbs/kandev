---
id: "02-report-title-validation"
title: "Report Office task and subtask validation"
status: done
wave: 2
depends_on: []
plan: plan.md
requirements:
  - REQ-OFFICE-TASK-ORGANIZATION-001
acceptance_criteria:
  - AC-OFFICE-TASK-ORGANIZATION-001.6
system_design:
  - ../../specs/office/system-design/task-organization.md
---

# Report Office task and subtask validation

Return HTTP 400 with a specific message and denied audit event for the task
service's title-length and Kanban nesting-depth errors. On the dedicated subtask
route, validate the title after scope checks and before calling the task
service. Apply the same whitespace handling as the signed task create route.
The [title contract](../../specs/tasks/requirements/title-length-limit.md)
defines the limit and persistence behavior. Permission and unexpected error
responses keep their existing handling.

## Verification

The signed Office create route returns the validation message for overlong
root and child titles, including a multibyte title. A corrected title at the
limit succeeds. The task service tests cover rejection before persistence.
Both signed create routes report the nesting limit. The dedicated subtask
route rejects empty and whitespace-only titles before invoking the task service.
