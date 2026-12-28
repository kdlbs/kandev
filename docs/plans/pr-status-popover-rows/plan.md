---
status: implemented
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001
  - REQ-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001.2
  - AC-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001.9
  - AC-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001.10
  - AC-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001.11
  - AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.2
  - AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.3
system_design:
  - ../../specs/integrations/system-design/github-pr-status-disclosure.md
  - ../../specs/integrations/system-design/github-multi-pr-status-presentation.md
---

# GitHub PR Status Popover Rows

Replace the popover's stacked sections and inline unlink button with one row per
fact, number-only PR tabs, and a PR actions menu.

## Requirements

- [PR status disclosure](../../specs/integrations/requirements/github-pr-status-disclosure.md):
  `001.2`, `001.9` to `001.11`
- [Multi-PR status presentation](../../specs/integrations/requirements/github-multi-pr-status-presentation.md):
  `002.2`, `002.3`

## Work orders

| Order | Task                                                   | Status |
| ----- | ------------------------------------------------------ | ------ |
| 1     | [Popover rows and PR actions](task-01-popover-rows.md) | done   |

## Exclusions

GitLab and plugin change-request popovers, sidebar tooltips, and merge actions.
