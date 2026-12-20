---
status: current
system: agents
requirements:
  - REQ-AGENTS-ACP-V2-001
  - REQ-AGENTS-ACP-V2-002
  - REQ-AGENTS-ACP-V2-003
  - REQ-AGENTS-ACP-V2-004
  - REQ-AGENTS-BACKGROUND-WORK-001
  - REQ-AGENTS-BACKGROUND-WORK-002
  - REQ-AGENTS-BACKGROUND-WORK-004
  - REQ-AGENTS-BACKGROUND-WORK-005
  - REQ-AGENTS-BACKGROUND-WORK-006
---

# ACP version negotiation system design

## Purpose and boundaries

The Agent system owns ACP negotiation and projection into Kandev's agent events.
The lifecycle manager retains process ownership and the delivery journal retains
prompt submission and event identity.

| Requirement | Design |
| --- | --- |
| `REQ-AGENTS-ACP-V2-001` | [Launch admission and negotiation](#launch-admission-and-negotiation) |
| `REQ-AGENTS-ACP-V2-002` | [Session and turn handling](#session-and-turn-handling) |
| `REQ-AGENTS-ACP-V2-003` | [Recovery and rollback](#recovery-and-rollback) |
| `REQ-AGENTS-ACP-V2-004` | [Diagnostics and verification](#diagnostics-and-verification) |
| `REQ-AGENTS-BACKGROUND-WORK-001`, `002`, `004`, `005`, `006` | [Background work projection](#background-work-projection) |

## Launch admission and negotiation

Retire `features.acpV2` and `KANDEV_FEATURES_ACP_V2` in the append-only
runtime flag registry. Remove profile, config, admin, boot and translation
entries. Leave old override rows inert under
[ADR 0018](../../../decisions/0018-runtime-settings-overrides.md).
Remove the startup setter and flag-only prompt admission checks. Preserve
the per-launch preference and selected connection version.

The lifecycle manager resolves eligibility before it sends the local standalone
launch configuration. Offer v2 on every local structured ACP task launch with
ordinary local credentials. Apply the same
decision to cold, promoted and restored connections. Remove agent ID, package
version and native binary preference checks from protocol selection. Keep the
chosen executable, arguments, auth and installation policy unchanged. Never
force a managed binary just to negotiate v2. Keep provider extensions gated by
their own advertised capabilities and identity checks.
The authenticated agent configuration carries the preference to agentctl, including
when a task starts an agent on a helper that already serves its workspace.
An absent field means v1. Workspace-only operations, utilities, profile probes,
gateway launches, and other executors use their existing paths.

Agentctl owns the protocol selection for the lifetime of each connection.
The existing v1 adapter sends the usual v1 initialize request for a v1 launch.
For a v2 candidate, send `protocolVersion: 2` with v2 `info` and `capabilities`.
Require version 2 and valid v2 `info` before session traffic. The response can
omit optional capabilities. Test the standard v2 contract with Kandev's client
identity.

If the response selects version 1, return a typed fallback result to the
process manager. The same result applies when a peer stamps 2 onto a v1
envelope, or returns a version-negotiation error that explicitly offers v1.
Stop and join the first subprocess. Use the original launch snapshot to start one
fresh process and send full v1 client capabilities. Propagate ambiguous envelopes,
transport errors, and post-handshake failures through the normal error path.
Report the selected ACP version from the adapter that supplies agent info for
the initialize response's process generation.

## Go wire boundary

Keep the v1 bindings at the SDK root. Add separate v2 bindings in
`kdlbs/acp-go-sdk` and pin their provenance to ACP schema
`schema-v2.0.0-beta.1`. Reuse the fork's generic `Connection`, JSON-RPC errors,
notification ordering, and cancellation. Build a typed v2 client for the methods
the pilot uses. Validate these wire types against the pinned schema and captures.
Whole-schema generation is a separate step because the current generator collides
on the v2 state union and injects v1 fields into v2 setup types.

Register the v2 adapter at the existing `agent.ProtocolACP` factory boundary.
Share the existing configuration, MCP attachment, and event contracts.
Keep version-specific wire structures in the version-specific adapter.
The native Codex app-server protocol has its own factory branch.

## Session and turn handling

- Pass supported MCP transports under the v2 session capabilities. Reuse the
  per-session server configuration and attachment evidence. V2 delegates
  agent-side execution to the agent and carries terminal output for display.
- Read setup config options by `configId` and use the typed discriminator
  when applying a model or mode change. Handle auth methods by `methodId`.
  Auth errors use the existing sign-in route for the configured provider.
- Cache setup settings internally while strict startup applies the session's
  configuration. Publish the settled settings even if the setup snapshot
  arrives after the execution becomes ready. Provider-restored sessions
  continue to publish the restored configuration.
- Bind one active foreground submission at a time. Keep the Kandev submission
  ID stable and use it as the v2 `idempotencyKey` when available.
  Correlate the reply and user message update by session and `messageId`.
  Either order can occur. A reply with `messageId` establishes acceptance.
- Process `session/update` in order. Use `state_update` for foreground
  progress, a pending user action, and completion. Publish the terminal
  event once after earlier deltas clear the update queue. Preserve explicit
  failure and cancellation reasons. If the stop reason is missing or unknown,
  record that the turn stopped with an unknown outcome and keep the runtime
  available for the next turn. Release the state lock before waiting for
  ordered event delivery so cancellation and callbacks can still inspect state.
- Scope message and tool updates to their session and entity ID. An omitted
  field preserves the value, `null` clears it, and chunks append to it.
  Keep the latest whole-message or tool snapshot for projection and replay.
  Preserve the prompt generation on each projected message replacement.
  Resolve an omitted generation from the execution at publication.
  Route reported child sessions under the parent with their own IDs.
  Skip well-formed future update variants and keep later updates flowing.
- Use `session/cancel` for a foreground interrupt. The terminal state
  settles cancellation. Use the existing permissions and elicitation handlers
  for validated v2 requests. Keep replies, timeouts, and request cancellation
  scoped to the process generation and session. Advertise a capability only
  if Kandev can satisfy its callbacks.

## Background work projection

When `AgentBackgroundWorkEnabled` is on, read the attached root session's live
`state_update.background`. Emit changed terminal and child observations in
the same ordered batch as other adapter events. The shared workload stream
feeds the viewer. `observeForeground` continues to settle the foreground turn.
[Shared design](background-work.md)

Keep one record per reporting session, entity kind, and wire ID. Reuse titles
and source references from the existing terminal and child projection. A
typed tool reference to a terminal uses that terminal's ID for correlation.
Keep the launch prompt generation and submission ID from the matching live
entity or typed launch reference when available. Do not attribute a later list
or exit to the turn that happens to be active when it arrives.

Decode each terminal snapshot and each output chunk from base64 before
replacing or appending bytes in the bounded terminal cache. A child reported
idle with a nonempty child background list remains running. Preserve explicit
waiting and unknown child states. A terminal reference can arrive before its
first terminal frame; keep that alias separate from whether the frame has been
observed so the first terminal frame remains a tool-call announcement.

- A concrete list replaces background membership. An empty list means that
  the root reports no background work. If the list is omitted or null,
  activity is unknown.
- If a tracked item leaves the list or activity becomes unknown, remove it
  from the running count and retain its history. An already observed exit
  keeps its outcome. A child can return under the same identity after a
  foreground wait. If a listed child reports `requires_action`, show it
  as waiting. If it reports `unknown`, show unknown activity.
- A matching terminal exit records its outcome and any exit code after
  foreground idle or delisting. Reuse the terminal's bounded retained output
  when publishing the observation.

Keep the projection read-only. Use root snapshots for the displayed inventory
and the existing replay boundary for live observations. Do not publish
pre-marker background snapshots as current membership; reconcile the first
live post-marker list even when it matches the last replayed list. Reconcile
known keys after a same-root resume and start a fresh map after a native
session change.
[ACP v2 background work](https://agentclientprotocol.com/protocol/v2/prompt-lifecycle#background-work)
and [Codex ACP background work](https://github.com/agentclientprotocol/codex-acp/blob/v2.8.0/docs/background-work.md)

## Recovery and rollback

Use `session/resume` with the saved native ID for a fresh v2 connection.
When Kandev needs history replay, set `replayFrom: { "type": "start" }`.
Use `replay_complete` and the response to finish attachment. Reconcile the
replay with the saved projection before processing the live update stream.
Keep the saved identity if replay or resume fails. Reuse the existing
`session/load` and `session/resume` paths for a fresh v1 connection.

The agentctl instance reports its selected version through authenticated
instance information. Adoption reads that version and the delivery cursor
while keeping the existing connection. Both negotiated versions stay usable
under normal admission rules across restart. Neither old overrides nor
adoption force a reconnect. Never upgrade a running transport in place.

A correlated RPC error before acceptance can reject the submission. A loss
of transport before a correlated reply leaves the acceptance outcome unknown.
Use the existing recovery contract for ambiguous outcomes. Replaying history
alone cannot establish that the provider did not insert a prompt.

## Diagnostics and verification

Log the agent ID, agent version, requested and selected protocol version, and
the fallback reason with the existing initialize trace. For decoded session
notifications and normalized events, follow the [platform debug logging
contract](../../platform/system-design/acp-debug-log-retention.md#acp-v2-diagnostics).
Keep full wire capture on the explicit `acpdbg` path.
The debugger defaults to v1 and can request v2 directly
with `--protocol-version 2`. For v2 it waits for foreground completion and can
replay from the start with `session/resume`.

Exercise an unknown provider, the original bridges and a legacy OpenCode
peer. Check fresh fallback replaces launch-scoped plugin leases and retires
the old subscription before any session request. Keep the same native
conversation identity on restore. Validate the response shape even when the
version number matches. The [ACP v2 migration guide](https://agentclientprotocol.com/protocol/v2/migration)
and [Preview schema release](https://github.com/agentclientprotocol/agent-client-protocol/releases/tag/schema-v2.0.0-beta.1)
define the wire behavior.
