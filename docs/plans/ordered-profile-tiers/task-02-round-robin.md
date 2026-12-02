---
id: 02-round-robin
title: Committed round-robin and native route owners
status: done
wave: 2
depends_on: [01-ordered-tiers]
plan: plan.md
requirements:
  - REQ-AGENTS-ORDERED-TIERS-001
acceptance_criteria:
  - AC-AGENTS-ORDERED-TIERS-001.5
  - AC-AGENTS-ORDERED-TIERS-001.6
system_design:
  - ../../specs/agents/system-design/ordered-profile-tiers.md
---

# Task 02: Committed round-robin and native route owners

## Summary

Add the `round_robin` tier mode. Allocate a profile-local `selection_ordinal` in
the existing decision transaction and rotate a tier after its last committed
member. Let utility calls and taskless Office runs keep durable route rows keyed
by their real owner so they advance the same history.

## In scope

- Nullable `selection_ordinal` on `dynamic_route_attempts` with a profile/ordinal
  index; MAX+1 allocation after a successful CAS (PostgreSQL advisory lock).
- Lazy history read only for a reached round-robin tier with an eligible row.
- Nullable `route_id` on route states and attempts, `COALESCE(route_id,
  session_id)` as the logical key, owner verification inside the transaction,
  and the utility/Office callers when tiers are enabled.

## Out of scope

Review-run ownership, cross-backend unique choice and keep-model behavior.

## Verification

```text
cd apps/backend && go test -p 2 -tags fts5 ./internal/agent/runtime/dynamic ./internal/task/repository/sqlite ./internal/utility/... ./internal/backendapp -run 'Tier|Usage|Pace|Dynamic|Route|Ordinal|Native|Office.*Dynamic'
```

## Results

- Passed with `-race` and `-tags fts5` across `agent/runtime/dynamic`, `task/repository/sqlite`, `utility/...`, and `backendapp`.
