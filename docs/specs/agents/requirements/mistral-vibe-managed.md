---
status: draft
system: agents
created: 2026-12-20
owners:
  - kandev
---

# Managed Mistral Vibe Requirements

## Overview

Operators need Mistral Vibe to be a first-class built-in agent and need
authorized local usage collectors to reuse the same Vibe login. The agent
system owns agent identity, runtime management, provider authentication, and
the ACP session identity that collectors use. The existing custom-ACP contract
in [Mistral Vibe ACP](mistral-vibe-acp.md) remains valid.

## Terminology

- **Managed Vibe runtime:** The native `vibe-acp` binary provided by the
  `mistral-vibe` PyPI package (installed with `uv tool install`), whose
  version Kandev probes and surfaces. Vibe is not published on npm; the ACP
  implementation name `@mistralai/mistral-vibe` is an identifier string, not
  a package name.
- **Vibe login:** The API-key or browser/OIDC credential already stored by
  Mistral Vibe for the current host user.
- **Usage collector:** A trusted local component that reads token usage or
  subscription utilization without receiving prompt or response content.

## Requirements

### REQ-AGENTS-MISTRAL-VIBE-002: Built-in managed Vibe agent

**Intent:** An operator can select and update Vibe like other built-in managed
agents instead of maintaining a custom ACP profile.

#### Acceptance criteria

- **AC-AGENTS-MISTRAL-VIBE-002.1:** When the built-in agent registry loads, it
  shall expose a Mistral Vibe agent that launches the native `vibe-acp`
  binary over ACP and preserves the existing Vibe HTTP MCP compatibility
  behavior.
- **AC-AGENTS-MISTRAL-VIBE-002.2:** When Kandev manages the Vibe runtime, it
  shall probe the installed `vibe-acp` version through the native runtime
  version probe, declare read-only release metadata for the `mistral-vibe`
  PyPI distribution, and provide an install script using `uv tool install`.
  Runtime updates remain externally owned (the agent registers in the
  manual update-capability class): Kandev shall not pin, stage, or roll back
  candidate versions the way the npm managed-runtime catalogue does.
- **AC-AGENTS-MISTRAL-VIBE-002.3:** When Office routes work to the built-in
  Vibe agent, the routing catalogue shall accept its provider ID and launch
  shall resolve `MISTRAL_API_KEY` through the existing credential manager.
  The credential value shall not appear in profiles, logs, or UI responses.
- **AC-AGENTS-MISTRAL-VIBE-002.4:** When a Vibe ACP session starts, Kandev
  shall expose the stable Vibe unified-session UUID to authorized usage
  collectors. An unresolved or mismatched identity shall make cost attribution
  unavailable rather than assigning usage to another session.
- **AC-AGENTS-MISTRAL-VIBE-002.5:** When the Vibe login is missing or expired,
  Kandev shall show a re-authentication state and shall not start a new session
  or expose the credential. Active sessions shall remain unchanged.

### REQ-AGENTS-MISTRAL-VIBE-003: Reuse the Vibe login for usage collectors

**Intent:** Authorized local usage collectors can report Vibe usage without
requiring a second Mistral login.

#### Acceptance criteria

- **AC-AGENTS-MISTRAL-VIBE-003.1:** When a Vibe login already exists, an
  authorized local usage collector shall resolve the same API key or
  unexpired OIDC credential without asking the operator to create a separate
  provider credential.
- **AC-AGENTS-MISTRAL-VIBE-003.2:** A usage collector shall not write, rotate,
  or refresh the Vibe credential and shall not log or persist its value. An
  expired OIDC credential shall produce a re-login-required state.
- **AC-AGENTS-MISTRAL-VIBE-003.3:** When the credential store is unavailable
  or uses an unsupported format, the affected usage reading shall be explicitly
  unavailable and other providers shall continue to refresh normally.

## Out of scope

- Sharing OIDC refresh grants or refresh tokens with plugins.
- A new remote-executor credential transport.
- Reading prompt or response content for usage accounting.
- Automating interactive Vibe login.
- Replacing the existing custom-ACP contract in `REQ-AGENTS-MISTRAL-VIBE-001`.
