---
id: "01-silent-cancel-fence"
specification_version: 1
title: "Release the prompt fence after silent cancellation"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-TURN-CONTINUITY-001
acceptance_criteria:
  - AC-PLATFORM-TURN-CONTINUITY-001.3
  - AC-PLATFORM-TURN-CONTINUITY-001.7
system_design:
  - ../../specs/platform/system-design/acp-prompt-error-continuity.md
---

# Task 01: Release the prompt fence after silent cancellation

## Summary

A cancellation started by Send Now, a peer interrupt, or a reset acknowledges the failed
turn it settled. The same agent process then accepts the next prompt.

## In scope

- In `runSilentCancellationOwned`, release the guard after `finishSilentCancelledAgentTurn` succeeds, then call `acknowledgeRetainedPromptFailure(identity)`.
- Preserve the order: acknowledgement completes before `finishCancellationWithActions` starts the replacement.

## Out of scope

- Explicit Cancel, `handleAgentTurnFailed`, and lifecycle fence semantics.
- Changing how quickly a second Send Now may interrupt the first.

## Acceptance

- A retained failure that arrives during a silent cancellation no longer blocks the replacement prompt.
- Failed reconciliation does not acknowledge, so no successor is admitted before settlement.
- A late or repeated failure from the old generation does not settle the successor or duplicate work.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/event_handlers_clarification_pause.go",
    "apps/backend/internal/orchestrator/silent_cancellation_settlement_test.go",
    "apps/backend/internal/orchestrator/cancellation_completion_lock_order_test.go"
  ],
  "scenarios": [
    {
      "id": "send-now-replaces-failing-turn",
      "ac": [
        "AC-PLATFORM-TURN-CONTINUITY-001.3"
      ],
      "owner": "01-silent-cancel-fence",
      "setup": "running turn with a retained failure delivered during cancellation; the agent fake rejects prompts with ErrPromptSettlementPending until that exact execution and generation is acknowledged",
      "action": "Send Now for a queued entry",
      "expected": "the replacement is accepted once by the same execution, with no launch, resume, or new ACP session, after one acknowledgement made with the guard free",
      "check": "Go orchestrator test",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "failed-reconcile-stays-fenced",
      "ac": [
        "AC-PLATFORM-TURN-CONTINUITY-001.7"
      ],
      "owner": "01-silent-cancel-fence",
      "setup": "silent cancellation whose turn reconciliation fails",
      "action": "run the cancellation",
      "expected": "no acknowledgement and no successor prompt is admitted",
      "check": "Go orchestrator test",
      "surfaces": []
    },
    {
      "id": "stale-failure-after-successor",
      "ac": [
        "AC-PLATFORM-TURN-CONTINUITY-001.7"
      ],
      "owner": "01-silent-cancel-fence",
      "setup": "replacement turn running after a silent cancellation",
      "action": "deliver the old generation's failure late, then deliver it again",
      "expected": "the successor stays RUNNING with its turn open, its generation is not acknowledged, and no duplicate message, retry, or queue dispatch occurs",
      "check": "Go orchestrator test",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Write the regression first and confirm that it fails for the stated reason.
Backend scenarios are nonvisual; their boundary is the Go service or repository.

```bash
(cd apps/backend && go test -trimpath -race ./internal/orchestrator -run 'TestSilentCancellation|TestCancelAgent_Settlement|TestRetainedTurnFailure|SendNow' -count=1)
```

## Files likely touched

- `apps/backend/internal/orchestrator/event_handlers_clarification_pause.go`
- `apps/backend/internal/orchestrator/silent_cancellation_settlement_test.go`
- `apps/backend/internal/orchestrator/cancellation_completion_lock_order_test.go`

## Dependencies

None.

## Risks

- Acknowledging while holding the guard can deadlock ordered stream consumers. Follow `TestCancelAgent_SettlementAcknowledgementReleasesGuard`.

## Parallelism

`sequential`

## Inputs

- `settlementGuardAgentManager` in `cancellation_completion_lock_order_test.go`.
- `runExplicitCancellationOwned` in `task_operations.go`.

## Results

Completed. `runSilentCancellationOwned` now releases the session guard after `finishSilentCancelledAgentTurn` succeeds and calls `acknowledgeRetainedPromptFailure(prepared.identity)`. Verified red phase first (Send Now timed out waiting for replacement prompt), then green with:

- `go test -trimpath -race ./internal/orchestrator -run 'TestSilentCancellation|TestCancelAgent_Settlement|TestRetainedTurnFailure' -count=1` -> ok
