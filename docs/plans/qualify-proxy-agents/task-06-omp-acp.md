---
id: "06-omp-acp"
title: "Attempt and qualify the native OMP runtime"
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

# Task 06. Attempt and qualify the native OMP runtime

## Summary

Try a released `omp` on this platform. If it runs, prove the OMP provider
overlay and durable native session with the shared fixture.

## In scope

- On Linux x64, attempt the published standalone `omp-linux-x64` binary
  first. Verify its digest if published and stage it as `omp` in the
  disposable runtime directory. If install or startup fails, consider
  the vendor package only with a compatible disposable Bun toolchain.
  The host's Bun `1.3.14` is below the package's `>=1.4.4` requirement.
  Record each attempted install, binary path and digest, version and
  startup command, and outcome.
- Run `omp acp` for `/openai`, `/anthropic`, and the registered
  OpenAI-compatible gateway shape. Assert the real model selection
  through the home-relative `PI_CONFIG_DIR` and
  `getAgentDir()/models.yml` overlay. Exercise the indirect
  `apiKey: KANDEV_LLM_PROXY_NONCE` lookup and verify effective provider
  and XDG path selection for a replacement with a fresh overlay.
- Audit the configured OMP root and relocated XDG data, default
  `.omp/agent` and XDG paths, the ephemeral config, transcript,
  logs, and MCP auth files. The current directory name uses the first
  12 characters of the nonce. Give proxy overlay names independent
  randomness and cover filenames in the audit. Scope other fixes to
  demonstrated provider/config/startup failures and retain normal
  OMP launch and update-check behavior.

## Out of scope

- OMP named profile or interactive OAuth support and runtime eligibility
  changes.

## Acceptance

- A real `omp` completes streamed turns on both sides of replacement
  and yields same-ID resume and a complete filesystem audit. Capture
  the observed native SemVer as a floor candidate.
- If installation or startup remains unavailable, or any required proof
  or audit fails, record the attempted commands, exit status, and exact
  sanitized failure. Keep the OMP adapter and state declaration at
  `Qualified: false`. This recorded outcome lets Tasks 07–08 proceed
  with the other passing cases. PATH absence alone is insufficient.

## Verification

```bash
KANDEV_PROXY_QUALIFY=1 node scripts/qualify-proxy-agents.mjs --case omp-acp
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/agent/agents ./internal/agentctl/server/process -run 'TestLLMProxyOMPAdapter|Test.*(Omp|OMP)' -count=1)
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/e2e/llm_proxy_qualification_test.go`
- `apps/backend/internal/agentctl/server/process/llm_proxy_adapter{,_test}.go`

## Dependencies

[Task 01](task-01-qualification-harness.md).

## Risks

OMP resolves its model config and session data through separate directory
lookups. A clean overlay or successful first stream can coexist with
sessions in an ephemeral XDG directory. Require state reuse with that
first home removed.

## Parallelism

`sequential`

## Inputs

- [Wave 4 OMP work order](../wire-proxy-agents/task-06-omp-proxy.md)
- `apps/backend/internal/agent/agents/omp_acp.go` and
  `server/process/llm_proxy_adapter.go`
- [OMP releases](https://github.com/can1357/oh-my-pi/releases)

## Results

Local standalone attempt passed on 2026-12-06. The production delivery remains gated for remote executors.

- Downloaded `omp-linux-x64` from release `v19.4.7`; SHA-256
  `74587bb885e02a175dd1b1764673ec3b7b4ae3eaefd157fdfb1caed672d57276`
  matched the published checksum. `omp --version` reported `omp/19.4.7`.
- `/openai`, `/anthropic`, and `/gateway/qualification` each completed two
  streamed turns around a same-ID native load with a fresh proxy generation.
- The provider overlay used `PI_CONFIG_DIR` plus
  `getAgentDir()/models.yml`, and the replacement carried first-turn history.
- Both generations audited the configured `PI_CODING_AGENT_DIR`, relocated
  XDG data, the fresh home, workspace, logs, and temp store: 39-44 files,
  2 SQLite stores, no credential match.
- The OMP and OpenCode proxy overlay directory names now use independent
  random suffixes instead of a nonce prefix. Process tests assert that no
  overlay path exposes the nonce.
- Recorded the observed native floor `19.4.7` as a floor candidate but kept
  `Qualified: false` because no durable-state executor launches this
  controller-host binary. Durable-state executors launch a different worker
  binary, so standalone controller evidence cannot qualify the remote row.
  Ordinary OMP launches no longer run an unconditional version probe.
- The runner no longer hard-codes or downloads an OMP release. It uses a
  staged binary or `omp` on PATH and compares the observed version to the
  inclusive floor.

Command:

```bash
KANDEV_PROXY_QUALIFY=1 node scripts/qualify-proxy-agents.mjs --case omp-acp
```
