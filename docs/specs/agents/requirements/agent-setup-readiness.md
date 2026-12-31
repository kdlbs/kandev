---
status: draft
system: agents
created: 2026-11-26
owners:
  - kandev
---

# Agent setup readiness requirements

> [Agent readiness overview](agent-readiness-overview.md) proposes replacing the presentation part of AC-AGENTS-SETUP-READINESS-001.1. The current text applies until that requirement is active.

## Overview

Users can install an agent and finish signing in from the place where they
started setup. The agent system owns the status because it interprets evidence
from the agent runtime and its provider.

The first release covers Claude Code and the enabled Codex runtimes on the
Kandev server. Task creation and session recovery use the status only for
matching local execution settings.

## Terms

- **Kandev server**. The machine and operating-system account that run the
  backend. A browser or phone can connect from another machine.
- **Ready**. The runtime is available and a current provider check confirms
  sign-in for the displayed execution environment. Task startup performs its
  own checks.

## Requirements

### REQ-AGENTS-SETUP-READINESS-001: Agent installation and sign-in

#### Acceptance criteria

- **AC-AGENTS-SETUP-READINESS-001.1:** Supported agent rows shall show the
  location of the check and one actionable status. The states shall cover
  install needed, installing, checking, sign-in needed, ready, and unable to
  verify. A failed installation shall show a retry when permitted.
- **AC-AGENTS-SETUP-READINESS-001.2:** A current positive provider result for
  the detected runtime shall establish readiness. An explicit missing or
  rejected sign-in shall show **Sign in** when managed host login applies.
  A timeout, locked store, unsupported method, or missing evidence shall
  show a retry or scope-specific instructions. Results shall apply only to
  the execution environment and sign-in settings checked.
- **AC-AGENTS-SETUP-READINESS-001.3:** When a user starts an installation
  from first-run setup or the agent catalog, the selected row shall stay
  visible through the post-install check. A signed-out user shall be able to
  start sign-in from that row. A signed-in user shall be able to continue
  without opening a terminal. First-run navigation and **Skip** shall remain
  available under the existing model-setup rules.
- **AC-AGENTS-SETUP-READINESS-001.4:** Sign-in shall start only on explicit
  user action. The sign-in surface shall offer **Check sign-in** and return
  the result of a fresh check to the originating row. An unfinished or
  cancelled sign-in shall leave a visible recovery action. A result from a
  superseded runtime, selection, or check shall have no effect on the
  current row.
- **AC-AGENTS-SETUP-READINESS-001.5:** The setup UI shall offer server install
  and sign-in actions only to users authorized to manage the Kandev server.
  Other users shall see instructions to get help. Setup status and diagnostics
  shall contain only sanitized evidence. The provider's sign-in terminal shall
  handle its private interaction.
- **AC-AGENTS-SETUP-READINESS-001.6:** On phones, **Settings > Agents**
  shall provide the same installation, sign-in, and recheck outcomes as
  desktop. Touch and keyboard users shall have visible actions and status
  feedback. A phone visit shall preserve the desktop tour state. Localized
  setup and sign-in actions shall have at least 44px touch targets.
- **AC-AGENTS-SETUP-READINESS-001.7:** When a supported task uses matching
  local credentials, Start Task shall offer a setup action for a known
  host blocker. Closing the setup surface shall return to the existing
  draft. Task creation shall require the existing explicit submission action.
- **AC-AGENTS-SETUP-READINESS-001.8:** SSH, container, and other isolated
  execution settings shall use their own credential guidance. When a
  session reports an authentication failure, guidance shall name its
  execution environment and keep the session's existing eligible retry.
  When the environment is unknown, the card shall give general execution-host
  guidance. A server-side setup check shall apply only to the server.

## Out of scope

- Saved provider accounts, account switching, and Kandev-managed OAuth.
- New sign-in methods for Antigravity, OpenCode, Cursor, or other providers.
- Remote installation, credential transfer, and remote sign-in probes.
- Changes to launch admission, native session retry, or desktop tour
  availability.

## Related contracts

- [First-run profile setup](first-run-agent-setup.md)
- [Authorized profile discovery](profile-capability-discovery.md)
- [Session authentication recovery](session-authentication-recovery.md)
- [Remote authentication admission](remote-auth-admission.md)
- [First-run dialog availability](../../ui/requirements/first-run-dialog-availability.md)

## Design and delivery

- [Agent setup readiness design](../system-design/agent-setup-readiness.md)
- [Implementation package](../../../plans/agent-setup-readiness/plan.md)
