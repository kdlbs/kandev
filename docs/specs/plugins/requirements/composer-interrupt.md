---
status: active
system: plugins
created: 2026-11-30
---

# Composer interruption requirement

## Requirements

### REQ-PLUGINS-COMPOSER-INTERRUPT-001: Interrupt the current turn

- **AC-PLUGINS-COMPOSER-INTERRUPT-001.1:** A plugin with a mounted chat composer can request interruption of the observed active turn. Kandev requires session-control permission.
- **AC-PLUGINS-COMPOSER-INTERRUPT-001.2:** An expired handle or a changed turn cannot cancel work in a replacement session or a successor turn. A plugin can feature-detect the optional operation.
