---
status: active
system: plugins
created: 2026-12-27
owners:
  - kandev
---

# Personal plugin cost estimates

## Requirements

### REQ-PLUGINS-PLUGIN-COST-ESTIMATES-001: Personal plugin cost estimates

**Intent:** Allow a plugin to record personal estimates and show authorized readers the cost of a task or session.

#### Acceptance criteria

- **AC-PLUGINS-PLUGIN-COST-ESTIMATES-001.1:** Recording the same event twice counts it once for that producer and user. Unknown prices remain visible.
- **AC-PLUGINS-PLUGIN-COST-ESTIMATES-001.2:** Task attachment accepts an identical retry and distinguishes missing events from conflicting assignments.
- **AC-PLUGINS-PLUGIN-COST-ESTIMATES-001.3:** Session reads require verified task and session access. Uninstall and organization deletion remove personal estimates.
