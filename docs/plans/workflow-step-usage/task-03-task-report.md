---
id: "03-task-report"
specification_version: 1
title: "Calculate and serve the task breakdown"
status: done
wave: 2
depends_on:
  - "01-usage-attribution"
  - "02-time-evidence"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-COSTS-STEP-USAGE-001
  - REQ-COSTS-STEP-USAGE-002
  - REQ-COSTS-STEP-USAGE-003
  - REQ-COSTS-STEP-USAGE-004
acceptance_criteria:
  - AC-COSTS-STEP-USAGE-001.2
  - AC-COSTS-STEP-USAGE-001.3
  - AC-COSTS-STEP-USAGE-001.4
  - AC-COSTS-STEP-USAGE-002.1
  - AC-COSTS-STEP-USAGE-002.2
  - AC-COSTS-STEP-USAGE-002.3
  - AC-COSTS-STEP-USAGE-002.4
  - AC-COSTS-STEP-USAGE-002.5
  - AC-COSTS-STEP-USAGE-002.6
  - AC-COSTS-STEP-USAGE-002.7
  - AC-COSTS-STEP-USAGE-002.8
  - AC-COSTS-STEP-USAGE-003.3
  - AC-COSTS-STEP-USAGE-004.8
  - AC-COSTS-STEP-USAGE-004.9
system_design:
  - ../../specs/costs/system-design/workflow-step-usage.md
---

# Task 03: Calculate and serve the task breakdown

## Summary

Add the shared calculator, the task endpoint and its live update event. Totals reconcile with the existing task usage total.

## In scope

- Pure `internal/task/stepusage` calculator.
- One-snapshot repository reader and authorized endpoint.
- Unknown-time rules, correction replay and the shared step name resolver.
- Pages of older visits.
- `task.usage_updated` event for task subscribers, including on turn start.
- Task query measurements on the reference dataset.

## Out of scope

- Rendered UI.
- Workspace statistics.

## Acceptance

- The two-visit fixture returns the issue's per-step and per-visit values.
- Token, cost and event rows plus Unattributed equal `GetTaskUsageTotals`, with corrections applied.
- Turn rows equal the separate distinct turn count.
- A legacy closed task returns the same report at two different clock times.
- Task P95 is at most 300 ms on both databases.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/stepusage/report.go",
    "apps/backend/internal/task/stepusage/intervals.go",
    "apps/backend/internal/task/stepusage/report_test.go",
    "apps/backend/internal/task/repository/sqlite/step_usage_read.go",
    "apps/backend/internal/task/repository/sqlite/step_usage_read_test.go",
    "apps/backend/internal/task/repository/sqlite/step_usage_read_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/step_usage_bench_test.go",
    "apps/backend/internal/task/service/service_usage.go",
    "apps/backend/internal/task/handlers/task_usage_handlers.go",
    "apps/backend/internal/task/handlers/task_usage_workflow_test.go",
    "apps/backend/internal/task/handlers/task_handlers.go",
    "apps/backend/internal/task/dto/step_usage.go",
    "apps/backend/internal/task/usage/writer.go",
    "apps/backend/internal/events/types.go",
    "apps/backend/internal/gateway/websocket/task_notifications.go",
    "apps/backend/pkg/websocket/actions.go",
    "apps/backend/internal/task/stepusage/measure.go",
    "apps/backend/internal/task/stepusage/input.go",
    "apps/backend/internal/task/stepusage/names.go",
    "apps/backend/internal/task/stepusage/evidence.go",
    "apps/backend/internal/gateway/websocket/task_notifications_test.go",
    "apps/backend/internal/gateway/websocket/task_usage_notifications.go",
    "apps/backend/internal/gateway/websocket/task_usage_notifications_test.go",
    "apps/backend/internal/task/stepusage/stepusagetest/dataset.go",
    "apps/backend/internal/task/service/service_usage_test.go"
  ],
  "scenarios": [
    {
      "id": "visit-report",
      "ac": [
        "AC-COSTS-STEP-USAGE-001.3",
        "AC-COSTS-STEP-USAGE-001.4",
        "AC-COSTS-STEP-USAGE-002.2",
        "AC-COSTS-STEP-USAGE-002.3",
        "AC-COSTS-STEP-USAGE-002.4",
        "AC-COSTS-STEP-USAGE-002.6",
        "AC-COSTS-STEP-USAGE-002.8"
      ],
      "owner": "03-task-report",
      "setup": "fixtures for parallel agents, cross-step turns, pauses, no-turn visits, cancel, reopen and unknown ends",
      "action": "calculate each report at a fixed time",
      "expected": "hand-computed visit times and turn counts",
      "check": "TestStepUsageReport",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "task-reconcile",
      "ac": [
        "AC-COSTS-STEP-USAGE-002.1",
        "AC-COSTS-STEP-USAGE-002.5",
        "AC-COSTS-STEP-USAGE-002.7"
      ],
      "owner": "03-task-report",
      "setup": "stored task with unpriced, unstamped and deleted-session usage, several events on one turn and a turn without usage",
      "action": "request the endpoint as an allowed and a forbidden user",
      "expected": "tokens, cost and event counts match GetTaskUsageTotals, turns match the distinct turn count, unknown stays distinct from zero, forbidden gets 404",
      "check": "TestTaskWorkflowUsage",
      "surfaces": []
    },
    {
      "id": "task-latency",
      "ac": [
        "AC-COSTS-STEP-USAGE-004.9"
      ],
      "owner": "03-task-report",
      "setup": "reference dataset on SQLite and PostgreSQL",
      "action": "read 200 tasks",
      "expected": "P95 at most 300 ms, with recorded plans and rows read",
      "check": "BenchmarkTaskStepUsage",
      "surfaces": []
    },
    {
      "id": "legacy-time",
      "ac": [
        "AC-COSTS-STEP-USAGE-001.3",
        "AC-COSTS-STEP-USAGE-002.6"
      ],
      "owner": "03-task-report",
      "setup": "legacy tasks at a fixed clock: completed without a closing event, reopened after an unrecorded closing, archived only, and a deleted session with surviving usage",
      "action": "calculate, advance the clock one day and calculate again",
      "expected": "closed reports do not change, affected elapsed and waiting are unavailable, active is partial, and sums are marked partial",
      "check": "TestStepUsageReportUnknownTime",
      "surfaces": []
    },
    {
      "id": "deleted-session-time",
      "ac": [
        "AC-COSTS-STEP-USAGE-001.2"
      ],
      "owner": "03-task-report",
      "setup": "a visit recorded after activation",
      "action": "calculate, delete its session and calculate again",
      "expected": "turns, active and waiting are unchanged",
      "check": "TestStepUsageReadDeletedSession",
      "surfaces": []
    },
    {
      "id": "correction-replay",
      "ac": [
        "AC-COSTS-STEP-USAGE-001.2",
        "AC-COSTS-STEP-USAGE-002.1"
      ],
      "owner": "03-task-report",
      "setup": "a stamped move from visit A to B, an add and an adjustment",
      "action": "read, delete the destination session, reread, then undo the move",
      "expected": "the amount stays in B until undo returns it to A, and every read reconciles",
      "check": "TestStepUsageReadCorrections",
      "surfaces": []
    },
    {
      "id": "name-provenance",
      "ac": [
        "AC-COSTS-STEP-USAGE-004.8"
      ],
      "owner": "03-task-report",
      "setup": "a locally deleted workflow, and a transferred task whose source workflow is then deleted, plus a row without provenance",
      "action": "read each task in its current workspace",
      "expected": "local names remain, the others share one generic row with their amounts and no foreign ID",
      "check": "TestStepUsageReadProvenance",
      "surfaces": []
    },
    {
      "id": "visit-pages",
      "ac": [
        "AC-COSTS-STEP-USAGE-003.3"
      ],
      "owner": "03-task-report",
      "setup": "a task with 240 visits",
      "action": "read the first page and follow the cursor",
      "expected": "200 then 40 visits, with totals and visit counts covering all 240",
      "check": "TestTaskWorkflowUsagePages",
      "surfaces": []
    }
  ]
}
```

## Verification

Each scenario above names its setup, action, effect and check.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -run '^TestStepUsageReport' ./internal/task/stepusage)
(cd apps/backend && go test -trimpath -tags fts5 -run '^TestStepUsageRead' ./internal/task/repository/sqlite)
(cd apps/backend && go test -trimpath -tags fts5 -run '^TestTaskWorkflowUsage' ./internal/task/handlers)
(cd apps/backend && go test -trimpath -tags fts5 -run '^$' -bench '^BenchmarkTaskStepUsage$' ./internal/task/repository/sqlite)
```

## Files likely touched

- `apps/backend/internal/task/stepusage/report.go`
- `apps/backend/internal/task/stepusage/intervals.go`
- `apps/backend/internal/task/stepusage/report_test.go`
- `apps/backend/internal/task/repository/sqlite/step_usage_read.go`
- `apps/backend/internal/task/repository/sqlite/step_usage_read_test.go`
- `apps/backend/internal/task/repository/sqlite/step_usage_read_postgres_test.go`
- `apps/backend/internal/task/repository/sqlite/step_usage_bench_test.go`
- `apps/backend/internal/task/service/service_usage.go`
- `apps/backend/internal/task/handlers/task_usage_handlers.go`
- `apps/backend/internal/task/handlers/task_usage_workflow_test.go`
- `apps/backend/internal/task/handlers/task_handlers.go`
- `apps/backend/internal/task/dto/step_usage.go`
- `apps/backend/internal/task/usage/writer.go`
- `apps/backend/internal/events/types.go`
- `apps/backend/internal/gateway/websocket/task_notifications.go`
- `apps/backend/pkg/websocket/actions.go`

## Dependencies

Task 01, Task 02.

## Risks

- Corrections load through a workspace-wide helper today. Scope that read if the benchmark shows a cost.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/costs/requirements/workflow-step-usage.md)
- [System design](../../specs/costs/system-design/workflow-step-usage.md)

## Results

```json
[
  {
    "id": "visit-report",
    "attempt": 1,
    "observed": "Visit, return, usage and time totals matched hand-computed values.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "1748658a42d45da4677a48ad07352bf869d04d307fe4a6538766ee11dbad0d96",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task03.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task03.log": "ed0907e137eaccdc5481aa36eceb99da1d26edca3303f6dd86f31faa5b9df07b"
    }
  },
  {
    "id": "task-reconcile",
    "attempt": 1,
    "observed": "Task report matched accepted usage totals and turn counts.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "1748658a42d45da4677a48ad07352bf869d04d307fe4a6538766ee11dbad0d96",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task03.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task03.log": "ed0907e137eaccdc5481aa36eceb99da1d26edca3303f6dd86f31faa5b9df07b"
    }
  },
  {
    "id": "task-latency",
    "attempt": 1,
    "observed": "P95 2.1 ms SQLite and 4.1 ms PostgreSQL for 156 rows per task, bound 300 ms.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "1748658a42d45da4677a48ad07352bf869d04d307fe4a6538766ee11dbad0d96",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/bench-task.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/bench-task.log": "06bc89becb3db0fd6de9263860b905df7affa109abce52dc7cbf925d2414d524"
    }
  },
  {
    "id": "legacy-time",
    "attempt": 1,
    "observed": "Legacy and unrecorded closing times stayed unknown or partial and drew no interval to now.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "1748658a42d45da4677a48ad07352bf869d04d307fe4a6538766ee11dbad0d96",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task03.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task03.log": "ed0907e137eaccdc5481aa36eceb99da1d26edca3303f6dd86f31faa5b9df07b"
    }
  },
  {
    "id": "deleted-session-time",
    "attempt": 1,
    "observed": "Totals were unchanged by session deletion on SQLite and PostgreSQL.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "1748658a42d45da4677a48ad07352bf869d04d307fe4a6538766ee11dbad0d96",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task03.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task03.log": "ed0907e137eaccdc5481aa36eceb99da1d26edca3303f6dd86f31faa5b9df07b"
    }
  },
  {
    "id": "correction-replay",
    "attempt": 1,
    "observed": "Moves, additions, adjustments, chained moves and undo reconciled.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "1748658a42d45da4677a48ad07352bf869d04d307fe4a6538766ee11dbad0d96",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task03.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task03.log": "ed0907e137eaccdc5481aa36eceb99da1d26edca3303f6dd86f31faa5b9df07b"
    }
  },
  {
    "id": "name-provenance",
    "attempt": 1,
    "observed": "Local names resolved, including stamp-only steps; foreign steps stayed generic.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "1748658a42d45da4677a48ad07352bf869d04d307fe4a6538766ee11dbad0d96",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task03.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task03.log": "ed0907e137eaccdc5481aa36eceb99da1d26edca3303f6dd86f31faa5b9df07b"
    }
  },
  {
    "id": "visit-pages",
    "attempt": 1,
    "observed": "Visit pages kept totals and returned older visits.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "1748658a42d45da4677a48ad07352bf869d04d307fe4a6538766ee11dbad0d96",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task03.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task03.log": "ed0907e137eaccdc5481aa36eceb99da1d26edca3303f6dd86f31faa5b9df07b"
    }
  }
]
```
