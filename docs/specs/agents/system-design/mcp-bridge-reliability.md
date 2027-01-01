---
status: current
system: agents
requirements:
  - REQ-AGENTS-MCP-BRIDGE-RELIABILITY-001
  - REQ-AGENTS-MCP-BRIDGE-RELIABILITY-002
created: 2026-09-04
owners:
  - Kandev
---

# MCP Bridge Reliability System Design

## Purpose and boundaries

This design makes the internal MCP bridge fail with a correlated error when
delivery is not possible. It also removes a startup race for recovered agent
streams.

The bridge does not set a common deadline for backend operations. Some tools
wait for a person, and agent launch can use a 15-minute budget. Each business
operation keeps its own context and deadline.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-AGENTS-MCP-BRIDGE-RELIABILITY-001` | [Current dispatcher binding](#current-dispatcher-binding), [Request ownership](#request-ownership), [Failure behavior](#failure-behavior), [Observability](#observability), [Catalog refresh on reconnect](#catalog-refresh-on-reconnect) |
| `REQ-AGENTS-MCP-BRIDGE-RELIABILITY-002` | [Empty response classification](#empty-response-classification), [Failure behavior](#failure-behavior), [Observability](#observability), [Testing strategy](#testing-strategy) |

## Startup dependency ordering

The dynamic dispatcher proxy prevents a stream from retaining an obsolete nil
handler, but does not make a request arriving before registration succeed.
AC-AGENTS-MCP-BRIDGE-RELIABILITY-001.8 requires backend composition to finish
the MCP dependency graph before activating consumers.

`backendapp` separates construction and route/dispatcher wiring from runtime
activation. Construct the gateway, Office dependencies, system/storage services,
and router without starting launch-capable workers. Complete
`registerMCPAndDebugRoutes`, its scope/principal setters, and all dependent
handlers before calling `lifecycle.Manager.Start`, `orchestrator.Service.Start`,
or starting automation and global run scheduling. The orchestrator event watcher
must still subscribe before lifecycle recovery publishes retained outcomes.
Plugin task-launch callbacks are exposed only after the same wiring barrier.

The existing bootstrap listener continues serving health and unsuccessful
readiness while this composition runs. Building the application router does not
publish it. Required-store admission remains before `sessions.recovery`, and
schema-version recording and router publication remain behind successful
recovery and final persistence checks. See Platform's
[startup lifecycle](../../platform/system-design/startup-lifecycle.md).

Use the same dispatcher for recovered streams, new task streams, and external
tool routes; do not create a partial early tool registry or a blocking proxy
that can deadlock synchronous startup. Keep unavailable-handler error handling
for genuinely unwired callers. Cancellation or construction failure starts no
dependent launch worker and drains only resources already constructed.

## Components and responsibilities

- `internal/mcp/server.ChannelBackendClient` owns agentctl request state and
  correlation.
- `internal/agentctl/server/api.Server` owns the agentctl side of each backend
  stream.
- `internal/agent/runtime/agentctl.Client` reads backend requests and writes
  their responses.
- `internal/agent/runtime/lifecycle.StreamManager` supplies the dispatcher and
  server-derived execution scope for each backend stream.

## Current dispatcher binding

`StreamManager` stores the dispatcher and its scope functions behind one
read-write mutex. Manager setter methods update that state through a
`StreamManager` method.

`mcpHandlerFor` returns a stable execution-bound proxy. The proxy reads the
current dispatcher and scope functions for each request. Thus a stream that
starts before route registration can use the dispatcher after registration.

If no dispatcher exists when a request arrives, the proxy returns a typed
unavailable error. `dispatchMCPRequest` converts that error to a correlated
WebSocket error response.

`readUpdatesStream` also handles a direct `nil` handler defensively. It writes
a correlated error response instead of skipping the request. This path covers
callers that do not use `StreamManager`.

If a dispatcher returns both a `nil` response and a `nil` error for a request,
`dispatchMCPRequest` writes a correlated internal error. WebSocket
notifications remain separate from request messages and do not require a
response.

## Request ownership

`ChannelBackendClient.requestCh` becomes unbuffered. A send succeeds only when
an active stream writer accepts the request. The existing five-second send
limit therefore detects the absence of a consumer.

Each pending request stores a result channel and an optional backend-stream
identifier. The stream writer binds the request to its identifier after a
successful WebSocket write. The stream handler waits for the writer goroutine
before it starts disconnect cleanup. Therefore, binding happens before cleanup
can inspect the pending requests.

If the write fails, the writer completes that request with a delivery error.
When the stream ends, the API server completes only requests bound to that
stream. Unbound requests remain pending so a replacement writer can bind and
send them. Requests bound to another live stream remain unaffected. A
replacement stream can overlap with an old stream without losing its requests.

Session reset still completes all pending requests with the existing reset
error. Client close still rejects new requests and releases all current waits.

## Catalog refresh on reconnect

An agent runtime reconnects streams after a backend restart or a socket cut.
After the replacement updates stream is attached, the lifecycle calls the
agentctl client to refresh the MCP catalog
(`POST /api/v1/mcp/refresh-catalog`). This includes full recovery, retained
remote recovery, and idle durable socket reattachment. Agentctl emits
`tools/list_changed` from the existing Core and selected package registries.
It does not replace those registries during refresh. If a client requests its
catalog before the backend writer is ready, the MCP bridge keeps the request
waiting for writer readiness.

`StreamUpdatesFrom` reports a failed stream write as a closed agent stream
connection so the disconnecting socket is identifiable in logs instead of
looking like an application error.

## Control flow

1. The local MCP handler registers a pending request before it sends the
   request to `requestCh`.
2. An active stream writer accepts the unbuffered request.
3. The writer sends the request and binds it to the stream identifier.
4. The backend read loop records receipt and resolves the current dispatcher.
5. The dispatcher returns one correlated response or error.
6. Agentctl completes the matching pending request.

If steps 2 through 5 cannot finish, the owning component completes the pending
request with the applicable transport error.

## Failure behavior

| Condition | Result |
| --- | --- |
| No active stream writer | The existing send timer returns an error within five seconds. |
| No configured dispatcher | The backend returns a correlated unavailable error. |
| Dispatcher returns no response | The backend returns a correlated internal error. |
| WebSocket write fails | Agentctl completes that request with a delivery error. |
| Owning backend stream closes | Agentctl completes requests bound to that stream with a disconnect error. |
| Request context ends | `RequestPayload` returns the context error. |
| Session resets | Pending requests return the existing session-reset error. |

This design does not add a common response deadline. Such a deadline can stop
valid clarification waits and long launch operations. Transport ownership and
caller contexts provide the required termination signals.

## Empty response classification

`ChannelBackendClient` and `DispatcherBackendClient` classify a response after
the transport has returned a non-nil message without an error.

Both clients apply this order:

1. An error response returns the existing backend error.
2. A nil result sink returns success without payload decoding.
3. A zero-byte payload returns the shared `ErrEmptyBackendPayload` error.
4. A non-empty payload passes to JSON decoding, which returns any existing error.

The clients use an action-specific wrapped error for the empty-payload case.
The channel client logs the configured session ID and elapsed duration. The
dispatcher client logs only fields that exist at its in-process boundary.

The rule detects an empty response envelope. It does not identify the cause of
the missing payload, validate a response schema, or classify valid `null` data.
Valid `{}`, `[]`, `null`, and other non-empty JSON values keep their current
behavior.

## Observability

The backend records one request-received event at `Info`. The event includes
the action, request ID, session ID, and pending ID.

Unavailable dispatch, empty response, write failure, send timeout, and stream
disconnect events use `Warn` or `Error`. Accepted requests and terminal bridge
errors include the action, request ID, and server-configured session ID. The
bridge does not record request payloads or tool arguments at these levels.

For a send timeout, `ChannelBackendClient` uses the session ID from the
pending request. The client captures this ID at registration so the warning
identifies the sender even if the configured session changes during the wait.

Existing trace spans continue to measure dispatcher duration and response
outcome.

## Testing strategy

Unit tests cover these cases:

- A handler proxy created before `SetMCPHandler` uses the later dispatcher and
  retains execution scope.
- A direct stream with a `nil` handler returns a correlated error frame.
- A dispatcher with no response returns a correlated error frame.
- A request without a stream consumer cannot enter the request channel.
- A stream write error releases the matching request.
- A stream disconnect releases only requests bound to that stream; unbound
  requests remain eligible for a replacement writer.
- Successful responses, context cancellation, reset, close, and clarification
  waits keep their current behavior.
- Both clients return an error for a zero-byte success payload when a result
  sink exists, and they preserve the nil-sink, error-response, valid JSON, and
  decode-error cases described in [Empty response classification](#empty-response-classification).

Race-enabled tests cover concurrent dispatcher updates, request completion,
stream replacement, reset, and close.

Recovery tests cover full backend recovery, retained remote recovery, and idle
durable socket reattachment. An authenticated refresh route test uses an MCP
client to list and call a Kandev tool after the replacement stream is ready.

Backend composition tests dispatch `mcp.list_plugin_tools` from the first
recovery and first launch callbacks, verify execution scope, and assert that a
wiring failure or cancellation prevents both callbacks. Exercise the actual
production startup seam, not only an independently ordered callback helper.

## Implementation plans

- [MCP send timeout session correlation](../../../plans/mcp-send-timeout-session-correlation/plan.md)
- [MCP reconnect catalog refresh](../../../plans/mcp-reconnect-catalog/plan.md)
- [Startup log corrections](../../../plans/startup-log-corrections/plan.md)
