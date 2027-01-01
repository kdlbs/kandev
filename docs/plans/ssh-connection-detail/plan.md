---
created: 2026-11-29
status: implemented
requirements:
  - REQ-EXECUTORS-SSH-CONNECTIONS-004
system_design:
  - ../../specs/executors/system-design/ssh-connection-management-ui.md
legacy_specs: []
---

# One page per saved SSH connection

Opening a connection should answer two questions at a glance. Where will Kandev connect, and what can the operator do next?

On desktop, use the full Settings width. Put the name, endpoint, status and Edit action in the header. Keep identity and bastion compact. Use the existing trust or login row for the primary action. Show failed checks and recovery in that row. On phone, put the current action directly below the header and keep secondary evidence within reach using the existing disclosure pattern.

[Implement the saved connection page](task-01-connection-page.md) covers navigation, presentation, public instructions and regression checks together. The collection, identity editor and executor profile test retain their existing roles.
