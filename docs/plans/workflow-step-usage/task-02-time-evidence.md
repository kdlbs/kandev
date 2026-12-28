---
id: "02-time-evidence"
specification_version: 1
title: "Record closures, pauses and unknown turn ends"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-COSTS-STEP-USAGE-001
acceptance_criteria:
  - AC-COSTS-STEP-USAGE-001.2
  - AC-COSTS-STEP-USAGE-001.3
  - AC-COSTS-STEP-USAGE-001.4
  - AC-COSTS-STEP-USAGE-001.6
system_design:
  - ../../specs/costs/system-design/workflow-step-usage.md
---

# Task 02: Record closures, pauses and unknown turn ends

## Summary

Record when a task closes or reopens and when a turn waits for a person. Keep turn and child intervals when a session is deleted. This lets elapsed time stop and waiting be separated from execution.

## In scope

- `task_closure_events` and `task_turn_pauses` with transfer and deletion coverage.
- One closure helper for all state and archive mutators, with a source scan test.
- Pause writes for permission and clarification requests.
- `task_deleted_session_intervals`, copied in the session deletion transaction.
- `turn_end_unknown` metadata on abandoned turns.

## Out of scope

- Inferring past closure times.
- New waiting reasons beyond recorded sources.

## Acceptance

- Every mutator that changes closed status writes one event in its transaction.
- Each answered, expired or turn-ended request has one closed pause.
- Retries add no extra rows.
- Session deletion keeps every counted turn, child interval and pause, or rolls back.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/repository/sqlite/base_schema.go",
    "apps/backend/internal/task/repository/sqlite/task_closure_events.go",
    "apps/backend/internal/task/repository/sqlite/task_closure_writers_pin_test.go",
    "apps/backend/internal/task/repository/sqlite/step_usage_schema.go",
    "apps/backend/internal/task/repository/sqlite/step_usage_evidence_test.go",
    "apps/backend/internal/task/repository/sqlite/task.go",
    "apps/backend/internal/task/repository/sqlite/task_state_commit.go",
    "apps/backend/internal/task/repository/sqlite/task_state_batch_commit.go",
    "apps/backend/internal/task/repository/sqlite/completion_admission.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_projection_catalog.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_relations.go",
    "apps/backend/internal/task/service/service_messages.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/task/repository/sqlite/session.go",
    "apps/backend/internal/task/repository/sqlite/task_deleted_session_intervals.go",
    "apps/backend/internal/task/repository/sqlite/project_worker_archive.go",
    "apps/backend/internal/task/repository/sqlite/task_state_entry.go"
  ],
  "scenarios": [
    {
      "id": "closure-writers",
      "ac": [
        "AC-COSTS-STEP-USAGE-001.3"
      ],
      "owner": "02-time-evidence",
      "setup": "registered closed-status mutators",
      "action": "complete, cancel, archive and reopen through each path",
      "expected": "one event per change and none on rollback",
      "check": "TestTaskClosureWritersArePinned and TestTaskClosureEvents",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "pause-lifecycle",
      "ac": [
        "AC-COSTS-STEP-USAGE-001.4",
        "AC-COSTS-STEP-USAGE-001.6"
      ],
      "owner": "02-time-evidence",
      "setup": "an open turn with a question and a permission request",
      "action": "answer one twice and end the turn with the other open",
      "expected": "two closed pauses with no duplicates",
      "check": "TestTaskTurnPauses",
      "surfaces": []
    },
    {
      "id": "session-intervals",
      "ac": [
        "AC-COSTS-STEP-USAGE-001.2"
      ],
      "owner": "02-time-evidence",
      "setup": "a session with a turn without usage, a turn with usage, a child and a pause",
      "action": "delete the session, then repeat with a failing copy",
      "expected": "intervals and pause survive once, and the failed copy keeps the session",
      "check": "TestDeletedSessionIntervals",
      "surfaces": []
    }
  ]
}
```

## Verification

Each scenario above names its setup, action, effect and check.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -run '^(TestTaskClosureWritersArePinned|TestTaskClosureEvents|TestTaskTurnPauses|TestDeletedSessionIntervals|TestAbandonTurnMarksUnknownEnd)$' ./internal/task/repository/sqlite)
```

## Files likely touched

- `apps/backend/internal/task/repository/sqlite/base_schema.go`
- `apps/backend/internal/task/repository/sqlite/task_closure_events.go`
- `apps/backend/internal/task/repository/sqlite/task_closure_writers_pin_test.go`
- `apps/backend/internal/task/repository/sqlite/task_turn_pauses.go`
- `apps/backend/internal/task/repository/sqlite/task_turn_pauses_test.go`
- `apps/backend/internal/task/repository/sqlite/task.go`
- `apps/backend/internal/task/repository/sqlite/task_state_commit.go`
- `apps/backend/internal/task/repository/sqlite/task_state_batch_commit.go`
- `apps/backend/internal/task/repository/sqlite/completion_admission.go`
- `apps/backend/internal/task/repository/sqlite/workflow_wait.go`
- `apps/backend/internal/task/repository/sqlite/task_transfer_projection_catalog.go`
- `apps/backend/internal/task/repository/sqlite/task_transfer_relations.go`
- `apps/backend/internal/task/service/service_messages.go`
- `apps/backend/internal/backendapp/adapters.go`
- `apps/backend/internal/task/repository/sqlite/session.go`
- `apps/backend/internal/task/repository/sqlite/task_deleted_session_intervals.go`
- `apps/backend/internal/task/repository/sqlite/task_deleted_session_intervals_test.go`

## Dependencies

None.

## Risks

- Task state has many writers. The scan test must fail before the helper is wired, to prove that it detects them.
- Tasks 01 and 02 both edit the schema and transfer catalog, so do not run them in parallel.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/costs/requirements/workflow-step-usage.md)
- [System design](../../specs/costs/system-design/workflow-step-usage.md)

## Results

```json
[
  {
    "id": "closure-writers",
    "attempt": 1,
    "observed": "All closed-status writers are pinned; closures, kind changes and reopenings were recorded.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "8a804043c7f7cd5b8cfbf7cc7988ede79f57029c5c1d3e44780ebe735fbb4d3a",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task02.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task02.log": "c61a4f4a7b7a616a3449d6eea1565398b6ca414bfbb9f6337a872c6e8649a55d"
    }
  },
  {
    "id": "pause-lifecycle",
    "attempt": 1,
    "observed": "Permission and clarification pauses opened and closed as expected.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "8a804043c7f7cd5b8cfbf7cc7988ede79f57029c5c1d3e44780ebe735fbb4d3a",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task02.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task02.log": "c61a4f4a7b7a616a3449d6eea1565398b6ca414bfbb9f6337a872c6e8649a55d"
    }
  },
  {
    "id": "session-intervals",
    "attempt": 1,
    "observed": "Counted turn and child intervals were retained in the deletion transaction.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "8a804043c7f7cd5b8cfbf7cc7988ede79f57029c5c1d3e44780ebe735fbb4d3a",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task02.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task02.log": "c61a4f4a7b7a616a3449d6eea1565398b6ca414bfbb9f6337a872c6e8649a55d"
    }
  }
]
```
