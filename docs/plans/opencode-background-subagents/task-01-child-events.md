---
id: "01-child-events"
specification_version: 1
title: "Route and persist OpenCode child events"
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-AGENTS-SUBAGENT-LIFECYCLE-006
system_design:
  - ../../specs/agents/system-design/subagent-provider-lifecycle.md
acceptance_criteria:
  - AC-AGENTS-SUBAGENT-LIFECYCLE-006.1
  - AC-AGENTS-SUBAGENT-LIFECYCLE-006.2
  - AC-AGENTS-SUBAGENT-LIFECYCLE-006.3
  - AC-AGENTS-SUBAGENT-LIFECYCLE-006.4
---

# Route and persist OpenCode child events

## Summary

Start with TestOpenCodeChildWire using the real SDK pipe like cursor_child_test.go.
Expect the initialize metadata assertion to fail first. Verify exact receipt
content and optional metadata against 2.6.6 before coding the join. Implement
the OpenCode dialect, capability, allowed method and ordered notifWork branch.
Follow the design for identity, child-only routing and retirement. Trace
recordSubagentContextFromFrame and recordBackgroundWorkObservationFromToolPayload
before changing shared handlers. Preserve the existing late-delivery guards.

## Out of scope

Follow the [package exclusions](plan.md#scope-and-technical-approach).

## Acceptance

- The pipe emits one card per child and independent running and terminal observations across prompt return.
- The service records the correct origin, context, tool nesting and durable outcomes without opening a turn.
- Unsupported peers and obsolete bindings cannot create live work.


## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_helpers.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_suggestion.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_notice.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/cursor_child_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_opencode.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/normalize.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_background_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_child.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_child_launch.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_child_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_plugin_claims.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/subagent.go",
    "apps/backend/internal/orchestrator/event_handlers_background_work.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/late_subagent_delivery_test.go",
    "apps/backend/internal/orchestrator/opencode_child_delivery_test.go",
    "apps/backend/internal/task/repository/sqlite/conversation_receipts.go",
    "apps/backend/internal/task/repository/sqlite/message.go",
    "apps/backend/internal/task/repository/sqlite/tool_completion_background_test.go"
  ],
  "scenarios": [
    {
      "id": "wire",
      "ac": [
        "AC-AGENTS-SUBAGENT-LIFECYCLE-006.1",
        "AC-AGENTS-SUBAGENT-LIFECYCLE-006.2",
        "AC-AGENTS-SUBAGENT-LIFECYCLE-006.3"
      ],
      "setup": "OpenCode interactive pipe with child opt-in",
      "action": "Replay launch, created and running in both join orders, complete launch and root, then send nested tools, text and terminal updates",
      "expected": "Ordered child events and independent observations survive prompt return. No parent text or extra completion.",
      "check": "TestOpenCodeChildWire",
      "surfaces": [],
      "risk": "high",
      "cadence": "early",
      "owner": "01-child-events"
    },
    {
      "id": "isolation",
      "ac": [
        "AC-AGENTS-SUBAGENT-LIFECYCLE-006.4"
      ],
      "setup": "Legacy task, other peer, disabled jobs and a replaced root",
      "action": "Send conflicting ancestry, duplicate terminal, stale running, unknown follow-up and invalid frames. Tear down a live connection.",
      "expected": "Legacy behavior preserved, no foreign activity or false success. Cards still work with job display disabled.",
      "check": "TestOpenCodeChildIsolation and Cursor and OpenCode controls",
      "surfaces": [],
      "owner": "01-child-events"
    },
    {
      "id": "delivery",
      "ac": [
        "AC-AGENTS-SUBAGENT-LIFECYCLE-006.1",
        "AC-AGENTS-SUBAGENT-LIFECYCLE-006.2",
        "AC-AGENTS-SUBAGENT-LIFECYCLE-006.3",
        "AC-AGENTS-SUBAGENT-LIFECYCLE-006.4"
      ],
      "setup": "Real service repositories with two descendants and successor prompt",
      "action": "Finish one child, append late tools to the other, replay failure and interruption separately, then reopen storage",
      "expected": "One original-turn context and job per run. One remains active until last terminal. Fresh reads retain outcomes. Successor untouched.",
      "check": "TestOpenCodeChildDelivery and TestLateSubagentDelivery",
      "surfaces": [],
      "owner": "01-child-events"
    }
  ]
}
```

## Verification

Save the failing handshake and passing event sequence, then independent message,
subagent and job readbacks including execution, origin and finished timestamps.
Exercise same-session follow-up separately from stale replay. Restart restores
history only. No queue pause API or provider reconnect replay is introduced.

```bash
(cd apps/backend && go test -trimpath ./internal/agentctl/server/adapter/transport/acp -run 'Test(OpenCodeChild|CursorBackgroundSubagent|OpenCodeBackgroundLaunchIdentity|OpenCodeLaunchCompleteIsNotJobComplete)')
(cd apps/backend && go test -trimpath ./internal/orchestrator -run 'Test(OpenCodeChildDelivery|LateSubagentDelivery)')
bash scripts/lint-go-changed apps/backend/internal/agentctl/server/adapter/transport/acp/{adapter,adapter_helpers,adapter_prompt_suggestion,adapter_session_notice,adapter_updates,adapter_session,adapter_tools,dialect_opencode,opencode_child,opencode_child_launch,opencode_child_test,opencode_plugin_claims}.go
bash scripts/lint-go-changed apps/backend/internal/orchestrator/{event_handlers_streaming,event_handlers_background_work,late_subagent_delivery_test,opencode_child_delivery_test}.go
bash scripts/lint-go-changed apps/backend/internal/task/repository/sqlite/{conversation_receipts,message,tool_completion_background_test}.go
git diff --check
```

## Files likely touched

The Scenarios inputs give exact paths. Extend the list before recording proof
if other files change. Keep unchanged controls as regression inputs.

## Dependencies

None

## Risks

A completed launch can clear ownership before the child reports. Test
the first post-return frame with no active prompt and again during a successor.

## Parallelism

sequential

## Inputs

[Provider design](../../specs/agents/system-design/subagent-provider-lifecycle.md#opencode-background-children)
and [diagnosis](plan.md#overview).

## Results

```json
[
  {
    "id": "wire",
    "attempt": 1,
    "verdict": "pass",
    "revision": "d0fa72d3ed3bd66965ce02ee7e7c14f34e917769 with uncommitted implementation changes",
    "digest": "bdd86a1e49d8d61d43a26fa63c144c8cd44ccb0a795f60271d327a3200448e9b",
    "observed": "OpenCode interactive handshake advertised opencode/child-session-updates independently of job display. Replayed launch-first and child-first orders with created/running, child tool call/result, bounded text and terminal updates: one stable card per child, prefix-stripped child titles, child tools under the immediate card, terminal job observation with finished_at, and no parent text/completion synthesis. Focused ACP tests and changed-Go lint passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-background-subagents/final-acp-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/final-go-lint-acp.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-background-subagents/final-acp-tests.log": "85f711654a5f38f11cf9db88c4012d56da66bf36d07ec4b995fd3315e8efdcae",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/final-go-lint-acp.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "isolation",
    "attempt": 1,
    "verdict": "pass",
    "revision": "d0fa72d3ed3bd66965ce02ee7e7c14f34e917769 with uncommitted implementation changes",
    "digest": "bdd86a1e49d8d61d43a26fa63c144c8cd44ccb0a795f60271d327a3200448e9b",
    "observed": "Legacy task, Cursor peer ignoring OpenCode envelopes, and cards with jobs disabled stayed on existing paths. Conflicting parent/depth, cycles, foreign roots, blank/invalid updates, duplicate terminal and stale running frames emitted nothing new; unknown follow-up created no card/job; replacement retired active children as unknown and cleared bindings; Close discarded tracking. Focused ACP tests and changed-Go lint passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-background-subagents/final-acp-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/final-go-lint-acp.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-background-subagents/final-acp-tests.log": "85f711654a5f38f11cf9db88c4012d56da66bf36d07ec4b995fd3315e8efdcae",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/final-go-lint-acp.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "delivery",
    "attempt": 1,
    "verdict": "pass",
    "revision": "d0fa72d3ed3bd66965ce02ee7e7c14f34e917769 with uncommitted implementation changes",
    "digest": "bdd86a1e49d8d61d43a26fa63c144c8cd44ccb0a795f60271d327a3200448e9b",
    "observed": "Real task repositories recorded one original-turn context and durable job per descendant across completion and a successor prompt; outer and nested children retained parent/turn attribution, late tools persisted under the immediate card, interruption and failure settled only their jobs with finished timestamps, fresh service reads retained outcomes, and duplicate reports did not revive work. Task-service turn completion now leaves active detached background cards open; SQLite/Postgres-dialect predicate test (Postgres branch skipped without DSN) and orchestrator LateSubagentDelivery passed. Changed-Go lint passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-background-subagents/final-orchestrator-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/final-sqlite-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/final-go-lint-orchestrator.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/final-go-lint-sqlite.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-background-subagents/final-orchestrator-tests.log": "0e5a4775545e181998496f74d5c154924256273f04a53acefeb454d90a900991",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/final-sqlite-tests.log": "a2fb8a3c146c91595b273eed57240e26e2588bfa578f5d321055cdd4e0021530",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/final-go-lint-orchestrator.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/final-go-lint-sqlite.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  }
]
```
