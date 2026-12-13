---
id: "02-qualify-agent-state"
title: "Qualify additional agent state declarations"
status: in_progress
wave: 2
depends_on:
  - "01-pin-session-state-layout"
plan: "plan.md"
requirements:
  - REQ-AGENTS-DURABLE-STATE-001
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001
acceptance_criteria:
  - AC-AGENTS-DURABLE-STATE-001.1
  - AC-AGENTS-DURABLE-STATE-001.2
  - AC-AGENTS-DURABLE-STATE-001.4
  - AC-AGENTS-DURABLE-STATE-001.5
  - AC-AGENTS-DURABLE-STATE-001.6
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001.5
system_design:
  - ../../specs/agents/system-design/agent-durable-state-contract.md
  - ../../specs/executors/system-design/remote-agent-credentials.md
---

# Task 02. Qualify additional agent state declarations

## Summary

Each agent opts in for a proven credential delivery and runtime. Kubernetes
uses the shared resolver with its existing `split-v1` storage boundary.

## In scope

- Generalize `kubernetesResolveAgentState` and the config overlay. Move
  agent-specific credential keys, conflicting auth, state selectors, and
  command evidence into the optional agent contract. Keep executor-specific
  overrides, storage, and credential materialization at the executor boundary.
  Classify file methods and credential setup scripts as incompatible with
  durable state, even in the presence of a qualified key. Copilot and OMP
  currently return nil from `RemoteAuth()`. Use their explicitly resolved
  profile env in this phase.
- Check the final command and agent env, including profile flags, wrappers,
  and template overrides. Accept only the supported agent protocol and a
  proven version at or above `MinRuntimeVersion`. Reuse
  `ManagedNPMRuntimeSpec.MatchRuntimeCommand` for managed commands.
  For Cursor and OMP, probe the same executable from the remote launch
  `PATH` with a bounded, credential-free version command. Validate the
  process identity across probe and start. Unknown command
  provenance, invalid versions, passthrough, and conflicting selectors use
  the ephemeral policy on a fresh session. Retain the package defaults.
- Preserve `mergeCodexEphemeralAuthStore` and the Phase 1A gateway route.
  Use the same TOML merge for the native app-server protocol. Read retained
  configuration first. On first materialization, use only a qualified
  portable configuration with credential-bearing artifacts excluded.
  Treat `CODEX_SQLITE_HOME` and CLI overrides of the auth-store setting as
  additional selectors. Configuration validation and write errors block
  the durable launch.
- Use the concrete `ExecutionProfileID` from `resolveDynamicLaunchExecution`.
  Verify that routing uses the target's credential and state declaration.
  `dynamic`, `custom-acp`, `pi-acp`, and other undeclared agents carry
  no independent durable-state declaration. Preserve Pi credential merging
  and its bundle handling.

| Agent and effective command | Eligible direct credential | Qualification evidence required |
| --- | --- | --- |
| `claude-acp`, `@agentclientprotocol/claude-agent-acp` | `ANTHROPIC_API_KEY` | Check `CLAUDE_CONFIG_DIR` with the actual bundled SDK. Audit `$CLAUDE_CONFIG_DIR/.claude.json`, `.credentials.json`, and MCP env/OAuth stores. With `CLAUDE_CODE_OAUTH_TOKEN`, run the existing `SetupScript` only with ephemeral HOME and config paths. |
| `codex-app-server`, `@openai/codex app-server` | `OPENAI_API_KEY` | Observe native app-server thread resume after replacement with the same `CODEX_HOME` and `cli_auth_credentials_store = "ephemeral"`. Check `auth.json`, the TOML config, rollout files, SQLite, and MCP OAuth stores. |
| `copilot-acp`, `@github/copilot --acp` | `COPILOT_GITHUB_TOKEN` | Audit the relocated `COPILOT_HOME` and default `~/.copilot`. Test `--config-dir` overrides and ambient login. Reject Git `GH_TOKEN` or `GITHUB_TOKEN` as qualification evidence. |
| `cursor-acp`, `cursor-agent acp` | `CURSOR_API_KEY` | Prove `CURSOR_CONFIG_DIR` on the remote platform. Audit that directory, default `~/.cursor`, and observed MCP OAuth storage. Account-token smoke coverage does not exercise API-key delivery. |
| `omp-acp`, `omp acp` | Proven provider API-key env delivery | Prove `PI_CODING_AGENT_DIR` for the effective OMP configuration. Test `OMP_PROFILE`, `PI_PROFILE`, and `PI_CONFIG_DIR` overrides. Exclude stored `/login` OAuth and paths that can write OAuth to the durable directory. Preserve credential-free update checks. |

For each agent, start in an isolated Linux environment with a clean HOME
and no ambient login. Pass only the candidate credential by env. Complete
a turn, restart the process, and resume the same native conversation.
Repeat the filesystem audit after creation, turn, shutdown, and resume.
Inspect both the relocated and default directories. Check config and auth
files, SQLite and WAL files, and MCP OAuth artifacts. Use a known canary
where an existing provider test endpoint accepts it. Otherwise use a
disposable test credential through process env. Record the observed
versions, delivery, path and permission checks, and redacted results.
Keep an agent ephemeral if any qualification evidence is missing.

## Out of scope

- Proxy adapters, new subscription credential flows, and enterprise token
  types or refresh.
- Provisioning the private state plane on other executors.

## Acceptance

1. Each enabled declaration has observed runtime and filesystem evidence.
   An equal or newer SemVer qualifies. Below-floor, unknown, and mismatched
   runtimes use the fallback on a new session.
2. Kubernetes uses the shared contract on `split-v1` and keeps existing
   Codex API-key/gateway state. Explicit overrides, mixed auth, and
   credential-bearing bundles cannot enter the durable plane.
3. Routed sessions use the target agent's contract. Undeclared agents
   retain existing behavior. Claude's OAuth setup and other covered copy
   flows stay off durable state.

## Verification

Extend `state_spec_test.go`, `executor_kubernetes_agent_state_test.go`,
and `event_handlers_workflow_dynamic_profile_test.go`. Add Linux
`TestAgentStateQualification` in the lifecycle package. Use the Phase 1A
qualification script and `cursor_native_smoke_test.go` as fixture patterns.
The live command requires the actual executables and disposable credentials
for the exercised env routes. With the opt-in set, fail on missing inputs.
A matrix row that skips does not establish a floor.

```bash
(cd apps/backend && go test -trimpath ./internal/agent/agents ./internal/agent/remoteauth -count=1)
(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle ./internal/orchestrator -run 'Test(AgentStateSpec|Kubernetes.*(State|Config)|ResolveDynamicLaunchExecution|DynamicLaunchAgentState|SSHRemoteAgentEnvForwardsPiRemoteAuthKeys)' -count=1 -v)
(cd apps/backend && KANDEV_DURABLE_STATE_QUALIFY=1 go test -trimpath ./internal/agent/runtime/lifecycle -run '^TestAgentStateQualification$' -count=1 -v)
```

## Files likely touched

- `apps/backend/internal/agent/agents/{state_spec,codex_acp,codex_app_server,claude_acp,copilot_acp,cursor_acp,omp_acp}.go`.
- `apps/backend/internal/agent/runtime/lifecycle/{executor_kubernetes_agent_state,executor_kubernetes_session_env}.go`
  and a shared state resolver in the same package.
- `apps/backend/internal/orchestrator/event_handlers_workflow_dynamic_profile_test.go`
  and focused qualification tests.

## Dependencies

[Task 01](task-01-pin-session-state-layout.md).

## Risks

Cursor's existing smoke fixture uses an account token on macOS. OMP profile
selectors can redirect its store. Qualify the actual Linux launch and version.

## Parallelism

`sequential`

## Inputs

- [Agent state contract](../../specs/agents/system-design/agent-durable-state-contract.md#per-agent-contract-matrix).
- [Phase 1A qualification script](../../../scripts/qualify-codex-acp-auth.mjs).
- [Pi remote credentials](../../specs/agents/system-design/pi-remote-auth.md).

## Results

Implemented.

- `AgentStateSpec` now carries the credential env routes for an agent and
  classifies API-key versus gateway delivery from the resolved launch env.
- `claude-acp`, `codex-app-server`, `copilot-acp`, `cursor-acp`, and `omp-acp`
  declare their native state directory and env selector. `codex-acp` keeps its
  Phase 1A declaration and now names `OPENAI_API_KEY`/`CODEX_API_KEY` as its
  direct key routes.
- The runtime floor is inclusive SemVer. Managed npm agents still use
  `MatchRuntimeCommand`; a declaration without a managed package requires an
  observed native version, and an unknown version falls back to ephemeral.
- The Kubernetes resolver accepts ACP and Codex app-server protocols, uses the
  shared credential delivery classification, and imports a durable session pin
  before consulting historical `executors_running` metadata.
- File credential methods, mixed OAuth/API-key delivery, binary overrides,
  wrapper/template env overrides, passthrough launches, and undeclared agents
  keep ephemeral storage.
- `AgentStateSpec.Qualified` gates a declaration on recorded evidence. Phase 1A
  Codex ACP remains the only qualified route; the new Phase 1B declarations
  stay ineligible until a credentialed turn, filesystem audit, and
  process-replacement resume prove them.
- Runtime qualification now requires a non-empty inclusive SemVer floor; an
  absent floor never qualifies.

Verification:

- `(cd apps/backend && go test -trimpath ./internal/agent/agents -count=1)` passed.
- `(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run 'TestKubernetes' -count=1)` passed.
- `TestAgentStateQualification` is present as an opt-in evidence harness with
  `KANDEV_DURABLE_STATE_QUALIFY=1`; it does not qualify a declaration by
  itself. The live credentialed turn, filesystem audit, and resume matrix was
  not run in this workspace, so the new declarations remain gated off.
