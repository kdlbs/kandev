---
id: "04-claude-acp"
title: "Qualify Claude ACP through the Anthropic route"
status: completed
wave: 2
depends_on:
  - "01-qualification-harness"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
  - REQ-AGENTS-DURABLE-STATE-001
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.5
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.7
  - AC-AGENTS-DURABLE-STATE-001.2
  - AC-AGENTS-DURABLE-STATE-001.4
  - AC-AGENTS-DURABLE-STATE-001.6
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
  - ../../specs/agents/system-design/agent-durable-state-contract.md
---

# Task 04. Qualify Claude ACP through the Anthropic route

## Summary

Run the published Claude bridge with its bundled SDK against the TLS
fixture. Prove Messages streaming and state reuse under `CLAUDE_CONFIG_DIR`.

## In scope

- Start with the catalogue's `@agentclientprotocol/claude-agent-acp`
  candidate (currently `0.109.0`). Record the bridge and actual SDK or
  bundled CLI version. Use the supported Node runtime.
- Exercise the prefix-only `ANTHROPIC_BASE_URL` and
  `ANTHROPIC_AUTH_TOKEN` path. Inspect the SDK's requests and Messages
  stream. Prove the fixture receives `/v1/messages` and the
  route's expected auth header, with no duplicate version segment.
  Supply synthetic inherited key, token, base URL, and OAuth selectors
  to verify precedence and suppression of the copy/setup path.
- Replace the process and resume the same ACP native session. Audit the
  configured and default Claude directories, `.claude.json`,
  `.credentials.json`, project JSONL, logs, MCP auth and any SQLite/WAL.
  Capture narrow regression evidence and fix any startup, URL, or auth
  conflict specific to the proxy path.

## Out of scope

- Activation and changes to Claude subscription auth or the direct API-key
  launch contract.

## Acceptance

- Record two streamed Messages turns around successful same-ID native
  resume and all audits, or record the first failing stage and sanitized
  evidence. The real bridge and SDK determine the observed floor.
- A proxy-specific fix preserves the existing Claude credential-method
  tests, including private file materialization for a selected copy flow.

## Verification

```bash
KANDEV_PROXY_QUALIFY=1 node scripts/qualify-proxy-agents.mjs --case claude-acp
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/agent/agents ./internal/agentctl/server/process ./internal/agentctl/server/adapter/transport/acp -run 'TestClaudeACPRemoteAuth|TestLLMProxy(ClaudeAdapter|ProcessEnvironment)|TestInitialize_' -count=1)
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/e2e/llm_proxy_qualification_test.go`
- For a demonstrated issue, the Claude branch of
  `server/process/llm_proxy_adapter{,_test}.go` or the Claude ACP dialect

## Dependencies

[Task 01](task-01-qualification-harness.md).

## Risks

The bridge's JavaScript package version does not identify the bundled
runtime by itself. A startup network dependency or persisted SDK auth
artifact leaves the row gated until the real case passes.

## Parallelism

`sequential`

## Inputs

- [Wave 4 Claude work order](../wire-proxy-agents/task-04-claude-proxy.md)
- `apps/backend/internal/agent/agents/claude_acp.go` and its auth tests

## Results

Passed on 2026-12-06 for
`@agentclientprotocol/claude-agent-acp@0.109.0` with its bundled
`@anthropic-ai/claude-agent-sdk@0.3.328` and Linux x64 SDK runtime.

- Two turns completed against `/anthropic` with the exact `/v1/messages`
  path and session-scoped title requests. The fixture received the route's
  production `x-api-key` auth header with the synthetic upstream key and no
  other credential header or Hop 1 nonce.
- The same ACP native session ID loaded on the replacement process, and the
  second provider request carried the first turn's conversation history.
- Both generations audited 5 writable roots, 35-37 files, the configured
  `CLAUDE_CONFIG_DIR`, and the default home with no credential match.
- Activated proxy-only durable state for `CLAUDE_CONFIG_DIR` at the observed
  floor. Direct `ANTHROPIC_API_KEY` and OAuth copy deliveries remain
  ephemeral.

Command:

```bash
KANDEV_PROXY_QUALIFY=1 node scripts/qualify-proxy-agents.mjs --case claude-acp
```
