---
id: "01-coordinate-admission"
specification_version: 1
title: "Coordinate deferred moves and queue admission"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-TASKS-RESUME-PROMPT-QUEUE-006
system_design:
  - ../../specs/tasks/system-design/resume-prompt-queue.md
acceptance_criteria:
  - AC-TASKS-RESUME-PROMPT-QUEUE-006.1
  - AC-TASKS-RESUME-PROMPT-QUEUE-006.2
  - AC-TASKS-RESUME-PROMPT-QUEUE-006.3
---

# Task 01: Coordinate deferred moves and queue admission

## Summary

Reproduce the outgoing dispatch during asynchronous step entry. Keep
automatic reservation and recipient selection mutually consistent.

## In scope

Extend the pending move fixture with channel barriers and a recording
executor. Guard automatic drains before settlement, validate the owner
at reservation and keep the original attempt when admission wins first.
Exercise both park and complete policies. Check rollback and restart.

## Out of scope

Live task edits, warning suppression, schema changes and provider retries.

## Acceptance

- Zero outgoing submissions, ordered destination delivery once each, intact attachment, no pending claims or recovery block after reload.
- One provider call, verified attempt settled once or uncertain attempt recoverable on source only, no destination replay.
- One owner, same-session queue progresses once, failed transfer retains work, disabled queue stays pending and newer move stays protected.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6266.json",
    "apps/backend/internal/orchestrator/agent_delivery_settlement_test.go",
    "apps/backend/internal/orchestrator/event_handlers_queue_round64_test.go",
    "apps/backend/internal/orchestrator/agent_delivery_submission_test.go",
    "apps/backend/internal/orchestrator/agent_delivery_retention_initial_test.go",
    "apps/backend/internal/orchestrator/event_handlers_test.go",
    "apps/backend/internal/orchestrator/workflow_profile_session_lifecycle.go",
    "apps/backend/internal/orchestrator/step_handoff_carry.go",
    "apps/backend/internal/orchestrator/agent_delivery_settlement.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_profile_session_policy_test.go",
    "apps/backend/internal/orchestrator/event_handlers_pending_move_backward_test.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/deferred_move_queue_test.go",
    "apps/backend/internal/orchestrator/pending_move_reaper.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/queue_idle_drain.go",
    "apps/backend/internal/orchestrator/queued_dispatch.go",
    "apps/backend/internal/orchestrator/messagequeue/service_session_transfer.go",
    "apps/backend/internal/orchestrator/queue_dispatch_recovery.go",
    "apps/backend/internal/orchestrator/event_handlers_pending_move_test.go",
    "apps/backend/internal/orchestrator/queue_dispatch_recovery_test.go"
  ],
  "scenarios": [
    {
      "id": "switch",
      "ac": [
        "AC-TASKS-RESUME-PROMPT-QUEUE-006.1"
      ],
      "owner": "01-coordinate-admission",
      "setup": "Running source, queued peer message and second entry with attachment, new or reused destination",
      "action": "Request deferred move, finish turn, pause destination preparation, race COMPLETE, READY and idle drain, then release",
      "expected": "Zero outgoing submissions, ordered destination delivery once each, intact attachment, no pending claims or recovery block after reload",
      "check": "TestDeferredMoveQueue/switch at orchestrator boundary with recording executor and database readback",
      "surfaces": []
    },
    {
      "id": "claimed",
      "ac": [
        "AC-TASKS-RESUME-PROMPT-QUEUE-006.2"
      ],
      "owner": "01-coordinate-admission",
      "setup": "Reserve source first and pause after provider admission",
      "action": "Race transfer with success and unknown outcome separately, reopen twice and attempt automatic drain",
      "expected": "One provider call, verified attempt settled once or uncertain attempt recoverable on source only, no destination replay",
      "check": "TestDeferredMoveQueue/claimed, TestDeferredMoveQueue/claimed-completed and TestQueuedHandoffRestart at orchestrator boundary with recording executor and database readback",
      "surfaces": []
    },
    {
      "id": "release",
      "ac": [
        "AC-TASKS-RESUME-PROMPT-QUEUE-006.3"
      ],
      "owner": "01-coordinate-admission",
      "setup": "Same recipient, failed preparation, disabled Auto-run and superseding move variants",
      "action": "Finish the turn, deliver stale callbacks and run the next eligible drain",
      "expected": "One owner, same-session queue progresses once, failed transfer retains work, disabled queue stays pending and newer move stays protected",
      "check": "TestDeferredMoveQueue/release, TestPendingMove_DropsMoveSupersededByLeaveAndReturn and TestSwitchSessionForStep_ParkOnEndRestoresQueueAfterReuseParkingFails at orchestrator boundary with recording executor and database readback",
      "surfaces": []
    }
  ]
}
```

## Verification

Force the switch to stall after the pending row disappears. Record the
first failing source call before editing production code. After the fix,
retain passing output, ordered calls by session, attempt IDs and persisted
claim and recovery rows. Bound waits and avoid timing sleeps. A green
destination alone can hide a duplicate outgoing call.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^(TestDeferredMoveQueue|TestPendingMove_.*|TestQueuedHandoffRestart|TestUnknownQueueDispatchOutcomeParksWithRecoveryBlock|TestSwitchSessionForStep_ParkOnEndRestoresQueueAfterReuseParkingFails|TestSwitchSessionForStep_ReuseOnStartParkOnEnd.*|TestDeliveryTerminalSettlesMatching.*|TestDeliverySettlement.*|TestAcceptedOrdinaryQueueDispatchIsAcknowledgedAfterProcessRestart|TestReuseSessionRestoresPrimaryWhenQueueTransferFails)$' ./internal/orchestrator)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/orchestrator/deferred_move_queue_test.go`
- `apps/backend/internal/orchestrator/service.go`
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/pending_move_reaper.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/orchestrator/event_handlers_agent.go`
- `apps/backend/internal/orchestrator/event_handlers_streaming.go`
- `apps/backend/internal/orchestrator/queue_idle_drain.go`
- `apps/backend/internal/orchestrator/queued_dispatch.go`
- `apps/backend/internal/orchestrator/messagequeue/service_session_transfer.go`
- `apps/backend/internal/orchestrator/queue_dispatch_recovery.go`
- `apps/backend/internal/orchestrator/event_handlers_pending_move_test.go`
- `apps/backend/internal/orchestrator/queue_dispatch_recovery_test.go`

## Dependencies

None.

## Risks

Reentrant locks can deadlock launch. Test a blocked provider and prove
unrelated sessions still progress. Never clear a newer move on rollback.

## Parallelism

sequential

## Inputs

[Requirement 006](../../specs/tasks/requirements/resume-prompt-queue.md)
and [design](../../specs/tasks/system-design/resume-prompt-queue.md).
Use the existing pending move and recovery fixtures listed in Scenarios.

## Resume

```json
{"progress":"Implemented and verified locally.","files":"See scenario inputs.","evidence":"See Results. Baseline exposed both races. The simulator needed initial submission binding, admission callbacks and running execution state before it could verify delivery.","remaining":"None in this work order.","next":"Keep the candidate unpublished."}
```

## Results

```json
[
  {
    "id": "switch",
    "attempt": 1,
    "revision": "661c9e0d3f25cbe8e2146ce1753c77e11a7fe781",
    "digest": "c9b0fb74362ec959b3b088064e92a82ef23972beedd0b811bb2255aec0ae9993",
    "observed": "Pausing destination launch exposed an outgoing drain on the baseline. Both messages now remained queued until release. The destination accepted the handoff and received the second message with its attachment. No source recovery block or outstanding dispatch remained.",
    "evidence": [
      "/root/.cache/kdev-control/runs/deferred-move-86f/verification.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/deferred-move-86f/verification.log": "0fc5765ee06916bdef0b1dd1bc137c828e80d2c87e2aaacd2032f79bde7b49d9"
    },
    "verdict": "pass"
  },
  {
    "id": "claimed",
    "attempt": 1,
    "revision": "661c9e0d3f25cbe8e2146ce1753c77e11a7fe781",
    "digest": "c9b0fb74362ec959b3b088064e92a82ef23972beedd0b811bb2255aec0ae9993",
    "observed": "The baseline consumed the move despite an outstanding submission. The fixed path kept its exact ID on the source across two startup reconciliations. A matching completed attempt cleared without replay. Legacy acceptance and durable restart checks passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/deferred-move-86f/verification.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/deferred-move-86f/verification.log": "0fc5765ee06916bdef0b1dd1bc137c828e80d2c87e2aaacd2032f79bde7b49d9"
    },
    "verdict": "pass"
  },
  {
    "id": "release",
    "attempt": 1,
    "revision": "661c9e0d3f25cbe8e2146ce1753c77e11a7fe781",
    "digest": "c9b0fb74362ec959b3b088064e92a82ef23972beedd0b811bb2255aec0ae9993",
    "observed": "A same-profile step delivered once with Auto-run enabled and retained the entry when disabled. Superseded moves, reusable sessions and parking and transfer rollback controls passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/deferred-move-86f/verification.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/deferred-move-86f/verification.log": "0fc5765ee06916bdef0b1dd1bc137c828e80d2c87e2aaacd2032f79bde7b49d9"
    },
    "verdict": "pass"
  },
  {
    "id": "switch",
    "attempt": 2,
    "resolution": "Reran the focused suite after annotating regression coverage.",
    "revision": "6241bab4808036e0e8c9940599307b822a66ce75",
    "digest": "3c269d965095896ff502b44f2086de7e9bff9a24a2c5b9fd530b6a3b27b20c76",
    "observed": "Pausing destination launch exposed an outgoing drain on the baseline. Both messages now remained queued until release. The destination accepted the handoff and received the second message with its attachment. No source recovery block or outstanding dispatch remained.",
    "evidence": [
      "/root/.cache/kdev-control/runs/deferred-move-86f/traceability.log",
      "/root/.cache/kdev-control/runs/deferred-move-86f/traceability-full.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/deferred-move-86f/traceability.log": "d01ca68175875f6d40855de2e4ea2d568dcaa1e958adfc48b2ff5d7ee347e710",
      "/root/.cache/kdev-control/runs/deferred-move-86f/traceability-full.log": "6bbb66c5ab9639e46f481185942ad96e302c2444f50bcf5d7c29d5385e064695"
    },
    "verdict": "pass"
  },
  {
    "id": "claimed",
    "attempt": 2,
    "resolution": "Reran the focused suite after annotating regression coverage.",
    "revision": "6241bab4808036e0e8c9940599307b822a66ce75",
    "digest": "3c269d965095896ff502b44f2086de7e9bff9a24a2c5b9fd530b6a3b27b20c76",
    "observed": "The baseline consumed the move despite an outstanding submission. The fixed path kept its exact ID on the source across two startup reconciliations. A matching completed attempt cleared without replay. Legacy acceptance and durable restart checks passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/deferred-move-86f/traceability.log",
      "/root/.cache/kdev-control/runs/deferred-move-86f/traceability-full.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/deferred-move-86f/traceability.log": "d01ca68175875f6d40855de2e4ea2d568dcaa1e958adfc48b2ff5d7ee347e710",
      "/root/.cache/kdev-control/runs/deferred-move-86f/traceability-full.log": "6bbb66c5ab9639e46f481185942ad96e302c2444f50bcf5d7c29d5385e064695"
    },
    "verdict": "pass"
  },
  {
    "id": "release",
    "attempt": 2,
    "resolution": "Reran the focused suite after annotating regression coverage.",
    "revision": "6241bab4808036e0e8c9940599307b822a66ce75",
    "digest": "3c269d965095896ff502b44f2086de7e9bff9a24a2c5b9fd530b6a3b27b20c76",
    "observed": "A same-profile step delivered once with Auto-run enabled and retained the entry when disabled. Superseded moves, reusable sessions and parking and transfer rollback controls passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/deferred-move-86f/traceability.log",
      "/root/.cache/kdev-control/runs/deferred-move-86f/traceability-full.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/deferred-move-86f/traceability.log": "d01ca68175875f6d40855de2e4ea2d568dcaa1e958adfc48b2ff5d7ee347e710",
      "/root/.cache/kdev-control/runs/deferred-move-86f/traceability-full.log": "6bbb66c5ab9639e46f481185942ad96e302c2444f50bcf5d7c29d5385e064695"
    },
    "verdict": "pass"
  }
]
```
