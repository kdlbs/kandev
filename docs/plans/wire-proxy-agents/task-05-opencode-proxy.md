---
id: "05-opencode-proxy"
title: "Wire OpenCode V1 and V2"
status: completed
wave: 3
depends_on:
  - "02-codex-acp-proxy"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
  - REQ-AGENTS-DURABLE-STATE-001
  - REQ-EXECUTORS-OPENCODE-AUTH-001
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001.5
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.5
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.7
  - AC-AGENTS-DURABLE-STATE-001.2
  - AC-AGENTS-DURABLE-STATE-001.4
  - AC-AGENTS-DURABLE-STATE-001.6
  - AC-EXECUTORS-OPENCODE-AUTH-001.1
  - AC-EXECUTORS-OPENCODE-AUTH-001.4
  - AC-EXECUTORS-OPENCODE-AUTH-001.7
  - AC-EXECUTORS-OPENCODE-AUTH-001.9
  - AC-EXECUTORS-OPENCODE-AUTH-001.10
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
  - ../../specs/agents/system-design/agent-durable-state-contract.md
  - ../../specs/executors/system-design/opencode-v2-credentials.md
---

# Task 05. Wire OpenCode V1 and V2

## Summary

Create a worker-owned OpenCode config for the bound provider routes.
Place qualified conversation state in `xdg-data` and preserve the
separate personal OAuth bootstrap.

## In scope

- Add the finite `/opencode/openai` and `/opencode/anthropic` aliases to
  `ValidateRouteID`, registry entries, and bounded metric labels. Match
  and bind each route exactly. Set the fixed upstream version prefix the
  chosen package needs, including `/v1` for versionless SDK paths, in both
  egress modes. Keep gateway and vendor-main route behavior intact.
- Write a JSON `OPENCODE_CONFIG` file under the agentctl-owned
  `/run/kandev` session runtime directory, or the private ephemeral
  session runtime directory on other executors. Use an owned directory
  (`0700`), a private file (`0600`), and generation-scoped cleanup. Render
  V1 `provider.<id>.options` and V2 `providers.<id>.settings` using the
  effective package and family. Set `baseURL` to
  `http://127.0.0.1:<port>/opencode/<provider>` and `apiKey` to
  `{env:KANDEV_LLM_PROXY_NONCE}`. Export that variable only to the child.
- Prove which layer controls the final providers and model. Allow only the
  selected provider IDs in the effective config, using V1's provider
  allowlist and V2's `provider.use` policies where supported. Account for
  project or portable files and `OPENCODE_CONFIG_CONTENT`. Compose the
  existing V2 plugin fields without allowing another provider override.
  Refuse explicit proxy launch when configuration precedence is ambiguous.
  Exercise both initial model selection and any native model change.
- Declare `XDG_DATA_HOME=/var/lib/kandev/sessions/<hash>/xdg-data` for
  qualified proxy sessions, with the corresponding executor-owned path on
  managed SSH. Use the existing typed OpenCode package/family selection
  for independent V1 and V2 minimum floors. Observe the actual managed
  package and effective launch. Require observed version evidence for a
  native binary even if command construction can use a fallback version.
- Skip `provisionOpenCodeCredentials` for proxy sessions in both normal
  startup and Kubernetes refresh. Cover Local Docker's implicit V2 seeding
  as well as an explicit file or OAuth selection. Preserve V1's auth-file
  behavior and V2's existing ephemeral `opencode-credential-bootstrap.v1`
  source/destination, pending marker, and destination-owned restart.

## Out of scope

- Migrating an OAuth store to durable XDG data or proxying an OAuth account.
- General third-party provider packages or arbitrary profile-supplied URLs.

## Acceptance

1. Before enabling either family, prove its real CLI routes a turn
   through the generated config and resumes the same native ID after
   process replacement. The config contains only the nonce env reference
   and is cleaned up with the owning generation.
2. No upstream secret or nonce is stored in durable XDG data. A V2 OAuth
   launch still reaches the existing ephemeral bootstrap and can restart
   using its destination-owned store without a new controller export.
3. Unsupported runtimes, unbound providers, and conflicting higher
   priority config are refused for proxy use before a turn.

## TDD evidence

- Add `TestLLMProxyOpenCodeAdapter` for both rendered schemas, exact path
  and header, permissions, alias rejection, and cleanup. Extend
  `TestOpenCodePluginLaunchPreparesHostAndInlineConfiguration` with
  production-shaped config and provider precedence canaries.
- Extend `TestConfigureAndStartAgentProvisionsOpenCodeBeforeStart` with
  managed proxy and legacy V2 cases. Keep
  `TestOpenCodeCredentialRestartWithoutSource` and
  `TestRecoveredOpenCodeRuntimeReachesKubernetesRefresh` as controls.
- Add `TestLLMProxyOpenCodeQualification` with V1/V2 subtests. Reuse the
  real OpenCode fixtures for config resolution, provider requests, native
  history, and retained SQLite. Inspect auth files, account stores,
  caches, and SQLite WAL files in both default and XDG data directories.

## Verification

### Required CI checks

Run the unit, integration, and mock subprocess cases with local fixtures.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/agent/agents ./internal/agent/runtime/lifecycle ./internal/agentctl/server/process ./internal/agent/llmproxy ./internal/agentctl/llmproxy ./internal/agentctl/types/llmproxy -run 'Test(LLMProxy.*OpenCode|OpenCodeCredential|RecoveredOpenCodeRuntime|ConfigureAndStartAgentProvisionsOpenCode|OpenCodePluginLaunch|SessionStateLayout|LLMProxyRoute)')
```

### Real-CLI evidence for activation

Route `/opencode/openai` and `/opencode/anthropic` to the local TLS fixture
using the [test-only transport setup](plan.md#qualification-evidence).
Record the result for each family in **Results**. If a family is unavailable,
keep its proxy delivery gated and its existing ephemeral policy. Continue
the other family and adapters using their own evidence.

**Unavailable:** the qualification harness does not exist in this change, so
the command below is planned evidence only. It would exit successfully without
running a qualification test; do not count it as evidence until the harness
lands. The adapter remains gated.

```bash
(cd apps/backend && KANDEV_PROXY_QUALIFY=1 go test -trimpath -tags 'fts5 e2e' ./internal/agentctl/server/adapter/e2e -run '^TestLLMProxyOpenCodeQualification$' -count=1 -v)
```

## Files likely touched

- `apps/backend/internal/agent/agents/{opencode_acp,state_spec}.go`.
- `apps/backend/internal/agent/runtime/lifecycle/{opencode_credentials,opencode_credentials_test,manager_kubernetes_refresh,executor_kubernetes_agent_state,state_layout}.go`.
- `apps/backend/internal/agentctl/types/llmproxy/{types,url}.go` and
  `apps/backend/internal/agent/llmproxy/routes.go`.
- `apps/backend/internal/agentctl/server/process/{manager,opencode_plugin_launch,opencode_plugin_launch_test,llm_proxy_env_test}.go`,
  the shared renderer and proposed `llm_proxy_files.go`.
- `apps/backend/internal/agentctl/server/adapter/e2e/{opencode_v2_migration_test,llm_proxy_qualification_test}.go`.

## Dependencies

[Task 02](task-02-codex-acp-proxy.md).

## Risks

V2 portable and project config can differ from V1 in both schema and
precedence. Verify provider choice and retained state on real binaries.

## Parallelism

`sequential`

## Inputs

- [OpenCode V2 bootstrap](../../specs/executors/system-design/opencode-v2-credentials.md).
- [OpenCode provider and config reference](https://opencode.ai/docs/providers/), [variable substitution and provider policy](https://opencode.ai/docs/config/).
- `writeOpenCodeE2EConfig` and `writeOpenCodeV2BuiltinE2EConfig`.

## Results

Added `/opencode/openai` and `/opencode/anthropic` routes with `/v1` versioning, V1/V2 private config rendering with the nonce env reference, generation-scoped cleanup, and suppression of the OAuth credential bootstrap for proxy launches. Real V1/V2 CLI qualification was unavailable in this environment; the proxy path stays gated by runtime and adapter checks.

### Review remediation (2026-12-06)

The generated V1 config now sets `enabled_providers` and provider options; V2 sets `providers`, `provider.use`, and the same allowlist. The provider layer is also written to `OPENCODE_CONFIG_CONTENT` so the existing V2 plugin layer composes instead of being disabled. Inherited inline/file configuration and project `opencode.json`/`opencode.jsonc` provider files are rejected as conflicts. `/opencode/anthropic` now carries the `/v1` prefix for versionless `/messages` requests.

Verification: V1/V2 child-config tests, project-conflict rejection, plugin composition eligibility, and exact route prefix/URL tests. Real V1/V2 CLI qualification: **not run; unqualified and gated**.
