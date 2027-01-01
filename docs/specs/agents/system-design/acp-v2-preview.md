---
status: current
updated: 2026-12-29
system: agents
requirements:
  - REQ-AGENTS-ACP-V2-005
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

The lifecycle manager resolves eligibility before it sends the
launch configuration. Offer v2 on every local, SSH and Remote Docker structured ACP task launch with
ordinary credentials. Antigravity is excluded by agent ID on every executor:
locally its auth policy already keeps v1, remote launches have no such policy, and
the v2 adapter does not send its required client identity. Apply the same
decision to cold, promoted and restored connections. Apart from that exclusion, remove agent ID, package
version and native binary preference checks from protocol selection. Keep the
chosen executable, arguments, auth and installation policy unchanged. Never
force a managed binary just to negotiate v2. Keep provider extensions gated by
their own advertised capabilities and identity checks.
The authenticated agent configuration carries the preference to agentctl, including
when a task starts an agent on a helper that already serves its workspace.
An absent field means v1. Workspace-only operations, utilities, profile probes,
gateway launches, and other executors use their existing paths.

Preparing a workspace without an agent records whether the execution is eligible
for v2; it does not start a connection or select a version. The preference
describes the execution's connection scope, not whether this launch starts an
agent. A later agent start on that execution sends the recorded preference in
its agent configuration, both when it reuses the configured command and when it
promotes the workspace. Every other admission condition is unchanged, and
agentctl still applies its own gateway and auth-policy checks.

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
`kdlbs/acp-go-sdk` and target ACP schema
`schema-v2.0.0-beta.9`. Reuse the fork's generic `Connection`, JSON-RPC errors,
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
- Show one entry per command. A terminal that an `execute` tool call claims
  before it has anything to show puts its command, output and exit code on that
  call. A terminal that no call claims gets its own entry once it has content.
  Claude names a command before its call claims the terminal, so for Claude a
  command alone does not yet count as content.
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

### Terminal provider errors

For `AC-AGENTS-ACP-V2-002.3`, project the error on the first qualifying
root idle transition with stop reason `error`. Use the same
`acp.ProviderErrorFromError` conversion as a rejected prompt, with the RPC
code, message, decoded optional data and adapter-owned agent and model.
Read this context under the existing adapter lock without reacquiring it.
Keep only the validated projection on the owning prompt until acknowledgement.
Duplicate idle frames cannot replace it.

On that outcome alone, publish the stable generic foreground failure text in
`Error` and `ReportedPromptFailure`, with the sanitized `ProviderError`
alongside it. The stable text lets the retained Codex policy warning pair with
its recognized notice; routing uses the typed provider error. Retain the
runtime. A validated high-confidence quota classification may populate the
existing localized quota-recovery metadata without changing this adapter
contract. A qualifying unsolicited idle uses the same projection on its
synthetic event without acquiring a prompt generation. Missing or unusable
errors keep the generic foreground failure with no provider diagnostic.
Never attach raw error data or carry evidence into another outcome, including
an acknowledgement mismatch. The [provider classifier](claude-session-limit-classification.md)
and existing route policy decide whether recovery is eligible.

### Requests during a live notification

For `REQ-AGENTS-ACP-V2-002`, preserve foreground root and known child routing.
When there is no adapter `promptTurn`, a fresh live root `running` or
`requires_action` state opens an interaction scope for the attached ACP
connection, root session and notification cycle. Use the same freshness
rule for settlement, including after `replay_complete`. Transitions between
these states keep the same scope. A request may precede its tool row.
Replay snapshots, background lists, terminal output, child events and
requests alone cannot establish root ownership. Background subagents have
their own scopes, described [below](#requests-from-background-subagents).

Opening the scope does not create a prompt or imply activity. A validated
permission or supported form dispatched to its configured handler **does**
count as unsolicited foreground activity. Record it under the adapter lock
before releasing the lock for the handler. This matters because the
orchestrator can lazily start a Kandev turn while persisting the request.
Persist the committed delivery stream and sequence that preceded the request
on a request-created turn. If a newly created request turn cannot persist its
origin, close that turn and reject the request instead of accepting a turn
whose idle cannot settle it. Settlement requires the same stream and a terminal
sequence strictly after that origin; missing, foreign, equal or older origins
fail closed, and delayed duplicates cannot settle a successor. An
agent-started form whose committed origin cannot be resolved is not published
and creates no turn: the handler cancels the provider form. Its idle boundary
may settle readiness and drain a queued successor without inventing a turn or
advancing workflow. A matching request-created turn settles through the normal
terminal path when its idle boundary arrives even if the session was already
waiting for input; the no-turn recovery path applies only when no active turn
exists. Even if the user declines and no text or tool update follows, a
qualifying idle boundary must settle that turn exactly once through
`settleUnsolicitedNotification`. Fence admission honors the request deadline
and adapter close; a fence abandoned by its caller ignores a late consumer
callback. The manager snapshots the committed journal origin off the sole
update-forwarding consumer while the fence holds later emissions, bounded by
the same deadline. If the forwarding consumer cannot certify all preceding
updates after a failed write or during failure drain, it rejects the fence so
the bridge request fails closed instead of reusing an older committed sequence.
Preserve the existing stop reason rules and error handling. Consume activity
and freshness once, guard against duplicate idle, and prevent a late
completion from settling a successor. A state change without any qualifying
activity produces no completion.

Keep ordinary follow-ups queued while the interaction is pending and until
the cycle settles. Validate and reserve prompt admission before agentctl
acknowledges a prompt request. A scope-blocked admission returns a distinct
deferred refusal that leaves the provider prompt unsent and keeps the
orchestrator queue entry pending; it is not reported as a prompt failure or an
uncertain durable submission. Recheck admission before `beginPrompt` installs a
prompt so a racing send cannot displace the request. Queue dispatch still
respects the user's auto-run setting. Only an explicit interrupt that stops the
old cycle can supersede a pending interaction. A steer or queued message alone
cannot. Handle `Cancel` for the live root even without a prompt, forward
the interrupt to the owning session and block new requests from that cycle
until terminal state. Retire the scope on idle, successful session replacement
through `ResetSession` or attachment change, ACP connection loss or `Close`.
Under `REQ-AGENTS-ACP-V2-003`, reconnecting the backend to the same surviving
agentctl process and ACP session preserves pending requests, identities
and original deadlines, including when preview is switched off. Reconcile
existing pending actions without dispatching them again.

Wait outside the lock and recheck scope identity before returning a result.
Use existing policy, offered options and form validation. Request withdrawal
affects only its own wait. Permissions use `GetPermissionTimeout`. On expiry
return ACP `cancelled` and expire only the matching pending chat action by
request and pending IDs. No user rejection is recorded. Forms have no
permission timer and wait for an answer, withdrawal or scope cancellation.
A timeout alone cannot settle the turn. Ignore stale answers even when IDs
are reused. Log bounded local cancellation reasons without arguments, answers
or prompt text. Desktop and phone retain their existing controls.

### Requests from background subagents

A provider keeps background subagents working after the root goes idle, so
root ownership cannot authorize their requests. Each `subagent` entry in the
`background` list of a live root state opens an interaction scope for that
child session. The scope is independent of the prompt turn and of the root
scope. Every live root state resynchronizes the set: a child missing from the
list, or a state without a list, retires the scope and withdraws its pending
requests. This also applies to the attached session while a replacement is
being set up. Replayed states open none.

The root list names a direct child while it or any descendant works. Resolve a
nested session through its recorded parents to that direct child, and use the
child's scope. A session with no recorded launch stays unowned. A child with no
scope, such as a foreground subagent, keeps the prompt-turn routing.

A provider cancel can spare background subagents. An explicit stop therefore
cancels and blocks the scopes open at that moment, so an automatic approval
cannot run commands after the stop. A blocked child stays blocked if it leaves
the list and returns. The next prompt reopens the scopes that are still listed.
A stop that finds the session idle sends `agent.background.block_requests`,
which applies the same block without cancelling the agent. Session
replacement, connection loss and adapter close retire all scopes.

A child permission is marked `background` through the permission event. It
records no unsolicited activity, because no root idle would settle a turn it
opened, and it does not defer prompt admission. The marker is also on the
pending-permission snapshot: admitting a prompt cancels only foreground
requests, and queue guards ignore background ones. Cancellation and external
replacement still count them, because both withdraw them. The orchestrator stores it on
the open or reserved turn. Without one, it uses the session's current turn,
which is where pending actions are read, and it never opens a turn. Answering
it resumes the running session state only when a turn is open or reserved. A
child form can still create a turn through the clarification path, so it counts
as activity and the next root idle with a stop reason settles that turn.

Refusals with no live owner or no handler are logged at warning level with a
bounded reason and no request payload.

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
- A Claude shell can exit before any list names it. Its exit still settles the
  launched job under the
  [exit-before-listing rule](claude-background-shell-terminal-evidence.md#exit-before-listing-0022-and-0106).

### Turn-boundary baseline

For `AC-AGENTS-ACP-V2-002.5`, an actually dispatched `admittedPrompt.run` records
a fresh per-session turn start immediately before `client.Prompt`. Emit
`turn_started` with the session ID through the same ordered projection gate
before the provider request. This applies to human prompts and synthetic
`AdmitPrompt` wake prompts. An admitted-but-aborted request and a
provider-initiated root-state continuation without prompt dispatch neither
emit the boundary nor advance the baseline.

`RecordedTurnStart` returns that per-turn baseline. A native session change
clears it, and provider-MCP resume does not fabricate one before the first
prompt. The v1 adapter already emits this boundary unchanged.

Replacement safety is a separate contract for `AC-AGENTS-ACP-V2-002.6`.
`RecordedProviderSettlementStart` returns `sessionStarted` for the attached
native session, and agentctl's replacement settlement check consumes it through
`ProviderSettlementRecorder` before falling back to `RecordedTurnStart` for
older adapters. A restored idle session therefore has generation evidence
without a prompt, while every provider-owned process since attachment remains
visible to replacement even after a newer prompt advances the parking
baseline.

Keep the projection read-only except for
[targeted Claude Stop](claude-background-shell-terminal-evidence.md#targeted-stop).
Use root snapshots for the displayed inventory
and the existing replay boundary for live observations. Do not publish
pre-marker background snapshots as current membership; reconcile the first
live post-marker list even when it matches the last replayed list. Reconcile
known keys after a same-root resume and start a fresh map after a native
session change.
[ACP v2 background work](https://agentclientprotocol.com/protocol/v2/prompt-lifecycle#background-work)
and [Codex ACP background work](https://github.com/agentclientprotocol/codex-acp/blob/v2.8.0/docs/background-work.md)

### Codex shell exits during resume

For AC-AGENTS-BACKGROUND-WORK-002.6, use the terminal state staged by
`stageUpdate`. After both the resume response and `replay_complete` succeed,
reconcile explicit root terminal exits before draining buffered live updates.
Discard staged evidence on failure. A tool status or a background list alone
cannot establish an exit. Keep historical tool events and output silent.

Use the live shell identity and exit mapping (zero succeeds, nonzero fails).
Carry only the final evidence through the existing background observation path
with an internal indication that it can only update existing work. A fresh
adapter may have no prior inventory. At the durable write boundary, require a
matching unresolved shell in the owning Kandev session and incarnation, with
the same native root, terminal and run identity. Apply the existing ownership
fences and skip ambiguous matches, superseded runs and final rows. Never insert
a row for a replayed foreground terminal. Preserve origin, command and output.

Retry writes a bounded number of times, reloading the row before each retry.
A shell that still fails to save must not prevent later shells from settling.
Log exhausted writes and failed publications. A later successful resume can
reconcile a shell whose exit could not be saved.

Publish only committed changes through the normal background update channel.
Repeated resumes converge on one result without foreground turn events or
changes to queue admission. Keep live list handling and other adapters intact.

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
and [Preview schema release](https://github.com/agentclientprotocol/agent-client-protocol/releases/tag/schema-v2.0.0-beta.9)
define the wire behavior.

## Preserve context usage across patches and replay

Delivered for REQ-AGENTS-ACP-V2-005. See the [delivery plan](../../../plans/acp-schema-upgrade/plan.md).

Use Optional counts on the wire and omit unset fields. Decode optional cost independently, keeping valid cost available to SDK clients. Stage independent cost patches for the [costs-owned ledger path](../../costs/system-design/conversation-usage.md). Preserve explicit zero, clears and invalidity separately. Merge counts in the per-session projection shared by stageUpdate and live updates. Stage without emitting. At commitAttachment install the staged state, emit its measurement once if observed and then process queued live events in order. Discard failed staging, including post-marker events specific to the failed attachment. Preserve the prior active session. Never carry another session’s capacity into a new attachment.

For explicit ACP measurements add an optional presence state alongside the existing integer fields (absent for legacy producers, otherwise known, used_unknown or size_unknown, with missing capacity taking precedence). Keep any surviving value in the adapter. Carry state through AgentEvent, lifecycle payloads, watcher and generation-checked orchestrator writes. For explicit unknowns bypass resolveContextWindowValues catalog inference. Persist and broadcast a replacement measurement with the state, removing stale numeric keys while preserving unrelated metadata. Restore the same state on hydration. A known zero survives omitempty via the state. The web hook must interpret the state before defaulting missing values. Follow the [existing pending display](../../ui/requirements/context-window-unmeasured-state.md) for zero or unknown use with capacity, and hide invalid or missing capacity. Legacy events retain existing behavior.

Expose SDK calls for session.delete and current tool capabilities.cancel. An acknowledgement only accepts cancellation. No new UI, automatic cleanup or background work action is authorized.
