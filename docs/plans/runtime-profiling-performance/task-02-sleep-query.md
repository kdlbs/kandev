---
id: "02-sleep-query"
specification_version: 1
title: "Avoid full session loads for sleep checks"
status: in_progress
wave: 1
depends_on: []
finishes_after: ["06-measurement-tooling"]
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RUNTIME-PROFILING-002
acceptance_criteria:
  - AC-PLATFORM-RUNTIME-PROFILING-002.1
system_design:
  - ../../specs/platform/system-design/runtime-profiling-performance.md
---

# Task 02: Avoid full session loads for sleep checks

## Summary

Replace sleep-prevention session hydration with a portable existence query and measure the actual sleep-service cost.

## In scope

Change SessionReader and its fakes, wire through system.Dependencies.TaskSessions and backendapp main.go, and preserve native lease/error behavior. The comparison tool belongs to order 06; this order owns its consumer fixture and evidence.

## Out of scope

Sleep policy, UI, native inhibitor implementations, polling intervals and production telemetry changes. Queue changes belong to order 12.

## Acceptance

- Working-state, database-query failure, startup and release cases retain their outcomes. Unrelated malformed snapshots no longer block a readable state check.
- SQLite and explicitly invoked PostgreSQL fixtures prove the same existence predicate.
- Consumer-level cost improves under the short protocol; any foreground non-inferiority claim needs a user-approved margin and sufficiently sensitive evidence. The short comparison cannot establish 1% non-inferiority. Missing required proof or an unresolved margin blocks closure.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/system/sleepinhibition/service.go",
    "apps/backend/internal/system/sleepinhibition/types.go",
    "apps/backend/internal/system/sleepinhibition/service_test.go",
    "apps/backend/internal/system/sleepinhibition/handler_test.go",
    "apps/backend/internal/system/sleepinhibition/runtime_perf_test.go",
    "apps/backend/internal/system/system.go",
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/task/repository/interface.go",
    "apps/backend/internal/task/repository/sqlite/session.go",
    "apps/backend/internal/task/repository/sqlite/session_working_test.go",
    "apps/backend/internal/task/repository/sqlite/session_working_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/postgres_schema_test.go",
    "docs/plans/runtime-profiling-performance/measurement.md",
    "scripts/runtime-efficiency.py",
    "apps/web/e2e/helpers/runtime-sample.ts",
    "apps/web/e2e/helpers/runtime-efficiency.ts"
  ],
  "scenarios": [
    {
      "id": "02-sleep-query-lease-parity",
      "ac": [
        "AC-PLATFORM-RUNTIME-PROFILING-002.1"
      ],
      "owner": "02-sleep-query",
      "setup": "All states, 1/100/1000 sessions, configured fake inhibitor and failing repository.",
      "action": "Invoke real service reconciliation including last-working-session transition, settings disable, restart and shutdown.",
      "expected": "Same normal-state and query-failure lease outcomes; malformed unrelated snapshots do not block readable state; no snapshots or worktrees decoded.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/system/sleepinhibition ./internal/task/repository/sqlite -run 'Test(Service|HasWorkingTaskSession)' -count=1)",
      "surfaces": [],
      "risk": "standard",
      "cadence": "focused"
    },
    {
      "id": "02-sleep-query-database-parity",
      "ac": [
        "AC-PLATFORM-RUNTIME-PROFILING-002.1"
      ],
      "owner": "02-sleep-query",
      "setup": "SQLite and disposable PostgreSQL schema with identical state fixtures.",
      "action": "Run existence query, mutate last working state, inject query failure and verify unrelated malformed snapshots do not block readable state.",
      "expected": "Engine parity and propagated failures; no skipped PostgreSQL proof.",
      "check": "Run the explicit PostgreSQL and SQLite commands in Verification; missing DSN or skipped test blocks closure.",
      "surfaces": [],
      "risk": "standard",
      "cadence": "focused"
    },
    {
      "id": "02-sleep-query-speed",
      "ac": [
        "AC-PLATFORM-RUNTIME-PROFILING-002.1"
      ],
      "owner": "02-sleep-query",
      "setup": "runtimeperf consumer fixture and controlled Linux integrated runner per measurement.md.",
      "action": "Measure real service reconciliation and invoke the new strict comparison driver.",
      "expected": "Useful target-work improvement and no measured foreground regression; explicit nonzero inconclusive verdict otherwise.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5,runtimeperf ./internal/system/sleepinhibition -run '^TestRuntimeSpeedComparison02$' -count=1 -v -timeout=7m); follow measurement.md and the Verification commands for the disposition.",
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
(cd apps/backend && go test -trimpath -tags fts5 ./internal/system/sleepinhibition ./internal/task/repository/sqlite -run 'Test(Service|HasWorkingTaskSession)' -count=1)
```

The same order owns a dedicated PostgreSQL file listed below, reusing the isolated
schema harness. The explicit test must fail on missing DSN, not skip. Run:

```bash
: "${KANDEV_TEST_POSTGRES_DSN:?Disposable PostgreSQL DSN with schema creation rights required}"
(cd apps/backend && go test -trimpath -tags fts5,postgres_integration ./internal/task/repository/sqlite -run '^TestPostgresHasWorkingTaskSession$' -count=1 -v)
```

Performance fixtures live in the consumer package and carry the `runtimeperf` build
tag. They do not execute in ordinary or race CI suites. Each fixture implements only
the short consumer protocol in [measurement.md](measurement.md#consumer-measurements);
`-count=1` runs its bounded pairs once. It does not launch the integrated foreground
workload. An internal five-minute cap leaves cleanup room within `-timeout=7m`. Run:

```bash
(cd apps/backend && go test -trimpath -tags fts5,runtimeperf ./internal/system/sleepinhibition -run '^TestRuntimeSpeedComparison02$' -count=1 -v -timeout=7m)
```

For a production candidate, follow the integrated comparison in
[measurement.md](measurement.md#integrated-comparison) once a runnable command exists (order 06 was cancelled). This host is macOS; the offered Linux runner must be idle and safely isolated.
User approval of the foreground margin is also unresolved. All four optimization
orders remain blocked from final closure until the margin, Linux evidence and
order 06 tooling obligations are satisfied. Local correctness is not a substitute.
Retain all failed and inconclusive runs.

## Files likely touched

- `apps/backend/internal/system/sleepinhibition/service.go`
- `apps/backend/internal/system/sleepinhibition/types.go`
- `apps/backend/internal/system/sleepinhibition/service_test.go`
- `apps/backend/internal/system/sleepinhibition/handler_test.go`
- `apps/backend/internal/system/sleepinhibition/runtime_perf_test.go`
- `apps/backend/internal/system/system.go`
- `apps/backend/internal/backendapp/main.go`
- `apps/backend/internal/task/repository/interface.go`
- `apps/backend/internal/task/repository/sqlite/session.go`
- `apps/backend/internal/task/repository/sqlite/session_working_test.go`
- `apps/backend/internal/task/repository/sqlite/session_working_postgres_test.go`

## Dependencies

Local correctness and fixture work can start independently. Completion follows
order 06 tooling and this order’s own Linux evidence and user-approved margin.
The profiling proxy is not a prerequisite.

## Risks

Releasing an existing lease after a failed read or classifying waiting sessions as working.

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
  "progress": "Implemented a narrow working-session existence query, wired sleep inhibition to it, and added SQLite state/cancellation and PostgreSQL parity fixtures. Added an opt-in five-pair real-consumer comparison using SQLite and a fake OS inhibitor.",
  "files": "Sleep inhibition service, interface and tests, including runtime_perf_test.go; task repository session.go and session_working tests; this work order.",
  "evidence": "The first focused SQLite test failed to compile because HasWorkingTaskSession did not exist. Focused sleep service and SQLite tests passed on the current dirty tree with GOMAXPROCS=2 and a private Go cache, including the malformed-unrelated-snapshot case. The PostgreSQL fixture compiles but has not run. The runtimeperf consumer comparison passed for 1, 100 and 1000 synthetic sessions, five alternating pairs each, with median reconciliation elapsed changes of -93.07%, -99.82% and -99.98% respectively. The fixture uses large snapshots and does not establish full-application non-inferiority. A subsequent repeat was inconclusive for 1000 sessions because only nine baseline operations completed in the half-second window. That failure was retained; before another trial the protocol was revised to use one-second windows for both variants. The one-second five-pair rerun passed for all three inventory sizes, with median elapsed changes of -93.42%, -99.81% and -99.98% respectively. These synthetic consumer measurements do not establish foreground non-inferiority.",
  "remaining": "PostgreSQL requires a disposable KANDEV_TEST_POSTGRES_DSN and the postgres_integration build tag. The original full-session read fails on malformed unrelated snapshot JSON, while the EXISTS query intentionally reconciles from readable state; the behavior difference is documented and has a dedicated fixture. Order 06, Linux comparison, user-selected performance margin and final implementation handoff remain outstanding.",
  "next": "Run the explicit PostgreSQL fixture and planned measurements in their required environments, then record receipts. Do not mark done until all gates pass."
}
```

## Results

The focused SQLite and sleep-inhibition tests passed. The PostgreSQL-tagged test
compiled with no tests selected; it was not run against PostgreSQL. The Kandev
binary built with `go build -trimpath -tags fts5`. The synthetic real-consumer comparison passed locally; full-application integrated verification remains unrun. This is not a completion receipt.
