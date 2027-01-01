---
status: active
system: agents
---
# Agent authentication status during onboarding

> [Agent readiness overview](agent-readiness-overview.md) proposes replacing the presentation part of AC-AGENTS-AUTH-HINT-001.1 and .2. The current text applies until that requirement is active.

### REQ-AGENTS-AUTH-HINT-001: Explain the onboarding lock

- **AC-AGENTS-AUTH-HINT-001.1:** Hovering over the missing-authentication badge shall show the agent's error detail when available, or the localized “Authentication required” message when the detail is empty or absent.
- **AC-AGENTS-AUTH-HINT-001.2:** Keyboard users shall receive the explanation when the agent row receives focus. Touch users shall see the explanation when they expand the row.

This requirement covers the Agents step of onboarding. Agent Settings and the task profile picker have separate controls.
