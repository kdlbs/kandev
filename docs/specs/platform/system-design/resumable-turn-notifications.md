---
status: current
system: platform
requirements:
  - REQ-PLATFORM-NOTIFICATIONS-001
---

# Resumable turn failure notifications

Platform owns subscription and delivery policy. The orchestrator owns the
decision that recovery has stopped. Follow the [semantic event decision](../../../decisions/2026-07-24-semantic-notification-events.md)
and [notification requirements](../requirements/notifications.md).

## Settlement boundary (.2, .19, .20)

Introduce an internal `task_session.turn_failed` occurrence with task, session
and turn IDs only. Neither generic waiting nor error-marked completion proves
that recovery has stopped. Keep `shouldNotifyTurnCompleted` unchanged.

- In `handleRecoverableFailureLockedState`, capture the failed turn before
  completion clears it. Require successful turn and outcome settlement and a
  state of `WAITING_FOR_INPUT`; the state may already have been written by
  dynamic recovery before turn settlement. After cleanup, re-read the session
  so a successful automatic start suppresses the alert. Leave terminal Office
  failures to `failedSessionOccurrence`.
- In `settleContinuationFailureLocked`, notify after successful manual
  continuation settlement. Keep cancellation and terminal `FAILED` outcomes
  silent.
- For a retained runtime, use the successful return of
  `settleRetainedTurnFailure` after checked completion and state change.
  Publish after releasing the session guard even if the follow-up failed
  delivery workflow receipt needs reconciliation; the turn is already durably
  waiting for input at this point.
- A retained retry may already be waiting. In `finishRetainedRetryWithoutDispatch`
  require persisted error attention and successful removal of the owned retry
  entry. Refusal, exhaustion and retry window expiry qualify here.

A dynamic profile can queue a mid-turn provider switch while ordinary
failure settlement proceeds. Pass the worker's buffered result through
`dynamicFailureRouteResult`. After cleanup releases the execution slot,
wait for the result outside the session guard. Skip the alert when a successor
takes over or `FailedRouteRetryPending` confirms a durable retry. Callers
without a notification can ignore the result without blocking the worker.
A workflow-context veto keeps notification independent of workflow dispatch.
Carry the failed turn ID in the existing durable retry policy. When a scheduled
retry is declined or leaves the route waiting without a successor, publish that
turn's failure. Startup reconciliation may replay the same occurrence; provider
delivery is idempotent by turn ID.

Exclude cancellation, stale attempts and handoffs to automatic recovery.
Capture the occurrence under the existing ownership checks and publish after
releasing settlement and retry locks. In-process subscribers can synchronously
call providers. A publish error logs scoped IDs and leaves recovery intact.

## Delivery and replay (.19, .20)

Extend `subscribeSessionAttentionNotifications` with typed and map decoding.
Reject missing task or session scope. Use `<session>:turn_failed:<turn>` as
the occurrence ID. If no turn ID exists, use the original bus event ID as the
suffix, skipping events with neither identity. This fallback deduplicates
redelivery of the same envelope only.

Route through `handleSemanticOccurrence` under `session.failed` with a
turn-specific discriminator for default copy. Identify a failed turn and the
option to resume without disclosing error details. Preserve terminal copy,
workspace ownership, subscriptions, formatter policy and the existing delivery
claim and release on send failure. No schema, new subscription or outbox.

Local delivery carries `occurrence_id`. In `nativeNotificationEventID` use
the scoped turn occurrence for resumable failures, preserving the session key
for terminal failures shared with lifecycle alerts. Give Web Push a
turn-specific tag and transport topic for resumable failures while preserving
session-level coalescing for terminal failures. Preserve focus suppression.
Verify replay and distinct turns at provider, Web Push and native boundaries.
