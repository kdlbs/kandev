---
id: "02-codex-acp"
title: "Qualify Codex ACP through the loopback proxy"
status: completed
wave: 2
depends_on:
  - "01-qualification-harness"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
  - REQ-AGENTS-DURABLE-STATE-001
  - REQ-AGENTS-OPENAI-COMPATIBLE-PROVIDERS-002
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.7
  - AC-AGENTS-DURABLE-STATE-001.2
  - AC-AGENTS-DURABLE-STATE-001.3
  - AC-AGENTS-OPENAI-COMPATIBLE-PROVIDERS-002.1
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
  - ../../specs/agents/system-design/agent-durable-state-contract.md
  - ../../specs/agents/system-design/openai-compatible-providers.md
---

# Task 02. Qualify Codex ACP through the loopback proxy

## Summary

Exercise the managed bridge and bundled Codex with the production gateway
handshake. Prove the proxy delivery separately from Phase 1A's direct
API-key and ACP gateway controls.

## In scope

- Run the managed `@agentclientprotocol/codex-acp` bridge starting at the
  catalogue candidate (currently `2.12.1`). Record the bridge and bundled
  Codex versions and packaging provenance for each case.
- Assert gateway capability and `authenticate(gateway)` after initialization.
  Test `/openai` and a registered gateway case. Verify Responses streaming
  and the actual path and header with exactly one provider `/v1` or the
  gateway's registered prefix. Include accepted and conflicting config
  precedence plus the existing `CODEX_PATH` rejection.
- Resume the original ACP session on a replacement process with retained
  `CODEX_HOME` and the real ephemeral TOML overlay. Audit rollouts,
  `auth.json`, `config.toml`, SQLite/WAL, home, debug logs and MCP stores.
  Check that gateway auth metadata stays out of persisted diagnostics.
- Capture any observed startup, path, header, or persistence failure in a
  focused regression. Make the smallest typed-proxy correction and rerun
  the real case and the legacy gateway handshake.

## Out of scope

- Admission or state qualification changes. Native app-server belongs to
  Task 03.

## Acceptance

- Both candidate routes complete two streamed turns around same-ID native
  resume with fresh nonce and clean scans, or the record identifies the
  exact failing stage and route. The managed package and bundled binary
  used in every passing case are recorded.
- Record the existing gateway handshake controls separately from the
  proxy proof. Phase 1A direct deliveries remain eligible under their
  original contract.

## Verification

```bash
KANDEV_PROXY_QUALIFY=1 node scripts/qualify-proxy-agents.mjs --case codex-acp
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/agentctl/server/process ./internal/agentctl/server/adapter/transport/acp -run 'TestLLMProxy(CodexACPAdapter|LegacyCoreIntentKeepsGenericEnv)|TestInitialize_.*Gateway' -count=1)
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/e2e/llm_proxy_qualification_test.go`
- If the live case requires a fix, `server/process/llm_proxy_adapter{,_test}.go`
  or the ACP gateway path and its existing regression tests

## Dependencies

[Task 01](task-01-qualification-harness.md).

## Risks

A successful gateway handshake can precede a wrong Responses URL or auth
store write. The full stream, replacement, and debug-enabled scan determine
the outcome. The bundled Codex patch can change independently of the bridge.

## Parallelism

`sequential`

## Inputs

- [Wave 4 Codex ACP work order](../wire-proxy-agents/task-02-codex-acp-proxy.md)
- `apps/backend/internal/agent/agents/codex_acp.go` and
  `scripts/qualify-codex-acp-auth.mjs`

## Results

Passed on 2026-12-06 for the catalogue candidate
`@agentclientprotocol/codex-acp@2.12.1` with bundled Codex
`codex-cli 0.172.0` (from `@openai/codex@0.172.0`).

- `/openai` and `/gateway/qualification` each completed two streamed
  Responses turns around a same-ID ACP `session/load` replacement.
- The replacement provider request carried the first-turn native history.
  The fixture received exactly `/v1/responses` with the generation-scoped
  synthetic upstream key and no Hop 1 nonce. The registered gateway case
  preserved its `/qualification-gateway` base path.
- Every generation audited 5 writable roots, 112-114 files, and 6 SQLite
  stores at the live and post-exit stages with no credential match.
- The first run found a real leak: Codex persisted the process nonce in
  `CODEX_HOME/shell_snapshots/*.sh`. The typed adapter keeps the Codex ACP
  nonce in ACP gateway metadata only, and the agentctl launch writes a Codex
  `shell_environment_policy` that excludes `CODEX_ACP_PROVIDER_HEADER_*` and
  provider credentials from shell snapshots.
- The harness now captures the actual first and replacement nonces from the
  manager seam. It asserts both stay out of the child environment, upstream
  requests, and every audited store; rejects the first nonce while the
  replacement proxy is still live; and removes the first home before the
  replacement starts. A seeded native-metadata leak control must fail.
- `node scripts/qualify-codex-acp-auth.mjs` still passed its gateway,
  ephemeral API-key, and deliberate unsafe API-key control scenarios.

Command:

```bash
KANDEV_PROXY_QUALIFY=1 node scripts/qualify-proxy-agents.mjs --case codex-acp
```
