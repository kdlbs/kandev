---
created: 2026-12-28
status: in_progress
requirements:
  - REQ-AGENTS-RUNTIME-UPDATES-001
system_design:
  - ../../specs/agents/system-design/runtime-updates-01.md
legacy_specs: []
---

# Managed runtime pin refresh

## Overview

Five managed npm runtime defaults were refreshed from stable `latest`
metadata. The updater, Codex ACP authentication qualification, and managed
runtime Go checks passed; the OpenCode proxy qualification remains unresolved,
so this refresh is still in progress.

## Changed versions

| Package | Previous | Proposed |
| --- | --- | --- |
| `@agentclientprotocol/claude-agent-acp` | `0.109.0` | `0.120.1` |
| `@agentclientprotocol/codex-acp` | `2.16.1` | `2.18.0` |
| `@openai/codex` | `0.179.0` | `0.180.0` |
| `@opencode/cli` | `2.6.6` | `2.6.7` |
| `zcode-acp-server` | `0.118.4` | `0.120.1` |

## Validation

- `node --test scripts/update-agent-runtime-pins.test.mjs` passed (9 tests).
- `node scripts/qualify-codex-acp-auth.mjs` passed against
  `@agentclientprotocol/codex-acp@2.18.0` and bundled Codex `0.180.0`.
- `(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/agents ./internal/agent/managedruntime ./internal/agent/runtime/lifecycle ./internal/agent/hostutility ./internal/agent/settings/controller ./internal/agent/settings/handlers)` passed.
- `git diff --check` passed.
- The managed proxy qualification passed its harness, Codex ACP, and Claude ACP
  cases. OpenCode v1 (`opencode-ai@1.19.6`, unchanged) failed both route cases
  without receiving a fixture marker. OpenCode v2 (`@opencode/cli@2.6.7`) timed
  out with no route evidence. A control run with the previous v2 pin `2.6.6`
  failed with the same missing-route evidence.

## Work orders

- [ ] [Task 01: Refresh managed runtime pins](task-01-refresh-pins.md)

## Resume

The OpenCode qualification gate must be resolved before this work order can be
marked done. Diagnose the v1/v2 proxy qualification failures, rerun the
required matrix, and regenerate the completed delivery record only after the
qualification passes. The draft PR may remain open while this work continues.
