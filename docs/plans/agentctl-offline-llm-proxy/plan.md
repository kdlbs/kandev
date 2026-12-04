---
created: 2026-12-03
status: in_progress
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
legacy_specs: []
---

# Wave 3B implementation plan for the offline LLM proxy

## Overview

This package is the Phase 3 Core handoff for coordinator Task 05. Implement
the four work orders in this directory in order. The slice covers
`REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003`, criteria `.1` through `.6`.

The backend admits an authenticated execution and selects a credential binding.
`agentctl` gives the subprocess a local endpoint and a process-lifetime nonce.
Direct egress preserves active turns across backend outages. An explicit Mode
A2 selection keeps upstream credentials on the backend.

## Scope

### In scope

- Require `llm_proxy.v1` when trusted launch policy selects Mechanism A.
- Authorize credential operations against the current session, execution,
  harness generation, task archive status, and credential generation.
- Provide loopback HTTP, SSE, chunked responses, and WebSocket upgrades.
- Deliver Mode A1 and A1-static credentials into RAM. Reconcile them after
  reconnect and clear them on stop or revoke.
- Stream Mode A2 through the authenticated control transport. Preserve native
  identity on transport loss and authentication recovery.
- Verify route containment, stream limits, and bounded Prometheus labels.

### Out of scope

- Wave 4 owns Codex, Claude Code, OpenCode, and OMP adapter wiring under
  `AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.7` and admin-only secret-use handles.
- Wave 5 owns Bedrock STS, Vertex OIDC, enterprise gateway virtual-key minting,
  and GitHub Copilot refresh coordination.
- Storage-plane expansion and garbage collection belong to their own phase.
  The existing storage and delivery contracts are inputs to this work.
- Frontend work and the coordinator plan under `docs/plans/long-term-remote-auth/`
  are outside this package. The implementation uses this directory and the
  repository contracts it links.

## References

- [Requirement and acceptance criteria](../../specs/executors/requirements/remote-agent-credentials.md#req-executors-remote-agent-credentials-003-offline-capable-two-hop-agentctl-loopback-proxy-llm_proxyv1)
- [Remote agent credentials system design](../../specs/executors/system-design/remote-agent-credentials.md#offline-capable-loopback-proxy-llm_proxyv1)
- [Remote credential architecture ADR](../../decisions/2026-11-30-agent-remote-credential-architecture.md)
- [Agentctl authentication modes](../../specs/executors/system-design/agentctl-authentication-modes.md)
- [Proxy control credential containment](../../specs/executors/system-design/proxy-control-credential-containment.md)
- [Session authentication recovery](../../specs/agents/system-design/session-authentication-recovery.md)
- [Agent observability](../../agent-observability.md)

## Main checkout evidence

Analysis used `862dcfeb1eea`. It includes PR #5610 at `aed7d1e115c2` and
PR #5634 at `419fbda7782b`.

| Existing contract | Implementation consequence |
| --- | --- |
| `agentctl/server/api/identity.go` advertises `SurvivalCapabilities` on control and instance `GET /identity`. `agent/runtime/agentctl/capability.go` has `Client.RequireCapability`. | Add a feature-specific gate for the selected instance. The control discovery response alone provides capability evidence. |
| `server/api/auth.go` marks successful instance control authentication in Gin and captures credential invalidation. `cmd/agentctl/main.go` wires shared or instance-scoped credentials. Sprite instances can run tokenless. | Require positive instance control authentication on each new control operation. A missing proof blocks Mechanism A even if the build advertises it. |
| `Manager.launchBuildExecutorRequest` resolves auth mode, builds environment, resolves provider keys, and calls `ExecutorBackend.CreateInstance`. Several remote backends upload auth before process start. | Select the proxy path before credential resolution for legacy delivery. A gate in `StartAgentProcess` alone arrives too late to protect these paths. |
| `executor_resume.go` persists `STARTING` via `beforeCredentialLease` under `validateAndLockResume`. `executor_delivery_identity.go` supplies the harness generation before native session creation. | Use the protected launch attempt for first issuance. Require the committed generation and authenticated live association on adoption. |
| `live_adoption.go` and `durable_adoption.go` verify native association, SQL generation, cursor, and submission. `process.Manager.persistDeliveryEvent` commits output before publishing. | Keep direct streams independent of backend transport. Reconcile credentials on the retained execution and replay its original agent events from `delivery.bbolt`. |
| `Client.dialWebSocket` already uses the bound instance, runtime guard, and plugin lease when present. Kubernetes exec forwards TCP through `agentctl tcp-stdio`. | The backend opens the Mode A2 socket through the same executor transport. Agentctl sends inference requests over that socket. |

Paths in the table are relative to `apps/backend/internal/` where applicable.

## Technical approach

### Launch selection and control

An internal, typed Mechanism A intent comes from trusted backend policy after
profile authorization. It carries the selected delivery mode and route IDs.
Existing managed and executor profiles have no implicit opt-in. The core
offers the same launch seam to later adapters and the Go integration fixture.

Bind the proxy to the immutable task session and launch owner. Preserve the
distinction between the backend `execution_id` and the executor's actual
agentctl instance ID. Use a protected instance RPC for binding state,
install or rotation, and revoke. Keep route URLs and credentials out of
create-instance, configure, and agent-delivery payloads.

The same contract applies to authenticated Docker and SSH clients, and to
Kubernetes TCP forwarding in both port-forward and exec modes. Plugin
executors qualify if their leased endpoint supports the same authenticated
HTTP and WS operations. A tokenless helper fails the Mechanism A gate.

### Broker and routes

The broker owns the route registry and admits a fixed set of route IDs per
binding. Built-in routes use fixed HTTPS origins. The server can register
`/gateway/<admin-id>` through a trusted, operator-owned registry at startup.
The existing profile admission rules reject `proxy_upstream_url`.

Authorize each broker operation from live state. Use an atomic, versioned
binding snapshot across resolve, update, and revoke. Persist only non-secret
binding references, generation, and owner evidence needed for reconnection.
The backend reauthorizes the binding before pushing any bytes after restart.

The broker selects the upstream header kind from the authorized binding.
It accepts only `Authorization: Bearer`, `x-api-key`, and `x-goog-api-key`
where the route allows them. An omitted kind uses the route default.
The selection has no effect on the upstream origin.

| Route | Fixed upstream choice | Upstream authentication | Qualification |
| --- | --- | --- | --- |
| `/openai` | `https://api.openai.com` | `Authorization: Bearer` | HTTP, SSE, and WS against fixture TLS. |
| `/anthropic` | `https://api.anthropic.com` | `x-api-key` by default. A binding can select `Authorization: Bearer`. | HTTP and SSE with both auth kinds. Preserve `anthropic-version` and `anthropic-beta`. |
| `/gemini` | `https://generativelanguage.googleapis.com` | `x-goog-api-key` by default. A binding can select `Authorization: Bearer`. | HTTP and streaming with both auth kinds. |
| `/gateway/<admin-id>` | Entry from the server registry | Header kind from the same closed set, as allowed by the registry entry. | Reject absent entries and routes outside the binding. Exercise streaming with a registered fixture. |

This matrix covers transport and header behavior. Provider CLI qualification
belongs to Wave 4. Unknown route IDs fail closed.

### Shared limits and failure behavior

Use the same bounded forward path for direct and hairpin egress. Default to
eight active streams per session, a 32 KiB header budget, and a 32 MiB request
body cap. Count HTTP, SSE, and WS against the same session limit. Inject
smaller limits in tests.

Use a 10-second dial and TLS handshake limit, a 60-second response-header
limit, and a two-minute stream inactivity limit. A stream with continuing
traffic keeps its inactivity deadline current. Cancel inference on stop,
revoke, actual token expiry, and client disconnect. Apply the relevant
limit before dialing or buffering additional data.

| Condition | Proxy behavior |
| --- | --- |
| Missing or invalid local nonce | Local `401`, with no upstream request. |
| Valid nonce with authoritative binding revocation or expiry | `401` with `{"code":"auth_required"}` before response commitment. Abort an active stream on revoke or expiry. |
| Mode A2 disconnect before response headers or upgrade | Retryable `503`. |
| Mode A2 disconnect after response headers or upgrade | Terminate the HTTP body or WS transport with an observable error. |
| Session stream cap or request bounds exceeded | `429` for the stream cap, `431` for headers, or `413` for the body before response commitment. |

Under direct egress, backend disconnect leaves the nonce and the last
authorized RAM snapshot active. A1 lasts through the upstream token's TTL.
A1-static lasts until the process stops, a reachable revoke is applied, or
the upstream key itself stops working. A disconnected backend cannot clear
a remote static key until control reconnects.
The existing offline turn budget and runtime lifetime still apply.

### Metrics

Use fixed labels and measure stream bytes where provider egress occurs. The
helper measures direct egress. The broker measures Mode A2 egress. Emit these
names in Prometheus exposition format.

- `agent_auth_broker_requests_total{provider,delivery,outcome}`
- `agent_proxy_active_streams{provider}`
- `agent_proxy_stream_bytes_total{provider,direction}`

Provider labels are `openai`, `anthropic`, `gemini`, `gateway`, or `unknown`.
Delivery labels are `a1`, `a1_static`, `a2`, or `unknown`. Use a closed
outcome set and `request` or `response` directions. Keep payloads, headers,
URL values, gateway IDs, and session IDs out of logs and labels.

## Work orders

- [x] [Task 01 — Negotiate Mechanism A admission](task-01-proxy-admission.md)
- [x] [Task 02 — Authorize and revoke broker bindings](task-02-credential-broker.md)
- [x] [Task 03 — Keep direct loopback egress running offline](task-03-direct-egress.md)
- [ ] [Task 04 — Stream opt-in Mode A2 over control](task-04-control-hairpin.md)

## Tests

Add these tests at the named boundaries. The work orders contain the commands
and fixtures. The Go integration tests exercise the backend contract at its
normal protocol entry points.

| Acceptance criterion | Planned test evidence |
| --- | --- |
| `AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.1` | `llm_proxy_admission_test.go`, `TestLLMProxyLaunchGate` and `TestLLMProxyControlAdmission`. A legacy, tokenless, or wrong instance cannot receive a binding or fall through to legacy credential delivery. |
| `AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.2` | `loopback_test.go`, `TestLLMProxyProcessNonce` and `TestLLMProxyHeaderContainment`. `broker_test.go`, `TestLLMProxyBrokerAuthorization` tests the authenticated tuple. |
| `AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.3` | `llm_proxy_restart_integration_test.go`, `TestLLMProxyOfflineRestart` covers both direct modes, token expiry, rotation on reconnect, and journal replay. |
| `AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.4` | `hairpin_test.go`, `TestLLMProxyHairpinRestart`. Cover lost control before headers, during SSE, and after WS upgrade. |
| `AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.5` | `broker_test.go`, `TestLLMProxyBrokerRouteSecurity`. `loopback_test.go`, `TestLLMProxyRouteContainment`. `stream_test.go`, `TestLLMProxyDirectStreaming` and `TestLLMProxyLimits`. `hairpin_test.go`, `TestLLMProxyHairpinStreaming`, `TestLLMProxyHairpinRestart`, and `TestLLMProxyHairpinChunkedAndDisconnect`. `metrics_test.go`, `TestLLMProxyMetrics`. |
| `AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.6` | `broker_test.go`, `TestLLMProxyBrokerAuthorization`, `TestLLMProxyCredentialFence`, and `TestLLMProxyBrokerRevoke`. `broker_test.go`, `TestLLMProxyResumeAdmission` and `TestLLMProxyAuthRecovery`. |

## Final implementation verification

Run the work-order checks first. From the repository root, run the focused
suites below. Record the command results in this plan and the relevant order.
The `-run` selection covers the named `TestLLMProxy` cases across both ends.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -timeout=8m \
  ./internal/agent/llmproxy/... ./internal/agentctl/llmproxy/...)
(cd apps/backend && go test -trimpath -tags fts5 -race -p=2 -count=1 -timeout=12m \
  ./internal/agent/llmproxy/... ./internal/agentctl/llmproxy/... \
  ./internal/agentctl/server/... ./internal/agent/runtime/agentctl \
  ./internal/agent/runtime/lifecycle ./internal/orchestrator/executor \
  ./internal/orchestrator ./internal/backendapp ./cmd/agentctl -run '^TestLLMProxy')
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

The root lint block selects changed Go packages and includes new files.
Run it after the test processes exit. The second lint call checks every
file in the new proxy packages before staging.

```bash
(
  set -euo pipefail
  proxy_go_paths="$(mktemp)"
  trap 'rm -f -- "$proxy_go_paths"' EXIT
  git diff --name-only --diff-filter=ACMRT -z HEAD -- ':(glob)apps/backend/**/*.go' > "$proxy_go_paths"
  git ls-files --others --exclude-standard -z -- ':(glob)apps/backend/**/*.go' >> "$proxy_go_paths"
  mapfile -d '' -t proxy_go_files < "$proxy_go_paths"
  (("${#proxy_go_files[@]}" > 0))
  for proxy_go_file in "${proxy_go_files[@]}"; do
    [[ "$proxy_go_file" == apps/backend/*.go && -f "$proxy_go_file" ]]
  done
  bash scripts/lint-go-changed "${proxy_go_files[@]}"
)
(cd apps/backend && GOMEMLIMIT=3GiB GOMAXPROCS=2 GOFLAGS=-p=2 \
  golangci-lint run --timeout=5m --concurrency=2 \
  ./internal/agent/llmproxy/... ./internal/agentctl/llmproxy/... \
  ./internal/agentctl/types/llmproxy/...)
```

## Verification results

- `python3 scripts/list-docs.py validate` passed (477 decisions and 2,197 specifications).
- `python3 scripts/lint-spec-files.py --all` passed.
- `git diff --check` and the whitespace check for the five new files passed.
- The local PR documentation evaluator resolved all four work orders and
  their references. Together the orders cover exactly criteria `.1` through `.6`.

Implementation verification passed on 2026-12-04 with Go 1.24.4:

- `go build ./...` in `apps/backend` passed.
- Lifecycle provisioning is wired through `SetLLMProxyBroker`; `backendapp`
  builds the broker with the built-in route registry, scoped secret access,
  and the live harness-generation verifier.
- `go test -trimpath -tags fts5 -count=1 -timeout=8m ./internal/agent/llmproxy/... ./internal/agentctl/llmproxy/...` passed.
- `go test -trimpath -tags fts5 -race -p=2 -count=1 -timeout=10m ./internal/agent/llmproxy/... ./internal/agentctl/llmproxy/... ./internal/agent/runtime/agentctl -run '^TestLLMProxy'` passed.
- The full final race command from [Final implementation verification](#final-implementation-verification) passed across the agent, server, lifecycle, orchestrator, backendapp, and agentctl command packages.
- Focused non-race tests for `internal/agent/runtime/agentctl`, `internal/agent/runtime/lifecycle`, `internal/agentctl/server/api`, and `internal/agentctl/server/process` passed.
- `bash scripts/lint-go-changed <changed Go files>` reported 0 issues.
- `go mod tidy` promoted the existing `github.com/hashicorp/yamux` dependency to a direct requirement.
- `git diff --check` passed.
- Documentation validation passed (`python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`).

The new test entry points are `TestLLMProxyLaunchGate`,
`TestLLMProxyControlAdmission`, `TestLLMProxyAdmission`,
`TestLLMProxyBrokerAuthorization`, `TestLLMProxyBrokerRevoke`,
`TestLLMProxyBrokerRevokeNext`, `TestLLMProxyCredentialFence`,
`TestLLMProxyBrokerRouteSecurity`, `TestLLMProxyResumeAdmission`,
`TestLLMProxyAuthRecovery`, `TestLLMProxyMetrics`, `TestLLMProxyProcessNonce`,
`TestLLMProxyUnixSocketPermissions`, `TestLLMProxyRAMBinding`,
`TestLLMProxyHeaderContainment`, `TestLLMProxyRouteContainment`,
`TestLLMProxyDirectStreaming`, `TestLLMProxyLimits`,
`TestLLMProxyDirectRevokeCancelsStream`, `TestLLMProxyOfflineRestart`,
`TestLLMProxyLaunchExclusion`, `TestLLMProxyHairpinStreaming`,
`TestLLMProxyHairpinRestart`, and `TestLLMProxyHairpinRevoke`.

## Review remediation (2026-12-04)

The Phase 3 code review findings were addressed in the implementation:

- Required-proxy policy now filters finalized and strict environment paths,
  skips strict credential resolution, and is enforced again before child
  configuration/start for fresh, promoted, retained, and replacement processes.
- Retained/adopted executions reconcile the persisted binding; Mode A2 reopens
  its tunnel; process replacement re-provisions before child start; provisioning
  failures use registered rollback and exact-binding cleanup.
- Broker records use exact-revision CAS. Stale acknowledgements cannot overwrite
  a revocation or successor, and state, archive, execution, harness, and
  credential generation are rechecked after blocking credential resolution.
- Broker operations require authenticated instance evidence; helper binding
  endpoints validate the configured owner and control invalidation. Stale
  expected generations and mismatched revokes are fenced.
- Loopback admission captures nonce, binding, deep credential snapshot, and
  cancellable stream registration atomically. Mode A1 requires an expiry and
  expiry cancels an open stream.
- Mode A2 persists and reconstructs actor scope for secret resolution, keeps
  decoded HTTP/SSE framing, and surfaces transport loss before and after
  commitment.
- Header/body limits and deadlines are applied at readers and stream
  boundaries; Mode A2 egress is bound to cancellable stream contexts.
- Direct and hairpin egress share dial-time address policy, reject credential
  query fields, pin private gateway addresses, fix gateway base-path joining,
  and carry the selected auth-header kind through issuance.
- The proxy nonce is injected only into the managed child environment; UDS
  setup falls back to a writable short root; live proxy streams keep idle
  activity current.
- Broker metrics are exposed through the debug scrape surface, and Mode A2
  bytes are counted only at broker egress.

## Risks

- A remote helper binary can outlive a controller deployment. Probe the
  actual instance after reconnect. The capability gate protects older helpers.
- Direct egress relies on the retained agentctl process and provider
  reachability. Same-UID memory inspection can expose direct credentials.
- Mode A2 depends on control transport capacity. Exercise the exec TCP bridge
  with simultaneous journal traffic and bounded stream backpressure.
- The session lock covers resume admission. Later asynchronous refreshes still
  need an exact owner and generation check at delivery.
