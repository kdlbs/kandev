---
id: "04-board-follows-new-task"
specification_version: 1
title: "Show the new task on the phone board"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-MOBILE-TASK-NAVIGATION-003
acceptance_criteria:
  - AC-UI-MOBILE-TASK-NAVIGATION-003.1
  - AC-UI-MOBILE-TASK-NAVIGATION-003.2
system_design:
  - ../../specs/ui/system-design/phone-task-feedback.md
---

# Task 04: Show the new task on the phone board

## Summary

After creation from the phone board, the board moves to the step that holds the new task.

## In scope

- A one-shot follow intent for the phone board.

## Out of scope

- Opening the task and desktop board scroll.

## Acceptance

- The new task is visible after Start task.
- Auto-focus off or a manual step change leaves the board alone.

## UI mocks

View `ui-02` in `mocks.html`: the board header shows the new task's step and its card (AC 003.1).

## Scenarios

```json
{"version": 1, "inputs": ["apps/web/components/kanban/swimlane-kanban-content.tsx", "apps/web/components/kanban-board.tsx", "apps/web/hooks/domains/kanban/use-kanban-actions.ts", "apps/web/e2e/tests/task/mobile-creation-auto-focus.spec.ts"], "scenarios": [{"id": "follow", "ac": ["AC-UI-MOBILE-TASK-NAVIGATION-003.1", "AC-UI-MOBILE-TASK-NAVIGATION-003.2"], "setup": "phone board on the first step", "action": "start a task, once with auto-focus on and once off", "expected": "the card is visible when on; the step is unchanged when off", "check": "extend mobile-creation-auto-focus.spec.ts", "surfaces": ["phone/board"], "owner": "04-board-follows-new-task"}]}
```

## Verification

- follow (AC-UI-MOBILE-TASK-NAVIGATION-003.1, AC-UI-MOBILE-TASK-NAVIGATION-003.2): phone board on the first step; start a task, once with auto-focus on and once off; expect the card is visible when on; the step is unchanged when off. Check: extend mobile-creation-auto-focus.spec.ts.

```bash
(cd apps && pnpm install --frozen-lockfile)
make build-backend build-web
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/task/mobile-creation-auto-focus.spec.ts)
```

## Files likely touched

- `apps/web/components/kanban/swimlane-kanban-content.tsx`
- `apps/web/components/kanban-board.tsx`
- `apps/web/hooks/domains/kanban/use-kanban-actions.ts`
- `apps/web/e2e/tests/task/mobile-creation-auto-focus.spec.ts`

## Dependencies

None.

## Risks

- The workflow step can change after the create response. Follow that first change only.

## Parallelism

`sequential`

## Inputs

- `useMobileColumnIndex` in `swimlane-kanban-content.tsx`.
- `handleDialogSuccess` in `use-kanban-actions.ts`; its third `meta.autoFocus` argument.

## Results

Completed. `mobile-creation-auto-focus.spec.ts` passed its focused follow-after-create case: creation followed the new task's step and preserved manual selection.

Review follow-up: the board now keeps a one-shot intent for the created task and follows its first step
change (`hooks/domains/kanban/use-followed-task-step.ts`). The hook and `mobile-kanban-focus` unit tests
cover following, another workflow, and cancellation.
