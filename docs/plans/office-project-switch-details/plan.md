---
created: 2026-12-06
status: complete
requirements:
  - REQ-OFFICE-OVERVIEW-001
system_design:
  - ../../specs/office/system-design/overview-01.md
---

# Office project switching

The [Office project design](../../specs/office/system-design/overview-01.md#projects)
defines the project details page. After sidebar navigation, the route and
breadcrumb could change while the editable fields retained the previous
project's state. An unsaved draft could then appear under another project.

The [work order](task-01-scope-project-details.md) records how project identity
scopes the details and how browser coverage verifies the switch.
