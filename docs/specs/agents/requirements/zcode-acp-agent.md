---
status: draft
system: agents
created: 2026-12-17
owners:
  - kandev
---

# ZCode model selection requirements

## Overview

A user can run any model advertised by ZCode, including GLM-5.3, using
ZCode's own coding tools and sign-in. Agents owns the built-in agent identity,
profile choices and provider session contract. Settings and Tasks present them.

## Terminology

- **ZCode** is the Z.ai coding agent. A Kandev-managed community bridge
  exposes it over the Agent Client Protocol (ACP).
- **GLM-5.3** means the full model on the chosen provider. GLM-5.3-Flash,
  another provider's GLM-5.3 and the current provider default are distinct choices.

## Requirements

### REQ-AGENTS-ZCODE-001: ZCode profiles

Users can select ZCode without maintaining a custom command.

#### Acceptance criteria

- **AC-AGENTS-ZCODE-001.1:** On a supported local host Kandev shall identify
  one built-in ZCode agent. It shall report installation only when the native
  CLI passes a version check and npx is available. A missing prerequisite shall leave it
  unavailable until a successful refresh. Discovery shall install nothing. Probes and
  launches shall use the selected exact bridge version without a global bridge install.
  Overlapping discovery requests shall share the native version check.
- **AC-AGENTS-ZCODE-001.2:** On desktop and phone, the profile shall offer
  every model advertised by the bridge, including custom models and identical
  names from distinct providers. Users shall be able to select any with keyboard
  or touch, save, and reopen the same provider and model after reload. A
  refresh that omits it shall leave the saved selection intact and shall
  not offer an invented replacement as GLM-5.3.

### REQ-AGENTS-ZCODE-002: Structured ZCode tasks

A user can require an exact model for a task and verify which model answered.

#### Acceptance criteria

- **AC-AGENTS-ZCODE-002.1:** With a signed-in, eligible account and an exact
  ZCode profile, a task shall start in the selected workspace on that
  provider and model even when the runtime default differs. Desktop and phone
  shall show the response in chat and allow a follow-up in the same conversation.
- **AC-AGENTS-ZCODE-002.2:** Without explicit mode overrides, new sessions
  shall start in build mode. With automatic approval off, a normal file or
  shell approval requested by ZCode shall reach the user. Rejecting it shall
  deny the action.
- **AC-AGENTS-ZCODE-002.3:** If the executor omits or rejects the requested
  model on a strict profile, launch shall fail visibly before inference.
  After access is restored, the user shall be able to retry with the saved
  profile. Compatible profiles shall retain the existing
  [fallback policy](no-silent-model-fallback.md).
- **AC-AGENTS-ZCODE-002.4:** If sign-in is missing or expired, an authentication
  failure returned by ZCode shall be visible even when discovery listed the
  model. After signing in externally and refreshing, the user shall be able
  to run the task without replacing the profile or entering credentials in chat.

## Out of scope

- Native CLI installation or updates, hosted sign-in, remote credential transfer,
  terminal passthrough and direct GLM API access.
- New model defaults, billing estimates, bridge-specific remote access and
  custom controls for modes or reasoning.
