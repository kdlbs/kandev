---
id: "01-refresh-pins"
title: "Refresh managed runtime pins"
status: in_progress
wave: 1
depends_on: []
created: 2026-12-28
plan: "plan.md"
requirements:
  - REQ-AGENTS-RUNTIME-UPDATES-001
acceptance_criteria:
  - AC-AGENTS-RUNTIME-UPDATES-001.5
  - AC-AGENTS-RUNTIME-UPDATES-001.7
  - AC-AGENTS-RUNTIME-UPDATES-001.9
  - AC-AGENTS-RUNTIME-UPDATES-001.10
system_design:
  - ../../specs/agents/system-design/runtime-updates-01.md
---

# Task 01: Refresh managed runtime pins

## Summary

Refresh the reviewed managed npm runtime defaults from stable `latest`
metadata. Keep the work order in progress until all required runtime
qualifications pass.

## Changed packages

| Package | Previous | Proposed |
| --- | --- | --- |
| `@agentclientprotocol/claude-agent-acp` | `0.109.0` | `0.120.1` |
| `@agentclientprotocol/codex-acp` | `2.16.1` | `2.18.0` |
| `@openai/codex` | `0.179.0` | `0.180.0` |
| `@opencode/cli` | `2.6.6` | `2.6.7` |
| `zcode-acp-server` | `0.118.4` | `0.120.1` |

## Verification

- `node --test scripts/update-agent-runtime-pins.test.mjs` — passed (9 tests).
- `KANDEV_PROXY_QUALIFY=1 node scripts/qualify-proxy-agents.mjs --catalogue apps/backend/internal/agent/agents/managed_npm_runtime_versions.json --case harness,codex-acp,claude-acp,opencode-v1,opencode-v2 --evidence-dir /tmp/kandev-proxy-qualification-909d7016` — harness, Codex ACP, and Claude ACP passed; OpenCode v1 and v2 failed.
- `node scripts/qualify-codex-acp-auth.mjs` — passed.
- `(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/agents ./internal/agent/managedruntime ./internal/agent/runtime/lifecycle ./internal/agent/hostutility ./internal/agent/settings/controller ./internal/agent/settings/handlers)` — passed.
- `git diff --check` — passed.

## Results

The catalogue now points to the latest stable versions found for five
packages; the other five entries were already current. Codex ACP and Claude
ACP qualified at their proposed versions. The OpenCode v1 run failed both
routes because no fixture marker arrived. The OpenCode v2 run with `2.6.7`
timed out with zero route records. A control run using the prior `2.6.6` v2
pin failed with the same missing-route evidence, so the v2 failure was not
specific to the proposed version. No managed runtime was installed or
activated in the Kandev application.

## Resume

Diagnose the OpenCode v1 and v2 proxy qualification failures, rerun the
required matrix, and mark this order done only after the required cases pass.
The draft PR may remain open during that work.
