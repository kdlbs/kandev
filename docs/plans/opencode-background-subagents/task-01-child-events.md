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
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_child_guard_test.go",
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
  },
  {
    "id": "wire",
    "attempt": 2,
    "verdict": "pass",
    "revision": "c1b9af904679c5ad1bff386ae25febad89f3f090 with uncommitted review corrections",
    "digest": "7140b23c3e16641fe1d8cbe42b3f08f8c2c0c33ce539b20f624e69d06b4ae6a7",
    "observed": "Wire handshake, launch-first and child-first child tracking, child tool/result routing, bounded result text and terminal job settlement still pass on the corrected guard implementation. Focused OpenCode ACP tests include the new guard regressions and changed-Go lint reported 0 issues.",
    "resolution": "Re-ran wire coverage after the review correction added positive subagent identity and valid evidence checks, pre-activation child update validation, failed follow-up clearing and failed launch tool outcomes. Reviewer-confirmed failures are retained at /root/.cache/kdev-control/runs/review6061-YH5p/confirmed.log.",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review-acp-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review-go-lint-acp.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review-acp-tests.log": "55e96bed01ac961acc78918b0b99aeb8190d24bd3df80d07fa7f7e02b5a85202",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review-go-lint-acp.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "isolation",
    "attempt": 2,
    "verdict": "pass",
    "revision": "c1b9af904679c5ad1bff386ae25febad89f3f090 with uncommitted review corrections",
    "digest": "7140b23c3e16641fe1d8cbe42b3f08f8c2c0c33ce539b20f624e69d06b4ae6a7",
    "observed": "Unrelated inspect results with metadata or receipt text stay ordinary completions with no job; invalid child metadata and non-child-prefixed call IDs are rejected before activating a child or resolving a pending nested launch; failed follow-up clears tentative state so stale running replay cannot reopen a completed child while successful follow-up still needs running and ignores later replay; failed root, nested and unmatched launches remain inspectable failed tool outcomes with no job. Focused OpenCode ACP tests and changed-Go lint passed.",
    "resolution": "Corrected all four reviewer-confirmed isolation and lifecycle failures and added focused regressions in opencode_child_guard_test.go.",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review-acp-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review-go-lint-acp.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review-acp-tests.log": "55e96bed01ac961acc78918b0b99aeb8190d24bd3df80d07fa7f7e02b5a85202",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review-go-lint-acp.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "delivery",
    "attempt": 2,
    "verdict": "pass",
    "revision": "c1b9af904679c5ad1bff386ae25febad89f3f090 with uncommitted review corrections",
    "digest": "7140b23c3e16641fe1d8cbe42b3f08f8c2c0c33ce539b20f624e69d06b4ae6a7",
    "observed": "Focused orchestrator TestOpenCodeChildDelivery and TestLateSubagentDelivery, SQLite turn-completion predicate, and mock-agent nested fixture tests passed on the corrected inputs; changed-Go lint passed. The PostgreSQL predicate arm remains skipped without KANDEV_TEST_POSTGRES_DSN.",
    "resolution": "Re-ran delivery, repository and fixture coverage after the OpenCode child guard corrections.",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review-orchestrator-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review-sqlite-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review-mock-agent-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review-go-lint-acp.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review-orchestrator-tests.log": "d5c8232038804fc71f89432bd219d350d818bb6e65658348925766d94bba2fa0",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review-sqlite-tests.log": "d14fb9d4dedeac15e7776194a627bc9dc138ef7f5da1a20b1f1dc608099e9374",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review-mock-agent-tests.log": "183c38a2f186a92ed4e76559b3397c8b730fdb01584cb8da09ee29a3aeaeb4cb",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review-go-lint-acp.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "wire",
    "attempt": 3,
    "verdict": "pass",
    "revision": "af7dbad9eecd875bf246baadb3b80584dd176f4a with uncommitted review corrections",
    "digest": "8ea1a3b08cbedfc1fdd5dba02ad0cc366048e92fb6d82b1b62e426ad449d18fd",
    "observed": "Focused OpenCode ACP tests pass with new regressions for foreign chunk rejection (first and active child), matching chunk accumulation, duplicate resolved failed/success follow-up replay failure, and ordinary structured-input tools on root and nested paths. Both reviewer probes pass on this candidate.",
    "resolution": "Corrected the second review batch: validate child message chunk metadata before activation or accumulation, reject duplicate resolved launch IDs before target mutation, and require no explicit non-subagent tool identity before structured-input fallback recognition.",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-acp-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-go-lint-acp.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-adjacent-probe.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-probe-confirm.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-acp-tests.log": "4c452b993a42edcf93e0c1e9644cb9b5e6993b13bcdb5a90fd3569c08d82aeb3",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-go-lint-acp.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-adjacent-probe.log": "8f393810eee0b6dcf2d2542923fd997bb275c82c92dc735af4374f7598d78ad5",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-probe-confirm.log": "0fdd2feb4a5bb683347ff56541676d2f649c54a309b9dd9535c03dd7eac93661"
    }
  },
  {
    "id": "isolation",
    "attempt": 3,
    "verdict": "pass",
    "revision": "af7dbad9eecd875bf246baadb3b80584dd176f4a with uncommitted review corrections",
    "digest": "8ea1a3b08cbedfc1fdd5dba02ad0cc366048e92fb6d82b1b62e426ad449d18fd",
    "observed": "Duplicate resolved follow-up calls cannot rearm the target or create a new job; foreign child chunks are rejected before registration or text accumulation while matching chunks pass; explicit inspect identity with subagent-shaped rawInput stays ordinary on root and nested calls including metadata completions; prior unrelated-result, invalid-update, failed-follow-up and failed-launch guards remain green. Changed-Go lint reported 0 issues.",
    "resolution": "Addressed all three adjacent AC 006.4 findings with new focused regressions in opencode_child_guard_test.go and updated the durable system design.",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-acp-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-go-lint-acp.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-adjacent-probe.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-probe-confirm.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-acp-tests.log": "4c452b993a42edcf93e0c1e9644cb9b5e6993b13bcdb5a90fd3569c08d82aeb3",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-go-lint-acp.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-adjacent-probe.log": "8f393810eee0b6dcf2d2542923fd997bb275c82c92dc735af4374f7598d78ad5",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-probe-confirm.log": "0fdd2feb4a5bb683347ff56541676d2f649c54a309b9dd9535c03dd7eac93661"
    }
  },
  {
    "id": "delivery",
    "attempt": 3,
    "verdict": "pass",
    "revision": "af7dbad9eecd875bf246baadb3b80584dd176f4a with uncommitted review corrections",
    "digest": "8ea1a3b08cbedfc1fdd5dba02ad0cc366048e92fb6d82b1b62e426ad449d18fd",
    "observed": "Focused orchestrator TestOpenCodeChildDelivery and TestLateSubagentDelivery, SQLite turn-completion predicate and mock-agent nested fixture tests passed on the corrected inputs; changed-Go lint passed. PostgreSQL predicate arm remains skipped without KANDEV_TEST_POSTGRES_DSN.",
    "resolution": "Re-ran delivery, repository and fixture coverage after the second review corrections.",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-orchestrator-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-sqlite-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-mock-agent-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-acp-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-go-lint-acp.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-orchestrator-tests.log": "448f4ee15166573e9911956827f181807a6d2f3b8dd43017b984643e2e9cccd4",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-sqlite-tests.log": "fb0f1cea85e28af2e8309f490d0d30f1e0a3216d45de6909c57c80ad7e4bd1ba",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-mock-agent-tests.log": "183c38a2f186a92ed4e76559b3397c8b730fdb01584cb8da09ee29a3aeaeb4cb",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-acp-tests.log": "4c452b993a42edcf93e0c1e9644cb9b5e6993b13bcdb5a90fd3569c08d82aeb3",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-go-lint-acp.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "wire",
    "attempt": 4,
    "verdict": "pass",
    "revision": "3b349a1683ab75128fd8ab1ed271dada4c7aafb5 with uncommitted delivery CI correction",
    "digest": "d18b2196ec1b6765774f3ff629355ee51d18f7421747cde78b6df4f2d5a3d223",
    "observed": "Focused ACP wire and guard tests, both independent review probes, focused orchestrator regressions and changed-Go lint pass on the CI correction. Background-work observations are recorded again when child or background origin is unresolved while resolved origins still override the active successor turn.",
    "resolution": "Corrected the delivery CI regression that skipped background observations when origin could not be resolved; existing Claude background accounting tests now pass locally alongside OpenCode child delivery tests.",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-acp-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-go-lint-acp.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-adjacent-probe.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-probe-confirm.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/ci-fix-orchestrator-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/ci-fix-go-lint-orchestrator.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-acp-tests.log": "4c452b993a42edcf93e0c1e9644cb9b5e6993b13bcdb5a90fd3569c08d82aeb3",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-go-lint-acp.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-adjacent-probe.log": "8f393810eee0b6dcf2d2542923fd997bb275c82c92dc735af4374f7598d78ad5",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-probe-confirm.log": "0fdd2feb4a5bb683347ff56541676d2f649c54a309b9dd9535c03dd7eac93661",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/ci-fix-orchestrator-tests.log": "ec6a80aa7fb0d6e7516889eb014ee1af9157c8ea743f5d632695df4178217a0b",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/ci-fix-go-lint-orchestrator.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "isolation",
    "attempt": 4,
    "verdict": "pass",
    "revision": "3b349a1683ab75128fd8ab1ed271dada4c7aafb5 with uncommitted delivery CI correction",
    "digest": "d18b2196ec1b6765774f3ff629355ee51d18f7421747cde78b6df4f2d5a3d223",
    "observed": "All original and adjacent guard regressions remain green; the corrected orchestrator observation gate no longer drops unresolved-origin background launches or terminal updates, and resolved origin preservation still passes late-subagent and child delivery controls. Changed-Go lint reported 0 issues.",
    "resolution": "Restored unconditional background-work observation recording through the resolved-origin helper after CI exposed dropped Claude background observations.",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-acp-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-go-lint-acp.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-adjacent-probe.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-probe-confirm.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/ci-fix-orchestrator-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/ci-fix-go-lint-orchestrator.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-acp-tests.log": "4c452b993a42edcf93e0c1e9644cb9b5e6993b13bcdb5a90fd3569c08d82aeb3",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-go-lint-acp.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-adjacent-probe.log": "8f393810eee0b6dcf2d2542923fd997bb275c82c92dc735af4374f7598d78ad5",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-probe-confirm.log": "0fdd2feb4a5bb683347ff56541676d2f649c54a309b9dd9535c03dd7eac93661",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/ci-fix-orchestrator-tests.log": "ec6a80aa7fb0d6e7516889eb014ee1af9157c8ea743f5d632695df4178217a0b",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/ci-fix-go-lint-orchestrator.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "delivery",
    "attempt": 4,
    "verdict": "pass",
    "revision": "3b349a1683ab75128fd8ab1ed271dada4c7aafb5 with uncommitted delivery CI correction",
    "digest": "d18b2196ec1b6765774f3ff629355ee51d18f7421747cde78b6df4f2d5a3d223",
    "observed": "Existing failing orchestrator tests TestUnverifiedDetachedLaunchIsInspectionOnly, TestClaudePresentationUpdatesRecordNoBackgroundObservation and TestClaudeSubagentDurableProjectionSingleRowAndSettlement now pass with TestOpenCodeChildDelivery and TestLateSubagentDelivery; orchestrator, SQLite and mock-agent focused checks pass. Changed-Go lint reported 0 issues.",
    "resolution": "Restored background observation recording when origin is unresolved to preserve pre-existing Claude background behavior while retaining resolved-origin routing.",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-background-subagents/ci-fix-orchestrator-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/ci-fix-go-lint-orchestrator.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-orchestrator-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-sqlite-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-mock-agent-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-acp-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-go-lint-acp.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-background-subagents/ci-fix-orchestrator-tests.log": "ec6a80aa7fb0d6e7516889eb014ee1af9157c8ea743f5d632695df4178217a0b",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/ci-fix-go-lint-orchestrator.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-orchestrator-tests.log": "448f4ee15166573e9911956827f181807a6d2f3b8dd43017b984643e2e9cccd4",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-sqlite-tests.log": "fb0f1cea85e28af2e8309f490d0d30f1e0a3216d45de6909c57c80ad7e4bd1ba",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-mock-agent-tests.log": "183c38a2f186a92ed4e76559b3397c8b730fdb01584cb8da09ee29a3aeaeb4cb",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-acp-tests.log": "4c452b993a42edcf93e0c1e9644cb9b5e6993b13bcdb5a90fd3569c08d82aeb3",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-go-lint-acp.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "wire",
    "attempt": 5,
    "verdict": "pass",
    "revision": "7f9c25439def17ea60999e20e7a1483425a7f243 with uncommitted renewal origin correction",
    "digest": "d17135ca0acdc3fe874554c4b2b2d7601d6898d2981b2d1c1b6ff05ff199e56c",
    "observed": "Focused ACP tests and both prior independent review probes remain green; the corrected orchestrator origin path passes focused child-delivery, ambiguous-origin and Claude controls. Changed-Go lint reported 0 issues.",
    "resolution": "Corrected the renewal finding so child observations with unresolved or conflicting durable origin record and settle with an unset origin instead of borrowing the active turn.",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-acp-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-go-lint-acp.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-adjacent-probe.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-probe-confirm.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/renew-fix-orchestrator-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/renew-fix-go-lint-orchestrator.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/renew-fix-missing-probe.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/renew-fix-probe.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-acp-tests.log": "4c452b993a42edcf93e0c1e9644cb9b5e6993b13bcdb5a90fd3569c08d82aeb3",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-go-lint-acp.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-adjacent-probe.log": "8f393810eee0b6dcf2d2542923fd997bb275c82c92dc735af4374f7598d78ad5",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-probe-confirm.log": "0fdd2feb4a5bb683347ff56541676d2f649c54a309b9dd9535c03dd7eac93661",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/renew-fix-orchestrator-tests.log": "d20eed61841f8d9693839dac5983485dcdef7986293eaf9c1dae6a5f6cc01da8",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/renew-fix-go-lint-orchestrator.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/renew-fix-missing-probe.log": "42673684a05f1d474e7b35b7693cbd69c432ce5b0a2eefe5b7c73bbc0bf52137",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/renew-fix-probe.log": "7a7a9ecebef31af8c4dab15270c4d7f18211887e492f0fd33ecedcf11ce00a93"
    }
  },
  {
    "id": "isolation",
    "attempt": 5,
    "verdict": "pass",
    "revision": "7f9c25439def17ea60999e20e7a1483425a7f243 with uncommitted renewal origin correction",
    "digest": "d17135ca0acdc3fe874554c4b2b2d7601d6898d2981b2d1c1b6ff05ff199e56c",
    "observed": "Both reviewer renewal probes pass: missing-parent first observation and conflicting durable-parent call record their states with empty OriginTurnID while an existing row retains turn-a; missing-parent update also stays unset. Validated durable origins, normal foreground behavior and Claude background controls remain green.",
    "resolution": "Added TestOpenCodeChildAmbiguousOriginStaysUnset for call and update paths, updated the durable design for ambiguous child origin, and suppressed active-turn fallback only for toolOwnershipChild.",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-acp-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-go-lint-acp.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-adjacent-probe.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-probe-confirm.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/renew-fix-orchestrator-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/renew-fix-go-lint-orchestrator.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/renew-fix-missing-probe.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/renew-fix-probe.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-acp-tests.log": "4c452b993a42edcf93e0c1e9644cb9b5e6993b13bcdb5a90fd3569c08d82aeb3",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-go-lint-acp.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-adjacent-probe.log": "8f393810eee0b6dcf2d2542923fd997bb275c82c92dc735af4374f7598d78ad5",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-probe-confirm.log": "0fdd2feb4a5bb683347ff56541676d2f649c54a309b9dd9535c03dd7eac93661",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/renew-fix-orchestrator-tests.log": "d20eed61841f8d9693839dac5983485dcdef7986293eaf9c1dae6a5f6cc01da8",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/renew-fix-go-lint-orchestrator.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/renew-fix-missing-probe.log": "42673684a05f1d474e7b35b7693cbd69c432ce5b0a2eefe5b7c73bbc0bf52137",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/renew-fix-probe.log": "7a7a9ecebef31af8c4dab15270c4d7f18211887e492f0fd33ecedcf11ce00a93"
    }
  },
  {
    "id": "delivery",
    "attempt": 5,
    "verdict": "pass",
    "revision": "7f9c25439def17ea60999e20e7a1483425a7f243 with uncommitted renewal origin correction",
    "digest": "d17135ca0acdc3fe874554c4b2b2d7601d6898d2981b2d1c1b6ff05ff199e56c",
    "observed": "TestOpenCodeChildAmbiguousOriginStaysUnset, TestOpenCodeChildDelivery, TestLateSubagentDelivery and the three previously failing Claude background accounting tests pass; missing-parent and conflicting-origin reviewer probes pass; changed-Go lint passed.",
    "resolution": "Restored observation/settlement recording while leaving ambiguous child origins unset and preserving validated durable, existing-row and foreground origins.",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-background-subagents/renew-fix-orchestrator-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/renew-fix-go-lint-orchestrator.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/renew-fix-missing-probe.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/renew-fix-probe.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-acp-tests.log",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-go-lint-acp.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-background-subagents/renew-fix-orchestrator-tests.log": "d20eed61841f8d9693839dac5983485dcdef7986293eaf9c1dae6a5f6cc01da8",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/renew-fix-go-lint-orchestrator.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/renew-fix-missing-probe.log": "42673684a05f1d474e7b35b7693cbd69c432ce5b0a2eefe5b7c73bbc0bf52137",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/renew-fix-probe.log": "7a7a9ecebef31af8c4dab15270c4d7f18211887e492f0fd33ecedcf11ce00a93",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-acp-tests.log": "4c452b993a42edcf93e0c1e9644cb9b5e6993b13bcdb5a90fd3569c08d82aeb3",
      "/root/.cache/kdev-control/runs/opencode-background-subagents/review2-go-lint-acp.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  }
]
```
