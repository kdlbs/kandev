---
id: "03-background-reads"
specification_version: 1
title: "Reduce background session decoding"
status: in_progress
wave: 1
depends_on: []
finishes_after: ["06-measurement-tooling"]
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RUNTIME-PROFILING-002
acceptance_criteria:
  - AC-PLATFORM-RUNTIME-PROFILING-002.2
system_design:
  - ../../specs/platform/system-design/runtime-profiling-performance.md
---

# Task 03: Reduce background session decoding

## Summary

Avoid duplicate watch-creation session loads and hydrate only classification fields for each task’s stalled-session sweep.

## In scope

Implement the design read inventory: one worktree projection per watch resolution, operation-local repository reuse, task-scoped stall projections retaining Metadata, and batched waiting-turn eligibility. Reload full sessions for settlement retry and verify original recovery identity.

## Out of scope

refreshStaleBranches and its double branch resolution, sweep-wide session batches, caches, cadence changes and relaxed liveness/CAS guards. Queue changes belong to order 12.

## Acceptance

- Watch targets and stall/recovery outcomes match the listed regressions and full-session baseline.
- Per-task read failures stay isolated; full reload/marker equality and immediate liveness/turn/executor checks prevent stale settlement.
- Consumer-level query/decode counts, speed comparisons and both database engines pass.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/event_handlers_github.go",
    "apps/backend/internal/orchestrator/event_handlers_github_monitoring_read_test.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/task/models/session_watch.go",
    "apps/backend/internal/orchestrator/event_handlers_github_test.go",
    "apps/backend/internal/orchestrator/event_handlers_github_checkout_test.go",
    "apps/backend/internal/orchestrator/event_handlers_github_multi_branch_assoc_test.go",
    "apps/backend/internal/orchestrator/event_handlers_github_watch_reconciliation_test.go",
    "apps/backend/internal/orchestrator/event_handlers_github_multi_branch_test.go",
    "apps/backend/internal/orchestrator/runtime_perf_test.go",
    "apps/backend/internal/orchestrator/runtime_perf_trace_test.go",
    "apps/backend/internal/task/service/active_session_stall.go",
    "apps/backend/internal/task/service/active_session_monitoring_test.go",
    "apps/backend/internal/task/repository/sqlite/session_monitoring.go",
    "apps/backend/internal/task/repository/sqlite/session_monitoring_runtime_perf_test.go",
    "apps/backend/internal/task/service/active_session_stall_test.go",
    "apps/backend/internal/task/service/archived_session_reconciliation.go",
    "apps/backend/internal/task/service/runtime_perf_test.go",
    "apps/backend/internal/task/service/runtime_perf_trace_test.go",
    "apps/backend/internal/task/repository/interface.go",
    "apps/backend/internal/task/repository/sqlite/session.go",
    "apps/backend/internal/task/repository/sqlite/session_monitoring_test.go",
    "apps/backend/internal/task/repository/sqlite/session_monitoring_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/postgres_schema_test.go",
    "apps/backend/internal/github/poller.go",
    "docs/plans/runtime-profiling-performance/measurement.md",
    "scripts/runtime-efficiency.py",
    "apps/web/e2e/helpers/runtime-sample.ts",
    "apps/web/e2e/helpers/runtime-efficiency.ts"
  ],
  "scenarios": [
    {
      "id": "03-background-reads-watch-parity",
      "ac": [
        "AC-PLATFORM-RUNTIME-PROFILING-002.2"
      ],
      "owner": "03-background-reads",
      "setup": "Single/multi-worktree, secondary repositories, checkout precedence and missing repository metadata.",
      "action": "Resolve watch targets and compare baseline targets; count session, task-repository and repository reads.",
      "expected": "Identical targets, at most one session projection per resolution and one read per repository within that operation.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator ./internal/task/service ./internal/task/repository/sqlite -run 'Test.*(PRWatch|SessionWatch|Stall|ActiveSessionSweep|MonitoringProjection|ResolveBranchForRepository|SearchingWatchIsPreservedForAnotherActiveCheckout|GitHubMultiBranchAssociationsCoexist|MonitoringReadInventory)' -count=1)",
      "surfaces": [],
      "risk": "standard",
      "cadence": "focused"
    },
    {
      "id": "03-background-reads-recovery-parity",
      "ac": [
        "AC-PLATFORM-RUNTIME-PROFILING-002.2"
      ],
      "owner": "03-background-reads",
      "setup": "Waiting/live siblings, pending remote owner, malformed metadata, partial settlement marker and a mid-sweep registration.",
      "action": "Run actual active-session sweep, inject per-task error, change marker on retry reload and register execution before heal.",
      "expected": "Only the affected task skips, successor/live sessions untouched and original partial settlement retries correctly.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator ./internal/task/service ./internal/task/repository/sqlite -run 'Test.*(PRWatch|SessionWatch|Stall|ActiveSessionSweep|MonitoringProjection|ResolveBranchForRepository|SearchingWatchIsPreservedForAnotherActiveCheckout|GitHubMultiBranchAssociationsCoexist|MonitoringReadInventory)' -count=1)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "03-background-reads-database-parity",
      "ac": [
        "AC-PLATFORM-RUNTIME-PROFILING-002.2"
      ],
      "owner": "03-background-reads",
      "setup": "SQLite and disposable PostgreSQL with ordered worktrees, state/metadata projections and active turns.",
      "action": "Run shared projection/turn eligibility scenarios on both engines.",
      "expected": "Equivalent ordering, fields and failure outcomes; PostgreSQL run cannot skip.",
      "check": "Run the explicit PostgreSQL and SQLite commands in Verification; missing DSN or skipped test blocks closure.",
      "surfaces": [],
      "risk": "standard",
      "cadence": "focused"
    },
    {
      "id": "03-background-reads-speed",
      "ac": [
        "AC-PLATFORM-RUNTIME-PROFILING-002.2"
      ],
      "owner": "03-background-reads",
      "setup": "Opt-in fixtures in orchestrator and task/service with real isolated repositories and test query counters.",
      "action": "Run exact Watch and Sweep fixtures, then integrated Linux driver.",
      "expected": "Reduced consumer work without loss of freshness or foreground speed; no repository-only claim.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5,runtimeperf ./internal/orchestrator -run '^TestRuntimeSpeedComparison03Watch$' -count=1 -v -timeout=7m)\n(cd apps/backend && go test -trimpath -tags fts5,runtimeperf,sqlite_trace ./internal/orchestrator -run '^TestRuntimeWatchSQLCounts$' -count=1 -v -timeout=7m)\n(cd apps/backend && go test -trimpath -tags fts5,runtimeperf ./internal/task/service -run '^TestRuntimeSpeedComparison03Sweep$' -count=1 -v -timeout=7m)\n(cd apps/backend && go test -trimpath -tags fts5,runtimeperf,sqlite_trace ./internal/task/service -run '^TestRuntimeSweepSQLCounts$' -count=1 -v -timeout=7m); follow measurement.md and the Verification commands for the disposition.",
      "surfaces": [],
      "risk": "standard",
      "cadence": "focused"
    }
  ]
}
```

## Verification

From the repository root after implementing the named new fixtures:

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator ./internal/task/service ./internal/task/repository/sqlite -run 'Test.*(PRWatch|SessionWatch|Stall|ActiveSessionSweep|MonitoringProjection|ResolveBranchForRepository|SearchingWatchIsPreservedForAnotherActiveCheckout|GitHubMultiBranchAssociationsCoexist|MonitoringReadInventory)' -count=1)
```

The same order owns a dedicated PostgreSQL file listed below, reusing the isolated
schema harness. The explicit test must fail on missing DSN, not skip. Run:

```bash
: "${KANDEV_TEST_POSTGRES_DSN:?Disposable PostgreSQL DSN with schema creation rights required}"
(cd apps/backend && go test -trimpath -tags fts5,postgres_integration ./internal/task/repository/sqlite -run '^TestPostgresMonitoringProjection$' -count=1 -v)
```

Performance fixtures live in the consumer package and carry the `runtimeperf` build
tag. They do not execute in ordinary or race CI suites. Each fixture implements only
the short consumer protocol in [measurement.md](measurement.md#consumer-measurements);
`-count=1` runs its bounded pairs once. It does not launch the integrated foreground
workload. An internal five-minute cap leaves cleanup room within `-timeout=7m`. Run:

```bash
(cd apps/backend && go test -trimpath -tags fts5,runtimeperf ./internal/orchestrator -run '^TestRuntimeSpeedComparison03Watch$' -count=1 -v -timeout=7m)
(cd apps/backend && go test -trimpath -tags fts5,runtimeperf,sqlite_trace ./internal/orchestrator -run '^TestRuntimeWatchSQLCounts$' -count=1 -v -timeout=7m)
(cd apps/backend && go test -trimpath -tags fts5,runtimeperf ./internal/task/service -run '^TestRuntimeSpeedComparison03Sweep$' -count=1 -v -timeout=7m)
(cd apps/backend && go test -trimpath -tags fts5,runtimeperf,sqlite_trace ./internal/task/service -run '^TestRuntimeSweepSQLCounts$' -count=1 -v -timeout=7m)
```

For a production candidate, follow the integrated comparison in
[measurement.md](measurement.md#integrated-comparison) once a runnable command exists (order 06 was cancelled). This host is macOS; the offered Linux runner must be idle and safely isolated.
User approval of the foreground margin is also unresolved. All four optimization
orders remain blocked from final closure until the margin, Linux evidence and
order 06 tooling obligations are satisfied. Local correctness is not a substitute.
Retain all failed and inconclusive runs.

The filter intentionally includes all `ActiveSessionSweep` cases, branch resolver,
checkout preservation and multi-branch association tests. Add `TestMonitoringReadInventory`
for query/decode counts and `TestMonitoringProjection` for typed row parity. Assert
no duplicate session load per watch resolution; no snapshot/worktree loads in normal
stall classification; one waiting-turn batch per task; and independent per-task
failures. Retry settlement must use a full reload with unchanged original marker.

## Files likely touched

- `apps/backend/internal/orchestrator/event_handlers_github.go`
- `apps/backend/internal/orchestrator/service.go`
- `apps/backend/internal/task/models/session_watch.go`
- `apps/backend/internal/orchestrator/event_handlers_github_test.go`
- `apps/backend/internal/orchestrator/event_handlers_github_monitoring_read_test.go`
- `apps/backend/internal/orchestrator/event_handlers_github_checkout_test.go`
- `apps/backend/internal/orchestrator/event_handlers_github_multi_branch_assoc_test.go`
- `apps/backend/internal/orchestrator/event_handlers_github_watch_reconciliation_test.go`
- `apps/backend/internal/orchestrator/event_handlers_github_multi_branch_test.go`
- `apps/backend/internal/orchestrator/runtime_perf_test.go`
- `apps/backend/internal/orchestrator/runtime_perf_trace_test.go`
- `apps/backend/internal/task/service/active_session_stall.go`
- `apps/backend/internal/task/service/active_session_monitoring_test.go`
- `apps/backend/internal/task/repository/sqlite/session_monitoring.go`
- `apps/backend/internal/task/repository/sqlite/session_monitoring_runtime_perf_test.go`
- `apps/backend/internal/task/service/active_session_stall_test.go`
- `apps/backend/internal/task/service/archived_session_reconciliation.go`
- `apps/backend/internal/task/service/runtime_perf_test.go`
- `apps/backend/internal/task/service/runtime_perf_trace_test.go`
- `apps/backend/internal/task/repository/interface.go`
- `apps/backend/internal/task/repository/sqlite/session.go`
- `apps/backend/internal/task/repository/sqlite/session_monitoring_test.go`
- `apps/backend/internal/task/repository/sqlite/session_monitoring_postgres_test.go`

## Dependencies

Local correctness and fixture work may start independently. Completion follows
order 06 for measurement tooling, plus this order’s own required Linux evidence
and the user-approved margin. Neither the profiling proxy nor the sleep-query
optimization is a prerequisite.

## Risks

A projection dropping recovery metadata, stale batching healing a live sibling, a corrupt unrelated snapshot changing notification or recovery effects, or a full reload applying settlement to a successor.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/platform/requirements/runtime-profiling-performance.md),
[design](../../specs/platform/system-design/runtime-profiling-performance.md), and
all source/test/context paths in Scenarios. Proposed new files are intentional.
Update inputs for any additional changed wiring or fixture before verification.

## Resume

```json
{
  "progress": "Watch target resolution now reads a two-field worktree projection once without hydrating full session snapshots, and reuses repository lookups within the operation. Stall classification uses a typed task-scoped projection with metadata and reloads the full session before retry settlement, checking its original marker and state/update identity. Waiting-session turn eligibility is batched per task for three or more waiting sessions using the existing authoritative-turn predicate; smaller cases keep individual reads, and recovery writes keep their immediate checks. A full task-session read now guards settlement retries and any notification, recovery or existing episode change, preserving failure behavior for corrupt snapshots before those effects.",
  "files": "internal/orchestrator/event_handlers_github.go, service.go and event_handlers_github_monitoring_read_test.go; internal/task/models/session_watch.go; internal/task/repository/interface.go and sqlite/session.go; sqlite/session_monitoring.go and associated tests; task/service/active_session_stall.go active_session_monitoring_test.go, active_session_stall_test.go and service/runtime_perf_test.go",
  "evidence": "Read-inventory tests observed two full session reads on the baseline and zero full session reads plus one worktree read after the change; the focused watch and branch regression filter, SQLite projection parity test and focused race test passed. The SQLite projection matches the full read including malformed metadata, batch turn eligibility matches individual reads including lifecycle-only turns and chunking, and the full prescribed watch, stall, changed-marker and per-task failure filter passes on SQLite, and the focused recovery suite also passes under the race detector. Preliminary local repository benchmarks measured individual vs batch at 21-26 vs 38-39 µs for one session, 43-51 vs 43-45 µs for two, 64-68 vs 47-54 µs for three, 222-227 vs 72-76 µs for ten and 2.13-2.28 vs 0.49-0.50 ms for 100. For 100 sessions with large synthetic snapshots, the repository projection measured 0.16-0.19 ms and 93,480 B versus 3.77-4.14 ms and about 3.05 MB. A real-service idle-waiting sweep comparison before the full-read effect guard passed five alternating one-second pairs for 1, 100 and 1000 sessions: median elapsed changes were -41.14%, -91.70% and -92.55%. The same five-pair fixture after the effect guard passed with median elapsed changes of -40.04%, -91.69% and -92.90%; the focused sweep and corruption regressions also passed under the race detector. The timing fixture counts repository method calls; a separate untimed SQLite trace counted 1004 SELECT statements for the full-read baseline and 4 for the projection and batch at 1000 idle waiting sessions. The watch resolver was also measured locally using an explicit model of the prior two full-session reads through the current resolver; five-pair median elapsed changes for 1, 100 and 1000 sessions were -66.02%, -72.39% and -72.68%. An untimed trace counted 9 SELECT statements for this modeled legacy path versus 6 for the current projection in the two-repository fixture. This model is not a source-build comparison of the original implementation. These are synthetic local measurements, not integrated acceptance evidence. PostgreSQL tests are present but require a configured test DSN.",
  "remaining": "PostgreSQL execution, a source-build watch comparison and Linux speed evidence remain. Corrupt snapshot tests now cover stalled notification, partial settlement and stall-episode preservation; investigate other transient-read-error behavior before claiming complete parity.",
  "next": "Run PostgreSQL parity and the source-build watch and Linux comparisons; investigate transient read failures before claiming full parity."
}
```

## Results

The watch read reduction and focused regressions pass. Corrupt snapshots reproduced three effect changes; the full-read guard passes the focused SQLite regression filter. The post-guard sweep fixture shows a local synthetic benefit and the focused race checks pass; PostgreSQL, source-build watch and integrated evidence remain incomplete. The work order remains in progress.
