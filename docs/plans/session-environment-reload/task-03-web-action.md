---
id: "03-web-action"
specification_version: 1
title: "Offer reload from the freshness warning"
status: pending
wave: 3
depends_on: ["02-admission"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SESSION-ENV-RELOAD-001
  - REQ-EXECUTORS-SESSION-ENV-RELOAD-002
acceptance_criteria:
  - AC-EXECUTORS-SESSION-ENV-RELOAD-001.1
  - AC-EXECUTORS-SESSION-ENV-RELOAD-001.2
  - AC-EXECUTORS-SESSION-ENV-RELOAD-002.1
  - AC-EXECUTORS-SESSION-ENV-RELOAD-002.2
  - AC-EXECUTORS-SESSION-ENV-RELOAD-002.3
  - AC-EXECUTORS-SESSION-ENV-RELOAD-002.4
system_design:
  - ../../specs/executors/system-design/session-environment-reload.md
---

# Task 03: Offer reload from the freshness warning

## Summary

Add **Reload environment** to the task chat warning and the Environment panel's apply notice, read
from the shared freshness result. Show progress, failures, and the open-terminal note; force a
freshness refresh on the result event. Prove the integrated journey on desktop and phone and update
the public docs.

## In scope

- `reload` on the pending view type and `requestEnvironmentReload` in `lib/ws/task-environment.ts`.
- Per-session reload state from `session.environment_reload` and the in-flight request.
- Forced freshness refresh on `succeeded` and `failed`.
- Shared action component and hook; reload copy in the chat warning; reason line in the panel.
- Localized copy in every locale; phone layout per UI-02.
- Mock agent support for an environment probe and conversation history echo after `session/load`.
- Public docs in `docs/public/executors.md` and `docs/public/sessions-and-review.md`.

## Out of scope

- Backend reload and admission (tasks 01 and 02).
- A marker inside Terminal panes.

## Acceptance

- With a verified pending change on an eligible session, both surfaces offer Reload first; it shows
  progress, then the warning clears only after the refreshed freshness check reports current.
- An ineligible session shows the reason in the panel and no action anywhere; loading, unknown,
  current, and no-environment states show no action.
- The integrated journey passes on `chromium` and `mobile-chrome` with masked screenshots of each
  surface state.

## ASCII UI preview

See the [full preview](plan.md#ascii-ui-preview). Structure is required; copy and spacing are
illustrative. Applies to AC-002.1 to AC-002.4.

### UI-01 · Chat warning (desktop)

```text
| ! Settings changed since the agent started. Reload restarts only the agent      |
|   and keeps the conversation and files.  [Reload environment] [View environment]|
```

### UI-02 · Chat warning (phone)

```text
| ! Settings changed since the agent   |
|   started. Reload restarts only the  |
|   agent and keeps the conversation   |
|   and files.                         |
| [        Reload environment        ] |
| [         View environment         ] |
```

### UI-03 and UI-04 · Panel apply notice, eligible and ineligible

```text
|   NPM_TOKEN (secret rotated), API_URL (definition changed)|
|                                    [Reload environment]   |

|   1 change is not in this session: NPM_TOKEN (added)      |
|   Reload isn't available: this runtime doesn't support it.|
```

### UI-05 · Progress, failure, success

```text
[ (spinner) Reloading environment ]   (disabled)
Reload failed: NPM_TOKEN has two conflicting sources.  [Reload environment]
Toast: Environment reloaded. Open terminals keep their old values; new terminals use the new ones.
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/cmd/mock-agent/scenarios.go",
    "apps/web/components/task/chat/composer-status-notices.test.tsx",
    "apps/web/components/task/chat/composer-status-notices.tsx",
    "apps/web/components/task/environment/environment-apply-notice.test.tsx",
    "apps/web/components/task/environment/environment-apply-notice.tsx",
    "apps/web/components/task/environment/environment-pending.ts",
    "apps/web/components/task/environment/environment-reload-action.tsx",
    "apps/web/e2e/tests/task/mobile-task-environment-reload.spec.ts",
    "apps/web/e2e/tests/task/task-environment-panel-helpers.ts",
    "apps/web/e2e/tests/task/task-environment-reload-helpers.ts",
    "apps/web/e2e/tests/task/task-environment-reload.spec.ts",
    "apps/web/hooks/domains/session/use-environment-reload.ts",
    "apps/web/lib/state/slices/ui/environment-reload.test.ts",
    "apps/web/lib/state/slices/ui/environment-reload.ts",
    "apps/web/lib/state/task-environment-refresh.ts",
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
    "apps/web/src/locales/zh-tw/task.json",
    "docs/public/executors.md",
    "docs/public/sessions-and-review.md"
  ],
  "scenarios": [
    {
      "id": "reload-journey",
      "ac": [
        "AC-EXECUTORS-SESSION-ENV-RELOAD-001.1",
        "AC-EXECUTORS-SESSION-ENV-RELOAD-001.2",
        "AC-EXECUTORS-SESSION-ENV-RELOAD-002.1",
        "AC-EXECUTORS-SESSION-ENV-RELOAD-002.3"
      ],
      "owner": "03-web-action",
      "setup": "Worktree task with the mock agent, two bound secrets, an untracked file, a modified file, an unpushed commit, a running dev process, and one open terminal",
      "action": "Rotate one secret and remove the other binding, click Reload environment in chat, then ask the agent for its environment probe and history echo and open a new terminal",
      "expected": "Progress shows, the warning clears after refresh, the agent reports the new value and no removed key, history echo shows earlier messages, the new terminal matches, the old terminal is unchanged, files, commit, branch, workflow step, and process survive, and the toast names open terminals",
      "check": "pnpm e2e:run --project chromium tests/task/task-environment-reload.spec.ts with masked screenshots and UI review",
      "surfaces": ["desktop/chat", "desktop/panel", "desktop/progress", "desktop/success"]
    },
    {
      "id": "reload-phone-and-reasons",
      "ac": [
        "AC-EXECUTORS-SESSION-ENV-RELOAD-002.2",
        "AC-EXECUTORS-SESSION-ENV-RELOAD-002.4"
      ],
      "owner": "03-web-action",
      "setup": "Phone viewport; one eligible worktree session and one session whose agent cannot restore, each with a verified pending change",
      "action": "Reload from the panel on the eligible session; force a conflict and retry; open the panel on the ineligible session",
      "expected": "Full-width 44px actions without overflow, localized failure with a working retry, and the reason line with no action on the ineligible session",
      "check": "pnpm e2e:run --project mobile-chrome tests/task/mobile-task-environment-reload.spec.ts with masked screenshots and UI review",
      "surfaces": ["phone/chat", "phone/panel", "phone/failure", "phone/unavailable"]
    },
    {
      "id": "reload-state-units",
      "ac": [
        "AC-EXECUTORS-SESSION-ENV-RELOAD-002.1",
        "AC-EXECUTORS-SESSION-ENV-RELOAD-002.3"
      ],
      "owner": "03-web-action",
      "setup": "Store with loading, unknown, current, no-environment, and pending freshness states; reload events for another session and an old execution",
      "action": "Render both notices per state and dispatch events and lost responses",
      "expected": "Action only for verified pending and available; foreign events ignored; an accepted response alone never clears the warning; succeeded forces one refresh",
      "check": "vitest composer-status-notices.test.tsx, environment-apply-notice.test.tsx, environment-reload.test.ts, task-environment.test.ts",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root. For each scenario, save masked screenshots of every listed surface,
assertion output, and the UI review. Never retain secret values in artifacts; assert presence or
equality through the probe without printing values.

- AC-001.1, AC-001.2, AC-002.1, AC-002.3 (reload-journey): the history echo proves the restored
  conversation; the old terminal check proves open terminals are unchanged.
- AC-002.2, AC-002.4 (reload-phone-and-reasons): measure action heights and horizontal overflow.
- AC-002.1, AC-002.3 (reload-state-units): include a lost response followed by a reconnect.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/chat/composer-status-notices.test.tsx components/task/environment lib/state/slices/ui/environment-reload.test.ts lib/ws/task-environment.test.ts)
(cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --project chromium tests/task/task-environment-reload.spec.ts tests/task/task-environment-panel.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/task/mobile-task-environment-reload.spec.ts tests/task/mobile-task-environment-panel.spec.ts)
node scripts/validate-public-docs.mjs
git diff --check
```

## Files likely touched

- `apps/web/components/task/chat/composer-status-notices.tsx`
- `apps/web/components/task/environment/environment-apply-notice.tsx`
- `apps/web/components/task/environment/environment-reload-action.tsx` (new)
- `apps/web/hooks/domains/session/use-environment-reload.ts` (new)
- `apps/web/lib/state/slices/ui/environment-reload.ts` (new)
- `apps/web/lib/state/task-environment-refresh.ts`, `apps/web/lib/ws/task-environment.ts`
- `apps/web/src/locales/*/task.json`
- `apps/backend/cmd/mock-agent/scenarios.go`
- `docs/public/executors.md`, `docs/public/sessions-and-review.md`

## Dependencies

Task 02.

## Risks

- The mock agent must restore history through `session/load` in E2E; without the history echo the
  journey cannot prove the restored conversation.
- The existing Environment panel E2E specs must keep passing with the new action present.

## Parallelism

`sequential`

## Inputs

- [Design: Events and refresh, Web presentation](../../specs/executors/system-design/session-environment-reload.md)
- [Task Environment panel design: Refresh](../../specs/workspaces/system-design/task-environment-focus.md#refresh)
- `feature/reload-running-task-268`: `apps/web/e2e/helpers/environment-reload.ts` and the mock
  agent probe scenario.
