---
id: "04-workflow-step-editor"
title: "Focus workflow settings on one step"
status: done
wave: 2
depends_on:
  - "02-regular-task-views"
plan: "plan.md"
requirements:
  - REQ-UI-WORKFLOW-STEP-EDITOR-LAYOUT-001
acceptance_criteria:
  - AC-UI-WORKFLOW-STEP-EDITOR-LAYOUT-001.1
  - AC-UI-WORKFLOW-STEP-EDITOR-LAYOUT-001.2
  - AC-UI-WORKFLOW-STEP-EDITOR-LAYOUT-001.3
  - AC-UI-WORKFLOW-STEP-EDITOR-LAYOUT-001.4
  - AC-UI-WORKFLOW-STEP-EDITOR-LAYOUT-001.5
  - AC-UI-WORKFLOW-STEP-EDITOR-LAYOUT-001.6
system_design:
  - ../../specs/ui/system-design/workflow-step-editor-layout.md
---

# Task 04 Focus workflow settings on one step

## Summary

Keep the compact workflows list and make the step editor the focus of an open workflow.

## In scope

- Keep workspace and per-workflow actions reachable. Use Add workflow as the primary page command.
- Show steps before workflow-wide fields. Use connected step cards in a dotted work area and show the selected step's agent, instructions, and transitions in an adjacent editor.
- Use a vertical step list and full-height editor on phones. Reuse the route save provider.
- Link to Tasks scoped to the current workflow. Preserve workflow-card and settings-search links.

## Out of scope

- New workflow event semantics, a workflow builder canvas, and repository sync changes.

## Acceptance

- Open a workflow, select steps, and edit an agent or transition from the focused editor.
- On a phone, open a step and retain its edit on Back. Save through the current settings save control.
- Synchronized and read-only workflows retain their permissions. Import, export, and existing workflow deep links work.

## ASCII UI preview

See [UI-04 Workflow settings](plan.md#ui-04-workflow-settings) and the acceptance IDs above.

```text
Desktop: [Backlog]──[Work]──[Review]──[Done] | Agent
        [View tasks]                      | Instructions
                                          | Transitions
                                          | Advanced
Phone:   Development > Review > full-height step editor
         [Back] returns with the draft
```

## Verification

Run from the repository root with the dependencies in the plan.

```bash
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/workflow/workflow-settings.spec.ts tests/workflow/workflow-settings-compact-list.spec.ts tests/workflow/workflow-import-export.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --no-build --project mobile-chrome tests/workflow/mobile-workflow-settings.spec.ts tests/workflow/mobile-workflow-settings-compact-list.spec.ts tests/workflow/mobile-workflow-import-export.spec.ts
```

## Files likely touched

- `apps/web/app/settings/workspace/workspace-workflows-client.tsx`
- `apps/web/app/settings/workspace/workspace-workflows-dialogs.tsx`
- `apps/web/components/settings/workflow-card.tsx`
- `apps/web/components/settings/workflow-pipeline-editor.tsx`
- `apps/web/components/settings/workflow-pipeline-editor-panels.tsx`
- `apps/web/e2e/pages/workflow-settings-page.ts`
- `apps/web/e2e/tests/workflow/workflow-settings.spec.ts`
- `apps/web/e2e/tests/workflow/mobile-workflow-settings.spec.ts`

Update the relevant English and translated labels in the existing locale namespaces.

## Dependencies

[02-regular-task-views](task-02-regular-task-views.md).

## Risks

- The settings provider and the focused phone editor must share one draft owner. Verify read-only and failed saves.

## Parallelism

Sequential in the primary session.

## Inputs

- Read the workflow layout design and current manual save design. Use the compact workflow tests for anchor navigation.

## Results

Desktop inspector, phone editor, drafts, and workflow import and export passed in managed Playwright. The workflow-to-Tasks route and source constraints were exercised.
