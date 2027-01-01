---
created: 2026-12-08
status: done
requirements:
  - REQ-PLATFORM-SQLITE-READER-POOL-001
  - REQ-PLATFORM-SQLITE-READER-POOL-002
  - REQ-PLATFORM-SQLITE-FILE-HYGIENE-001
  - REQ-PLATFORM-DELIVERY-RETENTION-005
  - REQ-PLATFORM-DELIVERY-RETENTION-006
  - REQ-UI-MESSAGE-QUEUE-AUTO-MERGE-OVERRIDE-001
  - REQ-PLATFORM-INTERACTIVE-READS-004
  - REQ-PLATFORM-EXPECTED-RUNTIME-LOG-SEVERITY-001
system_design:
  - ../../specs/platform/system-design/sqlite-reader-pool.md
  - ../../specs/platform/system-design/sqlite-file-hygiene.md
  - ../../specs/platform/system-design/backend-agent-delivery-retention-throughput.md
  - ../../specs/ui/system-design/message-queue-automation-controls.md
  - ../../specs/platform/system-design/interactive-read-availability.md
  - ../../specs/platform/system-design/expected-runtime-log-severity.md
legacy_specs: []
---

# Implementation Plan: Instance Performance and DB Contention

## Overview

Eliminate the highest-impact SQLite/PostgreSQL contention, redundant write
storms, slow inbox scans, and high-volume background log noise observed on a
long-running 18.0 GiB Kandev instance — with **zero schema migrations**,
**zero durability relaxation**, and **first-class SQLite and PostgreSQL
support**:

1. **Task 01:** Raise the SQLite default read-only pool from 4 to 8 and set
   safe connection-local memory pragmas (`temp_store = MEMORY`, bounded
   `cache_size`, drop unused `_cache=shared` on the single-connection writer),
   preserving `AC-PLATFORM-SQLITE-FILE-HYGIENE-001.3` (default reader
   `journal_size_limit`, no WAL/durability pragmas on readers, PostgreSQL
   untouched).
2. **Task 02:** Add a SQL superset replay-expiry pre-filter to
   `agent_delivery.retention` receipt discovery and a full-eligibility
   read-only preflight on `r.ro` so idle or protected-only passes (including
   streams with gaps or unsettled terminal boundaries) open zero writer
   transactions on both SQLite and PostgreSQL.
3. **Task 03:** Run `messagequeue.sqliteRepository.Snapshot` (`message.queue.get`)
   on the read-only pool `r.ro` for SQLite with a repository-owned monotonic
   `statusGenerations` counter (evicted on session/task purge), so queue reads
   never block on the single SQLite writer, while preserving PostgreSQL's
   transactional row-locked `nextStatusGenerationTx` path for multi-instance
   ordering.
4. **Task 04:** Measure baseline SQLite and PostgreSQL query plans and
   benchmarks for `clarificationBundleTableExpr`, apply a zero-migration query
   optimization only where measured cost improves without regressing long-lived
   active sessions, and filter metadata-only `session.state_changed` frames
   (no non-empty `message.payload.new_state`, e.g., `context_window` updates)
   in `useNeedsYouInboxWsRefresh`.
5. **Task 05:** Downgrade no-op comparison-target reconciliation and routine
   push-redirect logs to `DEBUG` and suppress fast (`< 250 ms`) `2xx` HTTP
   debug logs on the five high-frequency `agentctl-instance` poll endpoints.

Order rationale: Wave 1 tasks (Tasks 01, 02, 03, 05) touch disjoint packages
and independently eliminate writer/reader contention and log I/O. Wave 2
(Task 04) follows Task 02 sequentially solely to avoid merge/test churn in
`apps/backend/internal/task/repository/sqlite/` (their edited files are
disjoint).

## Scope

### In scope

- Safe, connection-local SQLite performance pragmas (`temp_store = MEMORY`,
  writer `cache_size = -32768`, reader `cache_size = -16384`), dropping
  `_cache=shared` on the single-connection writer, and raising default
  `sqliteReaderConns` from 4 to 8 (PostgreSQL completely unaffected).
- Dual-engine (SQLite + PostgreSQL) superset replay-expiry pre-filter and
  full-eligibility read-only preflight in `agent_delivery.retention` with zero
  schema changes.
- Engine-aware `messagequeue.Snapshot`: read-only `r.ro` path on single-process
  SQLite (including `ro == db` storeconformance fixtures); unchanged
  transactional `nextStatusGenerationTx` path on multi-instance PostgreSQL.
- Measurement-gated dual-engine (SQLite + PostgreSQL) clarification inbox query
  optimization with zero schema migrations, plus frontend WS filtering of
  metadata-only `session.state_changed` frames (`!message.payload.new_state`)
  without affecting `use-pr-attention-controller.ts`.
- Log-volume reduction for no-op comparison-target reconciliations, routine
  workspace-group push redirects, and fast `2xx` `agentctl-instance` polling
  endpoints.

### Out of scope

- Any database schema migration, index rebuild, `VACUUM`, `auto_vacuum`, or
  relaxation of `journal_mode=WAL`, `synchronous=NORMAL`,
  `journal_size_limit`, `wal_autocheckpoint`, or `mmap_size`.
- Caching `GET /api/v1/github/repos/:owner/:repo/merge-access` (explicitly
  prohibited by `TestService_MergeAccessUsesTargetAndDoesNotCachePermissions`
  and `AC-INTEGRATIONS-GITHUB-PR-MERGE-QUEUE-001.15`–`.18`).
- Automatic deletion of `recovery_notice_pending` markers on disposition
  mismatch (requires live-row proof before changing recovery durability).
- `agentctl-control` (`internal/agentctl/server/api/control_server.go`) HTTP
  request logging (volume is minor compared to `agentctl-instance`).
- Changing `POST /api/v1/tasks/:id/archive` synchronous teardown semantics or
  rendered UI layout/copy.

## Technical approach

### 1. SQLite connection-local pragmas & default reader pool (Task 01)

- `apps/backend/internal/db/sqlite.go`:
  - Update `defaultSQLiteReaderConns` from `4` to `8`.
  - Keep `sqliteWriterDriverName = "sqlite3_kandev_writer"` and extend
    `applyWriterPragmas` to execute `PRAGMA journal_size_limit = 67108864`,
    `PRAGMA temp_store = MEMORY`, and `PRAGMA cache_size = -32768`.
  - Register `sqliteReaderDriverName = "sqlite3_kandev_reader"` with
    `applyReaderPragmas` executing `PRAGMA temp_store = MEMORY` and
    `PRAGMA cache_size = -16384` (leaving reader `journal_size_limit` at
    SQLite's default and adding no WAL/durability pragmas per
    `AC-PLATFORM-SQLITE-FILE-HYGIENE-001.3`).
  - Remove `&_cache=shared` from `OpenSQLite`'s writer DSN.
- `apps/backend/internal/common/config/source.go`:
  - Update `sqliteReaderConnsDefault` from `4` to `8`.
- `apps/backend/internal/db/sqlguard/exemptions.json`:
  - Register `applyReaderPragmas` alongside `applyWriterPragmas`.
- **Simplicity & safety:** Uses the exact `ConnectHook` / `driver.ExecerContext`
  pattern established by `database-hygiene` Task 01, preserving `CGO_ENABLED=0`
  builds and touching zero on-disk structures or PostgreSQL paths.

### 2. Delivery retention superset pre-filter & read-only idle preflight (Task 02)

- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_discovery.go`:
  - Pass `ageCutoff time.Time` and `replayEvents int` to
    `selectAgentDeliveryReceiptCandidates` / `agentDeliveryReceiptCandidateQuery`.
  - Keep `i.payload_pruned_at IS NOT NULL`, join
    `agent_delivery_cursors c ON c.stream_id = i.stream_id`, and require
    `i.projected_at IS NOT NULL AND i.sequence <= c.projected_sequence AND
    i.sequence > c.retired_sequence AND (i.projected_at <= ? OR
    i.sequence <= c.projected_sequence - ?)`. This is a superset pre-filter
    (contiguous prefix order and `firstTerminalSequence` remain enforced in
    candidate reload/retirement checks).
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention.go`:
  - Before `r.db.BeginTxx`, run a bounded read-only preflight on `r.ro` using
    `workCtx`: read `agent_delivery_retention_state` and run the same
    discovery + reload eligibility evaluation (including contiguous prefix
    `sequence == retired_sequence + 1` and `firstTerminalSequence` checks) on
    `r.ro`.
  - When zero mutations are eligible (zero prunable event payloads, zero
    prunable prompt payloads, zero retirable contiguous prefix rows) and all
    persisted cursors are already at reset (`!lastCompactionAt.Valid`,
    `lastStreamID == ""`, `lastSubmissionID == ""`), return a read-only
    `AgentDeliveryRetentionBatchResult` (`EligibleCandidates = 0`,
    `OldestEligibleAgeSeconds = -1`, `DiscoveryBefore == DiscoveryAfter`,
    accurate `Candidates` count for protected reporting) without opening a
    writer transaction or mutating `agent_delivery_retention_state`.
  - `deliveryretention.Worker.runBatch` treats `DiscoveryBefore == DiscoveryAfter`
    with zero removals as `committedRetentionWork = 0`, records
    `BacklogSampleAvailable = true` and `BacklogSampleRows = 0`, does not
    requeue the phase, and returns to idle `Interval` (60 s).
  - Whenever any mutation is eligible or a non-empty persisted cursor must
    advance/wrap, fall through to the existing atomic writer transaction with
    every lock, reload, hash proof, and rollback guard unchanged.
- **Database engine parity:**

| Engine | Discovery SQL (superset pre-filter) | Idle preflight | Write transaction path |
| --- | --- | --- | --- |
| SQLite | `i.payload_pruned_at IS NOT NULL` + `JOIN agent_delivery_cursors` + sequence/expiry bounds | Runs full eligibility on `r.ro` (zero writer tx on idle, gaps, or unsettled terminals) | Existing atomic `r.db.BeginTxx` |
| PostgreSQL | Identical rebound SQL | Runs full eligibility on `r.ro` (zero write tx / dead-tuple churn on idle) | Existing atomic `r.db.BeginTxx` |

### 3. Read-only queue snapshots on SQLite with PostgreSQL parity (Task 03)

- `apps/backend/internal/orchestrator/messagequeue/repository_sqlite.go`:
  - Add a mutex-protected `statusGenerations map[string]int64` counter on
    `sqliteRepository`, evicted on `PurgeSession` and `PurgeTask`.
  - Keep `Snapshot()`'s existing transactional `r.db` + `guardActiveTaskTx` +
    `lockSessionTx` + `nextStatusGenerationTx` path unchanged when
    `dialect.IsPostgres(r.db.DriverName())` is true (multi-instance MVCC with
    row-level locks, no global writer bottleneck).
  - On SQLite (`!dialect.IsPostgres(r.db.DriverName())`), execute `Snapshot()`
    in a read-only snapshot transaction on `ro` (`r.ro`, falling back to `r.db`
    if nil; also compatible with `ro == r.db` as used by `storeconformance`)
    under `r.withSessionLock(identity.SessionID)`:
    - Call a new read-only helper `guardActiveTaskReadTx` (`SELECT EXISTS`
      against `tasks WHERE id = ? AND archived_at IS NULL`, no `UPDATE`),
      existing read-only `guardSessionTransferTx`, and `validateSessionIdentityTx`.
    - Read entries, pending move, and `queue_session_state` (`auto_run`,
      `auto_merge_override`, `auto_merge_revision`, `status_generation`,
      `session_incarnation_id`), returning incarnation-default policy values if
      the stored incarnation differs.
    - Compute `nextGen = max(persistedGen, r.statusGenerations[sessionID]) + 1`
      in memory on `r` before releasing the read tx.
  - Because `Snapshot` is the sole writer of `queue_session_state.status_generation`
    (`repository_sqlite.go:2518`), persisted `status_generation` stops advancing
    on SQLite. Cross-restart ordering remains safe because `status_epoch` is a
    fresh random process-start UUID and `isStaleQueueSnapshot` in
    `apps/web/lib/state/slices/session/session-slice.ts:1266-1280` rejects
    `generation <= previous` only when `statusEpoch === previous.statusEpoch`.

### 4. Clarification inbox query & metadata-only WS filter (Task 04)

- `apps/backend/internal/task/repository/sqlite/clarification_bundle_query.go`:
  - First capture baseline `EXPLAIN QUERY PLAN` (SQLite), `EXPLAIN` (PostgreSQL),
    and `clarification_read_reference_bench_test.go` measurements in Results.
  - Evaluate candidate zero-migration rewrites (e.g., pushing workspace and
    non-terminal session filters before `GROUP BY` while keeping the sparse
    `idx_messages_clarification_bundle` partial index, vs probing the partial
    index per active session) and adopt only a rewrite that improves measured
    cost on large completed history **without** regressing long-lived active
    sessions with thousands of non-clarification messages.
  - Retain shared `nonTerminalSessionPredicate` alignment with
    `claimActiveClarificationBundle` so list and claim cannot drift, and
    preserve exact parity across SQLite and PostgreSQL.
- `apps/web/hooks/domains/needs-you-inbox/use-inbox-ws-refresh.ts` &
  `apps/web/hooks/domains/needs-you-inbox/use-needs-you-inbox-controller.ts`:
  - `client.on(event, handler)` delivers the WS message envelope
    `BackendMessageMap[BackendMessageType]` (`{ id?, type, action, payload }`;
    verified in `apps/web/lib/ws/client.ts:1561`).
  - Extend `UseInboxWsRefreshOptions` with optional
    `shouldRefresh?: (event: BackendMessageType, message: BackendMessageMap[BackendMessageType]) => boolean`
    (defaulting to always refresh, leaving `use-pr-attention-controller.ts`
    completely unaffected).
  - In `useNeedsYouInboxWsRefresh` (inside `use-needs-you-inbox-controller.ts`),
    pass a predicate returning `false` for `session.state_changed` when
    `message.payload?.new_state` is not a non-empty string (mirroring
    `maybeFanOutOfficeRefetch` in `apps/web/lib/ws/handlers/agent-session.ts:238-253`
    and filtering metadata-only `context_window` / compaction frames), while
    returning `true` for all real state transitions (`new_state` present) and
    `session.pending_action_changed`.

### 5. Reduce background & poll log noise (Task 05)

- `apps/backend/internal/github/service_comparison_target.go` &
  `apps/backend/internal/gitlab/service_comparison_target.go`:
  - Log `ComparisonTargetSameRepository` and `ComparisonTargetNoMatch` at
    `Debug`; keep `ComparisonTargetMatched` and `ComparisonTargetAmbiguous` at
    `Info` and failures at `Warn`.
- `apps/backend/internal/orchestrator/event_handlers_git.go`:
  - Log `"redirecting push-detected PR/MR association to workspace group owner"`
    at `Debug`.
- `apps/backend/internal/common/httpmw/logging.go` &
  `apps/backend/internal/agentctl/server/api/server.go`:
  - Define `defaultQuietPathSlowThreshold = 250 * time.Millisecond` and add
    `RequestLoggerWithQuietPaths(log, serverName, slowThreshold, quietPaths...)`
    (leaving `RequestLogger` unchanged for all other servers, including
    `agentctl-control`).
  - Configure `agentctl-instance` with `defaultQuietPathSlowThreshold` and
    quiet paths `/health`, `/api/v1/status`, `/api/v1/system/metrics`,
    `/api/v1/agent/delivery`, and `/api/v1/agent/delivery/stream/ack`. Suppress
    `DEBUG` emission only when `status >= 200 && status < 300` and
    `latency < slowThreshold`; slow quiet-path `2xx` requests
    (`latency >= slowThreshold`) retain `DEBUG` logging, `>= 400` responses
    (except 404/499) retain `WARN`, and all non-quiet endpoints keep existing
    logging.

## Tests

- **Task 01 (`AC-PLATFORM-SQLITE-READER-POOL-001.1..001.5`, `002.1..002.3`, `AC-PLATFORM-SQLITE-FILE-HYGIENE-001.3`):**
  - `apps/backend/internal/db/sqlite_test.go`: `TestSQLiteWriterAndReaderPerformancePragmas` (initial + `driver.ErrBadConn` replacement, writer `journal_size_limit`, reader default `journal_size_limit`, default 8 reader conns).
  - `apps/backend/internal/common/config/source_test.go`: `TestSQLiteReaderConnsStartupResolution`, `TestSQLiteReaderConnsPostgresIgnoresInvalidValues`.
  - `apps/backend/internal/persistence/provider_legacy_test.go`: reader-pool wiring tests.
- **Task 02 (`AC-PLATFORM-DELIVERY-RETENTION-005.1`, `.5`, `.6`, `.8`, `006.1`, `.3`, `.6`):**
  - `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_protected_sweep_test.go`: `TestDeliveryRetentionProtectedSweepRepository`, `TestDeliveryRetentionDiscoveryVectorCommit`, plus new `TestDeliveryRetentionSkipsWriterForUnexpiredReceipts` (unexpired receipts + gap/unsettled-terminal ineligible rows -> zero writer transactions on SQLite and PostgreSQL).
- **Task 03 (`AC-UI-MESSAGE-QUEUE-AUTO-MERGE-OVERRIDE-001.5`, `.13`, `.15`, `.19`, `.24`, `.26`):**
  - `apps/backend/internal/orchestrator/messagequeue/service_snapshot_test.go`: existing snapshot tests + new `TestSQLiteSnapshotDoesNotBlockOnHeldWriter`, `TestSQLiteSnapshotSharedHandleStoreConformance`, `TestSQLiteSnapshotEvictsGenerationOnPurge`, and `TestPostgresSnapshotUsesTransactionalGeneration`.
- **Task 04 (`AC-PLATFORM-INTERACTIVE-READS-004.2`, `.3`, `.4`, `.7`, `.8`):**
  - `apps/backend/internal/task/repository/sqlite/clarification_bundle_query_test.go`, `clarification_bundle_query_postgres_test.go`, and `clarification_read_reference_bench_test.go`: baseline vs optimized plans/benchmarks on completed history and long-lived active sessions + SQLite/PostgreSQL parity.
  - `apps/web/hooks/domains/needs-you-inbox/use-needs-you-inbox-controller.test.tsx` & `use-pr-attention-controller.test.tsx`: metadata-only `session.state_changed` (missing `new_state`) ignored; real `new_state` transitions and `session.pending_action_changed` still refresh; `use-pr-attention-controller` unaffected.
- **Task 05 (`AC-PLATFORM-EXPECTED-RUNTIME-LOG-SEVERITY-001.25`, `.26`):**
  - `apps/backend/internal/common/httpmw/logging_test.go`: fast quiet-path `2xx` suppressed; slow quiet-path `2xx` logged at `DEBUG`; `4xx`/`5xx` logged at `WARN`; non-quiet paths unchanged.
  - `apps/backend/internal/github/service_comparison_target_test.go`, `apps/backend/internal/gitlab/service_comparison_target_test.go`, and orchestrator observer test: no-op `Debug` vs state-changing `Info`.

## E2E tests

No rendered UI layout, copy, or user-visible interaction changes. Existing
clarification-inbox background refresh E2E
(`apps/web/e2e/tests/chat/needs-you-inbox-background-refresh.spec.ts`) remains
valid and covers `AC-PLATFORM-INTERACTIVE-READS-004.4` end-to-end.

## Work orders

- [x] [Task 01: SQLite connection-local pragmas and default reader pool](task-01-sqlite-pragmas-and-reader-pool.md)
- [x] [Task 02: Delivery retention replay-expiry pre-filter and idle preflight](task-02-delivery-retention-idle-preflight.md)
- [x] [Task 03: Read-only SQLite queue snapshots with PostgreSQL parity](task-03-readonly-sqlite-queue-snapshot.md)
- [x] [Task 04: Clarification inbox query optimization and metadata-only WS filter](task-04-clarification-inbox-query-and-ws-filter.md)
- [x] [Task 05: Reduce high-volume background and poll log noise](task-05-reduce-background-log-noise.md)

## Verification results

All five work orders are implemented on SQLite; PostgreSQL paths share the same
SQL and pool code but were not exercised because `KANDEV_TEST_POSTGRES_DSN` is
unset.

- Task 01: `go test ./internal/db ./internal/common/config ./internal/persistence`
  focused runs pass; `sqlguard`, `go vet`, and `CGO_ENABLED=0 go build ./internal/db/`
  pass.
- Task 02: retention repository suites
  (`^TestDeliveryRetention|^TestAgentDeliveryRetention`) and
  `./internal/task/deliveryretention` pass; the idle preflight test covers
  unexpired, gap-pinned, unsettled-terminal, ReplayAge, and ReplayEvents
  scenarios with zero writer admissions on idle passes, and full/partial
  protected receipt pages cannot starve later or earlier streams.
- Task 03: the full `./internal/orchestrator/messagequeue` package and focused
  snapshot/identity suites pass, including the new held-writer, shared-handle,
  eviction, legacy-unbound incarnation, prior-incarnation, and
  concurrent-service generation tests; `storeconformance` passes.
- Task 04: the SQLite clarification suite and the clarification reference
  benchmark were recorded; the baseline plan already scans the sparse partial
  index, so no SQL rewrite was adopted. The web inbox and PR-attention suites
  pass (31 tests) with metadata-only `session.state_changed` frames ignored.
- Task 05: `./internal/common/httpmw`, comparison-target tests in `./internal/github`
  and `./internal/gitlab`, and the orchestrator redirect log test pass; `go vet`
  is clean across the touched packages.
- Cross-cutting: `go run ./cmd/sqlguard ./internal` reports no findings and no
  unused exemptions. The full `./internal/task/repository/sqlite` package,
  `./internal/persistence/storeconformance`, and the touched backend package
  suites pass; `golangci-lint --new-from-rev` reports 0 issues.
- Frontend: `pnpm --filter @kandev/web run typecheck` and the changed-file
  Oxlint run pass; the inbox and PR-attention Vitest suites pass (31 tests).


## Risks

- **SQLite memory ceiling:** Worst-case lazily allocated SQLite page cache is
  ~160 MiB at the default of 8 readers (`8 × 16 MiB + 32 MiB` writer), and up
  to ~1.06 GiB (`64 × 16 MiB + 32 MiB`) when an operator explicitly sets the
  maximum `database.sqliteReaderConns: 64`. Operators on constrained hosts can
  lower `database.sqliteReaderConns` to 1–4.
- **Delivery retention gap/terminal edge cases:** Because the SQL receipt filter
  is a superset pre-filter, the read-only preflight must evaluate the full
  contiguous-prefix and `firstTerminalSequence` eligibility before deciding to
  open a writer transaction, otherwise streams with gaps or unsettled terminals
  would still open a writer transaction every minute.
- **Clarification query plan tradeoffs:** Driving from `idx_messages_session_id`
  can regress long-lived active sessions with thousands of non-clarification
  messages; Task 04 gates any SQL rewrite on baseline vs optimized plans and
  benchmarks on both SQLite and PostgreSQL.
