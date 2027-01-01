---
id: "01-plugin-cost-estimates"
specification_version: 1
title: "Personal plugin cost estimates"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-PLUGIN-COST-ESTIMATES-001
system_design:
  - ../../specs/plugins/system-design/plugin-cost-estimates.md
acceptance_criteria:
  - AC-PLUGINS-PLUGIN-COST-ESTIMATES-001.1
  - AC-PLUGINS-PLUGIN-COST-ESTIMATES-001.2
  - AC-PLUGINS-PLUGIN-COST-ESTIMATES-001.3
---

# Personal plugin cost estimates

Allow a plugin to record personal estimates and show authorized readers the cost of a task or session.

## Verification

Run the cost route tests, SQLite and PostgreSQL estimate tests, and the organization deletion lifecycle test.

## Organization deletion

Use the tenant account repository to list the organization's users before deletion.
If listing is unavailable, stop before removing any accounts. The backend build and
`TestOrganizationDeletionUsesWorkspaceLifecycle` cover this integration.
