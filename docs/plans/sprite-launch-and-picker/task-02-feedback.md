---
id: "02-feedback"
specification_version: 1
title: "Explain a failed Sprite installation"
status: done
wave: 2
depends_on: []
finishes_after: ["01-transfer"]
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SPRITE-RUNTIME-001
  - REQ-PLATFORM-REMOTE-CONTINUITY-005
acceptance_criteria:
  - AC-PLATFORM-REMOTE-CONTINUITY-005.7
  - AC-EXECUTORS-SPRITE-RUNTIME-001.4
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
  - ../../specs/executors/system-design/sprite-runtime.md
---

# Task 02: Explain a failed Sprite installation

## Summary

Project safe stage and cause through the existing bootstrap error model into setup details. Use i18next for every locale. Keep recovery notices consistent during confirmed first preparation and after setup failure without prior delivery. Settle a persisted user turn when the asynchronous bootstrap failure status is recorded.

The deployed projection added in 6bdcabe338 requires STARTING and an attempt ID to return preparing. During upload a CREATED session can have neither an attempt nor a running row. With a remote profile, projectRecoveryConnection falls through to disconnected. The web view can accept either an untagged or a matching tagged disconnect as explicit recovery. The existing gated upload fixture uses a local executor and a stale tagged summary, which misses this path.

In projectRecoveryConnection recognize confirmed initial remote preparation before STARTING regardless of when the start ID is allocated. Require reliable lookup results and no prior attachment, recovery, cursor, history gap, missing workspace or failure. Preserve the existing STARTING identity guard and real resume warnings. Do not equate missing identity alone with freshness. Verify the actual DTO before changing web reconciliation.

A start claim can precede upload. Require current preparation evidence for CREATED, whether tagged or untagged. Exclude parked sessions, obsolete prepare_attempt markers and attempts with matching completion. Preserve STARTING guards. Update TestRemoteContinuityProjectionStartupPreparation @covers to include AC-PLATFORM-REMOTE-CONTINUITY-005.7.

Trace manager_launch through executor_execute.handleLaunchFailure and launch_failure.classifyLaunchFailure / buildLastAgentError to handleLaunchFailed. Populate safe Causes there and verify task normalization, status summary and frontend parsing. Check asynchronous bootstrap for compatibility only. Test missing prepare_result with an existing start ID using matching failure evidence, without relying on string signatures. Verify the prepare event and persisted details reject sentinel provider data.

Settle the matching launch-failed turn through the backend error termination path, verifying error_terminated and durable reply_outcome none. Test the real persisted bootstrap status with its user turn both live and after reload, alongside the no-turn preparation fixture; neither path may show a synthetic empty reply. Preserve genuine successful empty turns. Check projection and remote-continuity-view together for failed initial setup without a stream. Suppress unverified disconnect advice and its Resume, while retaining genuine incomplete-history, workspace-loss, storage-unavailable, and prior delivery evidence with one safe recovery owner.

## In scope

- First remote environment preparation through agent startup, including delayed summaries and reload.

- Persisted first launch with a helper size failure and no agent output
- Previously attached session with uncertain history

## Out of scope

Live customer retries, provider migration and changes to launch defaults.

## Acceptance

- AC-PLATFORM-REMOTE-CONTINUITY-005.7 Fresh upload shows progress only until startup or a real failure. Preserve recovery for interrupted sessions.

- AC-EXECUTORS-SPRITE-RUNTIME-001.4 The same safe installation reason survives reload; error-terminated turns do not show an empty-reply notice, genuine incomplete history remains actionable, and unverified disconnect advice is suppressed
- AC-EXECUTORS-SPRITE-RUNTIME-001.4 Existing recovery warning and safe actions remain available

## ASCII UI preview

[Full plan](plan.md#ascii-ui-preview) for AC-EXECUTORS-SPRITE-RUNTIME-001.4

### UI-03: Chat during first remote preparation

Desktop and phone share this progress panel above the disabled composer. On phone the steps wrap in scrolling history.

```text
Before: Uploading agent controller
        Kandev lost the connection ... [Details]
After:  Preparing environment ... [Hide details]
          Uploading agent controller
        [Preparing workspace...]
```

Keep progress disclosure available. No recovery banner, recovery Details or Resume during a verified fresh upload.

### UI-01: Chat after failed installation

Desktop and phone, first launch after reload. Keep the failed step visible in scrolling history. Wrap the reason on phone. Existing eligible actions remain accessible.

```text
Before: The agent finished without a reply.
After:  Environment setup failed
        Could not install agentctl on Sprites.
        [Show details]
        File size did not match.
        Some messages are missing. Check recent changes before continuing.
```

The example reason is illustrative and requires a verified size mismatch. A genuine incomplete-history warning remains visible without a duplicate Resume. An unverified history summary does not produce disconnect advice for a confirmed first-launch failure, and an error-terminated turn does not produce an empty-reply notice.

The example reason is illustrative and requires a verified size mismatch. An error-terminated turn has no empty-reply warning. A genuine incomplete-history warning remains visible; unverified disconnect advice stays suppressed.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/models/launch_errors.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/web/lib/ws/handlers/empty-turn-notice.ts",
    "apps/web/components/session/prepare-progress.tsx",
    "apps/web/components/session/prepare-progress-status.ts",
    "apps/web/components/session/prepare-progress.test.tsx",
    "apps/web/components/task/chat/composer-status-notices.tsx",
    "apps/web/components/task/chat/remote-continuity-view.ts",
    "apps/web/components/task/chat/messages/agent-error-label.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/backend/internal/orchestrator/remote_continuity_projection.go",
    "apps/backend/internal/orchestrator/remote_continuity_preparation_test.go",
    "apps/web/e2e/tests/task/remote-02-preparation.spec.ts",
    "apps/web/e2e/tests/task/mobile-remote-02-preparation.spec.ts",
    "apps/web/e2e/tests/task/remote-02-preparation-active-scenario.ts",
    "apps/web/e2e/helpers/native-resume-notice.ts",
    "apps/web/e2e/helpers/remote-continuity-interruption.ts",
    "apps/web/e2e/tests/workflow/workflow-agent-start-continuity.ts",
    "apps/web/e2e/helpers/remote-continuity.ts",
    "apps/web/components/task/chat/remote-continuity-summary.test.tsx",
    "apps/web/lib/ws/handlers/empty-turn-notice-reply-outcome.test.ts",
    "apps/web/components/task/chat/session-bootstrap-recovery-model.test.ts",
    "apps/web/components/task/chat/session-bootstrap-detail-fields.ts",
    "apps/web/components/task/chat/session-bootstrap-sprite-recovery.ts",
    "apps/web/components/task/chat/session-recovery-context.tsx",
    "apps/web/components/task/chat/session-recovery-context.test.tsx",
    "apps/web/components/task/task-chat-panel.tsx",
    "apps/web/components/task/chat/chat-input-container.tsx",
    "apps/web/components/task/chat/chat-input-container.test.tsx",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch_error_chain_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch_prepare_events_test.go",
    "apps/backend/internal/office/testharness/routes.go",
    "apps/backend/internal/agent/runtime/lifecycle/bootstrap_failure.go",
    "apps/backend/internal/orchestrator/executor/launch_failure.go",
    "apps/backend/internal/orchestrator/executor/executor_execute.go",
    "apps/backend/internal/orchestrator/executor/executor_launch_failure_classification_test.go",
    "apps/backend/internal/orchestrator/event_handlers_prepare.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/launch_failure_turn_settlement_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_remote_test.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/task/service/service_turns.go",
    "apps/backend/internal/task/repository/sqlite/reply_outcome.go",
    "apps/backend/internal/task/replyoutcome/replyoutcome.go",
    "apps/backend/internal/task/statussummary/projector_helpers.go",
    "apps/web/lib/session-last-agent-error.ts",
    "apps/web/components/task/chat/session-bootstrap-recovery-model.ts",
    "apps/web/components/task/chat/session-bootstrap-cause-labels.ts",
    "apps/web/components/task/chat/messages/agent-status.tsx",
    "apps/web/components/task/chat/message-list-footer.tsx",
    "apps/web/components/task/chat/message-list-footer.test.tsx",
    "apps/web/components/task/chat/message-list-shared.tsx",
    "apps/web/components/task/chat/message-list-shared.test.tsx",
    "apps/web/components/task/chat/last-agent-error-notice.tsx",
    "apps/web/components/task/task-page-inner.tsx",
    "apps/web/components/task/task-page-feedback.tsx",
    "apps/web/components/task/task-page-content-helpers.ts",
    "apps/web/components/task/task-page-mobile-feedback.test.ts",
    "apps/web/components/task/task-page-recovery-feedback.test.tsx",
    "apps/web/lib/active-session-recovery.ts",
    "apps/web/lib/active-session-recovery.test.ts",
    "apps/web/lib/sprite-controller-recovery.ts",
    "apps/web/components/task/chat/remote-continuity-summary.tsx",
    "apps/web/hooks/processed-turn-reply-outcomes.ts"
  ],
  "scenarios": [
    {
      "id": "initial-upload",
      "owner": "02-feedback",
      "ac": ["AC-PLATFORM-REMOTE-CONTINUITY-005.7"],
      "setup": "Remote CREATED session held at upload with an active prepare_attempt, with and without agent_start_attempt_id",
      "action": "Observe from first paint, switch tabs, reload during upload and release to success or failure",
      "expected": "Server returns preparing without recovery action. Progress stays visible without a disconnect flash until launch or a real setup failure",
      "check": "TestRemoteContinuityProjectionStartupPreparation and managed Playwright with actual backend projection, DOM observation and screenshots",
      "surfaces": [
        "desktop/upload",
        "desktop/reload",
        "phone/upload",
        "phone/reload"
      ]
    },
    {
      "id": "failed",
      "ac": ["AC-EXECUTORS-SPRITE-RUNTIME-001.4"],
      "owner": "02-feedback",
      "setup": "A fake provider fails controller upload at the real CreateInstance boundary; separate fresh CREATED preparation fixtures carry a digest failure with and without prepare_result; a first-start agent initialization failure follows a persisted user prompt",
      "action": "Classify and persist the upload failure, reload both no-turn preparation variants, then observe the real bootstrap status and its user turn settle live and after reload",
      "expected": "Size and digest causes stay distinct and actionable. Neither no-turn nor persisted-turn failures show a synthetic empty reply. A genuine incomplete-history warning remains visible without a duplicate Resume, setup recovery remains visible below the phone header, and unverified disconnect advice stays suppressed",
      "check": "TestSpritesCreateInstanceClassifiesControllerUploadFailure verifies safe causes, failed step, event and prepare_result; TestSpriteSetupFailure verifies durable cause projection; TestHandleLaunchFailedCompletesActiveBootstrapTurnWithoutEmptyReply and the real first-start Playwright flow verify one persisted bootstrap status, a completed error_terminated turn with reply_outcome none, one setup recovery card and no empty-reply notice live and after reload; desktop and phone Playwright check both no-turn prepare_result variants and phone bounding boxes verify header clearance",
      "surfaces": ["desktop/details", "phone/details"]
    },
    {
      "id": "interrupted",
      "ac": ["AC-EXECUTORS-SPRITE-RUNTIME-001.4"],
      "owner": "02-feedback",
      "setup": "Previously attached remote session with a prompt confirmed in the mock ACP trace while its delivery submission is dispatching",
      "action": "Stop the local AgentCtl runtime child while the prompt is in flight, then reload and exercise delayed native resume",
      "expected": "The submission settles to interrupted_unknown and the open recovery block points to that prompt. The genuine warning, Resume and details survive reload and delayed native resume without resending the prompt",
      "check": "Desktop and phone Playwright confirm the prompt is observed by mock ACP and remains dispatching before stopping the runtime, then verify the persisted submission, matching recovery block, warning and safe actions after reload; the test checks that prompt delivery is not repeated",
      "surfaces": ["desktop/interrupted", "phone/interrupted"]
    },
    {
      "id": "parked",
      "ac": ["AC-PLATFORM-REMOTE-CONTINUITY-005.7"],
      "owner": "02-feedback",
      "setup": "Unstarted remote CREATED session and variants with stale markers or failed lookups",
      "action": "Read the backend summary before any active launch",
      "expected": "No false preparing state or inference of attachment from a reservation",
      "check": "TestRemoteContinuityProjectionStartupPreparation asserts negative cases",
      "surfaces": []
    }
  ]
}
```

## Verification

- AC-PLATFORM-REMOTE-CONTINUITY-005.7 Use the isolated Playwright backend and existing remote-continuity.ts database fixture pattern to seed a Sprite profile, session-owned active preparation marker and held upload step with no running row. Keep the fixture in CREATED until the test releases it by advancing the persisted state. Exercise tagged and untagged variants. Read the actual server summary through the task API before and after reload. Never inject the expected summary. This tests projection, not provider I/O. Verify parked, stale marker and unknown lookup cases through the Go test. Observe the active chat from first render through tab switch and reload, recording any transient warning before success or failure. Capture the summary and desktop and phone screenshots. Include a saved-stream interruption and a failed lookup as negative controls. Run the new case outside the optional local overlay skip. A skipped case or missing summary fails verification.

- AC-EXECUTORS-SPRITE-RUNTIME-001.4 Use the fake provider at the actual CreateInstance boundary to cover size, digest, probe, cleanup, and unknown upload failures. Then reload the separate no-turn failed-preparation variants and check the same safe reason. The real first-start initialization failure persists one bootstrap status on the user turn; verify completed_at, error_terminated, reply_outcome none, one setup recovery card, and no empty-reply notice live and after reload. Suppress only unverified disconnect advice. Managed Playwright checks visible text and no raw provider payload.
- AC-EXECUTORS-SPRITE-RUNTIME-001.4 On phone, the page-level setup recovery card clears the sticky task header for both failed `prepare_result` variants. Assert the card and header bounding boxes in the managed Playwright scenario.
- AC-EXECUTORS-SPRITE-RUNTIME-001.4 Previously attached session with uncertain history. Wait until mock ACP has received the prompt and the persisted submission is dispatching, stop the AgentCtl runtime child, and reload. Verify the interrupted submission and recovery block match, and the warning, Resume and details remain available on desktop and phone without replaying the prompt, including through delayed native resume.

Capture the pre-fix failure and passing output with attempt counts or screenshots for every listed surface. The first scenario is highest risk. Verify it through the actual boundary to catch a false success.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator/executor -run '^TestSpriteSetupFailure$' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run '^TestRemoteContinuityProjectionStartupPreparation$' -count=1)
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/remote-02-preparation.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-remote-02-preparation.spec.ts
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/manager_launch.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_launch_error_chain_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_launch_prepare_events_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/bootstrap_failure.go`
- `apps/backend/internal/orchestrator/executor/launch_failure.go`
- `apps/backend/internal/orchestrator/executor/executor_execute.go`
- `apps/backend/internal/orchestrator/executor/executor_launch_failure_classification_test.go`
- `apps/backend/internal/orchestrator/event_handlers_prepare.go`
- `apps/backend/internal/orchestrator/service.go`
- `apps/backend/internal/task/service/service_turns.go`
- `apps/backend/internal/task/repository/sqlite/reply_outcome.go`
- `apps/backend/internal/task/replyoutcome/replyoutcome.go`
- `apps/backend/internal/task/statussummary/projector_helpers.go`
- `apps/web/lib/session-last-agent-error.ts`
- `apps/web/components/task/chat/session-bootstrap-recovery-model.ts`
- `apps/web/components/task/chat/session-bootstrap-cause-labels.ts`
- `apps/web/components/session/prepare-progress-status.ts`
- `apps/web/components/task/chat/messages/agent-status.tsx`
- `apps/web/components/task/chat/remote-continuity-summary.tsx`
- `apps/web/hooks/processed-turn-reply-outcomes.ts`

- `apps/backend/internal/orchestrator/remote_continuity_projection.go`
- `apps/backend/internal/orchestrator/remote_continuity_preparation_test.go`
- `apps/web/e2e/tests/task/remote-02-preparation.spec.ts`
- `apps/web/e2e/tests/task/mobile-remote-02-preparation.spec.ts`
- `apps/web/e2e/tests/workflow/workflow-agent-start-continuity.ts`
- `apps/web/e2e/helpers/remote-continuity.ts`
- `apps/web/components/task/chat/remote-continuity-summary.test.tsx`

- `apps/backend/internal/task/models/launch_errors.go`
- `apps/backend/internal/orchestrator/event_handlers_agent.go`
- `apps/web/lib/ws/handlers/empty-turn-notice.ts`
- `apps/web/components/session/prepare-progress.tsx`
- `apps/web/components/task/chat/composer-status-notices.tsx`
- `apps/web/components/task/chat/remote-continuity-view.ts`
- `apps/web/components/task/chat/messages/agent-error-label.ts`
- `apps/web/src/locales/en/task.json`
- `apps/web/src/locales/fr/task.json`
- `apps/web/src/locales/ja/task.json`
- `apps/web/src/locales/ko/task.json`
- `apps/web/src/locales/pseudo/task.json`
- `apps/web/src/locales/pt-pt/task.json`
- `apps/web/src/locales/zh-cn/task.json`
- `apps/web/src/locales/zh-hk/task.json`
- `apps/web/src/locales/zh-tw/task.json`
- `apps/web/e2e/tests/chat/sprite-install.spec.ts`
- `apps/web/e2e/tests/chat/mobile-sprite-install.spec.ts`

## Dependencies

AC-PLATFORM-REMOTE-CONTINUITY-005.7 is independent. AC-EXECUTORS-SPRITE-RUNTIME-001.4 needs the safe cause from 01-transfer for failure integration.

## Risks

A stale marker can mislabel a parked session. A blanket guard can hide an interruption or a later failed attempt. Verify ownership across retries, including delayed progress after failure.

## Parallelism

sequential

## Inputs

See the linked design and AC-EXECUTORS-SPRITE-RUNTIME-001.4. Extend existing fixtures before adding new ones.

## Results

```json
[
  {
    "id": "initial-upload",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "f275d3d6596e2cfad6316329a7013650f4fa22271fcae5353180132cb3a9f3f1",
    "observed": "The desktop and phone cases read the real server projection for tagged and untagged CREATED preparations, observed the state from first paint, switched tabs and reloaded while upload was held. Preparation progress remained visible without a disconnect warning or recovery action through reload; provider upload tests were skipped because the controlled Sprite gate is not configured.",
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/kandev-run.go-test.tSLjIAvI.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/e2e.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/e2e.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-initial-upload-tagged-chromium.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-initial-upload-tagged-chromium-reload.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-initial-upload-untagged-chromium.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-initial-upload-untagged-chromium-reload.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-initial-upload-tagged-mobile-chrome.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-initial-upload-tagged-mobile-chrome-reload.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-initial-upload-untagged-mobile-chrome.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-initial-upload-untagged-mobile-chrome-reload.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/kandev-run.go-test.tSLjIAvI.log": "e7d21e18ffed391282de0f4985eb7d4bfddb5eb16bfc1b2d18b06acf336b80d9",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/e2e.log": "caa4bbc443db8dfe5e4377d7953bafb2e6b322d1bd364d20d858635ca5afffb8",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/e2e.log": "33f6f389768eed061e071bf3b19d68644bb4a85be2b78d38833901326ea033b5",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-initial-upload-tagged-chromium.png": "b202138368e0ea66b49b01eec77a7ff282abd40b891b52a02dcf808277ac11e8",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-initial-upload-tagged-chromium-reload.png": "89d59d2b48ce789124d30933136cabfbb41b290269e377e0fdc626b74d29b2bb",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-initial-upload-untagged-chromium.png": "7da3fa0f5a4e011806983a6894184afbd5a56105f5f11c71bd8c608def4adb0b",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-initial-upload-untagged-chromium-reload.png": "5df81f32d9470dc77d07a4a543f15659a8d5d8e6040a3eec4d557e6333a8020f",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-initial-upload-tagged-mobile-chrome.png": "0b36dd3095d7799573a96660e2f6441fe7894a1302d5ed1706cf846c2413635d",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-initial-upload-tagged-mobile-chrome-reload.png": "3ab2691cc7829d1f726cedda9797bdd3995ddaf532d82a893e8041741110bd2f",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-initial-upload-untagged-mobile-chrome.png": "1e9256c4fd306a9780f340bd5415cf8e3150718fa3de654b4c778879b559dba3",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-initial-upload-untagged-mobile-chrome-reload.png": "7618f8f6e5f8b4a94907236a91d0ac79c12b86e46f1555932bcf5cf86cd84a22"
    },
    "verdict": "pass"
  },
  {
    "id": "failed",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "f275d3d6596e2cfad6316329a7013650f4fa22271fcae5353180132cb3a9f3f1",
    "observed": "The typed Sprite setup failure maps to one safe start cause and retains its installation detail without a provider diagnostic sentinel. Desktop and phone launch-failure E2E cases preserve visible failure and eligible recovery actions with no raw provider output or empty-turn history warning.",
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/kandev-run.go-test.tSLjIAvI.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/e2e.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/e2e.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-first-start-failure-chromium-failed.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-first-start-failure-mobile-chrome-failed.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/kandev-run.go-test.tSLjIAvI.log": "e7d21e18ffed391282de0f4985eb7d4bfddb5eb16bfc1b2d18b06acf336b80d9",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/e2e.log": "caa4bbc443db8dfe5e4377d7953bafb2e6b322d1bd364d20d858635ca5afffb8",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/e2e.log": "33f6f389768eed061e071bf3b19d68644bb4a85be2b78d38833901326ea033b5",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-first-start-failure-chromium-failed.png": "4e78b6b606214e130a7fbff133833c73f1d352edef79dfbbdc4012c38e302444",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-first-start-failure-mobile-chrome-failed.png": "d41defa44bc22fbb84a57a498cbdd577fcea2edb73275d943342e6df53f7f41b"
    },
    "verdict": "pass"
  },
  {
    "id": "interrupted",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "f275d3d6596e2cfad6316329a7013650f4fa22271fcae5353180132cb3a9f3f1",
    "observed": "A previously attached remote session with uncertain delivery remains recoverable after reload on desktop and phone. Existing recovery controls stay available while the new initial-upload path suppresses only its false warning.",
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/e2e.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/e2e.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-interruption-resume-reload-chromium.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-interruption-resume-reload-mobile-chrome.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/e2e.log": "caa4bbc443db8dfe5e4377d7953bafb2e6b322d1bd364d20d858635ca5afffb8",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/e2e.log": "33f6f389768eed061e071bf3b19d68644bb4a85be2b78d38833901326ea033b5",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-interruption-resume-reload-chromium.png": "053741029a9cafb888db8bb548d2ecb590ee1dd278944dc68e145604b9e5111b",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-interruption-resume-reload-mobile-chrome.png": "ffefbec8ddbc0cfe4788898385e0927a8e6bc3469e9d6ba8e16c1bc46b27192c"
    },
    "verdict": "pass"
  },
  {
    "id": "parked",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "f275d3d6596e2cfad6316329a7013650f4fa22271fcae5353180132cb3a9f3f1",
    "observed": "Projection tests kept unstarted, parked, stale-marker, failed-lookup and prior-history cases out of initial preparation. A reservation or missing identity alone did not infer attachment.",
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/kandev-run.go-test.tSLjIAvI.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/kandev-run.go-test.tSLjIAvI.log": "e7d21e18ffed391282de0f4985eb7d4bfddb5eb16bfc1b2d18b06acf336b80d9"
    },
    "verdict": "pass"
  },
  {
    "id": "initial-upload",
    "attempt": 2,
    "revision": "1877a532ec27463b6ebcd91de91d6f06bd456db4",
    "digest": "b835826feae47f4575e0607c5a0760b6eb79cc44a851e41d10dfeae698afba6c",
    "observed": "The active CREATED projection stayed preparing for tagged and untagged first uploads on desktop and phone. The false disconnect warning stayed absent through reload.",
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/kandev-run.go-test.tSLjIAvI.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/e2e.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/e2e.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-initial-upload-tagged-chromium.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-initial-upload-tagged-chromium-reload.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-initial-upload-untagged-chromium.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-initial-upload-untagged-chromium-reload.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-initial-upload-tagged-mobile-chrome.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-initial-upload-tagged-mobile-chrome-reload.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-initial-upload-untagged-mobile-chrome.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-initial-upload-untagged-mobile-chrome-reload.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/go-remote-continuity-projection.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-remote02-desktop.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-remote02-phone.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-pr-capture-desktop.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-pr-capture-phone.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/pr-assets-final/remote-02-preparation--remote-initial-upload-untagged-chromium.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/pr-assets-final/remote-02-preparation--remote-initial-upload-untagged-chromium-reload.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/pr-assets-final/mobile-remote-02-preparation--remote-initial-upload-untagged-mobile-chrome.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/pr-assets-final/mobile-remote-02-preparation--remote-initial-upload-untagged-mobile-chrome-reload.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/e2e.log": "caa4bbc443db8dfe5e4377d7953bafb2e6b322d1bd364d20d858635ca5afffb8",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-initial-upload-tagged-chromium-reload.png": "89d59d2b48ce789124d30933136cabfbb41b290269e377e0fdc626b74d29b2bb",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-initial-upload-tagged-chromium.png": "b202138368e0ea66b49b01eec77a7ff282abd40b891b52a02dcf808277ac11e8",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-initial-upload-untagged-chromium-reload.png": "5df81f32d9470dc77d07a4a543f15659a8d5d8e6040a3eec4d557e6333a8020f",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-initial-upload-untagged-chromium.png": "7da3fa0f5a4e011806983a6894184afbd5a56105f5f11c71bd8c608def4adb0b",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/e2e.log": "33f6f389768eed061e071bf3b19d68644bb4a85be2b78d38833901326ea033b5",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-initial-upload-tagged-mobile-chrome-reload.png": "3ab2691cc7829d1f726cedda9797bdd3995ddaf532d82a893e8041741110bd2f",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-initial-upload-tagged-mobile-chrome.png": "0b36dd3095d7799573a96660e2f6441fe7894a1302d5ed1706cf846c2413635d",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-initial-upload-untagged-mobile-chrome-reload.png": "7618f8f6e5f8b4a94907236a91d0ac79c12b86e46f1555932bcf5cf86cd84a22",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-initial-upload-untagged-mobile-chrome.png": "1e9256c4fd306a9780f340bd5415cf8e3150718fa3de654b4c778879b559dba3",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/kandev-run.go-test.tSLjIAvI.log": "e7d21e18ffed391282de0f4985eb7d4bfddb5eb16bfc1b2d18b06acf336b80d9",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-pr-capture-desktop.log": "af87bd479f0e6ca0136ea21ec10c63b8cad9ac89276027b0d9b998ace450bc34",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-pr-capture-phone.log": "1358adc83ecaaa759736baa663cefc9561a53d8c42fd64d9a68013fdef04d62e",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-remote02-desktop.log": "a6b454a0f73ab63eb7d342589bdef9f758c6f14d387c600770a8222b3b59f3f4",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-remote02-phone.log": "796073259cd53177054b8d48be4bcac333735370ad81d953fb7e7616fe58bda0",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/go-remote-continuity-projection.log": "5d0a4b52378cf5b121ca41dc51fad3860f72c26e37bb4c16963d263aefabd2c3",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/pr-assets-final/mobile-remote-02-preparation--remote-initial-upload-untagged-mobile-chrome-reload.png": "2cb94afb735233a36f48881cbb149c7c4d51847c11b6d94cea84ea2542422940",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/pr-assets-final/mobile-remote-02-preparation--remote-initial-upload-untagged-mobile-chrome.png": "3b1a1139cd4dbabe1ef4e5e3da036cd286895e39e9b5b6f064fb234aec8b5087",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/pr-assets-final/remote-02-preparation--remote-initial-upload-untagged-chromium-reload.png": "ac90b0b6ff6f0e38517dd8703ccc8be160780619ad1bd160207815a6cff9e64e",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/pr-assets-final/remote-02-preparation--remote-initial-upload-untagged-chromium.png": "7d8a242e40668ccc538ed4adfe24473c3f661980eb74a0c90774f404db4f3ecb"
    },
    "verdict": "pass",
    "resolution": "Refreshed after rebasing onto origin/main e60a71ab. The projection and initial-upload checks passed on both viewports. The two provider-backed transport cases remain skipped because the controlled upload gate is unavailable."
  },
  {
    "id": "failed",
    "attempt": 2,
    "revision": "1877a532ec27463b6ebcd91de91d6f06bd456db4",
    "digest": "b835826feae47f4575e0607c5a0760b6eb79cc44a851e41d10dfeae698afba6c",
    "observed": "TestSpriteSetupFailure and the desktop and phone launch-failure E2E cases passed on the updated base. The saved setup reason and recovery controls remained visible without raw provider output.",
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/kandev-run.go-test.tSLjIAvI.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/e2e.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/e2e.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-first-start-failure-chromium-failed.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-first-start-failure-mobile-chrome-failed.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/go-sprite-setup-failure.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-remote02-desktop.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-remote02-phone.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/e2e.log": "caa4bbc443db8dfe5e4377d7953bafb2e6b322d1bd364d20d858635ca5afffb8",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-first-start-failure-chromium-failed.png": "4e78b6b606214e130a7fbff133833c73f1d352edef79dfbbdc4012c38e302444",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/e2e.log": "33f6f389768eed061e071bf3b19d68644bb4a85be2b78d38833901326ea033b5",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-first-start-failure-mobile-chrome-failed.png": "d41defa44bc22fbb84a57a498cbdd577fcea2edb73275d943342e6df53f7f41b",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/kandev-run.go-test.tSLjIAvI.log": "e7d21e18ffed391282de0f4985eb7d4bfddb5eb16bfc1b2d18b06acf336b80d9",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-remote02-desktop.log": "a6b454a0f73ab63eb7d342589bdef9f758c6f14d387c600770a8222b3b59f3f4",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-remote02-phone.log": "796073259cd53177054b8d48be4bcac333735370ad81d953fb7e7616fe58bda0",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/go-sprite-setup-failure.log": "92d2ad5ba4bf2e3d6e1061eb56e29b13e2a0b1668ac568ab530cab640990f741"
    },
    "verdict": "pass",
    "resolution": "Refreshed the failure checks after rebasing. The desktop suite also had an unrelated transient interruption-fixture failure, recorded under interrupted; the failure case itself passed on desktop and phone."
  },
  {
    "id": "interrupted",
    "attempt": 2,
    "revision": "1877a532ec27463b6ebcd91de91d6f06bd456db4",
    "digest": "b835826feae47f4575e0607c5a0760b6eb79cc44a851e41d10dfeae698afba6c",
    "observed": "The phone recovery case passed after reload. The first desktop full-suite run saw a completed submission before the recovery fixture observed interruption; the isolated desktop retry passed and kept recovery details and Resume available.",
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/e2e.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/e2e.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-interruption-resume-reload-chromium.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-interruption-resume-reload-mobile-chrome.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-remote02-desktop.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-remote02-interrupted-desktop-retry.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-remote02-phone.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/e2e.log": "caa4bbc443db8dfe5e4377d7953bafb2e6b322d1bd364d20d858635ca5afffb8",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-interruption-resume-reload-chromium.png": "053741029a9cafb888db8bb548d2ecb590ee1dd278944dc68e145604b9e5111b",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/e2e.log": "33f6f389768eed061e071bf3b19d68644bb4a85be2b78d38833901326ea033b5",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-interruption-resume-reload-mobile-chrome.png": "ffefbec8ddbc0cfe4788898385e0927a8e6bc3469e9d6ba8e16c1bc46b27192c",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-remote02-desktop.log": "a6b454a0f73ab63eb7d342589bdef9f758c6f14d387c600770a8222b3b59f3f4",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-remote02-interrupted-desktop-retry.log": "b7c692066be11643d4b9c2a4348640c0a6e9b14dffb738cbf2c53d4bd7df85db",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-remote02-phone.log": "796073259cd53177054b8d48be4bcac333735370ad81d953fb7e7616fe58bda0"
    },
    "verdict": "pass",
    "resolution": "Refreshed after the base rebase. The initial desktop full-suite failure was transient and confined to interruption setup; the exact desktop case passed on retry and the full phone suite passed. No implementation change was needed."
  },
  {
    "id": "parked",
    "attempt": 2,
    "revision": "1877a532ec27463b6ebcd91de91d6f06bd456db4",
    "digest": "b835826feae47f4575e0607c5a0760b6eb79cc44a851e41d10dfeae698afba6c",
    "observed": "The updated projection test passed and kept unstarted, stale-marker, failed-lookup, and prior-history cases outside active preparation.",
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/kandev-run.go-test.tSLjIAvI.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/go-remote-continuity-projection.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/kandev-run.go-test.tSLjIAvI.log": "e7d21e18ffed391282de0f4985eb7d4bfddb5eb16bfc1b2d18b06acf336b80d9",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/go-remote-continuity-projection.log": "5d0a4b52378cf5b121ca41dc51fad3860f72c26e37bb4c16963d263aefabd2c3"
    },
    "verdict": "pass",
    "resolution": "Re-ran the projection test because the prior task digest no longer matched the updated base."
  },
  {
    "id": "initial-upload",
    "attempt": 3,
    "revision": "d209111caf69701cc34bf0a6c6de77618611e222 + working tree",
    "digest": "c67f390218cd04aee4f378cf626076a74ff717f471c9dc3bcd3f95dc0a61ad0a",
    "observed": "The backend projection regression and desktop/phone Playwright runs passed for tagged and untagged CREATED remote preparation across tab switch and reload, with no transient disconnect warning. Both runs also checked fresh failed setup with and without persisted prepare_result.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/desktop-failed-with-result.png",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/desktop-failed-without-result.png",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/desktop-fresh-failure.log",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/go-continuity-projection.log",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/phone-failed-with-result.png",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/phone-failed-without-result.png",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/phone-fresh-failure.log",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/pr-assets-desktop/remote-02-preparation--remote-initial-upload-untagged-chromium-reload.png",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/pr-assets-desktop/remote-02-preparation--remote-initial-upload-untagged-chromium.png",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/pr-assets-phone/mobile-remote-02-preparation--remote-initial-upload-untagged-mobile-chrome-reload.png",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/pr-assets-phone/mobile-remote-02-preparation--remote-initial-upload-untagged-mobile-chrome.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/desktop-failed-with-result.png": "6f268dd239647a1c43d1ae30d64b368dc8de0e485156c6b5e65107201ccc96cd",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/desktop-failed-without-result.png": "f157385fbc6fe43dddff9b90e35a8ac3688ad9842d45f5254991898844a1218c",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/desktop-fresh-failure.log": "d2cb03b06a2ad68a05c26e06437d6b9da31d21925418b0e291651e5dedf27548",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/go-continuity-projection.log": "e7d21e18ffed391282de0f4985eb7d4bfddb5eb16bfc1b2d18b06acf336b80d9",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/phone-failed-with-result.png": "629f10b585c8b620beb2b1402567a673ec28ed6d66b14ffd46be4559dfbf2b8d",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/phone-failed-without-result.png": "b126d83dac87769d335a1c901a5e2ec7416d6bbf236ffd8a97ba75a500f309a2",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/phone-fresh-failure.log": "b1ff38bba10c2e5004cd32a631857873e63d36e46d024bf185e6f847b953c291",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/pr-assets-desktop/remote-02-preparation--remote-initial-upload-untagged-chromium-reload.png": "554a21df3c3fafa513b3b6ca36e0698ee0679e8e41d283c4525a95ed370baacb",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/pr-assets-desktop/remote-02-preparation--remote-initial-upload-untagged-chromium.png": "806bceb727d80a4ffca8348a15d7c4cd3b1e17de9e50bb40fef9ebecfa36bbb0",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/pr-assets-phone/mobile-remote-02-preparation--remote-initial-upload-untagged-mobile-chrome-reload.png": "2b192b62c52880d6ba233858c28d159bfd11e3df1c157a94a01cdf302467f32a",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/pr-assets-phone/mobile-remote-02-preparation--remote-initial-upload-untagged-mobile-chrome.png": "5323d0656154e0a37ee1dbf0a27c416a1963b0bd53940562f82e395a2fb6d34c"
    },
    "verdict": "pass",
    "resolution": "The UI upload fixtures seed controller state in the local database; they do not call a live Sprite provider."
  },
  {
    "id": "failed",
    "attempt": 3,
    "revision": "d209111caf69701cc34bf0a6c6de77618611e222 + working tree",
    "digest": "c67f390218cd04aee4f378cf626076a74ff717f471c9dc3bcd3f95dc0a61ad0a",
    "observed": "The fake provider CreateInstance boundary tests distinguish exit 36 size mismatch from 37 digest mismatch, plus probe, cleanup and unknown errors; normalized cause, failed step, event and prepare_result stay safe. The durable failure test passed. Desktop and phone reload variants have no messages or turns, show one actionable setup recovery, and suppress duplicate disconnect/history warnings.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/desktop-failed-with-result.png",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/desktop-failed-without-result.png",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/desktop-fresh-failure.log",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/go-focused-tests.log",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/phone-failed-with-result.png",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/phone-failed-without-result.png",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/phone-fresh-failure.log",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/pr-assets-desktop/remote-02-preparation--remote-initial-upload-failed-with-result-chromium.png",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/pr-assets-desktop/remote-02-preparation--remote-initial-upload-failed-without-result-chromium.png",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/pr-assets-phone/mobile-remote-02-preparation--remote-initial-upload-failed-with-result-mobile-chrome.png",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/pr-assets-phone/mobile-remote-02-preparation--remote-initial-upload-failed-without-result-mobile-chrome.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/desktop-failed-with-result.png": "6f268dd239647a1c43d1ae30d64b368dc8de0e485156c6b5e65107201ccc96cd",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/desktop-failed-without-result.png": "f157385fbc6fe43dddff9b90e35a8ac3688ad9842d45f5254991898844a1218c",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/desktop-fresh-failure.log": "d2cb03b06a2ad68a05c26e06437d6b9da31d21925418b0e291651e5dedf27548",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/go-focused-tests.log": "a3b28f8c7c5aa2d4eb2a8e9086c9564bd0649efb51a34cd6d020b155936641e2",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/phone-failed-with-result.png": "629f10b585c8b620beb2b1402567a673ec28ed6d66b14ffd46be4559dfbf2b8d",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/phone-failed-without-result.png": "b126d83dac87769d335a1c901a5e2ec7416d6bbf236ffd8a97ba75a500f309a2",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/phone-fresh-failure.log": "b1ff38bba10c2e5004cd32a631857873e63d36e46d024bf185e6f847b953c291",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/pr-assets-desktop/remote-02-preparation--remote-initial-upload-failed-with-result-chromium.png": "5373abceb2c9a2e565f6941e51fbf81375200e198e8c9926f0b9b59746f16863",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/pr-assets-desktop/remote-02-preparation--remote-initial-upload-failed-without-result-chromium.png": "2d71c6912c9f557cf41b12963ed8516e0942f72576d725e6605ae2e6fcba5b92",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/pr-assets-phone/mobile-remote-02-preparation--remote-initial-upload-failed-with-result-mobile-chrome.png": "cb98b5a4127bb7b4095d1d438a7ee4aec67af11e9d24def48d460a3b3259f71b",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/pr-assets-phone/mobile-remote-02-preparation--remote-initial-upload-failed-without-result-mobile-chrome.png": "33840c9f4a6bc817b245fd241ac5fc9a09320925b8151dae7a341b3daae9586a"
    },
    "verdict": "pass",
    "resolution": "The provider and database failure fixtures are controlled local simulations; no live provider confirmation is available."
  },
  {
    "id": "interrupted",
    "attempt": 3,
    "revision": "d209111caf69701cc34bf0a6c6de77618611e222 + working tree",
    "digest": "c67f390218cd04aee4f378cf626076a74ff717f471c9dc3bcd3f95dc0a61ad0a",
    "observed": "Desktop and phone browser regressions kept the genuine transport interruption warning and safe recovery controls, and kept the real agent initialization error on its normal path while the fresh Sprite setup owner suppresses only duplicate surfaces.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/desktop-interrupted.png",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/desktop-preserved-errors.log",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/phone-interrupted.png",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/phone-preserved-errors.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/desktop-interrupted.png": "053741029a9cafb888db8bb548d2ecb590ee1dd278944dc68e145604b9e5111b",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/desktop-preserved-errors.log": "636ca80410af095de29b28644e98ccd841117ff95da0aff77975e5fb1b15b944",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/phone-interrupted.png": "ffefbec8ddbc0cfe4788898385e0927a8e6bc3469e9d6ba8e16c1bc46b27192c",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/phone-preserved-errors.log": "e87ba65a2c027e083d93615dfd8ff5bd5487458b6b922976a23789afafdabaec"
    },
    "verdict": "pass",
    "resolution": "The startup recovery owner is restricted to typed fresh Sprite controller failures; genuine interruption and initialization error paths remain on the existing recovery UI."
  },
  {
    "id": "parked",
    "attempt": 3,
    "revision": "d209111caf69701cc34bf0a6c6de77618611e222 + working tree",
    "digest": "c67f390218cd04aee4f378cf626076a74ff717f471c9dc3bcd3f95dc0a61ad0a",
    "observed": "The projection regression asserts that parked or unstarted remote CREATED sessions, stale markers and failed lookups do not imply active preparation or attachment.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/go-continuity-projection.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/go-continuity-projection.log": "e7d21e18ffed391282de0f4985eb7d4bfddb5eb16bfc1b2d18b06acf336b80d9"
    },
    "verdict": "pass",
    "resolution": "The preparation projection still requires current preparation evidence and reliable lookup results, so stale, parked and unknown states do not imply attachment."
  },
  {
    "id": "initial-upload",
    "attempt": 4,
    "revision": "b20af048d003ac577e8837d588d3b6940eaf4dca + working tree",
    "digest": "6cb651dfdfac187be380c65086858ce26831ea7b9788efbaff171b66393cf954",
    "observed": "Desktop and phone specs each passed 7 with 2 provider-gated skips. Tagged and untagged CREATED preparations stayed active through reload. No live provider proof is available.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p2-phone-header/kandev-run.e2e.PJjI1Q0Q.log",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p2-phone-header/kandev-run.e2e.2KWewuGH.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/pr-assets-desktop/remote-02-preparation--remote-initial-upload-untagged-chromium-reload.png": "554a21df3c3fafa513b3b6ca36e0698ee0679e8e41d283c4525a95ed370baacb",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/pr-assets-desktop/remote-02-preparation--remote-initial-upload-untagged-chromium.png": "806bceb727d80a4ffca8348a15d7c4cd3b1e17de9e50bb40fef9ebecfa36bbb0",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/pr-assets-phone/mobile-remote-02-preparation--remote-initial-upload-untagged-mobile-chrome-reload.png": "2b192b62c52880d6ba233858c28d159bfd11e3df1c157a94a01cdf302467f32a",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/pr-assets-phone/mobile-remote-02-preparation--remote-initial-upload-untagged-mobile-chrome.png": "5323d0656154e0a37ee1dbf0a27c416a1963b0bd53940562f82e395a2fb6d34c",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p2-phone-header/kandev-run.e2e.2KWewuGH.log": "7f177d9d6989aaa57b8bbecfd3441efe362c19fce58730e49bbc9a6f19efa545",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p2-phone-header/kandev-run.e2e.PJjI1Q0Q.log": "0b05defb624997567c9bf50919d234e26fd63cbe5d4a07133a4e6388d9c41943"
    },
    "verdict": "pass",
    "resolution": "Refreshed both responsive specs after the recovery-card visibility input changed."
  },
  {
    "id": "failed",
    "attempt": 4,
    "revision": "b20af048d003ac577e8837d588d3b6940eaf4dca + working tree",
    "digest": "6cb651dfdfac187be380c65086858ce26831ea7b9788efbaff171b66393cf954",
    "observed": "CreateInstance classification, durable projection, and remote-continuity projection passed. Both responsive specs passed both persisted-result variants. Phone geometry confirmed the setup card clears the sticky header for both; no messages, turns, disconnect warning, or duplicate Resume appeared.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p2-phone-header/kandev-run.backend-test.6RYnpOaB.log",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p2-phone-header/kandev-run.web-test.j18R2apf.log",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p2-phone-header/kandev-run.e2e.PJjI1Q0Q.log",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p2-phone-header/kandev-run.e2e.2KWewuGH.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p2-phone-header/failed-with-result-phone.png": "a88884153e602445cd552f0e72681bca0d40d9b9204c614798f909bdd34a664d",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p2-phone-header/kandev-run.backend-test.6RYnpOaB.log": "02e66ee9ce876c869bee72636d51426af9abd36e9d7c3bd1de125a4c09337c27",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p2-phone-header/kandev-run.e2e.2KWewuGH.log": "7f177d9d6989aaa57b8bbecfd3441efe362c19fce58730e49bbc9a6f19efa545",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p2-phone-header/kandev-run.e2e.PJjI1Q0Q.log": "0b05defb624997567c9bf50919d234e26fd63cbe5d4a07133a4e6388d9c41943",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p2-phone-header/kandev-run.web-test.j18R2apf.log": "d6be9de37b10049c54bd472a204c2f6bd99be44bc1d959cd19d959b9f7ab9d4f",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p2-phone-header/remote-initial-upload-failed-with-result.png": "fc39abc1d9f484c66ffabae51ae8d7502938be1cd5404f39071a2da50fd7681c"
    },
    "verdict": "pass",
    "resolution": "The card and phone offset share one visibility predicate. Provider upload tests skip because KANDEV_E2E_SPRITES_UPLOAD_GATE_DIR is unavailable."
  },
  {
    "id": "interrupted",
    "attempt": 4,
    "revision": "b20af048d003ac577e8837d588d3b6940eaf4dca + working tree",
    "digest": "6cb651dfdfac187be380c65086858ce26831ea7b9788efbaff171b66393cf954",
    "observed": "Both full specs passed genuine transport-loss recovery; warnings and safe actions remained after reload.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p2-phone-header/kandev-run.e2e.PJjI1Q0Q.log",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p2-phone-header/kandev-run.e2e.2KWewuGH.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/desktop-interrupted.png": "053741029a9cafb888db8bb548d2ecb590ee1dd278944dc68e145604b9e5111b",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/phone-interrupted.png": "ffefbec8ddbc0cfe4788898385e0927a8e6bc3469e9d6ba8e16c1bc46b27192c",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p2-phone-header/kandev-run.e2e.2KWewuGH.log": "7f177d9d6989aaa57b8bbecfd3441efe362c19fce58730e49bbc9a6f19efa545",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p2-phone-header/kandev-run.e2e.PJjI1Q0Q.log": "0b05defb624997567c9bf50919d234e26fd63cbe5d4a07133a4e6388d9c41943"
    },
    "verdict": "pass",
    "resolution": "Refresh confirms the shared predicate preserves actual interruption recovery."
  },
  {
    "id": "parked",
    "attempt": 4,
    "revision": "b20af048d003ac577e8837d588d3b6940eaf4dca + working tree",
    "digest": "6cb651dfdfac187be380c65086858ce26831ea7b9788efbaff171b66393cf954",
    "observed": "Projection passed for active preparation and parked, stale-marker, failed-lookup, and unstarted-session cases.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p2-phone-header/kandev-run.backend-test.6RYnpOaB.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p2-phone-header/kandev-run.backend-test.6RYnpOaB.log": "02e66ee9ce876c869bee72636d51426af9abd36e9d7c3bd1de125a4c09337c27"
    },
    "verdict": "pass",
    "resolution": "Backend projection guards remain intact."
  },
  {
    "id": "initial-upload",
    "attempt": 5,
    "revision": "6d7de73d43d9cf98ddbb3f4c7e977bf14dace3d7 + working tree",
    "digest": "555b096bc63ee6b3a6c9b67a8a836c8f6ae1c47ef1ba708b974ce1a16218a9b3",
    "observed": "Desktop and phone passed tagged and untagged CREATED preparation through reload, with no early conversation or false disconnect warning. Two controlled-provider tests per layout skipped because KANDEV_E2E_SPRITES_UPLOAD_GATE_DIR was unavailable.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/captures/du.png",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/captures/dr.png",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/captures/pu.png",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/captures/pr.png",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/evidence-index.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/captures/du.png": "112ef7a97f47f7069f81b59ebff159459cad50a8c03232a0a4929c11ba5394f8",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/captures/dr.png": "6c41b3686808576f792a5cded8354e6234021a72437f99f40ea4be1e792bfe27",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/captures/pu.png": "f47ad452fafeeb2d814ed50fc612b1d9f416279a9084e2d31b5c87a90022f109",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/captures/pr.png": "0ed66f55e80fb11f7c61dcee00d4ea8711df0bd366e76628c99a7f012cc8ad66",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/evidence-index.md": "ee18ec72504462986910a262a32410633b5bdc8bf9a2b2a77b05fa2e07bc6811"
    },
    "verdict": "pass",
    "resolution": "The fresh desktop and phone runs include both preparation fixtures. Live Sprite upload evidence is unavailable.",
    "review": {
      "desktop/upload": {
        "capture": "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/captures/du.png",
        "simplicity_verdict": "pass",
        "simplicity": "Clear.",
        "visual_verdict": "pass",
        "visual": "Readable."
      },
      "desktop/reload": {
        "capture": "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/captures/dr.png",
        "simplicity_verdict": "pass",
        "simplicity": "Clear.",
        "visual_verdict": "pass",
        "visual": "Readable."
      },
      "phone/upload": {
        "capture": "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/captures/pu.png",
        "simplicity_verdict": "pass",
        "simplicity": "Clear.",
        "visual_verdict": "pass",
        "visual": "Readable."
      },
      "phone/reload": {
        "capture": "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/captures/pr.png",
        "simplicity_verdict": "pass",
        "simplicity": "Clear.",
        "visual_verdict": "pass",
        "visual": "Readable."
      }
    }
  },
  {
    "id": "failed",
    "attempt": 5,
    "revision": "6d7de73d43d9cf98ddbb3f4c7e977bf14dace3d7 + working tree",
    "digest": "555b096bc63ee6b3a6c9b67a8a836c8f6ae1c47ef1ba708b974ce1a16218a9b3",
    "observed": "Both layouts passed fresh failed-launch fixtures with and without persisted prepare_result. One setup card owns recovery; no false stopped/unverified state or duplicate Resume appears. The phone card clears the sticky header.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/captures/fd.png",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/captures/fp.png",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/evidence-index.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/captures/fd.png": "26546fe3cc61cc91a19932ca5113cc7d8ea55193f60d07ecf2ab4735e3fa8f43",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/captures/fp.png": "3517635b1d6a733b413a951323cf9caa3d7eda59cd762320ea7bae673cbc10b4",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/evidence-index.md": "ee18ec72504462986910a262a32410633b5bdc8bf9a2b2a77b05fa2e07bc6811"
    },
    "verdict": "pass",
    "resolution": "Failure fixtures project real controller causes in the local simulated provider; provider-gated live upload tests remain unavailable.",
    "review": {
      "desktop/details": {
        "capture": "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/captures/fd.png",
        "simplicity_verdict": "pass",
        "simplicity": "Clear.",
        "visual_verdict": "pass",
        "visual": "Readable."
      },
      "phone/details": {
        "capture": "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/captures/fp.png",
        "simplicity_verdict": "pass",
        "simplicity": "Clear.",
        "visual_verdict": "pass",
        "visual": "Readable."
      }
    }
  },
  {
    "id": "interrupted",
    "attempt": 5,
    "revision": "6d7de73d43d9cf98ddbb3f4c7e977bf14dace3d7 + working tree",
    "digest": "555b096bc63ee6b3a6c9b67a8a836c8f6ae1c47ef1ba708b974ce1a16218a9b3",
    "observed": "After confirming AgentCtl received the in-flight prompt, the test kills the isolated runtime. Both layouts verify interrupted_unknown linked to the original execution, reload the warning, and see one native resume without re-send.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/captures/id.png",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/captures/ip.png",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/evidence-index.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/captures/id.png": "c94ed541ca2f80baac651a6343ed25a8f16b19706ba5cb589b19b4e02018388e",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/captures/ip.png": "129a4b6385763de890ce2eb67e0999d12652267d31fdc55b0c2dbb997ad2c986",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/evidence-index.md": "ee18ec72504462986910a262a32410633b5bdc8bf9a2b2a77b05fa2e07bc6811"
    },
    "verdict": "pass",
    "resolution": "The interruption regression now exercises runtime loss during a real in-flight prompt. Both layouts pass; provider-gated cases remain unavailable.",
    "review": {
      "desktop/interrupted": {
        "capture": "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/captures/id.png",
        "simplicity_verdict": "pass",
        "simplicity": "Clear.",
        "visual_verdict": "pass",
        "visual": "Readable."
      },
      "phone/interrupted": {
        "capture": "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/captures/ip.png",
        "simplicity_verdict": "pass",
        "simplicity": "Clear.",
        "visual_verdict": "pass",
        "visual": "Readable."
      }
    }
  },
  {
    "id": "parked",
    "attempt": 5,
    "revision": "6d7de73d43d9cf98ddbb3f4c7e977bf14dace3d7 + working tree",
    "digest": "555b096bc63ee6b3a6c9b67a8a836c8f6ae1c47ef1ba708b974ce1a16218a9b3",
    "observed": "Backend projection passed active, parked, stale-marker, failed-lookup, and unstarted-session cases. Four focused UI test files passed 69 tests.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/go-focused.log",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/web-focused.log",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/evidence-index.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/go-focused.log": "87fb19320166ffd912d086fd605ebf5e2772abb5770893086eed21aadb25c54e",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/web-focused.log": "7e56b5388eb0b4d853e50214630061e26ca2ea81a618314db2da62ce86f80c74",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/evidence-index.md": "ee18ec72504462986910a262a32410633b5bdc8bf9a2b2a77b05fa2e07bc6811"
    },
    "verdict": "pass",
    "resolution": "Focused projection and UI feedback coverage passes on the current candidate."
  },
  {
    "id": "initial-upload",
    "attempt": 6,
    "revision": "254c6060bc1df1bdaf964a215bc173d68c81985a + working tree",
    "digest": "e60cdb32b77e2c8e858fe06e840c88b1c2eddae3b8903a8254626e5565ad96e9",
    "observed": "Desktop and phone passed tagged and untagged preparation through reload. Each suite skipped two controlled Sprite-provider cases because KANDEV_E2E_SPRITES_UPLOAD_GATE_DIR was unavailable; no live provider confirmation is claimed.",
    "commands": [
      "pnpm --dir apps/web e2e:run --host --reuse-build --shards 1 --project chromium e2e/tests/task/remote-01-estimates.spec.ts e2e/tests/task/remote-02-preparation.spec.ts",
      "pnpm --dir apps/web e2e:run --host --reuse-build --shards 1 --project mobile-chrome e2e/tests/task/mobile-remote-01-estimates.spec.ts e2e/tests/task/mobile-remote-02-preparation.spec.ts"
    ],
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/desktop-remote-e2e.log",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/phone-remote-e2e.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/desktop-initial-upload-reload.png": "d9be847b5146dc8e074f43be329314780f7ddefc0180a81a5480c63aa22dcdd5",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/desktop-initial-upload.png": "b97a6059aaf21cc80960acb57648d36bd9eb71f8fa25427b752d341423fcfde2",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/desktop-remote-e2e.log": "4e310ca67fc18f890fa9ec162ab1b7a1fc88c99321a1cbf92d0091e0be9886fb",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/phone-initial-upload-reload.png": "b986224bffa87270f657d03349b9da1e3e6c711727be9904ec13294ed112cae7",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/phone-initial-upload.png": "3839a1051f62c108fe2c8f332970cb8102fea64c017e8a9f82166b0daf7988d7",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/phone-remote-e2e.log": "7f96cd475532e6032a06877668e3afe75142181345bd696651c5098892d6a505"
    },
    "verdict": "pass",
    "resolution": "Projection and preparation pass on both layouts. Optional controlled Sprite-provider cases remain skipped because the upload gate directory is unavailable.",
    "review": {
      "desktop/upload": {
        "capture": "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/desktop-initial-upload.png",
        "simplicity_verdict": "pass",
        "simplicity": "Progress is the only recovery surface during confirmed preparation.",
        "visual_verdict": "pass",
        "visual": "The upload step is readable in desktop chat."
      },
      "desktop/reload": {
        "capture": "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/desktop-initial-upload-reload.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload keeps the same progress without extra recovery actions.",
        "visual_verdict": "pass",
        "visual": "The progress disclosure stays clear after reload."
      },
      "phone/upload": {
        "capture": "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/phone-initial-upload.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone view keeps setup progress as the single status.",
        "visual_verdict": "pass",
        "visual": "Progress text and controls remain readable."
      },
      "phone/reload": {
        "capture": "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/phone-initial-upload-reload.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone reload has no false disconnect action.",
        "visual_verdict": "pass",
        "visual": "Progress remains readable below the phone header."
      }
    }
  },
  {
    "id": "failed",
    "attempt": 6,
    "revision": "254c6060bc1df1bdaf964a215bc173d68c81985a + working tree",
    "digest": "e60cdb32b77e2c8e858fe06e840c88b1c2eddae3b8903a8254626e5565ad96e9",
    "observed": "Both layouts passed the with-result and without-result fresh failure fixtures. Persisted delivery-gap metadata projects incomplete history after reload, alongside setup recovery without unverified disconnect advice or a second Resume. The real first-start flow persists one status on the user turn, completes it as error_terminated with reply_outcome none, and shows no empty-reply notice live or after reload.",
    "commands": [
      "pnpm --dir apps/web e2e:run --host --reuse-build --shards 1 --project chromium e2e/tests/task/remote-01-estimates.spec.ts e2e/tests/task/remote-02-preparation.spec.ts",
      "pnpm --dir apps/web e2e:run --host --reuse-build --shards 1 --project mobile-chrome e2e/tests/task/mobile-remote-01-estimates.spec.ts e2e/tests/task/mobile-remote-02-preparation.spec.ts",
      "cd apps/backend && GOMAXPROCS=2 go test -trimpath -tags fts5 -p 1 ./internal/orchestrator -run '^(TestHandleLaunchFailedCompletesActiveBootstrapTurnWithoutEmptyReply|TestStartCreatedSessionLaunchFailureCompletesBootstrapTurnWithoutEmptyReply|TestStartCreatedSession.*|TestStartTask.*|TestStartupProcessDistinctRecoveryHistory|TestTransitionBootstrapFailureReturnsRepairableHistoryError)$' -count=1",
      "cd apps/backend && GOMAXPROCS=2 go test -trimpath -tags fts5 -p 1 ./internal/agent/runtime/lifecycle -run '^TestSpritesCreateInstanceClassifiesControllerUploadFailure$' -count=1",
      "cd apps/backend && GOMAXPROCS=2 go test -trimpath -tags fts5 -p 1 ./internal/orchestrator/executor -run '^TestSpriteSetupFailure$' -count=1"
    ],
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/desktop-remote-e2e.log",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/phone-remote-e2e.log",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/bootstrap-turn-and-projection.log",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/sprite-create-instance.log",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/sprite-setup-projection.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/bootstrap-turn-and-projection.log": "b910b648236805ee5282c856ef790410e73b3cc97b5ab332142c6c484c0119d7",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/desktop-failed-with-result.png": "76ec4936ec0d2e05094eded03cea4a9e4c2633dbb11450b4431de0f60ffd1168",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/desktop-remote-e2e.log": "4e310ca67fc18f890fa9ec162ab1b7a1fc88c99321a1cbf92d0091e0be9886fb",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/phone-failed-with-result.png": "606bd30d1098b6e7da72f31329f1c12fa6f6f796e05a73a1b0128d5faad50129",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/phone-remote-e2e.log": "7f96cd475532e6032a06877668e3afe75142181345bd696651c5098892d6a505",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/sprite-create-instance.log": "660d515ce2a5eaeda286a0244403061666d57bd6f442ba93d89763a889a8c81f",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/sprite-setup-projection.log": "e42f265376d21dbf7d063a662733cd3477b8e288adaed29ac52533aab3283cba"
    },
    "verdict": "pass",
    "resolution": "No-turn fixtures and the separately persisted-turn flow pass. Upload classification is tested with a local fake provider at CreateInstance; no live Sprite-provider confirmation is claimed.",
    "review": {
      "desktop/details": {
        "capture": "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/desktop-failed-with-result.png",
        "simplicity_verdict": "pass",
        "simplicity": "Setup recovery owns actions; the history warning has no duplicate Resume.",
        "visual_verdict": "pass",
        "visual": "Setup details remain primary while the genuine history warning stays visible."
      },
      "phone/details": {
        "capture": "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/phone-failed-with-result.png",
        "simplicity_verdict": "pass",
        "simplicity": "One setup recovery surface remains actionable beside the history warning.",
        "visual_verdict": "pass",
        "visual": "The setup card clears the phone header and the warning remains readable."
      }
    }
  },
  {
    "id": "interrupted",
    "attempt": 6,
    "revision": "254c6060bc1df1bdaf964a215bc173d68c81985a + working tree",
    "digest": "e60cdb32b77e2c8e858fe06e840c88b1c2eddae3b8903a8254626e5565ad96e9",
    "observed": "Both layouts confirmed ACP receipt while the submission was dispatching before stopping the local AgentCtl runtime. Both observed interrupted_unknown, retained the warning through reload and delayed native resume, and did not resend the prompt.",
    "commands": [
      "pnpm --dir apps/web e2e:run --host --reuse-build --shards 1 --project chromium e2e/tests/task/remote-02-preparation.spec.ts",
      "pnpm --dir apps/web e2e:run --host --reuse-build --shards 1 --project mobile-chrome e2e/tests/task/mobile-remote-02-preparation.spec.ts"
    ],
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/desktop-remote-e2e.log",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/phone-remote-e2e.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/desktop-interruption.png": "aee62c342a6899275404a1658806578edd04afdf61a9449e4e35e75b7c3b7657",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/desktop-remote-e2e.log": "4e310ca67fc18f890fa9ec162ab1b7a1fc88c99321a1cbf92d0091e0be9886fb",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/phone-interruption.png": "33461e1420edd071a514c00648dfa28d48edb723f20fb33cea6d4c9ff0d70cfc",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/phone-remote-e2e.log": "7f96cd475532e6032a06877668e3afe75142181345bd696651c5098892d6a505"
    },
    "verdict": "pass",
    "resolution": "The in-flight synchronization passes on desktop and phone through interruption, resume and reload.",
    "review": {
      "desktop/interrupted": {
        "capture": "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/desktop-interruption.png",
        "simplicity_verdict": "pass",
        "simplicity": "One interruption notice owns the safe resume path.",
        "visual_verdict": "pass",
        "visual": "The warning and recovery details are clear in desktop chat."
      },
      "phone/interrupted": {
        "capture": "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/phone-interruption.png",
        "simplicity_verdict": "pass",
        "simplicity": "The interrupted prompt has one safe recovery owner.",
        "visual_verdict": "pass",
        "visual": "The warning and Resume remain accessible on phone."
      }
    }
  },
  {
    "id": "parked",
    "attempt": 6,
    "revision": "254c6060bc1df1bdaf964a215bc173d68c81985a + working tree",
    "digest": "e60cdb32b77e2c8e858fe06e840c88b1c2eddae3b8903a8254626e5565ad96e9",
    "observed": "The startup-projection test passed active preparation and the parked, stale-marker, failed-lookup, and unstarted-session guards.",
    "commands": [
      "cd apps/backend && GOMAXPROCS=2 go test -trimpath -tags fts5 -p 1 ./internal/orchestrator -run \"^TestRemoteContinuityProjectionStartupPreparation$\" -count=1"
    ],
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/remote-continuity-projection.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/p5-final/remote-continuity-projection.log": "277b09bffba37ea70490f66f3ffb7cf30ee65f478789e448891a7161bdc74fc8"
    },
    "verdict": "pass",
    "resolution": "The current candidate passes the focused regression checks."
  }
]
```
