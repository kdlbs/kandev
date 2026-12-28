---
created: 2026-12-28
status: draft
requirements:
  - REQ-TASKS-STEP-AUTHORITY-004
  - REQ-TASKS-STEP-AUTHORITY-005
system_design:
  - ../../specs/tasks/system-design/workflow-completion.md
legacy_specs: []
---

# Implementation Plan: Hide completion status from a left step

## Overview

A manual workflow move must remove the previous step's "Waiting for required
checks" banner. Scope the stored evaluation to the task's current visit at read
time. This also heals rows that are already stale, with no migration.

## Root cause

`task_workflow_completions` holds one row per task, tagged with `workflow_id`,
`step_id` and `entry_id`. A manual move never updates it. The status summary
loader (`backendapp/gateway.go`) and `GetWorkflowCompletionRecovery` read it by
task ID alone. The wait projection (`GetCurrentWorkflowWaitForTask`) already
filters by the current step, so only evaluations are affected.

The next prompt then calls `markWorkflowCompletionCorrectionTx`, which rewrites
the old row to `blocked` / `new_input`. That produces the reported text.

## Scope

### In scope

- Current-visit filtering for status projection, recovery GET and recovery POST.

### Out of scope

- Deleting or migrating rows.
- Changes to proof admission, the retry scheduler or banner wording.

Publication is deferred to the assigned PR step.

## Technical approach

Add `GetCurrentWorkflowCompletionEvaluation` to
`task/repository/sqlite/workflow_completion.go` and
`repository.WorkflowCompletionRepository`. It returns nil unless the row matches
the task's workflow, step and latest transition ID. Use it in the gateway loader,
`GetWorkflowCompletionRecovery` and `RequestWorkflowCompletionRecovery`.

Keep `GetWorkflowCompletionEvaluation` unchanged: the orchestrator needs the raw
row for intent matching and budgets.

A manual move already publishes `task.updated`, which reloads the summary.
The web banner renders nothing when the summary is absent, so no web change.

## ASCII UI preview

Selected conversation after a manual move (desktop and phone):

```text
Before                                  After
+------------------------------------+  +------------------------------------+
| Waiting for required checks [Again]|  | conversation                       |
| Expected  current owner decision   |  |                                    |
| Observed  new user input arrived   |  |                                    |
+------------------------------------+  +------------------------------------+
```

## Tests

| Acceptance | Evidence |
| --- | --- |
| AC-TASKS-STEP-AUTHORITY-005.2 | `workflow_completion_current_test.go`: `TestGetCurrentWorkflowCompletionEvaluation` |
| AC-TASKS-STEP-AUTHORITY-004.2 | same test, manual move; service test for rejected retry |

## E2E tests

Extend `apps/web/e2e/tests/workflow/workflow-completion.spec.ts` (chromium) and
`mobile-workflow-completion.spec.ts` (mobile-chrome): show the blocker, move the
task manually, expect the banner to disappear, also after reload.

## Work orders

- [ ] [Task 01: Scope completion status to the current visit](task-01-current-visit.md)

## Verification results

Pending.

## Risks

- A persisted summary that is already stale clears on the task's next refresh
  event or restart rebuild, not at the moment of upgrade.
