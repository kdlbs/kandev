---
id: "02-pre-attachment-failure-ux-and-recovery-copy"
specification_version: 1
title: "Suppress false pre-attachment warnings, duplicate history rows, and contradictory recovery copy"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-005
  - REQ-EXECUTORS-SPRITE-RUNTIME-001
  - REQ-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006
acceptance_criteria:
  - AC-PLATFORM-REMOTE-CONTINUITY-005.7
  - AC-EXECUTORS-SPRITE-RUNTIME-001.4
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.1
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.11
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.12
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.17
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.28
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.34
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
  - ../../specs/executors/system-design/sprite-runtime.md
  - ../../specs/agents/system-design/session-recovery-failures.md
---

# Task 02: Suppress false pre-attachment warnings, duplicate history rows, and contradictory recovery copy

## Summary

Ensure a fresh remote session that fails before agent attachment shows one clean recovery card without a false-positive `"Saved messages haven't been checked"` banner, without a duplicate `<RecoveryHistory>` row in the transcript, and without contradictory workspace-restore or fresh-session copy.

## In scope

- Backend (`apps/backend/internal/orchestrator/remote_continuity_projection.go`): When a session is `FAILED` with no `running` row, no `AgentExecutionID`, no delivery cursor, no delivery recovery evidence, and no history-gap records, do not project `history_integrity: "unverified"` or `safe_action: "resume"` as if saved conversation messages were unchecked. Preserve existing projection for any session that previously attached, has a cursor/execution, or has recovery/history-gap evidence.
- Frontend (`apps/web/components/task/chat/remote-continuity-view.ts`): Broaden `setupFailedBeforeAttachment` beyond `sprite_controller_*` reasons so any fresh `FAILED` session without an execution or priority recovery/history-gap evidence suppresses the continuity banner and stray `Resume` action.
- Frontend (`apps/web/components/task/chat/messages/action-message-recovery-history.tsx` and `action-message.tsx`): Do not render a duplicate `<RecoveryHistory>` row in the transcript while `SessionRecoveryCard` actively owns that exact failure (`ownerMessageId === comment.id`); retain `<RecoveryHistory>` for dismissed, resolved, and older historical failures.
- Frontend (`apps/web/components/task/chat/session-bootstrap-recovery-model.ts`, `session-recovery-model.ts`, `session-recovery-choice-kinds.ts`, and all 9 locales under `apps/web/src/locales/*/task.json`):
  - When `workspace_restorable === false`, omit `"or restore the workspace in read-only mode to inspect files"` from the summary so it never contradicts `"Workspace restore is unavailable right now."`
  - For a fresh pre-attachment bootstrap failure (no workspace/conversation created yet), show honest setup-failed summary copy and avoid the misleading `"Starting fresh uses the same workspace without previous conversation context."` hint.

## Out of scope

- Prepare step ANSI stripping and log deduplication (`task-01`).
- Topbar cloud icon visibility (`task-03`) and task-environment workspace reads (`task-04`).

## Acceptance

- A fresh Sprites prepare-script or OpenCode-bootstrap failure renders zero `"Saved messages haven't been checked"` banners, zero stray `Resume` buttons, and zero duplicate `<RecoveryHistory>` rows above the active `SessionRecoveryCard`.
- When `workspace_restorable === false`, the active recovery card never tells the user to restore the workspace in read-only mode alongside `"Workspace restore is unavailable right now."`
- A genuine post-start remote disconnect (with prior execution/delivery history) retains the continuity banner and full recovery choices (`Resume session`, optional `Restore workspace`, `+ Start fresh session`), with localized copy in all 9 shipped locales (`en`, `fr`, `ja`, `ko`, `pseudo`, `pt-pt`, `zh-cn`, `zh-hk`, `zh-tw`).

## ASCII UI preview

Relevant views `UI-01` (fresh failure, no banner/no duplicate row), `UI-02` (phone layout), and `UI-03` (post-start `workspace_restorable: false`) from [plan.md](plan.md#ascii-ui-preview) (`AC-PLATFORM-REMOTE-CONTINUITY-005.7`, `AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.1`, `.12`, `.17`, `.34`):

```text
Fresh pre-attachment failure (no banner, no duplicate transcript row):
+------------------------------------------------------------------+
| [!] The agent could not start                                    |
| Environment setup failed before the agent started. Retry setup   |
| to provision a new sandbox.                                      |
|------------------------------------------------------------------|
| [ Retry setup ]                                                  |
| [v] Technical details                                            |
+------------------------------------------------------------------+

Post-start failure with workspace_restorable=false:
+------------------------------------------------------------------+
| [!] Saved messages haven't been checked...     [Details][Resume] |
+------------------------------------------------------------------+
+------------------------------------------------------------------+
| [!] The agent stopped unexpectedly                               |
| Resume the session to try again.                                 |
| Workspace restore is unavailable right now.                      |
|------------------------------------------------------------------|
| [ Resume session ]  [ + Start fresh session ]                    |
| Starting fresh uses the same workspace without previous context. |
| [v] Technical details                                            |
+------------------------------------------------------------------+
```

On phone (<768px), buttons stack vertically at >=44px touch height with zero horizontal overflow.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/orchestrator/remote_continuity_projection.go","apps/backend/internal/orchestrator/remote_continuity_preparation_test.go","apps/web/components/task/chat/remote-continuity-view.ts","apps/web/components/task/chat/remote-continuity-summary.test.tsx","apps/web/components/task/chat/messages/action-message.tsx","apps/web/components/task/chat/messages/action-message-recovery-history.tsx","apps/web/components/task/chat/messages/action-message.test.tsx","apps/web/components/task/chat/session-bootstrap-recovery-model.ts","apps/web/components/task/chat/session-bootstrap-recovery-model.test.ts","apps/web/components/task/chat/session-recovery-model.ts","apps/web/components/task/chat/session-recovery-model.test.ts","apps/web/components/task/chat/session-recovery-card.test.tsx","apps/web/components/task/chat/session-recovery-choice.ts","apps/web/components/task/chat/session-recovery-choice-kinds.ts","apps/web/src/locales/en/task.json","apps/web/src/locales/fr/task.json","apps/web/src/locales/ja/task.json","apps/web/src/locales/ko/task.json","apps/web/src/locales/pseudo/task.json","apps/web/src/locales/pt-pt/task.json","apps/web/src/locales/zh-cn/task.json","apps/web/src/locales/zh-hk/task.json","apps/web/src/locales/zh-tw/task.json","apps/web/components/task/chat/last-agent-error-notice.tsx","apps/web/components/task/chat/message-list-shared.test.tsx","apps/web/components/task/chat/session-bootstrap-cause-detail-fields.ts","apps/web/components/task/chat/session-recovery-card-workspace-recovery.test.tsx","apps/web/components/task/chat/session-recovery-card.tsx","apps/web/components/task/recovery-actions.tsx","apps/web/lib/session-last-agent-error.ts"],"scenarios":[{"id":"backend-fresh-failure-no-unverified-history","ac":["AC-PLATFORM-REMOTE-CONTINUITY-005.7","AC-EXECUTORS-SPRITE-RUNTIME-001.4"],"owner":"02-pre-attachment-failure-ux-and-recovery-copy","setup":"fresh remote session FAILED during prepare with no execution, cursor, or delivery recovery evidence, paired with a post-start interrupted session","action":"project RecoverySummary for both sessions","expected":"fresh pre-attachment failure does not report unverified history or resume safe_action; post-start interrupted session retains unverified/resume continuity","check":"Go test in remote_continuity_preparation_test.go","surfaces":[]},{"id":"frontend-single-surface-and-non-contradictory-copy","ac":["AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.1","AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.11","AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.12","AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.17","AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.28","AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.34"],"owner":"02-pre-attachment-failure-ux-and-recovery-copy","setup":"active bootstrap failure on fresh remote session (workspace_restorable=false) and post-start failure (workspace_restorable=true and false)","action":"render RemoteContinuitySummary, ActionMessage, and SessionRecoveryCard","expected":"fresh failure hides continuity banner and active duplicate RecoveryHistory row, shows honest setup-failure copy without restore contradiction; post-start failure preserves continuity banner and adapts copy to workspace_restorable","check":"Vitest unit/component tests and i18n locale check","surfaces":["desktop/recovery-card","phone/recovery-card"]}]}
```

## Verification

- `backend-fresh-failure-no-unverified-history`: Go unit test comparing fresh pre-attachment failure vs post-start interruption in `remote_continuity_preparation_test.go`.
- `frontend-single-surface-and-non-contradictory-copy`: Vitest suite across continuity summary, action-message history suppression, bootstrap/recovery models, recovery card, and i18n key parity.

```bash
(cd apps/backend && go test ./internal/orchestrator -run 'TestRemoteContinuity') && \
(cd apps && pnpm --filter @kandev/web exec vitest run \
  components/task/chat/remote-continuity-summary.test.tsx \
  components/task/chat/messages/action-message.test.tsx \
  components/task/chat/session-bootstrap-recovery-model.test.ts \
  components/task/chat/session-recovery-model.test.ts \
  components/task/chat/session-recovery-card.test.tsx) && \
(cd apps/web && pnpm run i18n:check)
```

## Files likely touched

- `apps/backend/internal/orchestrator/remote_continuity_projection.go`
- `apps/backend/internal/orchestrator/remote_continuity_preparation_test.go`
- `apps/web/components/task/chat/remote-continuity-view.ts`
- `apps/web/components/task/chat/remote-continuity-summary.test.tsx`
- `apps/web/components/task/chat/messages/action-message.tsx`
- `apps/web/components/task/chat/messages/action-message-recovery-history.tsx`
- `apps/web/components/task/chat/messages/action-message.test.tsx`
- `apps/web/components/task/chat/session-bootstrap-recovery-model.ts`
- `apps/web/components/task/chat/session-bootstrap-recovery-model.test.ts`
- `apps/web/components/task/chat/session-recovery-model.ts`
- `apps/web/components/task/chat/session-recovery-model.test.ts`
- `apps/web/components/task/chat/session-recovery-card.test.tsx`
- `apps/web/src/locales/*/task.json` (all 9 locales)

## Dependencies

None.

## Risks

- Historical/resolved recovery messages in `action-message.test.tsx` must remain rendered when they are no longer owned by the active composer recovery card.
- Ensure no Unicode em dashes or missing locale keys are introduced (verify all 9 locales match `en/task.json`).

## Parallelism

`sequential`

## Inputs

- `docs/specs/platform/requirements/remote-executor-continuity.md` (`AC-PLATFORM-REMOTE-CONTINUITY-005.7`)
- `docs/specs/agents/requirements/session-recovery-failures.md` (`AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.1`, `.11`, `.12`, `.17`, `.28`, `.34`)
- `apps/backend/internal/orchestrator/remote_continuity_projection.go`
- `apps/web/components/task/chat/remote-continuity-view.ts`
- `apps/web/components/task/chat/messages/action-message-recovery-history.tsx`
- `apps/web/components/task/chat/session-recovery-model.ts`

## Results

Implemented.

- Backend remote continuity projection now emits `history_integrity="unknown"` and `safe_action="none"` for fresh `FAILED` sessions without active running work, resume tokens, delivery cursor/recovery evidence, or history gaps, including post-`CreateExecution` initial start bootstrap failures with a start cause; post-start resume failures, provider session tokens, and resume tokens keep recovery behavior.
- Generalized frontend fresh-setup suppression (`remote-continuity-view.ts`) and hid the active recovery-owner transcript row (`action-message.tsx` / `action-message-recovery-history.tsx`) so the composer recovery card is the single active surface; historical/resolved rows remain visible. Frontend fresh failure detection accepts an assigned `agent_execution_id` while rejecting delivered evidence and resume/restore operations.
- Recovery copy now branches for `workspace_restorable === false` and fresh pre-attachment bootstrap failures, labels the primary action `Retry setup`, and suppresses the stale "same workspace" tooltip. Fresh setup cards keep the localized workspace-restore-unavailable prerequisite while omitting the contradictory restore suggestion and preserving process-exit prerequisites. New copy keys were added to all 9 shipped locales (`en`, `fr`, `ja`, `ko`, `pseudo`, `pt-pt`, `zh-cn`, `zh-hk`, `zh-tw`).
- Updated E2E recovery expectations for active-row hiding in `launch-failure-recovery.spec.ts`, `mobile-launch-failure-recovery.spec.ts`, and `helpers/session-error-recovery-ui.ts`.
- Follow-up review fixes tightened fresh post-`CreateExecution` bootstrap classification and added backend/frontend regression tests.

Verification:

- `(cd apps/backend && go test ./internal/orchestrator -run 'TestRemoteContinuity' -count=1)` -> passed.
- Targeted Vitest run covering `prepare-progress.test.tsx`, `remote-continuity-summary.test.tsx`, `action-message.test.tsx`, `session-bootstrap-recovery-model.test.ts`, `session-recovery-model.test.ts`, `session-recovery-card.test.tsx`, and recovery-card/workspace/topbar/file-browser suites -> 11 files / 225 tests passed; earlier focused run of 6 recovery/prepare suites -> 103 tests passed; `(cd apps/web && pnpm run i18n:check)` -> passed.
- `(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings ...)` on all touched files and `tsrs --noEmit --fast` -> passed.

```json
[
  {
    "id": "backend-fresh-failure-no-unverified-history",
    "attempt": 1,
    "revision": "de3bedc9cb0afdfd35c791652fd76989b558c877",
    "digest": "1994bc4326150e4b8265602e0112eacb4446be743d7cd54c9802f31a553aefb9",
    "observed": "Orchestrator tests show fresh pre-attachment failures omit unverified history and resume while post-start interruptions retain continuity recovery.",
    "evidence": [
      "apps/backend/internal/orchestrator/remote_continuity_preparation_test.go"
    ],
    "verdict": "pass",
    "sha256": {
      "apps/backend/internal/orchestrator/remote_continuity_preparation_test.go": "b7206b8d6f26ea5afaf42739bb5aebecd856258f31c3e05a6763c7f10277c070"
    }
  },
  {
    "id": "frontend-single-surface-and-non-contradictory-copy",
    "attempt": 1,
    "revision": "de3bedc9cb0afdfd35c791652fd76989b558c877",
    "digest": "1994bc4326150e4b8265602e0112eacb4446be743d7cd54c9802f31a553aefb9",
    "observed": "Targeted Vitest suites and the locale parity check cover the single active recovery surface, non-contradictory copy, remediation fallback, and retained identity handling; desktop and phone captures show one recovery card for a fresh failure.",
    "evidence": [
      "apps/web/components/task/chat/remote-continuity-summary.test.tsx",
      "apps/web/components/task/chat/messages/action-message.test.tsx",
      "apps/web/components/task/chat/session-bootstrap-recovery-model.test.ts",
      "apps/web/components/task/chat/session-recovery-model.test.ts",
      "apps/web/components/task/chat/session-recovery-card.test.tsx",
      "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/fresh-remote-setup-failure-desktop.png",
      "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/fresh-remote-setup-failure-mobile.png"
    ],
    "verdict": "pass",
    "review": {
      "desktop/recovery-card": {
        "capture": "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/fresh-remote-setup-failure-desktop.png",
        "simplicity": "The single Retry setup card owns the active failure with technical details collapsed and no duplicate transcript row or continuity banner.",
        "simplicity_verdict": "pass",
        "visual": "The desktop card stays readable with its warning heading, full-width action, and unclipped copy.",
        "visual_verdict": "pass"
      },
      "phone/recovery-card": {
        "capture": "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/fresh-remote-setup-failure-mobile.png",
        "simplicity": "The phone recovery card presents one stacked failure summary with touch-sized Retry setup and technical details controls.",
        "simplicity_verdict": "pass",
        "visual": "The phone card stays within the viewport with no horizontal overflow and clear separation between actions.",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "apps/web/components/task/chat/remote-continuity-summary.test.tsx": "6a586889b297b3076c0e5568b1e555391c857f4d1146242173a12a17a9ccf979",
      "apps/web/components/task/chat/messages/action-message.test.tsx": "3547f472fbeba4e0bee8f20753988dd5543c0c964bcb208ec07d1c1edc635adb",
      "apps/web/components/task/chat/session-bootstrap-recovery-model.test.ts": "72ad318da22da659aedc714094c16c3f4a5ada7e6a607ca7e2cc51f36e145628",
      "apps/web/components/task/chat/session-recovery-model.test.ts": "24700f477eba178654b184aa6175c5bd0fd4657455db255e413b2b3936ab3fd7",
      "apps/web/components/task/chat/session-recovery-card.test.tsx": "17b223409f3327239d26dd30577da6cf52586f633275e4a00837840fce7cee0a",
      "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/fresh-remote-setup-failure-desktop.png": "962f93f09d5a7e7b9b9bf4781989f57e0f7b825e18779ec7d20d757b63874c9b",
      "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/fresh-remote-setup-failure-mobile.png": "1019198d9c66bc3b56446a4baff6b80a665377fc7f913376e7f30f09794ae863"
    }
  }
]
```
