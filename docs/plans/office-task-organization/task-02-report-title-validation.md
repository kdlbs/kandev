---
id: "02-report-title-validation"
title: "Report Office task title validation"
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

# Report Office task title validation

Map the task service's title-length error to HTTP 400 in the shared signed
Office runtime handler. Retain the validation message and denied audit event.
The [title contract](../../specs/tasks/requirements/title-length-limit.md)
defines the limit and persistence behavior. Permission and unexpected error
responses keep their existing handling.

## Verification

The signed Office create route returns the validation message for overlong
root and child titles, including a multibyte title. A corrected title at the
limit succeeds. The task service tests cover rejection before persistence.
