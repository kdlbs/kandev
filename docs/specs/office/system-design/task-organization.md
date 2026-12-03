---
status: current
system: office
requirements:
  - REQ-OFFICE-TASK-ORGANIZATION-001
---

# Office task update authority

## Agent permission (AC-OFFICE-TASK-ORGANIZATION-001.1)

Store the choice in the agent's existing permissions map. A missing `can_update_tasks` entry means Status only, false means Off, and true means Status and properties. Restoring the default removes the override. The editor displays the effective choice next to the other task permissions.

## Signed requests (AC-OFFICE-TASK-ORGANIZATION-001.2, AC-OFFICE-TASK-ORGANIZATION-001.3)

The signed status route keeps its workflow and QA checks. The property route accepts a title, a parent, or both. Omitted fields keep their current values. Both routes consult the current agent settings on each request and keep the signed task scope.

## Board scope and atomic updates (AC-OFFICE-TASK-ORGANIZATION-001.4, AC-OFFICE-TASK-ORGANIZATION-001.5)

The signed run must cover the edited task and any proposed parent. The task service validates the title and hierarchy and saves the supplied fields in one transaction. Explicit detachment uses the same workspace-sharing rules as the board. The transaction checks that the task and affected parents are visible, ordinary cards in the same workspace and project before changing their relationship. Office publishes the updated fields after success.
