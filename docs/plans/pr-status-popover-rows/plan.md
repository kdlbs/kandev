---
status: implemented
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
