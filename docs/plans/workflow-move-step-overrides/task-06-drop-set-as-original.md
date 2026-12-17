---
id: "06-drop-set-as-original"
title: "Drop set as original and keep On/Off defaults current"
status: done
wave: 6
depends_on:
  - "05-defaults-original-and-deferred"
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007
acceptance_criteria:
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.1
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.4
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007.1
system_design:
  - ../../specs/tasks/system-design/workflow-move-step-overrides.md
---

# Task 06: Drop set as original and keep On/Off defaults current

## Summary

Remove the `set_as_original` move option and its checkbox so a move's model
override behaves like a chat model change. Clear an On/Off choice that a later
default change made equal to the default, so the form sends only real changes.

## Scope

- Backend: remove `set_as_original` from the entry options, overlay, and
  `StepEntryOverride`, the original snapshot merge, and the preview's
  `recipient.is_original`. Keep the lifecycle capture that records the
  profile's model when a startup override applies (AC-007.1).
- Frontend: remove the checkbox, the draft field, the payload field, the
  preview type, and its locale keys. Clear On/Off draft values that equal the
  settled default.
- Public docs drop the field.

## Exclusions

- Restoring the original on sessions other than the task's original session
  (kdlbs/kandev#5945).

## Acceptance conditions

1. `set_as_original` is no longer accepted, sent, or shown.
2. After a profile choice makes Start agent's default equal an earlier On/Off
   choice, the form shows no change for it and sends no `auto_start`.

## Verification

```bash
cd apps/backend && go test -trimpath ./internal/workflow/... ./internal/task/... ./internal/agent/runtime/lifecycle -count=1
cd apps/backend && go test -trimpath ./internal/orchestrator -count=1
cd apps/web && pnpm exec vitest run components/task lib/api/domains
cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check
cd apps/web && pnpm run e2e:run --host --shards 1 --project chromium tests/workflow/workflow-step-settings-move-defaults.spec.ts tests/workflow/workflow-step-settings-move-entry.spec.ts
```

## Likely files

- `apps/backend/internal/workflow/move/{types,normalization,overlay}.go`
- `apps/backend/internal/workflow/models/models.go`
- `apps/backend/internal/orchestrator/workflow_move_set_as_original*.go`
- `apps/backend/internal/orchestrator/{workflow_session_config,event_handlers_streaming,workflow_move_preview*}.go`
- `apps/backend/internal/task/models/models.go`
- `apps/web/components/task/workflow-move-step-settings*.ts(x)`, `workflow-move-options.tsx`
- `apps/web/lib/api/domains/{workflow-move-session-overrides,workflow-move-preview-types,kanban-api}.ts`
- `apps/web/src/locales/*/task.json`

## Risks

- Clearing On/Off values from a render-driven update must converge; the
  model picker already showed a render loop when two writers disagreed.

## Results

Legacy order with unknown evidence. Implemented in 7f4783e1d7. Set as original was dropped and On/Off values that equal the default are cleared.
The work order's verification commands passed when it was committed.
