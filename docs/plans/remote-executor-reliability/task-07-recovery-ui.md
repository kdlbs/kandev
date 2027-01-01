---
id: "07-recovery-ui"
specification_version: 1
title: "Explain remote guarantees and recovery"
status: in_progress
wave: 5
depends_on: ["01-replay", "02-sprites", "03-remote-docker", "04-ssh-kubernetes", "05-plugins", "06-offline-policy"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-005
acceptance_criteria:
  - AC-PLATFORM-REMOTE-CONTINUITY-005.1
  - AC-PLATFORM-REMOTE-CONTINUITY-005.2
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
---
# Task 07: Explain remote guarantees and recovery

## Summary

Project profile expectations and verified session state through existing snapshots and live updates. Update public executor guidance, localized copy and phone layout.

## In scope

Desktop and phone with durable, limited and unknown profiles, two tasks and a draft. Extend detached-episode.spec.ts with remote continuity and the scenarios below. Capture the failure before changing behavior.

Keep projection and rendering together. First implement the authorized executor-profile estimate and session DTO, then publish revisioned session notifications and merge snapshots into the session slice. A higher generation supersedes older revisions. Reject foreign sessions and stale snapshots. Use task.json in all locales and regenerate pseudo. Follow apps/web/LOCALIZATION.md and docs/i18n.md.

## Out of scope

Changing executor ownership, provider provisioning or replay rules.

## Acceptance

- Plain language about files and missed messages without advanced settings, session-specific progress, verified sync time or unknown, preserved draft and no stale overwrite.
- Full text wraps, no horizontal overflow, actions have accessible names and keyboard or touch access. No duplicate send.

## ASCII UI preview

[Combined preview](plan.md#ascii-ui-preview)

### Desktop · executor selector and task details

```text
Before launch    Sprites
                 Files stay until the workspace is removed
                 Missed messages can be restored

Task             Connected      Last saved 18:20     [Details]
```

### Phone · task and recovery sheet

```text
Before launch
[ Sprites                      v ]
  Files stay until the workspace is removed
  Missed messages can be restored

Task
  Some messages are missing.
  Check recent changes before continuing.
[ Details ]

Details                            [x]
Files            Files stay until the workspace is removed
Saved messages   Some messages are missing
Work             Complete
```

The views illustrate different sessions. For an eligible stopped session show the existing [Resume] beside Details. Resume preserves ACP history and handles eligible unknown prompts implicitly. Only confirmed Sprite loss substitutes [Start fresh] with a warning about unpushed files. No recovery action appears during live reattachment. Required for AC-PLATFORM-REMOTE-CONTINUITY-005.1 and AC-PLATFORM-REMOTE-CONTINUITY-005.2 are independent workspace, history and turn facts, wrapping text, an accessible details control and an appropriate next action. Use a phone sheet with focus return and 44px touch targets. On desktop keep details anchored. While checking, show unknown. During catch-up show progress without a success claim. Disable unsafe sending on blocked storage and offer storage details. After verification collapse to a compact connected summary. Copy and timestamps are illustrative.

## Scenarios

```json
{"version": 1, "inputs": ["apps/backend/internal/agent/runtime/lifecycle/remote_recovery_evidence.go", "apps/web/components/task-create-dialog-selectors.tsx", "apps/web/components/task/chat/messages/status-message.tsx", "apps/web/components/task/chat/session-delivery-storage-notice.tsx", "apps/web/lib/types/session-events.ts", "apps/web/lib/ws/handlers/session-delivery-storage.ts", "apps/web/e2e/tests/chat/detached-episode.spec.ts", "apps/web/e2e/tests/chat/mobile-detached-episode.spec.ts", "docs/public/executors.md", "apps/backend/internal/task/dto/dto.go", "apps/backend/internal/task/dto/runtime_storage.go", "apps/backend/internal/task/dto/runtime_storage_test.go", "apps/backend/internal/task/handlers/task_http_handlers.go", "apps/backend/internal/task/handlers/executor_profile_handlers.go", "apps/backend/internal/task/handlers/executor_profile_handlers_test.go", "apps/backend/internal/events/types.go", "apps/backend/internal/gateway/websocket/session_notifications.go", "apps/backend/internal/gateway/websocket/session_notifications_test.go", "apps/web/lib/types/http.ts", "apps/web/lib/state/slices/session/session-slice.ts", "apps/web/lib/state/slices/session/session-slice.upsert.test.ts", "apps/web/lib/ws/handlers/session-delivery-storage.test.ts", "apps/web/src/locales/en/task.json", "apps/web/src/locales/fr/task.json", "apps/web/src/locales/ja/task.json", "apps/web/src/locales/ko/task.json", "apps/web/src/locales/pt-pt/task.json", "apps/web/src/locales/zh-cn/task.json", "apps/web/src/locales/zh-hk/task.json", "apps/web/src/locales/zh-tw/task.json", "apps/web/src/locales/pseudo/task.json", "apps/backend/internal/orchestrator/remote_continuity_projection.go", "apps/backend/internal/orchestrator/runtime_storage_test.go", "apps/backend/internal/task/dto/remote_continuity.go", "apps/backend/internal/task/models/session_continuity.go", "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_disposition.go", "apps/backend/internal/backendapp/boot_state.go", "apps/backend/internal/backendapp/boot_state_task_detail.go", "apps/backend/pkg/websocket/actions.go", "apps/web/components/executor-recovery-estimate.tsx", "apps/web/components/recovery-details-control.tsx", "apps/web/components/task/chat/remote-continuity-summary.tsx", "apps/web/components/task/chat/composer-status-notices.tsx", "apps/web/components/task/chat/messages/simple-status-message.tsx", "apps/web/components/task/chat/use-composer-props.ts", "apps/web/components/task-create-dialog-form-body.tsx", "apps/web/components/task-create-dialog-options.tsx", "apps/web/components/combobox.tsx", "apps/web/lib/recovery-display.ts", "apps/web/lib/session-recovery-summary.ts", "apps/web/lib/state/hydration/hydrator.ts", "apps/web/lib/state/slices/session/session-merge.ts", "apps/web/e2e/helpers/remote-continuity.ts", "apps/backend/internal/backendapp/boot_session_runtime_test.go", "apps/backend/internal/task/handlers/executor_handlers.go", "apps/backend/internal/orchestrator/event_handlers_streaming.go", "apps/backend/internal/orchestrator/service.go", "apps/web/lib/session-recovery-summary.test.ts", "apps/web/lib/recovery-display.test.ts", "apps/web/components/task/chat/messages/status-message.test.tsx", "apps/web/e2e/helpers/remote-continuity-restart.ts", "apps/backend/internal/orchestrator/runtime_recovery_events.go", "apps/backend/internal/orchestrator/remote_recovery_notification_test.go", "apps/backend/internal/task/repository/sqlite/remote_recovery_epoch.go", "apps/web/lib/state/hydration/hydrator-recovery-summary.test.ts"], "scenarios": [{"id": "recovery-ui-recovery", "ac": ["AC-PLATFORM-REMOTE-CONTINUITY-005.1"], "owner": "07-recovery-ui", "setup": "Desktop and phone with durable, limited and unknown profiles, two tasks and a draft", "action": "Switch profiles, launch, interrupt sync, reconnect, switch tasks and reload with a delayed old event", "expected": "Plain language about files and missed messages without advanced settings, session-specific progress, verified sync time or unknown, preserved draft and no stale overwrite", "check": "Playwright chromium and mobile-chrome with layout bounds and screenshots", "surfaces": ["desktop", "phone"]}, {"id": "recovery-ui-failure", "ac": ["AC-PLATFORM-REMOTE-CONTINUITY-005.2"], "owner": "07-recovery-ui", "setup": "Desktop and phone with durable, limited and unknown profiles, two tasks and a draft", "action": "Show partial history, failed storage, missing workspace and paused status at 320 and 390 CSS pixels and desktop 200% zoom", "expected": "Full text wraps, no horizontal overflow, actions have accessible names and keyboard or touch access. No duplicate send", "check": "Playwright chromium and mobile-chrome with layout bounds and screenshots", "surfaces": ["desktop", "phone"]}, {"id": "profile-estimate", "ac": ["AC-PLATFORM-REMOTE-CONTINUITY-005.1"], "owner": "07-recovery-ui", "setup": "Authorized and unauthorized profile reads for retained and ephemeral layouts", "action": "Load the executor selector before launch", "expected": "Only authorized estimates appear and no private root leaks", "check": "executor_profile_handlers_test.go / TestRemoteContinuityProfile", "surfaces": []}, {"id": "session-projection", "ac": ["AC-PLATFORM-REMOTE-CONTINUITY-005.2"], "owner": "07-recovery-ui", "setup": "Live and stale generations with persisted receipts", "action": "Read a snapshot and emit notifications across restart and reconnect", "expected": "Authorized facts match the receipt. Revisions increase within an owner and stale generations cannot overwrite state", "check": "runtime_storage_test.go / TestRemoteContinuityProjection and session_notifications_test.go / TestRemoteContinuityRevision", "surfaces": []}, {"id": "session-merge", "ac": ["AC-PLATFORM-REMOTE-CONTINUITY-005.2"], "owner": "07-recovery-ui", "setup": "Two tasks with delayed snapshots and out-of-order notifications", "action": "Apply duplicates, an old generation with a larger revision, then reload", "expected": "Latest authorized summary persists for the correct task only", "check": "session-delivery-storage.test.ts and session-slice.upsert.test.ts / remote continuity ordering", "surfaces": []}]}
```

## Verification

Run from the repository root. Check long translations and both themes, tab and escape behavior, sheet dismissal, draft preservation, and recovery after refresh. Follow mobile-parity, localization and docs-maintainer guidance. Capture both views and compare with the structural preview.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run --host tests/chat/detached-episode.spec.ts)
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome tests/chat/mobile-detached-episode.spec.ts)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/dto ./internal/task/handlers ./internal/gateway/websocket ./internal/orchestrator -count=1 -v -run 'TestRemoteContinuity|TestRecoveryStorageBlocked')
(cd apps/web && pnpm exec vitest run lib/ws/handlers/session-delivery-storage.test.ts lib/state/slices/session/session-slice.upsert.test.ts lib/state/hydration/hydrator-recovery-summary.test.ts)
(cd apps/web && pnpm i18n:pseudo && pnpm i18n:check && pnpm i18n:parity && pnpm lint:i18n)
git diff --check
```

## Files likely touched

- `apps/web/lib/state/hydration/hydrator-recovery-summary.test.ts`
- `apps/backend/internal/task/repository/sqlite/remote_recovery_epoch.go`
- `apps/backend/internal/orchestrator/remote_recovery_notification_test.go`
- `apps/backend/internal/orchestrator/runtime_recovery_events.go`
- `apps/web/e2e/helpers/remote-continuity-restart.ts`
- `apps/web/components/task/chat/messages/status-message.test.tsx`
- `apps/backend/internal/agent/runtime/lifecycle/remote_recovery_evidence.go`
- `apps/web/components/task-create-dialog-selectors.tsx`
- `apps/web/components/task/chat/messages/status-message.tsx`
- `apps/web/components/task/chat/session-delivery-storage-notice.tsx`
- `apps/web/lib/types/session-events.ts`
- `apps/web/lib/ws/handlers/session-delivery-storage.ts`
- `apps/web/e2e/tests/chat/detached-episode.spec.ts`
- `apps/web/e2e/tests/chat/mobile-detached-episode.spec.ts`
- `docs/public/executors.md`
- `apps/backend/internal/task/dto/dto.go`
- `apps/backend/internal/task/dto/runtime_storage.go`
- `apps/backend/internal/task/dto/runtime_storage_test.go`
- `apps/backend/internal/task/handlers/task_http_handlers.go`
- `apps/backend/internal/task/handlers/executor_profile_handlers.go`
- `apps/backend/internal/task/handlers/executor_profile_handlers_test.go`
- `apps/backend/internal/events/types.go`
- `apps/backend/internal/gateway/websocket/session_notifications.go`
- `apps/backend/internal/gateway/websocket/session_notifications_test.go`
- `apps/web/lib/types/http.ts`
- `apps/web/lib/state/slices/session/session-slice.ts`
- `apps/web/lib/state/slices/session/session-slice.upsert.test.ts`
- `apps/web/lib/ws/handlers/session-delivery-storage.test.ts`
- `apps/web/src/locales/en/task.json`
- `apps/web/src/locales/fr/task.json`
- `apps/web/src/locales/ja/task.json`
- `apps/web/src/locales/ko/task.json`
- `apps/web/src/locales/pt-pt/task.json`
- `apps/web/src/locales/zh-cn/task.json`
- `apps/web/src/locales/zh-hk/task.json`
- `apps/web/src/locales/zh-tw/task.json`
- `apps/web/src/locales/pseudo/task.json`

## Dependencies

01-replay, 02-sprites, 03-remote-docker, 04-ssh-kubernetes, 05-plugins, 06-offline-policy.

## Risks

Visibility assertions missed clipping. Save screenshots, measured text bounds, focus return and persisted readback.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/platform/requirements/remote-executor-continuity.md) · [Design](../../specs/platform/system-design/remote-executor-continuity.md) · [Provider matrix](plan.md#technical-approach). Include new source and test paths in scenario inputs before recording results.

## Results

- The PR fixup checks verified recovery-summary publication after storage heals, retry after publication fails, generation ordering across a backward clock adjustment, and delivery of the actual DTO through the gateway.
- The focused frontend suite passed 17 tests, including earlier snapshots arriving after live updates and clearing a stale Send block. Type checking and the remote continuity browser scenarios passed in desktop Chromium and emulated mobile Chromium, with three scenarios per project.

- The user requested plain language and no offline duration or setting in the task UI. The picker now shows just two lines about files and missed messages. The active task shows one compact status or one warning, and a single Details control. The underlying offline policy is unchanged.
- Inspected Chromium and emulated phone screenshots with seeded tasks, including the selector, compact connected state and the warning when sending is paused. The browser tests cover focus return, keyboard dismissal, phone touch targets, wrapping, draft preservation and disabled sending after confirmed workspace loss. Live controller tests used the API and a real Sprite separately from these browser checks.

### Earlier runs

- The managed SSH process-exit scenario reached a connected session but disabled its composer because no disk-capacity sample was available. After separating the advisory from delivery write failures, the original SSH scenario sent one follow-up successfully. The desktop and emulated phone recovery and seeded restart cases passed with the rebuilt application. Live controller interruption remains open in order 08.

- The desktop session fixture initially opened an empty task shell because the seeded session was not primary. After selecting that session explicitly, both detached-episode specs passed all three cases with zero retries on desktop Chromium and emulated mobile Chrome. This targeted rerun used the existing backend built from be4b7e352d4f with local changes and the freshness check disabled. It establishes fixture behavior only. Current full-stack verification and the duplicate-send check remain open.


- Implemented authorized profile preflight estimates (`RecoveryEstimateDTO`), closed-state session recovery summaries and revisioned generation ordering (`remote_continuity_projection.go`, `dto/remote_continuity.go`, event/WS notification action), including confirmed-absence markers and storage-error blocking.
- Implemented the desktop and phone UI: task-create selector estimates/details, live/composer recovery summary, independent workspace/output/history/turn/offline facts, accessible details popover/sheet with focus return, 44px touch targets, safe Resume/Start fresh actions, disabled sending while blocked, and wrapping status copy. Added copy to all eight locales and regenerated pseudo.
- Backend verification: `TestRemoteContinuityProfile`, `TestRemoteContinuityProjection`, and `TestRemoteContinuityRevision` passed; focused task handler, websocket, orchestrator, backendapp boot-projection, DTO and lifecycle tests passed.
- Frontend verification: `pnpm exec vitest run lib/ws/handlers/session-delivery-storage.test.ts lib/state/slices/session/session-slice.upsert.test.ts components/task/chat/chat-input-area.test.tsx` passed 82 tests; `pnpm run typecheck` passed; changed-file `oxlint --deny-warnings` passed; `pnpm i18n:check`, `pnpm lint:i18n`, and public documentation/spec checks passed.
- Browser scenarios: `detached-episode.spec.ts`, `mobile-detached-episode.spec.ts`, and the shared `remote-continuity.ts` helper were extended with the profile and task/ordering/layout scenarios. Fixed the details trigger to forward Radix props/ref to one real button (keyboard Enter, click/tap, Escape, focus return, and no desktop duplicate estimates), removed the unintended local-task recovery banner by projecting summaries only for remote recovery context, and seeded matching remote boot state instead of relying on a task-session HTTP route intercept. Playwright passed 3 tests on chromium and 3 on mobile-chrome (`--grep 'remote continuity'`) plus the local detached-notice test on both layouts; independent visual review/screenshot archive remains unclaimed.

```json
[{"id":"recovery-ui-recovery","attempt":1,"revision":"pluginsdk/v0.9.0-25-gbe4b7e352d4f-dirty","digest":"93a02b9fa5db00fa7baedd5ad9639bfc7a873f20b21dec9108fa73cffb6a543d","observed":"Playwright chromium and mobile-chrome remote-continuity profile/task scenarios passed (3+3) including keyboard Enter/click/tap details access, aria-expanded, Escape/close focus return, no desktop duplicate estimates, and matching remote boot state. Visual screenshot archive/independent visual review remains unclaimed.","evidence":["apps/web/e2e/tests/chat/detached-episode.spec.ts","apps/web/e2e/helpers/remote-continuity.ts"],"sha256":{"apps/web/e2e/tests/chat/detached-episode.spec.ts":"23da0926e9f0ae5b7635a9330a12e9e04ac54b04566719a2a96c58a744736fc8","apps/web/e2e/helpers/remote-continuity.ts":"bb13c38b3eebcc84456f7dc0f6493677c3cf4584c2400c4af925d3bcd6dab3e4"},"verdict":"blocked"},{"id":"recovery-ui-failure","attempt":1,"revision":"pluginsdk/v0.9.0-25-gbe4b7e352d4f-dirty","digest":"93a02b9fa5db00fa7baedd5ad9639bfc7a873f20b21dec9108fa73cffb6a543d","observed":"Playwright chromium and mobile-chrome remote-continuity scenarios passed (3+3) with 320/390 px and 200% zoom layout assertions, blocked-storage details, no overflow and preserved draft. Independent screenshot visual archive remains unclaimed.","evidence":["apps/web/e2e/tests/chat/mobile-detached-episode.spec.ts","apps/web/e2e/helpers/remote-continuity.ts"],"sha256":{"apps/web/e2e/tests/chat/mobile-detached-episode.spec.ts":"9be7d38022d4ab56893c712dc4424c4c4696564cf5dcfaf456d5213a97916cd6","apps/web/e2e/helpers/remote-continuity.ts":"bb13c38b3eebcc84456f7dc0f6493677c3cf4584c2400c4af925d3bcd6dab3e4"},"verdict":"blocked"},{"id":"profile-estimate","attempt":1,"revision":"pluginsdk/v0.9.0-25-gbe4b7e352d4f-dirty","digest":"93a02b9fa5db00fa7baedd5ad9639bfc7a873f20b21dec9108fa73cffb6a543d","observed":"TestRemoteContinuityProfile passed: authorized estimates only, no private roots exposed.","evidence":["apps/backend/internal/task/handlers/executor_profile_handlers_test.go"],"sha256":{"apps/backend/internal/task/handlers/executor_profile_handlers_test.go":"81e0a80af9b7d4945fd7625d56ba6657265f8f93e064d783065eb67129cdbac3"},"verdict":"pass"},{"id":"session-projection","attempt":1,"revision":"pluginsdk/v0.9.0-25-gbe4b7e352d4f-dirty","digest":"93a02b9fa5db00fa7baedd5ad9639bfc7a873f20b21dec9108fa73cffb6a543d","observed":"TestRemoteContinuityProjection and TestRemoteContinuityRevision passed: receipt-backed facts, monotonic revision within owner, higher generation after restart.","evidence":["apps/backend/internal/orchestrator/runtime_storage_test.go","apps/backend/internal/gateway/websocket/session_notifications_test.go"],"sha256":{"apps/backend/internal/orchestrator/runtime_storage_test.go":"c1ef5d29964743e4f2b443f8f8c23c5108a1ee832d890ad4e226dadde2454321","apps/backend/internal/gateway/websocket/session_notifications_test.go":"78bbe95e4bb235ca0b0af452aee5ce42654cce8872c5a10fd9eb2415e300c91d"},"verdict":"pass"},{"id":"session-merge","attempt":1,"revision":"pluginsdk/v0.9.0-25-gbe4b7e352d4f-dirty","digest":"93a02b9fa5db00fa7baedd5ad9639bfc7a873f20b21dec9108fa73cffb6a543d","observed":"Vitest passed ordering/merge cases: duplicates, stale larger revision, foreign session rejection and reload persistence.","evidence":["apps/web/lib/ws/handlers/session-delivery-storage.test.ts","apps/web/lib/state/slices/session/session-slice.upsert.test.ts"],"sha256":{"apps/web/lib/ws/handlers/session-delivery-storage.test.ts":"b760376345448ce6a5fa2c0a136a6a0addafb5d009ffe1128588203b107be22f","apps/web/lib/state/slices/session/session-slice.upsert.test.ts":"4b929caa00f3eb033de64d58cad2c0c43fc342e4459878a27a5f03bf71bfacb3"},"verdict":"pass"}]
```
