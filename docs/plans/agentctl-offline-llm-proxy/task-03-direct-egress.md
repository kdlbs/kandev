---
id: "03-direct-egress"
title: "Keep direct loopback egress running offline"
status: completed
wave: 3
depends_on:
  - "02-credential-broker"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.1
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.2
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.3
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.5
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.6
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
---

# Task 03 · Keep direct loopback egress running offline

## Summary

Give each opted-in agentctl instance a local proxy and a RAM-held binding.
Run Mode A1 and A1-static directly over HTTPS. Refresh the binding on
reconnect while the same process, native conversation, and journal survive.

## In scope

### Per-instance listener and subprocess nonce

- Implement the loopback handler under `internal/agentctl/llmproxy`.
  Bind its own `127.0.0.1:0` TCP listener. On platforms with Unix socket
  permissions, also bind a `0600` socket in a private `0700` runtime directory.
  Remove socket files at teardown. Keep the listener separate from the
  agentctl control router and workspace port forwarding.
- Keep the full Unix socket path below 100 bytes before calling `bind`.
  Use a short runtime root such as `/run/kandev` or a checked temp root.
  Use a short instance-specific directory name outside the task workspace.
  The bound fits the macOS and Linux `sun_path` limits even for deep task paths.
- Count authorized local streams as instance activity for the idle reaper.
  Preserve the existing offline turn budget and ownership reaper.
- Generate 32 random bytes with `crypto/rand` for each subprocess spawn.
  Use the process manager's serialized start path around
  `startManagedProcess`. Pass the encoded nonce and endpoint only through a
  late, process-local hook for the child and test fixture.
  Keep the values out of persisted config, status, command text, and logs.
- Accept the nonce through Bearer auth, `x-api-key`, or `x-goog-api-key`.
  Reject ambiguous credentials and compare the nonce in constant time before
  routing every request, including an upgrade. Discard client auth headers
  on the outbound clone. Clear hop-by-hop and client-supplied forwarding
  headers. Preserve the validated headers required by the chosen provider.
- Tie nonce invalidation to that process generation's exit or stop.
  Also clean up on partial start errors. Reuse `RegisterInstanceCleanupHook`
  for listener and socket teardown. Fence exit callbacks using their captured
  generation so an old process cannot clear the new nonce or binding.

### Credential delivery and direct HTTPS

- Advertise `llm_proxy.v1` from `SurvivalCapabilities` in
  `server/api/identity.go`. Use the protected instance binding probe from
  Task 01 before any installation. Require the exact owner and current control
  auth for `PUT /api/v1/llm-proxy/binding` and
  `POST /api/v1/llm-proxy/revoke`.
- Use one compare-and-swap for the route map and credential snapshot. Include
  both the expected installed generation and the new generation.
  Use the accepted control credential's invalidation signal at commit.
  Reject redirects for all control updates that carry credential bytes.
  Allow a lost response to be reconciled by reading the protected generation.
  The status reply contains no key, nonce, or upstream URL.
- Apply the direct binding before the normal configure/start sequence. Hold
  Mode A1 tokens with their actual expiry and Mode A1-static keys without a
  backend lease TTL. Use shared route validation. The outbound transport
  sets the selected upstream credential header after sanitization.
- Use a streaming HTTP transport and `httputil.ReverseProxy` where practical.
  Flush SSE chunks immediately. Preserve chunked bodies and provider WS
  upgrades. Default to eight active streams per session and a 32 MiB request
  body cap. Enforce the plan's header and inactivity bounds.
  Count an upgraded socket until both directions close.
- A refresh atomically changes the snapshot used by subsequent requests.
  Allow admitted streams to continue through a routine hot-swap. For revoke
  or stop, close admission, cancel active streams, clear key references, and
  wipe owned buffers before acknowledging the RPC. A true token expiry clears
  its snapshot and produces bounded `auth_required` for a valid local nonce.

### Reconnect and recovery

- Keep the authorized snapshot and nonce alive during backend transport loss
  and `StopReasonBackendShutdown` detach. The snapshot belongs to the running
  agentctl instance. Direct egress needs no control round trip per request.
- Use `live_adoption.go`, `remote_recovery.go`, and `durable_adoption.go` to
  reauthorize and reconcile the retained owner. Reuse delivery replay and
  acknowledgement. Reconcile rotation or revoke before enabling new prompts.
  Use the protected binding state for a typed auth failure on the current
  owner. Read that state on recovery and through the existing status path
  for connected executions. Agent output stays in the existing journal format.
- For a new subprocess after stop or helper replacement, reauthorize before
  installation and mint a fresh nonce. Reuse native identity through the
  existing resume path. During an outage, a blocked or revoked owner takes
  effect at the first successful control reconciliation.

## Out of scope

- Task 04 owns Mode A2 tunneling. An A2 startup before that task fails closed.
- Wave 4 owns CLI-specific env, ACP gateway payload, and config overlays.

## Acceptance

1. Both direct modes support live HTTP/SSE/chunked/WS traffic with valid
   local auth. Tests prove loopback binding, private UDS permissions where
   supported, header stripping, and bounds. Invalid nonces never reach egress.
2. During a backend restart, retained direct streams and new requests from
   the same agent process keep working within the credential lifetime.
   The backend replays journaled events once and rotates the key in RAM
   without replacing the process or native conversation.
3. Stop, revoke, expiry, and process replacement close the correct
   authorization and streams. A mismatched or superseded RPC cannot install
   credentials. Credential values and nonces are absent from durable data.

## Verification

Use the production helper startup pattern in `cmd/agentctl/authentication_modes_test.go`.
Run a deterministic agent child against a local TLS provider fixture. Assert
that a flushed SSE fragment arrives before upstream finishes. Exercise a
bidirectional binary and text WS exchange and a bounded chunked request.
Inject smaller stream and body limits in `TestLLMProxyLimits`. Verify Unix
socket permissions and the full path byte limit with a deep workspace path.

For `TestLLMProxyOfflineRestart` in
`internal/agentctl/llmproxy/restart_integration_test.go`,
reuse the retained-journal fixture pattern with real control and agent
handlers. Run the backend lifecycle and broker in a replaceable test process
with a temporary SQLite store. Keep agentctl and the fixture agent alive.
Stop or kill the backend after the upstream stream opens. Complete one
request and start another with backend control down. Use readiness barriers
to prove the outage and stream ordering.

Check the advanced journal high water before the replacement backend replays.
Use normal owner adoption, SQL event projection, and ACK. Verify the same
native ID and process generation after reconnect. Exercise rotation, revoke,
and real A1 expiry separately from the outage. Scan disposable journal,
workload inputs, environment snapshots, and logs for sentinel credentials.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -timeout=6m \
  ./internal/agentctl/llmproxy ./internal/agentctl/server/api \
  ./internal/agentctl/server/instance ./internal/agentctl/server/process \
  ./internal/agent/runtime/agentctl ./cmd/agentctl \
  -run '^(TestLLMProxy(ProcessNonce|HeaderContainment|DirectStreaming|Limits|RAMBinding|ControlAdmission)|TestAgentctlScopedInstanceAuthentication|TestCredentialScopedRequest_ControlConsumption)$')
(cd apps/backend && go test -trimpath -tags fts5 -v -count=1 -timeout=8m \
  ./internal/agentctl/llmproxy ./internal/agent/runtime/lifecycle \
  -run '^(TestLLMProxyOfflineRestart|TestStandaloneRetainedJournalRestartRecovery)$')
(cd apps/backend && go test -trimpath -tags fts5 -race -p=2 -count=1 -timeout=8m \
  ./internal/agentctl/llmproxy ./internal/agentctl/server/api ./internal/agent/runtime/lifecycle \
  -run '^TestLLMProxy(ProcessNonce|DirectStreaming|Limits|RAMBinding|OfflineRestart)$')
```

## Files likely touched

- `apps/backend/internal/agentctl/llmproxy/` for the listener, direct transport,
  `loopback_test.go`, and `stream_test.go`.
- `apps/backend/internal/agentctl/server/api/identity.go` and instance binding RPC handlers.
- `apps/backend/internal/agentctl/server/process/manager.go` and instance teardown wiring.
- `apps/backend/internal/agent/runtime/agentctl/llm_proxy_binding.go` for the protected binding client.
- `apps/backend/internal/agentctl/server/config/llm_proxy_config.go` for proxy config logic.
  Keep edits to shared files such as `control.go` and `config.go` to the fields
  and hooks needed for wiring.
- `apps/backend/internal/agent/runtime/lifecycle/{manager_launch,live_adoption,durable_adoption,remote_recovery}.go`
  and `llm_proxy_restart_integration_test.go`.
- `apps/backend/cmd/agentctl/` for the helper startup fixture.

## Dependencies

Task 01 provides the protected probe. Task 02 provides the broker and shared
route validation.

## Risks

- Backend shutdown and user Stop use different lifetime paths. A disconnect
  callback must leave live direct egress intact.
- Rotation and revoke have different effects on already admitted streams.
  Test a read in flight at each boundary.
- A provider that is down or a token that expires can interrupt a direct
  stream during an outage. Test provider reachability separately.

## Parallelism

`sequential`

## Inputs

- [Direct egress and durable journals](../../specs/executors/system-design/remote-agent-credentials.md#offline-capable-loopback-proxy-llm_proxyv1)
- [Control header containment and cancellation](../../specs/executors/system-design/proxy-control-credential-containment.md)
- `server/process/manager.go` and `server/api/agent.go` for output commit and replay.
- `standalone_retained_journal_restart_test.go`, `durable_adoption_replay_test.go`, and
  `credential_rotation_stream_test.go` for lifecycle and transport fixtures.

## Results

Implemented the per-instance loopback proxy in `internal/agentctl/llmproxy`:
private TCP listener, optional `0700`/`0600` Unix socket, 32-byte per-process
nonce fencing, constant-time Hop 1 authentication, header containment,
stream/header/body limits, direct HTTPS transport with SSE flushing and
WebSocket upgrades, RAM-only binding compare-and-swap, revocation, expiry, and
bounded metrics. The process manager mints the nonce in the serialized start
path and fences cleanup by process generation.

Verification:

- `go test ./internal/agentctl/llmproxy` including
  `TestLLMProxyProcessNonce`, `TestLLMProxyHeaderContainment`,
  `TestLLMProxyRouteContainment`, `TestLLMProxyDirectStreaming`,
  `TestLLMProxyLimits`, `TestLLMProxyDirectStreamCountsMetrics`,
  `TestLLMProxyRAMBinding`, `TestLLMProxyUnixSocketPermissions`, and
  `TestLLMProxyOfflineRestart`.
- `go test ./internal/agentctl/server/process -run TestLLMProxyProcessEnvironment`.

`TestLLMProxyOfflineRestart` keeps the same nonce across an absent backend,
rotates the RAM credential without replacing the proxy, enforces real token
expiry, and rejects a delayed reinstall below the revocation marker.
