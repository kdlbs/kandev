---
id: "04-retention"
title: "Shorten retention writer occupancy"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-INTERACTION-LATENCY-003
acceptance_criteria:
  - AC-TASKS-INTERACTION-LATENCY-003.1
  - AC-TASKS-INTERACTION-LATENCY-003.2
system_design:
  - ../../specs/tasks/system-design/task-interaction-latency.md
---

# Task 04 · Shorten retention writer occupancy

## Summary

Reduce time spent checking protected delivery records while holding the SQLite writer. Keep the existing worker cadence and durable proofs.

## In scope

Extend the writer workload fixture with 9,000 protected candidates across
multiple streams, a later eligible page, mixed prompt and receipt frontiers
and a fixed foreground stream of 1,000 writes including cursor advances and
moves. Synchronize start and replay identical operation order and admission
rate. Add BenchmarkTaskRetentionContention. Time preflight, writer acquisition,
proof reload and commit. Record pool wait deltas and foreground acquisition
time separately. Finish a complete sweep for each trial.

Exercise the progress-only branch in the design only when repeated proof
reload dominates. Include a reset idle page, staggered wrap, newly eligible
earlier row, owner replacement, deadline, rollback, maintenance pause,
restart, stale replay and concurrent deletion. Test both stores. Preserve
the full writer path whenever proof or progress is uncertain.

## Out of scope

No changes to grace, replay window, cursor schema, writer pool, durability barriers, recovery authority or worker cadence. No manual maintenance.

## Acceptance

- For equal admitted and completed foreground work and cleanup coverage, reduce median cumulative foreground acquisition wait per sweep. Record writer hold time and actual progress. Do not count disabled or deferred work as a gain.
- Reset idle passes take no writer. Protected pages cannot hide later eligible records. Restart revisits released protections. Stale reads never authorize pruning or receipt retirement.
- Cancellation and failed commits publish no progress. Concurrent delivery, duplicate replay, claims, moves and read cursors converge correctly across SQLite and PostgreSQL.

## Verification

Use the [measurement protocol](plan.md#measurement-protocol) and run from the repository root.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/task/deliveryretention ./internal/task/repository/sqlite -run 'DeliveryRetention|RetentionControl|WorkerBatchCeiling|WriterWorkloadAttribution' -count=1 -v)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/repository/sqlite -run '^$' -bench '^BenchmarkTaskRetentionContention$' -benchtime=1x -count=5)
(cd apps/backend && go run ./cmd/sqlguard ./internal && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
```

## Files likely touched

- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_preflight.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_discovery.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_idle_preflight_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_concurrency_test.go`
- `apps/backend/internal/task/repository/sqlite/writer_workload_test.go`
- `apps/backend/internal/task/deliveryretention/worker_protected_sweep_test.go`

## Dependencies

None.

## Risks

Protected pages can become eligible during a scan. Revalidate under lock and retain the original mutation path. Preserve the 250 ms batch and five-second pass budgets.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/tasks/requirements/task-interaction-latency.md) and
[design](../../specs/tasks/system-design/task-interaction-latency.md).
Extend TestDeliveryRetentionSkipsWriterForUnexpiredReceipts and TestDeliveryRetentionWorkerStaggeredWrapYields. Apply [retention criteria 005.5–8](../../specs/platform/requirements/backend-agent-delivery-retention.md) and record lifecycle evidence.

## Results

Completed 2026-12-13. The preflight now returns the reader-verified protected
page (persisted start vector and phase, ordered discovery identities, wrap
flags, derived next progress) when no mutation is eligible. The writer then
opens a short transaction, locks the state row, reloads the persisted progress,
re-runs discovery, and compares the locked vector, phases, identities and wrap
state with that observation. Only on an exact match does it persist progress.
No replay checkpoint, payload, receipt, cursor, effect or eligibility proof is
mutated. A changed, incomplete or uncertain observation rolls back and takes
the ordinary locked proof path within the remaining budget; cancellation and
failed commits publish nothing. Reset idle pages still take no writer, and
existing wrap behavior revisits rows that become eligible behind the cursor.

Paired benchmark, 6 protected streams × 1,500 rows (9,000), 2,500 paced
foreground writes alternating delivery-cursor advances, task moves and read
cursor advances, 200-candidate pages, 70 batches, `-benchtime=1x -count=5`.
The benchmark timing and the claim were corrected after review: foreground
connection acquisition (the time to obtain a `*sql.Conn`) is measured separately
from SQL execution, the sweep timer covers only the sweep goroutine, and writes
are paced at 1 ms so the loop spans the sweep instead of finishing in a burst.
Both modes run in one process; the baseline forces the full locked proof path.

| Metric | Progress-only (median) | Full path (median) |
| --- | ---: | ---: |
| Sweep duration | 507.4 ms | 758.8 ms |
| Foreground connection acquisition | 79.5 ms | 304.3 ms |
| Foreground SQL execution | 246.7 ms | 253.1 ms |
| Total foreground wait | 328.4 ms | 556.7 ms |
| Allocations | 696k | 1.10M |

Connection acquisition improved in all five pairs. Every trial retired all 3
later eligible rows, kept the protected inbox at exactly 9,000 rows with every
protected cursor un-retired, and thereby proved the page cannot hide later
work. New tests cover the
progress-only commit, changed-state fallback with identical results, rollback
and cancellation publishing nothing, reset idle pages taking no writer, and a
later eligible page behind a protected page. SQLite and PostgreSQL code paths
share the contract tests; PostgreSQL was skipped here without
`KANDEV_TEST_POSTGRES_DSN`.

```bash
cd apps/backend && go test -trimpath -tags fts5 -race ./internal/task/repository/sqlite ./internal/task/deliveryretention -run 'DeliveryRetention|RetentionControl|WorkerBatchCeiling|WriterWorkloadAttribution' -count=1
cd apps/backend && go test -trimpath -tags fts5 ./internal/task/repository/sqlite -run '^$' -bench '^BenchmarkTaskRetentionContention$' -benchmem -benchtime=1x -count=5
cd apps/backend && go run ./cmd/sqlguard ./internal
cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1
```

All passed. Gap: the sweep timer covers preflight, writer acquisition, proof
reload and commit together; foreground acquisition and SQL execution are
reported separately, but proof-reload seconds inside each batch are not.
PostgreSQL contention was not exercised without a DSN.
