---
id: "04-reset-session"
specification_version: 1
title: "Reset from the warning without stranding the session"
status: done
wave: 4
depends_on: ["03-web-action"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SESSION-ENV-RELOAD-003
acceptance_criteria:
  - AC-EXECUTORS-SESSION-ENV-RELOAD-003.1
  - AC-EXECUTORS-SESSION-ENV-RELOAD-003.2
  - AC-EXECUTORS-SESSION-ENV-RELOAD-003.3
  - AC-EXECUTORS-SESSION-ENV-RELOAD-003.4
system_design:
  - ../../specs/executors/system-design/session-environment-reload.md
---

# Task 04: Reset from the warning without stranding the session

## Summary

Make **Reset environment** safe and honest for the session that used the environment. Stop idle
agents before teardown, let the confirmation name uncommitted files and offer a push only when
there is something to push, and replace the old session's composer with a removed-environment
notice that starts a new session. See [Decisions](plan.md#decisions).

## In scope

- Owned, waited stop of the task's executions in `ResetTaskEnvironment` before teardown.
- `SessionEnvironmentRemoved` in the task service; `environment_removed` on
  `task.environment.pending`; `environment_removed` auto-resume block on `task.session.status`.
- Freshness store retention of the removed flag; composer replacement and new-session action.
- Git summary for the reset confirmation from the session's git status, in both reset entry points.
- Localized copy in every locale.

## Out of scope

- Continuing the same session after a reset (kdlbs/kandev#6102).
- Detecting a repository without a remote.

## Acceptance

- A reset stops each idle execution before any resource is destroyed; a failed stop keeps the
  environment and fails the reset.
- The confirmation states the uncommitted file count and hides the push option when the branch has
  nothing to push; unknown status keeps the previous copy.
- After a reset the old session shows the removed notice instead of the composer on desktop and
  phone, opening it neither resumes nor restores, and Start new session opens the new-session
  dialog.

## ASCII UI preview

Structure is required; copy and spacing are illustrative.

### UI-06 · Reset confirmation with known git status

```text
+---------------------------------------------------------------+
| Reset environment?                                             |
| This tears down the current container, sandbox, and/or         |
| worktree for this task so the next session starts fresh.       |
| This workspace has 1 uncommitted file. Reset deletes it.       |
| Commit it first, or ask the agent to.                          |
| [ ] Push the current branch ... (only with commits to push)    |
| [ ] I understand any uncommitted changes will be lost.         |
|                                   [Cancel] [Reset environment] |
+---------------------------------------------------------------+
```

### UI-07 · Session after a reset (desktop; phone stacks the action full width)

```text
+-----------------------------------------------------------------------------+
| (i) This session's environment was reset, so it can't continue.             |
|     Start a new session to keep working on this task.  [Start new session] |
+-----------------------------------------------------------------------------+
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/handlers/task_environment_handlers.go",
    "apps/backend/internal/agent/handlers/task_environment_handlers_test.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/task_session_environment_removed_status_test.go",
    "apps/backend/internal/task/service/service_task_environment_reset_stop_test.go",
    "apps/backend/internal/task/service/service_task_environments.go",
    "apps/web/components/task/chat/chat-input-container.tsx",
    "apps/web/components/task/chat/environment-removed-banner.tsx",
    "apps/web/components/task/environment/environment-pending.ts",
    "apps/web/components/task/environment/environment-reload-fix.tsx",
    "apps/web/components/task/environment/task-environment-freshness.test.ts",
    "apps/web/components/task/executor-settings-button.test.tsx",
    "apps/web/components/task/executor-settings-button.tsx",
    "apps/web/components/task/reset-env-git-summary.test.ts",
    "apps/web/components/task/reset-env-git-summary.ts",
    "apps/web/components/task/task-reset-env-confirm-dialog.test.tsx",
    "apps/web/components/task/task-reset-env-confirm-dialog.tsx",
    "apps/web/e2e/tests/task/mobile-task-environment-reload.spec.ts",
    "apps/web/e2e/tests/task/task-environment-reset-session.spec.ts",
    "apps/web/hooks/domains/session/use-reset-git-summary.ts",
    "apps/web/lib/state/task-environment-freshness.ts",
    "apps/web/lib/types/task-environment.ts",
    "apps/web/lib/ws/task-environment.test.ts",
    "apps/web/lib/ws/task-environment.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json"
  ],
  "scenarios": [
    {
      "id": "reset-session-backend",
      "ac": [
        "AC-EXECUTORS-SESSION-ENV-RELOAD-003.1",
        "AC-EXECUTORS-SESSION-ENV-RELOAD-003.3"
      ],
      "owner": "04-reset-session",
      "setup": "Task service with an idle execution and a worktree environment; sessions bound to a present, deleted, or unknown environment row; a status request for a resumable session whose row is deleted",
      "action": "Reset with a stop that succeeds and one that fails; check removal, the pending response, and session status",
      "expected": "Stop before teardown; failed stop keeps the row and fails the reset; removal only for a deleted bound row; pending reports environment_removed without a key check; status blocks auto resume and workspace restore",
      "check": "go test -tags fts5 ./internal/task/service ./internal/agent/handlers ./internal/orchestrator -run 'ResetTaskEnvironment|SessionEnvironmentRemoved|TaskEnvironmentPending|GetTaskSessionStatus'",
      "surfaces": []
    },
    {
      "id": "reset-session-web-units",
      "ac": [
        "AC-EXECUTORS-SESSION-ENV-RELOAD-003.2",
        "AC-EXECUTORS-SESSION-ENV-RELOAD-003.3"
      ],
      "owner": "04-reset-session",
      "setup": "Git statuses across repositories, with and without upstreams, loading or incomplete; pending responses with environment_removed and a failed recheck",
      "action": "Summarize, render the confirmation, and observe freshness",
      "expected": "Counts the Changes panel files; push only for commits to push; unknown keeps the old copy; removal survives a failed recheck",
      "check": "vitest reset-env-git-summary.test.ts, task-reset-env-confirm-dialog.test.tsx, task-environment-freshness.test.ts, task-environment.test.ts",
      "surfaces": []
    },
    {
      "id": "reset-session-journey",
      "ac": [
        "AC-EXECUTORS-SESSION-ENV-RELOAD-003.2",
        "AC-EXECUTORS-SESSION-ENV-RELOAD-003.3",
        "AC-EXECUTORS-SESSION-ENV-RELOAD-003.4"
      ],
      "owner": "04-reset-session",
      "setup": "A worktree session whose mock agent cannot restore, an uncommitted file, no branch commits, and a verified pending change; desktop and phone",
      "action": "Open the chat warning's Reset environment fix, confirm, then use Start new session",
      "expected": "The confirmation names one uncommitted file and offers no push; after reset the composer is replaced by the removed notice with a 44px full-width phone action and no overflow; Start new session opens the dialog",
      "check": "pnpm e2e:run tests/task/task-environment-reset-session.spec.ts and --project=mobile-chrome tests/task/mobile-task-environment-reload.spec.ts",
      "surfaces": ["desktop/reset-dialog", "desktop/reset-session", "phone/reset-session"]
    }
  ]
}
```

## Verification

```bash
set -e
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/service ./internal/agent/handlers ./internal/orchestrator -run 'ResetTaskEnvironment|SessionEnvironmentRemoved|TaskEnvironmentPending|GetTaskSessionStatus' -count=1)
(cd apps/web && pnpm exec vitest run components/task/reset-env-git-summary.test.ts components/task/task-reset-env-confirm-dialog.test.tsx components/task/environment lib/ws/task-environment.test.ts components/task/executor-settings-button.test.tsx)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run tests/task/task-environment-reset-session.spec.ts)
(cd apps/web && pnpm e2e:run --project=mobile-chrome tests/task/mobile-task-environment-reload.spec.ts)
git diff --check
```

## Files likely touched

- `apps/backend/internal/task/service/service_task_environments.go`
- `apps/backend/internal/agent/handlers/task_environment_handlers.go`
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/web/components/task/chat/chat-input-container.tsx`, `environment-removed-banner.tsx` (new)
- `apps/web/components/task/task-reset-env-confirm-dialog.tsx`, `reset-env-git-summary.ts` (new)
- `apps/web/hooks/domains/session/use-reset-git-summary.ts` (new)
- `apps/web/lib/state/task-environment-freshness.ts`, `apps/web/lib/ws/task-environment.ts`
- `apps/web/src/locales/*/task.json`

## Dependencies

Task 03.

## Risks

- The confirmation changes every Reset, including the executor settings entry point.
- A repository without a remote still offers a push when the branch has commits.

## Parallelism

`sequential`

## Inputs

- [Design: Reset from the warning](../../specs/executors/system-design/session-environment-reload.md#reset-from-the-warning)
- [Decisions](plan.md#decisions)

## Results

```json
[
  {
    "id": "reset-session-backend",
    "attempt": 1,
    "revision": "53bf0c1251+worktree",
    "observed": "go test -tags fts5 passed for internal/task/service, agenthistory, agent/handlers, and every internal/orchestrator package (10 ok). Reset registered an owned stop for sess-1/exec-1 and stopped it before any worktree call; a failing stop left the worktree and row and released the barrier as failed. SessionEnvironmentRemoved is true only for a deleted bound row, false when unbound or present, and returns lookup errors. task.environment.pending answered environment_removed without a key comparison and hid a lookup error. task.session.status blocked auto resume with environment_removed and reported no resume or workspace restore for a resumable session whose row was deleted.",
    "digest": "017cae7d1e9b5a5c54770c91a7569eb53873cb063b489d8dd5b32e7a29997c1a",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-04/go-test.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-04/go-test.log": "02dd3c3c0955e0bee43ecff5bcd2bdd6672ec5cadd92493c9df7856da4d15a81"
    }
  },
  {
    "id": "reset-session-web-units",
    "attempt": 1,
    "revision": "53bf0c1251+worktree",
    "observed": "vitest passed 269 files and 2992 tests across the reset summary, the confirmation, the environment components, the pending parser, the executor settings button, and the chat components. The summary counted the Changes panel files across repositories, tolerated live entries without path lists, offered a push only for commits to push, and reported unknown status as unknown. The confirmation named three uncommitted files and hid the push option, dropped the loss warning for a clean workspace, and confirmed with pushBranch false. A removed environment survived a failed freshness recheck.",
    "digest": "017cae7d1e9b5a5c54770c91a7569eb53873cb063b489d8dd5b32e7a29997c1a",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-04/vitest.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-04/vitest.log": "ce9fed06c499151ea84c0fedfc9105336d4b46a80078f5cb790930301cb34a4e"
    }
  },
  {
    "id": "reset-session-journey",
    "attempt": 1,
    "revision": "53bf0c1251+worktree",
    "observed": "chromium passed task-environment-reset-session.spec.ts and mobile-chrome passed mobile-task-environment-reload.spec.ts. The chat warning said to reset and then start a new session; the confirmation named 1 uncommitted file and offered no push for a branch without commits; after confirming, the chat warning and composer were gone and the removed notice showed; Start new session opened the new-session dialog. On the phone the Start new session action measured at least 44px tall and 80% of the notice width with no horizontal overflow. A live dev-instance run also showed the session stayed WAITING_FOR_INPUT after the page reopened, with no resume attempt or error toast.",
    "digest": "017cae7d1e9b5a5c54770c91a7569eb53873cb063b489d8dd5b32e7a29997c1a",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-04/e2e-chromium.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-04/e2e-mobile.log"
    ],
    "review": {
      "desktop/reset-dialog": {
        "capture": "/home/user/.cache/kdev-control/runs/session-environment-reload/task-04/desktop-reset-dialog.png",
        "simplicity": "The existing confirmation swaps its generic loss line for the file count and drops the push option; no new control.",
        "visual": "The count reads as the one destructive line, the acknowledgment stays below it, and the dialog fits without scrolling.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/reset-session": {
        "capture": "/home/user/.cache/kdev-control/runs/session-environment-reload/task-04/desktop-reset-session.png",
        "simplicity": "One notice with one action replaces the composer; it reuses the existing new-session dialog.",
        "visual": "The notice sits where the composer was, with the action aligned right on the same row.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/reset-session": {
        "capture": "/home/user/.cache/kdev-control/runs/session-environment-reload/task-04/phone-reset-session.png",
        "simplicity": "Same notice and action as desktop, stacked.",
        "visual": "Copy wraps cleanly and the full-width action is touch sized above the bottom edge.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-04/e2e-chromium.log": "b5f1e9c523657efc2faefa7297bf4abe594c1cf2f357a600aec9089fc45b843f",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-04/e2e-mobile.log": "c66e40ce98f332336c4452c614a52f41e03ecfaeec59cb37f5f49a87bd6b9c07",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-04/desktop-reset-dialog.png": "f86e9a490d98c4cf653820386b0af8ae675d659cae4396934fdb6b862b7c34ba",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-04/desktop-reset-session.png": "57d24e483526937a06ee773f36bacbde1143209b8f5281914dfcde3a4d0ab090",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-04/phone-reset-session.png": "1998b070c649f28e4cc855377947eba9838ee6bb0c1dffa7e2e99bf3bae10a37"
    }
  }
]
```
