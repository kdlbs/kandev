# ADR-2026-12-26-agent-subscription-wait-modes: Separate Observation from Blocking Waits

**Status:** accepted
**Date:** 2026-12-26
**Area:** backend, frontend, MCP, workflow

## Context

Review of PR 6188 found that every subscription held its owner unsettled,
although notification interest does not necessarily mean unfinished work.
Direct reciprocal checks missed longer and task-aggregate dependency cycles.
Transient dispatch guard failures retained queued work but could require an
unrelated event or restart before another attempt. The durable pending slot
already coalesces events, so an every-transition guarantee would be misleading.
The user approved these four corrections on 2026-12-26.

## Decision

New subscriptions default to observation; agents explicitly choose wait when
the subscription must block settlement. Existing rows migrate as wait and
omitted mode preserves an existing row. Blocking wait admission rejects cycles
of any length under the existing workspace transaction lock, including task
membership edges. Observation does not create graph edges.

A service-owned recovery loop retries transient delivery failures with bounded
backoff, preserving existing dispatch and cancellation fences. Notifications
remain coalesced hints with bounded deduplication; recipients reread current
state. There is no every-event ledger or exactly-once promise.

The [lifecycle design](../specs/tasks/system-design/agent-subscription-lifecycle.md)
is the technical contract. This amends the settlement and recovery portions
of [the original decision](2026-12-24-session-owned-agent-subscriptions.md),
retaining session ownership, transport reuse and future target boundaries.

## Consequences

Observation can coexist with a settled session. Explicit waits can still remain
open indefinitely until removed, so the panel must distinguish the two modes.
Conservative cycle rejection also rejects failure-only blocking cycles that
could theoretically wake; predictable dependency behavior is preferred.
A bounded recovery worker adds lifecycle and restart obligations but needs no
new queue or scheduler service. Coalescing bounds storage and delivery volume,
while consumers cannot treat wakes as a complete audit trail.

## Alternatives Considered

- Keep every watch blocking: unrelated notification interest delays completion.
- Detect only pairs or only settled-event cycles: misses longer dependencies
  and makes admission depend on event-specific guesses about future progress.
- Retry only on lifecycle events: valid durable work can remain stranded.
- Persist every transition indefinitely: adds a ledger and retention contract
  beyond the approved state-notification use case.
