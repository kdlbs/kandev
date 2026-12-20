---
id: "02-no-environment-state"
title: "No-environment state"
status: done
wave: 2
depends_on:
  - "01-secret-value-cause"
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-004
acceptance_criteria:
  - AC-WORKSPACES-TASK-ENV-MANAGER-004.1
  - AC-WORKSPACES-TASK-ENV-MANAGER-004.3
system_design:
  - ../../specs/workspaces/system-design/task-environment-manager.md
---

# Task 02: No-environment state

## Summary

When the task has no environment, such as after a reset, show no notice, no
marks, and no reset action, and say the next message starts a new
environment. Design: [Reset-needed check](../../specs/workspaces/system-design/task-environment-manager.md#reset-needed-check),
[Apply notice](../../specs/workspaces/system-design/task-environment-manager.md#apply-notice).

## In scope

- `environment` in the pending response, from
  `GetTaskEnvironmentByTaskID` through the caller-scoped reader.
- `PendingState.environment`; `applyNoticeMode` returns a `fresh` mode that
  renders the muted line and ignores the fallback flag.
- New copy in every supported locale.
- Extend the desktop E2E reset scenario: after reset, the notice and its
  Reset action are gone and the fresh-environment line shows; a further
  binding save adds no notice.

## Out of scope

Relaunching the session from the panel.

## Acceptance

1. After a successful reset, the pending check returns `environment: false`
   and the panel shows the fresh-environment line with no Reset action.
2. A binding or secret save in that state shows no notice and no marks.
3. After the next launch, changes mark again.

## Verification

```bash
cd apps/backend && go test ./internal/agent/handlers/ -run 'TaskEnvironment' -count=1
cd apps/web && pnpm exec vitest run components/task/environment/environment-pending.test.ts
cd apps/web && pnpm run i18n:check
cd apps/web && pnpm e2e:run tests/task/task-environment-panel.spec.ts
bash scripts/lint-go-changed <changed-go-files>
```

## Likely files

- `apps/backend/internal/agent/handlers/task_environment_handlers.go` (+ test)
- `apps/web/components/task/environment/environment-pending.ts` (+ test),
  `environment-apply-notice.tsx`, `environment-editors.tsx`
- `apps/web/lib/types/task-environment.ts`, `apps/web/src/locales/*/task.json`
- `apps/web/e2e/tests/task/task-environment-panel.spec.ts`, `task-environment-panel-helpers.ts`

## Risks

The session's `task_environment_id` still names the deleted row after a
reset; the backend lookup, not that field, decides the state.
