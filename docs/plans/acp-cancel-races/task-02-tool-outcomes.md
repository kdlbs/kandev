---
id: "02-tool-outcomes"
specification_version: 1
title: "Keep truthful tool outcomes"
status: done
wave: 2
depends_on: ["01-ordered-cancel"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-ACP-PROMPT-CANCELLATION-002
acceptance_criteria:
  - AC-AGENTS-ACP-PROMPT-CANCELLATION-002.1
  - AC-AGENTS-ACP-PROMPT-CANCELLATION-002.2
  - AC-AGENTS-ACP-PROMPT-CANCELLATION-002.3
system_design:
  - ../../specs/agents/system-design/acp-prompt-cancellation.md
---

# Task 02: Keep truthful tool outcomes

## Summary

Open calls get a final status when a prompt fails or is abandoned. A late result
keeps its output or error text. A cancelled call stays cancelled when its turn ends.

## In scope

- Close open calls on the abandoned, provider diagnostic, and prompt error paths, after queued updates.
- Settle unverified OpenCode launches before the sweep when a native retry wait expires.
- Take capacity evidence before cleanup, and pass it to `sendRetainedPromptError`.
- Keep a bounded payload for cancelled calls, and use it once for a late final result.
- Add `cancelled` to the final statuses in `completePendingToolCallsForTurnTx`.

## Out of scope

- Frames that arrive after abandoned-prompt cleanup (issue 5784).
- Repair of stored rows, and UI changes.

## Acceptance

- A failed or abandoned prompt leaves no ordinary open call, and preserved work keeps its state.
- A late failed result carries its error text and `SettledToolUpdate`, and the call stays out of `activeToolCalls`.
- A cancelled stored call stays cancelled at turn end, while `in_progress` still becomes `complete`.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6262.json",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_async_complete.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_cancel_order_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_cancel_outcome_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_cancel_scope_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_copilot_native.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_cancel.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_failure.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_resume.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_transition.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/cursor_child.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_copilot_shell.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/native_retry_wait.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_background.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_child.go",
    "apps/backend/internal/task/repository/session_repository_test.go",
    "apps/backend/internal/task/repository/sqlite/conversation_receipts.go",
    "apps/backend/internal/task/service/turn_tool_status_test.go",
    "apps/web/e2e/tests/kubernetes/kubernetes-failure-recovery.spec.ts",
    "docs/specs/agents/requirements/acp-prompt-cancellation.md"
  ],
  "scenarios": [
    {
      "id": "prompt-end-calls",
      "ac": [
        "AC-AGENTS-ACP-PROMPT-CANCELLATION-002.1"
      ],
      "owner": "02-tool-outcomes",
      "setup": "agent with an ordinary open call and a subagent call",
      "action": "fail the prompt, or open a call after a cancel and never answer",
      "expected": "the ordinary call becomes cancelled before a terminal event, and the subagent stays active",
      "check": "TestPromptFailureClosesOpenToolCalls and TestAbandonedPromptClosesLateToolCall in acp/adapter_cancel_outcome_test.go",
      "surfaces": []
    },
    {
      "id": "capacity-evidence",
      "ac": [
        "AC-AGENTS-ACP-PROMPT-CANCELLATION-002.1"
      ],
      "owner": "02-tool-outcomes",
      "setup": "capacity failure with an unverified background launch",
      "action": "settle the failed prompt",
      "expected": "the capacity snapshot still reports unaccounted background work",
      "check": "TestPromptFailureKeepsCapacityEvidence in acp/adapter_cancel_outcome_test.go",
      "surfaces": []
    },
    {
      "id": "late-result",
      "ac": [
        "AC-AGENTS-ACP-PROMPT-CANCELLATION-002.2"
      ],
      "owner": "02-tool-outcomes",
      "setup": "cancelled generic, shell, and file edit calls",
      "action": "send a failed or completed result, then repeat it",
      "expected": "the first result has its text and is marked settled, and no call is active",
      "check": "TestLateResultAfterCancelKeepsPayload in acp/adapter_cancel_outcome_test.go",
      "surfaces": []
    },
    {
      "id": "stored-status",
      "ac": [
        "AC-AGENTS-ACP-PROMPT-CANCELLATION-002.3"
      ],
      "owner": "02-tool-outcomes",
      "setup": "task store with cancelled, error, and in_progress calls",
      "action": "complete the turn and read the messages",
      "expected": "cancelled and error stay unchanged, and in_progress becomes complete",
      "check": "TestSQLiteRepository_CompletePendingToolCallsForTurn and TestCompleteTurnKeepsCancelledToolCall",
      "surfaces": [],
      "cadence": "integrated"
    },
    {
      "id": "native-retry-launch",
      "ac": [
        "AC-AGENTS-ACP-PROMPT-CANCELLATION-002.1"
      ],
      "owner": "02-tool-outcomes",
      "setup": "OpenCode prompt with an unverified background launch",
      "action": "fail the prompt because the provider retry wait expired",
      "expected": "the launch becomes unknown before the error event and is never reported as cancelled",
      "check": "TestNativeRetryFailureSettlesBackgroundLaunch in acp/adapter_cancel_outcome_test.go",
      "surfaces": []
    }
  ]
}
```

## Verification

Write the regression tests first, and record their expected failures. Then run
this block from the repository root.

```bash
(cd apps/backend && go test -trimpath -race -count=1 ./internal/agentctl/server/adapter/transport/acp)
(cd apps/backend && go test -trimpath -count=1 ./internal/task/repository/... -run 'CompletePendingToolCallsForTurn|ToolCompletion|MessageCRUD')
(cd apps/backend && go test -trimpath -count=1 ./internal/task/service -run 'TestCompleteTurn')
git diff --check
```

The most serious likely failure is an unsafe automatic retry after cleanup hides
background work. The `capacity-evidence` scenario exposes it. CI owns the complete
task storage and orchestrator packages.

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_cancel.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_failure.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/native_retry_wait.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_cancel_outcome_test.go`
- `apps/backend/internal/task/repository/sqlite/conversation_receipts.go`
- `apps/backend/internal/task/repository/session_repository_test.go`
- `apps/backend/internal/task/service/turn_tool_status_test.go`

## Dependencies

[Task 01](task-01-ordered-cancel.md). Its bounded barrier runs the abandoned-prompt cleanup.

## Risks

- Cleanup before the capacity snapshot could remove proof of background work. The `capacity-evidence` scenario covers this order.
- A restored payload must not revive background work or a Monitor.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/agents/requirements/acp-prompt-cancellation.md)
- [System design](../../specs/agents/system-design/acp-prompt-cancellation.md)
- [Root causes](plan.md#root-causes) and the reproduction tests in the issues

## Results

```json
[
  {
    "id": "prompt-end-calls",
    "attempt": 1,
    "revision": "18cdae480c0085d8a746ee315e33443df388ac33+dirty",
    "digest": "77c10eab716bb49bc6de2dbce595bb3b3fa8820a6170e2ac27cc52f3d36c5174",
    "command": "cd apps/backend && go test -trimpath -race -count=1 ./internal/agentctl/server/adapter/transport/acp",
    "observed": "RED left the calls in_progress. GREEN cancelled them before the terminal event, and the subagent stayed active.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-cancel-races/red1.log",
      "~/.cache/kdev-control/runs/acp-cancel-races/acp-full.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-cancel-races/red1.log": "79132f612da9c7da03cb6c93337324cb43c30600008c85494bd409dc8615c63d",
      "~/.cache/kdev-control/runs/acp-cancel-races/acp-full.log": "4e27f162844fe0b65b1916a2b645e21bd3f756a1488c8be4089a1ec93f3cf40f"
    },
    "verdict": "pass"
  },
  {
    "id": "capacity-evidence",
    "attempt": 1,
    "revision": "18cdae480c0085d8a746ee315e33443df388ac33+dirty",
    "digest": "77c10eab716bb49bc6de2dbce595bb3b3fa8820a6170e2ac27cc52f3d36c5174",
    "command": "cd apps/backend && go test -trimpath -race -count=1 ./internal/agentctl/server/adapter/transport/acp",
    "observed": "RED settled the launch after the error event. GREEN settled it first and still reported unaccounted background work. Taking the snapshot after cleanup made the test fail.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-cancel-races/red1.log",
      "~/.cache/kdev-control/runs/acp-cancel-races/acp-full.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-cancel-races/red1.log": "79132f612da9c7da03cb6c93337324cb43c30600008c85494bd409dc8615c63d",
      "~/.cache/kdev-control/runs/acp-cancel-races/acp-full.log": "4e27f162844fe0b65b1916a2b645e21bd3f756a1488c8be4089a1ec93f3cf40f"
    },
    "verdict": "pass"
  },
  {
    "id": "late-result",
    "attempt": 1,
    "revision": "18cdae480c0085d8a746ee315e33443df388ac33+dirty",
    "digest": "77c10eab716bb49bc6de2dbce595bb3b3fa8820a6170e2ac27cc52f3d36c5174",
    "command": "cd apps/backend && go test -trimpath -race -count=1 ./internal/agentctl/server/adapter/transport/acp",
    "observed": "RED had no payload for generic, shell, and file edit calls. GREEN kept the payload and text once, and no call became active.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-cancel-races/red1.log",
      "~/.cache/kdev-control/runs/acp-cancel-races/acp-full.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-cancel-races/red1.log": "79132f612da9c7da03cb6c93337324cb43c30600008c85494bd409dc8615c63d",
      "~/.cache/kdev-control/runs/acp-cancel-races/acp-full.log": "4e27f162844fe0b65b1916a2b645e21bd3f756a1488c8be4089a1ec93f3cf40f"
    },
    "verdict": "pass"
  },
  {
    "id": "native-retry-launch",
    "attempt": 1,
    "revision": "18cdae480c0085d8a746ee315e33443df388ac33+dirty",
    "digest": "77c10eab716bb49bc6de2dbce595bb3b3fa8820a6170e2ac27cc52f3d36c5174",
    "command": "cd apps/backend && go test -trimpath -race -count=1 ./internal/agentctl/server/adapter/transport/acp",
    "observed": "RED reported the launch as cancelled. GREEN reported it as unknown before the error event.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-cancel-races/red-native-retry.log",
      "~/.cache/kdev-control/runs/acp-cancel-races/acp-full.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-cancel-races/red-native-retry.log": "de6dd2955974df20b0027a077c22af687606ce5d2e0106c273c4b4cbc63b1b1b",
      "~/.cache/kdev-control/runs/acp-cancel-races/acp-full.log": "4e27f162844fe0b65b1916a2b645e21bd3f756a1488c8be4089a1ec93f3cf40f"
    },
    "verdict": "pass"
  },
  {
    "id": "stored-status",
    "attempt": 1,
    "revision": "18cdae480c0085d8a746ee315e33443df388ac33+dirty",
    "digest": "77c10eab716bb49bc6de2dbce595bb3b3fa8820a6170e2ac27cc52f3d36c5174",
    "command": "cd apps/backend && go test -trimpath -count=1 ./internal/task/repository/... -run 'CompletePendingToolCallsForTurn|ToolCompletion|MessageCRUD' && go test -trimpath -count=1 ./internal/task/service -run 'TestCompleteTurn'",
    "observed": "RED stored cancelled as complete. GREEN kept cancelled and error, and in_progress still became complete.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-cancel-races/red4.log",
      "~/.cache/kdev-control/runs/acp-cancel-races/red5.log",
      "~/.cache/kdev-control/runs/acp-cancel-races/repository.log",
      "~/.cache/kdev-control/runs/acp-cancel-races/service.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-cancel-races/red4.log": "6c6b17423938d9403a14f0b746607eb9048b07575f97c0bb0d1009b07cbfb734",
      "~/.cache/kdev-control/runs/acp-cancel-races/red5.log": "40d0a3530e0b2205bcc569e7c2d9e728d2cb5996e3fdc1b8462f6ddd07e59fcd",
      "~/.cache/kdev-control/runs/acp-cancel-races/repository.log": "5d2a0bb152c1678b6235dce576a393fd2ef1598256a1305f823be3824f0ce88a",
      "~/.cache/kdev-control/runs/acp-cancel-races/service.log": "85f584176d9ddffd4d8be6e9debe29b0bda9d0669beac114ecc9b5b289b770a2"
    },
    "verdict": "pass"
  }
]
```
