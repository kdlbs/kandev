---
id: "05-catch-up-and-journey"
specification_version: 1
title: "Catch up before a user message"
status: done
wave: 5
depends_on: ["01-late-replies", "02-recover-after-drop", "03-stream-check", "04-event-time"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-AGENT-STREAM-CONTINUITY-001
  - REQ-PLATFORM-AGENT-STREAM-CONTINUITY-002
acceptance_criteria:
  - AC-PLATFORM-AGENT-STREAM-CONTINUITY-001.1
  - AC-PLATFORM-AGENT-STREAM-CONTINUITY-002.2
  - AC-PLATFORM-AGENT-STREAM-CONTINUITY-002.3
system_design:
  - ../../specs/platform/system-design/agent-stream-continuity.md
---

# Task 05: Catch up before a user message

## Summary

Recover delayed output before a user message opens its turn. Prove the complete journey in the browser on desktop and phone.

## In scope

- Add the bounded catch-up and call it from `wsAddMessage`.
- Add a test-only hold to the existing E2E stream disconnect route.
- Add one mock scenario with two agent-started turns.
- Add the shared desktop and phone journey.
- Place each disconnect notice below its own turn, and use wording that does not suggest an interruption.
- Add the changelog entry when the PR number exists, if the highlight rules require it.

## Out of scope

- Queued and workflow prompts, and web component changes. The notice wording changes only the locale files, which the reload plan declares.

## Acceptance

- Two delayed wakes appear as two completed turns before the new user message, also after reload.
- A catch-up that cannot finish admits the message after at most five seconds and delivers it once.
- An attached session has no added wait.

## ASCII UI preview

UI-01: Conversation after a stream gap. See the
[full preview](plan.md#ascii-ui-preview). It covers AC 002.1 and 002.2. Desktop and
phone use the same order.

```text
Agent turn   18:53  Fixed a flaky test, opened a PR
Agent turn   19:54  Main CI is green
You          21:00  continue polling the CI
Agent        21:00  Main advanced, CI is running
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/replayed_wakes_test.go",
    "apps/backend/internal/task/handlers/message_handlers.go",
    "apps/backend/internal/task/handlers/message_catch_up_test.go",
    "apps/backend/internal/orchestrator/session_stream_catch_up.go",
    "apps/backend/internal/orchestrator/session_stream_catch_up_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/stream_catch_up.go",
    "apps/backend/internal/agent/runtime/lifecycle/stream_catch_up_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams_reattach.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/stream_event_processor.go",
    "apps/backend/internal/agent/runtime/lifecycle/received_delivery_projection.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_lifecycle.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_stream_check.go",
    "apps/backend/internal/agent/runtime/lifecycle/e2e_stream_hold.go",
    "apps/backend/internal/agent/runtime/agentctl/agent.go",
    "apps/backend/internal/agent/runtime/agentctl/client_stream.go",
    "apps/backend/internal/agent/runtime/agentctl/agent_late_reply_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_stream_legacy_test.go",
    "apps/backend/internal/agentctl/server/api/durable_delivery.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_projection.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_shell_start.go",
    "apps/backend/internal/task/repository/sqlite/conversation_receipts.go",
    "apps/backend/internal/task/repository/sqlite/reply_outcome.go",
    "apps/backend/internal/task/repository/sqlite/session.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait.go",
    "apps/backend/internal/task/service/service_messages.go",
    "apps/backend/internal/task/service/service_turns.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/backendapp/e2e_reset.go",
    "apps/backend/cmd/mock-agent/scenarios.go",
    "apps/backend/cmd/mock-agent/stream_gap.go",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/e2e/tests/session/stream-gap-helpers.ts",
    "apps/web/e2e/tests/session/stream-gap.spec.ts",
    "apps/web/e2e/tests/session/mobile-stream-gap.spec.ts",
    "apps/backend/internal/agent/runtime/lifecycle/types.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams_reattach_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams_reattach_scope_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams_recovery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_stream_check_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_dispatched_stall.go",
    "apps/backend/internal/agentctl/types/streams/agent.go",
    "apps/backend/internal/agentctl/server/api/durable_delivery_stream_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_delivery_stream.go",
    "apps/backend/internal/agent/runtime/lifecycle/event_types.go",
    "apps/backend/internal/agent/runtime/lifecycle/events.go",
    "apps/backend/internal/agent/runtime/lifecycle/stream_event_time_test.go",
    "apps/backend/internal/task/models/agent_delivery.go",
    "apps/backend/internal/task/models/self_started_turn.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_event_time_test.go",
    "apps/backend/internal/task/service/service_turns_event_time_test.go",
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
    "apps/backend/internal/orchestrator/watcher/watcher.go",
    "apps/backend/internal/agent/runtime/lifecycle/update_stream_stage.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/cmd/mock-agent/handler.go",
    "apps/backend/internal/orchestrator/turn_status_record.go",
    "apps/backend/internal/orchestrator/turn_status_record_test.go",
    "apps/web/components/task/chat/messages/status-message.test.tsx",
    "apps/web/e2e/tests/chat/detached-episode.spec.ts",
    "apps/web/e2e/tests/chat/mobile-detached-episode.spec.ts",
    "docs/specs/platform/system-design/detached-mcp-call-wait.md"
  ],
  "scenarios": [
    {
      "id": "catch-up-bounds",
      "ac": [
        "AC-PLATFORM-AGENT-STREAM-CONTINUITY-002.3"
      ],
      "setup": "Use attached, detached, blocked and unreachable executions with a fake clock.",
      "action": "Send a message, cancel one of two waiting requests, and retry with the same message ID.",
      "expected": "Attached sessions do not wait. Detached sessions catch up first. Others admit the message after at most five seconds. Cancellation does not stop the other waiter. One prompt is delivered.",
      "check": "TestStreamCatchUp and TestAddMessageCatchesUpBeforeTurn.",
      "owner": "05-catch-up-and-journey",
      "surfaces": []
    },
    {
      "id": "stream-gap-journey",
      "ac": [
        "AC-PLATFORM-AGENT-STREAM-CONTINUITY-001.1",
        "AC-PLATFORM-AGENT-STREAM-CONTINUITY-002.2",
        "AC-PLATFORM-AGENT-STREAM-CONTINUITY-002.3"
      ],
      "cadence": "integrated",
      "setup": "Start the two-wake mock scenario and hold the stream disconnected for more than two seconds.",
      "action": "In one case release the hold and send nothing. In the other send a message during the hold, then release it. Reload the page in both.",
      "expected": "Without a message, both wakes appear by themselves. With a message, both appear as separate turns above it with earlier times, and the reply is below. The order is equal after reload.",
      "check": "Managed Playwright: stream-gap.spec.ts on chromium and mobile-stream-gap.spec.ts on mobile-chrome.",
      "surfaces": [
        "desktop/recovered",
        "desktop/message-during-gap",
        "phone/recovered",
        "phone/message-during-gap"
      ],
      "owner": "05-catch-up-and-journey"
    }
  ]
}
```

## Verification

Write the listed tests first and confirm that they fail for the stated reason.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle -run 'StreamCatchUp|StreamCheck|StreamRecover|Reattach' -count=1)
(cd apps/backend && go test -trimpath ./internal/orchestrator -run 'StreamCatchUp|TurnStatusRecord' -count=1)
(cd apps/backend && go test -trimpath ./internal/task/handlers -run 'CatchesUp|AddMessage' -count=1)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --project chromium tests/session/stream-gap.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --no-build --project mobile-chrome tests/session/mobile-stream-gap.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

The new files in the scenario inputs, `message_handlers.go`, `e2e_reset.go`, the mock agent and the
E2E helpers. The other inputs are contributors from earlier tasks.

## Dependencies

01-late-replies, 02-recover-after-drop, 03-stream-check, 04-event-time

## Risks

- The wait must run before session state is read, because replay can change that state.
- The hold must exist only on the E2E routes.

## Parallelism

`sequential`

## Inputs

- [Catch-up before a user message](../../specs/platform/system-design/agent-stream-continuity.md#catch-up-before-a-user-message)
- `apps/backend/internal/task/handlers/message_handlers.go`: `wsAddMessage`, after `AuthorizeTaskSessionPromptAccess`.
- `apps/backend/internal/agent/runtime/lifecycle/update_stream_stage.go`: `streamProjectionTracker`.
- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go`: `RecoverAgentPromptStream`.
- `apps/backend/internal/backendapp/e2e_reset.go`: `handleE2EDisconnectSessionAgentStream`.
- `apps/backend/cmd/mock-agent/async_followup.go`: `emitAsyncFollowup`, the agent-started turn pattern.
- `apps/web/e2e/tests/session/durable-reattachment.spec.ts`: existing disconnect journey.

## Results

```json
[
  {
    "id": "catch-up-bounds",
    "attempt": 1,
    "revision": "9d1780ff19+dirty",
    "digest": "ccffffd399a5f094ffe61c2812a101d5123b76483ed6d395d324981a4dc66cab",
    "observed": "With the catch-up delegation and hook disabled to capture the red state after the tests were written, TestStreamCatchUpReadsHighWaterOnceAndWaitsForCallbacks, TestStreamCatchUpTimeoutIsBounded, TestStreamCatchUpCancelOneWaiterKeepsWorkerAndOtherWaiter and TestStreamCatchUpStopsWhenRecoveryBecomesBlocked failed in lifecycle; TestStreamCatchUpCallsBoundedAgentRecovery failed because no catch-up call reached the agent manager; TestAddMessageCatchesUpBeforeTurnReadsStateAndTurnHooks failed because catch-up did not run after authorization.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/catch-up-red.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/catch-up-red.log": "15bd58a0ab537346380018b38e616858ffdfa48597917c3ee4aeec716496af71"
    },
    "verdict": "fail"
  },
  {
    "id": "catch-up-bounds",
    "attempt": 2,
    "revision": "9d1780ff19+dirty",
    "digest": "ccffffd399a5f094ffe61c2812a101d5123b76483ed6d395d324981a4dc66cab",
    "resolution": "Added bounded catch-up in lifecycle, forwarded it through orchestrator/session service and lifecycle adapter, and called it in wsAddMessage immediately after authorization and before canonicalization, session-state reads and turn-start hooks. Attached, legacy, passthrough, blocked and uninitialized sessions return promptly; detached sessions join or start the existing single-worker recovery with starter message, read the journal high-water once, and wait up to five seconds for processed lifecycle and orchestrator callbacks; cancelling one waiter leaves the worker and other waiters; failures and timeouts never reject the message.",
    "observed": "Final verification passed: the lifecycle race command covered fast paths, high-water read once, callback completion, timeout bound, cancel-one-waiter without stopping the worker, blocked-during-wait, and E2E hold env/dial gating; orchestrator StreamCatchUp and handler catch-up-ordering tests passed; the whole lifecycle package passed; catch-up-red.log recorded the failures before the hook was enabled; changed-file Go lint, sqlguard and git diff --check were clean.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/task05-lifecycle-race-pass-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/orchestrator-catch-up-pass-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/handlers-catch-up-pass-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/whole-lifecycle-pass-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/catch-up-red.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/go-lint-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/diff-check-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/catch-up-red.log": "15bd58a0ab537346380018b38e616858ffdfa48597917c3ee4aeec716496af71",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/diff-check-final.log": "7676199b5c1053b6eb1616a03e84e739a3cecc5c963d0aa16286f97407279566",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/go-lint-final.log": "da77b02ddc57d11bbc0a1d8c9945c487dcf9b9a534469b81fb88da1927b37e46",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/handlers-catch-up-pass-final.log": "50698b90f50092d0cc35afa5244763b8232de071d7df2565755d73fd4842e844",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/orchestrator-catch-up-pass-final.log": "22fdbe4d6854363b8bcbbe29944c92daae8048f61118cbb796477b1bf6b28107",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/task05-lifecycle-race-pass-final.log": "95625694fc69fcfd51905142491083e094d63421761b0848ac0c5b19f465b285",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/whole-lifecycle-pass-final.log": "025168ea11cff1dee7b340e8e9c6cb3a051a3b533c4bbd77dc99c97f79f3c049"
    },
    "verdict": "pass"
  },
  {
    "id": "stream-gap-journey",
    "attempt": 1,
    "revision": "9d1780ff19+dirty",
    "digest": "ccffffd399a5f094ffe61c2812a101d5123b76483ed6d395d324981a4dc66cab",
    "observed": "Before implementation, the catch-up path required by this journey was absent: catch-up-red.log records the failing lifecycle high-water/callback, timeout, cancel-waiter and blocked cases, the missing orchestrator delegation call, and the handler ordering failure; no message-during-gap capture existed yet.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/catch-up-red.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/catch-up-red.log": "15bd58a0ab537346380018b38e616858ffdfa48597917c3ee4aeec716496af71"
    },
    "verdict": "fail"
  },
  {
    "id": "stream-gap-journey",
    "attempt": 2,
    "revision": "9d1780ff19+dirty",
    "digest": "ccffffd399a5f094ffe61c2812a101d5123b76483ed6d395d324981a4dc66cab",
    "resolution": "Added the test-only E2E stream hold on the existing disconnect/release routes gated by KANDEV_E2E_MOCK=true, a two-wake mock-agent scenario with a signal file, and shared desktop/phone Playwright helpers that hold the stream, trigger wakes, optionally send a message during the hold, verify API and DOM order, separate turns, times and reload equality, and capture both surfaces. No web component changes.",
    "observed": "Final verification passed: stream-gap.spec.ts on chromium and mobile-stream-gap.spec.ts on mobile-chrome each passed both cases (wakes without a message and a message during the hold) with reload equality, separate completed turns, distinct displayed times and API/DOM order; the four captures were reviewed and show the expected order without horizontal overflow. Existing visual behavior remains: detached terminal events render 'Work stopped while Kandev was disconnected.' status rows, and message timestamps/actions are hover-revealed on desktop and tap-revealed on phone, so static captures show only the last hovered/tapped row time. pnpm install, targeted oxlint, docs/spec validation, sqlguard and git diff --check were clean.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/e2e-desktop-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/e2e-mobile-final.log",
      "apps/web/.pr-assets/stream-gap-recovers-two-delayed-wakes-without-a-message--desktop-recovered.png",
      "apps/web/.pr-assets/stream-gap-keeps-two-delayed-wakes-above-a-message-sent-during-the-gap--desktop-message-during-gap.png",
      "apps/web/.pr-assets/mobile-stream-gap-recovers-two-delayed-wakes-without-a-message--phone-recovered.png",
      "apps/web/.pr-assets/mobile-stream-gap-keeps-two-delayed-wakes-above-a-message-sent-during-the-gap--phone-message-during-gap.png",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/pnpm-install-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/oxlint-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/docs-validate-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/lint-spec-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/sqlguard-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/go-lint-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/diff-check-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/diff-check-final.log": "7676199b5c1053b6eb1616a03e84e739a3cecc5c963d0aa16286f97407279566",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/docs-validate-final.log": "844bd179bbc5cb133e6c09a7f76e76715a18a3bf0969c4ad3a17b7741d99636e",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/e2e-desktop-final.log": "bb51d88abfab96cbb25f23ee3d9f3bc51f216993c63be39724b8176afbf0cdc2",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/e2e-mobile-final.log": "aa6489266c3b5a285ec2267ef99ca8ede68e3d917c3b919f460cff7550255712",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/go-lint-final.log": "da77b02ddc57d11bbc0a1d8c9945c487dcf9b9a534469b81fb88da1927b37e46",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/lint-spec-final.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/oxlint-final.log": "1e5464368abb5de0079169f5e16c4f43bed262bfa4bc87383d69aae61d08d7e2",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/pnpm-install-final.log": "526c799ba17589d245f4817e05bfda349c8a7134e53b57180a8821d01497c6b9",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/sqlguard-final.log": "d4e38b5d12da16a744d1c2d1d8d7f87c4be7acef8ddd9b30c7fe6f9f1492bf86",
      "apps/web/.pr-assets/mobile-stream-gap-keeps-two-delayed-wakes-above-a-message-sent-during-the-gap--phone-message-during-gap.png": "6639d4966de79c1868416e353dff4673bb37bfefacf09d356780208b9bab8dee",
      "apps/web/.pr-assets/mobile-stream-gap-recovers-two-delayed-wakes-without-a-message--phone-recovered.png": "4f86483a927925045af93529a3c143d8c9665e8972aac560968c9dc872b8629e",
      "apps/web/.pr-assets/stream-gap-keeps-two-delayed-wakes-above-a-message-sent-during-the-gap--desktop-message-during-gap.png": "3ef6493abda5d4ef37633672a2b88aaab1a9a85803c21e5fbf4f3c6dd8065ae3",
      "apps/web/.pr-assets/stream-gap-recovers-two-delayed-wakes-without-a-message--desktop-recovered.png": "b2bc263ffdf81ee951eead15661453c36ceb98b316166b7597400b9c7c1b501d"
    },
    "verdict": "pass",
    "review": {
      "desktop/recovered": {
        "capture": "apps/web/.pr-assets/stream-gap-recovers-two-delayed-wakes-without-a-message--desktop-recovered.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "No web component or copy changes; the existing conversation renderer shows the two delayed wakes and detached status rows without new layout paths.",
        "visual": "Desktop capture shows both delayed wakes in order above the two existing disconnect status rows with no clipping or horizontal overflow; the hover-revealed action row shows the last row's timestamp, while earlier row timestamps remain hover-only as before."
      },
      "desktop/message-during-gap": {
        "capture": "apps/web/.pr-assets/stream-gap-keeps-two-delayed-wakes-above-a-message-sent-during-the-gap--desktop-message-during-gap.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "No web component or copy changes; the existing row order places the two delayed wakes above the message sent during the gap and the reply below.",
        "visual": "Desktop capture shows the two delayed wakes, the two existing disconnect status rows, the user message and the reply in order with no clipping or horizontal overflow; the hover-revealed final row shows its timestamp."
      },
      "phone/recovered": {
        "capture": "apps/web/.pr-assets/mobile-stream-gap-recovers-two-delayed-wakes-without-a-message--phone-recovered.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "No mobile component or copy changes; the existing phone conversation and composer render the delayed wakes in order.",
        "visual": "Phone capture shows both delayed wakes, the two existing disconnect status rows, the tap-revealed final row timestamp and the composer without horizontal overflow; earlier row timestamps remain tap-only as before."
      },
      "phone/message-during-gap": {
        "capture": "apps/web/.pr-assets/mobile-stream-gap-keeps-two-delayed-wakes-above-a-message-sent-during-the-gap--phone-message-during-gap.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "No mobile component or copy changes; the existing phone layout places both delayed wakes above the user message and the reply below.",
        "visual": "Phone capture shows both delayed wakes, the disconnect status rows, the user message and reply in order without horizontal overflow; the tap-revealed timestamp wraps below the existing truncated model label beside the final reply action row."
      }
    }
  },
  {
    "id": "catch-up-bounds",
    "attempt": 3,
    "revision": "9d1780ff19+dirty",
    "digest": "1c3bb7a8cb8632a6edd95b50b9ced49967aec3b8afc3921801ce78926b8c6987",
    "resolution": "The coordinator review found the two disconnect notices grouped after the last wake with wording that suggested an interruption. Each notice now takes the event time of its own turn, and the wording states that the turn ended. The placement test failed before the change.",
    "observed": "Lifecycle stream tests passed with the race detector. Orchestrator and message handler tests passed. Temporary probes showed that an empty gap and an unreachable agentctl do not hold the message.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/coordinator-lifecycle.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/coordinator-orchestrator.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/coordinator-handlers.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/coordinator-lifecycle.log": "7f5ea81fe12688e501f43f51a94e50fb0e16715a0820c51316b0344351f7e46e",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/coordinator-orchestrator.log": "a599aef23077b17984d94be4845d35a13fd42881d5078f405654978c8868508d",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/coordinator-handlers.log": "4bd1ef4aa6b82f500dbbd8deefdd0597f3928a1b7315cf681b3ab74f79e9ba2e"
    },
    "verdict": "pass"
  },
  {
    "id": "stream-gap-journey",
    "attempt": 3,
    "revision": "9d1780ff19+dirty",
    "digest": "1c3bb7a8cb8632a6edd95b50b9ced49967aec3b8afc3921801ce78926b8c6987",
    "resolution": "The coordinator review found the two disconnect notices grouped after the last wake with wording that suggested an interruption. Each notice now takes the event time of its own turn, and the wording states that the turn ended. The placement test failed before the change.",
    "observed": "Managed Playwright passed on desktop and phone. Each late turn is followed by its own notice, times stay distinct, and order is equal after reload.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/coordinator-e2e-desktop.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/coordinator-e2e-desktop-captures.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/coordinator-e2e-mobile.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/final-desktop-recovered.png",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/final-desktop-message-during-gap.png",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/final-phone-recovered.png",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/final-phone-message-during-gap.png"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/coordinator-e2e-desktop.log": "8c959af617cec8d36d63860267b179b8a80c06c103296c87e2da13712116274d",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/coordinator-e2e-desktop-captures.log": "143cf2df454a2698f68721db9d1bea9aab762e82ef72cde9e3c94aa721c2b82c",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/coordinator-e2e-mobile.log": "85b2be1d24da1bdc2a25c6f0d6c111240e6bed0684408871eea5964029eb2a42",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/final-desktop-recovered.png": "501870101ed9eac5f8fd09a13cfb46f634417c335a2856c2164b0ac99638b160",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/final-desktop-message-during-gap.png": "c7ce64c26cce8d34ed60a9462f7bcee6444a871f2b9454b927539f15161a0a97",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/final-phone-recovered.png": "89c1642cf03d68f0efdfd454e09a1d227bc1919058ac20cf3b45b0f1cfb40551",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/final-phone-message-during-gap.png": "3234161c20fc5c473ed1f8ab78cede027841b8a7ebce19603fb744ba094d485c"
    },
    "review": {
      "desktop/recovered": {
        "capture": "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/final-desktop-recovered.png",
        "simplicity": "No new component or layout. The existing notice row moves below its own turn.",
        "simplicity_verdict": "pass",
        "visual": "The two late turns and their notices alternate in time order, all above the new message when there is one. No clipping or horizontal overflow.",
        "visual_verdict": "pass"
      },
      "desktop/message-during-gap": {
        "capture": "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/final-desktop-message-during-gap.png",
        "simplicity": "No new component or layout. The existing notice row moves below its own turn.",
        "simplicity_verdict": "pass",
        "visual": "The two late turns and their notices alternate in time order, all above the new message when there is one. No clipping or horizontal overflow.",
        "visual_verdict": "pass"
      },
      "phone/recovered": {
        "capture": "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/final-phone-recovered.png",
        "simplicity": "No new component or layout. The existing notice row moves below its own turn.",
        "simplicity_verdict": "pass",
        "visual": "The two late turns and their notices alternate in time order, all above the new message when there is one. No clipping or horizontal overflow.",
        "visual_verdict": "pass"
      },
      "phone/message-during-gap": {
        "capture": "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/final-phone-message-during-gap.png",
        "simplicity": "No new component or layout. The existing notice row moves below its own turn.",
        "simplicity_verdict": "pass",
        "visual": "The two late turns and their notices alternate in time order, all above the new message when there is one. No clipping or horizontal overflow.",
        "visual_verdict": "pass"
      }
    },
    "verdict": "pass"
  },
  {
    "id": "catch-up-bounds",
    "attempt": 4,
    "revision": "acf0e875e5+merge-of-155f14890c",
    "digest": "6986cd31ad8f41365ab9926022ded302ad096b5cff8283449fb24e73238526bb",
    "resolution": "Repeated after merging main, which changed contributor files.",
    "observed": "The affected backend packages passed on the merged tree. The lifecycle catch-up, reattach and delivery tests also passed with the race detector.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/go-packages.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/go-task-service.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/lifecycle-race.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/go-packages.log": "dbbf774e207c05b682d6d4f83697f7fa3a512280f9960c91c35f8eac819c96e5",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/go-task-service.log": "032586fb766c4c079cefc65009a220e1fb999ab6a241f8957a0423aad5711a93",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/lifecycle-race.log": "944571e49b28e04c6e1a9d166979350b2c88dfb62c03610edd6f5e13aee7392b"
    },
    "verdict": "pass"
  },
  {
    "id": "stream-gap-journey",
    "attempt": 4,
    "revision": "acf0e875e5+merge-of-155f14890c",
    "digest": "6986cd31ad8f41365ab9926022ded302ad096b5cff8283449fb24e73238526bb",
    "resolution": "Repeated after merging main, which changed contributor files.",
    "observed": "Managed Playwright passed on desktop and phone on the merged tree. Each late turn is followed by its own notice.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/e2e-desktop.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/e2e-mobile.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/e2e-desktop-captures.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/e2e-mobile-captures.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-desktop/stream-gap-recovers-two-delayed-wakes-without-a-message--desktop-recovered.png",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-desktop/stream-gap-keeps-two-delayed-wakes-above-a-message-sent-during-the-gap--desktop-message-during-gap.png",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-phone/mobile-stream-gap-recovers-two-delayed-wakes-without-a-message--phone-recovered.png",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-phone/mobile-stream-gap-keeps-two-delayed-wakes-above-a-message-sent-during-the-gap--phone-message-during-gap.png"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/e2e-desktop.log": "34cb6179518544e57d5cd71a5502108cb37238176288baf59f450d7370bcd7f5",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/e2e-mobile.log": "c5e04476c01b4fda3c65368a2d336164b54961ac62cc6594e19ffe7fdc2b1f85",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/e2e-desktop-captures.log": "879e108d312129ad5c26c859e0c5230edf1ab1dae151698846cf95e2b3352d59",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/e2e-mobile-captures.log": "b9f00b7b6ebe9a4b4fe034b378a919972bce79815aa1dac6496b67f2153bab0c",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-desktop/stream-gap-recovers-two-delayed-wakes-without-a-message--desktop-recovered.png": "0becb8d2e24da69c2753aef8a6bd20a5e72a0551965fc11d2a608bde12b27877",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-desktop/stream-gap-keeps-two-delayed-wakes-above-a-message-sent-during-the-gap--desktop-message-during-gap.png": "563fcc8618d76e2441399ea2a4c351540303c78324fd070f759b0523cce20416",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-phone/mobile-stream-gap-recovers-two-delayed-wakes-without-a-message--phone-recovered.png": "7740930f3ad3a14b4223e36fc31445bc82d3a9f662cea6e1359d2314b3da3c29",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-phone/mobile-stream-gap-keeps-two-delayed-wakes-above-a-message-sent-during-the-gap--phone-message-during-gap.png": "4665e303b247879f9e3aba4b62d72193383ca4ef2e1252809ee974d85e12f720"
    },
    "review": {
      "desktop/recovered": {
        "capture": "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-desktop/stream-gap-recovers-two-delayed-wakes-without-a-message--desktop-recovered.png",
        "simplicity": "No new component or layout.",
        "simplicity_verdict": "pass",
        "visual": "Late turns and notices alternate in time order, above any new message. No clipping or horizontal overflow.",
        "visual_verdict": "pass"
      },
      "desktop/message-during-gap": {
        "capture": "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-desktop/stream-gap-keeps-two-delayed-wakes-above-a-message-sent-during-the-gap--desktop-message-during-gap.png",
        "simplicity": "No new component or layout.",
        "simplicity_verdict": "pass",
        "visual": "Late turns and notices alternate in time order, above any new message. No clipping or horizontal overflow.",
        "visual_verdict": "pass"
      },
      "phone/recovered": {
        "capture": "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-phone/mobile-stream-gap-recovers-two-delayed-wakes-without-a-message--phone-recovered.png",
        "simplicity": "No new component or layout.",
        "simplicity_verdict": "pass",
        "visual": "Late turns and notices alternate in time order, above any new message. No clipping or horizontal overflow.",
        "visual_verdict": "pass"
      },
      "phone/message-during-gap": {
        "capture": "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-phone/mobile-stream-gap-keeps-two-delayed-wakes-above-a-message-sent-during-the-gap--phone-message-during-gap.png",
        "simplicity": "No new component or layout.",
        "simplicity_verdict": "pass",
        "visual": "Late turns and notices alternate in time order, above any new message. No clipping or horizontal overflow.",
        "visual_verdict": "pass"
      }
    },
    "verdict": "pass"
  },
  {
    "id": "catch-up-bounds",
    "attempt": 5,
    "revision": "b4cc3b5946+dirty",
    "digest": "295e9df3fd79e7eb1ca35fce9f7eaef83b6f0d7419356f18534aa8a8e7832bd5",
    "resolution": "Repeated after the PR review fixes changed contributor files.",
    "observed": "Affected backend packages passed, and task/service on its own. backendapp had two HTTP server tests fail in the full run on a goroutine leaked by another test; they passed alone three times. The catch-up tests passed with the race detector. Desktop and phone journeys passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/lifecycle-race.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/e2e-desktop.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/e2e-mobile.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log": "8aab5534252e9cfc27b6d7c2a9f38888aaf3b0bb22e559479400945bd7bdcb8e",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log": "e4d1a55f8e1ef5b2014beeb445e68fb696831a7b1644bcffb836a46f10bd4978",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/lifecycle-race.log": "dcc0feacdbaf98465c192d9851b615d7a7f17b65e4c1c4af83c7f53a8148db6b",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/e2e-desktop.log": "f7fe335382a62004d3bd1f7f6bffaf5ac2a74556311a5e131cef322c701b6774",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/e2e-mobile.log": "86e6e8dd9f9183f390215b0dfa18acba49b62b1ecc9114c0c0d1d0e045079da2"
    },
    "verdict": "pass"
  },
  {
    "id": "stream-gap-journey",
    "attempt": 5,
    "revision": "b4cc3b5946+dirty",
    "digest": "295e9df3fd79e7eb1ca35fce9f7eaef83b6f0d7419356f18534aa8a8e7832bd5",
    "resolution": "Repeated after the PR review fixes changed contributor files. Captures are from the post-merge run; the later interface change adds screen reader text only.",
    "observed": "Affected backend packages passed, and task/service on its own. backendapp had two HTTP server tests fail in the full run on a goroutine leaked by another test; they passed alone three times. The catch-up tests passed with the race detector. Desktop and phone journeys passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/lifecycle-race.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/e2e-desktop.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/e2e-mobile.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-desktop/stream-gap-recovers-two-delayed-wakes-without-a-message--desktop-recovered.png",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-desktop/stream-gap-keeps-two-delayed-wakes-above-a-message-sent-during-the-gap--desktop-message-during-gap.png",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-phone/mobile-stream-gap-recovers-two-delayed-wakes-without-a-message--phone-recovered.png",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-phone/mobile-stream-gap-keeps-two-delayed-wakes-above-a-message-sent-during-the-gap--phone-message-during-gap.png"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log": "8aab5534252e9cfc27b6d7c2a9f38888aaf3b0bb22e559479400945bd7bdcb8e",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log": "e4d1a55f8e1ef5b2014beeb445e68fb696831a7b1644bcffb836a46f10bd4978",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/lifecycle-race.log": "dcc0feacdbaf98465c192d9851b615d7a7f17b65e4c1c4af83c7f53a8148db6b",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/e2e-desktop.log": "f7fe335382a62004d3bd1f7f6bffaf5ac2a74556311a5e131cef322c701b6774",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/e2e-mobile.log": "86e6e8dd9f9183f390215b0dfa18acba49b62b1ecc9114c0c0d1d0e045079da2",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-desktop/stream-gap-recovers-two-delayed-wakes-without-a-message--desktop-recovered.png": "0becb8d2e24da69c2753aef8a6bd20a5e72a0551965fc11d2a608bde12b27877",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-desktop/stream-gap-keeps-two-delayed-wakes-above-a-message-sent-during-the-gap--desktop-message-during-gap.png": "563fcc8618d76e2441399ea2a4c351540303c78324fd070f759b0523cce20416",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-phone/mobile-stream-gap-recovers-two-delayed-wakes-without-a-message--phone-recovered.png": "7740930f3ad3a14b4223e36fc31445bc82d3a9f662cea6e1359d2314b3da3c29",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-phone/mobile-stream-gap-keeps-two-delayed-wakes-above-a-message-sent-during-the-gap--phone-message-during-gap.png": "4665e303b247879f9e3aba4b62d72193383ca4ef2e1252809ee974d85e12f720"
    },
    "verdict": "pass",
    "review": {
      "desktop/recovered": {
        "capture": "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-desktop/stream-gap-recovers-two-delayed-wakes-without-a-message--desktop-recovered.png",
        "simplicity": "No new component or layout.",
        "simplicity_verdict": "pass",
        "visual": "Late turns and notices alternate in time order, above any new message. No clipping or horizontal overflow.",
        "visual_verdict": "pass"
      },
      "desktop/message-during-gap": {
        "capture": "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-desktop/stream-gap-keeps-two-delayed-wakes-above-a-message-sent-during-the-gap--desktop-message-during-gap.png",
        "simplicity": "No new component or layout.",
        "simplicity_verdict": "pass",
        "visual": "Late turns and notices alternate in time order, above any new message. No clipping or horizontal overflow.",
        "visual_verdict": "pass"
      },
      "phone/recovered": {
        "capture": "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-phone/mobile-stream-gap-recovers-two-delayed-wakes-without-a-message--phone-recovered.png",
        "simplicity": "No new component or layout.",
        "simplicity_verdict": "pass",
        "visual": "Late turns and notices alternate in time order, above any new message. No clipping or horizontal overflow.",
        "visual_verdict": "pass"
      },
      "phone/message-during-gap": {
        "capture": "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-phone/mobile-stream-gap-keeps-two-delayed-wakes-above-a-message-sent-during-the-gap--phone-message-during-gap.png",
        "simplicity": "No new component or layout.",
        "simplicity_verdict": "pass",
        "visual": "Late turns and notices alternate in time order, above any new message. No clipping or horizontal overflow.",
        "visual_verdict": "pass"
      }
    }
  }
]
```
