---
status: current
system: platform
requirements:
  - REQ-PLATFORM-BG-GRADUATION-001
---

# Background work graduation design

## Purpose and boundaries

Retire the installation switch while preserving the enabled behavior of the
[Agents viewer and provider contract](../../agents/system-design/background-work.md).
Platform owns the registry and startup payload. Agents owns capability
negotiation and Tasks owns session access, actions and persisted history.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| REQ-PLATFORM-BG-GRADUATION-001 | Registry and persistence, Managed runtime compatibility, Task and browser flow, Failure and recovery |

## Registry and persistence

Remove the profile entry from the embedded YAML linked at the repository root,
the FeaturesConfig field, registration and web default in the same patch.
Append the exact pair `features.agentBackgroundWork` and
`KANDEV_FEATURES_AGENT_BACKGROUND_WORK` to retiredRuntimeFlagIdentities.
The registry drives both effective values and settings cards. Unknown writes
follow its existing rejection path. Never consult the old override during launch.
Leave rows intact for rollback and keep the retired identity reserved.
No job data migration, backfill, replacement preference or new telemetry.

## Managed runtime compatibility

For every new managed launch, ManagedAgentctlStartupConfig sends the existing
`agentBackgroundWorkEnabled` field as true, including to older agentctl versions
that understand it. Keep this wire field separate from public features. An
older backend sending false or omitting the field, and a direct agentctl launch,
retain their current conservative behavior. Preserve forwarding through server
config, process manager, ACP normalization and ACP v2. Never substitute ambient
environment values. Preserve OpenCode plugin eligibility, provider versions,
Codex app-server opt-in, Claude handoff and steering settings. Reconnecting
to an older process never manufactures capabilities.

## Task and browser flow

Remove TaskHandlers' installation boolean, its setter in backendapp and only
the installation checks on HTTP list, detail, action and usage and WebSocket
list, detail and action. Trace the existing authorization path before removal.
Reads require session access. Actions require session execution permission,
a running or waiting job and a supported, available action in the stored
provider declaration. Reject missing or inactive supplied runs and mismatched
jobs before dispatch. Native Codex resolves a stop by terminal item ID and
checks any supplied process ID against that same terminal.
Do not enable generic process control. Preserve the existing workload store,
generation checks and output subscriptions.

Remove the five web feature checks in the session hook, chip, desktop panel
menu, mobile layout and mobile switcher. Preserve valid-session prerequisites,
loading, empty state, history, read-only rendering and active-count visibility.
Settings loses one card. The candidate matrix keeps SSH and canvas round trips
and checks the retired key in the absence assertions.

## Failure and recovery

Unsupported controls remain unavailable. On disconnect rely on existing
snapshot ordering and liveness reconciliation. Inspect existing job IDs,
terminal observations and dispatch counts without logging job output or
credentials. If live conformance fails, retain the current release toggle.
Publish upgrade guidance before delivery. Operators relying on the old opt-out
must defer upgrading or roll back to the prior compatible release and restart
managed peers. Verify rollback against a disposable database copy. Rollback
does not undo observations already recorded.

## Related decisions

- [Runtime feature flags](../../../decisions/0007-runtime-feature-flags.md)
- [Provider-neutral background work](../../../decisions/2026-09-27-provider-neutral-background-work.md)
