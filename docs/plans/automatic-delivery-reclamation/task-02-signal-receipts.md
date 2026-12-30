---
id: "02-signal-receipts"
specification_version: 1
title: "Settle turns that end without a signal"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-DELIVERY-RECLAMATION-004
acceptance_criteria:
  - AC-PLATFORM-DELIVERY-RECLAMATION-004.1
  - AC-PLATFORM-DELIVERY-RECLAMATION-004.2
  - AC-PLATFORM-DELIVERY-RECLAMATION-004.3
system_design:
  - ../../specs/platform/system-design/automatic-delivery-reclamation.md
---

# Task 02. Settle turns that end without a signal

## Summary

Record the actual decision when a turn ends on a signal-gated step without a
matching signal. This stops new terminals from staying unsettled.

## In scope

- Record the existing no-transition outcome for the bound effect when the signal gate or the workflow owner check refuses a closed turn only because it has no signal.
- Keep every other deferral, including native asynchronous completion of the same turn.

## Out of scope

New outcomes, historical repair, changes to signal storage and changes to workflow transitions.

## Acceptance

- A turn without a signal settles once, and the task stays on its step.
- A late or racing signal advances the workflow exactly once.
- Other deferrals write no receipt.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/agent_delivery_effect.go",
    "apps/backend/internal/orchestrator/agent_delivery_missing_signal_step_test.go",
    "apps/backend/internal/orchestrator/agent_delivery_missing_signal_test.go",
    "apps/backend/internal/orchestrator/agent_delivery_step_completion_test.go",
    "apps/backend/internal/orchestrator/event_handlers_step_completion.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/native_async_step_completion.go",
    "apps/backend/internal/orchestrator/native_async_step_completion_test.go",
    "apps/backend/internal/orchestrator/step_completion_entry.go",
    "apps/backend/internal/orchestrator/step_completion_receipt.go",
    "docs/specs/platform/system-design/delivery-settlement-replay.md"
  ],
  "scenarios": [
    {
      "id": "missing",
      "ac": [
        "AC-PLATFORM-DELIVERY-RECLAMATION-004.1"
      ],
      "owner": "02-signal-receipts",
      "setup": "Bind a durable terminal to a turn on a signal-gated step.",
      "action": "End the turn without a signal, reconcile, then restart and replay the terminal.",
      "expected": "One no-transition receipt exists. The terminal and submission are fully settled. The task stays on the step and waits for input.",
      "check": "TestMissingSignalSettlesTurn",
      "surfaces": []
    },
    {
      "id": "late",
      "ac": [
        "AC-PLATFORM-DELIVERY-RECLAMATION-004.2"
      ],
      "owner": "02-signal-receipts",
      "setup": "Use the settled turn from the missing-signal case.",
      "action": "Send a valid signal after the record, and in another run between the gate check and the commit. Then replay the original terminal.",
      "expected": "The workflow advances once in each run. The replay causes no transition.",
      "check": "TestLateSignalAdvancesOnceAfterReceipt",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "deferred",
      "ac": [
        "AC-PLATFORM-DELIVERY-RECLAMATION-004.3"
      ],
      "owner": "02-signal-receipts",
      "setup": "Prepare clarification, undelivered entry prompt, native asynchronous work, changed policy, changed step or entry, owner refusal and a receipt write failure.",
      "action": "End the turn in each state, then resolve the state.",
      "expected": "No receipt exists before resolution. The later valid completion is not suppressed. A turn that started on another step or entry stays unsettled.",
      "check": "TestMissingSignalKeepsOtherDeferrals, TestMissingSignalLeavesChangedWorkflowSourceUnsettled and the existing native asynchronous tests",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Run the late-signal and native asynchronous cases first. The most consequential
defect is a receipt that suppresses a later valid completion of the same turn.
Assert the step transition count, not only the receipt.

```bash
set -e
(cd apps/backend && go test -trimpath -race ./internal/orchestrator -run '^Test(MissingSignal.*|LateSignalAdvancesOnceAfterReceipt|NativeAsyncStepCompletion.*|OnStepCompletionSignaled|StepCompletionSignalSurvivesTurnFailure)$' -count=1)
```

## Files likely touched

- `apps/backend/internal/orchestrator/agent_delivery_missing_signal_step_test.go`
- `apps/backend/internal/orchestrator/agent_delivery_missing_signal_test.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/orchestrator/step_completion_entry.go`
- `apps/backend/internal/orchestrator/step_completion_receipt.go`
- `docs/specs/platform/system-design/delivery-settlement-replay.md`

## Dependencies

None. Storage recovery in task 01 does not depend on this order.

## Risks

- Some signal-gated turns can finish later through native asynchronous work. An unclear case must stay deferred.

## Parallelism

parallel-safe

## Inputs

Use the design section for REQ-PLATFORM-DELIVERY-RECLAMATION-004. The backup shows
3,284 unsettled terminals on signal-gated steps, out of 3,881 with a stored turn.

## Results

The 15 focused tests pass with the race detector, and the full orchestrator suite
passes after the update to main.

Review found that a turn started on one step could settle after the task moved
to another step. The receipt now also requires the turn's starting step and
entry stamp to match the current source.

```json
[{"id": "missing", "attempt": 1, "revision": "1344827998eebb0c8d4360f71a19260f4f443616+dirty", "digest": "7e5fce8b558feab650f2bdc42ad2d2ab1f868e6f90a3331b295ea2168ff9056f", "observed": "Both gates recorded one no-transition receipt, the turn settled, and the task stayed on its step.", "evidence": ["~/.cache/kdev-control/runs/automatic-delivery-reclamation/02.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/02-suite.log"], "sha256": {"~/.cache/kdev-control/runs/automatic-delivery-reclamation/02.log": "bb34a64b93de61c3983188591b8f121a61972c175f3790807597e236018c01cc", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/02-suite.log": "3a094cb0c7ded26b4c0ecb11b3d74d7daec0727549aae19d52256fc9274c6581"}, "verdict": "pass"}, {"id": "late", "attempt": 1, "revision": "1344827998eebb0c8d4360f71a19260f4f443616+dirty", "digest": "7e5fce8b558feab650f2bdc42ad2d2ab1f868e6f90a3331b295ea2168ff9056f", "observed": "A late signal advanced the workflow once, and replay caused no transition.", "evidence": ["~/.cache/kdev-control/runs/automatic-delivery-reclamation/02.log"], "sha256": {"~/.cache/kdev-control/runs/automatic-delivery-reclamation/02.log": "bb34a64b93de61c3983188591b8f121a61972c175f3790807597e236018c01cc"}, "verdict": "pass"}, {"id": "deferred", "attempt": 1, "revision": "1344827998eebb0c8d4360f71a19260f4f443616+dirty", "digest": "7e5fce8b558feab650f2bdc42ad2d2ab1f868e6f90a3331b295ea2168ff9056f", "observed": "Clarification, undelivered entry prompts, open asynchronous turns and changed policy left the turn unsettled.", "evidence": ["~/.cache/kdev-control/runs/automatic-delivery-reclamation/02.log"], "sha256": {"~/.cache/kdev-control/runs/automatic-delivery-reclamation/02.log": "bb34a64b93de61c3983188591b8f121a61972c175f3790807597e236018c01cc"}, "verdict": "pass"}, {"id": "missing", "attempt": 2, "revision": "9c2c3f60039977827638d6fa211f498c8b7abc02+dirty", "digest": "b0a17d59db3a717079953cc8559e61bb26f91f20b4e9a977b08d44a719e7d73d", "observed": "Both gates record one no-transition receipt and the turn settles.", "evidence": ["~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/02.log"], "sha256": {"~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/02.log": "75f4c66baf2ed650c156da76fd426cdfb09387dbc276cba4b9af32d441864f39"}, "verdict": "pass", "resolution": "Review found three defects in the first version. This attempt covers the fixes on the final inputs."}, {"id": "late", "attempt": 2, "revision": "9c2c3f60039977827638d6fa211f498c8b7abc02+dirty", "digest": "b0a17d59db3a717079953cc8559e61bb26f91f20b4e9a977b08d44a719e7d73d", "observed": "A late signal advances the workflow once.", "evidence": ["~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/02.log"], "sha256": {"~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/02.log": "75f4c66baf2ed650c156da76fd426cdfb09387dbc276cba4b9af32d441864f39"}, "verdict": "pass", "resolution": "Review found three defects in the first version. This attempt covers the fixes on the final inputs."}, {"id": "deferred", "attempt": 2, "revision": "9c2c3f60039977827638d6fa211f498c8b7abc02+dirty", "digest": "b0a17d59db3a717079953cc8559e61bb26f91f20b4e9a977b08d44a719e7d73d", "observed": "Every other deferral stays unsettled.", "evidence": ["~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/02.log"], "sha256": {"~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/02.log": "75f4c66baf2ed650c156da76fd426cdfb09387dbc276cba4b9af32d441864f39"}, "verdict": "pass", "resolution": "Review found three defects in the first version. This attempt covers the fixes on the final inputs."}]
```
