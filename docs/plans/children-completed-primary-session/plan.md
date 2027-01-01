---
created: 2026-12-12
status: implemented
requirements:
  - REQ-TASKS-SUBTASK-COMPLETION-TRIGGER-004
system_design:
  - ../../specs/tasks/system-design/subtask-completion-parent-commit.md
legacy_specs: []
---

# Keep child completion on the parent's primary session

## Overview

[Issue #5844](https://github.com/kdlbs/kandev/issues/5844) concerns the
conversation that carries an automatic parent transition. One work order
reproduces the misroute, corrects the choice before evaluation, and verifies
delivery through the existing workflow lifecycle.

- [Parent conversation selection](../../specs/tasks/requirements/subtask-completion-trigger.md)
- [Parent session selection and commit](../../specs/tasks/system-design/subtask-completion-parent-commit.md#parent-session-selection)

## Reproduction and root cause

At `820d50abf357`, a temporary Go test overlay used the SQLite test repository,
the workflow engine and two mock executions. Give the parent two sessions in
`WAITING_FOR_INPUT`, start B one minute after A and explicitly set A primary.
With one completed child, run `processOnChildrenCompleted` on a step that
moves to the next step. Let that step reuse the current conversation and
auto-start with the prompt `VERIFY`.

The test observed `before=A selected=B`, then `after=B` and one prompt to
`exec-B`. The assertion that A remained primary failed. This reproduced
the promotion and prompt without needing a context reset. The reporter's
history evidence and the reset target get separate regression assertions.

In `apps/backend/internal/orchestrator/event_handlers_children_completed.go`,
`parentCompletionContext` uses `GetActiveTaskSessionByTaskID`. The query in
`apps/backend/internal/task/repository/sqlite/session.go` orders active rows
only by descending start time and takes one. That choice feeds evaluation
and the transition. In `event_handlers_workflow.go` the lifecycle records the
source ID and `keepCurrentWorkflowStepSession` can promote the session it
keeps. Changing only promotion would still send the work to B.

## Scope and technical approach

Use the existing `ListActiveTaskSessionsByTaskID` in the parent handler and
apply `preferPrimarySession` from `event_handlers_github_pr_workflow.go` to
the newest-first list. This keeps the same active states and fallback in
one read of session rows. Keep missing sessions and read errors retryable.
Document the choice in the coordination guide with the implementation.

Leave shared repository semantics, explicit destinations, profile changes,
queue promotion, child readiness, Office reconciliation and other triggers
alone. The plan author label in `task/service/plan_service.go` needs the
actual writer's identity, which can differ from either the primary or the
latest session. That issue, broader promotion logging and repair of past
moves are outside this change.

## Tests

All criteria below belong to `AC-TASKS-SUBTASK-COMPLETION-TRIGGER-004`.
Backend paths are relative to `apps/backend/internal/orchestrator/`.

| Criteria | Evidence |
| --- | --- |
| .1, .2 | In `event_handlers_children_completed_primary_test.go`, add `TestProcessOnChildrenCompleted_PrefersActivePrimary`. Check immediate-entry history, reset, prompt, primary flags and redelivery. |
| .1 | Extend `TestProcessOnChildrenCompleted_QueuesAutoStartWhileParentIsRunning` in `event_handlers_children_completed_busy_test.go` with a newer waiting helper. |
| .2 | Retain `TestProcessOnEnter_SameProfileNewPromptRecipient` in `event_handlers_workflow_same_profile_policy_test.go` and `TestWorkflowSessionTargetUsesTaskEffectiveSourceProfile` in `workflow_session_target_test.go` as switch controls. |
| .3, .4 | In `event_handlers_children_completed_primary_test.go`, add `TestProcessOnChildrenCompleted_ActiveSessionFallback` for inactive primary, empty eligible set and read failure with retry. Retain `TestProcessOnChildrenCompleted_DoesNotCreateSessionForParent` in `event_handlers_children_completed_success_test.go`. |

## E2E tests

For .1 and .2, extend the successful parent in the Chromium test
`moves the parent only after every active child succeeds` in
`apps/web/e2e/tests/workflow/workflow-children-completed.spec.ts`.
Observe the board move, session-specific history and retained primary through
the running backend. Go tests own mock execution and reset assertions.
No rendered controls change.

## Work orders

- [x] [Task 01. Select the active parent primary](task-01-select-parent-session.md)

## Verification results

The regression and delivery checks passed. The two-session regression selected
the newer helper before the production change and the active primary after it.
The focused orchestrator suite, configured-switch controls, busy-parent queue,
fallback and retry cases passed. Go lint reported zero issues. The Chromium
`workflow-children-completed.spec.ts` case passed and observed the parent move
in the primary session's history with the helper session unchanged and not
primary. Public documentation tests and validation, the specification catalog
and lint, and `git diff --check` passed. A review fixup stabilized pre-existing
posted-message and transient-retry test races and clarified the no-session
recovery path in the public guide; focused race and Chromium checks passed.
Exact commands and outcomes are in the
[work order](task-01-select-parent-session.md#results).

## Risks

The list loads all active rows and their worktrees. It excludes historical
sessions. The selection reflects the read snapshot, so a concurrent manual
promotion or a later WIP admission can change the eventual recipient under
existing rules. Do not write a primary flag during lookup or override a
configured switch to compensate.
