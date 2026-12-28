---
id: "02-settlement"
specification_version: 1
title: "Classify automatic completion without a workflow action"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001
system_design:
  - ../../specs/tasks/system-design/workflow-explicit-completion-signal.md
acceptance_criteria:
  - AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.6
---

# Task 02: Classify automatic completion without a workflow action

## Summary

Trace nativeAsyncStepCompletionContext after owned closure. Classify proven canonical no-action cases separately in diagnostics while preserving the rejection and settlement path. Keep warnings for unknown identity and lookup failures.

## In scope

Native idle diagnostics and workflow ownership regression coverage.

## Out of scope

No new workflow moves, polling cadence, notification policy or storage schema.

## Acceptance

- One closure, waiting session, unchanged entry, no dispatch or spurious warning, successor untouched.
- One allowed move and receipt, zero blocked moves, malformed identity still warned.


## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/native_async_step_completion.go",
    "apps/backend/internal/orchestrator/native_async_step_completion_test.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go"
  ],
  "scenarios": [
    {
      "id": "unsigned",
      "ac": [
        "AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.6"
      ],
      "owner": "02-settlement",
      "setup": "canonical output on signal-gated entry with only on_enter and no signal",
      "action": "deliver idle twice, then replay after a newer turn starts",
      "expected": "one closure, waiting session, unchanged entry, no dispatch or spurious warning, successor untouched",
      "check": "SQLite TestNativeAsyncStepCompletionNoAction and captured logs",
      "surfaces": []
    },
    {
      "id": "signed",
      "ac": [
        "AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.6"
      ],
      "owner": "02-settlement",
      "setup": "current matching signal and move, plus stale entry, clarification and malformed submission controls",
      "action": "settle and redeliver the terminal",
      "expected": "one allowed move and receipt, zero blocked moves, malformed identity still warned",
      "check": "SQLite TestNativeAsyncStepCompletion suite and transition ledger",
      "surfaces": []
    }
  ]
}
```

## Verification

A replay can move a newer entry. Compare turn IDs, transition counts, signal receipts and entry dispatches before and after replay. Record failing then passing handler assertions and log levels. Nonvisual only. Preserve queued input precedence and verify cancellation and duplicate delivery.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'Test(NativeAsyncStepCompletion|MaintenanceOnlyCompletion)' ./internal/orchestrator)
git diff --check
```

## Files likely touched

- `apps/backend/internal/orchestrator/native_async_step_completion.go`
- `apps/backend/internal/orchestrator/native_async_step_completion_test.go`
- `apps/backend/internal/orchestrator/event_handlers_agent.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow.go`

## Dependencies

None.

## Risks

A replay can move a newer entry. Compare turn IDs, transition counts, signal receipts and entry dispatches before and after replay.

## Parallelism

`sequential`

## Inputs

Use the linked design and the existing fixtures listed in Scenarios.
Include any additional touched sources, translations and tests before recording evidence.

## Results

```json
[
  {
    "id": "unsigned",
    "attempt": 1,
    "revision": "f576f2dd2575 + local changes bound by digest",
    "digest": "ffe75f9a34517d69c95f53f9f20802d81652d2e42f97156d8ecc54c472f1807c",
    "observed": "Before the change, ready alone left the fixture RUNNING. The combined Go command in task 01 now passes TestNativeAsyncStepCompletionNoAction. Duplicate idle closes the turn, leaves step-a waiting and emits no incomplete identity warning. The successor regression preserves the newer turn.",
    "evidence": [
      "~/.cache/kdev-control/runs/parked-9a8aa699/go.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/parkred2"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/parked-9a8aa699/go.log": "eafb45b0021817045b156f4a78307b8b37aa8ee4c53f9e075f4adb58c0bffd57",
      "~/.cache/kdev-control/runs/parked-9a8aa699/parkred2": "c923fa2f4d298179eadbb56fa9b9f81ccba9eea26aa086a37223cb7a9460c7b6"
    }
  },
  {
    "id": "signed",
    "attempt": 1,
    "revision": "f576f2dd2575 + local changes bound by digest",
    "digest": "ffe75f9a34517d69c95f53f9f20802d81652d2e42f97156d8ecc54c472f1807c",
    "observed": "The combined Go run covers one review dispatch and receipt, delayed replay, clarification, queued input and maintenance. Removing harness identity still logs one warning.",
    "evidence": [
      "~/.cache/kdev-control/runs/parked-9a8aa699/go.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/parked-9a8aa699/go.log": "eafb45b0021817045b156f4a78307b8b37aa8ee4c53f9e075f4adb58c0bffd57"
    }
  },
  {
    "id": "unsigned",
    "attempt": 2,
    "revision": "661c9e0d3f25 + local changes bound by digest",
    "digest": "d8c93c65b97609b2dca0b121941cbc9eeffbabc12f1653f13029928770c05431",
    "observed": "Before the change, ready alone left the fixture RUNNING. The combined Go command in task 01 now passes TestNativeAsyncStepCompletionNoAction. Duplicate idle closes the turn, leaves step-a waiting and emits no incomplete identity warning. The successor regression preserves the newer turn.",
    "evidence": [
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-go.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-go.log": "ce38b0a4da30a37555c5ecd14de675cd92907372e937c22a60e82ffe516d70fe"
    },
    "resolution": "Rebased on main and reran the affected checks."
  },
  {
    "id": "signed",
    "attempt": 2,
    "revision": "661c9e0d3f25 + local changes bound by digest",
    "digest": "d8c93c65b97609b2dca0b121941cbc9eeffbabc12f1653f13029928770c05431",
    "observed": "The combined Go run covers one review dispatch and receipt, delayed replay, clarification, queued input and maintenance. Removing harness identity still logs one warning.",
    "evidence": [
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-go.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-go.log": "ce38b0a4da30a37555c5ecd14de675cd92907372e937c22a60e82ffe516d70fe"
    },
    "resolution": "Rebased on main and reran the affected checks."
  },
  {
    "id": "unsigned",
    "attempt": 3,
    "revision": "661c9e0d3f25 + local changes bound by digest",
    "digest": "d8c93c65b97609b2dca0b121941cbc9eeffbabc12f1653f13029928770c05431",
    "observed": "Before the change, ready alone left the fixture RUNNING. The combined Go command in task 01 now passes TestNativeAsyncStepCompletionNoAction. Duplicate idle closes the turn, leaves step-a waiting and emits no incomplete identity warning. The successor regression preserves the newer turn.",
    "evidence": [
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-go.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-go.log": "ce38b0a4da30a37555c5ecd14de675cd92907372e937c22a60e82ffe516d70fe"
    },
    "resolution": "Simplified the frontend selectors and merge branches to pass the commit lint limits, then reran frontend tests and browser journeys. Backend inputs kept the rebased Go evidence."
  },
  {
    "id": "signed",
    "attempt": 3,
    "revision": "661c9e0d3f25 + local changes bound by digest",
    "digest": "d8c93c65b97609b2dca0b121941cbc9eeffbabc12f1653f13029928770c05431",
    "observed": "The combined Go run covers one review dispatch and receipt, delayed replay, clarification, queued input and maintenance. Removing harness identity still logs one warning.",
    "evidence": [
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-go.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-go.log": "ce38b0a4da30a37555c5ecd14de675cd92907372e937c22a60e82ffe516d70fe"
    },
    "resolution": "Simplified the frontend selectors and merge branches to pass the commit lint limits, then reran frontend tests and browser journeys. Backend inputs kept the rebased Go evidence."
  }
]
```
