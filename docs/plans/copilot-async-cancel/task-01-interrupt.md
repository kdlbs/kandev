---
id: "01-interrupt"
specification_version: 1
title: "Confirm interruption before replacement"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-SESSION-TURN-SETTLEMENT-002
  - REQ-UI-MESSAGE-QUEUE-SEND-NOW-001
acceptance_criteria:
  - AC-TASKS-SESSION-TURN-SETTLEMENT-002.12
  - AC-TASKS-SESSION-TURN-SETTLEMENT-002.13
  - AC-UI-MESSAGE-QUEUE-SEND-NOW-001.2
  - AC-UI-MESSAGE-QUEUE-SEND-NOW-001.7
  - AC-UI-MESSAGE-QUEUE-SEND-NOW-001.10
system_design:
  - ../../specs/tasks/system-design/session-turn-settlement.md
  - ../../specs/ui/system-design/message-queue-send-now.md
---

# Task 01: Confirm interruption before replacement

## Summary

Reproduce a peer that accepts a cancel notification but continues polling
without a pending prompt. Prevent false success and prove replacement delivery.

## In scope

Start red with `TestCopilotAsyncCancel`: drive real lifecycle cancellation
against a peer that issues a new tool ID until stopped. Cover nil and closed
waiters. Check captured running activity, prompt and attempt ownership before
retiring only that agent. Reuse bounded status confirmation within the existing
operation deadline. Invalidate old callbacks and select native resume before
returning success. Keep cancellation intent distinct from event serialization.

## Out of scope

No live account, new retry loop, tool-ID heuristics, queue reorder, new
workflow transition or changes to unrelated agents. No new restart storage:
use existing durable pending rows and recovery rules.

## Acceptance

1. Successful Stop ends polling, leaves one settled turn and preserves the workspace.
2. One Send Now resumes the conversation and dispatches the selection once.
3. Failed interruption preserves pending input and cannot affect a successor.

## Scenarios

```json
{"version":1,"inputs":[".changelog/pr-6152.json","apps/backend/internal/backendapp/adapters.go","apps/backend/internal/backendapp/adapters_acp_session_test.go","apps/backend/internal/agent/runtime/lifecycle/execution_store.go","apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go","apps/backend/internal/agent/runtime/lifecycle/manager_interaction_dispatch_cancel.go","apps/backend/internal/agent/runtime/lifecycle/manager_interaction_copilot_async.go","apps/backend/internal/agent/runtime/lifecycle/types.go","apps/backend/internal/agent/runtime/lifecycle/session_test.go","apps/backend/internal/agent/runtime/lifecycle/manager_interaction_cancel_stop_test.go","apps/backend/internal/agent/runtime/lifecycle/manager_interaction_copilot_async_cancel_test.go","apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_cancel.go","apps/backend/internal/agentctl/server/process/manager_stop_test.go","apps/backend/internal/orchestrator/task_operations.go","apps/backend/internal/orchestrator/event_handlers_clarification_pause.go","apps/backend/internal/orchestrator/queue_send_now.go","apps/backend/internal/orchestrator/queue_send_now_copilot_test.go","apps/backend/internal/orchestrator/queue_send_now_restore_drain_test.go"],"scenarios":[
{"id":"stop","owner":"01-interrupt","ac":["AC-TASKS-SESSION-TURN-SETTLEMENT-002.12"],"setup":"Copilot starts foreground polling outside a prompt; peer ignores cancel","action":"Stop, disconnect one waiter and release exit barrier; replay old output then resume","expected":"No early success, one retirement, no revived turn, workspace survives and a new prompt works. Idle, numbered, dispatch-only and other-provider controls do not retire.","check":"TestCopilotAsyncCancel lifecycle peer exit, execution state and prompt counts","surfaces":[]},
{"id":"replace","owner":"01-interrupt","ac":["AC-TASKS-SESSION-TURN-SETTLEMENT-002.13","AC-UI-MESSAGE-QUEUE-SEND-NOW-001.2","AC-UI-MESSAGE-QUEUE-SEND-NOW-001.7","AC-UI-MESSAGE-QUEUE-SEND-NOW-001.10"],"setup":"Polling peer and three queued entries","action":"Send middle entry once, hold exit, then confirm exit and replay predecessor events","expected":"No early dispatch, one selected prompt on resumed native session, remaining FIFO intact, no stale settlement or workflow advance","check":"TestSendNowCopilotAsync backend action to peer receipt and persisted queue/turn assertions","surfaces":[]},
{"id":"unconfirmed","owner":"01-interrupt","ac":["AC-TASKS-SESSION-TURN-SETTLEMENT-002.12","AC-TASKS-SESSION-TURN-SETTLEMENT-002.13","AC-UI-MESSAGE-QUEUE-SEND-NOW-001.10"],"setup":"Agent-only stop denied, exit unknown or captured owner superseded","action":"Attempt Stop and Send Now separately; reload pending rows and retry after recovery","expected":"Explicit error, no successful cancellation or competing dispatch, pending selection survives, successor untouched, one delivery after recovery","check":"TestCopilotAsyncCancel and TestSendNowCopilotAsync failure paths with stop and dispatch counters","surfaces":[]}
]}
```

## Verification

Use channel barriers, not real polling delays. The highest risk is a new
prompt accepted while the old process still runs. Record peer exit before
first dispatch, persisted turn IDs, queue order and dispatch count. Exercise
the real cancellation path, not a mock returning successful cancellation.
Capture red and green results per scenario. No external provider required.

```bash
(cd apps/backend && go test -race -trimpath -tags fts5 -count=1 -v ./internal/agent/runtime/lifecycle ./internal/agentctl/server/process ./internal/orchestrator ./internal/backendapp -run '^Test(CopilotAsyncCancel|SendNowCopilotAsync|CancelAgent|Manager_CancelAgent_|Manager_StopAgentProcessKeepsWorkspaceProcessRunning|SendNowRestoreDrain|LifecycleAdapter_CopilotAsyncResume)')
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go`, `manager_interaction_dispatch_cancel.go`, `leftover_agent.go`, `manager_interaction_cancel_stop_test.go`
- `apps/backend/internal/orchestrator/queue_send_now_copilot_test.go` (new); check `task_operations.go` and `event_handlers_clarification_pause.go` for propagation.

## Dependencies

None.

## Risks

Never hold a read lease across writer acquisition. Do not treat a disconnected
stream or an expired wait as proof of process death.

## Parallelism

`sequential`

## Inputs

[Turn settlement](../../specs/tasks/requirements/session-turn-settlement.md),
[Send Now](../../specs/ui/requirements/message-queue-send-now.md), their
designs above and the pinned-client cancellation fixture.

## Resume

```json
{
  "progress": "Implemented and verified Task 01.",
  "files": "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_copilot_async.go; apps/backend/internal/agent/runtime/lifecycle/manager_interaction_copilot_async_cancel_test.go; apps/backend/internal/orchestrator/queue_send_now_copilot_test.go",
  "evidence": "/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/ci-fix5.txt",
  "remaining": "Independent review and publication steps.",
  "next": "Independent Review"
}
```

## Results

CI follow-up: `bash scripts/lint-go-changed apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go apps/backend/internal/agent/runtime/lifecycle/manager_interaction_copilot_async.go` passed with zero issues. The race suite above also passed.

```json
[
  {
    "id": "stop",
    "attempt": 1,
    "revision": "4852921e10c8-dirty",
    "digest": "c9e5944c070fd733e7315767aa93632df4f95f2647477feec858f692b276eb41",
    "observed": "TestCopilotAsyncCancel confirmed successful retirement for nil and closed waiters, confirmed stopped status, native readiness and idle/numbered/dispatch-only/other-provider control behavior.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/verification.txt"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/verification.txt": "2c164e14eaaa0188632a0d1e969c07d863ceac1e8de614b6b3a320490bc3a473"
    },
    "verdict": "pass"
  },
  {
    "id": "replace",
    "attempt": 1,
    "revision": "4852921e10c8-dirty",
    "digest": "c9e5944c070fd733e7315767aa93632df4f95f2647477feec858f692b276eb41",
    "observed": "TestSendNowCopilotAsync waited for cancellation before dispatch and delivered the middle queue entry exactly once, preserving the remaining FIFO entries and turning the predecessor turn.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/verification.txt"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/verification.txt": "2c164e14eaaa0188632a0d1e969c07d863ceac1e8de614b6b3a320490bc3a473"
    },
    "verdict": "pass"
  },
  {
    "id": "unconfirmed",
    "attempt": 1,
    "revision": "4852921e10c8-dirty",
    "digest": "c9e5944c070fd733e7315767aa93632df4f95f2647477feec858f692b276eb41",
    "observed": "Stop and Send Now failure cases returned explicit unconfirmed/owner errors, left the queue and successor untouched, and preserved pending input without competing dispatch.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/verification.txt"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/verification.txt": "2c164e14eaaa0188632a0d1e969c07d863ceac1e8de614b6b3a320490bc3a473"
    },
    "verdict": "pass"
  },
  {
    "id": "stop",
    "attempt": 2,
    "revision": "f18c07adf705-dirty",
    "digest": "161b731c2ef1530654400b72f3b9afb520189fa9f41b30fd9a8ae329adbbc1ae",
    "observed": "The review fixup added a completed-numbered-prompt plus async-tool-wake regression and confirmed retirement is generation-aware. Native replacement preserves the replacement turn binding and no longer publishes AgentBootReady inline.",
    "resolution": "Reconciled .changelog/pr-6152.json in scenario inputs and refreshed proof after the lifecycle, boot-ready and turn-ID corrections.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/verification-fixup.txt"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/verification-fixup.txt": "70a92b1d265555e54f05e49a22ba73cfb23ea3a1959a9f9d0c9178f7706c4148"
    },
    "verdict": "pass"
  },
  {
    "id": "replace",
    "attempt": 2,
    "revision": "f18c07adf705-dirty",
    "digest": "161b731c2ef1530654400b72f3b9afb520189fa9f41b30fd9a8ae329adbbc1ae",
    "observed": "The Send Now mock queue test remains green for exact middle-entry dispatch and FIFO preservation. The lifecycle replacement test verifies native resume and replacement turn-ID preservation after async wake.",
    "resolution": "Reconciled the changelog input and added post-fixup lifecycle and queue proof.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/verification-fixup.txt"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/verification-fixup.txt": "70a92b1d265555e54f05e49a22ba73cfb23ea3a1959a9f9d0c9178f7706c4148"
    },
    "verdict": "pass"
  },
  {
    "id": "unconfirmed",
    "attempt": 2,
    "revision": "f18c07adf705-dirty",
    "digest": "161b731c2ef1530654400b72f3b9afb520189fa9f41b30fd9a8ae329adbbc1ae",
    "observed": "Unconfirmed exit and successor-owner failures remain explicit and retain pending queue/input state; the fixup suite did not admit a competing dispatch.",
    "resolution": "Reran the existing unconfirmed and stale-owner controls with the post-fixup lifecycle package.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/verification-fixup.txt"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/verification-fixup.txt": "70a92b1d265555e54f05e49a22ba73cfb23ea3a1959a9f9d0c9178f7706c4148"
    },
    "verdict": "pass"
  },
  {
    "id": "stop",
    "attempt": 3,
    "revision": "08de215339-dirty",
    "digest": "a9f5eab7b79e3f59979ae8aeff90bb4e7066e37f79399f86f8aa4bbb2dadbdd0",
    "observed": "Copilot cancellation now fences Stop behind the execution lifecycle boundary and validates the startup and prompt generations before and after exit confirmation. The race-enabled suite no longer sees a stale stop or mutable AgentBootReady payload.",
    "resolution": "Added a focused stale-replacement regression and snapped the preserve-native boot-ready payload before asynchronous publication.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/verification-fixup-attempt3.txt"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/verification-fixup-attempt3.txt": "3b7bc11dcfc3040f57e52b79b0726ba1e2f3239959e74377bc3d21b649675351"
    },
    "verdict": "pass"
  },
  {
    "id": "replace",
    "attempt": 3,
    "revision": "08de215339-dirty",
    "digest": "a9f5eab7b79e3f59979ae8aeff90bb4e7066e37f79399f86f8aa4bbb2dadbdd0",
    "observed": "Send Now replacement and restore-drain checks pass with the lifecycle fence, and native resume retains one replacement turn and one queue delivery.",
    "resolution": "Reran the targeted Copilot Send Now suite against the current lifecycle implementation.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/verification-fixup-attempt3.txt"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/verification-fixup-attempt3.txt": "3b7bc11dcfc3040f57e52b79b0726ba1e2f3239959e74377bc3d21b649675351"
    },
    "verdict": "pass"
  },
  {
    "id": "unconfirmed",
    "attempt": 3,
    "revision": "08de215339-dirty",
    "digest": "a9f5eab7b79e3f59979ae8aeff90bb4e7066e37f79399f86f8aa4bbb2dadbdd0",
    "observed": "Unconfirmed and stale-owner cases remain fail-closed; the new startup/prompt generation checks reject successor work instead of retiring it.",
    "resolution": "Reran the lifecycle, agentctl-process and Send Now targeted suites after the stale-replacement fix.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/verification-fixup-attempt3.txt"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/verification-fixup-attempt3.txt": "3b7bc11dcfc3040f57e52b79b0726ba1e2f3239959e74377bc3d21b649675351"
    },
    "verdict": "pass"
  },
  {
    "id": "stop",
    "attempt": 4,
    "revision": "772e0c112a-dirty",
    "digest": "4f1a5a8778bd0c18f83fdbc28a52223658fe28f5624ccd5855aaa52740971016",
    "observed": "Race tests passed for closed and nil waiters, completed prompt wake, workspace survival and unchanged control paths.",
    "resolution": "A stale cancellation previously sent agent.cancel to a new startup. Verify ownership before transport and reject the stale request.",
    "evidence": ["/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/qa-final4.txt"],
    "sha256": {"/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/qa-final4.txt": "59abcc25a9b609622632f742a8501db8a46678b8d0dfcb834838bffac3ab3321"},
    "verdict": "pass"
  },
  {
    "id": "replace",
    "attempt": 4,
    "revision": "772e0c112a-dirty",
    "digest": "4f1a5a8778bd0c18f83fdbc28a52223658fe28f5624ccd5855aaa52740971016",
    "observed": "Native load retained the turn and rejected an old completion. Send Now resumed once and delivered the middle entry once, retaining the other IDs in order.",
    "resolution": "The production adapter lacked resume forwarding and generation 1 was reused. Wire the adapter, retain generations and simulate a stopped agent in the queue test.",
    "evidence": ["/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/qa-final4.txt"],
    "sha256": {"/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/qa-final4.txt": "59abcc25a9b609622632f742a8501db8a46678b8d0dfcb834838bffac3ab3321"},
    "verdict": "pass"
  },
  {
    "id": "unconfirmed",
    "attempt": 4,
    "revision": "772e0c112a-dirty",
    "digest": "4f1a5a8778bd0c18f83fdbc28a52223658fe28f5624ccd5855aaa52740971016",
    "observed": "Denied exit retained the stream and a subsequent Stop succeeded. Unconfirmed Send Now retained all entries without dispatch.",
    "resolution": "The denial regression showed a disconnected live peer. Close its stream only after confirmed exit.",
    "evidence": ["/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/qa-final4.txt"],
    "sha256": {"/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/qa-final4.txt": "59abcc25a9b609622632f742a8501db8a46678b8d0dfcb834838bffac3ab3321"},
    "verdict": "pass"
  },
  {
    "id": "stop",
    "attempt": 5,
    "revision": "93e5d800e4-dirty",
    "digest": "df18a9a97a7015e133b8095a9f8a26940153f21d2d9a501b76c57c279e0b39a7",
    "observed": "Scoped Go lint passed and race-enabled Stop and ownership controls passed.",
    "resolution": "Backend Static Checks flagged an unchecked publication result, a duplicate stopped status, and two capitalized errors. The backend aggregate failed only because of that leaf check.",
    "evidence": ["/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/ci-fix5.txt"],
    "sha256": {"/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/ci-fix5.txt": "7ce8a15ca2fb3bd5848931a9c913731f0f454d4641c85ba624193efe09b3d251"},
    "verdict": "pass"
  },
  {
    "id": "replace",
    "attempt": 5,
    "revision": "93e5d800e4-dirty",
    "digest": "df18a9a97a7015e133b8095a9f8a26940153f21d2d9a501b76c57c279e0b39a7",
    "observed": "Race-enabled native replacement, production adapter wiring, and Send Now checks passed after the lint fix.",
    "resolution": "Handle the publish return without changing asynchronous boot-ready delivery.",
    "evidence": ["/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/ci-fix5.txt"],
    "sha256": {"/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/ci-fix5.txt": "7ce8a15ca2fb3bd5848931a9c913731f0f454d4641c85ba624193efe09b3d251"},
    "verdict": "pass"
  },
  {
    "id": "unconfirmed",
    "attempt": 5,
    "revision": "93e5d800e4-dirty",
    "digest": "df18a9a97a7015e133b8095a9f8a26940153f21d2d9a501b76c57c279e0b39a7",
    "observed": "Race-enabled failed stop, retry and undelivered queue retention checks passed; the typed error still identifies unconfirmed exit.",
    "resolution": "Reuse the stopped wire status constant and preserve the typed failure.",
    "evidence": ["/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/ci-fix5.txt"],
    "sha256": {"/Users/cfl12/.cache/kdev-control/runs/copilot-async-cancel/ci-fix5.txt": "7ce8a15ca2fb3bd5848931a9c913731f0f454d4641c85ba624193efe09b3d251"},
    "verdict": "pass"
  }
]
```
