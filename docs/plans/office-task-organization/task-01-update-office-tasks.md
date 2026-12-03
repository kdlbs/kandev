---
id: "01-update-office-tasks"
title: "Support scoped Office task updates"
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-OFFICE-TASK-ORGANIZATION-001
acceptance_criteria:
  - AC-OFFICE-TASK-ORGANIZATION-001.1
  - AC-OFFICE-TASK-ORGANIZATION-001.2
  - AC-OFFICE-TASK-ORGANIZATION-001.3
  - AC-OFFICE-TASK-ORGANIZATION-001.4
  - AC-OFFICE-TASK-ORGANIZATION-001.5
system_design:
  - ../../specs/office/system-design/task-organization.md
---

# Rename and reparent Office tasks

Add the three-level permission to the agent editor and check it on each signed task update. Support `--title` and `--parent` individually and together. Reuse the task service's validation and atomic write.

## Verification

- Run the Office runtime, shared-permission, CLI and repository tests. Check migration defaults, scope, QA gates, revocation and combined-write rollback.
- Run `e2e/tests/office/task-update-permission.spec.ts` in Chromium with the built backend and agentctl. Change the setting while a token is in use, read the card back from the board, and verify a failed move preserves both fields.

Both Chromium cases passed on Windows. The Office runtime, shared-permission, agent and dashboard Go suites passed, along with focused CLI and repository tests.
