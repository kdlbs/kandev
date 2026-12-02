---
id: "04-allowance-admission"
title: "Allowance admission and learning"
status: done
wave: 4
depends_on:
  - "03-provider-limits-api"
plan: "plan.md"
requirements:
  - REQ-COSTS-PROVIDER-USAGE-LIMITS-004
acceptance_criteria:
  - AC-COSTS-PROVIDER-USAGE-LIMITS-004.1
  - AC-COSTS-PROVIDER-USAGE-LIMITS-004.2
  - AC-COSTS-PROVIDER-USAGE-LIMITS-004.3
  - AC-COSTS-PROVIDER-USAGE-LIMITS-004.4
  - AC-COSTS-PROVIDER-USAGE-LIMITS-004.5
  - AC-COSTS-PROVIDER-USAGE-LIMITS-004.6
system_design:
  - ../../specs/costs/system-design/provider-usage-limits.md
---

# Task 04: Allowance admission and learning

## Summary

Skip a dynamic candidate whose configured or learned account allowance is
spent, count usage per account and tier, learn unknown allowances from
classified refusals, and scope limit suspensions to one provider or model.

## In scope

- Usage reads from the ledger, the agent stream and provider windows.
- Admission before the engine lock and scoped circuits for limit resets.
- Observation records and learning of unknown values and scopes.

## Out of scope

The settings screen and binding routing usage to the execution account.

## Verification

```sh
(cd apps/backend && go test -p 2 ./internal/agent/runtime/dynamic/ -run 'Limit|FailureCause')
(cd apps/backend && go test -p 2 ./internal/backendapp/ -run 'TierLimit|ReadMinuteRequestCount|ProvenAccountLimit|ReadPercentBudget|ProviderLimit')
(cd apps/backend && go test -p 2 ./internal/task/repository/sqlite/ -run 'ProviderLimit|AccountTierConfig|LimitActiveTurns|UsageLimitObservation')
python scripts/lint-spec-files.py --all
```
