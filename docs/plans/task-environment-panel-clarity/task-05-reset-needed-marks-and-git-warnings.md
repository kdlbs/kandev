---
id: "05-reset-needed-marks-and-git-warnings"
title: "Reset-needed marks and Git warnings"
status: done
wave: 3
depends_on:
  - "02-reset-needed-check"
  - "03-env-file-git-status"
  - "04-compact-panel-layout"
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-004
  - REQ-WORKSPACES-TASK-ENV-MANAGER-005
  - REQ-WORKSPACES-TASK-ENV-MANAGER-007
acceptance_criteria:
  - AC-WORKSPACES-TASK-ENV-MANAGER-004.1
  - AC-WORKSPACES-TASK-ENV-MANAGER-004.2
  - AC-WORKSPACES-TASK-ENV-MANAGER-004.3
  - AC-WORKSPACES-TASK-ENV-MANAGER-004.4
  - AC-WORKSPACES-TASK-ENV-MANAGER-004.6
  - AC-WORKSPACES-TASK-ENV-MANAGER-004.7
  - AC-WORKSPACES-TASK-ENV-MANAGER-005.8
  - AC-WORKSPACES-TASK-ENV-MANAGER-007.4
  - AC-WORKSPACES-TASK-ENV-MANAGER-007.5
system_design:
  - ../../specs/workspaces/system-design/task-environment-manager.md
---

# Task 05: Reset-needed marks and Git warnings

## Summary

Mark reset-needed rows and list them in the apply notice, and show the Git
warning on env files.
Design: [Apply notice](../../specs/workspaces/system-design/task-environment-manager.md#apply-notice)
and [Git status](../../specs/workspaces/system-design/task-environment-manager.md#git-status).

## In scope

- `useEnvironmentPending(sessionId)` with the reload triggers of the design.
- Row shading (no outline) and `(!)` icon; group header counts; toolbar
  chips and filters for reset-needed and Git warning.
- Notice with key list, dismissal keyed by the key list, and the no-record
  fallback to the existing in-memory pending flag.
- Git warning icon on env file headers and text in the env file editor.
- Localized copy in every supported locale.

## Out of scope

Marking env file edits.

## ASCII UI preview

See [UI-01 and UI-02 in the plan](plan.md#ascii-ui-preview). Excerpt of UI-01:

```text
| (!)2  /!\1  (x)1  [G]1                                   [R] |
| /!\ This session runs without 2 changes: API_URL, OLD_FLAG.  |
|     ...                          [Reset environment]  [x]   |
| v [1] api                   3  (!)1               (i)  [+]   |
|::  API_URL      -> api-url     (!)          [e]  [-]     ::|
| v api/.env                  4  [G]                (i)  [+]   |
```

## Acceptance

1. Unit tests map pending keys to rows across groups, list removed keys only
   in the notice, re-show a dismissed notice when the key list changes, and
   use the fallback when `recorded` is false.
2. Env file Git warning shows for `not_ignored` and tracked worktree files
   only.

## Verification

```bash
cd apps/web && pnpm exec vitest run components/task/environment
cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check
```

## Likely files

- `apps/web/components/task/environment/use-environment-pending.ts` (new, + test)
- `apps/web/components/task/environment/environment-apply-notice.tsx`
- `apps/web/components/task/environment/environment-row.tsx`, `environment-group.tsx`
- `apps/web/components/task/environment/environment-env-file-group.tsx`, `env-file-entry-editor.tsx`
- `apps/web/lib/state/slices/` UI slice for dismissal
- `apps/web/src/locales/*/task.json`

## Risks

The check must re-run after a reset relaunch; tie it to session state and
task environment identity, not only to own mutations.

## Results

- `markedPendingKeys`, `pendingSecretIds`, `pendingSignature`, and
  `applyNoticeMode` unit tests cover row mapping, removed keys only in the
  notice, re-show after the key list changes, and the no-record fallback.
- `environmentApplyDismissed` slice; the check reloads with the panel and on
  session state or task environment identity changes, and after the
  notice's own reset.
- The Git warning shows for tracked or not-ignored worktree files; the env
  file editor shows the same text through the impact statement.
