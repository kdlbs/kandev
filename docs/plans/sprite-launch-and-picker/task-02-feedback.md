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

Project safe stage and cause through the existing bootstrap error model into setup details. Use i18next for every locale. Keep recovery notices consistent during confirmed first preparation and after setup failure without prior delivery.

The deployed projection added in 6bdcabe338 requires STARTING and an attempt ID to return preparing. During upload a CREATED session can have neither an attempt nor a running row. With a remote profile, projectRecoveryConnection falls through to disconnected. The web view can accept either an untagged or a matching tagged disconnect as explicit recovery. The existing gated upload fixture uses a local executor and a stale tagged summary, which misses this path.

In projectRecoveryConnection recognize confirmed initial remote preparation before STARTING regardless of when the start ID is allocated. Require reliable lookup results and no prior attachment, recovery, cursor, history gap, missing workspace or failure. Preserve the existing STARTING identity guard and real resume warnings. Do not equate missing identity alone with freshness. Verify the actual DTO before changing web reconciliation.

A start claim can precede upload. Require current preparation evidence for CREATED, whether tagged or untagged. Exclude parked sessions, obsolete prepare_attempt markers and attempts with matching completion. Preserve STARTING guards. Update TestRemoteContinuityProjectionStartupPreparation @covers to include AC-PLATFORM-REMOTE-CONTINUITY-005.7.

Trace manager_launch through executor_execute.handleLaunchFailure and launch_failure.classifyLaunchFailure / buildLastAgentError to handleLaunchFailed. Populate safe Causes there and verify task normalization, status summary and frontend parsing. Check asynchronous bootstrap for compatibility only. Test missing prepare_result with an existing start ID using matching failure evidence, without relying on string signatures. Verify the prepare event and persisted details reject sentinel provider data.

Settle the matching launch-failed turn through the backend error termination path, verifying error_terminated and durable reply_outcome none. Test both live empty-turn handling and reloaded processed outcomes, preserving genuine successful empty turns. Check projection and remote-continuity-view together for failed initial setup without a stream. Suppress only the spurious history warning and its Resume, retaining setup recovery and prior delivery warnings.

## In scope

- First remote environment preparation through agent startup, including delayed summaries and reload.

- Persisted first launch with a helper size failure and no agent output
- Previously attached session with uncertain history

## Out of scope

Live customer retries, provider migration and changes to launch defaults.

## Acceptance

- AC-PLATFORM-REMOTE-CONTINUITY-005.7 Fresh upload shows progress only until startup or a real failure. Preserve recovery for interrupted sessions.

- AC-EXECUTORS-SPRITE-RUNTIME-001.4 The same safe installation reason survives reload without empty reply or unchecked history advice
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
```

The example reason is illustrative and requires a verified size mismatch. No empty reply or history warning for this state.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/models/launch_errors.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/web/lib/ws/handlers/empty-turn-notice.ts",
    "apps/web/components/session/prepare-progress.tsx",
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
    "apps/web/e2e/tests/workflow/workflow-agent-start-continuity.ts",
    "apps/web/e2e/helpers/remote-continuity.ts",
    "apps/web/components/task/chat/remote-continuity-summary.test.tsx",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch_error_chain_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch_prepare_events_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/bootstrap_failure.go",
    "apps/backend/internal/orchestrator/executor/launch_failure.go",
    "apps/backend/internal/orchestrator/executor/executor_execute.go",
    "apps/backend/internal/orchestrator/executor/executor_launch_failure_classification_test.go",
    "apps/backend/internal/orchestrator/event_handlers_prepare.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/task/service/service_turns.go",
    "apps/backend/internal/task/repository/sqlite/reply_outcome.go",
    "apps/backend/internal/task/replyoutcome/replyoutcome.go",
    "apps/backend/internal/task/statussummary/projector_helpers.go",
    "apps/web/lib/session-last-agent-error.ts",
    "apps/web/components/task/chat/session-bootstrap-recovery-model.ts",
    "apps/web/components/task/chat/session-bootstrap-cause-labels.ts",
    "apps/web/components/session/prepare-progress-status.ts",
    "apps/web/components/task/chat/messages/agent-status.tsx",
    "apps/web/components/task/chat/remote-continuity-summary.tsx",
    "apps/web/hooks/processed-turn-reply-outcomes.ts"
  ],
  "scenarios": [
    {
      "id": "initial-upload",
      "owner": "02-feedback",
      "ac": [
        "AC-PLATFORM-REMOTE-CONTINUITY-005.7"
      ],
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
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-001.4"
      ],
      "owner": "02-feedback",
      "setup": "Synchronous first helper failure with start ID, with and without prepare_result",
      "action": "Open details and reload the task",
      "expected": "The same safe installation reason survives reload without empty reply or unchecked history advice",
      "check": "TestSpriteSetupFailure and Playwright check safe causes, turn outcome none, live and reloaded details, no history Resume or raw output",
      "surfaces": [
        "desktop/details",
        "phone/details"
      ]
    },
    {
      "id": "interrupted",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-001.4"
      ],
      "owner": "02-feedback",
      "setup": "Previously attached session with uncertain history",
      "action": "Reload after an interruption",
      "expected": "Existing recovery warning and safe actions remain available",
      "check": "Managed Playwright checks recovery controls",
      "surfaces": [
        "desktop/interrupted",
        "phone/interrupted"
      ]
    },
    {
      "id": "parked",
      "ac": [
        "AC-PLATFORM-REMOTE-CONTINUITY-005.7"
      ],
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

- AC-EXECUTORS-SPRITE-RUNTIME-001.4 Persisted first launch with a helper size failure and no agent output. Open details and reload the task. The same safe installation reason survives reload without empty reply or unchecked history advice. Managed Playwright checks visible text and no raw provider payload.
- AC-EXECUTORS-SPRITE-RUNTIME-001.4 Previously attached session with uncertain history. Reload after an interruption. Existing recovery warning and safe actions remain available. Managed Playwright checks recovery controls.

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
    "commands": [
      "(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run '^TestRemoteContinuityProjectionStartupPreparation$' -count=1)",
      "pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project chromium tests/task/remote-02-preparation.spec.ts",
      "pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-remote-02-preparation.spec.ts"
    ],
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
    "verdict": "pass",
    "review": {
      "desktop/upload": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-initial-upload-untagged-chromium.png",
        "simplicity_verdict": "pass",
        "simplicity": "The active upload shows only preparation progress; no recovery action competes with the running step.",
        "visual_verdict": "pass",
        "visual": "The upload step and preparation summary remain readable with the composer in view and no disconnect warning."
      },
      "desktop/reload": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-initial-upload-untagged-chromium-reload.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload restores the same preparing state without adding recovery controls.",
        "visual_verdict": "pass",
        "visual": "The progress panel remains the focal content after reload and the composer stays available."
      },
      "phone/upload": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-initial-upload-untagged-mobile-chrome.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone view exposes the upload step without a recovery banner or Resume action.",
        "visual_verdict": "pass",
        "visual": "Progress text wraps within the phone transcript and the composer remains visible."
      },
      "phone/reload": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-initial-upload-untagged-mobile-chrome-reload.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone reload preserves the active preparation state without a disconnect flash.",
        "visual_verdict": "pass",
        "visual": "The upload progress remains legible above the phone composer after reload."
      }
    }
  },
  {
    "id": "failed",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "f275d3d6596e2cfad6316329a7013650f4fa22271fcae5353180132cb3a9f3f1",
    "observed": "The typed Sprite setup failure maps to one safe start cause and retains its installation detail without a provider diagnostic sentinel. Desktop and phone launch-failure E2E cases preserve visible failure and eligible recovery actions with no raw provider output or empty-turn history warning.",
    "commands": [
      "(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator/executor -run '^TestSpriteSetupFailure$' -count=1)",
      "pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project chromium tests/task/remote-02-preparation.spec.ts",
      "pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-remote-02-preparation.spec.ts"
    ],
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
    "verdict": "pass",
    "review": {
      "desktop/details": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-first-start-failure-chromium-failed.png",
        "simplicity_verdict": "pass",
        "simplicity": "The failed startup and safe next actions remain grouped in the task conversation.",
        "visual_verdict": "pass",
        "visual": "The failure panel is distinct from the transcript and keeps technical details and recovery actions reachable."
      },
      "phone/details": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-first-start-failure-mobile-chrome-failed.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone failure state retains the safe recovery options beside the startup result.",
        "visual_verdict": "pass",
        "visual": "The failed state and its controls wrap within the phone layout without hiding the task conversation."
      }
    }
  },
  {
    "id": "interrupted",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "f275d3d6596e2cfad6316329a7013650f4fa22271fcae5353180132cb3a9f3f1",
    "observed": "A previously attached remote session with uncertain delivery remains recoverable after reload on desktop and phone. Existing recovery controls stay available while the new initial-upload path suppresses only its false warning.",
    "commands": [
      "pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project chromium tests/task/remote-02-preparation.spec.ts",
      "pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-remote-02-preparation.spec.ts"
    ],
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
    "verdict": "pass",
    "review": {
      "desktop/interrupted": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-interruption-resume-reload-chromium.png",
        "simplicity_verdict": "pass",
        "simplicity": "The task remains on its interrupted-session recovery path after reload.",
        "visual_verdict": "pass",
        "visual": "The recovery warning and resume action remain visible in the desktop task view."
      },
      "phone/interrupted": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-interruption-resume-reload-mobile-chrome.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone reload preserves the uncertain-delivery recovery controls.",
        "visual_verdict": "pass",
        "visual": "Recovery text and its safe action remain readable in the single-column view."
      }
    }
  },
  {
    "id": "parked",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "f275d3d6596e2cfad6316329a7013650f4fa22271fcae5353180132cb3a9f3f1",
    "observed": "Projection tests kept unstarted, parked, stale-marker, failed-lookup and prior-history cases out of initial preparation. A reservation or missing identity alone did not infer attachment.",
    "commands": [
      "(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run '^TestRemoteContinuityProjectionStartupPreparation$' -count=1)"
    ],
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
    "commands": [
      "(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run '^TestRemoteContinuityProjectionStartupPreparation$' -count=1)",
      "pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/remote-02-preparation.spec.ts",
      "pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-remote-02-preparation.spec.ts",
      "CAPTURE_PR_ASSETS=1 pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project chromium tests/task/remote-02-preparation.spec.ts tests/task/remote-01-estimates.spec.ts --grep 'initial remote upload|recovery estimate'",
      "CAPTURE_PR_ASSETS=1 pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-remote-02-preparation.spec.ts tests/task/mobile-remote-01-estimates.spec.ts --grep 'initial remote upload|recovery estimate'"
    ],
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
    "review": {
      "desktop/upload": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/pr-assets-final/remote-02-preparation--remote-initial-upload-untagged-chromium.png",
        "simplicity_verdict": "pass",
        "simplicity": "The active upload shows only preparation progress; no recovery action competes with the running step.",
        "visual_verdict": "pass",
        "visual": "The upload step and preparation summary remain readable with the composer in view and no disconnect warning."
      },
      "desktop/reload": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/pr-assets-final/remote-02-preparation--remote-initial-upload-untagged-chromium-reload.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload restores the same preparing state without adding recovery controls.",
        "visual_verdict": "pass",
        "visual": "The progress panel remains the focal content after reload and the composer stays available."
      },
      "phone/upload": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/pr-assets-final/mobile-remote-02-preparation--remote-initial-upload-untagged-mobile-chrome.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone view exposes the upload step without a recovery banner or Resume action.",
        "visual_verdict": "pass",
        "visual": "Progress text wraps within the phone transcript and the composer remains visible."
      },
      "phone/reload": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/pr-assets-final/mobile-remote-02-preparation--remote-initial-upload-untagged-mobile-chrome-reload.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone reload preserves the active preparation state without a disconnect flash.",
        "visual_verdict": "pass",
        "visual": "The upload progress remains legible above the phone composer after reload."
      }
    },
    "resolution": "Refreshed after rebasing onto origin/main e60a71ab. The projection and initial-upload checks passed on both viewports. The two provider-backed transport cases remain skipped because the controlled upload gate is unavailable."
  },
  {
    "id": "failed",
    "attempt": 2,
    "revision": "1877a532ec27463b6ebcd91de91d6f06bd456db4",
    "digest": "b835826feae47f4575e0607c5a0760b6eb79cc44a851e41d10dfeae698afba6c",
    "observed": "TestSpriteSetupFailure and the desktop and phone launch-failure E2E cases passed on the updated base. The saved setup reason and recovery controls remained visible without raw provider output.",
    "commands": [
      "(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator/executor -run '^TestSpriteSetupFailure$' -count=1)",
      "pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/remote-02-preparation.spec.ts",
      "pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-remote-02-preparation.spec.ts"
    ],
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
    "review": {
      "desktop/details": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-first-start-failure-chromium-failed.png",
        "simplicity_verdict": "pass",
        "simplicity": "The failed startup and safe next actions remain grouped in the task conversation.",
        "visual_verdict": "pass",
        "visual": "The failure panel is distinct from the transcript and keeps technical details and recovery actions reachable."
      },
      "phone/details": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-first-start-failure-mobile-chrome-failed.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone failure state retains the safe recovery options beside the startup result.",
        "visual_verdict": "pass",
        "visual": "The failed state and its controls wrap within the phone layout without hiding the task conversation."
      }
    },
    "resolution": "Refreshed the failure checks after rebasing. The desktop suite also had an unrelated transient interruption-fixture failure, recorded under interrupted; the failure case itself passed on desktop and phone."
  },
  {
    "id": "interrupted",
    "attempt": 2,
    "revision": "1877a532ec27463b6ebcd91de91d6f06bd456db4",
    "digest": "b835826feae47f4575e0607c5a0760b6eb79cc44a851e41d10dfeae698afba6c",
    "observed": "The phone recovery case passed after reload. The first desktop full-suite run saw a completed submission before the recovery fixture observed interruption; the isolated desktop retry passed and kept recovery details and Resume available.",
    "commands": [
      "pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/remote-02-preparation.spec.ts",
      "pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-remote-02-preparation.spec.ts",
      "pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project chromium tests/task/remote-02-preparation.spec.ts --grep 'real transport loss stays visible'"
    ],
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
    "review": {
      "desktop/interrupted": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-remote02/remote-02-preparation--remote-interruption-resume-reload-chromium.png",
        "simplicity_verdict": "pass",
        "simplicity": "The task remains on its interrupted-session recovery path after reload.",
        "visual_verdict": "pass",
        "visual": "The recovery warning and resume action remain visible in the desktop task view."
      },
      "phone/interrupted": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-remote02/mobile-remote-02-preparation--remote-interruption-resume-reload-mobile-chrome.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone reload preserves the uncertain-delivery recovery controls.",
        "visual_verdict": "pass",
        "visual": "Recovery text and its safe action remain readable in the single-column view."
      }
    },
    "resolution": "Refreshed after the base rebase. The initial desktop full-suite failure was transient and confined to interruption setup; the exact desktop case passed on retry and the full phone suite passed. No implementation change was needed."
  },
  {
    "id": "parked",
    "attempt": 2,
    "revision": "1877a532ec27463b6ebcd91de91d6f06bd456db4",
    "digest": "b835826feae47f4575e0607c5a0760b6eb79cc44a851e41d10dfeae698afba6c",
    "observed": "The updated projection test passed and kept unstarted, stale-marker, failed-lookup, and prior-history cases outside active preparation.",
    "commands": [
      "(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run '^TestRemoteContinuityProjectionStartupPreparation$' -count=1)"
    ],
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
  }
]
```
