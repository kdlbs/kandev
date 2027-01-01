---
status: draft
system: tasks
requirements:
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-001
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-002
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-004
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-005
---

# Agent Subscription Modes and Delivery Lifecycle

## Purpose and boundaries

This companion to [agent subscriptions](agent-subscriptions.md) owns mode
selection, admission graph validation and retry state. The task repository
continues to own durable subscription state; the orchestrator owns evaluation
and recovery. MCP and panel contracts expose those facts without introducing
another transport or a general scheduler. Targets remain session/task only in
PR 6188. Future provider and plugin sources inherit modes and delivery policy.

[ADR](../../../decisions/2026-12-26-agent-subscription-wait-modes.md) records
the approved trade-offs. [Implementation plan](../../../plans/agent-subscription-reliability/plan.md)
sequences the changes; draft status does not claim the code implements them.

## Requirement mapping

- REQ-TASKS-AGENT-SUBSCRIPTIONS-001: mode persistence and atomic admission.
- REQ-TASKS-AGENT-SUBSCRIPTIONS-002: settlement and activity-cycle evaluation.
- REQ-TASKS-AGENT-SUBSCRIPTIONS-004: delivery recovery and notification semantics.
- REQ-TASKS-AGENT-SUBSCRIPTIONS-005: visible mode and retry state.

## Mode persistence and settlement

Add `mode` to `models.AgentSubscription`, store reads/writes, REST read models,
MCP arguments/results and web types. Values are `observe` and `wait`; validate
at every write boundary. Use the existing base-schema/migration conventions
on SQLite and PostgreSQL. Backfill existing rows to `wait`, preserving their
previous settlement meaning, including terminal notices. New admissions set
`observe` explicitly unless requested otherwise. Do not rely on a database
default to decide whether an upsert changed mode.

An omitted mode on an existing active row preserves that row's mode. An
explicit change replaces it atomically with the event set under revision
control; invalid changes leave both unchanged. Retain the same subscription
ID and occurrence state for retained events. No identity index change is
needed. Re-subscribing after an ended row creates a new row under new defaults.

Only active wait rows and undelivered terminal notices belonging to wait rows
count in `HasAgentSubscriptionSettlementBlocker`. Observations do not block
by their existence. Actual queued/reserved messages, pending input, parked
background work and running turns still block under existing rules. A wait
remains active after its first wake until explicitly removed or ended; this
is not a one-shot wait API. Mode changes publish the normal revisioned event
and reevaluate the subscriber session and its task in the current activity
cycle. A change to observe can clear the last blocker and produce one settled
occurrence; it must not replay an already emitted cycle.

## Atomic admission

Replace the direct reciprocal-settled check inside the existing admission
transaction. Keep the workspace-scoped PostgreSQL advisory lock and SQLite
write serialization; the cap of 20 and upsert use the same transaction.
Read the candidate's existing row before resolving an omitted mode.

Build a workspace-local directed graph with session and task vertices:

- Every active wait on a session contributes subscriber-session -> target-session.
- Every active wait on a task contributes subscriber-session -> target-task.
- A task vertex points to its member sessions, because task settlement depends
  on their state. Include ended members conservatively so resumption cannot
  introduce an unchecked edge.
- Observe rows contribute no edges. Edge inclusion does not depend on the
  event set: blocking cycles are rejected conservatively even for failure or
  needs-input waits that might fire without settlement.

Observation-only cycles are intentionally allowed. A wake can start another
activity cycle and cause a later settled wake around that cycle, so these
cycles can produce recurring notifications. This is an accepted consequence
of observe semantics, not an exactly-once event stream; consumers must treat
wakes as coalesced hints and reread authoritative target state.

Exclude the candidate's old subscription edge, then reject if its proposed
wait edge makes its target reach its subscriber. Use iterative traversal with
a visited set, not recursive depth limits. A wait on the caller's own task is
a cycle through membership. Ordinary same-task session waits remain valid if
no return path exists. Existing cycles from older versions are not silently
removed: allow observation downgrade and removal, reject a new edge that
closes a path back to its own subscriber. Historical unrelated cycles do not
block unrelated work. Existing self-session and workspace checks still apply
in both modes.

Validate authoritative membership and workspace in the transaction. New
session IDs have no outgoing subscriptions; resumption changes no membership
edge. Task transfer ends affected rows atomically. If a membership mutation
can reparent an existing session without ending its waits, it must participate
in the admission lock and cycle validation before this contract can ship.
Concurrent admission tests must exercise the production transaction boundary,
not only the graph helper. No partially updated mode/events may escape.

Return the existing `would_never_settle` error with a bounded explanation,
without leaking foreign-workspace identifiers. Do not maintain a second graph
store or an in-memory authority; the graph is a transaction-local projection.

## Delivery recovery

Use one cancellable recovery loop per orchestrator service generation, modeled
on the existing service-owned lifecycle recovery workers. Start after startup
queue reconciliation; Stop and failed Start cancel and join it. Repeated Start
must not create another loop. Do not allocate a sleeping goroutine per row.

Retain per-occurrence retry metadata in the existing occurrences JSON:
`retry_attempt`, `next_retry_at`, `last_retry_code`, and `first_retry_at`.
Codes are a small allowlist, not exception messages. Old JSON decodes with no
scheduled retry. Conditional updates must match subscription revision,
occurrence ID and queue entry ID where present. Superseding an occurrence
starts fresh metadata; a stale callback cannot reschedule the replacement.

On transient persistence, queue admission or pre-dispatch guard failure,
retain durable work, release a held reservation and schedule backoff of
5, 10, 20, 40, then 60 seconds, capped at 60 seconds. Keep retrying while the
subscription and occurrence remain eligible; do not expire valid intent.
Successful dispatch admission clears the retry state. Existing queue recovery
owns transport acknowledgement ambiguity: this loop must not blindly resend
a transport operation already accepted by the queue consumer.

The loop scans durable pending subscription occurrences and queued entries
whose metadata identifies subscription delivery, using bounded pages of 100
and a progressing cursor. Check due time before retrying. A maximum 60-second
reconciliation interval rediscovers work even when a database failure
prevented writing retry metadata; after storage recovers, no new event or
restart is necessary. A scan failure backs off instead of spinning. Include
queued entries whose pending marker was already cleared before dispatch;
retain their occurrence identity and apply existing queue recovery semantics.
Do not rely solely on rows still marked `pending`.

Every attempt uses the existing recipient resolver and dispatch guard in both
structured and passthrough consumers. Recheck subscriber task/workspace,
subscription ending reason, occurrence supersession and reserved entry identity
immediately before dispatch admission. Terminal-target notices retain the
existing exception; unsubscribe, user removal, archive/delete of subscriber
and transfer discard work. A timer does not confer ownership or bypass a fence.
Removal cancels retry eligibility durably; a racing callback fails its predicate.

No eligible recipient remains `pending`, separate from transient delivery
failure. Session lifecycle events trigger immediate reevaluation; periodic
reconciliation is a recovery backstop. Retry scans use persisted identities
and existing execution ownership fences, not a second distributed lease.

## Notification semantics

Wakes are coalesced hints to reread authoritative target state. The newest
undelivered occurrence replaces an older occurrence of the same subscription
and event kind. Pending and reserved entries must both obey supersession.
A retained occurrence is delivered at least once; accepted transport ambiguity
can repeat the same occurrence ID. This is not a transition ledger.

Keep the existing `last_key` and bounded `seen_keys` (128 most recent input or
failure keys). Keys still retained suppress duplication. Evicted conditions
that remain true can replay; a restart reconstructs only conditions available
from persisted current state. Do not add a per-event history table or promise
reconstruction of every transition while offline. Tool guidance and wake text
explicitly say to reread state; preserve their existing size budgets.

## Panel and API

Read projections expose the effective mode and safe retry fields (attempt,
next due time, first failure time, allowlisted status). Do not expose raw
errors, SQL, tokens or exception traces. Publish existing revisioned change
events when retry state changes; out-of-order snapshots cannot erase new state.

Watching and Watched by rows show localized Observing or Waiting badges.
Keep the bell as the count of all active subscriptions. A delivery failure
shows Retrying delivery and the next retry time; after five failures or five
minutes since the first failure, show Delivery delayed. A no-recipient state
still says Pending. Recovery clears the failure label, and Remove remains
usable throughout. History can retain the final mode without an active timer.
These are read-only badges; the panel gains no mode-editing or create controls.

Reuse existing row primitives. Desktop keeps the docked panel; phones keep the
full-height task view with wrapping secondary text, 44-pixel controls and no
horizontal scroll at 375 pixels. All supported locales get the same keys.
Reuse existing empty/load/error/retry states rather than adding another dialog.

## Validation and operational boundaries

Highest risks are concurrent cycles, retries that outlive cancellation, and
migration silently changing settlement. Use injected clocks and repository
failure hooks; assertions observe queue delivery and independent persisted
readback. Test real SQLite and hosted PostgreSQL transactions, fresh-service
restart on the same store, stop/start generation ownership, both transports,
terminal exceptions and more than one retry page. No local database container
is required by this plan; hosted evidence must match the eventual candidate.

Keep existing bounded metrics and structured logging. Retry failures log IDs
and allowlisted codes without payloads; do not add IDs as metric labels. Public
agent-communication documentation must describe default observe, explicit wait,
coalescing, replay bounds and automatic retry. Prior successful tests of the
old settlement contract are historical evidence, not proof of these changes.
