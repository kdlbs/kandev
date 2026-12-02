---
id: "03-provider-limits-api"
title: "Provider limits API and operator block"
status: done
wave: 3
depends_on:
  - "02-limit-library"
plan: "plan.md"
requirements:
  - REQ-COSTS-PROVIDER-USAGE-LIMITS-003
acceptance_criteria:
  - AC-COSTS-PROVIDER-USAGE-LIMITS-003.1
  - AC-COSTS-PROVIDER-USAGE-LIMITS-003.2
  - AC-COSTS-PROVIDER-USAGE-LIMITS-003.3
  - AC-COSTS-PROVIDER-USAGE-LIMITS-003.4
  - AC-COSTS-PROVIDER-USAGE-LIMITS-003.5
  - AC-COSTS-PROVIDER-USAGE-LIMITS-003.6
system_design:
  - ../../specs/costs/system-design/provider-usage-limits.md
---

# Task 03: Provider limits API and operator block

## Summary

Store per-account owner and learned limits and per-provider monthly resets and
manual blocks, expose them through `GET/PUT /api/v1/provider-limits(/:provider)`
behind the feature flag, and let dynamic routing skip a manually blocked
provider.

## In scope

- Account binding of concrete profiles and the client-safe account identity.
- Tier resolution and default/learned/owner merge per account.
- The two task-repository tables and their required-store registration.
- The operator provider block in dynamic candidate selection.

## Out of scope

Usage accounting, allowance admission, learning from refusals and the settings
screen.

## Verification

```sh
(cd apps/backend && go test -p 2 ./internal/agent/runtime/dynamic/ -run 'ProviderLimit|ProviderOf|OperatorProviderBlock')
(cd apps/backend && go test -p 2 ./internal/task/repository/sqlite/ -run 'ProviderLimit|AccountTierConfig')
(cd apps/backend && go test -p 2 ./internal/backendapp/ -run 'ProviderLimit|OpenCodeUsageBinding')
python scripts/lint-spec-files.py --all
```
