---
id: "03-readonly-sqlite-queue-snapshot"
title: "Read-only SQLite queue snapshots with PostgreSQL parity"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-UI-MESSAGE-QUEUE-AUTO-MERGE-OVERRIDE-001
acceptance_criteria:
  - AC-UI-MESSAGE-QUEUE-AUTO-MERGE-OVERRIDE-001.5
  - AC-UI-MESSAGE-QUEUE-AUTO-MERGE-OVERRIDE-001.13
  - AC-UI-MESSAGE-QUEUE-AUTO-MERGE-OVERRIDE-001.15
  - AC-UI-MESSAGE-QUEUE-AUTO-MERGE-OVERRIDE-001.19
  - AC-UI-MESSAGE-QUEUE-AUTO-MERGE-OVERRIDE-001.24
  - AC-UI-MESSAGE-QUEUE-AUTO-MERGE-OVERRIDE-001.26
system_design:
  - ../../specs/ui/system-design/message-queue-automation-controls.md
---

# Task 03: Read-only SQLite queue snapshots with PostgreSQL parity

## Summary

Eliminate writer-lock stalls and browser `WebSocketRequestTimeoutError` failures
on `message.queue.get` by executing `sqliteRepository.Snapshot` against the
read-only pool `r.ro` on SQLite while keeping `status_generation` strictly
monotonic via a repository-owned per-session map (`statusGenerations`, evicted
on `PurgeSession`/`PurgeTask`). PostgreSQL retains its transactional
`nextStatusGenerationTx` path for multi-instance ordering.

## In scope

- `apps/backend/internal/orchestrator/messagequeue/repository_sqlite.go`:
  - Add a mutex-protected `statusGenerations map[string]int64` map on
    `sqliteRepository` (initialized in `NewSQLiteRepository`) and evict
    session entries inside `PurgeSession` and `PurgeTask` so deleted sessions
    do not accumulate unbounded entries.
  - Keep `Snapshot()`'s existing `r.db` + `guardActiveTaskTx` +
    `lockSessionTx` + `nextStatusGenerationTx` write path unchanged when
    `dialect.IsPostgres(r.db.DriverName())` is true.
  - On SQLite (`!dialect.IsPostgres(r.db.DriverName())`), run `Snapshot()` in a
    read-only snapshot transaction on `ro` (`r.ro`, falling back to `r.db` if
    nil; also working cleanly when `r.ro == r.db` as in `storeconformance`)
    under `r.withSessionLock(identity.SessionID)`:
    - Add a new read-only helper `guardActiveTaskReadTx` (`SELECT EXISTS`
      against `tasks WHERE id = ? AND archived_at IS NULL`, avoiding
      `guardActiveTaskTx`'s `UPDATE`), call existing read-only
      `guardSessionTransferTx`, and call `validateSessionIdentityTx`.
    - Read entries, pending move, and `queue_session_state` (`auto_run`,
      `auto_merge_override`, `auto_merge_revision`, `status_generation`,
      `session_incarnation_id`), returning incarnation-default policy values
      (`auto_run = true`, `auto_merge_override = nil`) when no row exists or
      when the stored `session_incarnation_id` differs.
    - Compute strictly monotonic `status_generation = max(persistedGen,
      r.statusGenerations[sessionID]) + 1` in memory on `r` before releasing
      the read transaction. Note that `Snapshot` is the sole writer of
      `queue_session_state.status_generation` (`repository_sqlite.go:2518`), so
      persisted `status_generation` stops advancing on SQLite; restart ordering
      is preserved by the fresh per-process `status_epoch` (`isStaleQueueSnapshot`
      in `apps/web/lib/state/slices/session/session-slice.ts:1266-1280`).
- Tests in `apps/backend/internal/orchestrator/messagequeue/service_snapshot_test.go`
  and `repository_identity_boundary_test.go`:
  - `TestSQLiteSnapshotDoesNotBlockOnHeldWriter`: proves SQLite `Snapshot()`
    completes immediately on `r.ro` while an unrelated transaction holds `r.db`.
  - `TestSQLiteSnapshotSharedHandleStoreConformance`: covers `NewSQLiteRepository(db, db)`
    where reader and writer share one handle.
  - `TestSQLiteSnapshotEvictsGenerationOnPurge`: verifies `PurgeSession` /
    `PurgeTask` evicts `statusGenerations` entries.
  - Verify `TestSnapshotGenerationIsSharedAcrossBackendServices`,
    `TestSnapshotGenerationOrdersConcurrentSnapshotStarts`, incarnation
    mismatch rejection, and PostgreSQL transactional generation tests pass.

## Out of scope

- Any schema migration or change to `queue_session_state` columns.
- Eviction changes for `sessionLocks` (pre-existing per-session mutex map).
- Mutating queue operations (`Insert`, `Remove`, `SetSessionAutoMerge`,
  `ClaimSendNow`, `TransferSession`), which keep their existing writer
  transactions and lock ordering.
- Frontend queue status handling or WebSocket protocol envelopes.

## Acceptance

- On SQLite, `Snapshot()` completes on `r.ro` while an unrelated transaction
  holds the single `r.db` writer connection, with zero writes to
  `queue_session_state`, and also succeeds when `NewSQLiteRepository(db, db)`
  shares one handle (`storeconformance`).
- On SQLite, consecutive and concurrent `Snapshot()` calls (including across
  multiple `Service` instances sharing the repository and interleaved with
  mutations) produce strictly increasing `StatusGeneration` values, evict
  deleted sessions on `PurgeSession`/`PurgeTask`, and preserve exact
  incarnation mismatch rejection (`ErrSessionIdentityMismatch`).
- On PostgreSQL, `Snapshot()` keeps its existing transactional
  `nextStatusGenerationTx` behavior with all existing tests passing.

## Verification

```bash
(cd apps/backend && go test -tags fts5 ./internal/orchestrator/messagequeue -run 'TestSnapshot|TestSQLiteSnapshot|TestPostgresSnapshot|TestRepositoryIdentity' -count=1 -v)
(cd apps/backend && go test -tags fts5 ./internal/orchestrator/messagequeue -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
(cd apps/backend && go vet ./internal/orchestrator/messagequeue/...)
```

Note: Set `KANDEV_TEST_POSTGRES_DSN` when running `messagequeue` tests to
exercise PostgreSQL transactional snapshot tests alongside SQLite.

## Files likely touched

- `apps/backend/internal/orchestrator/messagequeue/repository_sqlite.go`
- `apps/backend/internal/orchestrator/messagequeue/service_snapshot_test.go`
- `apps/backend/internal/orchestrator/messagequeue/repository_identity_boundary_test.go`

## Dependencies

None.

## Risks

- When `queue_session_state` has a stale row from a prior incarnation of the
  same `session_id`, the SQLite read-only path must return default `auto_run =
  true` and `auto_merge_override = nil` (matching `CASE WHEN
  session_incarnation_id = excluded.session_incarnation_id` in
  `nextStatusGenerationTx`) while still flooring `status_generation` above the
  persisted value.
- In `storeconformance` and isolated unit tests where `NewSQLiteRepository(db, db)`
  passes the same handle for writer and reader (or `reader == nil`), `Snapshot`
  must still run cleanly without issuing write statements.

## Parallelism

`parallel-safe`

## Inputs

- `docs/specs/ui/requirements/message-queue-auto-merge-session-overrides.md`
- `docs/specs/ui/system-design/message-queue-automation-controls.md`
- `apps/backend/internal/orchestrator/messagequeue/repository_sqlite.go`
- `apps/backend/internal/orchestrator/messagequeue/service_snapshot_test.go`
- `apps/web/lib/state/slices/session/session-slice.ts`

## Results

Implemented in `apps/backend/internal/orchestrator/messagequeue/repository_sqlite.go`:

- Added a mutex-protected `statusGenerations` map on `sqliteRepository`,
  initialized in `NewSQLiteRepository`.
- `Snapshot` keeps the transactional `r.db` + `guardActiveTaskTx` +
  `lockSessionTx` + `nextStatusGenerationTx` path for PostgreSQL. On SQLite it
  runs a read-only transaction on `r.ro` (falling back to `r.db`) under
  `withSessionLock`, using the new read-only `guardActiveTaskReadTx`, existing
  `guardSessionTransferTx`, and `validateSessionIdentityTx`. It reads entries,
  the pending move, and one `queue_session_state` row (`auto_run`,
  `auto_merge_override`, `auto_merge_revision`, persisted `status_generation`)
  without any UPDATE/INSERT. A missing row or a non-empty different incarnation
  returns default policy (`auto_run=true`, `auto_merge_override=nil`) while
  still flooring the generation. An empty legacy incarnation is treated as
  current, matching `getAutoRunTx`'s bind-on-read behavior without writing, so a
  stored `auto_run = 0` is preserved. The snapshot advances
  `max(persisted, tracked) + 1` in memory before releasing the tx.
- `PurgeSession` and `PurgeTask` evict the session's map entry after a
  successful commit. `PurgeTask` discovers session IDs best-effort on the
  reader pool from `task_sessions` (when available), `queued_messages`, and
  `pending_moves`; discovery failures never fail the purge.

Tests added in `apps/backend/internal/orchestrator/messagequeue/service_snapshot_sqlite_test.go`:
`TestSQLiteSnapshotDoesNotBlockOnHeldWriter`,
`TestSQLiteSnapshotSharedHandleStoreConformance`,
`TestSQLiteSnapshotEvictsGenerationOnPurge`,
`TestSQLiteSnapshotConcurrentServicesGenerateStrictlyIncreasingValues`,
`TestSQLiteSnapshotPreservesLegacyUnboundAutoRun`, and
`TestSQLiteSnapshotUsesDefaultsForPriorIncarnation`.

Verification (from `apps/backend`):

- `go test -trimpath -tags fts5 ./internal/orchestrator/messagequeue -run 'TestSnapshot|TestSQLiteSnapshot|TestPostgresSnapshot|TestRepositoryIdentity' -count=1 -v` — pass.
- `go test -trimpath -tags fts5 ./internal/orchestrator/messagequeue -count=1` — pass.
- `go vet ./internal/orchestrator/messagequeue/...` — pass.
- `go run ./cmd/sqlguard ./internal` — pass.
- `bash scripts/lint-go-changed apps/backend/internal/orchestrator/messagequeue/repository_sqlite.go apps/backend/internal/orchestrator/messagequeue/service_snapshot_sqlite_test.go` — 0 issues.
- `go test -trimpath -tags fts5 -race ./internal/orchestrator/messagequeue -run 'TestSQLiteSnapshot|TestSnapshotGeneration' -count=1` — pass.
- `go test -trimpath -tags fts5 ./internal/persistence/storeconformance -count=1` — pass.

PostgreSQL runs were not exercised because `KANDEV_TEST_POSTGRES_DSN` is unset; the PostgreSQL snapshot path is behaviorally unchanged.
