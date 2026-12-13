---
id: "01-settle-replacement"
title: "Record the failed workspace attachment on the unstarted replacement"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-001
  - REQ-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-002
acceptance_criteria:
  - AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.11
  - AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.15
  - AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.16
  - AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-002.2
  - AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-002.9
system_design:
  - ../../specs/tasks/system-design/workflow-profile-readiness.md
  - ../../specs/tasks/system-design/workflow-profile-session-lifecycle.md
  - ../../specs/tasks/system-design/task-launch-failure-recovery.md
---

# Task 01. Settle the unstarted replacement

## Summary

Record a definitive workspace refusal on the fresh destination before returning
the attach error. Keep source recovery and the task's existing primary-aware
state rules intact.

## In scope

1. Start with `TestCreateNewSessionForStepKeepsCurrentSessionWhenWorkspaceAttachFails`.
   Move this case from the oversized profile test file to the focused file
   below. Wire `SetOnSessionStateTransition(svc.transitionTaskSessionState)`,
   `SetOnLaunchFailed(svc.handleLaunchFailed)` and the primary-aware reconcile
   callback as in production. Use the service-backed message creator and
   memory event bus. Inject the reported identity refusal at the manager
   boundary. Verify `StartAgent` is false and no sibling execution ID crosses.
   Run the first verification command before implementation. Expect a
   non-primary CREATED row with an empty error instead of FAILED.
2. Handle the error from `LaunchPreparedSession` at
   `prepareWorkflowReplacementSession`, where both session IDs and the
   resolved generation are known. Use a bounded detached context as in
   `restoreTaskStateAfterWorkflowSwitchFailure` and destination
   `withSessionPromptAdmission`. Skip switched or superseded launches,
   already-running results and retryable session recovery guards.
3. Add a narrow repository method `CommitWorkflowReplacementAttachFailure`
   following `CommitQuickChatStartFailureIfCurrentAttempt` and
   `lockTaskSessionRow`. Match the allocated task, session, queue incarnation
   and route generation. In one transaction require non-primary CREATED,
   no process start attempt, no parking handoff, no existing error and no
   `executors_running` row **for that destination**. A live source on the same
   environment is expected. Use SQLite and PostgreSQL metadata expressions,
   preserve other keys and return the change flag and committed timestamp.
   Write FAILED, completion and update times, a safe workspace-attach summary
   and a stamped session-scoped `LastAgentError` together. Use existing
   bootstrap phase, generic launch category, bounded sanitized detail and
   valid recovery policy. Do not persist raw wrapped errors or select scope
   by matching English strings.
4. Only the successful writer releases B's reservation and emits history and
   state. Persist the recovery entry through the completed lifecycle-history
   path, using the same deterministic ID, stamp, sanitized metadata and
   actions, then `publishAcceptedTaskSessionState` with the refreshed
   destination.
   Preserve `markDynamicRouteActionRequired` for the failed generation.
   Wire the strict callback in the Dynamic attach regression and the
   allocation harness too. In the latter, verify that replay preserves
   the first failure stamp, the prepared route and the source. A lost
   ownership check must not mark a newer route. Return the original wrapped
   cause, joining persistence errors without turning failure into success.
   A history publication error must not suppress the committed state event.
   Leave a single accepted outcome for task 02.

## Out of scope

No synthetic process attempt, unconditional state fallback, new table,
plugin change, task failure, start retry, source queue drain or prompt replay.
Keep existing launch-attempt guards, profile-resolution cleanup and rollback
after promotion unchanged.

## Acceptance

- The fixed and Dynamic tests persist one failed secondary with safe error
  history and a matching state event. The primary, task, workspace, source
  runtime and queue survive. No user prompt or agent process starts for B.
- A duplicate, superseded or stale failure cannot mutate a new owner or
  publish twice. A distinct accepted entry can still allocate normally.
- Reopening the stored session shows the same stamp. The prepared route
  and scheduling rollback remain correct even if the request was cancelled.

## Verification

Run from the repository root. Supply the test PostgreSQL DSN through
`KANDEV_TEST_POSTGRES_DSN` for the PostgreSQL case. Report a skip explicitly.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run '^TestCreateNewSessionForStepKeepsCurrentSessionWhenWorkspaceAttachFails$' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/repository/sqlite -run '^Test(Postgres)?CommitWorkflowReplacementAttachFailure$' -count=1 -v)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator ./internal/orchestrator/executor ./internal/agent/runtime/lifecycle -run '^Test(CreateNewSessionForStep.*WorkspaceAttachFails|WorkflowAllocation.*|WorkflowReplacementAttachFailure.*|SwitchSessionForStepRollback.*|QueuedTurnStartProfileSwitchFailureKeepsMessageQueuedOnSource|TransitionTaskSessionState_LateLaunchFailureYieldsToNewParkingStamp|LaunchSession_PreparedSecondaryRefusalPreservesPrimaryTask|ReuseExistingEnvironment_AttachOnlyDoesNotAdoptSiblingExecution|ManagerReopensStoppedPluginExecutorByAttachingRetainedEnvironment)$' -count=1)
(cd apps/backend && go run -trimpath ./cmd/sqlguard ./internal)
(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
git diff --check
```

## Files likely touched

Paths are relative to `apps/backend/internal/`.

- `orchestrator/event_handlers_workflow.go`
- `orchestrator/workflow_replacement_failure.go` and `orchestrator/workflow_replacement_failure_test.go` (new)
- `orchestrator/event_handlers_workflow_profile_test.go`
- `orchestrator/event_handlers_workflow_dynamic_profile_test.go`
- `orchestrator/workflow_allocation_idempotency_test.go`
- `task/repository/sqlite/metadata_launch_error_cas.go`
- `task/repository/sqlite/session_launch_error_cas_test.go`
- `task/repository/sqlite/session_launch_error_postgres_test.go`

## Dependencies

None.

## Risks

The default fixture accepts an attemptless failure. Keep the production
transition callback installed. A status message can create a completed
lifecycle turn. Check for zero agent prompts and live turns separately from
historical markers.

## Parallelism

Sequential.

## Inputs

[Plan and cause](plan.md#reproduction-and-cause),
[attachment design](../../specs/tasks/system-design/workflow-profile-readiness.md#replacement-workspace-attachment),
[launch ownership](../../specs/tasks/system-design/task-launch-failure-recovery.md#error-scope-september-14-amendment)
and [switch supersession](../../specs/tasks/system-design/workflow-switch-launch-supersede.md).
Use `transitionBootstrapFailure` for publication order and
`session_launch_failure_primary_test.go` for primary ownership checks.

## Results

Implemented. The production transition callback still leaves the attemptless
destination `CREATED`; `prepareWorkflowReplacementSession` now settles it
through `CommitWorkflowReplacementAttachFailure`. The write requires the
allocated task, session, queue incarnation and route generation, plus a
non-primary `CREATED` row with no start attempt, execution owner, parking
handoff or prior error. An accepted write stores `FAILED`, completion time,
the safe workspace-attach summary and a stamped session-scoped
`last_agent_error`, then releases the reservation.

The recovery entry is persisted as completed lifecycle history before the
terminal event, so its marker is visible to every subscriber and no active
turn is opened on the unstarted replacement. Dynamic `action_required` is
applied only after the accepted write, without a second state event; the one
authoritative `FAILED` transition carries the refreshed row and timestamp.

- Command 1 passed. The fixed regression reads back a failed non-primary
  destination with the error stamp, one completed lifecycle history entry and
  one matching state event; the source stays running, primary and answerable.
  It also asserts no active destination turn and no `turn.started` event. The
  Dynamic regression keeps `action_required` for its generation, and the new
  ownership cases prove that retryable, already-running and stale outcomes
  leave the route retryable, while a canceled caller still settles.
- Command 2 passed on SQLite for the accepted write and every stale or
  competing predicate, including duplicate delivery. The PostgreSQL
  counterpart skipped because `KANDEV_TEST_POSTGRES_DSN` is not set in this
  environment. The history-write error case proves a later settlement reuses
  the stored stamp and deterministic message IDs to finish missing history and
  the source notice without another terminal event.
- Command 3 passed, including the allocation replay controls and switch
  rollback cases.
- `go run ./cmd/sqlguard ./internal`, `go test -race ./internal/persistence/storeconformance`,
  the changed-Go linter, `go build ./...` and the full orchestrator package
  passed.
