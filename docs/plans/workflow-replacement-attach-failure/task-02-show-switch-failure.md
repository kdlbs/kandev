---
id: "02-show-switch-failure"
title: "Explain the failed switch in the source conversation"
status: done
wave: 2
depends_on:
  - "01-settle-replacement"
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-001
  - REQ-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-002
acceptance_criteria:
  - AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.11
  - AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-002.2
  - AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-002.5
system_design:
  - ../../specs/tasks/system-design/workflow-profile-readiness.md
  - ../../specs/tasks/system-design/task-launch-failure-recovery.md
---

# Task 02. Explain the failed switch in source chat

## Summary

The failed destination owns the error, but users remain in the original chat.
Show a workflow status there that explains why the next step did not start.

## In scope

- Extend task 01's production-wired regression to expect one source status.
  Follow `writeWorkflowReviewNoChanges` and call
  `CreateSessionLifecycleMessageIdempotent` for the source only after the
  guarded failure write succeeds. Use a deterministic message ID from the
  task and destination, `kind: workflow_replacement_attach_failed`, a warning
  variant, and a safe fallback explanation. Record no prompt, input request,
  active error, recovery action or raw provider detail on the source.
  Preserve the caller's original error and rollback if message creation fails.
- Render the stable kind in the existing `StatusMessage` path. Use
  `task:workflowReplacementAttachFailed` in all shipped locales. Keep the
  existing workflow-review notice and unknown-kind fallbacks. If needed for
  file size, extract the existing workflow notice formatting into a sibling
  helper, keeping translation calls inside functions.
- Add a localized rendering case to `status-message.test.tsx` with different
  backend fallback content. Confirm that no recovery control appears.
  Follow `mobile-workspace-unavailable-recovery.spec.ts` for paired desktop
  and phone checks in one Playwright spec. Use `seedTaskSession` for a waiting
  primary and a failed replacement with the task 01 marker. Use
  `seedSessionMessage` for its history. Open the source in both views, watch
  WebSockets before navigation and arm a matching message-added wait before
  seeding the source status. Check live display and reload, then select the
  replacement and verify its own history. These fixtures verify rendering
  and delivery. Task 01 drives the actual workflow and attach refusal.

## Out of scope

No new banner, recovery action, navigation behavior, forced session selection,
error scope, provider fixture or launch on behalf of the user.

## Acceptance

1. A definitive failure yields one notice in the source transcript, including
   after replay and reload. An unrelated task error retains its own stamp.
2. The source stays selected and usable. Only the replacement has the new
   failed state and session recovery history. Stale failures produce no notice.
3. Desktop and phone show the localized reason without a keyboard opening,
   horizontal overflow or a second scroll area.

## ASCII UI preview

### UI-01. Source chat after a refused switch

[Full preview](plan.md#ascii-ui-preview). Workflow 001.11 and launch 002.5
use the same inline warning as the existing chat status renderer.

```text
Desktop                                  Phone
[Source*] [Replacement: Failed]           [Source v]
[!] The next step couldn't start.        [!] The next step couldn't
    Workspace attachment failed.             start. Workspace
                                             attachment failed.
[Message...                     ]        [Message...            ]
```

Only the notice is new. Text is illustrative. Use the existing phone chat
and session picker from `mobile-workflow-session-focus.spec.ts`. Preserve
the transcript scroll owner, composer placement, wrapping and safe areas.

## Verification

Run from the root with Node 24. Generate the derived catalogs after editing
the human locales. Run the new tests before and after the correction.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run '^Test(CreateNewSessionForStepKeepsCurrentSessionWhenWorkspaceAttachFails|WorkflowReplacementAttachFailure.*|WorkflowAllocationFailedAndLaunchErrorRefusalControls)$' -count=1)
(cd apps/web && pnpm run i18n:zh-hant && pnpm run i18n:pseudo && pnpm run i18n:check)
(cd apps/web && pnpm exec vitest run components/task/chat/messages/status-message.test.tsx)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/workflow/mobile-workflow-replacement-attach-failure.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/orchestrator/workflow_replacement_failure.go`
- `apps/backend/internal/orchestrator/workflow_replacement_failure_test.go`
- `apps/web/components/task/chat/messages/status-message.tsx`
- `apps/web/components/task/chat/messages/status-message.test.tsx`
- `apps/web/src/locales/{en,fr,ja,ko,pt-pt,zh-cn,zh-tw,zh-hk,pseudo}/task.json`
- `apps/web/e2e/tests/workflow/mobile-workflow-replacement-attach-failure.spec.ts` (new)

## Dependencies

[Task 01](task-01-settle-replacement.md) provides the accepted failure and stamp.

## Risks

A generic error variant on A could block its composer. A repeated event could
add a misleading second notice. Keep the workflow status separate from the
destination's stamped recovery marker.

## Parallelism

Sequential.

## Inputs

[Attachment design](../../specs/tasks/system-design/workflow-profile-readiness.md#replacement-workspace-attachment),
[error scope decision](../../decisions/2026-09-14-error-scope-and-history.md),
`apps/backend/internal/orchestrator/workflow_review_notice.go` and
`apps/web/e2e/tests/session/mobile-workspace-unavailable-recovery.spec.ts`.

## Results

Implemented. The accepted failure writes one idempotent source lifecycle
status keyed by task and destination, with kind
`workflow_replacement_attach_failed`, a warning variant and no recovery
actions, prompt, input request or raw provider detail. The web renders the
localized `task:workflowReplacementAttachFailed` copy instead of the backend
fallback and exposes no recovery control.

- The backend regression passed (fixed, Dynamic, allocation and settlement
  ownership cases). The full orchestrator package passed in 393s.
- `pnpm run i18n:zh-hant`, `pnpm run i18n:pseudo` and `pnpm run i18n:check`
  passed with the new key in every shipped locale.
- `pnpm exec vitest run components/task/chat/messages/status-message.test.tsx`
  passed (30 tests), and the web typecheck and lint passed.
- The paired Playwright scenario passed on `mobile-chrome` (`1 passed`):
  live WebSocket delivery, reload, source composer usability, independent
  replacement history and the absence of a second notice.
- `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`
  and `git diff --check` passed.
