---
id: "01-office-task-detail"
title: "Make Office task details readable"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-OFFICE-TASK-WORKSPACE-001
acceptance_criteria:
  - AC-OFFICE-TASK-WORKSPACE-001.1
  - AC-OFFICE-TASK-WORKSPACE-001.2
  - AC-OFFICE-TASK-WORKSPACE-001.3
  - AC-OFFICE-TASK-WORKSPACE-001.4
  - AC-OFFICE-TASK-WORKSPACE-001.5
  - AC-OFFICE-TASK-WORKSPACE-001.6
system_design:
  - ../../specs/office/system-design/task-workspace.md
---

# Task 01 Make Office task details readable

## Summary

Give Office tasks one readable simple detail view with a desktop pane and a full phone page. Keep the existing task data and edit paths.

## In scope

- Move the existing detail content and activity actions into a body that the task route and desktop pane can share.
- Use one title and one subtask list. Keep review state, comments, and the link to the current workbench.
- Reuse the property controls in a right rail or bottom sheet. Preserve missing, read-only, and error states.
- Keep empty optional blocks out of the main reading order. Keep the existing create actions available.

## Out of scope

- A new run store, an Office authority change, and redesigning the advanced workbench.

## Acceptance

- Desktop detail opens beside Tasks and restores focus and scroll when it closes. Open full links to the same task's canonical route.
- A 393 px phone and a narrow fine-pointer window show usable task content. A phone user opens Properties, changes priority, and returns.
- A task in review shows the pending decision state and one subtask list. Direct links and permitted run navigation work.

## ASCII UI preview

See [UI-01 Office task detail](plan.md#ui-01-office-task-detail) and the acceptance IDs above.

```text
Desktop: Tasks list | Task ID [Open full]
                    | Task title
                    | Description / Subtasks / Activity
Phone: [Back] Task title   [Properties]
       Description / Subtasks / Activity
       Properties opens a bottom sheet
```

## Verification

Run from the repository root with the dependencies in the plan.

```bash
pnpm --dir apps/web exec vitest run components/task/simple/task-properties.test.tsx components/task/simple/chat-activity-tabs.test.tsx
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/office/tasks.spec.ts tests/office/task-content-editing.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --no-build --project mobile-chrome tests/office/mobile-task-detail-layout.spec.ts tests/office/mobile-task-update-permission.spec.ts
```

## Files likely touched

- `apps/web/app/office/tasks/[id]/page.tsx`
- `apps/web/app/office/tasks/tasks-list.tsx`
- `apps/web/app/office/tasks/tasks-content.tsx`
- `apps/web/components/task/simple/OfficeSimplePane.tsx`
- `apps/web/components/task/simple/task-properties.tsx`
- `apps/web/e2e/tests/office/tasks.spec.ts`
- `apps/web/e2e/tests/office/mobile-task-detail-layout.spec.ts` (new)

Update the relevant English and translated labels in the existing locale namespaces.

## Dependencies

None.

## Risks

- Avoid duplicate subscriptions and writes when switching between the pane and full page.
- Use the existing phone task and picker layouts. Check the content bounds in both pointer modes.

## Parallelism

Sequential in the primary session.

## Inputs

- Read the Task detail section of the system design.
- Use the current property picker and shared task pane tests as precedents.

## Results

Desktop preview, focus return, and full task editing passed in Chromium. Phone properties, review state, and update permissions passed in mobile Chrome.
