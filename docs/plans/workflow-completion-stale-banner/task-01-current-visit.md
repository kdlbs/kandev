---
id: "01-current-visit"
specification_version: 1
title: "Scope completion status to the current visit"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-STEP-AUTHORITY-004
  - REQ-TASKS-STEP-AUTHORITY-005
acceptance_criteria:
  - AC-TASKS-STEP-AUTHORITY-004.2
  - AC-TASKS-STEP-AUTHORITY-005.2
system_design:
  - ../../specs/tasks/system-design/workflow-completion.md
---

# Task 01: Scope completion status to the current visit

## Summary

Completion status and recovery actions appear only for the step visit that
produced them. A manual move clears the banner.

## In scope

- The current-visit repository read and its three callers.
- Repository, service and browser regressions.

## Out of scope

- Row deletion, proof admission, scheduler and wording changes.

## Acceptance

- After a move, the summary and recovery GET are empty and retry returns 409.
- Leaving and re-entering the same step does not restore the old status.
- A blocker on the current visit still shows with its retry action.

## ASCII UI preview

View "selected conversation after a manual move": the banner is absent on
desktop and phone. [Full preview](plan.md#ascii-ui-preview).
AC-TASKS-STEP-AUTHORITY-005.2.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/task/repository/sqlite/workflow_completion.go","apps/backend/internal/task/repository/sqlite/workflow_completion_current_test.go","apps/backend/internal/task/repository/interface.go","apps/backend/internal/task/service/workflow_completion.go","apps/backend/internal/task/service/workflow_completion_current_test.go","apps/backend/internal/backendapp/gateway.go","apps/web/e2e/tests/workflow/workflow-completion.spec.ts","apps/web/e2e/tests/workflow/mobile-workflow-completion.spec.ts"],"scenarios":[{"id":"manual-move-clears","ac":["AC-TASKS-STEP-AUTHORITY-004.2","AC-TASKS-STEP-AUTHORITY-005.2"],"owner":"01-current-visit","setup":"task with a blocked completion evaluation","action":"move the task manually and reload","expected":"no completion banner; retry rejected","check":"Go regressions and managed Playwright","surfaces":["desktop","phone"]}]}
```

## Verification

Write the repository regression first and confirm it fails.

```bash
(cd apps/backend && go test ./internal/task/repository/sqlite ./internal/task/service -run 'WorkflowCompletion' -count=1)
(cd apps/backend && go test ./internal/backendapp -run 'StatusSummary' -count=1)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run tests/workflow/workflow-completion.spec.ts --project=chromium)
(cd apps/web && pnpm e2e:run tests/workflow/mobile-workflow-completion.spec.ts --project=mobile-chrome)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- The scenario inputs above.

## Dependencies

None.

## Risks

- Test fixtures that store an evaluation without a matching transition ID will
  stop projecting it and need a real visit.

## Parallelism

`sequential`

## Inputs

- System design, "Task status and recovery wire contract".
- `GetCurrentWorkflowWaitForTask` and its projection test as the pattern.

## Results

Pending.
