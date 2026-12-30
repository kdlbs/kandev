---
id: "11-statement-reuse"
specification_version: 1
title: "Reuse SQLite prepared statements"
status: in_progress
wave: 2
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RUNTIME-PROFILING-002
acceptance_criteria:
  - AC-PLATFORM-RUNTIME-PROFILING-002.9
system_design:
  - ../../specs/platform/system-design/runtime-profiling-performance.md
---

# Task 11: Reuse SQLite prepared statements

## Summary

Statement preparation accounted for 27% of backend CPU in one streaming profile,
combining reads and writes; this is an upper bound, not a measured cache saving.

## In scope

Evaluate a pinned `mattn/go-sqlite3` release with `_stmt_cache_size`, reviewing
its bundled SQLite and behavior changes. Benchmark 0/32/64/128/256 entries against
real schema and runtime DSNs with foreign keys on. First compare old driver/cache 0
with new driver/cache 0 to isolate the upgrade. Separate reader SELECT, writer
SELECT inside an immediate transaction, writer INSERT/UPDATE and mixed variable-IN
traffic. Count distinct SQL texts per connection and measure warmed process RSS;
the driver cache lookup is linear and native statement memory is not Go heap.
Enable a bounded reader cache only if measured benefit and all speed and memory
gates pass. Enable a writer cache only if its SELECT cell independently benefits;
writes are not cached with foreign keys enabled. Retain the current driver and
settings if no candidate meets the gates. Never disable foreign keys.

## Out of scope

A hand-written cache in repositories, prepared handles for hot writes, disabling
foreign keys, PostgreSQL changes, query rewrites and caching on backup or migration
connections. Hot write handles require a separate measured change.

## Acceptance

Schema migration, FTS5 search, read-only connections, concurrent writers,
cancellation and variable `IN` lists behave as before. Repeated foreign-key
violations remain rejected. Real eligible SELECTs show less CPU time, write
traffic and foreground work do not slow, and process memory does not regress.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/go.mod",
    "apps/backend/go.sum",
    "apps/backend/internal/db/sqlite.go",
    "apps/backend/internal/db/sqlite_test.go",
    "apps/backend/internal/db/sqlite_runtime_perf_test.go",
    "apps/backend/internal/task/repository/sqlite/statement_reuse_runtime_perf_test.go"
  ],
  "scenarios": [
    {
      "id": "11-statement-reuse",
      "ac": [
        "AC-PLATFORM-RUNTIME-PROFILING-002.9"
      ],
      "owner": "11-statement-reuse",
      "setup": "Schema migration, FTS5 search, read-only connections, concurrent writers, cancellation and variable `IN` lists behave as before. Real queries show less CPU time and process memory does not regress.",
      "action": "Compare old and pinned new drivers with cache disabled, then 0/32/64/128/256 cache sizes against reader SELECT, writer SELECT, writes and mixed workloads with foreign keys on; enable only measured beneficial configurations.",
      "expected": "Behavior matches the baseline with no slower foreground result.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/db ./internal/task/repository/sqlite -count=1)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/db ./internal/task/repository/sqlite -count=1)
```

Add benchmarks under the `runtimeperf` build tag and follow
[measurement.md](measurement.md). Assert foreign-key violations on repeated writes,
schema-change/migration, FTS5 and cancellation. Record distinct SQL texts and RSS,
not just Go heap; measure 0/32/64/128/256 and the old/new driver control. Do not
claim unmeasured cache hits. A no-change result must retain its trial evidence.

## Files likely touched

- `apps/backend/go.mod`
- `apps/backend/go.sum`
- `apps/backend/internal/task/repository/sqlite/statement_reuse_runtime_perf_test.go`
- `apps/backend/internal/db/sqlite.go`
- `apps/backend/internal/db/sqlite_test.go`
- `apps/backend/internal/db/sqlite_runtime_perf_test.go`

## Dependencies

Local work can start now; completion requires measured proof, which this change does not provide.

## Risks

A stale or incorrectly reset cached statement returns wrong rows or holds a read transaction open; the driver upgrade changes SQLite behavior.

## Parallelism

`sequential`

## Inputs

[Evidence](evidence.md),
[requirements](../../specs/platform/requirements/runtime-profiling-performance.md)
and [design](../../specs/platform/system-design/runtime-profiling-performance.md).

## Results

Pending.
