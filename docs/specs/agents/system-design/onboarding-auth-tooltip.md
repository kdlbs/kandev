---
status: current
system: agents
requirements:
  - REQ-AGENTS-AUTH-HINT-001
---
# Onboarding authentication tooltip

For REQ-AGENTS-AUTH-HINT-001, derive the message in the onboarding agent row from the effective status and error already passed to StatusPill. When the status is auth_required, use the nonblank detail or the existing agents:authenticationRequired translation.

Compose the shared tooltip trigger with the existing collapsible row button. Keep a single focus target and preserve the lock and visible status label. In the expanded row, show the reported error in the existing setup feedback. When no detail is available, the feedback retains the localized sign-in instructions. If the agent has no setup fields, show the tooltip message in the expanded row.
