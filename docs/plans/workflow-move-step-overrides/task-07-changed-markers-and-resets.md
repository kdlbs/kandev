---
id: "07-changed-markers-and-resets"
title: "Mark changed step settings and offer resets"
status: done
wave: 7
depends_on:
  - "06-drop-set-as-original"
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006
acceptance_criteria:
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.9
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.10
system_design:
  - ../../specs/tasks/system-design/workflow-move-step-overrides.md
---

# Task 07: Mark changed step settings and offer resets

## Summary

Testing found the **Use step default** text links hard to scan, and the Start
agent default changing after a profile choice looked arbitrary. Mark changed
controls in amber with a reset icon each, add **Reset all**, and explain a
Start agent default that comes from a session switch.

## Scope

- Backend: the preview's `defaults.auto_start` carries `reason:
  "session_switch"` when only the session switch starts the agent.
- Frontend: `stepSettingsChangedFields` lists changed controls and drives the
  count. Each changed control is amber and has a reset icon button. The
  header has **Reset all**. Start agent shows the switch hint.
- Copy in every locale.

## Exclusions

- Changing which values the form sends (AC-006.4 stays as is).

## Acceptance conditions

1. Changing the model and an agent option counts as one changed control, and
   only changed controls are amber with a reset icon.
2. **Reset all** clears every change and disappears.
3. After a profile switch makes Start agent default to On on a step without
   auto-start, the control shows the switch hint.

## Verification

```bash
cd apps/backend && go test -trimpath ./internal/orchestrator -run 'PreviewWorkflowMove' -count=1
cd apps/web && pnpm exec vitest run components/task lib/api/domains
cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check
cd apps/web && pnpm run e2e:run --host --shards 1 --project chromium tests/workflow/workflow-step-settings-move.spec.ts tests/workflow/workflow-step-settings-move-defaults.spec.ts tests/workflow/workflow-step-settings-move-entry.spec.ts
cd apps/web && pnpm run e2e:run --host --shards 1 --no-build --project mobile-chrome tests/workflow/mobile-workflow-step-settings-move.spec.ts
```

## Likely files

- `apps/backend/internal/orchestrator/workflow_move_preview_defaults.go`
- `apps/web/components/task/workflow-move-step-settings*.ts(x)`
- `apps/web/lib/api/domains/workflow-move-preview-types.ts`
- `apps/web/src/locales/*/task.json`

## Risks

- **Reset all** must sit outside the collapsible trigger, because a button
  cannot nest in another button.

## Results

Legacy order with unknown evidence. Implemented in 7f2fee07e5 and 0db0e26300. Changed markers, per-control resets, Reset all, and the session switch hint landed; the recipient check was tightened.
The work order's verification commands passed when it was committed.
