---
id: "02-limit-library"
title: "Limit computation library and provider counters"
status: done
wave: 2
depends_on:
  - "01-execution-usage-observation"
plan: "plan.md"
requirements:
  - REQ-COSTS-PROVIDER-USAGE-LIMITS-002
acceptance_criteria:
  - AC-COSTS-PROVIDER-USAGE-LIMITS-002.1
  - AC-COSTS-PROVIDER-USAGE-LIMITS-002.2
  - AC-COSTS-PROVIDER-USAGE-LIMITS-002.3
  - AC-COSTS-PROVIDER-USAGE-LIMITS-002.4
  - AC-COSTS-PROVIDER-USAGE-LIMITS-002.5
  - AC-COSTS-PROVIDER-USAGE-LIMITS-002.6
system_design:
  - ../../specs/costs/system-design/provider-usage-limits.md
---

# Task 02: Limit computation library and provider counters

## Summary

Add the pure limit computation the later admission, learning and settings work
orders share, and the OpenCode Go and OpenRouter usage clients. Nothing is
wired into routing or the API yet, so behavior is unchanged.

## In scope

- `agent/usage/tier_limits.go`: tier limits, budgets, evaluation, learning,
  merge precedence and validation.
- `tier_scopes.go`, `tier_groups.go`: model and shared group scopes, provisional
  groups.
- `windows.go`: reset anchors and five-hour, day, week and month windows.
- `limit_catalog.go` and `limit_catalog.json`: installation defaults with
  provenance.
- `client_opencode_go.go`, `client_openrouter.go`, window scope and model class
  types, the OpenRouter free-model counter, and a forced cache refresh used after
  a classified limit.

## Out of scope

Storage, the provider limits API, routing admission and the settings screen.

## Verification

```sh
(cd apps/backend && go test -p 2 ./internal/agent/usage/)
python scripts/lint-spec-files.py --all
```
