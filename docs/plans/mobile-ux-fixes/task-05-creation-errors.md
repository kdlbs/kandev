---
id: "05-creation-errors"
specification_version: 1
title: "Explain refused and disabled task creation"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-CREATE-RECOVERY-001
  - REQ-UI-MOBILE-TASK-NAVIGATION-004
acceptance_criteria:
  - AC-TASKS-CREATE-RECOVERY-001.16
  - AC-UI-MOBILE-TASK-NAVIGATION-004.2
system_design:
  - ../../specs/tasks/system-design/task-create-recovery.md
  - ../../specs/ui/system-design/phone-task-feedback.md
---

# Task 05: Explain refused and disabled task creation

## Summary

Repository refusals reach the dialog with their reason, and the phone footer states why Start is disabled.

## In scope

- Pre-allocation marking of the repository refusal and the footer reason text.

## Out of scope

- Other 500 causes and the recovery state machine.

## Acceptance

- The task-worktree refusal returns 400 with its message and creates no row.
- The disabled reason is visible on phone.

## UI mocks

View `ui-03` in `mocks.html`: reason line above the footer actions (AC 004.2); refusal shown as an error, not recovery (AC 001.16).

## Scenarios

```json
{"version": 1, "inputs": ["apps/backend/internal/task/service/service_tasks.go", "apps/backend/internal/task/service/executor_provider_catalog.go", "apps/backend/internal/task/handlers/task_http_create_rejection_test.go", "apps/web/components/task-create-dialog-footer.tsx", "apps/web/e2e/tests/task/mobile-task-create-recovery.spec.ts"], "scenarios": [{"id": "refusal", "ac": ["AC-TASKS-CREATE-RECOVERY-001.16"], "setup": "a registered repository inside a task worktree root", "action": "POST a task", "expected": "400 with rejection evidence and no task row", "check": "Go handler test", "surfaces": [], "owner": "05-creation-errors"}, {"id": "reason", "ac": ["AC-UI-MOBILE-TASK-NAVIGATION-004.2"], "setup": "phone dialog with a prompt and no task name", "action": "look at the footer", "expected": "the reason as text above the actions", "check": "extend mobile-task-create-recovery.spec.ts", "surfaces": ["phone/dialog"], "owner": "05-creation-errors"}]}
```

## Verification

- refusal (AC-TASKS-CREATE-RECOVERY-001.16): a registered repository inside a task worktree root; POST a task; expect 400 with rejection evidence and no task row. Check: Go handler test.
- reason (AC-UI-MOBILE-TASK-NAVIGATION-004.2): phone dialog with a prompt and no task name; look at the footer; expect the reason as text above the actions. Check: extend mobile-task-create-recovery.spec.ts.

```bash
(cd apps/backend && go test ./internal/task/handlers -run Rejection -count=1)
(cd apps/backend && go test ./internal/task/service -run TestService_CreateTask_ErrorsForTaskWorktreeRepositoryWithoutProviderIdentity -count=1)
(cd apps && pnpm install --frozen-lockfile)
make build-backend build-web
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/task/mobile-task-create-recovery.spec.ts)
```

## Files likely touched

- `apps/backend/internal/task/service/service_tasks.go`
- `apps/backend/internal/task/service/executor_provider_catalog.go`
- `apps/backend/internal/task/handlers/task_http_create_rejection_test.go`
- `apps/web/components/task-create-dialog-footer.tsx`
- `apps/web/e2e/tests/task/mobile-task-create-recovery.spec.ts`

## Dependencies

None.

## Risks

- The exact unmarked return path is not yet confirmed. Write the failing handler test first and mark the path it exposes. It must be proven to precede allocation.

## Parallelism

`sequential`

## Inputs

- `preallocation_error.go`, `handleTaskCreateFailure`, `safeRepositoryIDForTaskWorktree`.
- `resolveDisabledReason` in the footer.

## Results

Completed. Focused service and handler tests passed for the refusal reason and rejection metadata. The mobile disabled-reason E2E case passed and confirmed the reason appears as plain text above the footer actions.
