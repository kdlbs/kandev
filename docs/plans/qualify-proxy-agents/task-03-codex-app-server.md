---
id: "03-codex-app-server"
title: "Qualify the native Codex app-server"
status: completed
wave: 2
depends_on:
  - "01-qualification-harness"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
  - REQ-AGENTS-DURABLE-STATE-001
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.7
  - AC-AGENTS-DURABLE-STATE-001.2
  - AC-AGENTS-DURABLE-STATE-001.4
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
  - ../../specs/agents/system-design/agent-durable-state-contract.md
---

# Task 03. Qualify the native Codex app-server

## Summary

Exercise the managed `@openai/codex app-server` command with the native
adapter. Authenticate through its loopback URL and follow the same thread
across a process replacement.

## In scope

- Start with the catalogue's `0.172.0` candidate and record the actual
  installed CLI version. The host's `0.167.0` is below the candidate
  floor. Use app-server initialization and the production
  `OPENAI_BASE_URL`/nonce injection for `/openai` and a registered gateway.
- Use `thread/start` and `turn/start` for the first streamed turn. In the
  replacement, prove that `thread/list` can see the saved thread, resume
  it via `thread/resume`, and finish a second turn on the same thread.
  Audit the retained `CODEX_HOME`, TOML merge, rollout and SQLite/journal
  state, default home, auth stores, and logs.
- Probe inherited credential and base URL precedence and supported profile
  config. Fix only an observed proxy incompatibility and add a focused
  regression. Preserve the existing native launch when the proxy is absent.

## Out of scope

- UI, the native app-server feature flag, and qualification or state
  activation.

## Acceptance

- Record independent native-app-server evidence for auth, exact upstream
  path, streaming, thread identity after replacement, and both-generation
  filesystem scans for the candidate routes. A failed stage leaves that
  route unqualified with the observed reason.
- Any compatibility correction is covered by the native transport and
  process regression suite, with the direct-key state entry still dormant.

## Verification

```bash
KANDEV_PROXY_QUALIFY=1 node scripts/qualify-proxy-agents.mjs --case codex-app-server
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/agentctl/server/process ./internal/agentctl/server/adapter/transport/codexappserver -count=1)
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/e2e/llm_proxy_qualification_test.go`
- For a demonstrated issue, `server/process/llm_proxy_adapter{,_test}.go`
  or the native app-server transport and its focused tests

## Dependencies

[Task 01](task-01-qualification-harness.md).

## Risks

Thread listing can see a transcript even if native resume fails. Require
the loaded thread's actual identifier and history on the second turn.

## Parallelism

`sequential`

## Inputs

- [Wave 4 Codex app-server work order](../wire-proxy-agents/task-03-codex-app-server-proxy.md)
- `apps/backend/internal/agent/agents/codex_app_server.go` and
  `server/adapter/e2e/native_codex_test.go`

## Results

Attempted on 2026-12-06 with `@openai/codex@0.172.0`. The row remains
unqualified.

- `/openai` with the production typed adapter reached `NewSession` and
  `thread/start`, but the first `turn/start` produced no fixture request.
  The app-server stderr repeated
  `codex_api::endpoint::responses_websocket: failed to connect to Responses
  WebSocket`; the turn timed out after 240 seconds.
- The audit found `OPENAI_API_KEY=<nonce>` persisted in
  `CODEX_HOME/shell_snapshots/*.sh`, so the env-key delivery also fails the
  credential-persistence requirement. The app-server route cannot be enabled
  while the nonce is written into its durable state directory.
- No second generation or complete audit was recorded. The adapter and state
  declaration remain `Qualified: false`; the public table marks the row
  gated.

Command:

```bash
KANDEV_PROXY_QUALIFY=1 node scripts/qualify-proxy-agents.mjs --case codex-app-server
```
