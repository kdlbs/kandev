---
id: "03-preserve-interrupted-root"
title: "Preserve interrupted preparation roots"
status: done
wave: 3
depends_on:
  - "02-safe-registration-failure"
plan: "plan.md"
requirements:
  - REQ-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-004
acceptance_criteria:
  - AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-004.11
  - AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-004.14
  - AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-004.15
system_design:
  - ../../specs/tasks/system-design/worktree-launch-recovery.md
---

# Task 03: Preserve interrupted preparation roots

## Summary

Save the first host Worktree preparation root before Git can create files there.
Use the existing failed environment replacement path after the launch loses
its authority to mutate that root.

## In scope

- Reserve the managed root before the initial launch reaches checkout
  mutation. Validate that the selected layout uses that exact root.
- Store and read the nullable preparation root under the current materializer
  claim. Add it to the physical-evidence and retained path checks. Clear it
  with successful ready publication or verified complete compensation.
- Reuse the existing retirement and replacement transaction and its gates.
  Keep the recorded root separate from an effective runtime working directory.
- Add a short note to the existing public operations guide with the shipped
  behavior and the guarded repair preconditions for earlier checkouts.

## Out of scope

Automatic repair of pre-fix unregistered worktrees. Background discovery,
remote executors, shared and borrowed task environments, existing checkout
adoption, and changes to when a launch claim is considered abandoned.

## Acceptance

1. A restart after Git creates a checkout and before canonical publication
   preserves the old root and refs. After abandonment and consumer checks
   pass, an authorized retry launches on a different root with one canonical
   inventory row per requested slot.
2. A live or replaced claim, competing start, borrower, or recovery claim
   cannot publish or clear another attempt's preparation root. Ready
   publication clears the evidence atomically with the inventory update.
3. A reserved root grants no attach authority. Retained path protection includes
   the old root. Existing checkouts without a reservation remain subject to the
   existing repair guard and branch checks.

## Verification

Add `TestLaunchPreparedSession_RetriesInterruptedWorktreeRoot` through normal
executor launch admission with actual Git and a real disposable database.
Inject interruption after the Git child exits and before environment
finalization. Reopen the database with a fresh manager. Verify branch, HEAD,
tracked bytes, untracked files, and ignored files at the retained root. Race
two retries and prove one replacement owner. Verify that a live owner still
blocks retry. Preserve the existing cleanup behavior for failures that leave
no files.

Add `TestWorktreePreparationRoot` cases for stale claim, atomic commit,
abandoned claim, and failed replacement on SQLite. Apply the PostgreSQL
variants under the existing advisory-lock test harness. Add
`TestStorageInventoryProtectsInterruptedWorktreeRoot` for failed and retired
rows under workspace maintenance. Keep the legacy inventory repair tests.

```bash
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/orchestrator/executor -run '^Test(LaunchPreparedSession_RetriesInterruptedWorktreeRoot|PersistTaskEnvironment_.*|LaunchPreparedSessionAutoRepairsZeroInventoryFromPriorEnvironmentRuntime|WorkspaceInventoryRepairSessionRejectsPriorRuntimeFromDifferentEnvironment)$' -count=1)
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/task/repository/sqlite -run '^Test(WorktreePreparationRoot.*|Cutover_HybridNormalizedEnvironmentWithLegacySessionWorktrees|WorkspaceBindingReelectsFailedEnvironmentWithoutEvidence|ReplacementRetrySettlesAbandonedSuccessorClaim|TaskEnvironmentRetiredAtIsAddedByRunMigrations)$' -count=1)
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/backendapp -run '^Test(StorageInventoryProtectsInterruptedWorktreeRoot|WorkspaceInventoryOnlyProtectsActiveTaskEnvironments)$' -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

Use a disposable PostgreSQL instance and its connection string in
`KANDEV_TEST_POSTGRES_DSN`. Run both commands with that setting.

```bash
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/task/repository/sqlite -run '^TestPostgres(WorktreePreparationRoot.*|ReplacementElectsOneReservationAndRetainsInventory|ReplacementRefusesConsumerAfterLockWait|CutoverHybridNormalizedEnvironmentWithLegacySessionWorktrees)$' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
```

Update the schema upgrade fixture and its manifest for the new field. Reuse
the repository migration tests for existing databases.

## Files likely touched

- `apps/backend/internal/orchestrator/executor/executor_execute.go`
- `apps/backend/internal/orchestrator/executor/executor_resume.go`
- `apps/backend/internal/orchestrator/executor/executor_environment_replacement.go`
- `apps/backend/internal/orchestrator/executor/executor_worktree_preparation.go`
- `apps/backend/internal/orchestrator/executor/executor_worktree_interruption_test.go`
- `apps/backend/internal/task/models/models.go`
- `apps/backend/internal/task/repository/sqlite/task_environment.go`
- `apps/backend/internal/task/repository/sqlite/session.go`
- `apps/backend/internal/task/repository/sqlite/task_environment_replacement.go`
- `apps/backend/internal/task/repository/sqlite/worktree_preparation_root.go`
- `apps/backend/internal/task/repository/sqlite/worktree_preparation_root_test.go`
- `apps/backend/internal/worktree/store.go`
- `apps/backend/internal/backendapp/adapters.go`
- `apps/backend/internal/backendapp/storage_inventory.go`
- `apps/backend/internal/backendapp/storage_inventory_test.go`
- `apps/backend/internal/task/repository/sqlite/base_migrations.go` and schema upgrade fixtures
- `docs/public/operations.md`

## Dependencies and risks

Follow work order 02. An old runtime or Git process can outlive an interrupted
owner. Use a different root for replacement and keep the existing liveness
guards. The restart test stops at a boundary where Git already exited. A
storage outage during finalization can leave the outcome unknown. Read the
committed environment before choosing a retry path.

## Results

- The Linux launch regression passed with `-race`. It injected an interruption
  before finalization, reopened SQLite with a fresh manager, and raced two
  retry bindings. Exactly one binding won. The former owner could not register
  a late checkout.
- The targeted repository and storage tests passed with `-race`.
- PostgreSQL 18 passed the preparation-root and replacement tests with
  `-race`. Store conformance passed for SQLite and PostgreSQL, including the
  previous stable upgrade fixture.
- SQL guard, the published docs validator, and both specification checks passed.

The hybrid ownership cutover regression checks that the later table rebuild
keeps the preparation root. The release fixture stays byte-for-byte identical.
