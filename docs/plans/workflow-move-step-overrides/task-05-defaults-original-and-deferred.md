---
id: "05-defaults-original-and-deferred"
title: "Predicted defaults, set as original, deferred starts, and sessionless preflight"
status: done
wave: 5
depends_on:
  - "04-e2e-docs-and-promotion"
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007
acceptance_criteria:
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.4
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.6
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.2
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.6
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.4
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.7
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007.1
system_design:
  - ../../specs/tasks/system-design/workflow-move-step-overrides.md
---

# Task 05: Predicted defaults, set as original, deferred starts, and sessionless preflight

## Summary

Make every Step settings control open on the value the entry would use, add
the `set_as_original` option, keep the recorded original free of startup
overrides, carry move options into deferred starts, and preflight a forced
first start before the move commits.

Testing reversed the `set_as_original` option and its **Make this the
original model** checkbox; work order 06 removes them.

## Scope

- Backend: `set_as_original` field and validation, config key collisions,
  `plan_mode: false` clearing inherited plan mode, preview `defaults`,
  `plan_mode`, and `recipient.is_original`, the lifecycle original capture,
  the original snapshot merge, deferred-start option consumption and marker
  replacement, and the session-less preflight.
- Frontend: draft holds only changes, controls render preview defaults,
  On/Off switches, and the **Make this the original model** checkbox.
- `scripts/dev-isolated` puts `apps/backend/bin` on `PATH` for the mock agent.
- Public docs and locales for the new copy and field.

## Exclusions

- A task-level model pin.
- Offering **Make this the original model** in the chat model picker.

## Acceptance conditions

1. Each control opens on the preview default, and a move that keeps every
   default sends the same payload as before.
2. A move with `set_as_original` changes what a later `restore_original`
   restores, and a startup override never becomes the original.
3. A blocked task's deferred start applies the latest move's options once, and
   a forced first start with a failing executor check leaves the task
   unchanged.

## Verification

```bash
cd apps/backend && go test -trimpath ./internal/workflow/move ./internal/task/service ./internal/agent/runtime/lifecycle -count=1
cd apps/backend && go test -trimpath ./internal/orchestrator -run 'Move|Preview|Deferred|Original|PlanMode' -count=1
cd apps/web && pnpm exec vitest run components/task hooks/domains/kanban lib/api/domains
cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check
```

## Likely files

- `apps/backend/internal/workflow/move/{types,normalization,overlay}.go`
- `apps/backend/internal/workflow/models/models.go`
- `apps/backend/internal/orchestrator/workflow_move_preview*.go`
- `apps/backend/internal/orchestrator/workflow_session_config.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/orchestrator/session_launch.go`
- `apps/backend/internal/agent/runtime/lifecycle/session.go`
- `apps/backend/internal/task/service/service_workflow.go`
- `apps/web/components/task/workflow-move-step-settings*.ts(x)`
- `apps/web/lib/api/domains/kanban-api.ts`, `workflow-move-session-overrides.ts`

## Risks

- The startup capture is shared with start-step session rules; a wrong
  fallback model would change what existing workflows restore.
- Replacing a pending marker races with an unblock that is claiming it.

## Results

Legacy order with unknown evidence. Implemented in 9aa00c3d26 and 047da71771. Predicted defaults, deferred-start options, and the sessionless preflight landed; plan mode now shows in chat.
The work order's verification commands passed when it was committed.
