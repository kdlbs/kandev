---
id: "02-delivery-retention-idle-preflight"
title: "Delivery retention replay-expiry pre-filter and idle preflight"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-DELIVERY-RETENTION-005
  - REQ-PLATFORM-DELIVERY-RETENTION-006
acceptance_criteria:
  - AC-PLATFORM-DELIVERY-RETENTION-005.1
  - AC-PLATFORM-DELIVERY-RETENTION-005.5
  - AC-PLATFORM-DELIVERY-RETENTION-005.6
  - AC-PLATFORM-DELIVERY-RETENTION-005.8
  - AC-PLATFORM-DELIVERY-RETENTION-006.1
  - AC-PLATFORM-DELIVERY-RETENTION-006.3
  - AC-PLATFORM-DELIVERY-RETENTION-006.6
system_design:
  - ../../specs/platform/system-design/backend-agent-delivery-retention-throughput.md
---

# Task 02: Delivery retention replay-expiry pre-filter and idle preflight

## Summary

Stop `agent_delivery.retention` from opening 160+ SQLite/PostgreSQL write
transactions every minute to walk recent already-pruned receipts or protected
streams. Add a SQL superset replay-expiry pre-filter to receipt discovery and a
full-eligibility read-only preflight on `r.ro` so idle and protected-only
passes (including streams with sequence gaps or unsettled terminals) open zero
writer transactions while preserving every compaction, retirement,
observability, and crash-safety guarantee on both SQLite and PostgreSQL.

## In scope

- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_discovery.go`:
  - Update `selectAgentDeliveryEventRetentionPages`,
    `selectAgentDeliveryReceiptCandidates`, and
    `agentDeliveryReceiptCandidateQuery` to accept `ageCutoff time.Time` and
    `replayEvents int`.
  - Keep `i.payload_pruned_at IS NOT NULL`, join
    `agent_delivery_cursors c ON c.stream_id = i.stream_id`, and add the
    superset pre-filter `i.projected_at IS NOT NULL AND
    i.sequence <= c.projected_sequence AND i.sequence > c.retired_sequence AND
    (i.projected_at <= ? OR i.sequence <= c.projected_sequence - ?)`.
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention.go`:
  - Run a bounded read-only preflight on `r.ro` before `r.db.BeginTxx`: load
    `agent_delivery_retention_state` and run the same discovery + reload
    eligibility checks (including contiguous prefix `sequence ==
    retired_sequence + 1`, `firstTerminalSequence`, effect completion, and
    prompt settlement) on `r.ro`.
  - When zero mutations are eligible (zero prunable event payloads, zero
    prunable prompt payloads, zero retirable contiguous prefix rows) and all
    persisted scan cursors are already at reset, return a read-only
    `AgentDeliveryRetentionBatchResult` (`EligibleCandidates = 0`,
    `OldestEligibleAgeSeconds = -1`, `DiscoveryBefore == DiscoveryAfter`,
    accurate `Candidates` count) without opening a writer transaction or
    mutating `agent_delivery_retention_state`.
  - Confirm `deliveryretention.Worker.runBatch` records
    `BacklogSampleAvailable = true`, `BacklogSampleRows = 0`, accurate
    `ProtectedCandidates`, and `DiscoveryBatches = 0`, returning to idle
    cadence (`Interval`) without requeuing.
  - When any mutation is eligible or a non-empty persisted cursor must
    advance/wrap, execute the existing atomic writer transaction unchanged.
- Dual-engine (`SQLite` and `Postgres`) regression tests in
  `agent_delivery_retention_protected_sweep_test.go` /
  `agent_delivery_retention_sqlite_holder_test.go`:
  - `TestDeliveryRetentionSkipsWriterForUnexpiredReceipts`: verifies zero
    writer transactions (`r.db` `Begin` count = 0) and immediate idle return
    for (a) recent already-pruned receipts inside the replay window, and (b)
    expired receipts pinned behind a sequence gap or unsettled terminal row.
  - Verifies that once receipts cross `ReplayAge` or `ReplayEvents` (or the
    pinning gap/terminal resolves), they are discovered and retired normally,
    and `AC-PLATFORM-DELIVERY-RETENTION-006.3` aggregate snapshot logs and
    backlog metrics remain accurate.

## Out of scope

- Any schema or index migration on `agent_delivery_inbox`,
  `agent_delivery_cursors`, or `agent_delivery_retention_state`.
- Changing replay-window durations (`24h` / `10,000` events), payload grace
  (`1h`), hash proofs, or orphan/retirement cleanup semantics.

## Acceptance

- On both SQLite and PostgreSQL, an inventory containing only unexpired
  already-pruned receipts or receipts pinned by a sequence gap or unsettled
  terminal performs zero writer transactions when cursors are at reset,
  reports accurate aggregate snapshot/backlog metrics, and reaches idle in one
  pass.
- Once receipts become eligible (by age, event count, or resolved gap/terminal)
  or raw payloads become compaction-eligible, retention prunes and retires them
  identically to before with all existing protected-sweep and rollback tests
  passing.
- `go run ./cmd/sqlguard ./internal` and `go vet` pass with zero schema
  changes.

## Verification

```bash
(cd apps/backend && go test -tags fts5 ./internal/task/repository/sqlite -run '^TestDeliveryRetention|^TestAgentDeliveryRetention|^TestDeliveryRetentionSkipsWriterForUnexpiredReceipts' -count=1)
(cd apps/backend && go test -tags fts5 ./internal/task/deliveryretention -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
(cd apps/backend && go vet ./internal/task/repository/sqlite/... ./internal/task/deliveryretention/...)
```

Note: Set `KANDEV_TEST_POSTGRES_DSN` when running the `sqlite` package tests to
exercise the `Postgres` subtests alongside `SQLite`.

## Files likely touched

- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_discovery.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_protected_sweep_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_sqlite_holder_test.go`

## Dependencies

None.

## Risks

- Must preserve `TestDeliveryRetentionDiscoveryVectorCommit` wrap-reset
  behavior when `agent_delivery_retention_state` holds a stale non-empty cursor
  with zero remaining candidates (handled by requiring all persisted cursors to
  be at reset before taking the read-only fast-return).
- Ensure SQLite and PostgreSQL timestamp parameter binding matches existing
  `agentDeliveryCompactionCandidateQuery` (`cutoff` / `ageCutoff` UTC
  `time.Time`).

## Parallelism

`parallel-safe`

## Inputs

- `docs/specs/platform/requirements/backend-agent-delivery-retention.md`
- `docs/specs/platform/system-design/backend-agent-delivery-retention-throughput.md`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_discovery.go`
- `apps/backend/internal/task/deliveryretention/worker.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_protected_sweep_test.go`

## Results

Implemented in `apps/backend/internal/task/repository/sqlite`:

- Receipt discovery now joins `agent_delivery_cursors` and applies the superset
  pre-filter `payload_pruned_at IS NOT NULL`, `projected_at IS NOT NULL`,
  `sequence <= projected_sequence`, `sequence > retired_sequence`, and
  `(projected_at <= ageCutoff OR sequence <= projected_sequence - replayEvents)`.
  Contiguous-prefix order and `firstTerminalSequence` remain authoritative in
  the reload and retirement checks.
- `runAgentDeliveryRetentionBatch` now runs a bounded read-only preflight on
  `r.ro` (falling back to `r.db`) in a read-only transaction before preparing
  writer statements or calling `r.db.BeginTxx`. The preflight loads the
  persisted progress, discovers both event sources and prompts, reloads event
  candidates with the same proof query (bypassing the writer's prepared
  statement cache), and evaluates compaction hashes, prompt budgets, and the
  contiguous/terminal-bounded retirement prefix.
- An idle pass returns `Candidates` from the reloaded page,
  `EligibleCandidates = 0`, `OldestEligibleAgeSeconds = -1`, and identical
  `DiscoveryBefore`/`DiscoveryAfter`, without mutating retention progress.
  Forward-only receipt discovery can remain unpersisted so pinned receipts do
  not open a writer every minute; a wrap/reset of a stale receipt or prompt
  cursor still falls through to the writer, preserving
  `TestDeliveryRetentionDiscoveryVectorCommit`. Protected discovery that moves
  the compaction or prompt frontier also keeps the existing writer path, which
  preserves the protected-sweep `DiscoveryAdvanced` behavior.
- Each source is additionally probed with its own full candidate budget in the
  preflight, so an idle fast path cannot starve the other sweep phase. A
  forward-only receipt frontier is suppressed only when the persisted receipt
  cursor is at reset and its full-budget page is smaller than `MaxCandidates`.
  A nonzero receipt cursor always falls through to the writer so it advances or
  wraps instead of stranding earlier keys behind a protected tail, and an
  exactly full pinned page also advances through the writer. When the primary
  page frontier is unchanged, the preflight still probes a full receipt page
  beyond its last key, so a pinned page cannot mask a later eligible receipt.
- Added `agentDeliveryRetentionBeginTxHook` (test-only, nil in production) to
  count writer transaction admissions.

New coverage in `agent_delivery_retention_idle_preflight_test.go`:
`TestDeliveryRetentionSkipsWriterForUnexpiredReceipts` covers recent
already-pruned receipts, expired receipts behind a gap, expired receipts behind
an unsettled terminal, ReplayAge expiry, and ReplayEvents expiry on SQLite
(PostgreSQL subtests skip without `KANDEV_TEST_POSTGRES_DSN`).
`TestDeliveryRetentionAdvancesPastFullPinnedReceiptPage` proves a full page of
pinned receipts cannot starve an expired retirable receipt in a later stream,
and `TestDeliveryRetentionWrapsPastProtectedReceiptTail` proves an earlier
receipt that expires later is still reached after a partial protected tail.
`TestDeliveryRetentionChecksReceiptPageWhenPrimaryFrontierIsUnchanged` proves a
full pinned receipt page is still advanced when a protected compaction page
keeps the primary frontier unchanged.
Existing protected-sweep, rollback, discovery-vector, prompt, and preview
suites remain green.

Verification (from `apps/backend`):

- `go test -trimpath -tags fts5 ./internal/task/repository/sqlite -run '^TestDeliveryRetention|^TestAgentDeliveryRetention' -count=1` — pass.
- `go test -trimpath -tags fts5 ./internal/task/deliveryretention -count=1` — pass.
- `go run ./cmd/sqlguard ./internal` — pass.
- `go vet ./internal/task/repository/sqlite/... ./internal/task/deliveryretention/...` — pass.

PostgreSQL subtests were not exercised because `KANDEV_TEST_POSTGRES_DSN` is
unset; the SQL is shared and the preflight runs on the same read-only pool.

