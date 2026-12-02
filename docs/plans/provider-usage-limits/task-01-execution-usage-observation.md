---
id: "01-execution-usage-observation"
title: "Observe usage from the running execution"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-COSTS-PROVIDER-USAGE-LIMITS-001
acceptance_criteria:
  - AC-COSTS-PROVIDER-USAGE-LIMITS-001.1
  - AC-COSTS-PROVIDER-USAGE-LIMITS-001.2
  - AC-COSTS-PROVIDER-USAGE-LIMITS-001.3
  - AC-COSTS-PROVIDER-USAGE-LIMITS-001.4
  - AC-COSTS-PROVIDER-USAGE-LIMITS-001.5
system_design:
  - ../../specs/costs/system-design/provider-usage-limits.md
---

# Task 01: Observe usage from the running execution

## Summary

Behind `features.providerUsageLimits`, read provider usage from the account a
running local Claude or Codex execution actually uses and refuse a new prompt
with the quota routing error when a measured window of that account is
exhausted.

## In scope

- Feature flag in config, runtime flag registry, profiles and the web feature
  defaults.
- Window provenance (`WindowObservation`) for Claude, Codex and TeamClaude
  readings, and account references on samples.
- Execution source resolution, account binding, the agentctl usage endpoint and
  the prompt and utility prompt checks.
- `GET /api/v1/agent-profiles/:id/usage` and the Office usage adapter.

## Out of scope

Configured limits, learned allowances, routing admission and the settings
screen.

## Verification

```sh
(cd apps/backend && go test -p 2 ./internal/agent/usage/ ./internal/agent/runtime/agentctl/ -run 'ExecutionUsage|ResolveExecutionUsageSource')
(cd apps/backend && go test -p 2 ./internal/agent/usage/ ./internal/runtimeflags/ ./internal/agentctl/server/utility/ ./internal/agent/settings/...)
python scripts/lint-spec-files.py --all
```
