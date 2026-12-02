---
id: "06-go-zen-quota-scope"
title: "OpenCode Go and Zen Free quota scope"
status: done
wave: 6
depends_on:
  - "04-allowance-admission"
plan: "plan.md"
requirements:
  - REQ-COSTS-PROVIDER-USAGE-LIMITS-006
acceptance_criteria:
  - AC-COSTS-PROVIDER-USAGE-LIMITS-006.1
  - AC-COSTS-PROVIDER-USAGE-LIMITS-006.2
system_design:
  - ../../specs/costs/system-design/provider-usage-limits.md
---

# Task 06: OpenCode Go and Zen Free quota scope

## Summary

Keep an exhausted OpenCode Go subscription or Zen Free model from blocking the
other OpenCode models that share the credential file.

## In scope

- Go subscription quota provider scope for a proved Go account binding.
- Zen Free usage-limit notices as a model daily cause.
- Scoped short backoff without an invented reset.

## Out of scope

Measured quota refusals before admission and execution-account binding.

## Verification

```sh
(cd apps/backend && go test -p 2 ./internal/agent/runtime/dynamic/ -run 'Quota|Zen|Limit|FailureCause')
python scripts/lint-spec-files.py --all
```
