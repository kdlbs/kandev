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
    ".changelog/pr-6129.json",
    "apps/backend/internal/agent/runtime/errors.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_adoption.go",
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
    "apps/web/hooks/domains/session/session-guard-refusal-status.ts",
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

Scenario checks passed on 2026-12-23 against the final worktree. Focused Vitest, static checks, public docs and both managed Playwright projects passed after the review fixes; the fourteen reviewed surface captures were refreshed under evidence/captures.

```json
[
  {
    "id": "timing",
    "attempt": 1,
    "revision": "5292bb9219da-dirty",
    "digest": "543b3b3670bea59a68f9aeba5d30fa01103188839db333da0e7d33ec96a7e9fd",
    "observed": "The focused recovery Vitest suite passed 110 tests and the additional retry, draft, indicator, composer, guard and Git-read suites passed 213 tests. Web lint, typecheck, i18n validation and public documentation validation passed. Timer transitions occur at 15 and 60 seconds, repeated polls keep the anchor, pending verification stays neutral while stalled recheckable state shows a visible Check again action and attention indicator, and paused Git reads preserve cached data and refresh once.",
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
      "apps/web/components/task/chat/chat-input-area.test.tsx",
      "apps/web/components/task/chat/remote-continuity-view.ts"
    ],
    "sha256": {
      "apps/web/components/task/chat/chat-input-area.test.tsx": "d78a77df36a3ffe4227155e5820f1e6704445d9fca66b664f8c0f9747a45b6e7",
      "apps/web/components/task/chat/composer-status-notices.test.tsx": "bc9bf7ab5ecc8c1462d1d974b224515f5c4695f1adc6da621581d30ebfcbcd57",
      "apps/web/components/task/chat/remote-continuity-summary.test.tsx": "88f42f6fcad04996823243baed2def8052b43f6be459db6cda0b43cee4751043",
      "apps/web/components/task/chat/remote-continuity-view.ts": "91a94f747332c966d327753d6e0e4bb15bbd8d984a9f4e0b1d91275466ac5054",
      "apps/web/components/task/chat/use-composer-props.test.tsx": "8bc2019031ada9e1d8025ef37603471e508f6823bf4811d67d46d74db7fef6eb",
      "apps/web/hooks/domains/session/use-recovery-progress-clock.ts": "2cce48a89cecd1764d170528f531b9bb9eb59092e9b7ead81e94664342126ad5",
      "apps/web/hooks/domains/session/use-session-git-reads-recovery.test.ts": "5769fa33c9115285f980d7246c19bebb7fd568c67ca5fefb31e3526bc87ecf65",
      "apps/web/hooks/domains/session/use-session-git-reads.test.ts": "06a9ef9988ce3f0868bf572d92f949835c6c9d7fc2dc3d7511643acbeace62aa",
      "apps/web/hooks/domains/session/use-session-resumption-guard-refusal.test.ts": "b66c50f1b3ae94de52c1ffaf3e9c5b4fd76a50a03ecb12094048271e02017ab2",
      "apps/web/lib/session-recovery-flow.test.ts": "3cc3a5501df0598b265c364ae151afabe605aaae3bf988e24c7a6b18b6506d52",
      "apps/web/lib/session-recovery-flow.ts": "9fb7f17a38249a156f2a357e8f2540c9e0f1d93bb5fd963417c9b3a51c4ab58a",
      "apps/web/lib/session-recovery-summary.ts": "8065b5ad6a493da3f8876b833ef682cce5d2734b240cfd1766cfd5a9d70a2834",
      "docs/plans/remote-session-reconnection/evidence/results/public-docs.txt": "ced9fe1bbd2692ad89ac17af81003d94a645fda32d01040f4e27df119ae9b968",
      "docs/plans/remote-session-reconnection/evidence/results/task03-vitest-extra.txt": "8305c0f42e846aa426f0c6911bb6ed12baa1a6d9ff1ffcc3f170f91dd066735a",
      "docs/plans/remote-session-reconnection/evidence/results/task03-vitest.txt": "3a77df89c9a7c9457e93c58fa36fa122807d9efe03bc0f58bdea60bf3a324697",
      "docs/plans/remote-session-reconnection/evidence/results/web-i18n.txt": "32a50c267ca09af57987b1c40c6735005e2628172a78a1926761b46b45f4635f",
      "docs/plans/remote-session-reconnection/evidence/results/web-lint.txt": "e8602a1fe366b84432e528a4e3330d64340f5624b556296afcb9105ac66ffbf5",
      "docs/plans/remote-session-reconnection/evidence/results/web-typecheck.txt": "0c2cd503b90139e797e00d3a202eaf0dc0f13b0df504538f10ca5aeb80023aaa"
    },
    "verdict": "pass"
  },
  {
    "id": "shared-restart",
    "attempt": 1,
    "revision": "5292bb9219da-dirty",
    "digest": "543b3b3670bea59a68f9aeba5d30fa01103188839db333da0e7d33ec96a7e9fd",
    "observed": "The managed Chromium spec passed both tests including the shared restart journey (14.4s; 20.0s total) and mobile-chrome passed its restart journey (27.8s; 30.1s total). A real isolated backend restart preserved both conversations, ownership, queue state and file hashes. Synthetic provider proof was withheld once and attached once while Opus was selected; two retry_connection requests were held, one explicit message.add produced one user message, queue/drafts/attachments survived reload, neutral waking assertions passed before blockers turned amber, and stopped-only Resume was shown. Fresh captures were produced for all eighteen desktop/phone surfaces with no horizontal overflow.",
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
      "apps/web/components/task/chat/remote-continuity-view.ts": "91a94f747332c966d327753d6e0e4bb15bbd8d984a9f4e0b1d91275466ac5054",
      "apps/web/components/task/session-recovery-indicator.tsx": "4fe2d21e99404c52c56cf095403030d8f76c7d2d3adac194097b4dd9376e626e",
      "apps/web/e2e/helpers/remote-continuity-restart-fixture.ts": "3a7c9826ddc79c31d8f251026d3d30fd42e0637501c7c17799c0552e854d0525",
      "apps/web/e2e/helpers/remote-continuity-restart-transport.ts": "7537709aade5a4daacb3d27ec027efef52b42310db493b9e6f910796f87d5728",
      "apps/web/e2e/helpers/remote-continuity-restart-ui.ts": "5b4d54cd9551c9e95b3fd168ed48212982e52a4c1d244e45159643c7df63300f",
      "apps/web/e2e/helpers/remote-continuity-restart.ts": "c4d1f89263c98ca96cb2f1f8cf5f9ffad46dc878beaaca763ac044d1a3367565",
      "apps/web/e2e/tests/system/mobile-restore-reconnect.spec.ts": "9c5a7e8dce0a28312bfad7390d64e1c273f3cd5c545826263382752dc439036e",
      "apps/web/e2e/tests/system/restore-reconnect.spec.ts": "58f518bb41cd7b99727821f6202d80b2a910a676838a1cec451a348163df7408",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-blocked.png": "afa46a75865b0e663863c470100965deb22197d8bf43fa70e72fe284b3581d49",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-checking.png": "1ada86ed3ffe63d0b2f4ed7cf95bb9352c17435e2d934aebbf97430904c01959",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-cloud.png": "9e0f4ed734596367bc7e4b58efbb37f8ddbb59f1f6383dae4ed4eafb167e767c",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-details.png": "63a641c6aa2ce58fca73606e97567db37ac3de361300e08681610d9a80d1b18a",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-healthy-sibling.png": "59be01e2facdb8335da72e5dd48d961689478ba1b95fb591c9231a8ae77c0b26",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-restored.png": "fb9c058bd48bf68f29a7406372a9758b25ffe9f45781ae3b747fc8a32be8449b",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-slow.png": "34e3715f5905a2a34ab85ef9accee8c18b76cbb5f0ac7ba08f0395e859fb1846",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-stopped.png": "5a3a855cb7a14feae4bbeddb935af15f1f7c45a364a94f155c45ee56e9e6ea25",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-waking.png": "5c79108fec4b2288e83f9f782f1a8cc9664f21000d857765e6c46e69f3a0e10e",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-blocked.png": "3714a4612939cb246aab7f9d94c31f17d481ec49f8dbc49df1a6b61dcb822b2b",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-checking.png": "a6b0ca12eaad1d17bb9303949b6d5158819f9bb02522f5f8b02aba53afe1fd47",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-cloud.png": "c370ae873c51c2b3246d164af255d6b7c14383477a925c0315d3d280be849ced",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-details.png": "71cea9c113e57a8fd3eeafe79eb060bde3ac05fab54fd3998033d5e351bdc537",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-healthy-sibling.png": "a1612feed0ec8b813c93f1c55f2745206be430bbc5d6d5cae1aa78a8cde536c3",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-restored.png": "45896eaa9d485a98e09a078a64bd214b38b875acdbcd5d99b6320e70bd5df211",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-slow.png": "fec3adb67ed2a3ed182662c6243bda517dcdd824e4c44c415aa6f3a86b663034",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-stopped.png": "e9df07d4569ac94bf94b18588c2786b4519c0a3823933a707eb5615d07601966",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-waking.png": "a63a3f3ae39c870141a240105613f21c19bbf2d287a0516e514778e375a1dd57",
      "docs/plans/remote-session-reconnection/evidence/results/e2e-desktop.txt": "050962a4d2f6372717d3bc74a8c3c182482eea5fa87b62941ca2230e536310c5",
      "docs/plans/remote-session-reconnection/evidence/results/e2e-mobile.txt": "e375cda0134514ea2026b83488e2e5027e886708d31ee09148d42374ba8c1b4a"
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
