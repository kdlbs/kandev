---
status: draft
system: plugins
created: 2026-12-23
owners:
  - Fclem
---

# Guarded Agent Profile Model Write Requirements

> Technical design: [Guarded agent profile model write](../system-design/agent-profile-model-write.md).
> Boundary: [Plugins change saved models, not launches](../../../decisions/2026-12-23-plugin-model-access-boundary.md).

## Overview

A plugin can list agent profiles, but it cannot change the model of one. This
capability lets a plugin replace the start or fallback model of a saved profile,
and never overwrite a model that someone else chose in between. It names no model
family, alias or version rule. Those stay in the plugin.

The plugin system owns this contract because it owns the Host API and plugin
permissions. The [agent system](../../agents/README.md) owns the profile data and
its validation rules.

## Terminology

- **Start model:** the model that a profile uses for a new session.
- **Fallback model:** the model that a profile names for use when its start
  model is unavailable.
- **Instance-wide profile:** a profile that no single workspace owns.

## Requirements

### REQ-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001: Guarded model replacement

**Intent:** A plugin can move a profile to another model and never overwrites a
choice that someone else made in between.

#### Acceptance criteria

- **AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.1:** When a plugin that declares
  `api_write: agent_profiles` replaces the start or fallback model of an
  instance-wide profile and the saved model equals the expected one, the system
  shall save the new model, change no other setting and update open browsers. The
  saved model shall survive a restart.
- **AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.2:** When the saved model already
  equals the requested one, the system shall report that nothing changed. When it
  is any other unexpected value, the system shall save nothing and return the
  saved model, including when the value changed while the system checked the
  request.
- **AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.3:** When the profile's own account
  and environment do not offer the requested model, the system shall refuse the
  change, even if the agent offers that model elsewhere on the host. The system
  shall not refuse on a model list that is more than one minute old without
  checking the profile again.
- **AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.4:** When the profile's models cannot
  be checked, the system shall refuse the change with a result that differs from
  a permanent refusal, so that the plugin can try again later. When any setting of
  the profile is saved during the check and its model stays the same, the system
  shall save nothing and return the same kind of result.
- **AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.5:** The system shall refuse a change
  to a dynamic profile, a workspace-owned profile or a profile with a custom
  provider, a request with an empty model, a new start model for a profile that
  uses Copilot Fusion, and a change that violates the profile's exact-model rule.
- **AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.6:** When the plugin does not declare
  the capability, the system shall deny the change. A plugin that declares it
  shall not need a signed-in user.
- **AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.7:** A refusal shall not contain
  local paths, discovery errors, secret references or environment values.
- **AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.8:** After a replacement, a new
  session shall start from the saved model without contacting the plugin.
  Existing sessions shall keep their own model.

## Out of scope

- Model aliases, families or version comparison in Kandev.
- A Host read of an agent's model list, and profile change events for plugins.
- Plugin entries in model pickers, and stored references to a plugin selection.
- A plugin call while a session starts or resumes.
- Reading or changing the model of a running session or a workflow rule.
- Any other profile field.
