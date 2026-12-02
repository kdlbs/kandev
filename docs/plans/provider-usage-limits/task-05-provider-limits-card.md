---
id: "05-provider-limits-card"
title: "Provider limits settings card"
status: done
wave: 5
depends_on:
  - "04-allowance-admission"
plan: "plan.md"
requirements:
  - REQ-COSTS-PROVIDER-USAGE-LIMITS-005
acceptance_criteria:
  - AC-COSTS-PROVIDER-USAGE-LIMITS-005.1
  - AC-COSTS-PROVIDER-USAGE-LIMITS-005.2
  - AC-COSTS-PROVIDER-USAGE-LIMITS-005.3
  - AC-COSTS-PROVIDER-USAGE-LIMITS-005.4
system_design:
  - ../../specs/costs/system-design/provider-usage-limits.md
---

# Task 05: Provider limits settings card

## Summary

Show the provider limits API on the agents settings page and on profile pages,
with read-only account limits and usage and an editable monthly reset and manual
block that join the shared settings save.

## In scope

- The card, the account summary, the API client and hook, and locale keys.

## Out of scope

Editing per-tier account limits in the web UI.

## Verification

```sh
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm exec vitest run components/settings/provider-limits-card.test.tsx)
python scripts/lint-spec-files.py --all
```
