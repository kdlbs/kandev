---
id: "03-session-ui"
specification_version: 1
title: "Present one session recovery flow"
status: done
wave: 3
depends_on: ["01-ownership","02-wake"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-005
  - REQ-PLATFORM-REMOTE-CONTINUITY-006
acceptance_criteria:
  - AC-PLATFORM-REMOTE-CONTINUITY-005.9
  - AC-PLATFORM-REMOTE-CONTINUITY-005.10
  - AC-PLATFORM-REMOTE-CONTINUITY-005.11
  - AC-PLATFORM-REMOTE-CONTINUITY-006.3
  - AC-PLATFORM-REMOTE-CONTINUITY-006.4
  - AC-PLATFORM-REMOTE-CONTINUITY-006.5
  - AC-PLATFORM-REMOTE-CONTINUITY-006.6
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
---

# Task 03: Present one session recovery flow

## Summary

Connect the ordered summary to one selected-session recovery surface. Prove that healthy siblings stay usable on desktop and phone.

## In scope

Update summary parsing, resumption refusal routing, cloud, tabs, picker, composer and Git hooks. Preserve real task errors, fresh preparation and current provider failures. Reuse session drafts, recovery services and i18next across supported locales. Update public session and WebSocket guidance through docs-maintainer.

## Out of scope

New draft storage, resetting workspaces and changes to quota or dispatch policy.

## Acceptance

- Only the affected session shows a notice. A healthy sibling remains interactive.
- Drafting remains available while every unsafe send path stays blocked. Repeated checks cannot submit work.
- Reattachment clears the notice and refreshes Git reads once. Desktop and phone satisfy the preview.

## ASCII UI preview

[Combined preview](plan.md#ascii-ui-preview). AC-PLATFORM-REMOTE-CONTINUITY-005.9, AC-PLATFORM-REMOTE-CONTINUITY-005.10 and AC-PLATFORM-REMOTE-CONTINUITY-005.11. Verify each state in the shared restart journey.

UI-01: Desktop task, observed before and proposed after selecting Luna

```text
Before   Cloud ready
         Couldn't start a session                [Retry]
         [Opus] [Luna*]
         Reconnecting                            [Details]
         Session recovery failed                 [Resume session]

After    Workspace ready                         [Cloud]
         [Opus] [Luna* ~]
         Previous turn hit usage limit           [History >]
         ---------------------------------------------------
         Waking Sprite                           [Details]
         Draft...                                [Send off]

Slow     Still checking saved messages           [Details]
Blocked  [Opus] [Luna* !]
         Can't verify the last turn    [Check again] [Details]
Stopped  Agent stopped                 [Resume]      [Details]
Healthy  [Opus*] [Luna !]    Opus draft...           [Send]
Restored [Opus] [Luna*]      Luna draft...           [Send]
```

UI-02: Phone task, session picker and temporary Details drawer

```text
[Luna ! v]      [Cloud]      [Session picker]
                              Opus     Connected
History scrolls               Luna     Needs attention
-----------------------
Checking saved messages      [Luna details]   [Close]
[Details]                     Workspace    Ready
Draft...    [Send off]        Agent        Checking
                              Last sync    Unknown
If blocked                    History      Unverified
[Check again] [Details]       Last turn    Complete
```

Each line labelled Slow through Restored replaces the previous state. The cloud always follows independent workspace evidence. A cold workspace shows Waking until verified. Require a single composer notice, the active session name, accessible non-color indicators and independent drafts. Text and spacing are illustrative. Keep the composer fixed below scrolling history. On phones use the existing session switcher and RecoveryDetailsControl inset drawer because these facts are temporary. Keep the drawer header fixed above one scroll body, clear the keyboard and safe area, return focus and retain desktop selection preferences. Stack long actions. Never hide an available primary action in Details.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/errors.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_plugin_parked_recovery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_foreground_wake_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_resume_guard.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_lifecycle.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_remote_status.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_ssh_stop_owner_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/persistence.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_bounded_retry_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_disposition.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_disposition_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_evidence.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_historical.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_pending_inspection_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_progress.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_settled_reattach_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_snapshot.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_stop_delivery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_stopped.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_stopped_agent_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_stopped_delivery.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_stopped_inspection.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_wake.go",
    "apps/backend/internal/agent/runtime/lifecycle/task08_remote_recovery_test.go",
    "apps/backend/internal/agent/runtime/runtime.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/backendapp/remote_recovery_absence_integration_test.go",
    "apps/backend/internal/orchestrator/handlers/handlers.go",
    "apps/backend/internal/orchestrator/reclaim_lifecycle_test.go",
    "apps/backend/internal/orchestrator/reconcile_liveness.go",
    "apps/backend/internal/orchestrator/remote_continuity_projection.go",
    "apps/backend/internal/orchestrator/remote_continuity_projection_test.go",
    "apps/backend/internal/orchestrator/remote_recovery_foreground.go",
    "apps/backend/internal/orchestrator/session_delivery_recovery.go",
    "apps/backend/internal/orchestrator/session_launch.go",
    "apps/backend/internal/task/dto/remote_continuity.go",
    "apps/backend/internal/task/models/session_continuity.go",
    "apps/backend/internal/task/repository/sqlite/remote_recovery_settled_history.go",
    "apps/backend/internal/task/service/remote_recovery_snapshot.go",
    "apps/backend/internal/task/service/remote_recovery_snapshot_test.go",
    "apps/web/components/recovery-details-control.tsx",
    "apps/web/components/task/changes-panel.tsx",
    "apps/web/components/task/chat/chat-input-area.test.tsx",
    "apps/web/components/task/chat/chat-input-area.tsx",
    "apps/web/components/task/chat/chat-input-container.tsx",
    "apps/web/components/task/chat/composer-status-notices.test.tsx",
    "apps/web/components/task/chat/composer-status-notices.tsx",
    "apps/web/components/task/chat/queued-ghost-list.tsx",
    "apps/web/components/task/chat/remote-continuity-details.tsx",
    "apps/web/components/task/chat/remote-continuity-summary.test.tsx",
    "apps/web/components/task/chat/remote-continuity-summary.tsx",
    "apps/web/components/task/chat/remote-continuity-view.ts",
    "apps/web/components/task/chat/session-recovery-card-state.ts",
    "apps/web/components/task/chat/session-recovery-card.tsx",
    "apps/web/components/task/chat/use-chat-input-container.test.ts",
    "apps/web/components/task/chat/use-chat-input-container.ts",
    "apps/web/components/task/chat/use-composer-props.test.tsx",
    "apps/web/components/task/chat/use-composer-props.ts",
    "apps/web/components/task/ensure-session-error-guard.test.tsx",
    "apps/web/components/task/ensure-session-error.tsx",
    "apps/web/components/task/executor-environment-disclosure.tsx",
    "apps/web/components/task/executor-settings-button.tsx",
    "apps/web/components/task/mobile/mobile-sessions-section.tsx",
    "apps/web/components/task/mobile/session-task-switcher-sheet.tsx",
    "apps/web/components/task/preview-plan-recovery.tsx",
    "apps/web/components/task/preview-session-tabs.tsx",
    "apps/web/components/task/remote-continuity-facts.tsx",
    "apps/web/components/task/session-recovery-indicator.tsx",
    "apps/web/components/task/session-tab.tsx",
    "apps/web/components/task/task-page-entry-feedback.tsx",
    "apps/web/components/task/task-page-feedback.tsx",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/remote-continuity-restart-fixture.ts",
    "apps/web/e2e/helpers/remote-continuity-restart-transport.ts",
    "apps/web/e2e/helpers/remote-continuity-restart-ui.ts",
    "apps/web/e2e/helpers/remote-continuity-restart.ts",
    "apps/web/e2e/tests/system/mobile-restore-reconnect.spec.ts",
    "apps/web/e2e/tests/system/restore-reconnect.spec.ts",
    "apps/web/hooks/domains/session/session-git-read.ts",
    "apps/web/hooks/domains/session/session-recovery-failure.ts",
    "apps/web/hooks/domains/session/use-cumulative-diff.ts",
    "apps/web/hooks/domains/session/use-queue-mutations.ts",
    "apps/web/hooks/domains/session/use-recovery-progress-clock.ts",
    "apps/web/hooks/domains/session/use-session-commits.ts",
    "apps/web/hooks/domains/session/use-session-git-reads-recovery.test.ts",
    "apps/web/hooks/domains/session/use-session-git-reads.test.ts",
    "apps/web/hooks/domains/session/use-session-git.ts",
    "apps/web/hooks/domains/session/use-session-recovery-actions.ts",
    "apps/web/hooks/domains/session/use-session-resumption-guard-refusal.test.ts",
    "apps/web/hooks/domains/session/use-session-resumption-operations.ts",
    "apps/web/hooks/domains/session/use-session-resumption.ts",
    "apps/web/hooks/use-continue-turn-error.ts",
    "apps/web/hooks/use-message-handler.ts",
    "apps/web/lib/recovery-display.ts",
    "apps/web/lib/services/session-recovery-service.test.ts",
    "apps/web/lib/services/session-recovery-service.ts",
    "apps/web/lib/session-recovery-flow.test.ts",
    "apps/web/lib/session-recovery-flow.ts",
    "apps/web/lib/session-recovery-summary.test.ts",
    "apps/web/lib/session-recovery-summary.ts",
    "apps/web/lib/state/session-read-coordinator.ts",
    "apps/web/lib/types/http.ts",
    "apps/web/lib/ws/handlers/session-delivery-storage.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/settings.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "docs/public/sessions-and-review.md",
    "docs/public/websocket-api.md"
  ],
  "scenarios": [
    {
      "id": "timing",
      "owner": "03-session-ui",
      "ac": [
        "AC-PLATFORM-REMOTE-CONTINUITY-005.9",
        "AC-PLATFORM-REMOTE-CONTINUITY-005.10",
        "AC-PLATFORM-REMOTE-CONTINUITY-005.11",
        "AC-PLATFORM-REMOTE-CONTINUITY-006.6"
      ],
      "setup": "Set a guarded response, cached diff and active sibling with an earlier quota event.",
      "action": "Advance fake time across 15 and 60 seconds, deliver old revisions, switch tabs and recover. Exercise shortcuts and repeated Check again.",
      "expected": "One announcement per transition, no duplicate errors or automatic Git calls for blocked session, one refresh after recovery. No dispatch. Current errors remain visible.",
      "check": "Run the listed Vitest files including use-session-git-reads and composer-status-notices",
      "surfaces": []
    },
    {
      "id": "shared-restart",
      "owner": "03-session-ui",
      "ac": [
        "AC-PLATFORM-REMOTE-CONTINUITY-005.9",
        "AC-PLATFORM-REMOTE-CONTINUITY-005.10",
        "AC-PLATFORM-REMOTE-CONTINUITY-005.11",
        "AC-PLATFORM-REMOTE-CONTINUITY-006.3",
        "AC-PLATFORM-REMOTE-CONTINUITY-006.4",
        "AC-PLATFORM-REMOTE-CONTINUITY-006.5",
        "AC-PLATFORM-REMOTE-CONTINUITY-006.6"
      ],
      "setup": "Extend verifyRemoteContinuityRestart with two sessions on one simulated cold provider, original messages, files and a saved draft. Use a real isolated backend restart and a held proof response.",
      "action": "Open Luna, switch to Opus during delayed recovery, return, draft, reload, open Details and recheck twice. Release valid settled proof. Also withhold proof, show eligible stopped Resume and check an independent failure.",
      "expected": "Observe one wake, no premature cleanup or duplicate prompts, healthy Opus and scoped Luna notice. Verify retained text and attachments, stopped-only Resume, zero hidden retries and restored editor. Compare message IDs, queue, ownership and file hashes after restart. Send one explicit test message after recovery and verify one receipt.",
      "check": "Run both managed Playwright projects below. Inspect UI-01 and UI-02 and retain screenshots, action counts and database readback.",
      "cadence": "integrated",
      "surfaces": [
        "desktop/checking",
        "desktop/slow",
        "desktop/blocked",
        "desktop/details",
        "desktop/stopped",
        "desktop/healthy-sibling",
        "desktop/restored",
        "phone/checking",
        "phone/slow",
        "phone/blocked",
        "phone/details",
        "phone/stopped",
        "phone/healthy-sibling",
        "phone/restored"
      ]
    }
  ]
}
```

## Verification

The worst failure is sending a preserved draft to the wrong agent after a late success. Reverse replies across tab changes and verify the exact recipient. Apply the shared UI review at desktop, Pixel 5, 767 and 768px, zoom and long translations. Measure touch targets, drawer containment, focus return, keyboard access, one scroll body and zero horizontal overflow. Reuse the build only with unchanged inputs. Use the shared restart helper and retain a separate capture per surface.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run lib/session-recovery-summary.test.ts lib/services/session-recovery-service.test.ts hooks/domains/session/use-session-resumption-guard-refusal.test.ts hooks/domains/session/use-session-git-reads.test.ts components/task/chat/composer-status-notices.test.tsx components/task/chat/remote-continuity-summary.test.tsx)
CAPTURE_PR_ASSETS=1 pnpm --dir apps/web e2e:run --host --project chromium tests/system/restore-reconnect.spec.ts
CAPTURE_PR_ASSETS=1 pnpm --dir apps/web e2e:run --host --no-build --project mobile-chrome tests/system/mobile-restore-reconnect.spec.ts
```

## Files likely touched

- `apps/web/lib/types/http.ts`
- `apps/web/lib/services/session-recovery-service.ts`
- `apps/web/lib/services/session-recovery-service.test.ts`
- `apps/web/lib/session-recovery-summary.ts`
- `apps/web/lib/session-recovery-summary.test.ts`
- `apps/web/lib/ws/handlers/session-delivery-storage.ts`
- `apps/web/components/recovery-details-control.tsx`
- `apps/web/e2e/helpers/remote-continuity-restart.ts`
- `apps/web/e2e/tests/system/restore-reconnect.spec.ts`
- `apps/web/e2e/tests/system/mobile-restore-reconnect.spec.ts`
- `apps/web/e2e/fixtures/test-base.ts`
- `apps/web/components/task/session-tab.tsx`
- `apps/web/components/task/preview-session-tabs.tsx`
- `apps/web/components/task/mobile/session-task-switcher-sheet.tsx`
- `apps/web/components/task/task-page-entry-feedback.tsx`
- `apps/web/components/task/ensure-session-error.tsx`
- `apps/web/components/task/executor-environment-disclosure.tsx`
- `apps/web/components/task/chat/chat-input-area.tsx`
- `apps/web/components/task/chat/composer-status-notices.tsx`
- `apps/web/components/task/chat/composer-status-notices.test.tsx`
- `apps/web/components/task/chat/remote-continuity-summary.tsx`
- `apps/web/components/task/chat/remote-continuity-summary.test.tsx`
- `apps/web/components/task/chat/remote-continuity-view.ts`
- `apps/web/hooks/domains/session/use-session-resumption.ts`
- `apps/web/hooks/domains/session/use-session-resumption-operations.ts`
- `apps/web/hooks/domains/session/use-session-resumption-guard-refusal.test.ts`
- `apps/web/hooks/domains/session/use-session-commits.ts`
- `apps/web/hooks/domains/session/use-cumulative-diff.ts`
- `apps/web/hooks/domains/session/use-session-git-reads.test.ts`
- `apps/web/src/locales/en/task.json`
- `apps/web/src/locales/fr/task.json`
- `apps/web/src/locales/ja/task.json`
- `apps/web/src/locales/ko/task.json`
- `apps/web/src/locales/pt-pt/task.json`
- `apps/web/src/locales/zh-cn/task.json`
- `apps/web/src/locales/zh-hk/task.json`
- `apps/web/src/locales/zh-tw/task.json`
- `docs/public/sessions-and-review.md`
- `docs/public/websocket-api.md`

## Dependencies

01-ownership, 02-wake. Requires the guarded attachment and progress contract for eligibility and draft safety.

## Risks

The worst failure is sending a preserved draft to the wrong agent after a late success.

## Parallelism

sequential

## Inputs

[Plan](plan.md), [continuity requirements](../../specs/platform/requirements/remote-executor-continuity.md) and [shared workspace design](../../specs/platform/system-design/remote-executor-continuity.md#returning-to-a-shared-remote-workspace). Extend the existing tests in the scenario inputs first.

## Results

Scenario checks passed on 2026-12-23 against the final worktree. Focused Vitest, static checks, public docs and both managed Playwright projects passed; the fourteen captured surfaces were visually reviewed and retained under evidence/captures.

```json
[
  {
    "id": "timing",
    "attempt": 1,
    "revision": "5292bb9219da-dirty",
    "digest": "454c75f1caf38a01c72837c9ba73f213222e0588dd759e28ba70c920093ad837",
    "observed": "The focused recovery Vitest suite passed 105 tests and the additional retry, draft, indicator, composer and Git-read suites passed 180 tests. Web lint, typecheck, i18n validation and public documentation validation passed. Timer transitions occur at 15 and 60 seconds, repeated polls keep the anchor, and paused Git reads preserve cached data and refresh once.",
    "evidence": [
      "docs/plans/remote-session-reconnection/evidence/results/task03-vitest.txt",
      "docs/plans/remote-session-reconnection/evidence/results/task03-vitest-extra.txt",
      "docs/plans/remote-session-reconnection/evidence/results/web-lint.txt",
      "docs/plans/remote-session-reconnection/evidence/results/web-typecheck.txt",
      "docs/plans/remote-session-reconnection/evidence/results/web-i18n.txt",
      "docs/plans/remote-session-reconnection/evidence/results/public-docs.txt",
      "apps/web/lib/session-recovery-flow.ts",
      "apps/web/lib/session-recovery-flow.test.ts",
      "apps/web/lib/session-recovery-summary.ts",
      "apps/web/hooks/domains/session/use-recovery-progress-clock.ts",
      "apps/web/hooks/domains/session/use-session-git-reads.test.ts",
      "apps/web/hooks/domains/session/use-session-git-reads-recovery.test.ts",
      "apps/web/components/task/chat/composer-status-notices.test.tsx",
      "apps/web/components/task/chat/remote-continuity-summary.test.tsx",
      "apps/web/hooks/domains/session/use-session-resumption-guard-refusal.test.ts",
      "apps/web/components/task/chat/use-composer-props.test.tsx",
      "apps/web/components/task/chat/chat-input-area.test.tsx"
    ],
    "sha256": {
      "apps/web/components/task/chat/chat-input-area.test.tsx": "d78a77df36a3ffe4227155e5820f1e6704445d9fca66b664f8c0f9747a45b6e7",
      "apps/web/components/task/chat/composer-status-notices.test.tsx": "bc9bf7ab5ecc8c1462d1d974b224515f5c4695f1adc6da621581d30ebfcbcd57",
      "apps/web/components/task/chat/remote-continuity-summary.test.tsx": "3b6955587154428f6849ef18c8e156f2886a0957d1520ba6a28b69663ac9cf37",
      "apps/web/components/task/chat/use-composer-props.test.tsx": "8bc2019031ada9e1d8025ef37603471e508f6823bf4811d67d46d74db7fef6eb",
      "apps/web/hooks/domains/session/use-recovery-progress-clock.ts": "2cce48a89cecd1764d170528f531b9bb9eb59092e9b7ead81e94664342126ad5",
      "apps/web/hooks/domains/session/use-session-git-reads-recovery.test.ts": "5769fa33c9115285f980d7246c19bebb7fd568c67ca5fefb31e3526bc87ecf65",
      "apps/web/hooks/domains/session/use-session-git-reads.test.ts": "06a9ef9988ce3f0868bf572d92f949835c6c9d7fc2dc3d7511643acbeace62aa",
      "apps/web/hooks/domains/session/use-session-resumption-guard-refusal.test.ts": "b66c50f1b3ae94de52c1ffaf3e9c5b4fd76a50a03ecb12094048271e02017ab2",
      "apps/web/lib/session-recovery-flow.test.ts": "3cc3a5501df0598b265c364ae151afabe605aaae3bf988e24c7a6b18b6506d52",
      "apps/web/lib/session-recovery-flow.ts": "9fb7f17a38249a156f2a357e8f2540c9e0f1d93bb5fd963417c9b3a51c4ab58a",
      "apps/web/lib/session-recovery-summary.ts": "8065b5ad6a493da3f8876b833ef682cce5d2734b240cfd1766cfd5a9d70a2834",
      "docs/plans/remote-session-reconnection/evidence/results/public-docs.txt": "ced9fe1bbd2692ad89ac17af81003d94a645fda32d01040f4e27df119ae9b968",
      "docs/plans/remote-session-reconnection/evidence/results/task03-vitest-extra.txt": "5e1dc219f21e45c19a4890f98d9d9beeb68f730e8af272e1c6396a24d09a4b6f",
      "docs/plans/remote-session-reconnection/evidence/results/task03-vitest.txt": "a12671546c44ca73d76cd86e9c3bdebbb17db78d7d092b139994234eca7de030",
      "docs/plans/remote-session-reconnection/evidence/results/web-i18n.txt": "36d071def4747aca42cc5f8c18e57d3e839c09bd58c1ccf942879af6d33a0acf",
      "docs/plans/remote-session-reconnection/evidence/results/web-lint.txt": "107537741f5c7821c2f3416efab2edb2e571adffd14c7081164ad838bd58586e",
      "docs/plans/remote-session-reconnection/evidence/results/web-typecheck.txt": "0a2f57200a5c5787ea2c0de2eecaac207c856f16e1f4fe5bb33283c59624239f"
    },
    "verdict": "pass"
  },
  {
    "id": "shared-restart",
    "attempt": 1,
    "revision": "5292bb9219da-dirty",
    "digest": "454c75f1caf38a01c72837c9ba73f213222e0588dd759e28ba70c920093ad837",
    "observed": "The managed Chromium spec passed both tests including the shared restart journey (19.4s) and mobile-chrome passed its restart journey (27.9s). A real isolated backend restart preserved both conversations, ownership, queue state and file hashes. Synthetic provider proof was withheld once and attached once while Opus was selected; two retry_connection requests were held, one explicit message.add produced one user message, queue/drafts/attachments survived reload and stopped-only Resume was shown. All fourteen surface captures were produced with no horizontal overflow.",
    "evidence": [
      "docs/plans/remote-session-reconnection/evidence/results/e2e-desktop.txt",
      "docs/plans/remote-session-reconnection/evidence/results/e2e-mobile.txt",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-waking.png",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-cloud.png",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-waking.png",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-cloud.png",
      "apps/web/components/task/chat/remote-continuity-summary.tsx",
      "apps/web/components/task/chat/remote-continuity-view.ts",
      "apps/web/components/task/session-recovery-indicator.tsx",
      "apps/web/components/recovery-details-control.tsx",
      "apps/web/e2e/helpers/remote-continuity-restart.ts",
      "apps/web/e2e/helpers/remote-continuity-restart-fixture.ts",
      "apps/web/e2e/helpers/remote-continuity-restart-transport.ts",
      "apps/web/e2e/helpers/remote-continuity-restart-ui.ts",
      "apps/web/e2e/tests/system/restore-reconnect.spec.ts",
      "apps/web/e2e/tests/system/mobile-restore-reconnect.spec.ts"
    ],
    "sha256": {
      "apps/web/components/recovery-details-control.tsx": "359d2a91f92b92df7bee50dc4ce7b4cbce94019fbec949b7bbd9574e5eb2d42e",
      "apps/web/components/task/chat/remote-continuity-summary.tsx": "8b155ea19b33b0c4198b878392c323bc5dfb98f8edb3ab56f4e2a30c0d070d7c",
      "apps/web/components/task/chat/remote-continuity-view.ts": "e078b2bf9a155460a9476372a3acedcc64a94260eb7b1e8369f1e8fa28b0d743",
      "apps/web/components/task/session-recovery-indicator.tsx": "4fe2d21e99404c52c56cf095403030d8f76c7d2d3adac194097b4dd9376e626e",
      "apps/web/e2e/helpers/remote-continuity-restart-fixture.ts": "3a7c9826ddc79c31d8f251026d3d30fd42e0637501c7c17799c0552e854d0525",
      "apps/web/e2e/helpers/remote-continuity-restart-transport.ts": "7537709aade5a4daacb3d27ec027efef52b42310db493b9e6f910796f87d5728",
      "apps/web/e2e/helpers/remote-continuity-restart-ui.ts": "5b4d54cd9551c9e95b3fd168ed48212982e52a4c1d244e45159643c7df63300f",
      "apps/web/e2e/helpers/remote-continuity-restart.ts": "9f89913284b6e7d035c0e64fa2d286fcca3e695c003d802a424db890e830b58f",
      "apps/web/e2e/tests/system/mobile-restore-reconnect.spec.ts": "9c5a7e8dce0a28312bfad7390d64e1c273f3cd5c545826263382752dc439036e",
      "apps/web/e2e/tests/system/restore-reconnect.spec.ts": "58f518bb41cd7b99727821f6202d80b2a910a676838a1cec451a348163df7408",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-blocked.png": "f6bb1e997281be414ec1b0ab600f40872237d71c7f5e6b5b631c2c4c5cbc0805",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-checking.png": "6c5f1f3b97284fe5486c5bfb24eaf8a37ffa431d7235e001b5e6d620bdeba0e4",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-cloud.png": "6b9bec6f6d2dae91555b2d02b6e53944d6c43115b2be0093d2e4e78fe4f1c582",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-details.png": "283a833769a679491d848f10b94e4c98c03e6788d39fdc3fe83d75e4fafcfa14",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-healthy-sibling.png": "5a9371e9ba3b790a8545b829f8ae910409b0596c266de0be9eb7c39c27aec663",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-restored.png": "82aefb2125013b0ea5dc04fe267854adfee32afb840b751562f5ebb8a24571a5",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-slow.png": "f1831237da8abcc1cb8d6b6d27b0f0f13dabb13a5a79481817266d3e52afe7bc",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-stopped.png": "3419fd7eb21e93be76e045842feaa3be95b9c316bd4bb1b47439716c56ec12d4",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-waking.png": "9150fa855a0bb8f188b5893790b63c8a5d6089358fdf9735f0c1ec5a7623a441",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-blocked.png": "d51a6fff0d6a2ea4d7cd443b2dd0bd8ab2e15728a63ddbc08193f468bdd1d5e0",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-checking.png": "1575d85a8a3d67c0aa637db2445285865bc32caaba432c884eb734276dbf0df7",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-cloud.png": "21daf7a7eef6ca6735e9c4e0a3729e5600a01fef129c68f0146c8f4e92b2ae9b",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-details.png": "2186429b6d5f6132bc24d8f0b05bf08202558247aecc99fa9576e4e80e90deac",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-healthy-sibling.png": "9db6cca03aa1c54482adb2a8ca92225f72693ebd3179c57ec7c41b531ea1fafc",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-restored.png": "45896eaa9d485a98e09a078a64bd214b38b875acdbcd5d99b6320e70bd5df211",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-slow.png": "f1f25d53c7f193846deab8526cafb5f5eeab134f500d7b2a75e0e2ec8066a4f0",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-stopped.png": "999e78ca5053c187423453450bee229606f27b889ebff77db042ac8387773006",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-waking.png": "fcff0116192323b45da83570425e31cf8f014436122910a7eeefbbd3925450fc",
      "docs/plans/remote-session-reconnection/evidence/results/e2e-desktop.txt": "70915b14c6abd29537f907f48eb97ef2f389450cc0507d180530fcdfe4036dc9",
      "docs/plans/remote-session-reconnection/evidence/results/e2e-mobile.txt": "72ce3583cc685cdf90c3c27377d4dcef701494dbefab67e7cd6306a47ae41a56"
    },
    "verdict": "pass",
    "review": {
      "desktop/checking": {
        "capture": "docs/plans/remote-session-reconnection/evidence/captures/desktop-checking.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One scoped recovery line names the current step and keeps Details beside it.",
        "visual": "Only Luna shows the neutral checking notice; Opus has no marker and the draft editor is visible."
      },
      "desktop/slow": {
        "capture": "docs/plans/remote-session-reconnection/evidence/captures/desktop-slow.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The 15-second wait keeps one progress line and does not add controls.",
        "visual": "Draft text and attachment remain visible in the composer without horizontal overflow."
      },
      "desktop/blocked": {
        "capture": "docs/plans/remote-session-reconnection/evidence/captures/desktop-blocked.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "A definitive timeout replaces the spinner and offers only Details and Check again.",
        "visual": "Warning, next step and actions wrap inside the composer while Luna indicates attention in the tab."
      },
      "desktop/details": {
        "capture": "docs/plans/remote-session-reconnection/evidence/captures/desktop-details.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Details exposes stage, next step, files, output, history, connection and sync facts read-only.",
        "visual": "The popover stays anchored above the composer and its labels and values wrap cleanly."
      },
      "desktop/stopped": {
        "capture": "docs/plans/remote-session-reconnection/evidence/captures/desktop-stopped.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Verified stopped Luna offers one Resume action and Details with no Check again.",
        "visual": "Resume remains prominent above the preserved draft and attachment while sending is disabled."
      },
      "desktop/healthy-sibling": {
        "capture": "docs/plans/remote-session-reconnection/evidence/captures/desktop-healthy-sibling.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Opus stays interactive while only Luna carries the attention marker.",
        "visual": "Opus draft is editable and send is enabled; Luna shows an accessible warning mark in its tab."
      },
      "desktop/restored": {
        "capture": "docs/plans/remote-session-reconnection/evidence/captures/desktop-restored.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Verified recovery removes the notice and keeps the preserved draft unsent.",
        "visual": "Draft and attachment are restored with send enabled; no recovery banner or stale attention remains."
      },
      "phone/checking": {
        "capture": "docs/plans/remote-session-reconnection/evidence/captures/phone-checking.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One neutral checking row sits above the composer and names the preserved draft.",
        "visual": "The phone pill shows a spinner before Luna; transcript scrolls and the composer stays fixed."
      },
      "phone/slow": {
        "capture": "docs/plans/remote-session-reconnection/evidence/captures/phone-slow.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The 15-second delay keeps the same row and explains the wait without extra actions.",
        "visual": "Attachment and draft remain legible above the keyboard-safe composer with no horizontal overflow."
      },
      "phone/blocked": {
        "capture": "docs/plans/remote-session-reconnection/evidence/captures/phone-blocked.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "A definitive timeout replaces the spinner and exposes Check again and Details.",
        "visual": "The warning and actions wrap within the phone width; the pill shows a warning icon and name."
      },
      "phone/details": {
        "capture": "docs/plans/remote-session-reconnection/evidence/captures/phone-details.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Details uses one inset bottom drawer with a fixed title and one scrolling fact body.",
        "visual": "Drawer stays inside the viewport, the close target is touch-sized, and focus returns to Details."
      },
      "phone/stopped": {
        "capture": "docs/plans/remote-session-reconnection/evidence/captures/phone-stopped.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Verified stopped Luna offers one touch-sized Resume action with Details.",
        "visual": "Resume, the warning pill icon and the preserved draft remain readable within the phone width."
      },
      "phone/healthy-sibling": {
        "capture": "docs/plans/remote-session-reconnection/evidence/captures/phone-healthy-sibling.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The session picker keeps Opus interactive while labeling Luna as needing attention.",
        "visual": "Picker rows show names, order badges and icon labels without clipping or horizontal overflow."
      },
      "phone/restored": {
        "capture": "docs/plans/remote-session-reconnection/evidence/captures/phone-restored.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Verified recovery removes the notice and restores the preserved draft and attachment.",
        "visual": "The pill loses its warning icon, send becomes enabled, and the composer stays inside 393px."
      }
    }
  }
]
```
