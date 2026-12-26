---
id: "01-ordered-cancel"
specification_version: 1
title: "Make cancellation ordered and bounded"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-ACP-PROMPT-CANCELLATION-001
acceptance_criteria:
  - AC-AGENTS-ACP-PROMPT-CANCELLATION-001.1
  - AC-AGENTS-ACP-PROMPT-CANCELLATION-001.2
  - AC-AGENTS-ACP-PROMPT-CANCELLATION-001.3
  - AC-AGENTS-ACP-PROMPT-CANCELLATION-001.4
  - AC-AGENTS-ACP-PROMPT-CANCELLATION-001.5
system_design:
  - ../../specs/agents/system-design/acp-prompt-cancellation.md
---

# Task 01: Make cancellation ordered and bounded

## Summary

Overlapping cancels no longer panic. Updates and barriers keep their arrival
order, also when a session loads. Cancel and prompt release no longer wait without
a limit for blocked output.

## In scope

- Check and close `abortCh` under `promptTurnMu`.
- Add one admission helper for all `notifQueue` senders, with a mutex over the byte wait and the send. Capture prompt generation before the wait.
- Send `session/cancel` first, then use the bounded cleanup barrier for all providers.
- Queue abandoned-prompt cleanup and release the gate without `updateEmitMu`. Use one path for both timer orders, and keep reported usage.
- Emit `turn_started` through a bounded barrier.
- Set the session loading state inside a FIFO barrier in `loadSessionWithReplay`.

## Out of scope

- Late result payloads, prompt error cleanup, and storage. Task 02 owns these.
- A lossy or larger output buffer.

## Acceptance

- Concurrent `Cancel` calls return without a panic under `-race`.
- With a full `updatesCh`, the agent receives `session/cancel` and the next `session/prompt` while nothing reads. A later drain returns all events in order.
- A result queued before the cancel cleanup or `session/load` completes its call, and replay stays suppressed.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_async_complete.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_cancel_order_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_cancel_scope_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_copilot_native.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_cancel.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_resume.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_transition.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/cursor_child.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_child.go"
  ],
  "scenarios": [
    {
      "id": "concurrent-cancel",
      "ac": [
        "AC-AGENTS-ACP-PROMPT-CANCELLATION-001.1"
      ],
      "owner": "01-ordered-cancel",
      "setup": "one prompt whose RPC has ended",
      "action": "call Cancel from many goroutines in repeated rounds",
      "expected": "each call returns and abortCh closes once",
      "check": "TestConcurrentCancelSignalsOnce in acp/adapter_cancel_order_test.go",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "blocked-output",
      "ac": [
        "AC-AGENTS-ACP-PROMPT-CANCELLATION-001.2",
        "AC-AGENTS-ACP-PROMPT-CANCELLATION-001.3"
      ],
      "owner": "01-ordered-cancel",
      "setup": "silent agent, full output channel, with an open call or one waiting message",
      "action": "cancel, start a second prompt, then drain",
      "expected": "the agent receives the cancel and second prompt before the drain, and all output stays in order",
      "check": "TestCancelWithBlockedOutputReleasesPrompt in acp/adapter_cancel_order_test.go",
      "surfaces": []
    },
    {
      "id": "byte-wait-order",
      "ac": [
        "AC-AGENTS-ACP-PROMPT-CANCELLATION-001.4"
      ],
      "owner": "01-ordered-cancel",
      "setup": "verified Claude bridge, held worker, full byte budget, waiting completed result",
      "action": "cancel, then release the worker",
      "expected": "the call completes with its payload and is never cancelled",
      "check": "TestCancelKeepsResultWaitingForBytes in acp/adapter_cancel_order_test.go",
      "surfaces": []
    },
    {
      "id": "result-before-load",
      "ac": [
        "AC-AGENTS-ACP-PROMPT-CANCELLATION-001.5"
      ],
      "owner": "01-ordered-cancel",
      "setup": "open call whose completed result waits in the queue behind a held worker",
      "action": "start session/load, then release the worker",
      "expected": "the live result completes the call, and replayed history stays suppressed",
      "check": "TestSessionLoadKeepsQueuedToolResult in acp/adapter_cancel_order_test.go",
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
git diff --check
```

The most likely failure is a new unbounded wait on blocked output. The
`blocked-output` scenario exposes it because nothing reads until both requests
reach the agent.

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_async_complete.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_copilot_native.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_cancel.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_resume.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/cursor_child.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_child.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_cancel_order_test.go`

## Dependencies

No work order. The branch must contain [PR 6251](https://github.com/kdlbs/kandev/pull/6251), which adds `CancelWithEvidence`.

## Risks

- The admission helper must not run while the caller holds `a.mu` or on the update worker. Either can deadlock.
- The race test depends on scheduling. Repeat short rounds within a few seconds, and prove the failure before the fix.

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
    "id": "concurrent-cancel",
    "attempt": 1,
    "revision": "18cdae480c0085d8a746ee315e33443df388ac33+dirty",
    "digest": "6c07e79df1ad294f8b323eb84deca44e6c1b25221f1bb051ee28e540269d87ba",
    "command": "cd apps/backend && go test -trimpath -race -count=1 ./internal/agentctl/server/adapter/transport/acp",
    "observed": "RED panicked with close of closed channel. GREEN returned from every overlapping Cancel for one second of rounds with 16 callers.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-cancel-races/red2.log",
      "~/.cache/kdev-control/runs/acp-cancel-races/acp-full.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-cancel-races/red2.log": "8837eb2da27783d660a625a62f46ce9f84db1699c25424d2aa8028d28e73aace",
      "~/.cache/kdev-control/runs/acp-cancel-races/acp-full.log": "4e27f162844fe0b65b1916a2b645e21bd3f756a1488c8be4089a1ec93f3cf40f"
    },
    "verdict": "pass"
  },
  {
    "id": "blocked-output",
    "attempt": 1,
    "revision": "18cdae480c0085d8a746ee315e33443df388ac33+dirty",
    "digest": "6c07e79df1ad294f8b323eb84deca44e6c1b25221f1bb051ee28e540269d87ba",
    "command": "cd apps/backend && go test -trimpath -race -count=1 ./internal/agentctl/server/adapter/transport/acp",
    "observed": "RED blocked session/cancel or the next prompt for 2 s. GREEN delivered both with nothing reading, then the earlier output before turn_started.",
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
    "id": "byte-wait-order",
    "attempt": 1,
    "revision": "18cdae480c0085d8a746ee315e33443df388ac33+dirty",
    "digest": "6c07e79df1ad294f8b323eb84deca44e6c1b25221f1bb051ee28e540269d87ba",
    "command": "cd apps/backend && go test -trimpath -race -count=1 ./internal/agentctl/server/adapter/transport/acp",
    "observed": "RED reported cancelled and then complete. GREEN reported only complete, with its payload.",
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
    "id": "result-before-load",
    "attempt": 1,
    "revision": "18cdae480c0085d8a746ee315e33443df388ac33+dirty",
    "digest": "6c07e79df1ad294f8b323eb84deca44e6c1b25221f1bb051ee28e540269d87ba",
    "command": "cd apps/backend && go test -trimpath -race -count=1 ./internal/agentctl/server/adapter/transport/acp",
    "observed": "RED dropped the queued result. GREEN completed the call. Existing load suppression tests also passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-cancel-races/red1.log",
      "~/.cache/kdev-control/runs/acp-cancel-races/acp-full.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-cancel-races/red1.log": "79132f612da9c7da03cb6c93337324cb43c30600008c85494bd409dc8615c63d",
      "~/.cache/kdev-control/runs/acp-cancel-races/acp-full.log": "4e27f162844fe0b65b1916a2b645e21bd3f756a1488c8be4089a1ec93f3cf40f"
    },
    "verdict": "pass"
  }
]
```
