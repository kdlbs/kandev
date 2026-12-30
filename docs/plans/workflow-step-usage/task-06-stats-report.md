---
id: "06-stats-report"
specification_version: 1
title: "Calculate workspace step statistics"
status: done
wave: 4
depends_on:
  - "03-task-report"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-COSTS-STEP-USAGE-004
acceptance_criteria:
  - AC-COSTS-STEP-USAGE-004.1
  - AC-COSTS-STEP-USAGE-004.2
  - AC-COSTS-STEP-USAGE-004.3
  - AC-COSTS-STEP-USAGE-004.4
  - AC-COSTS-STEP-USAGE-004.5
  - AC-COSTS-STEP-USAGE-004.6
  - AC-COSTS-STEP-USAGE-004.7
  - AC-COSTS-STEP-USAGE-004.8
  - AC-COSTS-STEP-USAGE-004.9
system_design:
  - ../../specs/costs/system-design/workflow-step-usage.md
---

# Task 06: Calculate workspace step statistics

## Summary

Fold task reports into filtered workspace statistics and a contributing-task list. Measure both databases against the agreed bounds.

## In scope

- Two workspace endpoints with range, workflow, repository, profile and model filters.
- Totals, averages, percentiles, returns, model split, completion cohort and coverage.
- Task selection that includes visits spanning the range with no activity.
- Uncapped visit history and the shared step name resolver.
- Indexes and reference dataset measurements.

## Out of scope

- A cached projection. A missed bound returns to design.
- Rendered UI.

## Acceptance

- Step rows equal the sum of all contributing-task pages for the same filters.
- Unknown visits are excluded from median, P90 and sample size, and mark sums partial.
- Range edges, percentiles and cohorts match hand-computed fixtures.
- A 30-day report has P95 at most 2 seconds on both databases.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/stepusage/aggregate.go",
    "apps/backend/internal/task/stepusage/aggregate_test.go",
    "apps/backend/internal/analytics/repository/interface.go",
    "apps/backend/internal/analytics/repository/sqlite/workflow_usage.go",
    "apps/backend/internal/analytics/repository/sqlite/workflow_usage_test.go",
    "apps/backend/internal/analytics/repository/sqlite/workflow_usage_postgres_test.go",
    "apps/backend/internal/analytics/repository/sqlite/workflow_usage_bench_test.go",
    "apps/backend/internal/analytics/handlers/stats_handlers.go",
    "apps/backend/internal/analytics/handlers/workflow_usage_test.go",
    "apps/backend/internal/analytics/dto/workflow_usage.go",
    "apps/backend/internal/analytics/handlers/stats_authz_test.go",
    "apps/backend/internal/analytics/handlers/workflow_usage.go",
    "apps/backend/internal/analytics/models/workflow_usage.go",
    "apps/backend/internal/analytics/repository/sqlite/repository.go",
    "apps/backend/internal/backendapp/storage.go"
  ],
  "scenarios": [
    {
      "id": "stats-latency",
      "ac": [
        "AC-COSTS-STEP-USAGE-004.9"
      ],
      "owner": "06-stats-report",
      "setup": "reference dataset on SQLite and PostgreSQL, including tasks that only wait",
      "action": "run 30-day reports with and without filters",
      "expected": "P95 at most 2 s, with recorded plans, rows, memory and storage",
      "check": "BenchmarkWorkflowUsage",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "stats-definitions",
      "ac": [
        "AC-COSTS-STEP-USAGE-004.2",
        "AC-COSTS-STEP-USAGE-004.3",
        "AC-COSTS-STEP-USAGE-004.4",
        "AC-COSTS-STEP-USAGE-004.5",
        "AC-COSTS-STEP-USAGE-004.6"
      ],
      "owner": "06-stats-report",
      "setup": "tasks with range-crossing visits, returns, corrections and open work",
      "action": "aggregate for fixed ranges and filters",
      "expected": "hand-computed totals, medians, P90 and cohort cost",
      "check": "TestWorkflowUsageAggregate",
      "surfaces": []
    },
    {
      "id": "stats-isolation",
      "ac": [
        "AC-COSTS-STEP-USAGE-004.1",
        "AC-COSTS-STEP-USAGE-004.7",
        "AC-COSTS-STEP-USAGE-004.8"
      ],
      "owner": "06-stats-report",
      "setup": "two workspaces, a transferred task, unrelated tasks in the source workspace, a locally deleted workflow and history off",
      "action": "delete the transferred task's source workflow, then request reports, filter options and step tasks as each user",
      "expected": "local deleted names remain, the transferred task's own amounts appear under the generic row, and no unrelated foreign amounts, names or IDs appear anywhere",
      "check": "TestWorkflowUsageStats",
      "surfaces": []
    },
    {
      "id": "stats-long-history",
      "ac": [
        "AC-COSTS-STEP-USAGE-004.3",
        "AC-COSTS-STEP-USAGE-004.5"
      ],
      "owner": "06-stats-report",
      "setup": "one task waiting through the whole range, and one with 240 visits whose in-range activity is older than its newest 200 visits",
      "action": "request the bounded range",
      "expected": "the first adds clipped waiting time, the second adds its older activity, and returns use pre-range visits",
      "check": "TestWorkflowUsageRangeSelection",
      "surfaces": []
    },
    {
      "id": "stats-filter-scope",
      "ac": [
        "AC-COSTS-STEP-USAGE-004.7"
      ],
      "owner": "06-stats-report",
      "setup": "a task with $2 matching a model filter in one step and $3 outside it, plus enough tasks for two pages",
      "action": "request the row, every page and the task breakdown",
      "expected": "the task contributes $2, pages sum to the row and the breakdown is $5",
      "check": "TestWorkflowUsageStats",
      "surfaces": []
    }
  ]
}
```

## Verification

Each scenario above names its setup, action, effect and check.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -run '^TestWorkflowUsageAggregate$' ./internal/task/stepusage)
(cd apps/backend && go test -trimpath -tags fts5 -run '^TestWorkflowUsage' ./internal/analytics/repository/sqlite)
(cd apps/backend && go test -trimpath -tags fts5 -run '^TestWorkflowUsageStats' ./internal/analytics/handlers)
(cd apps/backend && go test -trimpath -tags fts5 -run '^$' -bench '^BenchmarkWorkflowUsage$' ./internal/analytics/repository/sqlite)
```

## Files likely touched

- `apps/backend/internal/task/stepusage/aggregate.go`
- `apps/backend/internal/task/stepusage/aggregate_test.go`
- `apps/backend/internal/analytics/repository/interface.go`
- `apps/backend/internal/analytics/repository/sqlite/workflow_usage.go`
- `apps/backend/internal/analytics/repository/sqlite/workflow_usage_test.go`
- `apps/backend/internal/analytics/repository/sqlite/workflow_usage_postgres_test.go`
- `apps/backend/internal/analytics/repository/sqlite/workflow_usage_bench_test.go`
- `apps/backend/internal/analytics/handlers/stats_handlers.go`
- `apps/backend/internal/analytics/handlers/workflow_usage_test.go`
- `apps/backend/internal/analytics/dto/workflow_usage.go`

## Dependencies

Task 03.

## Risks

- Tasks that wait through the whole range can outnumber active ones. Include them in the benchmark.
- Direct reads may miss the bound at scale. Run the benchmark before finishing filters and the task list.

## Parallelism

`parallel-safe with 05`

## Inputs

- [Requirements](../../specs/costs/requirements/workflow-step-usage.md)
- [System design](../../specs/costs/system-design/workflow-step-usage.md)

## Results

```json
[
  {
    "id": "stats-latency",
    "attempt": 1,
    "observed": "30-day P95 at most 1.3 s on SQLite and PostgreSQL, bound 2 s; 5000 tasks, 150k turns, 600k usage events, 342 MB, about 710 MB allocated per unfiltered report; plans logged. The dataset holds no child or pause rows.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "b247dcdde9a982aff328e01963502ad9b1c98635880f07cf17b005a06233e313",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/bench-stats.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/bench-stats.log": "79fd2776d90d7884073de635f5f49ca61b86fcce4510f8778c872ec59a3838ac"
    }
  },
  {
    "id": "stats-definitions",
    "attempt": 1,
    "observed": "Totals, medians, P90 and cohort cost matched hand-computed values.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "b247dcdde9a982aff328e01963502ad9b1c98635880f07cf17b005a06233e313",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task06.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task06.log": "9905240442d12fd0ea0341cc58a7bd6cd25ac38a7fba0bbcf872a1dfbdd997a9"
    }
  },
  {
    "id": "stats-isolation",
    "attempt": 1,
    "observed": "No foreign names, IDs or unrelated amounts appeared.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "b247dcdde9a982aff328e01963502ad9b1c98635880f07cf17b005a06233e313",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task06.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task06.log": "9905240442d12fd0ea0341cc58a7bd6cd25ac38a7fba0bbcf872a1dfbdd997a9"
    }
  },
  {
    "id": "stats-long-history",
    "attempt": 1,
    "observed": "Clipped waiting and older activity beyond 200 visits were included.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "b247dcdde9a982aff328e01963502ad9b1c98635880f07cf17b005a06233e313",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task06.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task06.log": "9905240442d12fd0ea0341cc58a7bd6cd25ac38a7fba0bbcf872a1dfbdd997a9"
    }
  },
  {
    "id": "stats-filter-scope",
    "attempt": 1,
    "observed": "Task pages summed to the filtered step row.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "b247dcdde9a982aff328e01963502ad9b1c98635880f07cf17b005a06233e313",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task06.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task06.log": "9905240442d12fd0ea0341cc58a7bd6cd25ac38a7fba0bbcf872a1dfbdd997a9"
    }
  }
]
```
