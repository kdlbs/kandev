---
id: "01-agent-time"
specification_version: 1
title: "Measure agent time only"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-COSTS-STEP-USAGE-001
  - REQ-COSTS-STEP-USAGE-002
  - REQ-COSTS-STEP-USAGE-003
  - REQ-COSTS-STEP-USAGE-004
acceptance_criteria:
  - AC-COSTS-STEP-USAGE-001.3
  - AC-COSTS-STEP-USAGE-001.4
  - AC-COSTS-STEP-USAGE-002.2
  - AC-COSTS-STEP-USAGE-002.3
  - AC-COSTS-STEP-USAGE-002.6
  - AC-COSTS-STEP-USAGE-002.8
  - AC-COSTS-STEP-USAGE-003.5
  - AC-COSTS-STEP-USAGE-004.3
  - AC-COSTS-STEP-USAGE-004.6
  - AC-COSTS-STEP-USAGE-004.9
system_design:
  - ../../specs/costs/system-design/workflow-step-usage.md
---

# Task 01: Measure agent time only

## Summary

Make agent time the one reported duration and expose whether the task runs or waits for the user. Percentiles and range rules in Stats follow it. Remove elapsed, waiting and their evidence from both responses.

## In scope

- Agent time in the calculator, including open turns of sessions that wait for input.
- `agent_time` and `activity` in the task response, and `agent_time` in Stats.
- Typical and slow visit from agent time, also under agent and model filters.
- Range selection by overlapping work, without tasks that only waited.
- Removal of elapsed, waiting, unmerged agent, interval, waiting-reason and filtered fields from both responses.
- Removal of `workflow_waits.ended_at`, its trigger and backfill. This PR added them and has not merged.

## Out of scope

- Removal of pause and closure evidence. Agent time and the completed cohort need it.
- Changes to views.

## Acceptance

- Agent time does not grow while a session waits for input, with or without an open turn.
- A parallel or child agent keeps it growing during another turn's pause.
- The Stats benchmark stays within 2 seconds on both databases.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/stepusage/report.go",
    "apps/backend/internal/task/stepusage/measure.go",
    "apps/backend/internal/task/stepusage/input.go",
    "apps/backend/internal/task/stepusage/aggregate.go",
    "apps/backend/internal/task/stepusage/intervals.go",
    "apps/backend/internal/task/stepusage/report_test.go",
    "apps/backend/internal/task/stepusage/aggregate_test.go",
    "apps/backend/internal/task/stepusage/stepusagetest/dataset.go",
    "apps/backend/internal/task/repository/sqlite/step_usage_read.go",
    "apps/backend/internal/task/repository/sqlite/step_usage_read_test.go",
    "apps/backend/internal/task/repository/sqlite/step_usage_read_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/step_usage_bench_test.go",
    "apps/backend/internal/task/dto/step_usage.go",
    "apps/backend/internal/task/handlers/task_usage_workflow_test.go",
    "apps/backend/internal/analytics/dto/workflow_usage.go",
    "apps/backend/internal/analytics/handlers/workflow_usage_test.go",
    "apps/backend/internal/analytics/repository/sqlite/workflow_usage.go",
    "apps/backend/internal/analytics/repository/sqlite/workflow_usage_test.go",
    "apps/backend/internal/analytics/repository/sqlite/workflow_usage_postgres_test.go",
    "apps/backend/internal/analytics/repository/sqlite/workflow_usage_bench_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/task/repository/sqlite/step_usage_schema.go",
    "apps/backend/internal/analytics/handlers/workflow_usage.go",
    "apps/backend/internal/analytics/models/workflow_usage.go",
    "apps/backend/internal/task/service/service_usage.go"
  ],
  "deleted": [
    "apps/backend/internal/task/repository/sqlite/workflow_wait_end_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_end_postgres_test.go"
  ],
  "scenarios": [
    {
      "id": "agent-time-rules",
      "ac": [
        "AC-COSTS-STEP-USAGE-001.3",
        "AC-COSTS-STEP-USAGE-001.4",
        "AC-COSTS-STEP-USAGE-002.2",
        "AC-COSTS-STEP-USAGE-002.3",
        "AC-COSTS-STEP-USAGE-002.6"
      ],
      "setup": "visits with overlapping agents, a pause, a child in that pause, an open turn in a waiting session and an unknown end",
      "action": "calculate twice, one hour apart",
      "expected": "only time with a running agent counts, both results are equal while waiting, and unknown ends read partial",
      "check": "TestStepUsageReport",
      "surfaces": [],
      "risk": "high",
      "cadence": "early",
      "owner": "01-agent-time"
    },
    {
      "id": "activity-read",
      "ac": [
        "AC-COSTS-STEP-USAGE-001.4",
        "AC-COSTS-STEP-USAGE-003.5"
      ],
      "setup": "tasks with a running turn, a pending question, an idle session, a queued session and a closed task",
      "action": "read each breakdown on SQLite and PostgreSQL",
      "expected": "activity is running, waiting_for_user, waiting_for_user, absent and absent",
      "check": "TestStepUsageReadActivity and TestTaskWorkflowUsage",
      "surfaces": [],
      "owner": "01-agent-time"
    },
    {
      "id": "stats-agent-time",
      "ac": [
        "AC-COSTS-STEP-USAGE-004.3",
        "AC-COSTS-STEP-USAGE-004.6"
      ],
      "setup": "a turn that crosses into the range, a task that only waited and visits by two models",
      "action": "read Stats with and without a model filter",
      "expected": "the crossing turn is clipped, the waiting task is absent, and typical and slow visit match hand-calculated agent times",
      "check": "TestWorkflowUsageAggregate and TestWorkflowUsageRangeSelection",
      "surfaces": [],
      "owner": "01-agent-time"
    },
    {
      "id": "stats-latency-agent-time",
      "ac": [
        "AC-COSTS-STEP-USAGE-004.9"
      ],
      "setup": "reference dataset on SQLite and PostgreSQL",
      "action": "run both benchmarks",
      "expected": "Stats P95 is at most 2 seconds and the task read at most 300 milliseconds",
      "check": "BenchmarkWorkflowUsage and BenchmarkTaskStepUsage",
      "surfaces": [],
      "owner": "01-agent-time"
    },
    {
      "id": "old-times-removed",
      "ac": [
        "AC-COSTS-STEP-USAGE-002.8"
      ],
      "setup": "both responses for a task that waited",
      "action": "read them and search for the old field names",
      "expected": "no elapsed, waiting, segment or waiting-reason value exists",
      "check": "TestTaskWorkflowUsage and TestWorkflowUsageStats",
      "surfaces": [],
      "owner": "01-agent-time"
    }
  ]
}
```

## Verification

Each scenario above names its setup, action, effect and check.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -run '^TestStepUsageReport|^TestWorkflowUsageAggregate' ./internal/task/stepusage)
(cd apps/backend && go test -trimpath -tags fts5 -run '^TestStepUsageRead|^TestPostgresStepUsage' ./internal/task/repository/sqlite)
(cd apps/backend && go test -trimpath -tags fts5 -run '^TestTaskWorkflowUsage' ./internal/task/handlers)
(cd apps/backend && go test -trimpath -tags fts5 -run '^TestWorkflowUsage|^TestPostgresWorkflowUsage' ./internal/analytics/repository/sqlite)
(cd apps/backend && go test -trimpath -tags fts5 -run '^TestWorkflowUsageStats' ./internal/analytics/handlers)
(cd apps/backend && go test -trimpath -tags fts5 -run '^$' -bench '^BenchmarkTaskStepUsage$' ./internal/task/repository/sqlite)
(cd apps/backend && go test -trimpath -tags fts5 -run '^$' -bench '^BenchmarkWorkflowUsage$' ./internal/analytics/repository/sqlite)
```

## Files likely touched

The scenario inputs above are the full list.

## Dependencies

None

## Risks

- A session can wait for input with a turn that never closed. Counting it to now is the most likely failure, so its test comes first.
- PostgreSQL checks need the PostgreSQL test database. A skipped test is not a pass.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/costs/requirements/workflow-step-usage.md)
- [System design](../../specs/costs/system-design/workflow-step-usage.md)

## Results

```json
[
  {
    "id": "agent-time-rules",
    "attempt": 1,
    "observed": "Overlaps counted once, pauses and waiting sessions added nothing, unknown ends were partial.",
    "revision": "53d38ba051 plus uncommitted changes",
    "digest": "d355b82f4ccd3dd71dfc132bdef50bf847503187ed1160b7310b8e902e7e6037",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/go-stepusage.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/go-stepusage.log": "8214bfd6ce7c01c084b995d6e5b37bac7cda2f2a48457fc4ee16178d6907a7ec"
    }
  },
  {
    "id": "activity-read",
    "attempt": 1,
    "observed": "Activity read running, waiting_for_user or absent as expected on both databases.",
    "revision": "53d38ba051 plus uncommitted changes",
    "digest": "d355b82f4ccd3dd71dfc132bdef50bf847503187ed1160b7310b8e902e7e6037",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/go-task-repo.log",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/go-task-handlers.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/go-task-repo.log": "6acef68c3525edcc120ec6dccb538dba8756ea506bf6a39439fc4199c0b5303a",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/go-task-handlers.log": "0520b22866772ca97049ccc4c19b132ec7dcf210844bdb0a940f42d06f8913a3"
    }
  },
  {
    "id": "stats-agent-time",
    "attempt": 1,
    "observed": "Crossing turns were clipped, waiting tasks were absent and percentiles matched by hand on both databases.",
    "revision": "53d38ba051 plus uncommitted changes",
    "digest": "d355b82f4ccd3dd71dfc132bdef50bf847503187ed1160b7310b8e902e7e6037",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/go-stepusage.log",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/go-analytics.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/go-stepusage.log": "8214bfd6ce7c01c084b995d6e5b37bac7cda2f2a48457fc4ee16178d6907a7ec",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/go-analytics.log": "a5fb72cf6af48e49bc54a52ae18692cd8ff00a9e0c393dd0a27ed7c3fec01a10"
    }
  },
  {
    "id": "stats-latency-agent-time",
    "attempt": 1,
    "observed": "Stats P95 was 0.49 to 0.53 s on SQLite and 0.52 to 1.78 s on PostgreSQL. Task read P95 was 2 and 6 ms.",
    "revision": "53d38ba051 plus uncommitted changes",
    "digest": "d355b82f4ccd3dd71dfc132bdef50bf847503187ed1160b7310b8e902e7e6037",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/bench-stats.log",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/bench-task.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/bench-stats.log": "c7db6dd65cc4e134de885907af3a97723afb40b295021ec121bba3b768676802",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/bench-task.log": "a5e10845bbfdab7b1b2c1db4f918fb65696189b858082a4a5040c22957fcea1d"
    }
  },
  {
    "id": "old-times-removed",
    "attempt": 1,
    "observed": "Neither response contains an elapsed, waiting, segment or waiting-reason field.",
    "revision": "53d38ba051 plus uncommitted changes",
    "digest": "d355b82f4ccd3dd71dfc132bdef50bf847503187ed1160b7310b8e902e7e6037",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/go-task-handlers.log",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/go-analytics.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/go-task-handlers.log": "0520b22866772ca97049ccc4c19b132ec7dcf210844bdb0a940f42d06f8913a3",
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage-refresh/go-analytics.log": "a5fb72cf6af48e49bc54a52ae18692cd8ff00a9e0c393dd0a27ed7c3fec01a10"
    }
  }
]
```
