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

- Nullable `selection_ordinal` and `history_profile_id` on
  `dynamic_route_attempts`. Allocate MAX+1 per history profile after a successful
  CAS and use a PostgreSQL advisory lock. Keep the attempt's logical profile ID.
- Lazy history read only for a reached round-robin tier with an eligible row.
- Nullable `route_id` on route states and attempts, `COALESCE(route_id,
  session_id)` as the logical key, owner verification inside the transaction,
  and the utility/Office callers when tiers are enabled.

## Out of scope

Review-run ownership, cross-backend unique choice and keep-model behavior.

## Acceptance

- Committed task, utility and taskless Office selections share history for the
  configured profile and preserve their own logical IDs.
- Each failed cutover step rolls back schema and rows. Retry preserves legacy
  history and accepts native writes on SQLite and PostgreSQL.
- Cancellation during utility preparation leaves a settled cancelled call.

## Verification

With `KANDEV_TEST_POSTGRES_DSN` set to a test database, run from the repository root.

```bash
(cd apps/backend && go test -trimpath -race -p 2 -tags fts5 ./internal/agent/runtime/dynamic ./internal/task/repository/sqlite ./internal/utility/... ./internal/backendapp ./internal/orchestrator -run 'Tier|Usage|Pace|Dynamic|Route|Ordinal|Native|Profile|Feature|Cancellation|Unclassified')
(cd apps/backend && go run ./cmd/sqlguard ./internal)
(cd apps/backend && go test -trimpath -race -p 2 -tags fts5 ./internal/persistence/storeconformance -count=1)
```

## Results

- The targeted Go race tests passed. The rollback matrix verified ten SQLite
  and nine PostgreSQL failure points and a successful retry after each.
- Concurrent PostgreSQL Office decisions with distinct logical profiles shared
  one ordinal sequence. Cancelling native utility preparation settled its call.
- SQL dialect validation and both previous-stable database upgrades passed.
