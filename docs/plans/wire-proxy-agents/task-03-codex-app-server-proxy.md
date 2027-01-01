---
id: "03-codex-app-server-proxy"
title: "Wire native Codex app-server"
status: completed
wave: 3
depends_on:
  - "02-codex-acp-proxy"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
  - REQ-AGENTS-DURABLE-STATE-001
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.2
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.7
  - AC-AGENTS-DURABLE-STATE-001.2
  - AC-AGENTS-DURABLE-STATE-001.4
  - AC-AGENTS-DURABLE-STATE-001.6
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
  - ../../specs/agents/system-design/agent-durable-state-contract.md
---

# Task 03. Wire native Codex app-server

## Summary

Render the loopback configuration into the native app-server process env.
Qualify its durable thread state independently of the ACP adapter.

## In scope

- Add the `codex-app-server` adapter declaration. Reuse the OpenAI route
  and approved compatible gateway paths. After provider env stripping,
  set `OPENAI_BASE_URL` to the local route and `OPENAI_API_KEY` to the
  current process nonce. Use the existing native protocol transport.
- Apply `mergeCodexEphemeralAuthStore` and preserve safe portable TOML.
  Verify effective profile settings, command flags, and wrapper selectors
  cannot choose an ambient login, bypass the proxy base URL, or redirect
  auth and SQLite paths into the durable home. Typed proxy selection with
  conflicting auth or config fails during admission.
- Observe the selected `@openai/codex app-server` runtime at or above the
  candidate `0.172.0` minimum. Add proxy-safe durable state only when the
  native turn and replacement resume audit passes. Keep historical state
  pins and the existing file-copy route.

## Out of scope

- ACP gateway handshake changes and changes to Codex personal login.
- Qualifying the direct API-key durable delivery from proxy-only evidence.

## Acceptance

1. The native process uses the selected local route and nonce for
   Responses calls. The effective subprocess and its configuration carry
   zero upstream credential bytes.
2. Before enabling the proxy delivery, prove a real app-server instance
   opens and resumes a thread after process replacement, with zero upstream
   keys, `auth.json`, or nonce in `CODEX_HOME` and its SQLite files.
   Newer supported SemVer launches can pass the same inclusive gate.

## TDD evidence

- Add `TestLLMProxyCodexAppServerAdapter` for conflicting env selectors,
  effective child env, native protocol startup, and nonce replacement.
  Reuse the OpenAI versioned-path controls from Task 02.
- Extend `TestKubernetesSessionEnvironmentGatesDurableStateOnEffectiveRuntime`
  and `TestSessionStateLayoutPinnedDurableRejectsUnqualifiedCredentials`
  for app-server. Check the declared minimum, newer and below-floor
  versions, missing runtime evidence, and copied auth.
- Add `TestLLMProxyCodexAppServerQualification` using the existing native
  fixture. Assert a successful Responses turn and `thread/resume` with
  the same ID. Audit the retained and default paths, including rollouts,
  SQLite journals, portable TOML, and MCP auth state.

## Verification

### Required CI checks

Run the unit, integration, and mock subprocess cases with local fixtures.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/agent/agents ./internal/agent/runtime/lifecycle ./internal/agentctl/server/process ./internal/agentctl/server/adapter/transport/codexappserver -run 'Test(LLMProxy.*CodexAppServer|.*Codex.*State|OnlyQualifiedAgents|KubernetesSessionEnvironmentGatesDurableState|SessionStateLayoutPinnedDurable|.*AppServer)')
```

### Real-CLI evidence for activation

Route `/openai` to the local TLS fixture using the
[test-only transport setup](plan.md#qualification-evidence). If the native
app-server is unavailable, record that in **Results**, leave it unqualified
with `Qualified: false` and its existing ephemeral policy, and continue the
other work orders.

**Unavailable:** the qualification harness does not exist in this change, so
the command below is planned evidence only. It would exit successfully without
running a qualification test; do not count it as evidence until the harness
lands. The adapter remains gated.

```bash
(cd apps/backend && KANDEV_PROXY_QUALIFY=1 go test -trimpath -tags 'fts5 e2e' ./internal/agentctl/server/adapter/e2e -run '^TestLLMProxyCodexAppServerQualification$' -count=1 -v)
```

## Files likely touched

- `apps/backend/internal/agent/agents/codex_app_server.go` and
  `apps/backend/internal/agent/agents/state_spec_test.go`.
- `apps/backend/internal/agentctl/server/process/manager.go` and the
  adapter renderer from Task 02, with `llm_proxy_env_test.go`.
- `apps/backend/internal/agent/runtime/lifecycle/{state_layout_test,executor_kubernetes_agent_state_test}.go`.
- `apps/backend/internal/agentctl/server/adapter/e2e/{native_codex_test,llm_proxy_qualification_test}.go`.

## Dependencies

[Task 02](task-02-codex-acp-proxy.md).

## Risks

Older app-server configurations may select a provider or auth store before
the env base URL is read. Verify precedence with the effective launch
and filesystem output in the real-process fixture.

## Parallelism

`sequential`

## Inputs

- [Agent state matrix](../../specs/agents/system-design/agent-durable-state-contract.md#per-agent-contract-matrix).
- [Upstream Codex app-server protocol](https://github.com/openai/codex/blob/main/codex-rs/app-server/README.md).

## Results

Added the native app-server adapter declaration and local `OPENAI_BASE_URL`/nonce injection, with inherited provider selectors stripped. The proxy delivery remains unqualified for the native app-server, so older and current launches keep the existing ephemeral state policy.

### Review remediation (2026-12-06)

The native app-server adapter remains gated by the shared independent qualification check and uses the merged provider strip set. Adapter activation is not inferred from the declaration. No real native app-server binary was available for the required thread/resume audit, so `Qualified` remains false and the durable state policy is unchanged.

Verification: shared adapter runtime-eligibility tests and lifecycle qualification rejection tests. Real-CLI qualification: **not run; unqualified and gated**.
