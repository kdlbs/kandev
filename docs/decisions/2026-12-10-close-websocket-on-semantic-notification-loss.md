# ADR-2026-12-10-close-websocket-on-semantic-notification-loss: Close the WebSocket on Semantic Notification Loss

**Status:** proposed
**Date:** 2026-12-10
**Area:** backend, protocol

## Context

The gateway has three outbound lanes per client: correlated control frames,
replaceable `session.message.updated` frames, and semantic notifications such as
task and session state changes, message creation and deletion, turn completion,
and Git events. [ADR-2026-08-02](2026-08-02-isolate-replaceable-session-stream-traffic.md)
bounds each lane. It accepts replaceable eviction because the database is
authoritative and reconnect, snapshot, and turn-settle reconciliation repair it.

That ADR did not define semantic-lane overflow. Today
`enqueueSemanticLocked` and `enqueueSemanticBarrierLocked` increment
`droppedSemantic`, log a warning, and keep the connection open. The browser
cannot detect the gap: frames carry no gap-detectable sequence, and the
connection stays "connected". Reconnect recovery never runs, so task rows, the
top bar, session state, and Changes can stay stale indefinitely
([#5811](https://github.com/kdlbs/kandev/issues/5811)). Control-lane overflow
already closes the connection for the same reason.

## Decision

A dropped semantic notification ends the client's connection. The gateway
marks the client closed through the existing `closeSendLocked` path and logs
the action, session, and drop count without payload content. The browser's
existing reconnect then resubscribes, receives session snapshots, and runs its
reconnect reloads.

Replaceable eviction and rejection keep their ADR-2026-08-02 behavior and do
not close the connection.

## Consequences

Silent semantic loss becomes a visible, self-repairing disconnect. No wire
format, client handler, or new message type is added. A client that cannot keep
up with 256 queued semantic frames reconnects and starts with an empty queue
instead of drifting. Under sustained overload, the client reconnects about once
per second with its existing backoff. The reconnecting indicator can flash
briefly, which is preferable to stale state.

## Alternatives considered

- **Send a "resync required" frame.** Rejected because it needs a new protocol
  action and a client-wide resync handler that duplicates reconnect recovery.
  Under overflow, the frame itself also needs a guaranteed slot.
- **Per-connection sequence numbers with client gap detection.** Rejected for
  now. It adds the same client resync path plus sequencing across all
  producers, for no recovery benefit over a disconnect.
- **Periodic client polling of all surfaces.** Rejected as the primary
  mechanism. It costs bandwidth on every client, races newer live state, and
  hides delivery bugs.
- **Enlarge the semantic queue.** Rejected for the reasons in ADR-2026-08-02.

## References

- [Bounded task status delivery requirements](../specs/platform/requirements/bounded-task-status-delivery.md), `AC-PLATFORM-BOUNDED-TASK-STATUS-DELIVERY-001.17`
- [Commit history HEAD reconciliation plan](../plans/commit-history-head-reconciliation/plan.md)
