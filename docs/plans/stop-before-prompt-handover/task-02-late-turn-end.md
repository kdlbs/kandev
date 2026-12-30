---
id: "02-late-turn-end"
specification_version: 1
title: "Close the turn when an agent finishes after Stop"
status: done
wave: 2
depends_on: ["01-stop-before-handover"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-ACP-PROMPT-CANCELLATION-003
acceptance_criteria:
  - AC-AGENTS-ACP-PROMPT-CANCELLATION-003.4
  - AC-AGENTS-ACP-PROMPT-CANCELLATION-003.5
system_design:
  - ../../specs/agents/system-design/acp-prompt-cancellation.md
---

# Task 02: Close the turn when an agent finishes after Stop

## Summary

Treat a turn end for an already cancelled prompt as the end of the reopened turn, not as
a failed journal write. The session becomes ready, and a newer prompt is not affected.

## In scope

- Detect a terminal whose submission is `cancelled` and already has a retained terminal.
- Store it without a submission or generation when no other submission is active.
- Drop it, with a log line, when another submission is active.
- Add a mock agent script that ignores Stop, continues to work, and then ends.

## Out of scope

- Changes to the one-terminal rule in the journal.
- Changes to the delivery notice.
- Turns that late output reopens for an agent that never reports an end.

## Acceptance

- After a late end, the session is ready, delivery is healthy, and the stored outcome is still `cancelled`.
- A late end never completes, fails, or delays a newer prompt.
- A conflicting terminal for a submission that is not cancelled still reports a write failure.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6463.json",
    "apps/backend/internal/agent/runtime/lifecycle/prompt_handover_scheduled_cancel_test.go",
    "apps/backend/internal/orchestrator/cancel_before_dispatch_managed_test.go",
    "docs/specs/platform/system-design/durable-delivery-failure.md",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/delivery_failure.go",
    "apps/backend/internal/agentctl/server/process/delivery_late_terminal.go",
    "apps/backend/internal/agentctl/server/process/delivery_late_terminal_test.go",
    "apps/backend/internal/agentctl/types/streams/agent.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_delivery_cancel_test.go",
    "apps/backend/internal/orchestrator/late_cancelled_turn_end_test.go",
    "apps/backend/cmd/mock-agent/handler.go",
    "apps/backend/cmd/mock-agent/late_turn_end.go",
    "apps/web/e2e/helpers/stop-late-turn-end.ts",
    "apps/web/e2e/tests/session/stop-late-turn-end.spec.ts",
    "apps/web/e2e/tests/session/mobile-stop-late-turn-end.spec.ts",
    "apps/backend/internal/agent/runtime/lifecycle/prompt_handover.go",
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_dispatch_cancel.go",
    "apps/backend/internal/agent/runtime/lifecycle/prompt_not_dispatched.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_prompt_handover_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_prompt_handover_cancel_test.go",
    "apps/backend/internal/orchestrator/undelivered_prompt.go",
    "apps/backend/internal/orchestrator/queued_undispatched_delivery.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/cancel_before_dispatch_test.go",
    "apps/backend/internal/agentctl/server/api/agent.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_async_complete.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_cancel_start_test.go",
    "apps/backend/cmd/mock-agent/SCENARIOS.md",
    "apps/backend/cmd/mock-agent/acp_preview.go",
    "apps/backend/cmd/mock-agent/late_turn_end_test.go",
    "apps/backend/internal/agent/runtime/delivery_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/event_types.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_dispatch_cancel_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_turn_changes.go",
    "apps/backend/internal/agent/runtime/lifecycle/prompt_handover_stop.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/prompt_frame_writer.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/cancel_start_test.go",
    "apps/backend/internal/agentctl/server/api/prompt_start.go",
    "apps/backend/internal/agentctl/server/api/prompt_start_test.go",
    "apps/backend/internal/agentctl/server/api/server.go",
    "apps/backend/internal/agentctl/types/streams/prompt_submission.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/orchestrator/cancel_handover.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/queue_send_now.go",
    "apps/backend/internal/orchestrator/queued_dispatch.go",
    "apps/backend/internal/orchestrator/watcher/watcher.go",
    "apps/backend/internal/task/handlers/message_handlers.go",
    "apps/backend/internal/task/handlers/message_handlers_resume_readiness_test.go"
  ],
  "scenarios": [
    {
      "id": "late-end",
      "ac": [
        "AC-AGENTS-ACP-PROMPT-CANCELLATION-003.4"
      ],
      "setup": "Journal with a cancelled submission and late output after its terminal",
      "action": "Store a late complete, then a late error, in separate cases",
      "expected": "Each is stored once as an unattributed cancelled completion, health stays healthy, and the original terminal and outcome are unchanged",
      "check": "TestLateTerminalAfterCancelledSubmission",
      "surfaces": [],
      "risk": "high",
      "cadence": "early",
      "owner": "02-late-turn-end"
    },
    {
      "id": "conflict-control",
      "ac": [
        "AC-AGENTS-ACP-PROMPT-CANCELLATION-003.4"
      ],
      "setup": "Submission that is completed, not cancelled",
      "action": "Store a second terminal",
      "expected": "The write still fails and reports writer_failed",
      "check": "TestLateTerminalKeepsRealConflict",
      "surfaces": [],
      "owner": "02-late-turn-end"
    },
    {
      "id": "successor",
      "ac": [
        "AC-AGENTS-ACP-PROMPT-CANCELLATION-003.5"
      ],
      "setup": "A newer submission is active, and in a second case it starts just after the late end is stored",
      "action": "Deliver the late end of the cancelled prompt",
      "expected": "The newer prompt keeps running and records its own outcome",
      "check": "TestLateTerminalDoesNotSettleSuccessor and TestUnnumberedCancelledEndCannotCompleteSuccessor",
      "surfaces": [],
      "risk": "high",
      "cadence": "early",
      "owner": "02-late-turn-end"
    },
    {
      "id": "session-result",
      "ac": [
        "AC-AGENTS-ACP-PROMPT-CANCELLATION-003.4"
      ],
      "setup": "Real SQLite session with an escalated cancel and late output that reopened the turn",
      "action": "Project the late end, reload the session, then send a second prompt",
      "expected": "No open turn, WAITING_FOR_INPUT, no workflow advance, no recovery block, and one dispatch of the second prompt",
      "check": "TestLateCancelledTurnEndClosesReopenedTurn",
      "surfaces": [],
      "owner": "02-late-turn-end"
    },
    {
      "id": "browser",
      "ac": [
        "AC-AGENTS-ACP-PROMPT-CANCELLATION-003.4"
      ],
      "setup": "ACP v2 mock agent that ignores Stop, streams one more tool call, and ends on release",
      "action": "Stop, wait for the escalation, release the agent, reload, then send a second prompt",
      "expected": "The working indicator clears, no delivery notice appears, the composer is ready, and the second reply appears",
      "check": "stop-late-turn-end.spec.ts and mobile-stop-late-turn-end.spec.ts",
      "surfaces": [
        "desktop",
        "phone"
      ],
      "cadence": "integrated",
      "owner": "02-late-turn-end"
    }
  ]
}
```

## Verification

The highest risk is a late end that completes a newer prompt. The `successor` scenario
starts that prompt on each side of the stored event and checks its final outcome.

Write `late-end` first and confirm that it fails with `agent delivery sequence
conflict`. The browser journey releases the agent through a file and does not use a
fixed delay. Rendering does not change, so the desktop and phone checks cover state
and the ability to send, not layout.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^Test(LateTerminal.*|CancelledDelivery.*|DeliveryFailure.*)$' ./internal/agentctl/server/process)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^TestUnnumbered.*$' ./internal/agent/runtime/lifecycle)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^TestLateCancelled.*$' ./internal/orchestrator)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^TestPreviewLateTurnEnd.*$' ./cmd/mock-agent)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run --project chromium tests/session/stop-late-turn-end.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/session/mobile-stop-late-turn-end.spec.ts)
git diff --check
```

## Files likely touched

- `apps/backend/cmd/mock-agent/SCENARIOS.md`
- `apps/backend/cmd/mock-agent/acp_preview.go`
- `apps/backend/cmd/mock-agent/late_turn_end.go`
- `apps/backend/cmd/mock-agent/late_turn_end_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/event_types.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_delivery_cancel_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_events.go`
- `apps/backend/internal/agentctl/server/process/delivery_late_terminal.go`
- `apps/backend/internal/agentctl/server/process/delivery_late_terminal_test.go`
- `apps/backend/internal/agentctl/server/process/manager.go`
- `apps/backend/internal/agentctl/types/streams/agent.go`
- `apps/backend/internal/orchestrator/event_handlers_agent.go`
- `apps/backend/internal/orchestrator/late_cancelled_turn_end_test.go`
- `apps/backend/internal/orchestrator/watcher/watcher.go`
- `apps/web/e2e/helpers/stop-late-turn-end.ts`
- `apps/web/e2e/tests/session/mobile-stop-late-turn-end.spec.ts`
- `apps/web/e2e/tests/session/stop-late-turn-end.spec.ts`

## Dependencies

Task 01. Both change the cancel result that the orchestrator records.

## Risks

- The active submission can change between the check and the write. Read it in the
  ordered writer, and keep the lifecycle generation guard as the second check.
- A `cancelled` stop reason follows the existing cancelled-turn workflow rules. Confirm
  that a late end does not apply them a second time.

## Parallelism

`sequential`

## Inputs

- [Late turn end](../../specs/agents/system-design/acp-prompt-cancellation.md#late-turn-end).
- [Producer failure handling](../../specs/platform/system-design/durable-delivery-failure.md#producer-failure-handling).
- `TestCancelledDeliveryRetainsOneTerminalForBackendSettlement` and the `/e2e:cancel-hold` mock script.

## Results

```json
[
 {
  "id": "late-end",
  "attempt": 1,
  "revision": "03832454ea+uncommitted",
  "digest": "3ce98c2283e42ddf7c7b0dec1b56d8e39817e98e74db57d59469668b17143923",
  "observed": "Late-terminal, cancelled-delivery and delivery-failure process tests passed",
  "evidence": [
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/t2-process.log"
  ],
  "sha256": {
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/t2-process.log": "ed34c54a8b60758208f4e390de01cd3d1b16761a50091e088b5da3a44ccd988b"
  },
  "verdict": "pass"
 },
 {
  "id": "conflict-control",
  "attempt": 1,
  "revision": "03832454ea+uncommitted",
  "digest": "3ce98c2283e42ddf7c7b0dec1b56d8e39817e98e74db57d59469668b17143923",
  "observed": "Late-terminal, cancelled-delivery and delivery-failure process tests passed",
  "evidence": [
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/t2-process.log"
  ],
  "sha256": {
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/t2-process.log": "ed34c54a8b60758208f4e390de01cd3d1b16761a50091e088b5da3a44ccd988b"
  },
  "verdict": "pass"
 },
 {
  "id": "successor",
  "attempt": 1,
  "revision": "03832454ea+uncommitted",
  "digest": "3ce98c2283e42ddf7c7b0dec1b56d8e39817e98e74db57d59469668b17143923",
  "observed": "Process and lifecycle unnumbered tests passed",
  "evidence": [
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/t2-process.log",
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/t2-lifecycle.log"
  ],
  "sha256": {
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/t2-process.log": "ed34c54a8b60758208f4e390de01cd3d1b16761a50091e088b5da3a44ccd988b",
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/t2-lifecycle.log": "5c3a0827aa440c0bab63155afd3daca08b271d314252c2999155caabff7a4b23"
  },
  "verdict": "pass"
 },
 {
  "id": "session-result",
  "attempt": 1,
  "revision": "03832454ea+uncommitted",
  "digest": "3ce98c2283e42ddf7c7b0dec1b56d8e39817e98e74db57d59469668b17143923",
  "observed": "TestLateCancelled.* orchestrator tests passed",
  "evidence": [
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/t2-orchestrator.log"
  ],
  "sha256": {
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/t2-orchestrator.log": "14001c8be13433747b9320e1e62f81c3e33ba32cd49f1501a7ac53408107601f"
  },
  "verdict": "pass"
 },
 {
  "id": "browser",
  "attempt": 1,
  "revision": "03832454ea+uncommitted",
  "digest": "3ce98c2283e42ddf7c7b0dec1b56d8e39817e98e74db57d59469668b17143923",
  "observed": "stop-late-turn-end desktop (chromium) and mobile-chrome journeys each passed with 1 test passed; mock late-turn-end preview tests passed",
  "evidence": [
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/e2e-chromium.log",
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/e2e-mobile-chrome.log",
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/t2-mock.log"
  ],
  "sha256": {
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/e2e-chromium.log": "248360e969695b292400d4db2dc2883ed11df046a384737ee65e631d64b12775",
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/e2e-mobile-chrome.log": "66c08a0ba580008458f1a9aa615b33772c851182db68b01a41f6f2e2bab3d811",
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/t2-mock.log": "421cfe85417773a018ef87cc526c96e3c900030abadb8d80b9fe7ab64def05ff",
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/assets-chromium/stop-late-turn-end--desktop-stop-late-turn-end.png": "bf665b35d8db6ca82ca4c224794043cfa3aae1cd200b32fe026bcfc6abfc946c",
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/assets-mobile-chrome/mobile-stop-late-turn-end--phone-stop-late-turn-end.png": "71d3685cdadaa4ab1279be7fc91ec226ac72b7ad9cd86e81564d347a166c2ade"
  },
  "verdict": "pass",
  "review": {
   "desktop": {
    "capture": "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/assets-chromium/stop-late-turn-end--desktop-stop-late-turn-end.png",
    "simplicity_verdict": "pass",
    "simplicity": "Nothing extra is needed after Stop; the composer accepts the next prompt",
    "visual_verdict": "pass",
    "visual": "Cancelled marker, second reply and idle composer render in order with no delivery notice or clipping"
   },
   "phone": {
    "capture": "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/assets-mobile-chrome/mobile-stop-late-turn-end--phone-stop-late-turn-end.png",
    "simplicity_verdict": "pass",
    "simplicity": "The idle composer is directly usable after the late end",
    "visual_verdict": "pass",
    "visual": "Cancelled marker and reply read in order; the composer is unobstructed"
   }
  }
 }
]
```
