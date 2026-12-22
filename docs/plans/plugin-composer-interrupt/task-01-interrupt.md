---
id: "01-interrupt"
title: "Interrupt the active turn from a composer plugin"
status: in_progress
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-COMPOSER-INTERRUPT-001
acceptance_criteria:
  - AC-PLUGINS-COMPOSER-INTERRUPT-001.1
  - AC-PLUGINS-COMPOSER-INTERRUPT-001.2
system_design:
  - ../../specs/plugins/system-design/composer-interrupt.md
---

# Task 01: Interrupt the active turn

Publish the optional SDK capability, connect it to the mounted composer, and
route a session-scoped WebSocket request to the native turn cancellation service.

## Verification

- Web tests cover the scoped request and capability revocation during session changes.
- Go tests cover permission checks, exact-turn cancellation, and error responses.
- The packed SDK consumer compiles with and without the optional capability.
