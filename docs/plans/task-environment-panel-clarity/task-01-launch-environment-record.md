---
id: "01-launch-environment-record"
title: "Launch environment record"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-004
acceptance_criteria:
  - AC-WORKSPACES-TASK-ENV-MANAGER-004.5
system_design:
  - ../../specs/workspaces/system-design/task-environment-manager.md
---

# Task 01: Launch environment record

## Summary

Record, at each successful launch, a salted digest per key of the
user-manageable environment, so a later check can tell which keys changed.
Design: [Launch record](../../specs/workspaces/system-design/task-environment-manager.md#launch-record)
and [Persistence](../../specs/workspaces/system-design/task-environment-manager.md#persistence).

## In scope

- `environment.Fingerprint(definitions, revisions, salt)`: pure; filters to
  repository, executor profile, and agent profile origins; applies the
  selection rules of `Resolve`; returns per-key HMAC digests.
- `secrets.Store.ValueRevisions(ctx, ids)` on SQLite and PostgreSQL stores:
  `hex(SHA-256(nonce))`, no decryption; `missing` for absent IDs.
- Slot identities through the non-revealing slot preflight lookup.
- `task_session_launch_environments` table, migration, store methods
  `PutLaunchEnvironment` and `GetLaunchEnvironment`, `requiredstores` and
  `storeconformance` entries.
- Compute in `resolveStrictEnvironment`, carry on `LaunchRequest`, persist
  through a `LaunchEnvironmentRecordStore` interface after the agent process
  starts; warn-log a write failure.

## Out of scope

The WS check (Task 02). Any frontend change.

## Acceptance

1. Equal definitions with equal revisions produce equal digests; a changed
   literal, secret target, value revision, or winning origin changes only that
   key's digest; a secret rename does not change it; managed origins are
   ignored.
2. A successful launch stores a record containing no literal, value, or
   secret ID; a failed launch keeps the previous record.
3. A test fails if any secret value write path reuses the previous nonce.

## Verification

```bash
cd apps/backend && go test ./internal/agent/runtime/environment/ ./internal/secrets/ ./internal/task/repository/sqlite/ -count=1
cd apps/backend && go test ./internal/agent/runtime/lifecycle/ -run 'LaunchEnvironment|StrictEnvironment' -count=1
cd apps/backend && go run ./cmd/sqlguard ./internal
cd apps/backend && go test -race ./internal/persistence/storeconformance -count=1
bash scripts/lint-go-changed <changed-go-files>
make -C apps/backend lint-architecture
```

## Likely files

- `apps/backend/internal/agent/runtime/environment/fingerprint.go` (+ test)
- `apps/backend/internal/secrets/sqlite_store.go`, `shared_store.go` (+ tests)
- `apps/backend/internal/task/repository/sqlite/session_launch_environment.go` (+ test)
- `apps/backend/internal/task/repository/sqlite/base_migrations.go`
- `apps/backend/internal/persistence/requiredstores/catalog.go`
- `apps/backend/internal/persistence/storeconformance/`
- `apps/backend/internal/agent/runtime/lifecycle/environment_resolution.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_launch.go`
- The lifecycle manager composition root that wires stores

## Risks

- Selection must match `Resolve`; reuse its internal grouping rather than
  re-implementing tiers.
- Schema history changes require the explicit-tag upgrade fixture and
  manifest update named in `apps/backend/AGENTS.md`.

## Results

- `environment.Fingerprint`, `NewLaunchRecord`, and `DiffLaunchRecord` with
  table tests for literal, binding target, secret value revision, winning
  origin, added, removed, shadowed lower-tier, and managed-origin changes.
- `secrets.ValueRevisions` hashes the nonce; tests cover rename, value write,
  and a rewrite of the same value.
- `task_session_launch_environments` table with cascade delete, required-store
  catalog, and upgrade manifest entries; `storeconformance -race` passes.
- Slots are recorded by slot identity only. A change to the secret behind a
  slot does not mark the key; the requirement lists this as out of scope.
