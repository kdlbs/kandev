---
id: "01-child-ownership"
specification_version: 1
title: Preserve child ownership through delivery and settlement
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-002
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-002.1
  - AC-AGENTS-BACKGROUND-WORK-002.2
  - AC-AGENTS-BACKGROUND-WORK-002.4
system_design:
  - ../../specs/agents/system-design/background-work.md
---

# Task 01: Preserve child ownership through delivery and settlement

## Summary

Keep late subagent output associated with its launch turn. Verify that
receiving it leaves the session ready for a new prompt and preserves work
that is already in progress.

## In scope

- Start with TestLateSubagentProjection against a closed parent and a stored
  invocation. Confirm the first reasoning frame creates an unwanted turn on
  the baseline. Add the full sequence to TestLateSubagentDelivery.
- Apply the scoped lookup in the plan before canonical turn selection,
  including canonicalShellStartTurnTx. Check compatibleCanonicalDeliveryEvents
  and existing message updates for cross-owner merges. Keep unresolved output
  with its parent reference using existing storage without an invented turn.
- Guard fallback creation through getActiveTurnIDForStreamEvent and the wake
  paths in handleToolCallEvent and persistToolUpdateMessage. Reuse ownership
  classification and durable invocation identity after volatile tracking clears.
  Preserve background settlement and legitimate top-level tools.
- Extend the mock subagent fixture with delayed nested activity released by
  a test signal after root settlement. Reuse the desktop and phone suites.

## Out of scope

Historical data repair, process control, adapter inference from text, new
admission rules, workflow transitions, new schema and visual design.

## Acceptance

1. Child content persists once under its proven origin or remains unresolved.
   It never creates an open root turn or changes an unrelated transcript.
2. Late or repeated child activity cannot wake a settled session, complete a
   successor or advance the workflow. Genuine root activity still runs and settles.
3. After the child settles, desktop and phone show the existing ready state
   after reload and accept a direct follow-up.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/models/agent_delivery.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_projection.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_shell_start.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_shell_projection.go",
    "apps/backend/internal/task/repository/sqlite/subagent_context.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_subagent_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_subagent_ownership_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_shell_snapshot_postgres_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/stream_event_processor.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_streaming.go",
    "apps/backend/internal/agent/runtime/lifecycle/stream_coalescer.go",
    "apps/backend/internal/agent/runtime/lifecycle/types.go",
    "apps/backend/internal/agent/runtime/lifecycle/late_subagent_fallback_ownership_test.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming_test.go",
    "apps/backend/internal/orchestrator/native_async_step_completion_test.go",
    "apps/backend/internal/orchestrator/late_subagent_delivery_test.go",
    "apps/backend/internal/orchestrator/task_operations_test.go",
    "apps/backend/internal/orchestrator/dynamic_unclassified_stream_reset_test.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/backendapp/adapters_parent_metadata_test.go",
    "apps/backend/internal/backendapp/workspace_profile_slots_integration_test.go",
    "apps/backend/internal/integration/test_server_test.go",
    "apps/backend/cmd/mock-agent/scenarios.go",
    "apps/web/e2e/playwright.config.ts",
    "apps/web/e2e/tests/chat/subagent-background-work-helpers.ts",
    "apps/web/e2e/tests/chat/subagent.spec.ts",
    "apps/web/e2e/tests/chat/mobile-subagent.spec.ts",
    ".changelog/pr-6013.json"
  ],
  "scenarios": [
    {
      "id": "child-origin",
      "owner": "01-child-ownership",
      "ac": ["AC-AGENTS-BACKGROUND-WORK-002.1","AC-AGENTS-BACKGROUND-WORK-002.2","AC-AGENTS-BACKGROUND-WORK-002.4"],
      "risk": "high",
      "cadence": "early",
      "setup": "Seed invocation A, close its turn and optionally start successor B. Reuse the call ID in another execution.",
      "action": "Deliver A reasoning and text individually and batched, replay after reopening storage, then try missing and conflicting ownership.",
      "expected": "Only A receives its content once. No new turn, no changes to B, no guessed attribution or cursor stall.",
      "check": "TestLateSubagentProjection inspects persisted messages, open turns, mutation receipts and cursor after each boundary.",
      "surfaces": []
    },
    {
      "id": "child-lifecycle",
      "owner": "01-child-ownership",
      "ac": ["AC-AGENTS-BACKGROUND-WORK-002.1","AC-AGENTS-BACKGROUND-WORK-002.2"],
      "setup": "Start from a waiting session with completed root and active child. Repeat with root still open and with a newer running prompt.",
      "action": "Project reasoning, text, completed launch, background settlement and repeated launch completion. Exercise fallback nested tools, reconnect and genuine native root output separately.",
      "expected": "Child history settles once. No extra running notification, completion, workflow advance or change of foreground owner. Autonomous root work opens and completes normally.",
      "check": "TestLateSubagentDelivery checks repository state and ordered events with fresh services plus the native async controls.",
      "surfaces": []
    },
    {
      "id": "ready-after-child",
      "owner": "01-child-ownership",
      "ac": ["AC-AGENTS-BACKGROUND-WORK-002.1"],
      "setup": "Run a mock subagent in a task and wait for the parent to finish.",
      "action": "Release nested work, observe child completion, reload and send a follow-up.",
      "expected": "Child result remains visible, the session stays ready and the new prompt receives one response without queuing.",
      "check": "Managed Playwright late subagent case on chromium and mobile-chrome with live and reloaded assertions.",
      "surfaces": ["desktop/ready","desktop/reloaded","phone/ready","phone/reloaded"]
    }
  ]
}
```

## Verification

The highest risk is silently borrowing B while fixing the idle case. For
child-origin, compare B's turn, transcript and state before and after each
frame. Include a mixed root/child batch and failed lookup rollback followed
by retry. Check repeated shell start and output frames with explicit
conflicting turns or different owners; only matching roots or child owners may
mutate a card, while valid same-owner incremental updates still apply. Run the
same repository assertions on SQLite and configured PostgreSQL. Record the
database used and any unavailable coverage.

For child-lifecycle, pause delivery after root completion and resume from
the durable cursor with a fresh service. Verify duplicate terminal updates
without parent metadata and a stale execution cannot change a successor.
Use real delivery projection before the terminal handler. Check the original
open-parent case and a new autonomous turn as positive controls. No queue
pause or cancellation policy changes are involved.

For ready-after-child, use the title fragment "late subagent" in both
projects. Require a persisted child marker before reload, ready composer
and direct response after reload. Capture both states per viewport. No live
provider credentials are needed. Record failing baseline, exact commands,
test counts and evidence per scenario in Results. Update inputs if files move.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/task/repository/sqlite -run 'TestLateSubagentProjection|TestLateSubagentRootProtocolUpdateAfterCompletion|TestLateSubagentChildProtocolIDStableAcrossRootToolCall|TestLateSubagentShellOwnershipValidation|TestIncrementalShell|TestCanonicalConversationReceipt|TestReceiveAndProjectCanonicalBatchAtomic')
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle -run 'TestLateSubagentFallbackOwnership|TestIncrementalShellToolStartDoesNotDependOnSubscriber|TestIncrementalShellCommittedProjectionCallback|TestStreamCoalescer|TestHandleAgentEvent_DelayedCompletedPromptChunkDoesNotRearmExecution|TestStreamingResponseAttemptReset')
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/backendapp -run 'TestMessageCreatorAdapter')
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/orchestrator -run 'TestLateSubagentDelivery|TestLateTerminalToolUpdate|TestNativeAsyncStepCompletion|TestForegroundBusySignal_TerminalToolUpdate')
(cd apps/backend && go run ./cmd/sqlguard ./internal && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
bash scripts/lint-go-changed apps/backend/internal/task/models/agent_delivery.go apps/backend/internal/task/repository/sqlite/agent_delivery_projection.go apps/backend/internal/task/repository/sqlite/agent_delivery_shell_start.go apps/backend/internal/task/repository/sqlite/agent_delivery_shell_projection.go apps/backend/internal/task/repository/sqlite/subagent_context.go apps/backend/internal/task/repository/sqlite/agent_delivery_subagent_test.go apps/backend/internal/task/repository/sqlite/agent_delivery_subagent_ownership_test.go apps/backend/internal/task/repository/sqlite/agent_delivery_shell_snapshot_postgres_test.go apps/backend/internal/agent/runtime/lifecycle/streams_events.go apps/backend/internal/agent/runtime/lifecycle/stream_event_processor.go apps/backend/internal/agent/runtime/lifecycle/manager_events.go apps/backend/internal/agent/runtime/lifecycle/manager_streaming.go apps/backend/internal/agent/runtime/lifecycle/stream_coalescer.go apps/backend/internal/agent/runtime/lifecycle/types.go apps/backend/internal/agent/runtime/lifecycle/late_subagent_fallback_ownership_test.go apps/backend/internal/orchestrator/event_handlers_streaming.go apps/backend/internal/orchestrator/service.go apps/backend/internal/orchestrator/late_subagent_delivery_test.go apps/backend/internal/orchestrator/task_operations_test.go apps/backend/internal/orchestrator/dynamic_unclassified_stream_reset_test.go apps/backend/internal/backendapp/adapters.go apps/backend/internal/backendapp/adapters_parent_metadata_test.go apps/backend/internal/integration/test_server_test.go apps/backend/cmd/mock-agent/scenarios.go
(cd apps && pnpm install --frozen-lockfile)
make -C apps/backend build
(cd apps/web && E2E_PORT_OFFSET=28 pnpm e2e:run --host --project chromium tests/chat/subagent.spec.ts --grep 'late subagent')
(cd apps/web && E2E_PORT_OFFSET=29 pnpm e2e:run --host --project mobile-chrome tests/chat/mobile-subagent.spec.ts --grep 'late subagent')
git diff --check
```

## Files likely touched

See Scenarios inputs for exact paths. Production changes center on
agent_delivery_projection.go, agent_delivery_shell_start.go,
agent_delivery_shell_projection.go and event_handlers_streaming.go. Use
subagent_context.go for scoped lookup and backendapp/adapters.go to persist
parent metadata on fallback messages. Keep the existing native async tests as
controls.

## Dependencies

None. Use local Go, pnpm and managed browser fixtures.

## Risks

A cached tool owner may be gone on replay. A launch update may carry only
the tool ID. A generic ban on unnumbered activity breaks autonomous turns.

## Parallelism

sequential

## Inputs

[Identity and lifecycle](../../specs/agents/requirements/background-work.md)
and [identity and persistence](../../specs/agents/system-design/background-work.md).
Reuse the native async fixture and the existing late terminal regression.

## Results

PR fixup attempt 8 corrected the CI failure on `4919d216a1` in Backend Postgres (packages): `TestWorkspaceProfileSlotsNativeSearchAndDataIsolation` failed during `TempDir` cleanup because the fixture's direct `launch` helper used `StartAgent: true` and returned before asynchronous agent process startup and stream teardown completed. The failure reproduced locally in 2/200 race repetitions (`review5-ci-pg-repro-red.txt`). Setting the direct fixture launch to `StartAgent: false` keeps the credential-delivery assertions at executor creation, leaves asynchronous start and teardown coverage to the background dispatch tests, and passed 200/200 race repetitions (`review5-ci-pg-repro-green.txt`); targeted workspace-slot, maintainer and interrupted-startup tests passed with race detection, and changed-Go lint reported 0 issues. Exact-head PR CI and renewed independent review were pending when this documentation commit was prepared. Earlier attempt 7 evidence and failures remain below.

PR fixup attempt 7 passed all required checks on the working tree at `c3e459f59b` with the implementation changes. The reviewer high-severity cross-turn shell mutation was reproduced in `review4-shell-probe-red.txt` and fixed with a shared shell owner matcher for start and output frames: parented frames require the resolved child turn and parent, unparented frames reject child-owned cards and explicit conflicting TurnIDs before mutation, and valid same-owner incremental updates still apply. Added regressions for unparented conflicting output/start and same-owner shell updates. Reviewer probes, SQLite repository/foreground/replay/scoped controls, lifecycle callback controls, race orchestrator/native async controls, changed-Go lint (0 issues after preserved host-load timeout attempts), SQL guard, race storeconformance, frozen install, backend build and refreshed desktop/phone captures all passed; all four new captures were visually inspected with separate simplicity and visual verdicts. PostgreSQL cases were skipped because `KANDEV_TEST_POSTGRES_DSN` is unset. Earlier attempts and failures remain listed below.

```json
[
  {
    "id": "child-origin",
    "attempt": 1,
    "revision": "c3e459f59b with the verified working-tree changes",
    "digest": "1b184ad103dcdafe61abc3eedf2f4c19a68f60272bcab6944f6a54a8412f6fce",
    "resolution": "Resolved child-origin failures by resolving ParentToolCallID against the durable invocation before turn selection, keeping unresolved frames history-only, and scoping append identities and batch grouping by execution and owner.",
    "observed": "Isolated HEAD baseline failed: the first child reasoning frame was attributed to successor turn-b instead of origin turn-a. Final SQLite tests passed all four TestLateSubagentProjection subtests plus TestCanonicalConversationReceipt and TestReceiveAndProjectCanonicalBatchAtomic controls; PostgreSQL cases were skipped because KANDEV_TEST_POSTGRES_DSN is unset. SQL guard and race-enabled storeconformance passed. Changed-Go lint reported 0 issues.",
    "evidence": [
      "docs/plans/late-subagent-output/evidence/baseline-red.txt",
      "docs/plans/late-subagent-output/evidence/child-origin-tests.txt",
      "docs/plans/late-subagent-output/evidence/setup-checks.txt",
      "docs/plans/late-subagent-output/evidence/changed-go-lint.txt"
    ],
    "sha256": {
      "docs/plans/late-subagent-output/evidence/baseline-red.txt": "3bab1bd221f4ed7198ceeb5ed8eb76b1c80f112d34bdb6291f0426dcc48033e3",
      "docs/plans/late-subagent-output/evidence/child-origin-tests.txt": "ff333af41f53f769381d2701a2e0b641ae9e78add433522ad0c054c347ee4d0a",
      "docs/plans/late-subagent-output/evidence/setup-checks.txt": "8031cc40dc1c5eef6c94f5bbf9302f7db85cd80b26ab3c98f3a4eb0700162c2b",
      "docs/plans/late-subagent-output/evidence/changed-go-lint.txt": "e208a05585d779cd5df93e1f63ebe6e6063d72b371002f434a1d85c6a4702dac"
    },
    "verdict": "pass",
    "proof_environment": "Local host Go test/lint runner with SQLite; PostgreSQL unavailable because env DSN is unset."
  },
  {
    "id": "child-lifecycle",
    "attempt": 1,
    "revision": "c3e459f59b with the verified working-tree changes",
    "digest": "1b184ad103dcdafe61abc3eedf2f4c19a68f60272bcab6944f6a54a8412f6fce",
    "resolution": "Resolved child-lifecycle failures by separating child ownership in orchestration, guarding turn creation and wake paths, recognizing durable launch invocations after volatile state clears, and retaining native async completion controls.",
    "observed": "Race-enabled orchestrator tests passed TestLateSubagentDelivery (settled session, newer successor/stale execution, open-parent and autonomous-root controls), TestLateTerminalToolUpdateDoesNotCreateTurnOrWakeWaitingSession, TestForegroundBusySignal_TerminalToolUpdate tests, and all TestNativeAsyncStepCompletion variants. Exact make build and E2E fixture builds passed.",
    "evidence": [
      "docs/plans/late-subagent-output/evidence/child-lifecycle-tests.txt",
      "docs/plans/late-subagent-output/evidence/changed-go-lint.txt",
      "docs/plans/late-subagent-output/evidence/backend-build.txt"
    ],
    "sha256": {
      "docs/plans/late-subagent-output/evidence/child-lifecycle-tests.txt": "9a879e8fcebe48f951118931d914b1ed89cf1ae84d6eaa9f31b22426cbdd9ccd",
      "docs/plans/late-subagent-output/evidence/changed-go-lint.txt": "e208a05585d779cd5df93e1f63ebe6e6063d72b371002f434a1d85c6a4702dac",
      "docs/plans/late-subagent-output/evidence/backend-build.txt": "decbb1e3a2bd21937e3e76dc6c425a7d4ac89206dd4663a3f199b00d70341313"
    },
    "verdict": "pass",
    "proof_environment": "Local host Go test runner with race detector, changed-Go lint, and make build."
  },
  {
    "id": "ready-after-child",
    "attempt": 1,
    "revision": "c3e459f59b with the verified working-tree changes",
    "digest": "1b184ad103dcdafe61abc3eedf2f4c19a68f60272bcab6944f6a54a8412f6fce",
    "observed": "Desktop Chromium failed before task creation because the new helper called expect.poll(...).not.to(\"\"), which is not a Playwright matcher.",
    "evidence": [
      "docs/plans/late-subagent-output/evidence/desktop-attempt1-failed.txt"
    ],
    "sha256": {
      "docs/plans/late-subagent-output/evidence/desktop-attempt1-failed.txt": "23857e390ce9b6d66d452fe7d866fede9280de03dd66f8e6c424ea366b8191f2"
    },
    "verdict": "fail",
    "proof_environment": "Local host Chromium Playwright E2E."
  },
  {
    "id": "ready-after-child",
    "attempt": 2,
    "revision": "c3e459f59b with the verified working-tree changes",
    "digest": "1b184ad103dcdafe61abc3eedf2f4c19a68f60272bcab6944f6a54a8412f6fce",
    "resolution": "Changed the Playwright poll assertion to .not.toBe(\"\") and reran desktop Chromium.",
    "observed": "Desktop Chromium reached the late child update and kept the session ready, but failed because the expanded nested shell child rendered echo late-child-marker rather than its stored title Late child marker.",
    "evidence": [
      "docs/plans/late-subagent-output/evidence/desktop-attempt2-failed.txt"
    ],
    "sha256": {
      "docs/plans/late-subagent-output/evidence/desktop-attempt2-failed.txt": "b0992f087ffa3ae81fafd95bc8341e594a86fbd46d3f92e5c855a0ab3502bb49"
    },
    "verdict": "fail",
    "proof_environment": "Local host Chromium Playwright E2E."
  },
  {
    "id": "ready-after-child",
    "attempt": 3,
    "revision": "c3e459f59b with the verified working-tree changes",
    "digest": "1b184ad103dcdafe61abc3eedf2f4c19a68f60272bcab6944f6a54a8412f6fce",
    "resolution": "Updated live and reloaded assertions to the rendered nested shell child marker echo late-child-marker; both desktop Chromium and mobile-chrome passed with fresh captures.",
    "observed": "Desktop Chromium passed 1/1 and mobile-chrome passed 1/1. In both viewports the parent settled ready, the released late child marker persisted under the completed subagent card, reload preserved the card and child marker, the composer stayed ready with no queue chip, and a direct follow-up received one response. Captures were visually inspected for all four surfaces.",
    "evidence": [
      "docs/plans/late-subagent-output/evidence/desktop-e2e.txt",
      "docs/plans/late-subagent-output/evidence/phone-e2e.txt",
      "docs/plans/late-subagent-output/evidence/desktop-ready.png",
      "docs/plans/late-subagent-output/evidence/desktop-reloaded.png",
      "docs/plans/late-subagent-output/evidence/phone-ready.png",
      "docs/plans/late-subagent-output/evidence/phone-reloaded.png",
      "docs/plans/late-subagent-output/evidence/backend-build.txt",
      "docs/plans/late-subagent-output/evidence/setup-checks.txt"
    ],
    "sha256": {
      "docs/plans/late-subagent-output/evidence/desktop-e2e.txt": "e8fa1737c9fa4a7ea6c5e0111c0c8c282886b7222bb67181a6c98e72b1b04b73",
      "docs/plans/late-subagent-output/evidence/phone-e2e.txt": "5c803dad35e9057fe1cd80a316a30c2ebd3d01cf32ba21eb45837a1732f8cfcd",
      "docs/plans/late-subagent-output/evidence/desktop-ready.png": "a0528888406e6be77d6f0c4428bba65b0311477c6b1a46933aa85cae9c91f2e0",
      "docs/plans/late-subagent-output/evidence/desktop-reloaded.png": "c2249e7c19a13813d6e4a928348b377b34d114733958a915d4512b4a31e08105",
      "docs/plans/late-subagent-output/evidence/phone-ready.png": "f78ae02fe6db3551a60ddc9ae2f400a8ef1f8326495f90dedb837eb7a4bd2d17",
      "docs/plans/late-subagent-output/evidence/phone-reloaded.png": "e79fa481f69d6b540246ba1788ca89325253430b9eafc0e712effadbd9f4a497",
      "docs/plans/late-subagent-output/evidence/backend-build.txt": "decbb1e3a2bd21937e3e76dc6c425a7d4ac89206dd4663a3f199b00d70341313",
      "docs/plans/late-subagent-output/evidence/setup-checks.txt": "8031cc40dc1c5eef6c94f5bbf9302f7db85cd80b26ab3c98f3a4eb0700162c2b"
    },
    "verdict": "pass",
    "proof_environment": "Local host Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 against freshly built backend, frontend, mock-agent, and fixture artifacts.",
    "review": {
      "desktop/ready": {
        "capture": "docs/plans/late-subagent-output/evidence/desktop-ready.png",
        "simplicity": "The ready session keeps one completed subagent card with its child marker and leaves the existing idle composer directly available; no extra control or banner appears.",
        "simplicity_verdict": "pass",
        "visual": "At 1280x720 the expanded card, child command and parent response read in order above the idle composer; sidebar, task header and terminal pane remain aligned without clipping or overlap.",
        "visual_verdict": "pass"
      },
      "desktop/reloaded": {
        "capture": "docs/plans/late-subagent-output/evidence/desktop-reloaded.png",
        "simplicity": "Reload restores the same single card, child marker, parent response and idle composer without a queue chip or extra UI.",
        "simplicity_verdict": "pass",
        "visual": "Layout matches the pre-reload capture at 1280x720; no duplicate card, shifted pane or obscured composer is visible.",
        "visual_verdict": "pass"
      },
      "phone/ready": {
        "capture": "docs/plans/late-subagent-output/evidence/phone-ready.png",
        "simplicity": "The phone ready state shows one expanded card with its child marker above the parent response, with the idle composer fixed at the bottom and no queue chip.",
        "simplicity_verdict": "pass",
        "visual": "At the Pixel 5 viewport the existing card header truncates the long description while the tool count, child command and output remain readable; the composer and send control stay unobscured.",
        "visual_verdict": "pass"
      },
      "phone/reloaded": {
        "capture": "docs/plans/late-subagent-output/evidence/phone-reloaded.png",
        "simplicity": "Reload restores the same single card, child marker, parent response and idle composer with no extra action or queued state.",
        "simplicity_verdict": "pass",
        "visual": "The stacked phone layout keeps stable card spacing, readable child command and output, and an unobscured bottom composer after reload.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "child-origin",
    "attempt": 2,
    "revision": "c3e459f59b with the verified working-tree changes",
    "digest": "ab6c456b6680fd8ad704865314f40473ae4e57b53bd8812582ec0a885492dda1",
    "resolution": "Review correction: protocol IDs now parent-scope child segments, and existing-message conflicts resolve active/child ownership before creating any turn; added both delivery orders, reopen/replay and phantom-turn regression tests.",
    "observed": "Review correction reproduced TestReviewReverseCollision failure: child-first delivery created a second turn with no root message and nil receipt. After correction TestReviewReverseCollision passed, as did TestLateSubagentProjection including protocol collision in both orders with reopen/replay and existing incompatible owner without phantom turn, plus canonical receipt and atomic batch controls. SQL guard, race-enabled storeconformance and changed-Go lint passed. PostgreSQL cases were skipped because KANDEV_TEST_POSTGRES_DSN is unset.",
    "evidence": [
      "docs/plans/late-subagent-output/evidence/review2-probes-red.txt",
      "docs/plans/late-subagent-output/evidence/review2-probes-green.txt",
      "docs/plans/late-subagent-output/evidence/review2-child-origin.txt",
      "docs/plans/late-subagent-output/evidence/review2-setup-checks.txt",
      "docs/plans/late-subagent-output/evidence/review2-changed-go-lint.txt"
    ],
    "sha256": {
      "docs/plans/late-subagent-output/evidence/review2-probes-red.txt": "a7ac64deb9e9796c586a3a463cc1871ac987a3d7f2b2ba03eab32c54a069415b",
      "docs/plans/late-subagent-output/evidence/review2-probes-green.txt": "3c98e8074d5cdb05ead2c977481aabc0c8e65e86a0ceb11c9e7c5c8ccd30e3bb",
      "docs/plans/late-subagent-output/evidence/review2-child-origin.txt": "dc54c16f218073d7f6c89fc8083e2b354e9e3f42d3f5e8e546a6476d4194ab81",
      "docs/plans/late-subagent-output/evidence/review2-setup-checks.txt": "38bfc31f326f890f6317dc4832ccacad170528e6fbd335b28fd28b9227a0ca8c",
      "docs/plans/late-subagent-output/evidence/review2-changed-go-lint.txt": "da3eaded102671bfe188a778afdf5ecba62fcd7103119865a2af67e003256f6a"
    },
    "verdict": "pass",
    "proof_environment": "Local host Go test/lint runner with SQLite; PostgreSQL unavailable because env DSN is unset."
  },
  {
    "id": "child-lifecycle",
    "attempt": 2,
    "revision": "c3e459f59b with the verified working-tree changes",
    "digest": "ab6c456b6680fd8ad704865314f40473ae4e57b53bd8812582ec0a885492dda1",
    "resolution": "Review correction: ParentToolCallID is propagated through fallback message/reasoning buffers, coalescer keys, protocol correlation and streaming publication; added lifecycle buffer tests and a real manager-emission persistence regression.",
    "observed": "Review correction reproduced TestReviewFallbackChild failure where message_streaming dropped the child parent. After correction TestReviewFallbackChild passed; TestLateSubagentFallbackOwnership and adjacent coalescer/handleAgentEvent tests passed; TestLateSubagentDelivery/fallback_manager_emission_persists_under_origin_with_active_successor persisted fallback child text and reasoning under origin turn-a while successor turn-b stayed unchanged and session remained waiting. Race-enabled orchestrator controls and exact make build passed.",
    "evidence": [
      "docs/plans/late-subagent-output/evidence/review2-probes-red.txt",
      "docs/plans/late-subagent-output/evidence/review2-probes-green.txt",
      "docs/plans/late-subagent-output/evidence/review2-lifecycle-fallback.txt",
      "docs/plans/late-subagent-output/evidence/review2-lifecycle-adjacent.txt",
      "docs/plans/late-subagent-output/evidence/review2-child-lifecycle.txt",
      "docs/plans/late-subagent-output/evidence/review2-backend-build.txt",
      "docs/plans/late-subagent-output/evidence/review2-changed-go-lint.txt"
    ],
    "sha256": {
      "docs/plans/late-subagent-output/evidence/review2-probes-red.txt": "a7ac64deb9e9796c586a3a463cc1871ac987a3d7f2b2ba03eab32c54a069415b",
      "docs/plans/late-subagent-output/evidence/review2-probes-green.txt": "3c98e8074d5cdb05ead2c977481aabc0c8e65e86a0ceb11c9e7c5c8ccd30e3bb",
      "docs/plans/late-subagent-output/evidence/review2-lifecycle-fallback.txt": "a129d74529c143819a21ae81b30cacdd517c703d505daa29e40d475b9716c2b1",
      "docs/plans/late-subagent-output/evidence/review2-lifecycle-adjacent.txt": "637e37abc6516fcd7247f8819a82313f6fe1eca97144ed03be5fc198eae0b4f3",
      "docs/plans/late-subagent-output/evidence/review2-child-lifecycle.txt": "24e4cf1c61aba9515a88c80bdc2e126e1695f46ff82b87d6ef342eb8027294f6",
      "docs/plans/late-subagent-output/evidence/review2-backend-build.txt": "a7ac0368f347e0e2cbb9dc831b1c5abce599c140f9e23642fe07a6c36aa03c62",
      "docs/plans/late-subagent-output/evidence/review2-changed-go-lint.txt": "da3eaded102671bfe188a778afdf5ecba62fcd7103119865a2af67e003256f6a"
    },
    "verdict": "pass",
    "proof_environment": "Local host Go test runner with race detector, changed-Go lint and make build."
  },
  {
    "id": "ready-after-child",
    "attempt": 4,
    "revision": "c3e459f59b with the verified working-tree changes",
    "digest": "ab6c456b6680fd8ad704865314f40473ae4e57b53bd8812582ec0a885492dda1",
    "resolution": "Review correction: refreshed desktop and mobile late-subagent checks on corrected inputs; desktop passed while phone rerun was needed after a concurrent port collision.",
    "observed": "Desktop Chromium passed 1/1 on the corrected backend. Mobile-chrome failed before the scenario flow because another concurrent E2E run occupied backend port 18080; the seed workspace PATCH returned 404.",
    "evidence": [
      "docs/plans/late-subagent-output/evidence/review2-phone-e2e-attempt1-failed.txt",
      "docs/plans/late-subagent-output/evidence/review2-desktop-e2e.txt"
    ],
    "sha256": {
      "docs/plans/late-subagent-output/evidence/review2-phone-e2e-attempt1-failed.txt": "0b26ab1d893c623f25d0166109012b70d8c3fe1b5c9fb92b441753208a6000a1",
      "docs/plans/late-subagent-output/evidence/review2-desktop-e2e.txt": "0d0dd3aa5845a71fb3a5a3edf5555c91080febcb65cfbda9ab1cc073bd93e596"
    },
    "verdict": "fail",
    "proof_environment": "Local host Chromium and mobile-chrome Playwright E2E."
  },
  {
    "id": "ready-after-child",
    "attempt": 5,
    "revision": "c3e459f59b with the verified working-tree changes",
    "digest": "ab6c456b6680fd8ad704865314f40473ae4e57b53bd8812582ec0a885492dda1",
    "resolution": "Retried mobile-chrome with explicit free E2E_PORT_OFFSET=27; desktop Chromium and mobile-chrome both passed on the corrected inputs and refreshed all four captures.",
    "observed": "Desktop Chromium passed 1/1 (14.5s) and mobile-chrome passed 1/1 (12.3s). Both viewports kept the parent ready, persisted and displayed the late child marker under the completed subagent card, preserved it after reload, showed the idle composer without queue chip, and accepted a direct follow-up. Refreshed desktop and phone captures were visually inspected for all four surfaces.",
    "evidence": [
      "docs/plans/late-subagent-output/evidence/review2-desktop-e2e.txt",
      "docs/plans/late-subagent-output/evidence/review2-phone-e2e.txt",
      "docs/plans/late-subagent-output/evidence/review2-desktop-ready.png",
      "docs/plans/late-subagent-output/evidence/review2-desktop-reloaded.png",
      "docs/plans/late-subagent-output/evidence/review2-phone-ready.png",
      "docs/plans/late-subagent-output/evidence/review2-phone-reloaded.png",
      "docs/plans/late-subagent-output/evidence/review2-backend-build.txt",
      "docs/plans/late-subagent-output/evidence/review2-setup-checks.txt"
    ],
    "sha256": {
      "docs/plans/late-subagent-output/evidence/review2-desktop-e2e.txt": "0d0dd3aa5845a71fb3a5a3edf5555c91080febcb65cfbda9ab1cc073bd93e596",
      "docs/plans/late-subagent-output/evidence/review2-phone-e2e.txt": "78193dbd181ba5a99f45e20cdf39ecc70c4786eb1717b528a24f12b3e2a8c26d",
      "docs/plans/late-subagent-output/evidence/review2-desktop-ready.png": "07b558cd1e8889842d1b91d974c3d21af2fdb785ba85e987539526e2e94917fa",
      "docs/plans/late-subagent-output/evidence/review2-desktop-reloaded.png": "bd7f207fb62d6f1b5885bc017381fc4e4f2228b195b57d2b24853a8df4dd8f2a",
      "docs/plans/late-subagent-output/evidence/review2-phone-ready.png": "f2032503f0c9b9f679de7883d1a90626206ce9dd6b0dc3ea0af879ad11b41a00",
      "docs/plans/late-subagent-output/evidence/review2-phone-reloaded.png": "756c1ea767827f0da588d1a6f3fb8615c125688125031c31cf3acb7a4311c12c",
      "docs/plans/late-subagent-output/evidence/review2-backend-build.txt": "a7ac0368f347e0e2cbb9dc831b1c5abce599c140f9e23642fe07a6c36aa03c62",
      "docs/plans/late-subagent-output/evidence/review2-setup-checks.txt": "38bfc31f326f890f6317dc4832ccacad170528e6fbd335b28fd28b9227a0ca8c"
    },
    "verdict": "pass",
    "proof_environment": "Local host Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 against freshly built corrected backend/frontend/fixture artifacts.",
    "review": {
      "desktop/ready": {
        "capture": "docs/plans/late-subagent-output/evidence/review2-desktop-ready.png",
        "simplicity": "The ready session keeps one completed subagent card with its child marker and leaves the existing idle composer directly available; no extra control or banner appears.",
        "simplicity_verdict": "pass",
        "visual": "At 1280x720 the expanded card, child command and parent response read in order above the idle composer; sidebar, task header and terminal pane remain aligned without clipping or overlap.",
        "visual_verdict": "pass"
      },
      "desktop/reloaded": {
        "capture": "docs/plans/late-subagent-output/evidence/review2-desktop-reloaded.png",
        "simplicity": "Reload restores the same single card, child marker, parent response and idle composer without a queue chip or extra UI.",
        "simplicity_verdict": "pass",
        "visual": "Layout matches the pre-reload capture at 1280x720; no duplicate card, shifted pane or obscured composer is visible.",
        "visual_verdict": "pass"
      },
      "phone/ready": {
        "capture": "docs/plans/late-subagent-output/evidence/review2-phone-ready.png",
        "simplicity": "The phone ready state shows one expanded card with its child marker above the parent response, with the idle composer fixed at the bottom and no queue chip.",
        "simplicity_verdict": "pass",
        "visual": "At the Pixel 5 viewport the existing card header truncates the long description while the tool count, child command and output remain readable; the bottom composer and send control stay unobscured.",
        "visual_verdict": "pass"
      },
      "phone/reloaded": {
        "capture": "docs/plans/late-subagent-output/evidence/review2-phone-reloaded.png",
        "simplicity": "Reload restores the same single card, child marker, parent response and idle composer with no extra action or queued state.",
        "simplicity_verdict": "pass",
        "visual": "The stacked phone layout keeps stable card spacing, readable child command and output, and an unobscured bottom composer after reload.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "child-origin",
    "attempt": 3,
    "revision": "c3e459f59b with the verified working-tree changes",
    "digest": "6b122e90f20a1e842037946033b7c8f28ada06aa485061d8f8022805ac83369f",
    "resolution": "PR fixup from CI and review: existing canonical root updates reuse the row ownership after completion; child protocol IDs omit root tool-call boundaries; shell start and output validate child origin before reusing or mutating a card; existing incompatible shell starts stay unresolved; rollback assertions check derived rows; mock child tool IDs allocate before the async worker starts.",
    "observed": "SQLite repository command passed all late-subagent projection, ownership, protocol-boundary, root post-completion update, shell validation, incremental shell, canonical receipt and atomic batch controls. Reviewer probes passed. Lint attempts exposed host-load timeouts and two cyclomatic-complexity violations, which were split into helpers; final changed-Go lint reported 0 issues. SQL guard, race storeconformance, frozen install, backend build, and desktop/phone Playwright also passed. PostgreSQL subtests were skipped because KANDEV_TEST_POSTGRES_DSN is unset.",
    "evidence": [
      "docs/plans/late-subagent-output/evidence/review3-child-origin.txt",
      "docs/plans/late-subagent-output/evidence/review3-reviewer-probes-green.txt",
      "docs/plans/late-subagent-output/evidence/review3-changed-go-lint.txt",
      "docs/plans/late-subagent-output/evidence/review3-changed-go-lint-attempt1-timeout.txt",
      "docs/plans/late-subagent-output/evidence/review3-changed-go-lint-attempt2-complexity.txt",
      "docs/plans/late-subagent-output/evidence/review3-changed-go-lint-attempt3-timeout.txt",
      "docs/plans/late-subagent-output/evidence/review3-setup-checks.txt",
      "docs/plans/late-subagent-output/evidence/review3-backend-build.txt"
    ],
    "sha256": {
      "docs/plans/late-subagent-output/evidence/review3-child-origin.txt": "9ed839867f77d8ed034e3f35568172b7c47c13b75c115c7afaa44bac42842dae",
      "docs/plans/late-subagent-output/evidence/review3-reviewer-probes-green.txt": "fbef91cee8bc94e658bfc029ad2dd0ce172ccb35ffdc135d634ceef66bb6d60c",
      "docs/plans/late-subagent-output/evidence/review3-changed-go-lint.txt": "3f879dd858229a09845cc9acf1180b1f0e6ecced2f2dd0caece87c23f9b3f478",
      "docs/plans/late-subagent-output/evidence/review3-changed-go-lint-attempt1-timeout.txt": "e4e5769c73f1b2556a5e8176c0fd6e8def19ef7780b4ee17c6b7f9c666eb83a7",
      "docs/plans/late-subagent-output/evidence/review3-changed-go-lint-attempt2-complexity.txt": "ddfe870cd171bc01a68d294867a30536dde3ca60d9472e9ac0fad918e5b03d0f",
      "docs/plans/late-subagent-output/evidence/review3-changed-go-lint-attempt3-timeout.txt": "e4e5769c73f1b2556a5e8176c0fd6e8def19ef7780b4ee17c6b7f9c666eb83a7",
      "docs/plans/late-subagent-output/evidence/review3-setup-checks.txt": "f40099366f30475b479dd13e7efe1132745a0ce3f775281b43619d1de9e1042d",
      "docs/plans/late-subagent-output/evidence/review3-backend-build.txt": "fb43a3689cf13b531b1d8bca05acff574a793e38aca5e149a9bc9e9fc50af236"
    },
    "verdict": "pass",
    "proof_environment": "Local host Go test/lint/build runner with SQLite and Playwright Chromium/mobile-chrome; PostgreSQL unavailable because env DSN is unset."
  },
  {
    "id": "child-lifecycle",
    "attempt": 3,
    "revision": "c3e459f59b with the verified working-tree changes",
    "digest": "6b122e90f20a1e842037946033b7c8f28ada06aa485061d8f8022805ac83369f",
    "resolution": "PR fixup from CI and review: parent identity is persisted by production adapter APIs for fallback text, reasoning and accumulated text; child durable frames no longer inherit a pending successor turn; child fallback messages do not replace the root final-reply anchor; unresolved child shell start/output events are blocked without transcript mutation; shell copy helpers stay within complexity limits.",
    "observed": "The previously failing CI test TestIncrementalShellToolStartDoesNotDependOnSubscriber reproduced 5/5 failures before correction and passed 5/5 with the race detector after correction. Lifecycle fallback ownership, coalescer and adjacent controls passed; real manager-to-SQLite fallback persistence asserted parent_tool_call_id for child text, reasoning and accumulated text while turn-b stayed unchanged; backend adapter tests asserted persisted parent metadata; race-enabled orchestrator controls and native async controls passed. Build, lint and setup controls passed. PostgreSQL subtests were skipped because KANDEV_TEST_POSTGRES_DSN is unset.",
    "evidence": [
      "docs/plans/late-subagent-output/evidence/review3-child-lifecycle.txt",
      "docs/plans/late-subagent-output/evidence/review3-lifecycle-race.txt",
      "docs/plans/late-subagent-output/evidence/review3-orchestrator-race.txt",
      "docs/plans/late-subagent-output/evidence/review3-backendapp-adapter.txt",
      "docs/plans/late-subagent-output/evidence/review3-reviewer-probes-green.txt",
      "docs/plans/late-subagent-output/evidence/review3-ci-backend-failure.txt",
      "docs/plans/late-subagent-output/evidence/review3-changed-go-lint.txt",
      "docs/plans/late-subagent-output/evidence/review3-changed-go-lint-attempt1-timeout.txt",
      "docs/plans/late-subagent-output/evidence/review3-changed-go-lint-attempt2-complexity.txt",
      "docs/plans/late-subagent-output/evidence/review3-changed-go-lint-attempt3-timeout.txt",
      "docs/plans/late-subagent-output/evidence/review3-setup-checks.txt",
      "docs/plans/late-subagent-output/evidence/review3-backend-build.txt"
    ],
    "sha256": {
      "docs/plans/late-subagent-output/evidence/review3-child-lifecycle.txt": "462fb94b35c55f47933ffb985852e5be2990f789507cd1408abe3fafcc8bbe28",
      "docs/plans/late-subagent-output/evidence/review3-lifecycle-race.txt": "770e0429c8d597a37fe15d2c1c8b972c4f70c8f6b9aa45eb5b141e1f5f2fbcfa",
      "docs/plans/late-subagent-output/evidence/review3-orchestrator-race.txt": "f17f588b6e73930264e5c43b7c995e563613443a9a2b55981354db635aa3580f",
      "docs/plans/late-subagent-output/evidence/review3-backendapp-adapter.txt": "098a2963bfd3a4009618447d65fbc458080e80e83386b47f940b79ff93975df3",
      "docs/plans/late-subagent-output/evidence/review3-reviewer-probes-green.txt": "fbef91cee8bc94e658bfc029ad2dd0ce172ccb35ffdc135d634ceef66bb6d60c",
      "docs/plans/late-subagent-output/evidence/review3-ci-backend-failure.txt": "615d79ce7b4d4ca689a825d54d8356a7d6f0ececc59345c70e7f7c1429c2a7e7",
      "docs/plans/late-subagent-output/evidence/review3-changed-go-lint.txt": "3f879dd858229a09845cc9acf1180b1f0e6ecced2f2dd0caece87c23f9b3f478",
      "docs/plans/late-subagent-output/evidence/review3-changed-go-lint-attempt1-timeout.txt": "e4e5769c73f1b2556a5e8176c0fd6e8def19ef7780b4ee17c6b7f9c666eb83a7",
      "docs/plans/late-subagent-output/evidence/review3-changed-go-lint-attempt2-complexity.txt": "ddfe870cd171bc01a68d294867a30536dde3ca60d9472e9ac0fad918e5b03d0f",
      "docs/plans/late-subagent-output/evidence/review3-changed-go-lint-attempt3-timeout.txt": "e4e5769c73f1b2556a5e8176c0fd6e8def19ef7780b4ee17c6b7f9c666eb83a7",
      "docs/plans/late-subagent-output/evidence/review3-setup-checks.txt": "f40099366f30475b479dd13e7efe1132745a0ce3f775281b43619d1de9e1042d",
      "docs/plans/late-subagent-output/evidence/review3-backend-build.txt": "fb43a3689cf13b531b1d8bca05acff574a793e38aca5e149a9bc9e9fc50af236"
    },
    "verdict": "pass",
    "proof_environment": "Local host Go test runner with race detector, production adapter test, changed-Go lint and make build."
  },
  {
    "id": "ready-after-child",
    "attempt": 6,
    "revision": "c3e459f59b with the verified working-tree changes",
    "digest": "6b122e90f20a1e842037946033b7c8f28ada06aa485061d8f8022805ac83369f",
    "resolution": "Refreshed desktop and mobile late-subagent runs on the corrected tree after backend shell/fallback fixes, using explicit free port offsets 28 and 29 to avoid concurrent E2E collisions; no rendered UI code changed.",
    "observed": "Desktop Chromium passed 1/1 (16.0s) and mobile-chrome passed 1/1 (11.3s). The session stayed ready with one completed subagent card, displayed echo late-child-marker as the child marker, retained the parent response and idle composer with no queue chip, and accepted follow-up; the same single-card state persisted after reload. All four refreshed captures were visually inspected with separate simplicity and visual verdicts below.",
    "evidence": [
      "docs/plans/late-subagent-output/evidence/review3-desktop-e2e.txt",
      "docs/plans/late-subagent-output/evidence/review3-phone-e2e.txt",
      "docs/plans/late-subagent-output/evidence/review3-desktop-ready.png",
      "docs/plans/late-subagent-output/evidence/review3-desktop-reloaded.png",
      "docs/plans/late-subagent-output/evidence/review3-phone-ready.png",
      "docs/plans/late-subagent-output/evidence/review3-phone-reloaded.png",
      "docs/plans/late-subagent-output/evidence/review3-backend-build.txt",
      "docs/plans/late-subagent-output/evidence/review3-setup-checks.txt"
    ],
    "sha256": {
      "docs/plans/late-subagent-output/evidence/review3-desktop-e2e.txt": "f80f8fc9db15e2e218c060fe512c32ea965314828a6234c0ff62cb7dc2efb0ee",
      "docs/plans/late-subagent-output/evidence/review3-phone-e2e.txt": "b847a67e6af6d47925933031a8dfa3a092f9b8136ccc924137e883b171614d27",
      "docs/plans/late-subagent-output/evidence/review3-desktop-ready.png": "f60518a9fe008406d6e074a9e60498f02ee4cc10f0fc0dbc5d6dd8786b5827c0",
      "docs/plans/late-subagent-output/evidence/review3-desktop-reloaded.png": "d911c5235c47e1ce277e8e79afec0ca293b1e03bcb76d04e207ea745a2e7bffc",
      "docs/plans/late-subagent-output/evidence/review3-phone-ready.png": "84083aeb2f7efc63ddb5127498697dfb4d168d80ad6f9551235a5d35e2de3e16",
      "docs/plans/late-subagent-output/evidence/review3-phone-reloaded.png": "e9a1a7ef1ae1ab7d30b6c352d734875908d7a00df867f848a7fa1ab69b55e811",
      "docs/plans/late-subagent-output/evidence/review3-backend-build.txt": "fb43a3689cf13b531b1d8bca05acff574a793e38aca5e149a9bc9e9fc50af236",
      "docs/plans/late-subagent-output/evidence/review3-setup-checks.txt": "f40099366f30475b479dd13e7efe1132745a0ce3f775281b43619d1de9e1042d"
    },
    "verdict": "pass",
    "proof_environment": "Local host Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 against freshly built corrected backend/frontend/fixture artifacts.",
    "review": {
      "desktop/ready": {
        "capture": "docs/plans/late-subagent-output/evidence/review3-desktop-ready.png",
        "simplicity": "The ready session keeps one completed subagent card with its child marker above the parent response and leaves the existing idle composer directly available; no extra dismissal, prompt or banner appears.",
        "simplicity_verdict": "pass",
        "visual": "At 1280x720 the expanded card, child command and parent response read in order above the occupied composer; sidebar, header and terminal pane remain aligned without clipping or overlap.",
        "visual_verdict": "pass"
      },
      "desktop/reloaded": {
        "capture": "docs/plans/late-subagent-output/evidence/review3-desktop-reloaded.png",
        "simplicity": "Reload restores the same single card, child marker, parent response and idle composer without a queue chip or extra action.",
        "simplicity_verdict": "pass",
        "visual": "Layout matches the pre-reload capture at 1280x720; no duplicate card, shifted pane or obscured composer is visible.",
        "visual_verdict": "pass"
      },
      "phone/ready": {
        "capture": "docs/plans/late-subagent-output/evidence/review3-phone-ready.png",
        "simplicity": "The phone ready state shows one completed card with the child command and output above the parent response, with the existing composer fixed at the bottom and no queue chip.",
        "simplicity_verdict": "pass",
        "visual": "At the Pixel 5 viewport the long header truncates while the card status, child command and output remain legible; the bottom composer and send control stay unobscured.",
        "visual_verdict": "pass"
      },
      "phone/reloaded": {
        "capture": "docs/plans/late-subagent-output/evidence/review3-phone-reloaded.png",
        "simplicity": "Reload restores the same single card, child marker, parent response and idle composer with no extra action or queued state.",
        "simplicity_verdict": "pass",
        "visual": "The stacked phone layout keeps stable card spacing, readable child command and output, and an unobscured bottom composer after reload.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "child-origin",
    "attempt": 4,
    "revision": "c3e459f59b with the verified working-tree changes",
    "digest": "8f437bae918513d6f8e467dbe11903439485f7fe3598db5696f06713ba4003c7",
    "resolution": "Reviewer high-severity cross-turn shell mutation fixed: shell start and output now share one owner matcher. Parented frames require the resolved child turn and parent; unparented frames reject child-owned cards and explicit conflicting TurnIDs before mutation, while valid same-owner incremental updates remain allowed. Added regression coverage for unparented conflicting output/start and same-owner shell updates.",
    "observed": "The reviewer reverse_shell_test.go reproducer failed before correction (child card changed running to complete with 17 stdout bytes) and passed after correction. SQLite repository suite passed including both new unparented ownership regressions, prior shell ownership cases, scoped child controls, foreground/incremental shell callbacks, replay, protocol boundaries, root post-completion updates and canonical controls. Final changed-Go lint reported 0 issues after preserved host-load timeouts; setup checks, SQL guard, race storeconformance, frozen install and backend build passed. PostgreSQL subtests skipped because KANDEV_TEST_POSTGRES_DSN is unset.",
    "evidence": [
      "docs/plans/late-subagent-output/evidence/review4-shell-probe-red.txt",
      "docs/plans/late-subagent-output/evidence/review4-shell-probe-green.txt",
      "docs/plans/late-subagent-output/evidence/review4-child-origin.txt",
      "docs/plans/late-subagent-output/evidence/review4-prior-probes-green.txt",
      "docs/plans/late-subagent-output/evidence/review4-changed-go-lint.txt",
      "docs/plans/late-subagent-output/evidence/review4-changed-go-lint-attempt1-timeout.txt",
      "docs/plans/late-subagent-output/evidence/review4-changed-go-lint-attempt2-timeout.txt",
      "docs/plans/late-subagent-output/evidence/review4-changed-go-lint-attempt3-timeout.txt",
      "docs/plans/late-subagent-output/evidence/review4-setup-checks.txt",
      "docs/plans/late-subagent-output/evidence/review4-backend-build.txt"
    ],
    "sha256": {
      "docs/plans/late-subagent-output/evidence/review4-shell-probe-red.txt": "a7cbf847b1b18cc8a20dd0490ae91d9e13acdec3e56092dfb68ea6184840d6f6",
      "docs/plans/late-subagent-output/evidence/review4-shell-probe-green.txt": "9aadfd61450b47df8bff978174759c032bdb54e622e6be866298c1a5e49cb16c",
      "docs/plans/late-subagent-output/evidence/review4-child-origin.txt": "8649b18c07a3001687260af415858ec81de529fe8b8c788c5933000acb02bb99",
      "docs/plans/late-subagent-output/evidence/review4-prior-probes-green.txt": "27d2682b0fe0a4b0ba8258b19b05dca6c56f38332a091b087604e865dfa2704c",
      "docs/plans/late-subagent-output/evidence/review4-changed-go-lint.txt": "d8a121579514dbc586051e0e29da99c74071f9fc65ef7c16066c8a21d8e9b3c9",
      "docs/plans/late-subagent-output/evidence/review4-changed-go-lint-attempt1-timeout.txt": "e4e5769c73f1b2556a5e8176c0fd6e8def19ef7780b4ee17c6b7f9c666eb83a7",
      "docs/plans/late-subagent-output/evidence/review4-changed-go-lint-attempt2-timeout.txt": "e4e5769c73f1b2556a5e8176c0fd6e8def19ef7780b4ee17c6b7f9c666eb83a7",
      "docs/plans/late-subagent-output/evidence/review4-changed-go-lint-attempt3-timeout.txt": "a53f9bbdd93849628863d0389cc529759a7a3b3579f23181a98566e7a18f2e85",
      "docs/plans/late-subagent-output/evidence/review4-setup-checks.txt": "60c284d51aa88bb5f51ceb1785b3893a0c0327707d2a49346bba46bc09812cf3",
      "docs/plans/late-subagent-output/evidence/review4-backend-build.txt": "031765661d7d452b25a59dff1803ec4e34d4228f3e3cd6688b89a622bc2cbcf2"
    },
    "verdict": "pass",
    "proof_environment": "Local host Go test/lint/build runner with SQLite and Playwright Chromium/mobile-chrome; PostgreSQL unavailable because env DSN is unset."
  },
  {
    "id": "child-lifecycle",
    "attempt": 4,
    "revision": "c3e459f59b with the verified working-tree changes",
    "digest": "8f437bae918513d6f8e467dbe11903439485f7fe3598db5696f06713ba4003c7",
    "resolution": "Reviewer cross-turn shell mutation fix rechecked adjacent lifecycle callbacks, scoped child controls, prior reviewer probes and race-enabled orchestrator delivery controls; no additional ownership regression found.",
    "observed": "Lifecycle foreground shell callback and fallback/coalescer controls passed. Orchestrator race suite passed including manager-to-SQLite fallback persistence with active successor and native async controls. Prior reviewer probes and the new shell probe passed on the corrected tree. Build and setup controls passed. PostgreSQL subtests skipped because KANDEV_TEST_POSTGRES_DSN is unset.",
    "evidence": [
      "docs/plans/late-subagent-output/evidence/review4-lifecycle-controls.txt",
      "docs/plans/late-subagent-output/evidence/review4-orchestrator-race.txt",
      "docs/plans/late-subagent-output/evidence/review4-prior-probes-green.txt",
      "docs/plans/late-subagent-output/evidence/review4-shell-probe-green.txt",
      "docs/plans/late-subagent-output/evidence/review4-changed-go-lint.txt",
      "docs/plans/late-subagent-output/evidence/review4-setup-checks.txt",
      "docs/plans/late-subagent-output/evidence/review4-backend-build.txt"
    ],
    "sha256": {
      "docs/plans/late-subagent-output/evidence/review4-lifecycle-controls.txt": "b26e66dc0e2eec8e09cdd1f4237cdbec029b9642fdfcd16c1fcbb6e4c268914d",
      "docs/plans/late-subagent-output/evidence/review4-orchestrator-race.txt": "3f80ca8210749e11a11a6a76bfc67f0f5546afe6239a24640c4c1fb3383a0b02",
      "docs/plans/late-subagent-output/evidence/review4-prior-probes-green.txt": "27d2682b0fe0a4b0ba8258b19b05dca6c56f38332a091b087604e865dfa2704c",
      "docs/plans/late-subagent-output/evidence/review4-shell-probe-green.txt": "9aadfd61450b47df8bff978174759c032bdb54e622e6be866298c1a5e49cb16c",
      "docs/plans/late-subagent-output/evidence/review4-changed-go-lint.txt": "d8a121579514dbc586051e0e29da99c74071f9fc65ef7c16066c8a21d8e9b3c9",
      "docs/plans/late-subagent-output/evidence/review4-setup-checks.txt": "60c284d51aa88bb5f51ceb1785b3893a0c0327707d2a49346bba46bc09812cf3",
      "docs/plans/late-subagent-output/evidence/review4-backend-build.txt": "031765661d7d452b25a59dff1803ec4e34d4228f3e3cd6688b89a622bc2cbcf2"
    },
    "verdict": "pass",
    "proof_environment": "Local host Go test runner with race detector, changed-Go lint and make build."
  },
  {
    "id": "ready-after-child",
    "attempt": 7,
    "revision": "c3e459f59b with the verified working-tree changes",
    "digest": "8f437bae918513d6f8e467dbe11903439485f7fe3598db5696f06713ba4003c7",
    "resolution": "Refreshed desktop and mobile late-subagent runs and captures on the cross-turn shell ownership fix using explicit free port offsets 28 and 29; no rendered UI code changed.",
    "observed": "Desktop Chromium passed 1/1 (12.0s) and mobile-chrome passed 1/1 (11.6s). The session stayed ready with one completed subagent card, displayed echo late-child-marker as the child marker, retained the parent response and idle composer with no queue chip, and accepted follow-up; the same single-card state persisted after reload. All four refreshed captures were visually inspected with separate simplicity and visual verdicts below.",
    "evidence": [
      "docs/plans/late-subagent-output/evidence/review4-desktop-e2e.txt",
      "docs/plans/late-subagent-output/evidence/review4-phone-e2e.txt",
      "docs/plans/late-subagent-output/evidence/review4-desktop-ready.png",
      "docs/plans/late-subagent-output/evidence/review4-desktop-reloaded.png",
      "docs/plans/late-subagent-output/evidence/review4-phone-ready.png",
      "docs/plans/late-subagent-output/evidence/review4-phone-reloaded.png",
      "docs/plans/late-subagent-output/evidence/review4-backend-build.txt",
      "docs/plans/late-subagent-output/evidence/review4-setup-checks.txt"
    ],
    "sha256": {
      "docs/plans/late-subagent-output/evidence/review4-desktop-e2e.txt": "d6358ad8a7630fefdbec57cbbc4a154770a68f42030759ecdd48fd543b109b78",
      "docs/plans/late-subagent-output/evidence/review4-phone-e2e.txt": "cc05404f9d4616b450e8825e54663b24075addb6704ce0f8829585cf8b8fc57e",
      "docs/plans/late-subagent-output/evidence/review4-desktop-ready.png": "65ad642147bbf16fd84e3e859a9af6a6b3217b0ae81269fb006e727e6eb5d977",
      "docs/plans/late-subagent-output/evidence/review4-desktop-reloaded.png": "434378e90fd1e2dd9f9a48bc8e66fc83625a77bc80cf0b5a5e0a1f7076d4476f",
      "docs/plans/late-subagent-output/evidence/review4-phone-ready.png": "225b60c796a9599e112175ee789d3b437f5bc393a6f1ebbf6147c12f89c5c79b",
      "docs/plans/late-subagent-output/evidence/review4-phone-reloaded.png": "62fac34cf0d084f1fc2519221d986af047e86a114c13f76cca97768525a82fdd",
      "docs/plans/late-subagent-output/evidence/review4-backend-build.txt": "031765661d7d452b25a59dff1803ec4e34d4228f3e3cd6688b89a622bc2cbcf2",
      "docs/plans/late-subagent-output/evidence/review4-setup-checks.txt": "60c284d51aa88bb5f51ceb1785b3893a0c0327707d2a49346bba46bc09812cf3"
    },
    "verdict": "pass",
    "proof_environment": "Local host Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 against freshly built corrected backend/frontend/fixture artifacts.",
    "review": {
      "desktop/ready": {
        "capture": "docs/plans/late-subagent-output/evidence/review4-desktop-ready.png",
        "simplicity": "The ready session keeps one completed subagent card with its child marker above the parent response and leaves the existing idle composer directly available; no extra dismissal, prompt or banner appears.",
        "simplicity_verdict": "pass",
        "visual": "At 1280x720 the expanded card, child command and parent response read in order above the occupied composer; sidebar, header and terminal pane remain aligned without clipping or overlap.",
        "visual_verdict": "pass"
      },
      "desktop/reloaded": {
        "capture": "docs/plans/late-subagent-output/evidence/review4-desktop-reloaded.png",
        "simplicity": "Reload restores the same single card, child marker, parent response and idle composer without a queue chip or extra action.",
        "simplicity_verdict": "pass",
        "visual": "Layout matches the pre-reload capture at 1280x720; no duplicate card, shifted pane or obscured composer is visible.",
        "visual_verdict": "pass"
      },
      "phone/ready": {
        "capture": "docs/plans/late-subagent-output/evidence/review4-phone-ready.png",
        "simplicity": "The phone ready state shows one completed card with the child command and output above the parent response, with the existing composer fixed at the bottom and no queue chip.",
        "simplicity_verdict": "pass",
        "visual": "At the Pixel 5 viewport the long header truncates while the card status, child command and output remain legible; the bottom composer and send control stay unobscured.",
        "visual_verdict": "pass"
      },
      "phone/reloaded": {
        "capture": "docs/plans/late-subagent-output/evidence/review4-phone-reloaded.png",
        "simplicity": "Reload restores the same single card, child marker, parent response and idle composer with no extra action or queued state.",
        "simplicity_verdict": "pass",
        "visual": "The stacked phone layout keeps stable card spacing, readable child command and output, and an unobscured bottom composer after reload.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "child-origin",
    "attempt": 5,
    "revision": "c3e459f59b with the verified working-tree changes",
    "digest": "96ba04d7141c9f264fc333a1e251eac5d15db7d5b407018db3c69a69a93bb70b",
    "resolution": "CI fixture remediation: direct workspace-slot fixture launches now prepare the executor without starting the asynchronous agent process, so SQLite and temporary-directory teardown no longer races background startup or stream writes. Production child ownership projection and shell behavior are unchanged.",
    "observed": "Before the fixture correction, 2/200 race repetitions failed with TempDir RemoveAll directory-not-empty cleanup errors while background startup goroutines still used the SQLite database. After the correction, 200/200 race repetitions passed, targeted workspace-slot, maintainer and interrupted-startup tests passed, and changed-Go lint reported 0 issues. Existing child-origin projection, shell-ownership and prior reviewer probe evidence is unchanged. PostgreSQL unavailable because KANDEV_TEST_POSTGRES_DSN is unset.",
    "evidence": [
      "docs/plans/late-subagent-output/evidence/review5-ci-pg-repro-red.txt",
      "docs/plans/late-subagent-output/evidence/review5-ci-pg-repro-green.txt",
      "docs/plans/late-subagent-output/evidence/review4-child-origin.txt",
      "docs/plans/late-subagent-output/evidence/review4-shell-probe-green.txt",
      "docs/plans/late-subagent-output/evidence/review4-prior-probes-green.txt",
      "docs/plans/late-subagent-output/evidence/review5-changed-go-lint.txt"
    ],
    "sha256": {
      "docs/plans/late-subagent-output/evidence/review5-ci-pg-repro-red.txt": "3cdc0fc48e8187b680db3125853ba56056deca388092e80160dd6ed93e675962",
      "docs/plans/late-subagent-output/evidence/review5-ci-pg-repro-green.txt": "6ee68e6ec453ea3cb27b7c1b7b1d2c6673d755cb29001e1d48a8ca1aad02433e",
      "docs/plans/late-subagent-output/evidence/review4-child-origin.txt": "8649b18c07a3001687260af415858ec81de529fe8b8c788c5933000acb02bb99",
      "docs/plans/late-subagent-output/evidence/review4-shell-probe-green.txt": "9aadfd61450b47df8bff978174759c032bdb54e622e6be866298c1a5e49cb16c",
      "docs/plans/late-subagent-output/evidence/review4-prior-probes-green.txt": "27d2682b0fe0a4b0ba8258b19b05dca6c56f38332a091b087604e865dfa2704c",
      "docs/plans/late-subagent-output/evidence/review5-changed-go-lint.txt": "2f9f0b15098e0832dd46f01850dcf888f7e0b8d373c7e57aad1ea8f9b835a699"
    },
    "verdict": "pass",
    "proof_environment": "Local host Go test/lint runner with race detector and SQLite; PostgreSQL unavailable because env DSN is unset."
  },
  {
    "id": "child-lifecycle",
    "attempt": 5,
    "revision": "c3e459f59b with the verified working-tree changes",
    "digest": "96ba04d7141c9f264fc333a1e251eac5d15db7d5b407018db3c69a69a93bb70b",
    "resolution": "CI fixture remediation: direct workspace-slot fixture launches now prepare the executor without starting the asynchronous agent process, and background startup/teardown coverage remains in the dedicated background dispatch and interrupted-startup tests. Production lifecycle delivery behavior is unchanged.",
    "observed": "The failing TestWorkspaceProfileSlotsNativeSearchAndDataIsolation reproduced 2/200 failures before the correction and passed 200/200 race repetitions afterward. Targeted workspace-slot, maintainer and interrupted-startup tests passed with race detection, and changed-Go lint reported 0 issues. Existing lifecycle controls, orchestrator race controls and prior probe evidence remain unchanged. PostgreSQL unavailable because KANDEV_TEST_POSTGRES_DSN is unset.",
    "evidence": [
      "docs/plans/late-subagent-output/evidence/review5-ci-pg-repro-red.txt",
      "docs/plans/late-subagent-output/evidence/review5-ci-pg-repro-green.txt",
      "docs/plans/late-subagent-output/evidence/review5-backendapp-fixture-tests.txt",
      "docs/plans/late-subagent-output/evidence/review4-lifecycle-controls.txt",
      "docs/plans/late-subagent-output/evidence/review4-orchestrator-race.txt",
      "docs/plans/late-subagent-output/evidence/review4-prior-probes-green.txt",
      "docs/plans/late-subagent-output/evidence/review5-changed-go-lint.txt"
    ],
    "sha256": {
      "docs/plans/late-subagent-output/evidence/review5-ci-pg-repro-red.txt": "3cdc0fc48e8187b680db3125853ba56056deca388092e80160dd6ed93e675962",
      "docs/plans/late-subagent-output/evidence/review5-ci-pg-repro-green.txt": "6ee68e6ec453ea3cb27b7c1b7b1d2c6673d755cb29001e1d48a8ca1aad02433e",
      "docs/plans/late-subagent-output/evidence/review5-backendapp-fixture-tests.txt": "559264df8bfd48d379a1585a8843333d248864edbb3b023dc33b7bfa09f5d254",
      "docs/plans/late-subagent-output/evidence/review4-lifecycle-controls.txt": "b26e66dc0e2eec8e09cdd1f4237cdbec029b9642fdfcd16c1fcbb6e4c268914d",
      "docs/plans/late-subagent-output/evidence/review4-orchestrator-race.txt": "3f80ca8210749e11a11a6a76bfc67f0f5546afe6239a24640c4c1fb3383a0b02",
      "docs/plans/late-subagent-output/evidence/review4-prior-probes-green.txt": "27d2682b0fe0a4b0ba8258b19b05dca6c56f38332a091b087604e865dfa2704c",
      "docs/plans/late-subagent-output/evidence/review5-changed-go-lint.txt": "2f9f0b15098e0832dd46f01850dcf888f7e0b8d373c7e57aad1ea8f9b835a699"
    },
    "verdict": "pass",
    "proof_environment": "Local host Go test/lint runner with race detector and SQLite; PostgreSQL unavailable because env DSN is unset."
  },
  {
    "id": "ready-after-child",
    "attempt": 8,
    "revision": "c3e459f59b with the verified working-tree changes",
    "digest": "96ba04d7141c9f264fc333a1e251eac5d15db7d5b407018db3c69a69a93bb70b",
    "resolution": "Current-digest entry for the CI fixture remediation. No rendered UI code changed; reused the previously inspected desktop/mobile E2E runs and captures.",
    "observed": "Desktop Chromium passed 1/1 (12.0s) and mobile-chrome passed 1/1 (11.6s) on unchanged UI inputs; all four review4 captures were previously visually inspected with separate simplicity and visual verdicts. The fixture correction passed 200/200 race repetitions and targeted workspace-slot tests with race detection. PostgreSQL unavailable because KANDEV_TEST_POSTGRES_DSN is unset.",
    "evidence": [
      "docs/plans/late-subagent-output/evidence/review5-ci-pg-repro-green.txt",
      "docs/plans/late-subagent-output/evidence/review4-desktop-e2e.txt",
      "docs/plans/late-subagent-output/evidence/review4-phone-e2e.txt",
      "docs/plans/late-subagent-output/evidence/review4-desktop-ready.png",
      "docs/plans/late-subagent-output/evidence/review4-desktop-reloaded.png",
      "docs/plans/late-subagent-output/evidence/review4-phone-ready.png",
      "docs/plans/late-subagent-output/evidence/review4-phone-reloaded.png"
    ],
    "sha256": {
      "docs/plans/late-subagent-output/evidence/review5-ci-pg-repro-green.txt": "6ee68e6ec453ea3cb27b7c1b7b1d2c6673d755cb29001e1d48a8ca1aad02433e",
      "docs/plans/late-subagent-output/evidence/review4-desktop-e2e.txt": "d6358ad8a7630fefdbec57cbbc4a154770a68f42030759ecdd48fd543b109b78",
      "docs/plans/late-subagent-output/evidence/review4-phone-e2e.txt": "cc05404f9d4616b450e8825e54663b24075addb6704ce0f8829585cf8b8fc57e",
      "docs/plans/late-subagent-output/evidence/review4-desktop-ready.png": "65ad642147bbf16fd84e3e859a9af6a6b3217b0ae81269fb006e727e6eb5d977",
      "docs/plans/late-subagent-output/evidence/review4-desktop-reloaded.png": "434378e90fd1e2dd9f9a48bc8e66fc83625a77bc80cf0b5a5e0a1f7076d4476f",
      "docs/plans/late-subagent-output/evidence/review4-phone-ready.png": "225b60c796a9599e112175ee789d3b437f5bc393a6f1ebbf6147c12f89c5c79b",
      "docs/plans/late-subagent-output/evidence/review4-phone-reloaded.png": "62fac34cf0d084f1fc2519221d986af047e86a114c13f76cca97768525a82fdd"
    },
    "verdict": "pass",
    "proof_environment": "Local host Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 against previously built artifacts; no rendered UI code changed.",
    "review": {
      "desktop/ready": {
        "capture": "docs/plans/late-subagent-output/evidence/review4-desktop-ready.png",
        "simplicity": "The ready session keeps one completed subagent card with its child marker above the parent response and leaves the existing idle composer directly available; no extra dismissal, prompt or banner appears.",
        "simplicity_verdict": "pass",
        "visual": "At 1280x720 the expanded card, child command and parent response read in order above the occupied composer; sidebar, header and terminal pane remain aligned without clipping or overlap.",
        "visual_verdict": "pass"
      },
      "desktop/reloaded": {
        "capture": "docs/plans/late-subagent-output/evidence/review4-desktop-reloaded.png",
        "simplicity": "Reload restores the same single card, child marker, parent response and idle composer without a queue chip or extra action.",
        "simplicity_verdict": "pass",
        "visual": "Layout matches the pre-reload capture at 1280x720; no duplicate card, shifted pane or obscured composer is visible.",
        "visual_verdict": "pass"
      },
      "phone/ready": {
        "capture": "docs/plans/late-subagent-output/evidence/review4-phone-ready.png",
        "simplicity": "The phone ready state shows one completed card with the child command and output above the parent response, with the existing composer fixed at the bottom and no queue chip.",
        "simplicity_verdict": "pass",
        "visual": "At the Pixel 5 viewport the long header truncates while the card status, child command and output remain legible; the bottom composer and send control stay unobscured.",
        "visual_verdict": "pass"
      },
      "phone/reloaded": {
        "capture": "docs/plans/late-subagent-output/evidence/review4-phone-reloaded.png",
        "simplicity": "Reload restores the same single card, child marker, parent response and idle composer with no extra action or queued state.",
        "simplicity_verdict": "pass",
        "visual": "The stacked phone layout keeps stable card spacing, readable child command and output, and an unobscured bottom composer after reload.",
        "visual_verdict": "pass"
      }
    }
  }
]
```
