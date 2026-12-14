---
id: "03-office-task-views"
title: "Enable Office list triage"
status: done
wave: 2
depends_on:
  - "01-office-task-detail"
  - "02-regular-task-views"
plan: "plan.md"
requirements:
  - REQ-OFFICE-TASK-WORKSPACE-002
  - REQ-OFFICE-HUMAN-DONE-001
  - REQ-UI-TASK-VIEW-CONTROLS-001
acceptance_criteria:
  - AC-OFFICE-TASK-WORKSPACE-002.1
  - AC-OFFICE-TASK-WORKSPACE-002.2
  - AC-OFFICE-TASK-WORKSPACE-002.3
  - AC-OFFICE-TASK-WORKSPACE-002.4
  - AC-OFFICE-TASK-WORKSPACE-002.5
  - AC-OFFICE-TASK-WORKSPACE-002.6
  - AC-OFFICE-TASK-WORKSPACE-002.7
  - AC-OFFICE-TASK-WORKSPACE-002.8
  - AC-OFFICE-HUMAN-DONE-001.5
  - AC-UI-TASK-VIEW-CONTROLS-001.1
  - AC-UI-TASK-VIEW-CONTROLS-001.2
  - AC-UI-TASK-VIEW-CONTROLS-001.3
  - AC-UI-TASK-VIEW-CONTROLS-001.4
system_design:
  - ../../specs/office/system-design/task-workspace.md
  - ../../specs/office/system-design/human-done-final-step.md
  - ../../specs/ui/system-design/task-view-controls.md
---

# Task 03 Enable Office list triage

## Summary

Make Office groups real and give users task actions in the list. Use the same Office results for Board and List.

## In scope

- Apply group options after existing task filtering. Preserve tree nesting and loaded-page identity.
- Add group headings, counts, collapse, and Add task through the existing dialog with valid defaults.
- Reuse Office project and priority edits in the row. Preserve authorization and rollback.
- Adopt the shared toolbar and use a focused status picker for the phone board.

## Out of scope

- A backend grouping API, total counts across unloaded pages, and new Office transition rules.

## Acceptance

- Priority grouping changes headings and counts. An inline edit moves the row to its matching group. The result remains correct after a search or Load more.
- Add task opens with valid defaults and uses the existing submission and error paths.
- A phone user can search, group the list, open a task, and move a task from its Board menu.

## ASCII UI preview

See [UI-03 Office task list and board](plan.md#ui-03-office-task-list-and-board) and the acceptance IDs above.

```text
Desktop: [Search____] [New task] [Board icon | List icon] [Filter icon] [Display icon]
         Title                    Priority  Project         Labels
         v High (2 loaded)                                               [+]
           Send incident updates  High      Status portal   [customer-facing]
Phone:   [Search tasks________] [+] [View settings icon]
         v High (2) then title, status, and a Properties icon
         Board shows [In review 2 v]
```

## Verification

Run from the repository root with the dependencies in the plan.

```bash
pnpm --dir apps/web exec vitest run app/office/tasks/task-board.test.ts app/office/tasks/task-grouping.test.ts app/office/components/new-task-dialog-create-payload.test.tsx
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/office/tasks.spec.ts tests/office/property-pickers.spec.ts tests/office/board-done-final-step.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --no-build --project mobile-chrome tests/office/mobile-tasks.spec.ts tests/office/mobile-new-task-dialog.spec.ts tests/office/mobile-board-done-final-step.spec.ts
```

## Files likely touched

- `apps/web/app/office/tasks/tasks-list.tsx`
- `apps/web/app/office/tasks/tasks-content.tsx`
- `apps/web/app/office/tasks/tasks-toolbar.tsx`
- `apps/web/app/office/tasks/task-group.tsx`
- `apps/web/app/office/tasks/task-board.tsx`
- `apps/web/app/office/tasks/task-row.tsx`
- `apps/web/app/office/tasks/use-tasks-tree.ts`
- `apps/web/app/office/tasks/task-grouping.test.ts` (new)
- `apps/web/app/office/components/new-task-dialog.tsx`
- `apps/web/app/office/components/new-task-draft.ts`
- `apps/web/e2e/tests/office/mobile-tasks.spec.ts`

Update the relevant English and translated labels in the existing locale namespaces.

## Dependencies

[01-office-task-detail](task-01-office-task-detail.md), [02-regular-task-views](task-02-regular-task-views.md).

## Risks

- Loaded group counts need stable membership when a parent is on another page or search result.
- The standard creation form requires a project. Group defaults must preserve existing draft content and show effective choices.

## Parallelism

Sequential in the primary session.

## Inputs

- Read both referenced designs. Use the existing Office fixtures and the regular mobile column picker.

## Results

Desktop and phone checks passed for Office grouping and task actions. The phone Board status selector and move action passed with the existing task API.
The compact-list checks covered group boundaries, aligned project controls, and priority and project edits in the phone Properties sheet at 320 pixels.
