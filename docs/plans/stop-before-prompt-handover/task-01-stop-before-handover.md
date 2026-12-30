---
id: "01-stop-before-handover"
specification_version: 1
title: "Stop a prompt before the agent receives it"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-ACP-PROMPT-CANCELLATION-003
acceptance_criteria:
  - AC-AGENTS-ACP-PROMPT-CANCELLATION-003.1
  - AC-AGENTS-ACP-PROMPT-CANCELLATION-003.2
  - AC-AGENTS-ACP-PROMPT-CANCELLATION-003.3
system_design:
  - ../../specs/agents/system-design/acp-prompt-cancellation.md
---

# Task 01: Stop a prompt before the agent receives it

## Summary

Give dispatch and Stop one shared decision, so that a stopped prompt is never sent.
Settle that prompt as proven unsent and leave the session ready for the next one.

## In scope

- Add the dispatch and cancel claims to `promptHandover`.
- End a running turn-change checkpoint when Stop wins.
- Settle the unsent submission, release the prompt generation, and mark the execution ready.
- When dispatch wins, wait for the acknowledgement and then send `agent.cancel`.
- Reserve the ACP v1 turn before agentctl replies, and make its cancel wait for `session/prompt`.
- Confirm that the Codex app-server adapter can cancel a prompt as soon as agentctl replies.

## Out of scope

- Late turn ends after an escalated cancel. Task 02 owns them.
- Checkpoint limits, queue policy, and shutdown detach behavior.

## Acceptance

- agentctl receives no `agent.prompt` after Stop wins, and nothing sends the prompt later.
- Stop returns without the ten-second cancel wait, and the next prompt runs once on the same execution.
- When dispatch wins, agentctl receives the prompt first and the cancel second.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6463.json",
    "docs/specs/platform/system-design/durable-delivery-failure.md",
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
    "apps/backend/internal/agent/runtime/delivery_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_dispatch_cancel_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_turn_changes.go",
    "apps/backend/internal/agent/runtime/lifecycle/prompt_handover_scheduled_cancel_test.go",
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
    "apps/backend/internal/orchestrator/cancel_before_dispatch_managed_test.go",
    "apps/backend/internal/orchestrator/cancel_handover.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/queue_send_now.go",
    "apps/backend/internal/orchestrator/queued_dispatch.go",
    "apps/backend/internal/task/handlers/message_handlers.go",
    "apps/backend/internal/task/handlers/message_handlers_resume_readiness_test.go"
  ],
  "scenarios": [
    {
      "id": "stop-wins",
      "ac": [
        "AC-AGENTS-ACP-PROMPT-CANCELLATION-003.1",
        "AC-AGENTS-ACP-PROMPT-CANCELLATION-003.2"
      ],
      "setup": "Hold the sender in the turn-change checkpoint, once for a waiting send and once for a dispatch-only send",
      "action": "Stop the session, then release the checkpoint",
      "expected": "No agent.prompt or agent.cancel is received, the checkpoint context ends, Stop returns within one second, and the execution is Ready",
      "check": "TestPromptHandoverCancelBeforeDispatch",
      "surfaces": [],
      "risk": "high",
      "cadence": "early",
      "owner": "01-stop-before-handover"
    },
    {
      "id": "dispatch-wins",
      "ac": [
        "AC-AGENTS-ACP-PROMPT-CANCELLATION-003.3"
      ],
      "setup": "Hold the agentctl reply after it receives the prompt",
      "action": "Stop the session, then release the reply",
      "expected": "agentctl receives one agent.prompt and then one agent.cancel, and the write is not interrupted",
      "check": "TestPromptHandoverCancelAfterDispatchClaim",
      "surfaces": [],
      "risk": "high",
      "cadence": "early",
      "owner": "01-stop-before-handover"
    },
    {
      "id": "claim-race",
      "ac": [
        "AC-AGENTS-ACP-PROMPT-CANCELLATION-003.3"
      ],
      "setup": "Start Stop and dispatch from one barrier, repeatedly, with the race detector",
      "action": "Release the barrier",
      "expected": "Every run has exactly one winner, and the claim does not affect the next prompt or a shutdown detach",
      "check": "TestPromptHandoverClaimRace",
      "surfaces": [],
      "owner": "01-stop-before-handover"
    },
    {
      "id": "session-result",
      "ac": [
        "AC-AGENTS-ACP-PROMPT-CANCELLATION-003.1",
        "AC-AGENTS-ACP-PROMPT-CANCELLATION-003.2"
      ],
      "setup": "Real SQLite session with a durable prompt held before dispatch, sent directly, from the queue, and with Send Now",
      "action": "Stop, reload the session, then send a second prompt",
      "expected": "One cancelled turn and one cancel message, a failed unsent submission, no open recovery block, WAITING_FOR_INPUT, the first prompt is never sent, and the second is sent once",
      "check": "TestCancelBeforeDispatchSettlesSession",
      "surfaces": [],
      "owner": "01-stop-before-handover"
    },
    {
      "id": "v1-start",
      "ac": [
        "AC-AGENTS-ACP-PROMPT-CANCELLATION-003.3"
      ],
      "setup": "Hold the ACP v1 adapter after agentctl replies and before session/prompt is written",
      "action": "Send agent.cancel, then release the adapter",
      "expected": "The agent receives session/prompt and then session/cancel. If the prompt ends early or the deadline passes, the cancel returns",
      "check": "TestCancelWaitsForPromptStart",
      "surfaces": [],
      "owner": "01-stop-before-handover"
    }
  ]
}
```

## Verification

The highest risk is a stopped prompt that is sent later. The `stop-wins` and
`session-result` scenarios record every action that the test agentctl receives, and
fail on any `agent.prompt` for the stopped text. Write `stop-wins` first and confirm
that it fails because `agent.prompt` follows `agent.cancel`.

Run the existing handover and cancel tests as controls. Shutdown must still wait for
an accepted prompt, and an ordinary Stop must keep its present path.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^Test(PromptHandover.*|Manager_CancelAgent_.*|StopAgentWithReason.*|SendPrompt_DispatchOnly.*)$' ./internal/agent/runtime/lifecycle)
(cd apps/backend && go test -trimpath -tags fts5 -race -count=20 -run '^TestPromptHandoverClaimRace$' ./internal/agent/runtime/lifecycle)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^TestCancelBeforeDispatch.*$' ./internal/orchestrator)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^TestCancel.*$' ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/adapter/transport/codexappserver)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^TestCancel.*$' ./internal/agentctl/server/api)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^TestForwardMessage.*$' ./internal/task/handlers)
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/runtime/delivery_recovery.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction_dispatch_cancel_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_prompt_handover_cancel_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_turn_changes.go`
- `apps/backend/internal/agent/runtime/lifecycle/prompt_handover.go`
- `apps/backend/internal/agent/runtime/lifecycle/prompt_handover_scheduled_cancel_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/prompt_handover_stop.go`
- `apps/backend/internal/agent/runtime/lifecycle/prompt_not_dispatched.go`
- `apps/backend/internal/agent/runtime/lifecycle/session.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_cancel_start_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/prompt_frame_writer.go`
- `apps/backend/internal/agentctl/server/adapter/transport/codexappserver/adapter.go`
- `apps/backend/internal/agentctl/server/adapter/transport/codexappserver/cancel_start_test.go`
- `apps/backend/internal/agentctl/server/api/agent.go`
- `apps/backend/internal/agentctl/server/api/prompt_start.go`
- `apps/backend/internal/agentctl/server/api/prompt_start_test.go`
- `apps/backend/internal/agentctl/server/api/server.go`
- `apps/backend/internal/agentctl/types/streams/prompt_submission.go`
- `apps/backend/internal/backendapp/adapters.go`
- `apps/backend/internal/orchestrator/cancel_before_dispatch_test.go`
- `apps/backend/internal/orchestrator/cancel_handover.go`
- `apps/backend/internal/orchestrator/event_handlers_agent.go`
- `apps/backend/internal/orchestrator/queue_send_now.go`
- `apps/backend/internal/orchestrator/queued_dispatch.go`
- `apps/backend/internal/orchestrator/queued_undispatched_delivery.go`
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/task/handlers/message_handlers.go`
- `apps/backend/internal/task/handlers/message_handlers_resume_readiness_test.go`

## Dependencies

None.

## Risks

- `cancelAgentExecution` holds a client read lease. Waiting for the handover must not
  block a sender that needs the same lease while a stop writer is queued.
- A dispatch-only sender has no open prompt barrier. Take the claim before the
  snapshot selects a cancel path.
- `RequestNotSentError` also marks reconnect failures, which can be retried. Match the
  new cause before each retry or requeue decision.

## Parallelism

`sequential`

## Inputs

- [Stop before handover](../../specs/agents/system-design/acp-prompt-cancellation.md#stop-before-handover).
- [Local non-delivery evidence](../../specs/platform/system-design/undelivered-prompt-recovery.md#local-non-delivery-evidence).
- `initialDeliveryPersistenceFixture` and `TestPromptHandoverBeforeDetach` for the held sender.

## Results

```json
[
 {
  "id": "stop-wins",
  "attempt": 1,
  "revision": "03832454ea+uncommitted",
  "digest": "2a6153987caa4f6ae95b0485908ec22f6ace37c5e90298f0b4882556acaae580",
  "observed": "Lifecycle handover suite passed, including TestPromptHandoverCancelBeforeDispatch and the scheduled-deferral reclaim test",
  "evidence": [
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/t1-lifecycle.log"
  ],
  "sha256": {
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/t1-lifecycle.log": "bda606a74f32a403acb566587f7ec623065d4a590bef90b316b4ff65f65bd65c"
  },
  "verdict": "pass"
 },
 {
  "id": "dispatch-wins",
  "attempt": 1,
  "revision": "03832454ea+uncommitted",
  "digest": "2a6153987caa4f6ae95b0485908ec22f6ace37c5e90298f0b4882556acaae580",
  "observed": "Lifecycle handover suite passed, including TestPromptHandoverCancelAfterDispatchClaim",
  "evidence": [
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/t1-lifecycle.log"
  ],
  "sha256": {
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/t1-lifecycle.log": "bda606a74f32a403acb566587f7ec623065d4a590bef90b316b4ff65f65bd65c"
  },
  "verdict": "pass"
 },
 {
  "id": "claim-race",
  "attempt": 1,
  "revision": "03832454ea+uncommitted",
  "digest": "2a6153987caa4f6ae95b0485908ec22f6ace37c5e90298f0b4882556acaae580",
  "observed": "TestPromptHandoverClaimRace passed 20 runs under the race detector",
  "evidence": [
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/t1-race.log"
  ],
  "sha256": {
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/t1-race.log": "dd3570b269ea23891fe24cce52a1ecc88685c0127dcf90e7add8cd775ffe1dd3"
  },
  "verdict": "pass"
 },
 {
  "id": "session-result",
  "attempt": 1,
  "revision": "03832454ea+uncommitted",
  "digest": "2a6153987caa4f6ae95b0485908ec22f6ace37c5e90298f0b4882556acaae580",
  "observed": "TestCancelBeforeDispatch.* orchestrator tests passed; a stopped managed input is cancelled, not reconciled as uncertain",
  "evidence": [
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/t1-orchestrator.log",
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/t1-handlers.log"
  ],
  "sha256": {
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/t1-orchestrator.log": "b43d7022dd708bb6e35734d4ca7a9d5633be5df888a28f9ee7a5b08ac4799903",
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/t1-handlers.log": "8d14a22a470307971a5d577dcfea0bad92a8e79d390bb4a4fcfc154c2e17217a"
  },
  "verdict": "pass"
 },
 {
  "id": "v1-start",
  "attempt": 1,
  "revision": "03832454ea+uncommitted",
  "digest": "2a6153987caa4f6ae95b0485908ec22f6ace37c5e90298f0b4882556acaae580",
  "observed": "ACP, ACP v2, Codex app-server and agentctl API cancel tests passed",
  "evidence": [
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/t1-adapters.log",
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/t1-api.log"
  ],
  "sha256": {
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/t1-adapters.log": "f1503e4e4478df6a9e6a66c15475b5b8fe39ce605f403a3b8211c4f34c6411b8",
   "/home/worker/.kandev/tasks/task-id0067a167-d69f_t93d7sbb/.kandev-artifacts/runs/stop-before-handover/t1-api.log": "db320612baf14350bf593895c75cdaa49306cc97dc69ebfea459299689b8a317"
  },
  "verdict": "pass"
 }
]
```
