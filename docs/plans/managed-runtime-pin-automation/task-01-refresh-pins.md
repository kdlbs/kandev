---
id: "01-refresh-pins"
title: "Refresh managed runtime pins"
status: completed
wave: 1
depends_on: []
created: 2026-11-27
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
metadata. The scheduled updater validates the catalogue and managed runtime
commands before writing this completed record.

## Changed packages

| Package | Previous | Proposed |
| --- | --- | --- |
| `@agentclientprotocol/codex-acp` | `2.8.0` | `2.12.1` |
| `@github/copilot` | `1.0.114` | `1.0.116` |
| `@google/gemini-cli` | `0.70.0` | `0.71.1` |
| `@openai/codex` | `0.171.0` | `0.172.0` |
| `@opencode/cli` | `2.3.2` | `2.4.2` |
| `pi-acp` | `0.0.34` | `0.0.35` |

Claude ACP stays at `0.109.0`. The `0.113.0` update requires new qualified
fixtures for detached Bash exit and Monitor completion.

## Validation

- `node --test scripts/update-agent-runtime-pins.test.mjs` passed.
- The ACP transport package passed with the race detector, including both
  managed Claude qualification tests.
- `(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/agents ./internal/agent/managedruntime ./internal/agent/runtime/lifecycle ./internal/agent/hostutility ./internal/agent/settings/controller ./internal/agent/settings/handlers)` passed.

- The desktop and mobile first-profile Playwright projects passed with retries
  disabled after the fixture began waiting for startup profile reconciliation.

## Results

The managed runtime pin updater and the six-package Go validation completed
before this record was generated. The workflow does not install, activate, or
merge a runtime. Package, argument, Copilot plugin, and documentation coverage
contracts remain in their owning tests.
