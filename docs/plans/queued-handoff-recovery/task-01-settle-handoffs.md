---
id: "01-settle-handoffs"
specification_version: 1
title: "Settle queued handoffs across restart"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-TASKS-RESUME-PROMPT-QUEUE-005
system_design:
  - ../../specs/tasks/system-design/resume-prompt-queue.md
acceptance_criteria:
  - AC-TASKS-RESUME-PROMPT-QUEUE-005.1
  - AC-TASKS-RESUME-PROMPT-QUEUE-005.2
---

# Task 01: Settle queued handoffs across restart

## Summary

Preserve the reserved attempt when merging a queued message into a launch. Settle confirmed deliveries before parking uncertain ones.

## In scope

Trace takenMsg through created, direct and fallback launch. Reuse prepared admission and exact terminal acknowledgement. Cover cancellation, legacy acceptance, no-queue launch and failed claim writes as controls.

## Out of scope

No production data repair, new recovery action or automatic replay.

## Acceptance

- Same attempt and final payload binding, one provider call and turn, no stale claim, replay, agent start or block.
- No automatic dispatch or loss, open block until resume, one restored entry afterward.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/agent_delivery_prepared_prompt.go",
    "apps/backend/internal/orchestrator/agent_delivery_initial_submission.go",
    "apps/backend/internal/orchestrator/agent_delivery_settlement.go",
    "apps/backend/internal/orchestrator/queue_dispatch_recovery.go",
    "apps/backend/internal/orchestrator/queue_dispatch_recovery_test.go",
    "apps/backend/internal/orchestrator/messagequeue/repository_dispatch_recovery.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/session_launch.go"
  ],
  "scenarios": [
    {
      "id": "completed",
      "ac": [
        "AC-TASKS-RESUME-PROMPT-QUEUE-005.1"
      ],
      "owner": "01-settle-handoffs",
      "setup": "Queue a peer handoff with step context and attachments, then exercise created, resumed and missing-execution fallback launches",
      "action": "Complete the provider turn, interrupt cleanup before and after settlement, reopen the same database twice",
      "expected": "Same attempt and final payload binding, one provider call and turn, no stale claim, replay, agent start or block",
      "check": "TestQueuedHandoffRestart with persisted row readback and recording executor",
      "surfaces": []
    },
    {
      "id": "ambiguous",
      "ac": [
        "AC-TASKS-RESUME-PROMPT-QUEUE-005.2"
      ],
      "owner": "01-settle-handoffs",
      "setup": "Seed unknown claims with absent evidence, mismatched hash, wrong generation and identical text under a different ID",
      "action": "Restart twice then explicitly resume with Auto-run off",
      "expected": "No automatic dispatch or loss, open block until resume, one restored entry afterward",
      "check": "TestUnknownQueueDispatchOutcomeParksWithRecoveryBlock with database readback and provider call count",
      "surfaces": []
    }
  ]
}
```

## Verification

A crash after provider completion can leave a claim behind. Force that boundary and compare the stored IDs and provider calls after each boot. Retain the failing baseline and passing output for each scenario.
Read back claims, blocks and submissions independently after restart.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^(TestHandoffAdmissionFailureRestoresReservation|TestHandoffCapacityRetry|TestDeliveryTerminalSettlesMatchingBlock|TestDeliverySettlement.*|TestWorkflowAutoStartCreatedNonEmptyPromptPreservesQueuedHandoff|TestQueuedHandoffRestart|TestUnknownQueueDispatchOutcomeParksWithRecoveryBlock|TestCancelledResumeLeftoverClaimRestoresAfterSessionRecovery|TestAcceptedOrdinaryQueueDispatchIsAcknowledgedAfterProcessRestart)$' ./internal/orchestrator)
git diff --check
```

## Files likely touched

- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/orchestrator/event_handlers_agent.go`
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/agent_delivery_prepared_prompt.go`
- `apps/backend/internal/orchestrator/agent_delivery_initial_submission.go`
- `apps/backend/internal/orchestrator/agent_delivery_settlement.go`
- `apps/backend/internal/orchestrator/queue_dispatch_recovery.go`
- `apps/backend/internal/orchestrator/queue_dispatch_recovery_test.go`
- `apps/backend/internal/orchestrator/messagequeue/repository_dispatch_recovery.go`
- `apps/backend/internal/orchestrator/service.go`
- `apps/backend/internal/orchestrator/session_launch.go`

## Dependencies

None.

## Risks

A crash after provider completion can leave a claim behind. Force that boundary and compare the stored IDs and provider calls after each boot.

## Parallelism

sequential

## Inputs

[Requirement 005](../../specs/tasks/requirements/resume-prompt-queue.md)
and [queued handoff design](../../specs/tasks/system-design/resume-prompt-queue.md#queued-handoff-delivery-across-restart).
See Scenarios for source files and fixtures.

## Resume

```json
{"progress": "Implemented and verified.", "files": "See scenario inputs.", "evidence": "See Results for focused checks and hashes.", "remaining": "None in this work order.", "next": "Retain evidence for integration."}
```

## Results

```json
[
  {
    "id": "completed",
    "attempt": 1,
    "revision": "d6a48f3b1afa1cf2c053e036ade41c092a2fa580",
    "digest": "71131e01c3c91d7697c181f7bf265255d34ba25302f9abb046c0311b90ab808d",
    "observed": "Launch used a generated initial ID instead of the queue reservation.",
    "evidence": [
      "/root/.cache/kdev-control/runs/queued-handoff-2cd69/baseline2.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/queued-handoff-2cd69/baseline2.log": "7970414af87d7aa6fb285782ea45975e0d6e32c751e13502fd6b7cbedd56d43b"
    },
    "verdict": "fail"
  },
  {
    "id": "completed",
    "attempt": 2,
    "revision": "d6a48f3b1afa1cf2c053e036ade41c092a2fa580",
    "digest": "71131e01c3c91d7697c181f7bf265255d34ba25302f9abb046c0311b90ab808d",
    "observed": "Created and fallback launches retained the queued attempt and final payload hash. Two queue reopens left no claim, replay or block. Live dispatch used the normalized ID. Terminal cleanup and accepted legacy controls passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/queued-handoff-2cd69/green3.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/queued-handoff-2cd69/green3.log": "d49600036ba9fffd91aba92e2d21ddf1bc19eb24fa4822dbd592af6f65d93190"
    },
    "verdict": "pass",
    "resolution": "Forwarded queue identity and matched completion before parking."
  },
  {
    "id": "ambiguous",
    "attempt": 1,
    "revision": "d6a48f3b1afa1cf2c053e036ade41c092a2fa580",
    "digest": "71131e01c3c91d7697c181f7bf265255d34ba25302f9abb046c0311b90ab808d",
    "observed": "Six unresolved cases stayed parked through two startup passes. Explicit recovery restored exactly one original entry even on repeated release. The service had no executor available for a replay.",
    "evidence": [
      "/root/.cache/kdev-control/runs/queued-handoff-2cd69/green3.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/queued-handoff-2cd69/green3.log": "d49600036ba9fffd91aba92e2d21ddf1bc19eb24fa4822dbd592af6f65d93190"
    },
    "verdict": "pass"
  },
  {
    "id": "completed",
    "attempt": 3,
    "resolution": "Queue identity forwarded across all three paths and final checks repeated after the preview update.",
    "revision": "d6a48f3b1afa1cf2c053e036ade41c092a2fa580",
    "digest": "adf8bc80d14ebbd708519b9e62be597454746e402c988be120149dd0624a0d05",
    "observed": "Created and fallback launches retained the queued attempt and final payload hash. Two queue reopens left no claim, replay or block. Live dispatch used the normalized ID. Terminal cleanup and accepted legacy controls passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/queued-handoff-2cd69/backend-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/queued-handoff-2cd69/backend-final.log": "17db5d4ac55e74795a48b0e25f56e2b0c4d6cb32d4a32725874a69abba9b95ac"
    },
    "verdict": "pass"
  },
  {
    "id": "ambiguous",
    "attempt": 2,
    "resolution": "Reran all ambiguous cases after the plan preview changed.",
    "revision": "d6a48f3b1afa1cf2c053e036ade41c092a2fa580",
    "digest": "adf8bc80d14ebbd708519b9e62be597454746e402c988be120149dd0624a0d05",
    "observed": "Six unresolved cases stayed parked through two startup passes. Explicit recovery restored exactly one original entry even on repeated release. The service had no executor available for a replay.",
    "evidence": [
      "/root/.cache/kdev-control/runs/queued-handoff-2cd69/backend-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/queued-handoff-2cd69/backend-final.log": "17db5d4ac55e74795a48b0e25f56e2b0c4d6cb32d4a32725874a69abba9b95ac"
    },
    "verdict": "pass"
  },
  {
    "id": "completed",
    "attempt": 4,
    "resolution": "Reran on the rebased branch after addressing review feedback.",
    "revision": "4013a943670c4e428f8818e9ac7c4a31f9c4bcc1",
    "digest": "ad8dc3626d88247f4717c7ec00b9b67973cb97d890f76afbc2785f37085d30d1",
    "observed": "Created, fallback and live handoffs passed. Startup cleared a verified stale queue block and retained it for a second pending claim. Admission rejection restored the reservation. Capacity release delivered the merged prompt once.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6259-fixup/rebased-go.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6259-fixup/rebased-go.log": "0750a544ab3c5b1cb0e5b0facdf7f966ba87559163a3d2de7f8d2a63c975ff36"
    },
    "verdict": "pass"
  },
  {
    "id": "ambiguous",
    "attempt": 3,
    "resolution": "Reran on the rebased branch after addressing review feedback.",
    "revision": "4013a943670c4e428f8818e9ac7c4a31f9c4bcc1",
    "digest": "ad8dc3626d88247f4717c7ec00b9b67973cb97d890f76afbc2785f37085d30d1",
    "observed": "Six unresolved cases stayed parked through two startup passes. Explicit recovery restored exactly one original entry even on repeated release. The service had no executor available for a replay.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6259-fixup/rebased-go.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6259-fixup/rebased-go.log": "0750a544ab3c5b1cb0e5b0facdf7f966ba87559163a3d2de7f8d2a63c975ff36"
    },
    "verdict": "pass"
  }
]
```
