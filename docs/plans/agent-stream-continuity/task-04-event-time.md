---
id: "04-event-time"
specification_version: 1
title: "Keep the original event time"
status: done
wave: 4
depends_on: ["03-stream-check"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-AGENT-STREAM-CONTINUITY-002
acceptance_criteria:
  - AC-PLATFORM-AGENT-STREAM-CONTINUITY-002.1
  - AC-PLATFORM-AGENT-STREAM-CONTINUITY-002.4
system_design:
  - ../../specs/platform/system-design/agent-stream-continuity.md
---

# Task 04: Keep the original event time

## Summary

Carry the age of each durable event to the backend. Use the resulting time for message, tool and turn records.

## In scope

- Stamp `delivery_age_ms` during journal replay.
- Compute ordered event times in the stream processor.
- Use them in the writers listed in the design.

## Out of scope

- Schema changes, `updated_at`, and existing rows.

## Acceptance

- Delayed rows and turns have the time of production, in sequence order, with a skewed agentctl clock.
- The durable payload and its hash do not change.
- Events without an age or under two seconds old use the receipt time.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/types/streams/agent.go",
    "apps/backend/internal/agentctl/server/api/durable_delivery.go",
    "apps/backend/internal/agentctl/server/api/durable_delivery_stream_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/stream_event_processor.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_delivery_stream.go",
    "apps/backend/internal/agent/runtime/lifecycle/received_delivery_projection.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/event_types.go",
    "apps/backend/internal/agent/runtime/lifecycle/events.go",
    "apps/backend/internal/agent/runtime/lifecycle/stream_event_time_test.go",
    "apps/backend/internal/task/models/agent_delivery.go",
    "apps/backend/internal/task/models/self_started_turn.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_projection.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_shell_start.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_event_time_test.go",
    "apps/backend/internal/task/repository/sqlite/conversation_receipts.go",
    "apps/backend/internal/task/repository/sqlite/reply_outcome.go",
    "apps/backend/internal/task/repository/sqlite/session.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait.go",
    "apps/backend/internal/task/service/service_messages.go",
    "apps/backend/internal/task/service/service_turns.go",
    "apps/backend/internal/task/service/service_turns_event_time_test.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming_event_time_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_ready_event.go",
    "apps/backend/internal/agent/runtime/lifecycle/testing_support.go",
    "apps/backend/internal/orchestrator/dynamic_launch.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/event_handlers_context_permission.go",
    "apps/backend/internal/orchestrator/event_handlers_transient.go",
    "apps/backend/internal/orchestrator/event_handlers_turn_failure.go",
    "apps/backend/internal/orchestrator/image_messages.go",
    "apps/backend/internal/orchestrator/low_disk_resume_settlement.go",
    "apps/backend/internal/orchestrator/watcher/watcher.go"
  ],
  "scenarios": [
    {
      "id": "age-to-time",
      "ac": [
        "AC-PLATFORM-AGENT-STREAM-CONTINUITY-002.1",
        "AC-PLATFORM-AGENT-STREAM-CONTINUITY-002.4"
      ],
      "setup": "Journal events three hours old, one second old and without an age, with the agentctl clock ten minutes ahead.",
      "action": "Replay them through the server and the stream processor.",
      "expected": "Times equal receipt minus age for old events and receipt for the others. They strictly increase. The payload hash equals the hash without an age.",
      "check": "TestReplayStampsDeliveryAge and TestStreamEventTime.",
      "owner": "04-event-time",
      "surfaces": []
    },
    {
      "id": "rows-use-event-time",
      "ac": [
        "AC-PLATFORM-AGENT-STREAM-CONTINUITY-002.1"
      ],
      "setup": "Create an idle session on SQLite.",
      "action": "Project delayed text, reasoning, a shell call, another tool call and a terminal.",
      "expected": "The rows and the turn start and end use the event times. The end is not before the start, and updated_at is current.",
      "check": "TestCanonicalProjectionUsesEventTime, TestTurnUsesDeliveryEventTime and TestToolCallMessageUsesEventTime.",
      "owner": "04-event-time",
      "surfaces": []
    }
  ]
}
```

## Verification

Write the listed tests first and confirm that they fail for the stated reason.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/api -run 'Replay|DurableDelivery' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle -run 'StreamEventTime|DurableAgentEvent|StreamEventProcessor' -count=1)
(cd apps/backend && go test -trimpath ./internal/task/repository/sqlite -run 'CanonicalProjection|AgentDelivery' -count=1)
(cd apps/backend && go test -trimpath -c -p 3 -o /tmp/task-service.test ./internal/task/service && cd internal/task/service && /tmp/task-service.test -test.run 'Turn.*EventTime|CompleteTurn' -test.count=1)
(cd apps/backend && go test -trimpath ./internal/orchestrator -run 'EventTime|ToolCallMessage' -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
git diff --check
```

## Files likely touched

The files listed as scenario inputs.

## Dependencies

03-stream-check

## Risks

- A changed payload hash would make replay fail as a conflict. Test it first.
- Find readers that treat `created_at` as arrival time, such as message pages after a cursor and unread state. Keep them correct.
- The `task/service` test binary needs about 7 GB to compile. Run nothing beside it.

## Parallelism

`sequential`

## Inputs

- [Event time](../../specs/platform/system-design/agent-stream-continuity.md#event-time)
- `apps/backend/internal/agentctl/server/api/durable_delivery.go`: `writeAgentStreamReplayEvent`.
- `apps/backend/internal/agent/runtime/lifecycle/durable_delivery_stream.go`: `durableAgentEvent`, `processRecoveredDeliveryEvent`.
- `apps/backend/internal/task/repository/sqlite/agent_delivery_projection.go`: `insertCanonicalAgentMessageTx`, `canonicalDeliveryTurnWithCreationTx`.
- `apps/backend/internal/task/service/service_turns.go`: `createTurn`, `completeTurnMutation`.
- `apps/backend/internal/orchestrator/event_handlers_streaming.go`: `getActiveTurnIDForStreamEvent`, `persistToolCallEventMessage`.

## Results

```json
[
  {
    "id": "age-to-time",
    "attempt": 1,
    "revision": "9d1780ff19+dirty",
    "digest": "fb38f6e54ade8db37dcb9e580708c7d5fbf00e3ba115133c73b219e0bd70a656",
    "observed": "Before implementation, TestReplayStampsDeliveryAge and TestStreamEventTime failed to build because the delivery age field, computed event time, and processor ordering were missing.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/event-time-red.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/event-time-red.log": "796ef1e32f207fa7020c283a7f116a56e99046c1c18d85472a61b702064db5c2"
    },
    "verdict": "fail"
  },
  {
    "id": "age-to-time",
    "attempt": 2,
    "revision": "9d1780ff19+dirty",
    "digest": "fb38f6e54ade8db37dcb9e580708c7d5fbf00e3ba115133c73b219e0bd70a656",
    "resolution": "Agentctl journal replay stamps delivery_age_ms from commit time; the backend processor derives receipt minus age with a two-second threshold, clamps negative or future skew to receipt, and raises each connection time to at least one microsecond after the previous event. HTTP recovery replay uses journal CreatedAt capped to now, and durableAgentEvent clears the transport age before encoding so payload hashes match across replay ages.",
    "observed": "Final verification passed: TestReplayStampsDeliveryAge passed with the agentctl race command; TestStreamEventTime, durable event age clearing and recovered-time checks passed with the lifecycle race command; sqlguard and git diff --check were clean; changed-file Go lint reported 0 issues.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/age-to-time-pass-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/sqlguard-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/go-lint-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/diff-check-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/age-to-time-pass-final.log": "81b2ae20ee7a99d5f66966db64d450c67abf0da3e2544eb3ebf45e12c6cdd3d5",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/sqlguard-final.log": "d4e38b5d12da16a744d1c2d1d8d7f87c4be7acef8ddd9b30c7fe6f9f1492bf86",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/diff-check-final.log": "8c83a0dcfebc4bf532bca09474cc581378ddfd5f8589b4f2abf8dcc91ec9e6e7"
    },
    "verdict": "pass"
  },
  {
    "id": "rows-use-event-time",
    "attempt": 1,
    "revision": "9d1780ff19+dirty",
    "digest": "fb38f6e54ade8db37dcb9e580708c7d5fbf00e3ba115133c73b219e0bd70a656",
    "observed": "Before implementation, TestCanonicalProjectionUsesEventTime, TestTurnUsesDeliveryEventTime and TestToolCallMessageUsesEventTime failed to build because event times and the context helper were missing from the projection, completion, turn and message paths.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/event-time-red.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/event-time-red.log": "796ef1e32f207fa7020c283a7f116a56e99046c1c18d85472a61b702064db5c2"
    },
    "verdict": "fail"
  },
  {
    "id": "rows-use-event-time",
    "attempt": 2,
    "revision": "9d1780ff19+dirty",
    "digest": "fb38f6e54ade8db37dcb9e580708c7d5fbf00e3ba115133c73b219e0bd70a656",
    "resolution": "Canonical projection writes event time into created_at and started_at while updated_at stays current for text, reasoning, rich output, shell and turn rows. Orchestrator stream handling carries event time through context into tool message creation, turn start through TurnDeliveryOrigin, and turn completion; completion clamps to at least the turn start and never past now. The PostgreSQL test branch compiles and runs when KANDEV_TEST_POSTGRES_DSN is set.",
    "observed": "Final verification passed: TestCanonicalProjectionUsesEventTime passed on SQLite (PostgreSQL branch skipped without KANDEV_TEST_POSTGRES_DSN); TestTurnUsesDeliveryEventTime passed through the compiled task-service test binary; TestToolCallMessageUsesEventTime passed in the orchestrator package; sqlguard and git diff --check were clean; changed-file Go lint reported 0 issues.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/rows-use-event-time-pass-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/sqlguard-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/go-lint-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/diff-check-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/rows-use-event-time-pass-final.log": "baf8f1ed6d13251230e66e8ac17d3a318d893d16afc68bf4f572c733e3b47926",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/sqlguard-final.log": "d4e38b5d12da16a744d1c2d1d8d7f87c4be7acef8ddd9b30c7fe6f9f1492bf86",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/diff-check-final.log": "8c83a0dcfebc4bf532bca09474cc581378ddfd5f8589b4f2abf8dcc91ec9e6e7"
    },
    "verdict": "pass"
  },
  {
    "id": "age-to-time",
    "attempt": 3,
    "revision": "9d1780ff19+dirty",
    "digest": "93cf222565db025dd80ff8d73085c3c755a172ba7b47f37e3c596f8b24f79197",
    "resolution": "Corrected the Task 04 review findings: watcher JSON carries event_time, terminal event time covers every completion path, event-time spacing keeps creation order and microsecond gaps, rows/turns use event times only for event-produced records, the user-message zero rule is preserved, and Part A regression tests were added. Re-ran all Task 04 verification on the final code.",
    "observed": "Final verification passed: agentctl race tests covered delivery-age replay (TestReplayStampsDeliveryAge); lifecycle race tests covered TestStreamEventTime microsecond spacing and DurableAgentEvent/recovered-time behavior. Part A regression tests failed before the corrections (part-a-red.log) and pass now; sqlguard, changed-file Go lint and git diff --check were clean.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/age-to-time-pass-task05-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/part-a-red.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/sqlguard-task05-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/go-lint-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/diff-check-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/age-to-time-pass-task05-final.log": "50901c29c7cf60c6bc24ae7c481f6e08ec35a72cf1c726d646509ac1a0df95dd",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/part-a-red.log": "aecfbf1645d98dac687a3a5c222550d1a1003338dabac8c0744d5dc767e740ab",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/sqlguard-task05-final.log": "d4e38b5d12da16a744d1c2d1d8d7f87c4be7acef8ddd9b30c7fe6f9f1492bf86",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/diff-check-final.log": "7676199b5c1053b6eb1616a03e84e739a3cecc5c963d0aa16286f97407279566",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/go-lint-final.log": "da77b02ddc57d11bbc0a1d8c9945c487dcf9b9a534469b81fb88da1927b37e46"
    },
    "verdict": "pass"
  },
  {
    "id": "rows-use-event-time",
    "attempt": 3,
    "revision": "9d1780ff19+dirty",
    "digest": "93cf222565db025dd80ff8d73085c3c755a172ba7b47f37e3c596f8b24f79197",
    "resolution": "Corrected the Task 04 review findings across projection, turn creation/completion, tool rows, watcher event time and the user-message zero rule, and added Part A regression tests. Re-ran all Task 04 verification on the final code.",
    "observed": "Final verification passed: TestCanonicalProjectionUsesEventTime passed on SQLite (PostgreSQL branch skipped without KANDEV_TEST_POSTGRES_DSN); TestTurnUsesDeliveryEventTime passed through the compiled task-service binary; TestToolCallMessageUsesEventTime, TestReplayPreservesEventTimesThroughBus, TestSuccessorTurnAfterOldTerminalStartsNow, TestAgentMessagesFromOneEventKeepCreationOrder and watcher package tests passed. Part A regressions failed before the corrections (part-a-red.log); sqlguard, changed-file Go lint and git diff --check were clean.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/rows-use-event-time-pass-task05-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/task-service-pass-task05-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/watcher-task05-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/part-a-red.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/sqlguard-task05-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/go-lint-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/diff-check-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/part-a-red.log": "aecfbf1645d98dac687a3a5c222550d1a1003338dabac8c0744d5dc767e740ab",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/rows-use-event-time-pass-task05-final.log": "fc88484668ae61ea75f8a643223cb5568655c15b7f9dfc42d5eb2ac636872ec0",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/sqlguard-task05-final.log": "d4e38b5d12da16a744d1c2d1d8d7f87c4be7acef8ddd9b30c7fe6f9f1492bf86",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/task-service-pass-task05-final.log": "c26de83abdc9496cd1301470918ec39ecca1cf389ef0ae1c6504da1800d1c431",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/watcher-task05-final.log": "cc197a893c8935f904cca90b1e46e92c814d3a24e1209232d6e907d6b5331641",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/diff-check-final.log": "7676199b5c1053b6eb1616a03e84e739a3cecc5c963d0aa16286f97407279566",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/go-lint-final.log": "da77b02ddc57d11bbc0a1d8c9945c487dcf9b9a534469b81fb88da1927b37e46"
    },
    "verdict": "pass"
  },
  {
    "id": "age-to-time",
    "attempt": 4,
    "revision": "acf0e875e5+merge-of-155f14890c",
    "digest": "1e5d90b4edb66ce6abca04a55ffcb4e045215093b295299ea037e27b03ee972f",
    "resolution": "Repeated after merging main, which changed contributor files.",
    "observed": "The affected backend packages passed on the merged tree.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/go-packages.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/go-task-service.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/go-packages.log": "dbbf774e207c05b682d6d4f83697f7fa3a512280f9960c91c35f8eac819c96e5",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/go-task-service.log": "032586fb766c4c079cefc65009a220e1fb999ab6a241f8957a0423aad5711a93"
    },
    "verdict": "pass"
  },
  {
    "id": "rows-use-event-time",
    "attempt": 4,
    "revision": "acf0e875e5+merge-of-155f14890c",
    "digest": "1e5d90b4edb66ce6abca04a55ffcb4e045215093b295299ea037e27b03ee972f",
    "resolution": "Repeated after merging main, which changed contributor files.",
    "observed": "The affected backend packages passed on the merged tree.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/go-packages.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/go-task-service.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/go-packages.log": "dbbf774e207c05b682d6d4f83697f7fa3a512280f9960c91c35f8eac819c96e5",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/go-task-service.log": "032586fb766c4c079cefc65009a220e1fb999ab6a241f8957a0423aad5711a93"
    },
    "verdict": "pass"
  },
  {
    "id": "age-to-time",
    "attempt": 5,
    "revision": "b4cc3b5946+dirty",
    "digest": "7506da79b4fd19f4f96e2e6aec3f133e2849e34f05605568e48d99d112ee4109",
    "resolution": "Repeated after the PR review fixes changed contributor files.",
    "observed": "Affected backend packages passed, and task/service on its own. backendapp had two HTTP server tests fail in the full run on a goroutine leaked by another test; they passed alone three times.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log": "8aab5534252e9cfc27b6d7c2a9f38888aaf3b0bb22e559479400945bd7bdcb8e",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log": "e4d1a55f8e1ef5b2014beeb445e68fb696831a7b1644bcffb836a46f10bd4978"
    },
    "verdict": "pass"
  },
  {
    "id": "rows-use-event-time",
    "attempt": 5,
    "revision": "b4cc3b5946+dirty",
    "digest": "7506da79b4fd19f4f96e2e6aec3f133e2849e34f05605568e48d99d112ee4109",
    "resolution": "Repeated after the PR review fixes changed contributor files.",
    "observed": "Affected backend packages passed, and task/service on its own. backendapp had two HTTP server tests fail in the full run on a goroutine leaked by another test; they passed alone three times.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log": "8aab5534252e9cfc27b6d7c2a9f38888aaf3b0bb22e559479400945bd7bdcb8e",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log": "e4d1a55f8e1ef5b2014beeb445e68fb696831a7b1644bcffb836a46f10bd4978"
    },
    "verdict": "pass"
  }
]
```
