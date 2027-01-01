---
id: "07-activate-qualified-deliveries"
title: "Enable and document proven proxy and durable-state deliveries"
status: completed
wave: 3
depends_on:
  - "02-codex-acp"
  - "03-codex-app-server"
  - "04-claude-acp"
  - "05-opencode"
  - "06-omp-acp"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
  - REQ-AGENTS-DURABLE-STATE-001
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001.2
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.1
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.3
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.4
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.6
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.1
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.7
  - AC-AGENTS-DURABLE-STATE-001.2
  - AC-AGENTS-DURABLE-STATE-001.3
  - AC-AGENTS-DURABLE-STATE-001.4
  - AC-AGENTS-DURABLE-STATE-001.5
  - AC-AGENTS-DURABLE-STATE-001.6
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
  - ../../specs/agents/system-design/agent-durable-state-contract.md
---

# Task 07. Enable and document proven proxy and durable-state deliveries

## Summary

Apply the recorded results to runtime admission and state resolution. Publish
the exact support matrix in `docs/public/executors.md`.

## In scope

- Require both streamed turns, process replacement and native resume, and
  the clean audits from Tasks 02–06. Use the lowest exercised version
  that passed the entire set of enabled cases for its package or binary. Set
  `AgentProxyAdapterSpec.Qualified`, `MinRuntimeVersion`,
  `AgentStateSpec.Qualified`, and `DurableSafeDeliveries` only from that
  evidence. Use `>=` and retain the existing default-version catalogue.
- Keep Codex ACP's Phase 1A API-key and gateway state eligibility. When a
  new delivery needs a higher floor, apply it only to that delivery.
  Remove dormant direct-key candidates from any newly promoted proxy-only
  state spec so the flag cannot qualify two deliveries at once. Add
  OpenCode's state declaration only with verified `XDG_DATA_HOME` evidence.
- Pass the effective launch identity through
  `validateLLMProxyAdapterRuntime` and the state runtime check. Reuse
  `ManagedNPMRuntimeForFamily` and its matching invocation for managed
  OpenCode. Derive the ID-level `AgentProxyAdapterSpec.Qualified` returned
  by `ProxyAdapterSpecForID` from the same family declarations. OpenCode
  reports true when at least one family qualifies and false when neither
  qualifies. This tells ID-only consumers whether a qualified runtime
  exists. `validateLLMProxyAdapterRuntime` must check the selected
  family's qualification, matched package, and its own inclusive
  `MinRuntimeVersion`. Apply the same check for durable-state eligibility.
  An unqualified family, unknown family, or opaque override stays gated.
  Preserve the existing V2 auth bootstrap floor.
- OMP needs a version observed for the actual native command on the target
  worker. The current managed resolver returns empty options for OMP.
  If the OMP case passes, use the existing executor-side command preflight
  or add the smallest credential-free version probe there. Thread that
  evidence into the gate before process admission and state pinning. An
  unknown or unavailable probe remains ineligible.
- Replace the Codex-only branch in `stateCredentialDelivery` and
  `kubernetesAgentCredentialDelivery` with the same typed intent/agent
  match and proven delivery checks. Use only a validated explicit managed
  selection or its accepted persisted intent. Retain the state-plane, auth conflict,
  binary override, file credentials, and operator path checks. Check cold
  launch and any replacement or promotion that admits a new typed process.
  Preserve the generic Core intent and already-running execution paths.
- Extend the existing state, binding and runtime fixture tests. Cover
  equal, later, lower, missing, malformed, and wrong-package versions,
  cross-family evidence, wrong adapters, and missing worker capabilities.
  Test V1-only and V2-only qualification through both the ID-level lookup
  and launch validation.
  Check pinning on managed Docker-style and Kubernetes split-v1 state
  paths and retain SSH, Sprites, and ephemeral coverage. Exercise untouched
  legacy and omitted-mode profiles, explicit executor mode, subscription
  copy methods, and running/retained-session adoption. A pinned session
  keeps its state location or gets existing recovery guidance with its
  native ID intact.
- Replace the supported-adapter statement under **Managed LLM proxy
  bindings** in `docs/public/executors.md` with the qualification table.
  Limit the docs diff to that table and the statement it replaces. Show
  each agent and family with its floor, routes, worker capability, and
  state conditions. Mark unavailable rows as gated. The Settings proxy
  catalog and Copilot refresh and usage broker are sibling work.

## Out of scope

- Layout migrations, changes to stored profile defaults or existing running
  sessions, new flags, and qualification of a direct-key or OAuth delivery.

## Acceptance

- Every enabled route maps to live evidence and an inclusive floor for
  the effective runtime. ID-level qualification reflects the existence of
  a qualified family. Missing or failed cases, unknown runtime identity,
  and wrong-family evidence stay gated at launch.
- Fresh eligible managed proxy launches choose the proven state path in
  both resolvers. Compatibility tests preserve existing auth and layout
  decisions for all other requests and retain live execution evidence.
- The executor support table matches the qualified declarations and tests,
  including any remaining gated rows.

## Verification

```bash
make -C apps/backend test
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/agent/agents ./internal/agent/managedruntime ./internal/agent/remoteauth ./internal/agent/runtime/lifecycle ./internal/agentctl/server/process ./internal/agentctl/server/api -count=1)
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

Re-run each enabled row with the command in its work order. Record any
final-version differences from the original observations.

## Files likely touched

- `apps/backend/internal/agent/agents/{agent_proxy_adapter,state_spec,codex_acp,codex_app_server,claude_acp,opencode_acp,omp_acp}.go`
  and existing eligibility tests, limited to passing declarations
- `apps/backend/internal/agent/runtime/lifecycle/{llm_proxy_bindings,manager_launch,state_layout,executor_kubernetes_agent_state}.go`
  and focused admission, replacement, and state tests
- `docs/public/executors.md`

## Dependencies

Recorded results from [Codex ACP](task-02-codex-acp.md),
[app-server](task-03-codex-app-server.md), [Claude](task-04-claude-acp.md),
[OpenCode](task-05-opencode.md), and [OMP](task-06-omp-acp.md). A documented
unqualified result closes the evidence dependency for that row.

## Risks

The current state check and cold-launch check select versions differently.
Share the trusted identity and comparison rules at both boundaries. Deriving
the version from an independent catalogue entry can qualify a binary the
executor will never launch.

## Parallelism

`sequential`

## Inputs

- [Qualification matrix](plan.md#qualification-matrix)
- `TestProxyAdapterRuntimeEligibility`, `TestValidateLLMProxyAdapterRuntime`,
  `TestRemoteAuthLaunchEnvironment`, and the existing state-layout tests

## Results

Implemented on 2026-12-06 from the passing records in Tasks 02, 04, and 05.

- Activated the Codex ACP, Claude ACP, and both OpenCode proxy families. Codex
  app-server and OMP remain gated with their observed failure/evidence
  records. OMP has no evidence for the actual remote worker binary.
- Added family-aware runtime evidence (`AgentProxyRuntimeEvidence`) and
  per-family declarations. Admission now checks the effective package or
  native identity, family, and inclusive floor together. A V2 selected
  runtime cannot satisfy the V1 package or floor.
- `ProxyAdapterSpecForID("opencode-acp").Qualified` is true when either family
  is qualified; launch validation still proves the selected family.
- Replaced the Codex-only durable-state proxy branch with a typed
  intent/agent match. Newly promoted state declarations list only
  `llm_proxy`. OpenCode durable state stays gated because its MCP OAuth store
  was not qualified. Codex ACP keeps its established API-key and gateway
  eligibility.
- Removed the unconditional OMP version probe from ordinary launches. OMP
  stays ineligible for proxy and durable-state delivery until a
  credential-free probe of the actual worker binary is available.
- Cold launch now carries family, source, and observed native evidence into
  `ExecutorCreateRequest`; workspace-only preparation and promotion validate
  the same evidence.
- Added tests for equal, later, lower, missing, malformed, and wrong-package
  versions; OpenCode V1-only/V2-only and cross-family evidence; gated OMP
  evidence; unsupported adapters; typed-intent legacy behavior; Claude
  direct-key ephemeral behavior; and missing worker runtime evidence.
- Replaced the executor support statement with the qualification table in
  `docs/public/executors.md`, including the gated Codex app-server and OMP rows.

Verification:

```bash
(cd apps/backend && go test -tags fts5 ./internal/agent/agents ./internal/agent/runtime/lifecycle ./internal/agentctl/server/process)
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```
