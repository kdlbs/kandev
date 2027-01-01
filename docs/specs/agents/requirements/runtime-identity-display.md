---
status: active
system: agents
created: 2026-10-22
owners:
  - Kandev
---

# Agent runtime identity display requirements

> [Agent readiness overview](agent-readiness-overview.md) proposes replacing the presentation part of AC-AGENTS-RUNTIME-IDENTITY-001.7. The current text applies until that requirement is active.

## Overview

Users scan the Agents page to find a profile or act on an agent. A single
Runtime details action gives them the selected runtime for new sessions and
the local CLI evidence they need for troubleshooting. The agent system owns
runtime identity and its interpretation.

## Terminology

- **Session runtime:** The runtime selected for subsequent structured agent sessions.
- **Detected CLI:** A local executable discovered on the Kandev host.
- **Diagnostics:** Local discovery evidence shown inside Runtime details.

## Requirements

### REQ-AGENTS-RUNTIME-IDENTITY-001: Understand session runtime identity

**Intent:** Users can identify the runtime Kandev selects without confusing it with a local installation.

#### Acceptance criteria

- **AC-AGENTS-RUNTIME-IDENTITY-001.1:** For a managed npm selection, Runtime details shall show Kandev ownership, the exact selected package, and its effective version together under the runtime for new sessions.
- **AC-AGENTS-RUNTIME-IDENTITY-001.2:** When the selection is native, harness-owned, or custom, Runtime details shall identify that source even if the agent has a managed fallback.
- **AC-AGENTS-RUNTIME-IDENTITY-001.3:** Opening Runtime details shall also reveal any detected local CLI path, observed CLI version, or existing version failure reason in a Diagnostics section. The section shall appear only when local discovery evidence exists.
- **AC-AGENTS-RUNTIME-IDENTITY-001.4:** Missing or unrecognized runtime identities or versions shall display as unknown. Observed local CLI versions shall remain identified as discovery evidence. The runtime information shall describe new structured sessions.
- **AC-AGENTS-RUNTIME-IDENTITY-001.5:** Desktop and phone users shall reach and dismiss the same details by explicit activation. The button shall have a localized accessible name identifying the agent and a target of at least 44 by 44 pixels on phones and coarse pointers. Long values shall wrap within the surface. The surface shall return focus to the button on keyboard dismissal or explicit close. Copy shall be localized in all shipped locales.
- **AC-AGENTS-RUNTIME-IDENTITY-001.6:** Opening and closing Runtime details shall read from existing settings data. It shall be independent of installation, updates, authentication, runtime selection, and profile collapse.
- **AC-AGENTS-RUNTIME-IDENTITY-001.7:** Each installed agent card shall start with a compact header containing its name, applicable status, and actions, including a Runtime details info button. Runtime labels, package and version lines, and Diagnostics shall appear only after activating that button. Runtime details shall be reachable even while profiles are collapsed. Applicable login, setup, profile, and update actions shall be directly reachable from the card.

## Out of scope

Changing executable selection, runtime update policy, availability detection, authentication,
model discovery, running sessions, or executor installation ownership.
