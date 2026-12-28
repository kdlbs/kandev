---
status: implemented
requirements:
  - REQ-INTEGRATIONS-GITLAB-MR-STATUS-CHIP-001
acceptance_criteria:
  - AC-INTEGRATIONS-GITLAB-MR-STATUS-CHIP-001.3
  - AC-INTEGRATIONS-GITLAB-MR-STATUS-CHIP-001.7
system_design:
  - ../../specs/integrations/system-design/gitlab-mr-status-chip-01.md
---

# GitLab and Plugin Change-Request Popover Rows

Give the GitLab and plugin provider popovers the same header, check rows, numbered
pills, and actions menu as the GitHub popover.

## Requirements

- [GitLab MR status chip](../../specs/integrations/requirements/gitlab-mr-status-chip.md):
  `001.3`

## Work orders

| Order | Task                                                   | Status |
| ----- | ------------------------------------------------------ | ------ |
| 1     | [Shared popover anatomy](task-01-provider-popovers.md) | done   |

## Exclusions

The GitLab touch top-bar dropdown, sidebar tooltips, merge actions, and the
plugin API.
