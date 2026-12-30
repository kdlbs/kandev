---
id: "01-usage-attribution"
specification_version: 1
title: "Keep step ownership on accepted usage"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-COSTS-STEP-USAGE-001
acceptance_criteria:
  - AC-COSTS-STEP-USAGE-001.1
  - AC-COSTS-STEP-USAGE-001.2
  - AC-COSTS-STEP-USAGE-001.5
  - AC-COSTS-STEP-USAGE-001.6
system_design:
  - ../../specs/costs/system-design/workflow-step-usage.md
---

# Task 01: Keep step ownership on accepted usage

## Summary

Store the originating step and visit on each accepted usage event and correction. Keep step names, workflow names and the source workspace on transitions. Later deletions no longer lose attribution.

## In scope

- Nullable columns on `task_usage_events` and `task_step_transitions`, for SQLite and PostgreSQL.
- Copy turn stamps in `AcceptTaskUsageEvent`, including late, duplicate and child events.
- Audit test for fresh, resumed, queued, automated, manual and child turn creation.
- `to_workspace_id` and name snapshots on transitions, never changed by a transfer.
- `step_stamps` on correction receipts, outside the reviewed payload and digests.
- Counter for usage accepted without a step stamp.

## Out of scope

- Backfill of existing rows.
- Changes to acceptance, pricing, deduplication or correction review.

## Acceptance

- Usage delivered after a step change stays with the visit that started its turn.
- Deleting the session preserves the stamped step and visit of usage and corrections.
- Correction digests and undo behave as before, including for receipts without stamps.
- Each transition keeps the workspace that owned its destination workflow.
- An upgraded database keeps old rows unchanged with NULL attribution.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/repository/sqlite/usage_events_schema.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_acceptance.go",
    "apps/backend/internal/task/repository/sqlite/step_usage_evidence_test.go",
    "apps/backend/internal/task/repository/sqlite/base_schema.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/task/repository/sqlite/step_transitions.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_projection_catalog.go",
    "apps/backend/internal/task/models/usage_event.go",
    "apps/backend/internal/costs/reconcile/apply.go",
    "apps/backend/internal/costs/reconcile/correction_step_stamps_test.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_recovery_schema.go",
    "apps/backend/internal/task/repository/sqlite/usage_corrections_read.go",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/task/repository/interface.go",
    "apps/backend/internal/task/repository/sqlite/usage_events.go",
    "apps/backend/internal/costs/reconcile/step_stamps.go",
    "apps/backend/internal/steptelemetry/metrics.go",
    "apps/backend/internal/steptelemetry/metrics_vars.go"
  ],
  "scenarios": [
    {
      "id": "late-usage",
      "ac": [
        "AC-COSTS-STEP-USAGE-001.1",
        "AC-COSTS-STEP-USAGE-001.6"
      ],
      "owner": "01-usage-attribution",
      "setup": "task moved from Implement to Review with the Implement turn open",
      "action": "deliver its usage twice after the move",
      "expected": "one row stamped with the Implement visit",
      "check": "TestUsageStepAttribution",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "session-deleted",
      "ac": [
        "AC-COSTS-STEP-USAGE-001.2",
        "AC-COSTS-STEP-USAGE-001.5"
      ],
      "owner": "01-usage-attribution",
      "setup": "stamped usage and a named step",
      "action": "delete the session, then the step",
      "expected": "usage keeps its visit and the transition keeps its name",
      "check": "TestUsageStepAttributionSurvivesDeletion",
      "surfaces": []
    },
    {
      "id": "correction-destination",
      "ac": [
        "AC-COSTS-STEP-USAGE-001.2"
      ],
      "owner": "01-usage-attribution",
      "setup": "usage in visit A and a destination turn in visit B",
      "action": "move it to B, delete the destination session, reread, then undo",
      "expected": "the receipt keeps the B stamp, both digests match the unstamped values and undo succeeds",
      "check": "TestCorrectionStepStamps",
      "surfaces": []
    },
    {
      "id": "workspace-provenance",
      "ac": [
        "AC-COSTS-STEP-USAGE-001.5"
      ],
      "owner": "01-usage-attribution",
      "setup": "one task in local workflow L and one transferred from workspace A to B",
      "action": "delete workflow L and the source workflow",
      "expected": "transitions keep their names with workspace L or A as recorded at entry",
      "check": "TestStepTransitionNames",
      "surfaces": []
    }
  ]
}
```

## Verification

Each scenario above names its setup, action, effect and check.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -run '^TestCorrectionStepStamps$' ./internal/costs/reconcile)
(cd apps/backend && go test -trimpath -tags fts5 -run '^(TestUsageStepAttribution|TestUsageStepAttributionSurvivesDeletion|TestStepTransitionNames|TestStepTransitionWritersArePinned)$' ./internal/task/repository/sqlite)
```

## Files likely touched

- `apps/backend/internal/task/repository/sqlite/usage_events_schema.go`
- `apps/backend/internal/task/repository/sqlite/usage_events_acceptance.go`
- `apps/backend/internal/task/repository/sqlite/usage_events_step_attribution_test.go`
- `apps/backend/internal/task/repository/sqlite/base_schema.go`
- `apps/backend/internal/task/repository/sqlite/base_migrations.go`
- `apps/backend/internal/task/repository/sqlite/step_transitions.go`
- `apps/backend/internal/task/repository/sqlite/step_transition_names_test.go`
- `apps/backend/internal/task/repository/sqlite/task_transfer_projection_catalog.go`
- `apps/backend/internal/task/models/usage_event.go`
- `apps/backend/internal/costs/reconcile/apply.go`
- `apps/backend/internal/costs/reconcile/correction_step_stamps_test.go`
- `apps/backend/internal/task/repository/sqlite/usage_events_recovery_schema.go`
- `apps/backend/internal/task/repository/sqlite/usage_corrections_read.go`

## Dependencies

None.

## Risks

- The acceptance transaction is a hot path. The stamp lookup must use the turn primary key.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/costs/requirements/workflow-step-usage.md)
- [System design](../../specs/costs/system-design/workflow-step-usage.md)

## Results

```json
[
  {
    "id": "late-usage",
    "attempt": 1,
    "observed": "Late, duplicate and child usage kept the originating turn visit.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "6fc5ddb3b33c17ca41287468319293f3af9ed7b768b450e00f0371b7e0969b1c",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task01.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task01.log": "2a771e82581ff42c8b19f00c5c874560c6b0f40ef77987331918d81f79ed782d"
    }
  },
  {
    "id": "session-deleted",
    "attempt": 1,
    "observed": "Stamped step and visit remained after session deletion.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "6fc5ddb3b33c17ca41287468319293f3af9ed7b768b450e00f0371b7e0969b1c",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task01.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task01.log": "2a771e82581ff42c8b19f00c5c874560c6b0f40ef77987331918d81f79ed782d"
    }
  },
  {
    "id": "correction-destination",
    "attempt": 1,
    "observed": "Corrections saved the destination turn stamp outside the digests.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "6fc5ddb3b33c17ca41287468319293f3af9ed7b768b450e00f0371b7e0969b1c",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task01.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task01.log": "2a771e82581ff42c8b19f00c5c874560c6b0f40ef77987331918d81f79ed782d"
    }
  },
  {
    "id": "workspace-provenance",
    "attempt": 1,
    "observed": "Transitions kept source workspace and names.",
    "revision": "9b4f51cd9b plus uncommitted changes",
    "digest": "6fc5ddb3b33c17ca41287468319293f3af9ed7b768b450e00f0371b7e0969b1c",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task01.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/workflow-step-usage/task01.log": "2a771e82581ff42c8b19f00c5c874560c6b0f40ef77987331918d81f79ed782d"
    }
  }
]
```
