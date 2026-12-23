---
id: "06-integrated-failure-ux-and-workspace-e2e"
specification_version: 1
title: "Run integrated desktop and phone failure UX and workspace continuity E2E verification"
status: done
wave: 2
depends_on:
  - "01-prepare-ansi-dedup-and-sprites-exit-hint"
  - "02-pre-attachment-failure-ux-and-recovery-copy"
  - "03-topbar-cloud-disclosure-continuity"
  - "04-task-environment-workspace-reads"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SPRITE-RUNTIME-001
  - REQ-EXECUTORS-TASK-STATUS-001
  - REQ-PLATFORM-REMOTE-CONTINUITY-005
  - REQ-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006
  - REQ-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-001
  - REQ-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002
acceptance_criteria:
  - AC-EXECUTORS-SPRITE-RUNTIME-001.4
  - AC-EXECUTORS-TASK-STATUS-001.3
  - AC-PLATFORM-REMOTE-CONTINUITY-005.5
  - AC-PLATFORM-REMOTE-CONTINUITY-005.7
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.1
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.12
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.13
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.17
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.28
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.34
  - AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-001.5
  - AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002.2
system_design:
  - ../../specs/executors/system-design/sprite-runtime.md
  - ../../specs/executors/system-design/task-status-indicators.md
  - ../../specs/platform/system-design/remote-executor-continuity.md
  - ../../specs/agents/system-design/session-recovery-failures.md
  - ../../specs/tasks/system-design/additional-session-workspace-reuse.md
---

# Task 06: Run integrated desktop and phone failure UX and workspace continuity E2E verification

## Summary

Verify the integrated user-facing fixes across real built desktop (`chromium`) and phone (`mobile-chrome`) Playwright runs, confirming ANSI-free deduplicated prepare failures, single recovery card without false continuity banners or contradictions, persistent topbar cloud disclosure across session switches, and live shared workspace browsing from a failed sibling session tab.

## In scope

- Extend `apps/web/e2e/tests/chat/setup-recovery.spec.ts` (desktop) and `apps/web/e2e/tests/task/mobile-launch-failure-recovery.spec.ts` (phone) to verify:
  - ANSI-free deduplicated prepare failure display.
  - Absence of `"Saved messages haven't been checked"` banner, duplicate `<RecoveryHistory>` row, and contradictory `workspace_restorable === false` copy on fresh pre-attachment failures.
  - Topbar cloud disclosure (`executor-settings-button` on desktop, `remote-cloud-tooltip` trigger >=44px on phone) stays visible across session switches and new profile launches.
  - Mixed-state sibling session workspace visibility (live sibling keeps `Files` populated when viewing a failed sibling tab).
  - Zero document horizontal overflow and >=44px touch target bounds on `mobile-chrome`.
- Rebuild backend and web production assets (`make build-backend && make build-web`) before running the managed Playwright specs.

## Out of scope

- Live external Sprites.dev cloud provisioning tests (require external provider credentials; covered by Go unit/integration tests in `01` and `05`).

## Acceptance

- Desktop `setup-recovery.spec.ts` passes against the rebuilt binary/SPA verifying ANSI-free deduplicated prepare failure, single recovery surface, persistent cloud indicator, and shared sibling workspace view.
- Mobile `mobile-launch-failure-recovery.spec.ts` passes on `mobile-chrome` verifying phone recovery hierarchy, >=44px touch targets on primary action / details / cloud drawer trigger, and zero horizontal overflow (`scrollWidth <= clientWidth`).

## ASCII UI preview

Covers all combined views `UI-01`, `UI-02`, `UI-03`, and `UI-04` in [plan.md](plan.md#ascii-ui-preview) against live rendered desktop and phone viewports.

## Scenarios

```json
{"version":1,"inputs":["Makefile","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations_test.go","apps/backend/internal/orchestrator/remote_continuity_projection.go","apps/backend/internal/orchestrator/remote_continuity_preparation_test.go","apps/backend/internal/backendapp/git_status_sources.go","apps/backend/internal/backendapp/helpers.go","apps/backend/internal/agent/handlers/git_handlers.go","apps/backend/internal/agent/handlers/git_handlers_test.go","apps/backend/internal/agent/handlers/workspace_file_handlers.go","apps/backend/internal/agent/handlers/workspace_file_handlers_test.go","apps/backend/internal/task/handlers/workspace_file_http_handlers.go","apps/web/components/session/prepare-progress.tsx","apps/web/components/session/prepare-progress.test.tsx","apps/web/components/task/chat/remote-continuity-view.ts","apps/web/components/task/chat/remote-continuity-summary.test.tsx","apps/web/components/task/chat/messages/action-message.tsx","apps/web/components/task/chat/messages/action-message-recovery-history.tsx","apps/web/components/task/chat/messages/action-message.test.tsx","apps/web/components/task/chat/session-bootstrap-recovery-model.ts","apps/web/components/task/chat/session-bootstrap-recovery-model.test.ts","apps/web/components/task/chat/session-recovery-model.ts","apps/web/components/task/chat/session-recovery-model.test.ts","apps/web/components/task/chat/session-recovery-card.test.tsx","apps/web/components/task/chat/session-recovery-choice.ts","apps/web/components/task/chat/session-recovery-choice-kinds.ts","apps/web/components/task/task-page-inner-helpers.ts","apps/web/components/task/task-page-inner-helpers.test.ts","apps/web/components/task/task-page-inner.tsx","apps/web/components/task/task-top-bar.tsx","apps/web/components/task/task-top-bar.test.tsx","apps/web/components/task/executor-settings-button.tsx","apps/web/components/task/executor-settings-button.test.tsx","apps/web/components/task/mobile/session-mobile-top-bar.tsx","apps/web/components/task/mobile/session-mobile-top-bar.test.tsx","apps/web/components/task/file-browser-load-state.tsx","apps/web/components/task/file-browser-load-state.test.tsx","apps/web/components/task/task-changes-panel.tsx","apps/web/components/task/changes-panel-body.tsx","apps/web/src/locales/en/task.json","apps/web/src/locales/fr/task.json","apps/web/src/locales/ja/task.json","apps/web/src/locales/ko/task.json","apps/web/src/locales/pseudo/task.json","apps/web/src/locales/pt-pt/task.json","apps/web/src/locales/zh-cn/task.json","apps/web/src/locales/zh-hk/task.json","apps/web/src/locales/zh-tw/task.json","apps/web/e2e/tests/chat/setup-recovery.spec.ts","apps/web/e2e/tests/task/mobile-launch-failure-recovery.spec.ts","apps/backend/internal/agent/handlers/read_only_workspace_reuse_test.go","apps/backend/internal/agent/runtime/lifecycle/manager_execution.go","apps/backend/internal/agent/runtime/lifecycle/prepare_output.go","apps/backend/internal/agent/runtime/lifecycle/prepare_output_test.go","apps/backend/internal/agent/runtime/lifecycle/read_only_workspace_execution.go","apps/backend/internal/task/workspacesource/source.go","apps/web/components/session/prepare-progress-status.ts","apps/web/components/task/chat/last-agent-error-notice.tsx","apps/web/components/task/chat/message-list-shared.test.tsx","apps/web/components/task/chat/session-bootstrap-cause-detail-fields.ts","apps/web/components/task/chat/session-recovery-card-workspace-recovery.test.tsx","apps/web/components/task/chat/session-recovery-card.tsx","apps/web/components/task/file-browser-content-area.tsx","apps/web/components/task/file-browser-data.ts","apps/web/components/task/file-browser-hooks.ts","apps/web/components/task/file-browser-parts.tsx","apps/web/components/task/file-browser-refresh-freshness.test.ts","apps/web/components/task/file-browser-render-identity.test.tsx","apps/web/components/task/file-browser-responsive.test.tsx","apps/web/components/task/file-browser-restore-expanded.test.tsx","apps/web/components/task/file-browser-restore-loader.test.tsx","apps/web/components/task/file-browser.tsx","apps/web/components/task/recovery-actions.tsx","apps/web/components/task/use-changes-inline-commit-details.ts","apps/web/e2e/helpers/remote-failure-fixture.ts","apps/web/e2e/helpers/session-error-recovery-ui.ts","apps/web/e2e/tests/task/launch-failure-recovery.spec.ts","apps/web/hooks/domains/session/use-commit-detail.ts","apps/web/hooks/domains/session/use-commit-diff.ts","apps/web/hooks/domains/session/use-session-agentctl.test.ts","apps/web/hooks/domains/session/use-session-agentctl.ts","apps/web/lib/session-last-agent-error.ts","apps/web/lib/state/hydration/hydrator.test.ts","apps/web/lib/state/hydration/hydrator.ts","apps/web/e2e/helpers/automatic-recovery-owner.ts","apps/web/e2e/tests/session/mobile-session-error-recovery-ui.spec.ts","apps/web/e2e/tests/session/mobile-workspace-unavailable-recovery.spec.ts","apps/web/e2e/tests/session/session-error-recovery-ui.spec.ts","scripts/check-make-shells"],"scenarios":[{"id":"integrated-desktop-failure-ux-and-workspace","ac":["AC-EXECUTORS-SPRITE-RUNTIME-001.4","AC-EXECUTORS-TASK-STATUS-001.3","AC-PLATFORM-REMOTE-CONTINUITY-005.5","AC-PLATFORM-REMOTE-CONTINUITY-005.7","AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.1","AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.12","AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.13","AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.17","AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.28","AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-001.5","AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002.2"],"owner":"06-integrated-failure-ux-and-workspace-e2e","cadence":"integrated","setup":"built kandev binary and SPA with seeded remote prepare failure and mixed-state live+failed sibling sessions","action":"open failed session, inspect prepare card and recovery card, switch tabs across sibling sessions, and open Files panel","expected":"zero ANSI escapes, single recovery card with non-contradictory copy, no false continuity banner, persistent topbar cloud icon, and live task Files tree on failed sibling tab","check":"managed Playwright chromium run of setup-recovery.spec.ts","surfaces":["desktop/prepare-progress","desktop/recovery-card","desktop/task-topbar","desktop/files-panel"]},{"id":"integrated-phone-failure-ux-and-cloud-drawer","ac":["AC-PLATFORM-REMOTE-CONTINUITY-005.5","AC-PLATFORM-REMOTE-CONTINUITY-005.7","AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.34","AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-001.5","AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002.2"],"owner":"06-integrated-failure-ux-and-workspace-e2e","cadence":"integrated","setup":"built kandev binary and SPA on Pixel 5 mobile-chrome viewport with remote setup failure and a failed sibling sharing a live task environment","action":"inspect prepare failure, recovery card, and mobile topbar cloud drawer trigger across tab switch, then reopen the failed sibling and open Files","expected":"single recovery card without false continuity banner, >=44px touch targets for primary recovery button and cloud trigger, document scrollWidth <= clientWidth, and populated shared workspace Files tree on the failed sibling","check":"managed Playwright mobile-chrome run of mobile-launch-failure-recovery.spec.ts","surfaces":["phone/prepare-progress","phone/recovery-card","phone/mobile-topbar","phone/files-view"]}]}
```

## Verification

Highest-risk journey: switching between a live sibling session and a failed remote session on desktop and phone after reload — plausible failure is a stale per-session null status hiding the cloud icon, a false continuity banner flashing, or `Files` regressing to `Workspace unavailable`. Expected proof: passing managed Playwright `chromium` and `mobile-chrome` runs against freshly rebuilt backend and web artifacts.

```bash
make install-web && \
make build-web && \
make -C apps/backend build-dev build-e2e-delivery-fixture build-e2e-send-now-fixture e2e-plugin-package && \
(cd apps/web && pnpm exec playwright test --config e2e/playwright.config.ts --workers=1 --project=chromium e2e/tests/chat/setup-recovery.spec.ts) && \
(cd apps/web && pnpm exec playwright test --config e2e/playwright.config.ts --workers=1 --project=mobile-chrome e2e/tests/task/mobile-launch-failure-recovery.spec.ts)
```

## Files likely touched

- `apps/web/e2e/tests/chat/setup-recovery.spec.ts`
- `apps/web/e2e/tests/task/mobile-launch-failure-recovery.spec.ts`

## Dependencies

- `01-prepare-ansi-dedup-and-sprites-exit-hint`
- `02-pre-attachment-failure-ux-and-recovery-copy`
- `03-topbar-cloud-disclosure-continuity`
- `04-task-environment-workspace-reads`

## Risks

- Rebuilding web/backend artifacts is mandatory before running Playwright so tests do not run against stale embedded SPA assets.

## Parallelism

`sequential`

## Inputs

- `docs/plans/remote-executor-failure-ux-and-workspace-continuity/plan.md`
- `apps/web/e2e/tests/chat/setup-recovery.spec.ts`
- `apps/web/e2e/tests/task/mobile-launch-failure-recovery.spec.ts`

## Results

Implemented and verified against freshly rebuilt backend, fixtures, and production SPA.

- Added `apps/web/e2e/helpers/remote-failure-fixture.ts` to seed a fresh remote Sprites prepare failure (`FAILED`, full `prepare_result` with ANSI output, bootstrap `last_agent_error`, recovery action message, optional sibling) and a failed sibling sharing a live task environment.
- Extended desktop `setup-recovery.spec.ts` with:
  - fresh remote prepare failure (ANSI-free output, single failed-step error `<pre>`, single recovery card, `Retry setup`, no continuity warning, no active history row, cloud indicator across sibling tab switches);
  - task `Files` populated when switching to a failed sibling sharing a live environment, including direct reload/reopen via `/t/:taskId?sessionId=<failedSiblingId>`.
- Extended phone `mobile-launch-failure-recovery.spec.ts` with the fresh remote setup failure flow and verified ANSI-free content, single recovery card, touch targets >= 44px for Retry setup / Technical details / cloud trigger, and zero document horizontal overflow, plus a failed-sibling shared workspace Files check.
- Review follow-up adds read-only file-browser behavior for failed tabs, preserves distinct preparation diagnostics, restores the recovery-card remediation fallback, distinguishes OpenCode capability probe failures, localizes stage-specific OpenCode guidance across all locales, and documents the phone shared-workspace journey.
- Updated touched recovery specs (`launch-failure-recovery.spec.ts`, `mobile-launch-failure-recovery.spec.ts`, `helpers/session-error-recovery-ui.ts`) for the active recovery row suppression contract.
- Fixed integration gaps found during verification: frontend session hydration backfills `prepareProgress` from the active session's full `prepare_result` metadata on cold boot (`hydrator.ts`); `ResolveReadOnlyWorkspaceExecution` uses status-based liveness (allowing live restored executions, rejecting dead/failed ones) instead of skipping failed sessions' own rows; and frontend failed-tab shared-environment readiness keeps Files available when a live sibling exists while failed tabs without a live sibling still show `WorkspaceUnavailable` with the recovery owner link.

Verification commands (from `apps/web`, using the repository Playwright config):

- `pnpm exec playwright test --config e2e/playwright.config.ts --workers=1 --project=chromium e2e/tests/chat/setup-recovery.spec.ts` -> 6 passed.
- `pnpm exec playwright test --config e2e/playwright.config.ts --workers=1 --project=mobile-chrome e2e/tests/task/mobile-launch-failure-recovery.spec.ts` -> 5 passed.
- `pnpm exec playwright test --config e2e/playwright.config.ts --workers=1 --project=chromium e2e/tests/task/launch-failure-recovery.spec.ts` -> 4 passed.
- `pnpm exec playwright test --config e2e/playwright.config.ts --workers=1 --project=chromium e2e/tests/session/session-error-recovery-ui.spec.ts` -> 10 passed.
- `pnpm exec playwright test --config e2e/playwright.config.ts --workers=1 --project=mobile-chrome e2e/tests/session/mobile-session-error-recovery-ui.spec.ts` -> 10 passed.

```json
[
  {
    "id": "integrated-desktop-failure-ux-and-workspace",
    "attempt": 1,
    "revision": "de3bedc9cb0afdfd35c791652fd76989b558c877",
    "digest": "96e6cad0468e9bd2e9cd100a932c7e933e9caef9df7afb2edc55bc70b351d2ef",
    "observed": "Managed Chromium setup-recovery.spec.ts passed 6/6 against rebuilt backend, fixtures, and production SPA, covering fresh remote prepare failure, ANSI-free recovery card, cloud indicator across sibling tabs, and shared failed-sibling Files reload.",
    "evidence": [
      "apps/web/e2e/tests/chat/setup-recovery.spec.ts",
      "apps/web/e2e/helpers/remote-failure-fixture.ts",
      "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/fresh-remote-setup-failure-desktop.png",
      "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/shared-workspace-failed-sibling-desktop.png"
    ],
    "verdict": "pass",
    "review": {
      "desktop/prepare-progress": {
        "capture": "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/fresh-remote-setup-failure-desktop.png",
        "simplicity": "The expanded prepare panel shows one concise failed-step error and the recovery card below it.",
        "simplicity_verdict": "pass",
        "visual": "The desktop prepare panel has no ANSI tokens or duplicated summary block and keeps the retry action visible.",
        "visual_verdict": "pass"
      },
      "desktop/recovery-card": {
        "capture": "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/fresh-remote-setup-failure-desktop.png",
        "simplicity": "The desktop recovery card is the single active failure surface with Retry setup and collapsed technical details.",
        "simplicity_verdict": "pass",
        "visual": "The card renders cleanly with the amber warning banner and no clipped text.",
        "visual_verdict": "pass"
      },
      "desktop/task-topbar": {
        "capture": "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/fresh-remote-setup-failure-desktop.png",
        "simplicity": "The desktop task topbar keeps the cloud disclosure next to the task title while opening a failed session.",
        "simplicity_verdict": "pass",
        "visual": "The topbar cloud control is visible and does not collide with task title or status controls.",
        "visual_verdict": "pass"
      },
      "desktop/files-panel": {
        "capture": "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/shared-workspace-failed-sibling-desktop.png",
        "simplicity": "The desktop Files panel shows the shared live workspace tree for a failed sibling without write actions.",
        "simplicity_verdict": "pass",
        "visual": "The Files tree is populated and readable with no workspace-unavailable message.",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "apps/web/e2e/tests/chat/setup-recovery.spec.ts": "97016f0a816bbb9c63fdf301016423f7ff5eb8d5341ac205adad9cb21009a9ce",
      "apps/web/e2e/helpers/remote-failure-fixture.ts": "8c58764d303f402d226938022f4e05fe0c4cf00cf6b11dee71290e9c8bf4583f",
      "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/fresh-remote-setup-failure-desktop.png": "962f93f09d5a7e7b9b9bf4781989f57e0f7b825e18779ec7d20d757b63874c9b",
      "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/shared-workspace-failed-sibling-desktop.png": "2a4ad5f455cf3ec56d3c6d020aed6f80c82fa837c80c43d6f45a3c290ee3d4f7"
    }
  },
  {
    "id": "integrated-phone-failure-ux-and-cloud-drawer",
    "attempt": 1,
    "revision": "de3bedc9cb0afdfd35c791652fd76989b558c877",
    "digest": "96e6cad0468e9bd2e9cd100a932c7e933e9caef9df7afb2edc55bc70b351d2ef",
    "observed": "Managed mobile-chrome mobile-launch-failure-recovery.spec.ts passed 5/5 against rebuilt artifacts, covering fresh remote setup failure, touch targets, zero horizontal overflow, cloud trigger, and shared failed-sibling Files.",
    "evidence": [
      "apps/web/e2e/tests/task/mobile-launch-failure-recovery.spec.ts",
      "apps/web/e2e/helpers/remote-failure-fixture.ts",
      "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/fresh-remote-setup-failure-mobile.png",
      "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/shared-workspace-failed-sibling-mobile.png"
    ],
    "verdict": "pass",
    "review": {
      "phone/prepare-progress": {
        "capture": "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/fresh-remote-setup-failure-mobile.png",
        "simplicity": "The phone prepare panel keeps the failed step, concise SIGKILL hint, and recovery summary in one column.",
        "simplicity_verdict": "pass",
        "visual": "The phone panel wraps without horizontal overflow and the failed-step error is legible.",
        "visual_verdict": "pass"
      },
      "phone/recovery-card": {
        "capture": "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/fresh-remote-setup-failure-mobile.png",
        "simplicity": "The phone recovery card presents one failure summary with stacked touch-sized Retry setup and technical details controls.",
        "simplicity_verdict": "pass",
        "visual": "The card stays within the phone viewport with clear spacing and no clipped actions.",
        "visual_verdict": "pass"
      },
      "phone/mobile-topbar": {
        "capture": "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/fresh-remote-setup-failure-mobile.png",
        "simplicity": "The mobile topbar keeps the cloud disclosure trigger beside the task title and menu.",
        "simplicity_verdict": "pass",
        "visual": "The cloud icon is visible in the phone header with touch-sized spacing and no overflow.",
        "visual_verdict": "pass"
      },
      "phone/files-view": {
        "capture": "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/shared-workspace-failed-sibling-mobile.png",
        "simplicity": "The phone Files view shows the shared live workspace tree read-only for the failed sibling.",
        "simplicity_verdict": "pass",
        "visual": "The Files view is populated and readable with no horizontal overflow or workspace-unavailable copy.",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "apps/web/e2e/tests/task/mobile-launch-failure-recovery.spec.ts": "e01370b9460cf8944414291ce59c9c3cec0ae746a16eccdd748f2509d6d2d249",
      "apps/web/e2e/helpers/remote-failure-fixture.ts": "8c58764d303f402d226938022f4e05fe0c4cf00cf6b11dee71290e9c8bf4583f",
      "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/fresh-remote-setup-failure-mobile.png": "1019198d9c66bc3b56446a4baff6b80a665377fc7f913376e7f30f09794ae863",
      "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/shared-workspace-failed-sibling-mobile.png": "795d27a9c4491771cebb9e3228cc97f2090a5f05636bd29500ac5f1cdc494396"
    }
  }
]
```
