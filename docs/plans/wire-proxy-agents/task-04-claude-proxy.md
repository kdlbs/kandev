---
id: "04-claude-proxy"
title: "Wire Claude Code"
status: completed
wave: 3
depends_on:
  - "02-codex-acp-proxy"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
  - REQ-AGENTS-DURABLE-STATE-001
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.1
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.7
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.5
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.7
  - AC-AGENTS-DURABLE-STATE-001.2
  - AC-AGENTS-DURABLE-STATE-001.4
  - AC-AGENTS-DURABLE-STATE-001.6
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
  - ../../specs/agents/system-design/agent-durable-state-contract.md
---

# Task 04. Wire Claude Code

## Summary

Connect Claude's ACP subprocess to `/anthropic` with a local bearer nonce.
Qualify the config directory for this delivery and preserve the existing
Claude setup-token path.

## In scope

- Set `ANTHROPIC_BASE_URL=http://127.0.0.1:<port>/anthropic` with no
  `/v1` suffix, and `ANTHROPIC_AUTH_TOKEN=<local process nonce>`. Strip
  inherited API keys, auth tokens, provider endpoint overrides, and
  conflicting OAuth or auth-helper settings before building child env.
- Reuse #5724's `AuthXAPIKey` and `AuthBearer` allowlist on
  `/anthropic`. Static Anthropic API keys default to `x-api-key`.
  An explicitly sanctioned bearer binding uses that enum. Hop 1 bearer
  authentication always uses the nonce. Verify the SDK appends
  `/v1/messages` and the upstream receives only its selected auth kind.
- Use the managed durable `CLAUDE_CONFIG_DIR` under the session state
  root when the proxy delivery and observed CLI qualify. Verify both
  `$CLAUDE_CONFIG_DIR/.claude.json` and the default `$HOME/.claude.json`
  along with `.credentials.json`, settings, logs, native transcripts,
  checkpoint files, and MCP auth. Audit the bundled SDK selected by
  `@agentclientprotocol/claude-agent-acp` starting at `>= 0.109.0`.
- Keep `CLAUDE_CODE_OAUTH_TOKEN` and its `SetupScript` on their existing
  ephemeral paths. Reject a mixed OAuth and explicit proxy selection for
  the same launch before materialization.

## Out of scope

- Claude consumer OAuth forwarding and managed identity/token minting.
- Granting durable eligibility to raw API-key delivery using proxy evidence.

## Acceptance

1. A real Claude Code turn reaches the proxy using the origin-only base and
   nonce. Both upstream header kinds work when bound by the registry and
   a single upstream auth header reaches the fixture.
2. Before enabling the proxy delivery, prove a real turn and replacement
   resume preserve the same conversation under durable `CLAUDE_CONFIG_DIR`,
   with zero credentials written there. The legacy setup token still runs
   its script in ephemeral auth storage under the existing managed policy.

## TDD evidence

- Add `TestLLMProxyClaudeAdapter` for actual subprocess env, rejection of
  conflicting config, and `/v1/messages` forwarding under both proxy modes.
  Reuse the broker tests for selected Anthropic auth kind and include a
  request with the wrong local header to exercise the existing Hop 1 check.
- Extend `TestDurableStateRejectsMixedClaudeCredentials` with explicit proxy
  and legacy cases. Exercise a legacy Kubernetes bootstrap with the existing
  setup script and a proxy launch with the same canary prerequisites.
- Add `TestLLMProxyClaudeQualification`. Execute a credentialed prompt,
  replace the worker process, resume the native conversation, and audit the
  durable path and any defaults reached by the CLI before setting
  `Qualified: true` for the proxy delivery.

## Verification

### Required CI checks

Run the unit, integration, and mock subprocess cases with local fixtures.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/agent/agents ./internal/agent/runtime/lifecycle ./internal/agentctl/server/process ./internal/agentctl/llmproxy ./internal/agent/llmproxy -run 'Test(LLMProxy.*(Claude|Anthropic|RouteSecurity)|DurableStateRejectsMixedClaudeCredentials|.*Kubernetes.*(Credentials|AuthSetup|AgentState)|RemoteAuthLaunchEnvironment)')
```

### Real-CLI evidence for activation

Route `/anthropic` to the local TLS fixture using the
[test-only transport setup](plan.md#qualification-evidence). If the bridge
or bundled SDK is unavailable, record that in **Results**, leave
`Qualified: false`, and continue the other work orders.

**Unavailable:** the qualification harness does not exist in this change, so
the command below is planned evidence only. It would exit successfully without
running a qualification test; do not count it as evidence until the harness
lands. The adapter remains gated.

```bash
(cd apps/backend && KANDEV_PROXY_QUALIFY=1 go test -trimpath -tags 'fts5 e2e' ./internal/agentctl/server/adapter/e2e -run '^TestLLMProxyClaudeQualification$' -count=1 -v)
```

## Files likely touched

- `apps/backend/internal/agent/agents/{claude_acp,state_spec_test}.go`.
- `apps/backend/internal/agentctl/server/process/manager.go`, the shared
  adapter renderer, and `llm_proxy_env_test.go`.
- `apps/backend/internal/agent/runtime/lifecycle/{executor_kubernetes_files,executor_kubernetes_agent_state,state_layout_test}.go`
  and the existing Kubernetes setup regressions.
- `apps/backend/internal/agent/llmproxy/{routes,broker_test,hairpin_test}.go`
  and the opt-in `llm_proxy_qualification_test.go`.

## Dependencies

[Task 02](task-02-codex-acp-proxy.md).

## Risks

Claude may select OAuth or a settings-defined auth helper in its SDK
startup. Qualify effective launch settings and check both the default
and the overridden configuration locations.

## Parallelism

`sequential`

## Inputs

- [Claude durable path and subscription-copy contract](../../specs/agents/system-design/agent-durable-state-contract.md).
- `ClaudeACP.RemoteAuth`, `ClaudeACP.StateSpec`, and the existing
  `/anthropic` entry in `internal/agent/llmproxy/routes.go`.

## Results

Added the Claude adapter with origin-only `/anthropic` base URL and per-process nonce, stripping inherited Anthropic keys, auth tokens, endpoint overrides, and OAuth selectors. The proxy delivery was not qualified against a real bundled SDK here, so `Qualified` remains false and direct API-key durable evidence is unchanged.

### Review remediation (2026-12-06)

Claude activation is gated by the same independent runtime qualification and uses the merged adapter/provider strip set before environment preparation. The durable state declaration was not expanded. No real bundled Claude SDK turn and replacement audit was available, so the proxy delivery remains unqualified.

Verification: shared adapter runtime-eligibility tests and lifecycle qualification rejection tests. Real-CLI qualification: **not run; unqualified and gated**.
