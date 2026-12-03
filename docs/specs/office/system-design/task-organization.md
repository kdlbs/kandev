---
status: current
system: office
requirements:
  - REQ-OFFICE-TASK-ORGANIZATION-001
---

# Office task update authority

Store the choice in the agent's existing permissions map. A missing `can_update_tasks` entry means Status only, false means Off, and true means Status and properties. Restoring the default removes the override. The editor displays the effective choice next to the other task permissions.

The signed status route keeps its workflow and QA checks. The property route accepts a title and an optional parent. Omitted fields keep their current values. Both routes consult the current agent settings on each request and keep the signed task scope.

The task service validates the title and hierarchy and saves the supplied fields in one transaction. Explicit detachment uses the same workspace-sharing rules as the board. The transaction verifies workspace and project membership before committing. Office publishes the updated fields after success.
