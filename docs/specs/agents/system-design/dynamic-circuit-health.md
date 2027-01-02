---
status: draft
system: agents
requirements:
  - REQ-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001
  - REQ-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002
created: 2026-10-31
updated: 2027-01-01
owners:
  - cfl
---

# Dynamic Circuit Health System Design

## Requirement mapping

| Requirement                             | Design section                                         |
| --------------------------------------- | ------------------------------------------------------ |
| `REQ-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001` | Admission, persistence, API, and control read lifetime |
| `REQ-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002` | Provider wait projection and manual attempt |

## Admission and persistence

Fixed-profile admission and failure charging require `features.dynamicAgentRouting`. The routing switch requires a restart. All shipped profiles default on with explicit opt-outs preserved across upgrades, including the user-authorized default flip ahead of [graduation 04](../../../plans/selected-feature-graduation/task-04-dynamic-routing-default-on.md)'s open gates. When disabled, fixed-profile dispatch follows the pre-feature behavior.

The existing dynamic engine owns resource circuits. Fixed-profile admission reads
the same registry before launch or prompt delivery and reports a suspension
without selecting a different profile. Failure attribution uses the current
execution and route generation. Account holds require owner release; expired
timed and restored half-open observations do not become permanent fixed-profile
blocks. Recording an unrouted classified failure does not authorize a successor.

The lifecycle resolver captures the same profile snapshot used for the execution
environment. Its existing resource key is retained with the execution/profile
pair and propagated by trusted runtime events. Failures and clean completions
use that captured resource, not later profile settings. An unknown retained key
cannot charge or reset today's credential; account holds keep their owner-release
contract. Explicit profile secret references supply their binding scope even
when the controller-only billing projection is absent from the store read.

A harness whose model selector names its inference provider declares that
through an optional agent capability. For such a harness the credential binding
descriptor carries the normalized provider of the profile's configured model, so
profiles sharing a harness and secret references but selecting different
providers receive different resource keys. Fixed admission, dynamic candidate
selection, and the captured execution key derive it from the same descriptor.
The field is omitted when empty, so harnesses without the capability, and
models without a provider segment, keep their existing keys. Retained
executions keep the key they captured at launch. OMP and OpenCode declare this
capability.

A literal profile environment value that can select another credential cannot
enter the fingerprint. Such a profile uses its own profile-scoped key. This set
includes `XDG_DATA_HOME` and `OPENCODE_DB`, which relocate the OpenCode
credential store. Two profiles that set the same literal path therefore do not
share health. This is the conservative result: a limit can be rediscovered once
per profile, but it cannot suspend an unrelated account.

A pre-provider circuit refusal preserves queued prompt identity and recorded
history. Unattempted sessions wait rather than fail. The existing admission sweep
selects only sessions with wait markers through the shared database dialect.
Unknown circuit verdicts release the wait. A revision guard clears the observed
marker and suspension message before queue admission. Ordinary queue auto-run
and session-incarnation guards still apply. Automation continuations retain their existing run, prompt,
and retry tuple and resume through the existing dispatcher after suspension
expires or is released. No new provider attempt, run, worker, or retry budget is created.
Office consumes a structural suspension signal: timed waits requeue at the
deadline without increasing retries, and holds park for operator action.
Routed circuit deferrals do not consume the provider-attempt limit.

The shared registry always applies the default policy in
[dynamic circuit backoff](dynamic-circuit-backoff.md). The dynamic-agent gate
controls execution and fixed-profile circuit mutations; it does not erase stored
health. The `failure_count` column belongs to `dynamic_resource_circuits`; no
new ledger or destructive migration is needed. Snapshot
copies are collected under the registry mutex, sorted by resource key, and carry
the known observation time. An unknown old timestamp remains absent. Existing
pending durable-write handling and hold rollback remain in place.

## Provider wait projection

`surfaceFixedProfileSuspension` records a wait in the session metadata key
`fixed_profile_resource_wait`. The record keeps `incarnation_id` and `since` and
adds `scope`, `code`, and optional `provider_name` and UTC `reset_at`. It does
not write `error_message`: the web client treats a waiting session with an error
as a session that needs recovery, which would lock the composer.

The writer uses `UpdateTaskSessionIfCurrentSnapshot`, so state and metadata
change together. It clears only the legacy `resource suspended: scope=` text. It
preserves another error, a terminal state, and any newer revision. It writes and
publishes nothing when the record already has the same incarnation, scope, code,
provider, and reset. The existing sweep uses this writer to normalize legacy
sessions while their circuit is open, so repeated ticks cause no events.

Clearing stores an explicit JSON `null` instead of deleting the key. Session
metadata events and snapshots are merged additively by the web client, so an
absent key would leave the old notice in place. The stored `null` reaches
events, snapshots, and reconnecting clients through the existing projections.
Every clear path uses this form, and `ListFixedProfileWaitSessions` treats it as
no wait on SQLite and PostgreSQL.

`provider_name` is the registered display name of the profile's agent. The web
client uses the existing localized fallback when it is absent. Copy maps
`quota_limited`, `rate_limited`, and one general unavailable state for all other
codes. An invalid record renders nothing. A past `reset_at` shows the checking
state until the sweep clears the wait. The backend alone decides admission.

`ProviderWaitNotice` is mounted in `ComposerStatusNotices`, above the queue. It
is hidden while `useSessionComposerRecovery` reports an active recovery owner.
It registers as required composer activity, so the disclosure cannot collapse
it.

## Messages during a wait

A `FixedProfileSuspendedError` from either the prompt path or the created-session
path queues the accepted message through one helper. The queue entry carries the
durable transcript message ID, plan mode, attachments, and entity references,
and marks the message and turn start as already processed. Neither path creates
an error message. A session that has not started moves to `WAITING_FOR_INPUT`
under the existing suspension behavior; its first queue delivery must start the
agent with the initial prompt.

The queue treats a wait as blocked automatic delivery and disables **Send now**.
If a stale client sends that request, the backend refuses it and restores the
entry.

## Manual attempt

`session.route_action` with `retry` accepts a fixed-profile session. The service
selects this branch before it requires the dynamic route handler, and only while
the profile resolver is enabled. With the feature off, the existing
dynamic-profile-required rejection remains. Other route actions still require a
dynamic profile. The branch uses the existing operation lock and requires
`authorizeSessionPrompt` because it can start a turn. It refuses a running or
starting session and a claimed attempt. It does not use the open-turn check: a
message sent during a wait keeps its turn open until delivery.

The client sends generation zero, including when the session omits
`route_generation`. The fixed branch ignores generation. It returns
`RouteActionResult` with generation zero and state `ready`; the notice closes
from the session event, not from this result.

| Condition | WebSocket result |
| --- | --- |
| Attempt granted, already granted, or wait already ended | success, `ready` |
| Prompt permission denied | `FORBIDDEN` |
| Session not found | `NOT_FOUND` |
| Working session or claimed attempt | `CONFLICT` |
| Owner-release hold, or feature off | `VALIDATION_ERROR` |
| Other failure | `INTERNAL_ERROR` |

`RecoverSessionOptions` carries an explicit manual-attempt flag. Only
`wsRecoverSession` sets it, for `resume`, `fresh_start`, and
`continue_from_history`. The launch origin is not used because an empty origin
has different meanings in ceiling admission and launch. The grant is made after
the recovery and Office checks and removed if the launch fails.

### Circuit observation

`CircuitRegistry` gives each opening an in-memory integer observation number.
`Open`, `OpenPreservingDeadline`, `OpenFailure`, `Hold`, and `Restore` assign a new
number. A failed probe that applies a new backoff also assigns one.
Failure-count resets and probe leases do not. `ActiveSuspension` returns it, and
`Suspension` exposes it with the blocking `ResourceKey`. A timestamp is not used
for identity: legacy rows can have none, and two changes can share one value.
The number needs no persistence because grants do not survive a restart.

### Grant lifecycle

The orchestrator holds at most one grant for each session, bound to the session
incarnation, resource key, and observation number.

| State | Transition |
| --- | --- |
| Available | A queue drain, or a launch without a prompt, checks it without using it. |
| Claimed | Prompt admission, a queued passthrough write, or a launch with an initial prompt claims it atomically. Another prompt is refused. |
| Bound | The claim is attached to the turn ID when that turn is created. |
| Returned | A failure before the provider receives the prompt makes the claim available again. |
| Ended | Settlement of the bound turn removes it for every outcome. |

A new circuit observation makes every older grant invalid. Session deletion and
replacement of its incarnation remove the grant.

Granting clears the session's wait record and requests one ordinary queue drain.
The cleared record is kept under `fixed_profile_attempt_wait`. When the sweep
finds it without a live grant, as after a restart, it records the wait again if
the resource is still blocked, or if the session never launched.
Queue reservation remains the protection against duplicate delivery. With
auto-run off, the drain sends nothing.

After checked settlement, each clean-completion path compares the settled turn
ID with the bound grant. On a match, it closes the timed circuit only if the
observation number is unchanged, saves it through the existing pending-write
path, and signals the existing sweep. The sweep releases other sessions through
normal queue admission. Cancellation and unrelated failures only end the grant;
the next admission check records the wait again, and settlement requests that
check even with an empty queue. A clean turn without a grant does not close a
circuit, because it may have started before the limit. A live dynamic probe
keeps its own settlement.

Closing after proof, not on click, prevents every waiting session from sending
its queued message to a provider that is still limited.

## Read API

`GET /api/v1/routing/circuits` follows the existing agent-settings read boundary.
Its narrow controller reader exposes only snapshots. The backend adapter maps
resource scope and UTC times; it has no routing, release, probe, or dispatch
method. A configured inert engine returns an empty list. A missing reader returns
503, and a read failure returns an error rather than an empty success.

## Control read lifetime

The current integrated-control providers dashboard mounts one installation-wide
circuit section when an authorized workspace snapshot exists. It uses that
snapshot object as its read owner. The request is cancelled on replacement or
unmount; an old owner's result is never displayed for a new owner. The existing
control foreground/manual refresh creates the next read, with no new timer.

The wire validator rejects malformed states, counts, and times. Expired open
rows display as available and do not count as blocking or show a past retry time.
This presentation never changes the stored circuit state. Rendering keeps
the original circuit-state ordering, localization, narrow resource identifiers,
and distinct loading/denied/unsupported/error/empty states. Transient failures
retain only the same authorized owner's dated snapshot and mark it stale;
denied, unsupported, and changed-owner reads never reuse those values.
The port uses the existing dashboard
layout rather than importing the older aggregate/control helper implementation.
P6/K18 provider-budget policy values are not inferred from these circuit rows.
