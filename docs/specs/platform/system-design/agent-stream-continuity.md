---
status: draft
system: platform
requirements:
  - REQ-PLATFORM-AGENT-STREAM-CONTINUITY-001
  - REQ-PLATFORM-AGENT-STREAM-CONTINUITY-002
---

# Agent stream continuity system design

## Purpose and boundaries

This design keeps the durable updates stream attached while its agent runs, and keeps
the time and turn of output that arrives late. It extends
[stream re-attachment](durable-restart-reconciliation.md#still-running-agent-after-a-stream-drop).
[Stream processing](durable-agent-stream-processing.md) still owns replay, projection
and acknowledgment.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-PLATFORM-AGENT-STREAM-CONTINUITY-001` | [Late replies](#late-replies), [Recovery after a drop](#recovery-after-a-drop), [Stream check](#stream-check) |
| `REQ-PLATFORM-AGENT-STREAM-CONTINUITY-002` | [Event time](#event-time), [Catch-up before a user message](#catch-up-before-a-user-message) |

## Late replies

`readUpdatesStream` in the agentctl client receives request replies and agent events on
one socket. `sendStreamRequest` removes its pending entry when the caller's context ends,
so a later reply has no owner.

The reader classifies frames before event decoding:

| Frame | Action |
| --- | --- |
| `response`, or `error` with an `id`, with a pending request | Resolve the request |
| `response`, or `error` with an `id`, without a pending request | Discard; log the action and request ID at debug level |
| `error` without an `id` | Decode as an agent event |

An agent error event also has type `error`. It has no top-level `id`, while
`ws.NewError` replies carry the request ID. The `id` is therefore the discriminator.

`durableAgentEventIdentity` still rejects an event without an identity. Its error names
the event type, so that a new source can be found in the log.

## Recovery after a drop

`handleUpdatesStreamDrop` keeps its current order: expired replay, overload, then
reconciliation of an active submission. The remaining drops use one classification:

| Cause | Action |
| --- | --- |
| Transport error | Existing bounded re-attach |
| Event processing failure | The same re-attach, subject to the failure limit |
| Retired runtime lease or superseded startup | Report; no re-attach |
| Legacy delivery | Report; no re-attach |

**Failure limit.** The execution records the projected cursor and a count for consecutive
processing failures. A failure at a new cursor sets the count to one. The third failure at
the same cursor blocks automatic recovery for that startup generation. Cursor progress or a
new startup generation clears the record. The state is in memory; after a backend restart
the same event is retried and limited again.

A blocked idle execution takes the existing failed-execution path in
`handleStreamDisconnectWithAttempt`, which publishes the session recovery error. The check
for an already settled prompt must not hide this case. A blocked execution with an active
submission uses the existing uncertain-delivery path.

When transport retries are exhausted in an idle session, no error is shown. The stream
check continues recovery.

## Stream check

One manager-owned loop runs every 30 seconds, in the pattern of
`dispatchedPromptStallLoop`. It lists executions from the execution store and calls the
same re-attach function for each eligible execution. Eligible means all of:

- Durable delivery, an initialized session, and not passthrough.
- Status ready or running, the current runtime epoch, and an available client.
- No live stream, pending dial, scheduled re-attach, workspace rebind or stop.
- Not blocked by the failure limit.

A per-execution flag admits one re-attach worker, whether the drop handler or the check
starts it. The worker confirms that agentctl reports a running agent, and dials with the
existing exclusive option and captured startup generation. The loop only reads memory for
attached sessions, so it adds no request for them. It ends with the manager.

Executors that own their own reconnection, such as SSH and remote Docker with pending
stream loss, keep that ownership. The check skips an execution while its owner is
restoring transport.

## Event time

The journal stores `CreatedAt` for each event, but the stream drops it.

1. `writeAgentStreamReplayEvent` sets `delivery_age_ms` to the agentctl time of the write
   minus `CreatedAt`. All durable stream events pass through this function.
2. The backend stream processor computes the event time when it receives the frame: receipt
   time minus age. An age below two seconds, or no age, gives the receipt time. Using an age
   instead of a timestamp makes the result independent of the remote clock.
3. The processor raises each time to at least one microsecond after the previous event on
   that connection. Order in the transcript therefore matches sequence order.
4. HTTP recovery replay has `CreatedAt` on the remote clock. The response also reports the
   agentctl time, so the client moves each event to the backend clock by its age. An older
   agentctl reports no time, and `CreatedAt` is used, limited to the current time.

The age is transport data. `durableAgentEvent` clears it before it encodes the payload,
because the payload hash must stay equal across replays. The computed time travels in memory
on `models.AgentDeliveryEvent` and the stream event payload. No schema change is needed: an
event that was received but not projected is sent again after a restart.

Consumers of the event time:

| Record | Writer |
| --- | --- |
| Text, reasoning and rich output rows | `insertCanonicalAgentMessageTx` |
| Foreground shell rows | `insertCanonicalShellStartTx` |
| Other tool rows | Orchestrator message creation for stream events |
| Turn start | `canonicalDeliveryTurnWithCreationTx`; `createTurn` through `TurnDeliveryOrigin` |
| Turn completion | Turn completion for a stream terminal, not before the turn start |

`created_at`, `started_at` and `completed_at` use the event time. `updated_at` keeps the
current time, because clients and retention use it to detect changes.

The client already orders messages by `created_at` and turns by `started_at`. It needs no
layout change.

## Catch-up before a user message

When the stream recovers in an idle session, replay uses the normal path. The first
content opens an agent-started turn and its terminal closes it. The stream processor is
sequential, and the memory event bus calls subscribers in order, so a second wake cannot
join the first turn.

The incident differed because the user message opened its turn before the stream returned.
Replayed content without a turn ID then joined that open turn.

`wsAddMessage` therefore calls an orchestrator catch-up after authorization and before it
reads session state or runs turn-start hooks. The catch-up:

1. Returns at once when delivery is legacy, no execution exists, or the stream is attached
   and needs no replay. A stream that recovery re-attached needs one until a catch-up has seen
   its journal processed.
2. Joins a running re-attach, or starts one.
3. Reads the journal high-water mark once, then waits until processing passes it. Processing
   includes lifecycle callbacks, so agent-started turns are closed.
4. Stops after five seconds in total, and on a blocked execution.

Failure or timeout never rejects the message. Existing prompt recovery then applies, and
late output keeps its own time but can join the new turn. Cancellation of one waiting
request does not cancel the re-attach worker or other waiters. The message ID admission
lock already prevents a second delivery when the client retries during the wait.

Queued and workflow prompts are not changed. They start from a session-ready event, which
needs an attached stream.

## Failure and compatibility

- A new backend with an older agentctl receives no age and uses the receipt time.
- An older backend ignores the unknown age field.
- A wrong age cannot create a future time. A negative age counts as zero.

## Observability

Recovery logs the cause, execution, projected cursor, attempt and starter (`drop`, `check`
or `message`). A successful recovery logs the number of replayed events and the oldest age.
A blocked execution logs a warning with the event sequence. Logs contain no event content.

## Related decisions

- [Stream re-attachment plan](../../../plans/agent-stream-reattach/plan.md)
