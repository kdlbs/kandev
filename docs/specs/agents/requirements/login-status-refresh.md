---
status: active
system: agents
created: 2026-12-28
owners:
  - Kandev
---

# Sign-in status refresh requirements

## Overview

Users sign in to an agent in Kandev's login terminal. Kandev must then show the
agent's current authentication status, so that a completed sign-in does not
leave a sign-in warning behind. The agents system owns agent authentication
status and its settings and picker projections.

## Terminology

- **Agent sign-in status:** The host capability result for an agent type. It
  drives the sign-in indicator on agent cards and profile pickers.
- **Login terminal:** The terminal Kandev opens to run an agent's login command.

## Requirements

### REQ-AGENTS-LOGIN-STATUS-001: Current status after sign-in

**Intent:** A user who signs in sees the result without restarting Kandev.

#### Acceptance criteria

- **AC-AGENTS-LOGIN-STATUS-001.1:** When an agent's login terminal session ends,
  Kandev shall check that agent's sign-in status again, regardless of how the
  session ended (Done, dialog dismissal, timeout or process exit).
- **AC-AGENTS-LOGIN-STATUS-001.2:** When that check finishes, connected clients
  shall show the new status on agent cards and profile pickers without a page
  reload, including when sign-in started from a profile page.
- **AC-AGENTS-LOGIN-STATUS-001.3:** When the user is still not signed in or the
  check fails, Kandev shall show the resulting status and shall not report the
  agent as ready.
- **AC-AGENTS-LOGIN-STATUS-001.4:** A host shell or other session that does not
  belong to an agent shall not start a sign-in status check.

## Out of scope

- Detecting sign-in performed in a terminal outside Kandev.
- The fallback shell for agents that declare no login command.
- The Antigravity standalone consent flow, which already refreshes on success.
