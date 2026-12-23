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
    ".github/scripts/backend-tests-workflow-contract_test.py",
    ".github/workflows/backend-tests.yml",
    ".changelog/pr-6129.json",
    "apps/backend/internal/agent/runtime/errors.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_adoption.go",
    "apps/backend/internal/agent/runtime/lifecycle/e2e_continuity_sprites_provider.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_plugin_parked_recovery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_foreground_wake_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_provider_boundary_recovery_test.go",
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
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_wake_late_join_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/task08_remote_recovery_test.go",
    "apps/backend/internal/agent/runtime/runtime.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/backendapp/agents.go",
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
    "apps/pnpm-lock.yaml",
    "apps/web/app/coordinator/copilot/coordinator-copilot.test.tsx",
    "apps/web/components/quick-chat/quick-chat-session-view.test.tsx",
    "apps/web/components/recovery-details-control.tsx",
    "apps/web/components/task/changes-panel.tsx",
    "apps/web/components/task/chat/chat-input-area-transform-outgoing.test.tsx",
    "apps/web/components/task/chat/chat-input-area.test.tsx",
    "apps/web/components/task/chat/chat-input-area.tsx",
    "apps/web/components/task/chat/chat-input-container.tsx",
    "apps/web/components/task/chat/composer-status-notices.test.tsx",
    "apps/web/components/task/chat/composer-status-notices.tsx",
    "apps/web/components/task/chat/messages/action-message-recovery.test.tsx",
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
    "apps/web/e2e/helpers/remote-continuity-agentctl.ts",
    "apps/web/e2e/helpers/remote-continuity-restart-database.ts",
    "apps/web/e2e/helpers/remote-continuity-restart-fixture.ts",
    "apps/web/e2e/helpers/remote-continuity-restart-transport.ts",
    "apps/web/e2e/helpers/remote-continuity-restart-ui.ts",
    "apps/web/e2e/helpers/remote-continuity-restart-workspace.ts",
    "apps/web/e2e/helpers/remote-continuity-restart.ts",
    "apps/web/e2e/tests/system/mobile-restore-reconnect.spec.ts",
    "apps/web/e2e/tests/system/restore-reconnect.spec.ts",
    "apps/web/hooks/domains/session/session-git-read.ts",
    "apps/web/hooks/domains/session/session-guard-refusal-status.ts",
    "apps/web/hooks/domains/session/session-recovery-failure.ts",
    "apps/web/hooks/domains/session/use-cumulative-diff.ts",
    "apps/web/hooks/domains/session/use-queue-mutations.ts",
    "apps/web/hooks/domains/session/use-queue-refetch-race.test.ts",
    "apps/web/hooks/domains/session/use-queue-reorder.test.ts",
    "apps/web/hooks/domains/session/use-queue-retry.test.ts",
    "apps/web/hooks/domains/session/use-queue.plan-comments.test.ts",
    "apps/web/hooks/domains/session/use-queue.test.ts",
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
    "apps/web/package.json",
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

After the rebase onto 4efb6ccd6a, the application tree matched the previous candidate combined with main. The integrated gate now limits PostgreSQL package concurrency to two because parallel schema setup exhausted the shared lock table. All 34 backend workflow contract tests passed. TestUsageHistorySegmentsDisjointCollectorsReview passed three times with the race detector against disposable PostgreSQL 16. The three focused session resumption and continuity suites passed 111 tests. Browser evidence below is retained from the unchanged recovery UI and fixtures.

Scenario checks passed on 2026-12-23 against the final worktree. Focused Vitest, static checks, public docs and both managed Playwright projects passed after the review fixes. The eighteen reviewed surface captures were refreshed under evidence/captures.

```json
[
  {
    "id": "timing",
    "attempt": 1,
    "revision": "817125ddbd-dirty",
    "digest": "4a8ac61240d1fb070f7e275a671f99cc198d34bf1254c1c4c84a230a35361e56",
    "observed": "The focused recovery suite passed 112 tests. Another 335 tests covered desktop tabs, phone pickers, drafts, queue operations, send guards and Git reads. The session marker advanced with the composer at the 60-second threshold without a store update. Native interrupted delivery kept its existing controls. Web lint, typecheck and localization validation passed.",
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
      "apps/web/components/task/chat/remote-continuity-summary.test.tsx": "658edf892bd72f7ca925ad8f727cd38c92e674319bf4a22162789210e96140c1",
      "apps/web/components/task/chat/remote-continuity-view.ts": "9a3732f06e838f792e5d43244a648cc45a1e91edcc95afb61323bf55cc69e2fd",
      "apps/web/components/task/chat/use-composer-props.test.tsx": "01598cf0492f24d423e0f714017c8215d310ce7a8a6fc4310c182005e63fd8b1",
      "apps/web/hooks/domains/session/use-recovery-progress-clock.ts": "2cce48a89cecd1764d170528f531b9bb9eb59092e9b7ead81e94664342126ad5",
      "apps/web/hooks/domains/session/use-session-git-reads-recovery.test.ts": "5769fa33c9115285f980d7246c19bebb7fd568c67ca5fefb31e3526bc87ecf65",
      "apps/web/hooks/domains/session/use-session-git-reads.test.ts": "06a9ef9988ce3f0868bf572d92f949835c6c9d7fc2dc3d7511643acbeace62aa",
      "apps/web/hooks/domains/session/use-session-resumption-guard-refusal.test.ts": "9d7e79f03829a63713b5390c39bd3b709e2e911fea8621ee0f0c876aea0daa49",
      "apps/web/lib/session-recovery-flow.test.ts": "3cc3a5501df0598b265c364ae151afabe605aaae3bf988e24c7a6b18b6506d52",
      "apps/web/lib/session-recovery-flow.ts": "e6bb7082e11872cce6d65b11c1fc3895d0d4e727a9b2092691703608e359322b",
      "apps/web/lib/session-recovery-summary.ts": "8065b5ad6a493da3f8876b833ef682cce5d2734b240cfd1766cfd5a9d70a2834",
      "docs/plans/remote-session-reconnection/evidence/results/public-docs.txt": "ced9fe1bbd2692ad89ac17af81003d94a645fda32d01040f4e27df119ae9b968",
      "docs/plans/remote-session-reconnection/evidence/results/task03-vitest-extra.txt": "4e10588540d2b49779b5150450f1b60c76af155e3334dcdad6b1a3cfd711a68a",
      "docs/plans/remote-session-reconnection/evidence/results/task03-vitest.txt": "d2c75236027adc0e75e1036a35e698167f1c42b5c350d0bb5d98a0c9e7d8f0ff",
      "docs/plans/remote-session-reconnection/evidence/results/web-i18n.txt": "b8636da611d39521e4f42f5c53d60fdc744fec0599565b9809e1125da288370a",
      "docs/plans/remote-session-reconnection/evidence/results/web-lint.txt": "e8602a1fe366b84432e528a4e3330d64340f5624b556296afcb9105ac66ffbf5",
      "docs/plans/remote-session-reconnection/evidence/results/web-typecheck.txt": "0c2cd503b90139e797e00d3a202eaf0dc0f13b0df504538f10ca5aeb80023aaa"
    },
    "verdict": "pass"
  },
  {
    "id": "shared-restart",
    "attempt": 1,
    "revision": "817125ddbd-dirty",
    "digest": "4a8ac61240d1fb070f7e275a671f99cc198d34bf1254c1c4c84a230a35361e56",
    "observed": "Chromium and mobile Chrome passed the managed restart journey. Both sessions used one retained workspace and separate authenticated local controller endpoints. The UI previews injected timing and stopped states. Both Check again requests reached the restarted backend and returned blocked then attached, with one observed wake. Reloading without overrides showed verified history. Ownership, file hash, queue entries and drafts survived. One explicit send persisted one new user message and delivered one prompt with the preserved attachment to Luna. The stopped preview verifies the Resume control only. The separate native resume journey passed on desktop and phone. No live Sprite was used.",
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
      "apps/web/e2e/tests/system/mobile-restore-reconnect.spec.ts",
      "apps/web/e2e/helpers/remote-continuity-agentctl.ts",
      "apps/web/e2e/helpers/remote-continuity-restart-database.ts",
      "apps/web/e2e/helpers/remote-continuity-restart-workspace.ts",
      "apps/backend/internal/agent/runtime/lifecycle/e2e_continuity_sprites_provider.go"
    ],
    "sha256": {
      "apps/web/components/recovery-details-control.tsx": "359d2a91f92b92df7bee50dc4ce7b4cbce94019fbec949b7bbd9574e5eb2d42e",
      "apps/web/components/task/chat/remote-continuity-summary.tsx": "8b155ea19b33b0c4198b878392c323bc5dfb98f8edb3ab56f4e2a30c0d070d7c",
      "apps/web/components/task/chat/remote-continuity-view.ts": "9a3732f06e838f792e5d43244a648cc45a1e91edcc95afb61323bf55cc69e2fd",
      "apps/web/components/task/session-recovery-indicator.tsx": "207c2d1d878d70ed76e16f9665d50a522892137cb0c73d6617ceccd78815f529",
      "apps/web/e2e/helpers/remote-continuity-restart-fixture.ts": "482524a18556f613d820e668847f33c0f5171dac3ffe8621340c58407efc9d9e",
      "apps/web/e2e/helpers/remote-continuity-restart-transport.ts": "40f4b53f942ba47b6a05113c75bf3a9c135bd0d14ca46c14108c1ab76b22f868",
      "apps/web/e2e/helpers/remote-continuity-restart-ui.ts": "56d7357c94b511d2719e0f6e28ec8f2c173341a8db04818b9297c17d58ec533e",
      "apps/web/e2e/helpers/remote-continuity-restart.ts": "ac0f536e061738125b0380f7964fb7f8c40d8656a3da58641bde3b3afc31d9ab",
      "apps/web/e2e/tests/system/mobile-restore-reconnect.spec.ts": "74baf48174a88e0b8c252ee19facefb23eceffe0358cd391938b7ed16c8a0af1",
      "apps/web/e2e/tests/system/restore-reconnect.spec.ts": "50b97ad392a45bfcf35c45ac7fe532ebc2917b87c5e0efa8c9bb7f200d324347",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-blocked.png": "2d53977fde2fcf6ed8348702985bf8807acfbcce393a2cb7947a8bd4d9b7aff7",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-checking.png": "cb59956fe7c1ce71a1582abc7cabe44e949e3d3bed28eff121d94d80bbff8796",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-cloud.png": "972d52e28da8539e4497a1e5badd7ec899a5807340717f7efdabbfa63d38ff5d",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-details.png": "4cf9528d89d6ff592d3403d2f56d85e5b2c0765863fb4d1cd346f38201e13929",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-healthy-sibling.png": "dad701ec884f3c0493e051df5c795f031a7453ab0bc8df796db966a431cd24be",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-restored.png": "f5333903a747d59ade02c6aea1b8a6739f23bddd3600fb2af07d1a0e1e36aaa3",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-slow.png": "070495215f030d9aa02940a4b936693e0de6cc2f1e948b4e1e57772bf4cea4b7",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-stopped.png": "745515a3f8bb41b10e404329619289e372819f9df9a525665ce0db0b3c5ee65e",
      "docs/plans/remote-session-reconnection/evidence/captures/desktop-waking.png": "bcc8fa1b31b67bdbaddab5e996095a8c6ba8bfb1bb04c3bc3a54d9fa6ec77059",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-blocked.png": "d917dbc009c46fc5b1d9f6f423d7060458fd9ad8e7717bfbbf24d3191c585224",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-checking.png": "d725eb0d0294a906454c2a5a89f90308b4b176248f8452fa4f0aee7e84ca50f5",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-cloud.png": "5caaaa60174eaba4fe520b83fc9f53c5e4b41daff801dd3e7ef7d1b8dc8e78c1",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-details.png": "3a1d5ba17a5a855993f0f574ee194cadbdeae341aa2d60542d6f8b9ee224dbeb",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-healthy-sibling.png": "87a3bdb4dae9f2127f484b537debcbcd771a7396fb681fba35948e115130dbb4",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-restored.png": "67bcee9e3550ffb45b8f3dbae91793829f88ef0f7d374164cc12bf8cd34feeee",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-slow.png": "2379b6ddbac7254e83d5966ccbaade3f55ea83ad2408568941e6e79db9118c4b",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-stopped.png": "94564ccf4fa0604ff51f92c5e5b391d95a7c399f6ae934ffba7f8d7b086b1767",
      "docs/plans/remote-session-reconnection/evidence/captures/phone-waking.png": "6bcf1e3a2330254b727a45431582c659013b6b2093915d47373462d9fcebe4ec",
      "docs/plans/remote-session-reconnection/evidence/results/e2e-desktop.txt": "f3cc6dfcd7cf3115cfb131c2e6fc91863e778d88085219dbd726755e93bead18",
      "docs/plans/remote-session-reconnection/evidence/results/e2e-mobile.txt": "81c7875f36b11dd8eb22dc0af2b198032b0f59c939b45ba45599645d9c9f8516",
      "apps/web/e2e/helpers/remote-continuity-agentctl.ts": "fbc124e040a0015823816a0176a13560789aa82c48e46933dd5434b89a08582e",
      "apps/web/e2e/helpers/remote-continuity-restart-database.ts": "dc96322130ff18ff0ef06096c307b50288d029912d70c3ddacc62ec84828672e",
      "apps/web/e2e/helpers/remote-continuity-restart-workspace.ts": "723fb6652cb7f1e0aebf764e3db71206618548dfaab5f2c17e0df56c2c3f1fec",
      "apps/backend/internal/agent/runtime/lifecycle/e2e_continuity_sprites_provider.go": "d4d7c4f68c31bfd53c0bd8a8e78279b9102e39a813b63dc68035e914f4a2bf7a"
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
