---
id: "03-v2-tool-outcomes"
specification_version: 1
title: "Close open calls in ACP v2"
status: done
wave: 3
depends_on: ["02-tool-outcomes"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-ACP-PROMPT-CANCELLATION-002
acceptance_criteria:
  - AC-AGENTS-ACP-PROMPT-CANCELLATION-002.1
  - AC-AGENTS-ACP-PROMPT-CANCELLATION-002.2
system_design:
  - ../../specs/agents/system-design/acp-prompt-cancellation.md
---

# Task 03: Close open calls in ACP v2

## Summary

ACP v2 sessions get the same truthful outcomes as v1. A cancelled or failed turn
leaves no ordinary call running.

## In scope

- Track the calls that open during a v2 turn.
- Project `cancelled` for the remaining calls before each terminal event except `end_turn`.
- Keep calls that belong to background work or a running child session.
- Map the wire status `cancelled` in `toolStatus`.

## Out of scope

- Calls that stay open after `end_turn`.
- The separate terminal card, which follows the terminal's own exit status.
- The state of a denied background command (issue 6253).

## Acceptance

- After each unsuccessful v2 outcome, an ordinary open call is cancelled before the terminal event.
- Background and child work keeps its state.
- A late failed result shows its error text and starts no turn.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_async_complete.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_cancel_order_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_cancel_outcome_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_copilot_native.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_cancel.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_failure.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_resume.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/cursor_child.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/native_retry_wait.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_child.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/open_calls.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/open_calls_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/provider_replacement.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go",
    "apps/backend/internal/agentctl/server/process/probe/groups_test.go",
    "apps/backend/internal/task/repository/session_repository_test.go",
    "apps/backend/internal/task/repository/sqlite/conversation_receipts.go",
    "apps/backend/internal/task/service/turn_tool_status_test.go",
    "docs/specs/agents/README.md"
  ],
  "scenarios": [
    {
      "id": "v2-turn-outcomes",
      "ac": [
        "AC-AGENTS-ACP-PROMPT-CANCELLATION-002.1"
      ],
      "owner": "03-v2-tool-outcomes",
      "setup": "v2 turn with one open and one completed call",
      "action": "end it as cancelled, error, refusal, unknown, or by disconnect, and as end_turn",
      "expected": "the open call becomes cancelled before the terminal event, except after end_turn, and the completed call does not change",
      "check": "TestUnsuccessfulTurnCancelsOpenCalls in acpv2/open_calls_test.go",
      "surfaces": []
    },
    {
      "id": "v2-preserved-work",
      "ac": [
        "AC-AGENTS-ACP-PROMPT-CANCELLATION-002.1"
      ],
      "owner": "03-v2-tool-outcomes",
      "setup": "calls bound to a background terminal, a foreground terminal, and a running child session",
      "action": "cancel the turn",
      "expected": "only the foreground terminal call becomes cancelled",
      "check": "TestCancelledTurnKeepsBackgroundCalls in acpv2/open_calls_test.go",
      "surfaces": []
    },
    {
      "id": "v2-late-result",
      "ac": [
        "AC-AGENTS-ACP-PROMPT-CANCELLATION-002.2"
      ],
      "owner": "03-v2-tool-outcomes",
      "setup": "call that the adapter cancelled, and a call that the agent reports as cancelled",
      "action": "send a failed result for the first call",
      "expected": "the result has its error text and starts no turn, and the second call has status cancelled",
      "check": "TestLateResultAfterCancelledTurn in acpv2/open_calls_test.go",
      "surfaces": []
    }
  ]
}
```

## Verification

Write the regression tests first, and record their expected failures. Then run
this block from the repository root.

```bash
(cd apps/backend && go test -trimpath -race -count=1 ./internal/agentctl/server/adapter/transport/acpv2)
git diff --check
```

The most likely failure is a background command that becomes cancelled while it
runs. The `v2-preserved-work` scenario exposes it.

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/open_calls.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/open_calls_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools.go`

## Dependencies

[Task 02](task-02-tool-outcomes.md). Its storage rule keeps the cancelled status at turn end.

## Risks

- An agent that omits its background list can lose the running state of a terminal call. A later final result still corrects the card.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/agents/requirements/acp-prompt-cancellation.md)
- [System design](../../specs/agents/system-design/acp-prompt-cancellation.md#acp-v2)
- [Root causes](plan.md#root-causes)

## Results

```json
[
  {
    "id": "v2-turn-outcomes",
    "attempt": 1,
    "revision": "18cdae480c0085d8a746ee315e33443df388ac33+dirty",
    "digest": "1ad7194b0597f04a6a774ece88771c35dec3de4397d69adec30dad815d77ac61",
    "command": "cd apps/backend && go test -trimpath -race -count=1 ./internal/agentctl/server/adapter/transport/acpv2",
    "observed": "RED left the call running for each unsuccessful outcome. GREEN cancelled it before the terminal event, and end_turn did not change.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-cancel-races/red3.log",
      "~/.cache/kdev-control/runs/acp-cancel-races/acpv2-full.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-cancel-races/red3.log": "3d6f4fa24a138fe4db62746cba503c9085870afca47d0ecec5150d565e0804bf",
      "~/.cache/kdev-control/runs/acp-cancel-races/acpv2-full.log": "990e7ec3e580ee7a26ae8996082707093d449bcdadd96914dd3c7d1d39c6cd36"
    },
    "verdict": "pass"
  },
  {
    "id": "v2-preserved-work",
    "attempt": 1,
    "revision": "18cdae480c0085d8a746ee315e33443df388ac33+dirty",
    "digest": "1ad7194b0597f04a6a774ece88771c35dec3de4397d69adec30dad815d77ac61",
    "command": "cd apps/backend && go test -trimpath -race -count=1 ./internal/agentctl/server/adapter/transport/acpv2",
    "observed": "GREEN cancelled only the plain and foreground terminal calls. Background terminal, child session, and nested calls stayed running.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-cancel-races/red3.log",
      "~/.cache/kdev-control/runs/acp-cancel-races/acpv2-full.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-cancel-races/red3.log": "3d6f4fa24a138fe4db62746cba503c9085870afca47d0ecec5150d565e0804bf",
      "~/.cache/kdev-control/runs/acp-cancel-races/acpv2-full.log": "990e7ec3e580ee7a26ae8996082707093d449bcdadd96914dd3c7d1d39c6cd36"
    },
    "verdict": "pass"
  },
  {
    "id": "v2-late-result",
    "attempt": 1,
    "revision": "18cdae480c0085d8a746ee315e33443df388ac33+dirty",
    "digest": "1ad7194b0597f04a6a774ece88771c35dec3de4397d69adec30dad815d77ac61",
    "command": "cd apps/backend && go test -trimpath -race -count=1 ./internal/agentctl/server/adapter/transport/acpv2",
    "observed": "GREEN showed the late error text without a turn, and kept a cancelled status that the agent reported.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-cancel-races/red3.log",
      "~/.cache/kdev-control/runs/acp-cancel-races/acpv2-full.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-cancel-races/red3.log": "3d6f4fa24a138fe4db62746cba503c9085870afca47d0ecec5150d565e0804bf",
      "~/.cache/kdev-control/runs/acp-cancel-races/acpv2-full.log": "990e7ec3e580ee7a26ae8996082707093d449bcdadd96914dd3c7d1d39c6cd36"
    },
    "verdict": "pass"
  }
]
```
