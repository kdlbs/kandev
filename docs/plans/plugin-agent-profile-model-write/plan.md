---
created: 2026-12-23
status: draft
requirements:
  - REQ-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001
system_design:
  - ../../specs/plugins/system-design/agent-profile-model-write.md
legacy_specs: []
---

# Implementation Plan: Guarded Agent Profile Model Write

## Overview

Add one Host method that lets a plugin replace the start or fallback model of a
saved agent profile, only while the profile holds the model that the plugin
expects. One work order contains the whole change.

The maintainers accepted the proposal in
[issue 6208](https://github.com/kdlbs/kandev/issues/6208).

## Scope

### In scope

- The `ReplaceAgentProfileModel` RPC, its SDK accessor and the
  `api_write: agent_profiles` capability.
- Four additional fields on the SDK's `AgentProfile`.
- One conditional store method, which replaces the empty-only method.
- Plugin authoring, manifest and contract documentation.

### Out of scope

- A model catalog read and profile change events for plugins.
- Model aliases and version rules, which belong to a plugin.
- Session start, resume, workflow and picker code, migrations, UI and flags.

## Technical approach

The change reuses the existing profile discovery with its cache, the exact-model
validators, the profile broadcast and the conditional store update. The rejected
alternatives are in the
[decision record](../../decisions/2026-12-23-plugin-model-access-boundary.md).

## Tests

Criterion suffixes refer to `AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001`.

| Criteria | Evidence |
| --- | --- |
| .1, .2 | `settings/store`: `TestReplaceAgentProfileModel`, `TestReplaceAgentProfileModelPostgres` |
| .1 to .5, .7 | `settings/controller`: `TestReplaceProfileModel*` |
| .6, .7 | `plugins`: `TestReplaceAgentProfileModelWire*` |
| .8 | `settings/controller`: `TestReplacedProfileModelIsUsedByNextSession`, and a live check with the plugin stopped |

No screen changes, so there is no browser test.

## Work orders

- [x] [Task 01: Replace a profile model safely](task-01-replace-profile-model.md)

## Risks

- An automatic plugin update can add the capability without a new confirmation,
  as for other `api_write` resources.
- A Settings save that read the profile earlier can restore the old model. The
  person's save wins.
