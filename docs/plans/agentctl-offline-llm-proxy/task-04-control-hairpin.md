---
id: "04-control-hairpin"
title: "Stream opt-in Mode A2 over control"
status: in_progress
wave: 4
depends_on:
  - "03-direct-egress"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.2
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.4
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.5
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.6
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
---

# Task 04 · Stream opt-in Mode A2 over control

## Summary

Use the existing executor control connection to carry Mode A2 streams.
The backend attaches the upstream credential. The proxy reports control
loss as a retryable failure and keeps the native conversation.

## In scope

### Reverse stream over the authenticated transport

- On explicit Mode A2 selection, install only mode, owner tuple, credential
  generation, and route IDs on agentctl. Keep the upstream URL and credential
  on the broker. Reject direct egress state in an A2 setup request.
- Have the backend open a dedicated instance WebSocket at
  `GET /api/v1/llm-proxy/tunnel` through `Client.dialWebSocket`. Keep the
  runtime and plugin lease guards. Validate the `llm_proxy.v1` subprotocol,
  exact peer, and generation during setup. Invalidate the socket with the
  accepted control credential. Reuse the current instance transport for
  reconnect. Bind the tuple and generation to the socket through bounded
  control metadata before the first logical stream.
- Reuse the `yamux` version already in `apps/backend/go.mod` to carry
  bounded logical streams over the socket. Agentctl opens a stream per
  inference request. The broker accepts HTTP/1.1 on that stream and forwards
  it with the shared egress path. WebSocket upgrades then use regular HTTP
  upgrade semantics inside the tunnel. Keep control frames and journal
  events on their existing channels.
- Bound the multiplexer's accept backlog, window, and open/close timeouts.
  Cap each transport frame and use backpressure in both directions. Keep one
  current tunnel per binding owner. Guard stale tunnel teardown so it cannot
  close a replacement tunnel.
- Bind each logical request to its authenticated connection context.
  Recheck authorization, route and current generation before reading the
  credential or dialing. Apply the plan's header budget and a 32 MiB request
  body cap at the broker by default. Default to eight active streams across
  all tunnels for one session. Inject smaller limits in tests.
  Flush SSE before the next provider frame. Propagate downstream
  cancellation and provider timeouts to release both sides of the stream.

### Outage, recovery, and metrics

- On disconnect before response headers or WS upgrade, return `503` with
  a fixed retryable response. After commitment, abort the transport with an
  observable read or close error. Keep the agent process and its native ID.
  Never retry a partially sent provider request automatically.
- Keep binding revocation distinct from transport loss. A known revoked or
  expired binding yields `401 auth_required`. A stale control credential
  closes or rejects the control attachment and triggers reconnection, with
  a transport outcome at Hop 1. Cancel active hairpin streams on exact-owner
  revoke or stop.
- Use the closed label sets in the plan. Count broker requests at the
  authorization boundary. Use `ok`, `denied`, `auth_required`, `limited`,
  `unavailable`, and `upstream_error` outcomes. Count stream bytes at the
  provider egress in each mode. Verify the active gauge decreases on every
  exit, including WebSocket close and cancel.
- Emit the three named metric families through narrow Prometheus-compatible
  handlers. Use the existing backend diagnostics gate for broker exposition.
  Use a protected instance control read for direct egress metrics. Keep metric
  series limited to the defined labels during disconnect and reconnect.

## Out of scope

- Wave 4 owns admin-only secret-use handles, profile-facing opt-in, and agent adapters.
- Wave 5 owns external token minting and refresh coordinators.

## Acceptance

1. Explicit Mode A2 serves HTTP, SSE, and WS through the authenticated tunnel.
   Tests confirm that upstream credential bytes remain on the backend, and
   the exact-owner and route checks run for every stream.
2. Backend loss returns a retryable `503` before commitment and a transport
   error after commitment. Restored control can serve the next request with
   the original nonce and native ID. The tests distinguish revocation from
   disconnect.
3. Stream caps, backpressure, stale-tunnel fencing, cancel, and bounded metric
   labels hold under concurrent traffic, including Kubernetes exec forwarding.

## Verification

Use the real instance server, bound client, broker, and TLS fixture.
Hold SSE and upgraded WS open while the backend transport drops.
Exercise the same backend restart fixture as Task 03 with explicit A2 mode.
Check the sentinel at backend egress and its absence from helper setup and
tunnel frames. Assert zero provider dials from agentctl. Check both late
and early cancellation, a slow reader, and two concurrent streams.
Exercise the exec TCP bridge fixture with concurrent agent delivery traffic.

Test the Prometheus text result with hostile gateway IDs and error details.
Check the exact metric names, label allowlists, byte totals, and zero active
streams after cleanup.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -v -count=1 -timeout=8m \
  ./internal/agent/runtime/lifecycle ./internal/agent/runtime/agentctl \
  ./internal/agent/llmproxy ./internal/agentctl/llmproxy ./internal/agentctl/server/api \
  ./internal/backendapp \
  -run '^(TestLLMProxy(HairpinStreaming|HairpinRestart|HairpinRevoke|HairpinChunkedAndDisconnect|HairpinGatewayPathAndAuth|Metrics)|TestKubernetesCreateInstanceReachesAgentctlOverExecTransport|TestPluginExecutorTransportMatrix)$')
(cd apps/backend && go test -trimpath -tags fts5 -race -p=2 -count=1 -timeout=8m \
  ./internal/agent/runtime/lifecycle ./internal/agent/runtime/agentctl \
  ./internal/agent/llmproxy ./internal/agentctl/llmproxy \
  -run '^TestLLMProxy(Hairpin|Metrics)')
```

Run the final implementation verification in [plan.md](plan.md) after these
commands. Record their results before marking the order done.

## Files likely touched

- `apps/backend/internal/agent/runtime/agentctl/llm_proxy_tunnel.go` for the
  tunnel client. Use the existing dialer in `endpoint_transport.go`.
- `apps/backend/internal/agentctl/server/api/` for the authenticated tunnel upgrade and instance metrics read.
- `apps/backend/internal/agent/llmproxy/` and `internal/agentctl/llmproxy/` for
  the broker and helper stream handling, `metrics_test.go`, and capacity tests.
- `apps/backend/internal/agent/llmproxy/hairpin_test.go` and the existing
  exec-transport fixture.
- `apps/backend/internal/backendapp/` for diagnostic route wiring.
- `apps/backend/go.mod` if it needs to mark the existing `yamux` dependency direct.

## Dependencies

Task 03 provides the loopback listener and both direct modes. Task 02
provides binding authorization, cancellation, and the trusted route registry.

## Risks

- The reverse stream direction differs from the HTTP upgrade direction.
  Test it over the real exec TCP bridge and the guarded plugin dialer.
- HTTP cannot change an SSE status after headers. Check that the client
  observes transport failure on the committed path.
- Control credential rotation can leave an old socket active briefly.
  Use the invalidation channel captured at authentication.

## Parallelism

`sequential`

## Inputs

- [Hairpin mode and capacity bounds](../../specs/executors/system-design/remote-agent-credentials.md#offline-capable-loopback-proxy-llm_proxyv1)
- [Agent observability guidance](../../agent-observability.md)
- `endpoint_transport.go`, `executor_kubernetes_transport_test.go`, and
  `credential_rotation_stream_test.go` for authenticated socket lifetimes.

## Results

Implemented the opt-in Mode A2 transport. The backend opens the dedicated
authenticated WebSocket through `Client.dialWebSocket`, validates the
`llm_proxy.v1` subprotocol and exact owner/generation pair, and runs yamux over
the socket. The helper opens one bounded stream per inference request; the
broker reauthorizes every stream, attaches the upstream credential itself,
enforces route, body, header, and concurrency bounds, and streams HTTP, SSE,
and WebSocket traffic. Tunnel replacement is fenced by pointer identity, and
revocation closes the exact owner's transport and active streams.

Verification:

- `TestLLMProxyHairpinStreaming` exercises hooked-up HTTP, SSE, and WebSocket
  traffic through the real helper tunnel, then asserts a retryable `503` after
  control loss and a successful request after reconnect with the original
  nonce.
- `TestLLMProxyMetrics` checks the three metric families, the closed label
  sets, and the absence of session IDs or secrets.
- `TestLLMProxyHairpinRestart` is a standalone test in `hairpin_test.go`.
- `TestLLMProxyHairpinSlowUploadKeepsFlowing` keeps a multipart upload alive
  past the inactivity window while bytes continue to flow.
- Acceptance 3 is not fully met. Kubernetes exec forwarding is covered for
  instance creation by `TestKubernetesCreateInstanceReachesAgentctlOverExecTransport`,
  but no test drives a dedicated LLM proxy tunnel over that transport. The
  tunnel-over-exec fixture remains follow-up work, so this work order stays
  in progress.
