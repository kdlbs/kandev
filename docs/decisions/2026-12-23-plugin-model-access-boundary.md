# ADR-2026-12-23-plugin-model-access-boundary: Plugins change saved models, not launches

**Status:** proposed
**Date:** 2026-12-23
**Area:** backend, protocol

## Context

A user wants a profile to follow the newest version of a model family. The
maintainers declined that feature in core in
[#6128](https://github.com/kdlbs/kandev/issues/6128), because its ongoing
complexity is large for its value, and suggested a plugin. The current Host API
does not give a plugin enough access.

Two boundaries are possible. A plugin can keep the saved concrete model current
before a session starts. Or Kandev can store a reference to a plugin's selection
and resolve it in the pickers and at launch.

## Decision

1. Kandev stores and launches concrete model IDs only. A plugin is never
   consulted while a session starts or resumes.
2. A plugin influences the model through a conditional write to an instance-wide
   profile. The write names the expected old value, and the Host checks that the
   profile offers the new one.
3. The write uses the manifest capability `api_write: agent_profiles`, not a
   workspace grant. An instance-wide resource needs instance-level authority, and
   the operator who installs the plugin has it.
4. Alias, family and version rules stay in the plugin.

The contract is in the
[system design](../specs/plugins/system-design/agent-profile-model-write.md).

## Consequences

- A saved profile works without the plugin, because it holds an ordinary model.
- The launch, resume, workflow and picker code does not change.
- Pickers show the concrete model, not "Opus-latest". The user chooses what to
  follow on the plugin's own settings page.
- A profile is as current as the plugin's last check, not as the moment of launch.
- Workflow rules and running sessions that name a model do not follow. A workflow
  step can select a followed profile instead.
- An automatic plugin update can add the capability without a new confirmation,
  as for other `api_write` resources.

## Alternatives Considered

### Plugin-provided model selections

One contract could cover both the list and the resolution. When a catalog
changes, the Host would send it to the plugin. The plugin would return entries
with a key, a label, a second line and one concrete model. The Host would check
each model against the catalog and store the result. A launch would read the
stored result and fall back to the last concrete model, so a slow, missing or
wrong plugin could not block it. Require exact model and the fallback model would
apply after resolution, to the concrete model.

Not selected now. Because a safe version resolves before the launch, its result
equals a conditional write to the profile. The extra benefit is the entry in the
pickers, and coverage of workflow rules and sessions. The extra cost is a second
kind of stored selection in profiles, workflow rules and sessions, and in their
import, export, MCP and external API forms. For scale, 46 production source files
in `apps/backend` and `apps/web` mention the fallback model, a single existing
profile setting. This is close to the design that the maintainers declined.

Reconsider it when a released plugin shows demand for entries in the pickers, and
a second plugin needs the same contract.

### Setting the model of a running session

Not selected. A safe setter must exclude a running turn, order itself against
queued prompts, store the value for the next resume and handle a browser tab that
still shows the old model. `SetSessionMode` does none of these, so it is not a
template. New sessions already use the new model through the profile, and the user
can switch a running session in the existing picker.

### A workspace grant for the profile write

Not selected. A manager of one workspace would approve a change that affects all
of them. "A grant in any workspace" has the same problem.

### A model catalog read and profile change events

Not selected. A plugin that follows a model family can form its request from the
profile list and learns from the write's result whether the profile offers the
model. The `agent_profile.updated` payload also contains the profile's environment
variables, so publishing it for more changes would send those to every subscribed
plugin.

### A per-profile opt-in in core

Not selected. It adds a setting, storage and UI to core for a choice that the
plugin's own settings page can hold. The expected-value check already prevents a
plugin from overwriting a choice it has not seen.

### The external agent API only

It can change a profile's model today. It needs authentication to be enabled and a
token to manage, and it cannot protect a change that a user saves at the same
moment.
