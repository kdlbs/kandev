---
id: "02-codex-acp-proxy"
title: "Wire Codex ACP through the authenticated gateway"
status: completed
wave: 2
depends_on:
  - "01-managed-proxy-lifecycle"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
  - REQ-AGENTS-DURABLE-STATE-001
  - REQ-AGENTS-OPENAI-COMPATIBLE-PROVIDERS-002
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.2
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.3
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.6
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.1
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.2
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.5
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.7
  - AC-AGENTS-DURABLE-STATE-001.3
  - AC-AGENTS-DURABLE-STATE-001.5
  - AC-AGENTS-DURABLE-STATE-001.6
  - AC-AGENTS-OPENAI-COMPATIBLE-PROVIDERS-002.1
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
  - ../../specs/agents/system-design/agent-durable-state-contract.md
  - ../../specs/agents/system-design/openai-compatible-providers.md
---

# Task 02. Wire Codex ACP through the authenticated gateway

## Summary

Deliver the first profile-selected Mechanism A adapter through Codex ACP.
Establish the adapter contract and ordinary static-key selection that the
other agents can reuse.

## In scope

- Add the optional `AgentProxyAdapterSpec` and closed adapter ID on
  `llmproxy.Intent`. Negotiate `llm_proxy.v1` and the additive adapter
  capability from the actual instance before install. Bind only the agent
  resolved from the authorized profile and validate that the worker accepted
  its expected adapter intent. Core-only helpers continue accepting existing
  callers with no adapter ID. Declare each adapter's credential and base-URL
  keys in its spec. Use them with `remoteauth.ProviderEnvKeys` in
  `agentProviderEnvKeysForChild` for every managed proxy request, including
  refresh with missing or partial keys. For Codex, cover both
  `OPENAI_API_KEY` and `CODEX_API_KEY` as well as `OPENAI_BASE_URL`.
- Implement `llm_proxy_bindings` for ordinary static secret IDs. Parse in
  `internal/agent/remoteauth` and reuse shape and route validation at
  profile save, `ValidateCredentialAdmission`, and lifecycle launch. Wire
  `task_agent_executor_compatibility.go` and
  `validateAutomationRemoteCredentials` to validate the effective
  selection using metadata. Keep validation for unrelated environment
  definitions. Use a bounded schema and reject unknown fields, modes,
  routes, and duplicate selections. Verify unrelated profile updates
  preserve the binding and an explicit empty map clears it. Validate
  stored profiles again when dynamic routing or cold resume chooses the
  actual agent. Accept only server route IDs and applicable
  auth kinds. Keep the legacy OpenAI-compatible provider contract for
  launches without this selection. Document this opt-in and its upgrade
  behavior in `docs/public/executors.md`.
- The existing Settings serializer copies `baseConfig`, so switching to
  `executor` or adding conflicting legacy credentials can send the saved
  `llm_proxy_bindings` back. Return a bounded validation error naming that
  field and tell the operator to set `config.llm_proxy_bindings` to the
  string `"{}"` via the executor profile API, then retry. Preserve that
  message in the HTTP response and the WebSocket validation response.
  The WebSocket handler currently emits only the generic invalid-config
  sentinel. The existing Settings error display handles the HTTP message.
- Build local `acpprovider.BuildGatewayAuth` after `BeginProcess` and before
  creating the ACP adapter. Inject only a bearer nonce in the gateway
  headers with base `http://127.0.0.1:<port>/openai` or
  `/gateway/<admin-id>`. Reuse the advertised gateway method and require
  successful `authenticate(gateway)` before native create or load. Create
  this config in memory for the adapter only. Audit and redact ACP error
  and trace output. Track the per-process data using the existing generation
  lifecycle. Ensure loopback bypasses inherited HTTP proxy settings in the
  child. Verify startup logs, the installer env, and terminal and tracker
  env stay free of the nonce.
- Make the builtin OpenAI target use `/v1` for versionless SDK paths.
  Preserve already versioned paths, registry-registered gateway prefixes,
  and the Core URL containment checks in both egress modes. Keep upstream
  routing in the registry and local endpoint construction in the worker.
- Reuse `mergeCodexEphemeralAuthStore` and existing state materializers to
  preserve safe portable settings and enforce the ephemeral store. Audit
  provider selectors and credential-bearing overlays. Add the separate
  proxy-safe delivery only after the actual bundled CLI turn and resume
  prove it. Use inclusive floors for both the ACP package and bundled CLI.

## Out of scope

- Native Codex app-server, generic passthrough, and protected handles.
- Changing behavior for existing Codex custom endpoints or copied auth files.

## Acceptance

1. An explicitly configured managed Codex ACP launch reaches an approved
   upstream via the local gateway without exposing the upstream key to
   agentctl config, ACP params, or agent env. Gateway rejection and
   incompatible helpers fail before native creation.
2. Before enabling the proxy delivery, prove the real ACP package and
   bundled CLI complete a turn and resume the same ID after replacement.
   The audit finds no `auth.json`, gateway credential, or nonce in
   durable `CODEX_HOME` at any checkpoint.
3. Existing direct gateway and OAuth file paths retain their behavior.
   The proxy qualifier denies unsupported runtime, opaque launcher and
   auth conflicts. A valid newer SemVer remains eligible.

## TDD evidence

- Extend `TestInitialize_SendsGatewayAuthenticateAfterInitialize` and
  `TestInitialize_GatewayAuthFailureAbortsConnection` with the worker-built
  overlay. Add `TestLLMProxyCodexACPAdapter` for env, reuse of ACP handshake
  on resume, and start/exit cleanup.
- Add `TestLLMProxyProfileBinding` for create/update and admission through
  the real profile service, including omitted mode, route rejection, and the
  existing ordinary launch path. Exercise an update shaped like the
  Settings save with the saved binding and a conflicting auth choice.
  Assert useful recovery text on HTTP and WebSocket and a successful
  save after explicitly clearing the binding. Extend
  `TestLLMProxyLaunchGate` with a Phase 3 Core-only helper and a new helper
  accepting the binding.
- Extend direct and hairpin route coverage with live SDK request shapes,
  versioned and unversioned paths, and an operator-registered gateway.
  Add the real `TestLLMProxyCodexACPQualification` with the lifecycle and
  filesystem evidence in the plan. Reuse observations from the Phase 1A
  script while using inclusive SemVer checks in the new test.

## Verification

### Required CI checks

Run the unit, integration, and mock subprocess cases with local fixtures.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/agent/agents ./internal/agent/remoteauth ./internal/agent/runtime/lifecycle ./internal/backendapp ./internal/task/service ./internal/task/handlers -run 'Test(LLMProxy|ProxyBinding|.*Codex.*State|ResolveDynamicLaunchExecution|TaskAgentExecutorCompatibility|.*ExecutorProfile.*Auth)')
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/agentctl/server/process ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/api ./internal/agent/llmproxy ./internal/agentctl/llmproxy ./internal/agentctl/types/llmproxy ./internal/common/acpprovider -run 'Test(LLMProxy|JoinUpstreamURL|Initialize_.*Gateway|BuildGatewayAuth)')
node scripts/validate-public-docs.mjs
```

### Real-CLI evidence for activation

Route `/openai` to the local TLS fixture using the
[test-only transport setup](plan.md#qualification-evidence). If the ACP
package or bundled Codex CLI is unavailable, record the reason in **Results**
and leave the new proxy delivery gated. Keep the Phase 1A qualifications
and proceed with the shared contract and the other adapter work.

**Unavailable:** the qualification harness does not exist in this change, so
the command below is planned evidence only. It would exit successfully without
running a qualification test; do not count it as evidence until the harness
lands. The adapter remains gated.

```bash
(cd apps/backend && KANDEV_PROXY_QUALIFY=1 go test -trimpath -tags 'fts5 e2e' ./internal/agentctl/server/adapter/e2e -run '^TestLLMProxyCodexACPQualification$' -count=1 -v)
```

## Files likely touched

- `apps/backend/internal/agent/agents/{state_spec,codex_acp}.go` and
  proposed `agent_proxy_adapter.go`.
- `apps/backend/internal/agent/remoteauth/admission.go` and proposed
  `proxy_bindings.go` with validation tests.
- `apps/backend/internal/agent/runtime/lifecycle/{llm_proxy_admission,llm_proxy_broker,manager_launch,automation_credential_environment}.go`,
  `apps/backend/internal/backendapp/{llm_proxy_wiring,task_agent_executor_compatibility}.go`, and
  `apps/backend/internal/task/service/{executor_profile_auth_mode,service_resources}.go`.
- `apps/backend/internal/task/handlers/executor_profile_handlers.go` and
  profile save error regressions.
- `apps/backend/internal/agentctl/types/llmproxy/{types,url}.go`,
  `apps/backend/internal/agent/llmproxy/{routes,tunnel}.go`,
  `apps/backend/internal/agentctl/llmproxy/direct.go`, and
  `apps/backend/internal/agentctl/server/api/identity.go`.
- `apps/backend/internal/agentctl/server/process/{manager,llm_proxy_env_test}.go`,
  `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_provider_gateway_test.go`,
  and proposed `apps/backend/internal/agentctl/server/adapter/e2e/llm_proxy_qualification_test.go`.
- `docs/public/executors.md`.

## Dependencies

[Task 01](task-01-managed-proxy-lifecycle.md).

## Risks

The existing Phase 1A script proves auth setup on the baseline package. A
successful proxied prompt and replacement resume are separate evidence.
The existing Core helper can advertise proxy transport while lacking the ACP
adapter needed to use it.

## Parallelism

`sequential`

## Inputs

- [Activation and adapter matrix](plan.md#render-adapters-inside-agentctl).
- [Existing gateway contract](../../specs/agents/system-design/openai-compatible-providers.md).
- [Phase 1A qualification script](../../../scripts/qualify-codex-acp-auth.mjs).

## Results

Added the closed `AgentProxyAdapterSpec` contract and adapter ID on `llmproxy.Intent`, `llm_proxy_bindings` parsing/validation, lifecycle intent derivation, Codex ACP gateway rendering, adapter capability admission, `/v1` route versioning, and public documentation. Real bundled-CLI qualification was not available in this environment, so no new delivery flag was enabled beyond the existing Codex ACP gateway qualification.

### Review remediation (2026-12-06)

Proxy-only profiles now pass remote compatibility admission without a RemoteAuth catalog route: the selected binding becomes the credential route, its secret or protected handle is checked against metadata, unrelated environment bindings are still resolved, and OMP is covered without a catalog entry. The normal cold launch resolves and owner-binds the intent before legacy reveal or preparation. Adapter activation requires independent `Qualified` metadata and an observed runtime at or above the declared floor; the Codex ACP adapter remains unqualified in this build because no real bundled-CLI proxied turn and replacement audit was available. Existing Core intents with an empty adapter keep the generic endpoint/nonce environment contract.

Verification: remote compatibility tests for ordinary, protected, and OMP proxy-only profiles; lifecycle owner/canary tests; process legacy-intent and adapter rendering tests. Real-CLI qualification: **not run; unqualified and gated**.
