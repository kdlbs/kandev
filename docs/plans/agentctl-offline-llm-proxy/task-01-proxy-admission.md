---
id: "01-proxy-admission"
title: "Negotiate Mechanism A admission"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.1
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.2
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
---

# Task 01 · Negotiate Mechanism A admission

## Summary

Add a trusted launch intent for Mechanism A and a fail-closed gate for the
selected agentctl instance. This gate keeps credentials off legacy delivery
paths before an executor can materialize environment data or files.

## In scope

- Resolve the required proxy intent within the existing managed auth policy.
  Carry only mode, route IDs, and authorized binding references in launch
  data. Only trusted backend code can select this path. An explicit Mode A2
  selection is required for hairpin. A nil intent uses the existing policy.
- In `launchBuildExecutorRequest`, branch before `buildEnvForExecution`,
  `resolveProviderGatewayAuth`, and `CreateInstance`. Exclude the selected LLM
  credentials from resolved and inherited provider environment, file uploads,
  setup scripts, and packaged container inputs. Cover already finalized
  environment input too. Preserve unrelated environment, Git auth, and portable
  config. Enforce the exclusion on resume and remote helper replacement.
- Leave `proxy_upstream_url` validation with the executor profile handlers
  and launch policy from PR #5634. Use route IDs from the broker at launch.
  The existing OpenAI-compatible provider endpoint serves its own callers.
- Pass the non-secret owner tuple in the optional instance create contract.
  Provide a shared wire type in `internal/agentctl/types/llmproxy`.
  Match the instance request against the expected backend `session_id`,
  `execution_id`, and `harness_generation`. Keep the actual helper instance ID
  as separate transport evidence where the executor assigns it separately.
- Use `Client.RequireCapability` against the selected instance. Follow it
  with a protected `GET /api/v1/llm-proxy/binding` probe for owner and mode.
  Require `authenticatedControlContextKey` and the matching instance identity.
  Reuse `credentialInvalidatedFromContext` for operations that survive the request.
  Pin the selected transport for the probe and reject redirect responses.
  Task 03 owns the capability advertisement and credential installation.
- Fail the launch before subprocess start if the capability or protected
  probe is missing. Return guidance to upgrade the execution runtime for
  old helpers. Return an authenticated-control requirement for tokenless
  helpers. Route each error through existing launch failure handling.

The control `GET /identity` is an unauthenticated discovery endpoint. A
successful reply can guide preflight, but sensitive operations require an
authenticated instance reply. The service uses the same requirement on the
retained instance path, without restarting a running process on a probe error.

## Out of scope

- Tasks 02 and 03 own broker authorization and delivery of credential bytes.
- Wave 4 owns provider adapter selection and runtime-specific nonce delivery
  integration beyond the generic per-process seam.

## Acceptance

1. A required-proxy launch fails with upgrade guidance for a missing
   capability or old endpoint. The fixture observes zero legacy writes,
   credential resolution for legacy delivery, configure calls, or starts.
2. The protected probe accepts the current authenticated instance and exact
   tuple. Missing proof, a recycled instance port, stale credentials, and
   tokenless Sprite-style auth all fail the gate.
3. Ordinary launches preserve merged auth-mode behavior. A trusted,
   compatible launch receives only non-secret intent before broker issuance.

## Verification

`TestLLMProxyAdmission` in the runtime client covers missing, malformed, and
successful capability replies. Extend the launch and API fixtures for
`TestLLMProxyLaunchGate` and `TestLLMProxyControlAdmission`. Use a sentinel
key and writer counters to prove the exclusion at executor materialization.
Cover both a fresh launch and a retained instance reached on resume.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -timeout=5m \
  ./internal/agent/runtime/agentctl ./internal/agent/runtime/lifecycle \
  ./internal/agentctl/server/api ./internal/task/handlers ./internal/task/service \
  -run '^(TestLLMProxy(Admission|LaunchGate|ControlAdmission|TunnelAdmission)|TestExecutorModeRemoteProvisioning|TestRemoteAuthLaunchEnvironment|TestHTTPExecutorProfileAuthMode|TestExecutorProfileProxyUpstreamLaunch)$')
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/{types,agent_auth_mode,manager_launch,manager_startup}.go` and `llm_proxy_admission_test.go`.
- `apps/backend/internal/agent/runtime/agentctl/{control,capability}.go` and `llm_proxy_admission_test.go`.
- `apps/backend/internal/agentctl/server/instance/{instance,manager}.go` and `server/config/config.go`.
- `apps/backend/internal/agentctl/server/api/` for the protected binding probe and `llm_proxy_admission_test.go`.
- `apps/backend/internal/agentctl/types/llmproxy/` for the shared owner and mode.
- Executor create request construction and credential provisioning paths that
  take `ExecutorCreateRequest`. Use the shared intent to bypass legacy delivery.

## Dependencies

None. Test the positive handshake with an authenticated capability fixture.

## Risks

Kubernetes, Docker, SSH, plugin, and Sprite paths can provision credentials
before the instance client can probe the helper. Apply the exclusion before
any of them receives a Mechanism A request. A feature-specific probe can
reject a tokenless helper while the existing Sprite transport keeps working.

## Parallelism

`sequential`

## Inputs

- [Authentication mode and proxy capability](../../specs/executors/system-design/remote-agent-credentials.md#offline-capable-loopback-proxy-llm_proxyv1)
- [Agentctl authentication modes](../../specs/executors/system-design/agentctl-authentication-modes.md)
- `ControlClient.requireBuiltinPackages` and `Client.RequireCapability` for prerequisite checks.
- `TestExecutorModeRemoteProvisioning` and `TestAgentctlScopedInstanceAuthentication` for materialization and real control auth.

## Results

Implemented the typed `llmproxy.Intent` launch seam, the protected capability
and owner probe, and fail-closed launch admission in
`internal/agent/runtime/lifecycle/llm_proxy_admission.go`. `agentctl` now
advertises `llm_proxy.v1`, exposes the protected binding probe, and rejects
tokenless install/revoke/tunnel calls. Mechanism A launches skip legacy
provider credential resolution, gateway auth, selected auth secrets, required
agent credentials, and executor credential uploads through
`executorOwnsAgentAuth`.

Verification:

- `(cd apps/backend && go test -tags fts5 ./internal/agent/runtime/lifecycle -run TestLLMProxyLaunchGate)`
- `(cd apps/backend && go test -tags fts5 ./internal/agentctl/server/api -run 'TestLLMProxy(ControlAdmission|TunnelAdmission|CreateInstanceAdmission)')`
- `(cd apps/backend && go test -tags fts5 ./internal/agent/runtime/agentctl -run TestLLMProxyAdmission)`

All passed. The tests cover missing capability, malformed identity, tokenless
control, successful authenticated probe, wrong owner, and protected API
rejection.
