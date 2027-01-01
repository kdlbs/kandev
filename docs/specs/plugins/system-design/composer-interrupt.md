---
status: current
system: plugins
requirements:
  - REQ-PLUGINS-COMPOSER-INTERRUPT-001
---

# Composer interruption design

## REQ-PLUGINS-COMPOSER-INTERRUPT-001

The chat composer binds `interrupt(signal)` to its mounted session and revokes
the handle during layout cleanup. The operation reads the current turn on each
call. It sends the session ID and turn ID together through `agent.cancel_turn`.
The orchestrator checks session-control permission and reuses the native
turn-cancellation guard. A stale turn or a competing cancellation returns a
conflict. The operation performs a silent cancellation without posting a
message or completing the workflow.
