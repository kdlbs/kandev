---
id: "06-omp-proxy"
title: "Wire OMP"
status: completed
wave: 4
depends_on:
  - "02-codex-acp-proxy"
  - "05-opencode-proxy"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
  - REQ-AGENTS-DURABLE-STATE-001
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001.5
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.7
  - AC-AGENTS-DURABLE-STATE-001.2
  - AC-AGENTS-DURABLE-STATE-001.4
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
  - ../../specs/agents/system-design/agent-durable-state-contract.md
---

# Task 06. Wire OMP

## Summary

Give `omp acp` a per-process `models.yml` for the bound loopback providers.
Qualify native conversation storage separately from config and protect the
existing credential-free update check.

## In scope

- Add the OMP adapter declaration for the bound OpenAI and Anthropic
  provider shapes. Use the explicit proxy selector from Task 02. Render
  exactly the configured provider entries with loopback `baseUrl` and
  `apiKey: KANDEV_LLM_PROXY_NONCE`. Require a nonempty nonce at spawn,
  because OMP can treat an unresolved variable name as a literal key.
  Check which local request header each chosen API dialect sends and how
  it appends API paths.
- `OmpACP.RemoteAuth()` returns nil. `remoteauth.ProviderEnvKeys` still
  supplies OMP's existing alias list. Declare the additional credential
  keys and base-URL variables in `AgentProxyAdapterSpec`. Check the
  `StateSpec` keys, including `META_API_KEY`, and the selected CLI's
  endpoint and auth-broker variables. Apply the merged set through
  `agentProviderEnvKeysForChild` on managed proxy create and refresh, even
  with an empty or partial request list. Strip those values before
  injecting the local nonce and provider config.
- Use the Task 05 generation-owned file staging and cleanup. Start with
  OMP's default-profile config lookup: use a private, per-process
  `PI_CONFIG_DIR` under the managed home so `getAgentDir()/models.yml`
  is ephemeral. Keep `PI_CODING_AGENT_DIR` at its default for this path.
  Reuse the private state materializer to create
  `/var/lib/kandev/sessions/<hash>/omp` before start. Test OMP's native
  XDG split with `XDG_DATA_HOME` at that directory's parent so its
  `omp/sessions` data path lands within the owned state directory.
  Use the corresponding executor-owned root on managed SSH. Confirm that
  ACP creation, listing and loading resolve the same files after replacement.
- Qualify the actual remote `omp` binary with a bounded, credential-free
  `--version` probe from the launch PATH before it can qualify for
  durable state. Reuse the command observation pattern from
  `server/utility/runtime_observation.go`. Use the same binary identity
  at start. Record the first supporting version as an inclusive floor.
  Check explicit `OMP_PROFILE`, `PI_PROFILE`, `PI_CONFIG_DIR` and
  state overrides, project settings, and provider or auth-store discovery.
  Gate the proxy route on a verified config/data split and safe auth
  storage, including `agent.db`, which can follow the XDG data root.
- Keep `omp update --check` on its existing native-update context.
  Run it without the session nonce, generated route config, or provider
  keys. Preserve existing non-proxy OMP behavior.

## Out of scope

- OMP named-profile qualification, interactive OAuth or auth-broker
  delegation, and expanding the set of third-party routes.

## Acceptance

1. `omp acp` reads an ephemeral `models.yml` with an indirect key,
   reaches only the bound provider routes for the selected models, and
   resumes the same native conversation under the private `omp` state
   directory after process replacement.
2. Before enabling the proxy delivery, prove the real runtime writes zero
   upstream keys and nonces to durable state or logs. Below-floor, unknown,
   and incompatible CLI or profile selections stay outside the proxy and
   durable state rollout.
3. The native update command receives no proxy or provider credentials.

## TDD evidence

- Add `TestLLMProxyOMPAdapter` for two configured providers, the indirect
  key, missing nonce refusal, env override, and process-exit cleanup.
  Include two session generations that use distinct config paths. Seed
  ambient OMP keys and endpoint variables on launch and refresh with an
  empty request strip list. Assert the child receives the generated
  config and nonce, with the ambient values absent.
- Add `TestLLMProxyOMPRuntimeFloor` with an executor-native binary fixture
  and below/equal/higher, missing, and changed binary evidence. Verify
  the credential-free probe and the final child use the same executable.
- Extend `TestOmpUpdateCheckFoldedEnvMatchesUpstream` and the native-check
  runner coverage to show proxy env and the generated config are isolated
  even after a proxy launch. Add real `TestLLMProxyOMPQualification` for
  provider request, native ACP session list/load and resume, and filesystem
  audit of the effective config, XDG data, cache, default auth paths, and
  SQLite journals.

## Verification

### Required CI checks

Run the unit, integration, and mock subprocess cases with local fixtures.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/agent/agents ./internal/agent/runtime/lifecycle ./internal/agent/settings/controller ./internal/agentctl/server/process ./internal/agentctl/server/utility -run 'Test(LLMProxy.*OMP|OmpUpdateCheck|ParseOmpUpdateCheck|NativeCheckRunner|SessionStateLayout)')
```

### Real-CLI evidence for activation

Route the bound OpenAI and Anthropic routes to the local TLS fixture
using the [test-only transport setup](plan.md#qualification-evidence).
If `omp` is missing, record the command and reason in **Results**.
Keep `Qualified: false`, the proxy adapter gated, and legacy state
ephemeral. Continue Wave 4 with the adapters that can be qualified.

**Unavailable:** the qualification harness does not exist in this change, so
the command below is planned evidence only. It would exit successfully without
running a qualification test; do not count it as evidence until the harness
lands. The adapter remains gated.

```bash
(cd apps/backend && KANDEV_PROXY_QUALIFY=1 go test -trimpath -tags 'fts5 e2e' ./internal/agentctl/server/adapter/e2e -run '^TestLLMProxyOMPQualification$' -count=1 -v)
```

## Files likely touched

- `apps/backend/internal/agent/agents/{omp_acp,omp_update_check_env_test,state_spec_test}.go`.
- `apps/backend/internal/agent/runtime/lifecycle/{executor_agent_auth_mode,state_layout,executor_kubernetes_agent_state,durable_state_ssh}.go`
  and the native-runtime qualification test for OMP.
- The Task 02 renderer, Task 05 file materializer, and
  `apps/backend/internal/agentctl/server/process/llm_proxy_env_test.go`.
- `apps/backend/internal/agentctl/server/adapter/e2e/llm_proxy_qualification_test.go`.

## Dependencies

[Task 02](task-02-codex-acp-proxy.md) and
[Task 05](task-05-opencode-proxy.md).

## Risks

Placing `models.yml` in the durable agent directory would defeat its
process lifetime. The split in current upstream source is a candidate.
Keep this adapter disabled if the selected binary uses its own profile or
data paths, stores credential material in `agent.db`, or fails native
replacement resume. [OMP models contract](https://github.com/can1357/oh-my-pi/blob/main/docs/models.md),
[directory implementation](https://github.com/can1357/oh-my-pi/blob/main/packages/utils/src/dirs.ts)

## Parallelism

`sequential`

## Inputs

- [Agent state matrix](../../specs/agents/system-design/agent-durable-state-contract.md#per-agent-contract-matrix).
- [OMP native update context](../../specs/agents/system-design/runtime-native-update-check-omp-context.md).
- `OmpACP.StateSpec`, `ompUpdateCheckContext`, and the default
  version-observation command on agentctl.

## Results

Added the OMP adapter with a private per-process `PI_CONFIG_DIR`/`models.yml`, indirect nonce key, and inherited OMP provider/env stripping. No real `omp` binary was available for qualification, so durable state remains unqualified and the native update-check path is untouched.

### Review remediation (2026-12-06)

OMP config now uses a private home-relative `PI_CONFIG_DIR` name and stages `models.yml` at the real CLI lookup path, `getAgentDir()/models.yml`, while `PI_CODING_AGENT_DIR` is removed from the child. `XDG_DATA_HOME` is pointed at the managed state parent and its `omp` directory is created so session data stays independent of the ephemeral config. The test reads the actual lookup path rather than the previous wrong absolute path.

Verification: OMP adapter path, cleanup, nonce-indirection, state/XDG environment, and inherited-provider rejection tests. Real `omp` binary qualification: **not run; unqualified and gated**.
