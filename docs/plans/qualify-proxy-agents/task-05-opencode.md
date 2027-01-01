---
id: "05-opencode"
title: "Qualify the two OpenCode runtime families"
status: completed
wave: 2
depends_on:
  - "01-qualification-harness"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
  - REQ-AGENTS-DURABLE-STATE-001
  - REQ-EXECUTORS-OPENCODE-AUTH-001
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.7
  - AC-AGENTS-DURABLE-STATE-001.4
  - AC-AGENTS-DURABLE-STATE-001.6
  - AC-EXECUTORS-OPENCODE-AUTH-001.1
  - AC-EXECUTORS-OPENCODE-AUTH-001.4
  - AC-EXECUTORS-OPENCODE-AUTH-001.7
  - AC-EXECUTORS-OPENCODE-AUTH-001.9
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
  - ../../specs/agents/system-design/agent-durable-state-contract.md
  - ../../specs/executors/system-design/opencode-v2-credentials.md
---

# Task 05. Qualify the two OpenCode runtime families

## Summary

Qualify V1 and V2 as separate real CLI cases. Prove the provider overlay,
state location, and native resume for each selected family.

## In scope

- Run managed `opencode-ai acp` (V1, candidate `1.19.6`) and managed
  `@opencode/cli acp` (V2, candidate `2.4.2`). Select and record the
  observed family explicitly, including V2 without using plugin activation
  as the family signal. ACP protocol negotiation is independent of the
  selected package. The standalone PATH version is an inventory result.
- Exercise `/opencode/openai` and `/opencode/anthropic` per family. Check
  the V1 `provider.<id>.options` and V2 `providers.<id>.settings` overlays,
  provider allowlists, inline/file conflict handling and project-config
  precedence. Prove the provider and model with the real request and the
  correct versioned upstream path. In V2, exercise composition with the
  actual Kandev plugin and assert that selected proxy delivery suppresses
  the consumer OAuth bootstrap.
- Retain the candidate relocated `XDG_DATA_HOME` and resume a native ACP
  session in a fresh process of the same family. Audit SQLite, active WAL,
  auth and MCP files, both homes and XDG trees, and private config overlay
  cleanup. Prove that the XDG rule retains the session data while keeping
  auth material out of the retained directory. Treat unexpected
  provider/config data on either route as a qualification failure.
- If an incompatible schema, precedence, provider header or startup
  sequence is observed, reproduce it in the appropriate process test
  and scope the fix to the affected family and proxy path.

## Out of scope

- Cross-family session migration, new ACP protocol flags, and changes to
  V1 credential copies or the managed V2 OAuth bootstrap floor.

## Acceptance

- Each family and enabled provider path has an independent evidence
  record for both generations and complete scans. One family's result
  cannot qualify the other.
- The V2 plugin composes with the proxy-owned layer, while non-proxy
  credential bootstrapping retains its existing behavior and version
  floor. Record failed or absent evidence before activation.

## Verification

```bash
KANDEV_PROXY_QUALIFY=1 node scripts/qualify-proxy-agents.mjs --case opencode-v1
KANDEV_PROXY_QUALIFY=1 node scripts/qualify-proxy-agents.mjs --case opencode-v2
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/agent/agents ./internal/agent/managedruntime ./internal/agent/runtime/lifecycle ./internal/agentctl/server/process -run 'Test.*OpenCode' -count=1)
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/e2e/llm_proxy_qualification_test.go`
- If the real CLI exposes a failure,
  `server/process/llm_proxy_adapter{,_test}.go` and the existing OpenCode
  plugin composition tests

## Dependencies

[Task 01](task-01-qualification-harness.md).

## Risks

The config provider key and storage schema can differ by family. A V2
binary selected through the V1 path could pick an ambient provider or
silently create a new state database. Require the exact native ID and
fixture route after replacement.

## Parallelism

`sequential`

## Inputs

- [Wave 4 OpenCode work order](../wire-proxy-agents/task-05-opencode-proxy.md)
- `apps/backend/internal/agent/agents/opencode_acp.go`,
  `server/adapter/e2e/opencode_v2_migration_test.go`, and the OpenCode
  bootstrap and plugin composition tests

## Results

Both families passed independently on 2026-12-06.

- V1: `opencode-ai@1.19.6`, `/opencode/openai` and
  `/opencode/anthropic`, two streamed turns around a same-ID native load,
  retained `XDG_DATA_HOME`, and clean live/post-exit audits.
- V2: `@opencode/cli@2.4.2`, the same two routes and two-turn replacement
  matrix, retained `XDG_DATA_HOME`, and clean audits.
- The provider overlay used the V1 `options` / V2 `settings` shapes from the
  production typed adapter. The V2 case selected the real V2 runtime and
  plugin inputs, bound both declarations to the staged candidate version,
  asserted the composed child `OPENCODE_CONFIG_CONTENT` contained the V2
  provider layer and plugin entry, and waited for plugin readiness. The retained XDG data contained only the OpenCode session
  database; no auth or MCP credential store was written.
- `/opencode/anthropic` used the production `x-api-key` contract and `/v1`
  prefix; `/opencode/openai` used bearer and `/v1`.
- Activated both proxy families with independent inclusive floors. The
  ID-level declaration is derived from the family entries and reports
  qualified only when at least one family entry is qualified; launch admission
  still requires the selected family's package and floor.
- Kept `XDG_DATA_HOME` durable state gated. OpenCode keeps its MCP OAuth store
  under that directory, and the qualification does not exercise an MCP OAuth
  login or an exclusion control. Proxy delivery remains qualified.

Commands:

```bash
KANDEV_PROXY_QUALIFY=1 node scripts/qualify-proxy-agents.mjs --case opencode-v1
KANDEV_PROXY_QUALIFY=1 node scripts/qualify-proxy-agents.mjs --case opencode-v2
```
