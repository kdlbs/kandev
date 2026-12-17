---
id: "03-step-settings-form"
title: "Step settings section in the shared move options form"
status: done
wave: 3
depends_on:
  - "01-entry-options-contract-and-overlay"
  - "02-model-config-application-and-preview"
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006
acceptance_criteria:
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.1
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.2
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.3
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.4
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.5
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.6
system_design:
  - ../../specs/tasks/system-design/workflow-move-step-overrides.md
---

# Task 03: Step settings section in the shared move options form

## Summary

Add a collapsible **Step settings** section to `WorkflowMoveOptionsFields`.
Every surface that uses the shared form (stepper, chat, passthrough, and the
touch Drawer) gets it, sends the new payload fields, and shows the overridden
preview.

## Scope

- Extend `WorkflowMoveEntryOptions` and `normalizeWorkflowMoveEntryOptions` in
  `lib/api/domains/kanban-api.ts`.
- Extend `WorkflowMoveOptionsDraft` and `workflowMoveOptionsPayload`, omitting
  defaults.
- Add `workflow-move-step-settings.tsx` with these controls: profile (from
  `useHandoffProfiles`), `ModelConfigSelector` bound to the recipient agent's
  capability data, mode, and plan-mode and auto-start segmented controls.
  Hide the session-mode, model, and option controls for passthrough and
  Office.
- Clear unsupported model, option, and mode values when the profile changes.
- Render the preview `move_override` source label.
- Add i18n keys to `task.json` in every supported locale. Afterwards, revert
  unrelated catalog churn from the generators.

## Exclusions

- Any new surface. The section appears only where the shared form already
  renders.

## ASCII UI preview

See UI-01 (desktop) and UI-02 (phone) in [plan.md](plan.md#ascii-ui-preview).
Required: the section is collapsed by default, controls appear in the order
Agent profile, Model, Mode, Plan mode, Start agent, each starts at
**Step default**, a persistence hint follows, the phone layout is one column
with a fixed footer, and touch targets are at least 44 pixels.

## Implementation acceptance

1. An untouched form submits exactly today's payload, and the direct actions
   are unchanged.
2. Selecting a profile, model, and Start agent: On submits `agent_profile_id`,
   `model`, and `auto_start: true`. Changing the profile clears a model the new
   agent does not support.
3. Passthrough and Office recipients show no model, option, or mode controls.

## Verification

```bash
cd apps/web && pnpm exec vitest run components/task/workflow-move-options-form.test.tsx components/task/workflow-move-options.test.ts components/task/workflow-move-step-settings.test.tsx components/task/workflow-move-preview.test.tsx lib/api/domains/kanban-api.test.ts lib/api/domains/kanban-api-move-overrides.test.ts hooks/domains/kanban/use-workflow-move-preview-overrides.test.ts
cd apps/web && pnpm run typecheck
cd apps/web && pnpm run lint
cd apps/web && pnpm run i18n:check
cd apps/web && pnpm run i18n:ratchet
```

## Likely files

- `apps/web/lib/api/domains/kanban-api.ts`, plus its test
- `apps/web/components/task/workflow-move-options.tsx`
- A new `apps/web/components/task/workflow-move-step-settings.tsx`, plus its
  test
- `apps/web/components/task/workflow-move-preview.tsx`
- `apps/web/src/locales/*/task.json`

## Risks

- `ModelConfigSelector` expects live session capability data. For a profile
  that is not yet running, use the profile's cached capability data, as
  `workflow-session-config-rule-card.tsx` does.

## Results

Legacy order with unknown evidence. Implemented in 11f9a190bf and 231d6fdd6c. The Step settings section landed in the shared form; a later commit fixed a model picker render loop.
The work order's verification commands passed when it was committed.
