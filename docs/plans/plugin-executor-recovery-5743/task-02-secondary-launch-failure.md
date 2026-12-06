---
id: "02-secondary-launch-failure"
title: "Preserve task state for a secondary launch failure"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-002
acceptance_criteria:
  - AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-002.2
  - AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-002.9
system_design:
  - ../../specs/tasks/system-design/task-launch-failure-recovery.md
---

# Task 02. Preserve task state for a secondary launch failure

## Summary

A synchronous launch refusal can fail its own session. The task follows a
failed launch only if that session still owns the primary role at the task
state write.

## In scope

- Add `TestLaunchSession_SecondaryRefusalPreservesPrimaryTask`,
  `TestLaunchSession_PreparedSecondaryRefusalPreservesPrimaryTask`, and
  `TestLaunchSession_PreparedSecondaryCannotStartCompletedTask` using the
  orchestrator launch fixture and the SQLite-backed task service. Inject the
  plugin retained identity refusal at the runtime manager boundary during
  `session.launch` with intents `start` and `start_created`.
- Share the existing early launch task reconciliation with
  `handleLaunchFailure`. Keep `TaskRuntimeStateReconcileFunc` as
  `func(context.Context, string, string, v1.TaskState) error`. Early failures
  and Quick Chat's `notifyQuickChatStartFailure` keep their current callback.
  Without the callback, use `primarySessionTaskStateStore` when available.
  Older repositories use the existing `UpdateTaskStateIfNotArchived` fallback.
- In production, the backend's `taskRepositoryAdapter` delegates
  `UpdateTaskStateIfPrimarySessionState` to the task service. That method
  publishes `task.state_changed` after a state change. Let the existing
  orchestrator callback handle parent completion checks.
- After successful reconciliation, call `onLaunchFailureRecorded` for the
  recorded agent start failure even when the task was already FAILED.
  In `handleRecordedLaunchFailure`, use the current primary flag from the
  session load that checks the error stamp. The existing scheduler checks
  task state, failure identity, and retry budget.

## Out of scope

- Plugin workspace sharing or admission policy.
- Asynchronous process-start failure handling and task-scoped error classification.

## Acceptance

- When a secondary launch fails, its session records the safe error once.
  The primary remains waiting and the task remains IN_PROGRESS after reload.
  A promotion before the failure write protects the new primary's task state.
- A failing primary can still fail its eligible task. The task service
  publishes one `task.state_changed` event. Archived and completed tasks
  retain their state.
- A later transient failure of the current primary on an already FAILED task
  can use any available retry budget. That task emits zero new state-change
  events. A secondary failure on a FAILED task remains scoped to its session.

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 -p 2 ./internal/orchestrator ./internal/orchestrator/executor ./internal/task/service ./internal/task/repository/sqlite -run '^(TestLaunchSession_(SecondaryRefusalPreservesPrimaryTask|PreparedSecondaryRefusalPreservesPrimaryTask|PreparedSecondaryCannotStartCompletedTask)|TestExecuteWithProfile_.*(LaunchFailureRequiresCurrentPrimary|EarlyFailureDoesNotFailSupersededPrimary|PersistsEarlyLaunchFailure)|TestTransientLaunchRetry_RecordsRealAgentLaunchFailure|TestQuickChatPreparedStartPersistsEarlyFailure|TestUpdateTaskStateIfPrimarySessionState_.*|TestUpdateTaskStateIfSessionState_(SkipsArchivedTask|DoesNotReopenCompletedTask)|TestService_UpdateTaskStateIfPrimarySessionStatePublishesLifecycleEvent)$' -count=1)
```

Extend `TestTransientLaunchRetry_RecordsRealAgentLaunchFailure` with an
`already_failed_primary` case. Arrange for the task to be FAILED when the
runtime returns its error, and give the current primary an unused retry
budget. Assert one retry and zero additional task state events. Cover an
already FAILED task with a secondary failure to verify the primary check.

| Lifecycle case | Assertion | Evidence |
| --- | --- | --- |
| Concurrent sessions | A refused secondary leaves a healthy primary and its task intact | New `TestLaunchSession_SecondaryRefusalPreservesPrimaryTask` |
| Ownership change or stale failure | A promotion between session failure and task state update wins | New `TestExecuteWithProfile_LaunchFailureRequiresCurrentPrimary` and the existing SQLite compare-and-set case |
| Retry and entry path | A primary stays eligible for the existing retry budget when the card is already FAILED | Extended transient launch retry test and existing task service event test |

## Files likely touched

- `apps/backend/internal/orchestrator/executor/executor.go`
- `apps/backend/internal/orchestrator/executor/executor_execute.go`
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/launch_retry.go`
- `apps/backend/internal/orchestrator/launch_retry_test.go`
- `apps/backend/internal/orchestrator/event_handlers_streaming_test.go` for the
  existing task service fixture
- `apps/backend/internal/orchestrator/executor/executor_launch_failure_primary_test.go`
- `apps/backend/internal/orchestrator/session_launch_failure_primary_test.go`

## Dependencies

None.

## Risks

The task service returns a no-change result even when a write keeps an
eligible task FAILED. The retry callback must consider that recorded failure.
The task service owns state-change events. The orchestrator owns parent
completion and transient retry scheduling.

## Parallelism

`sequential`

## Inputs

- [Task launch failure error scope](../../specs/tasks/system-design/task-launch-failure-recovery.md#error-scope-september-14-amendment)
- [Primary session ownership](../../specs/tasks/system-design/primary-session-ownership.md)

## Results

Implemented. Synchronous launch failures reconcile task state through the
primary-aware callback or repository CAS, and the recorded failure reaches the
existing retry policy even when the task was already FAILED. A failed
scheduling claim restores the task's prior state when the refusal belongs to a
secondary session, and a prepared secondary start no longer writes SCHEDULING
at all after the normal task eligibility checks. A legacy prepared session on
a task without a primary is promoted before scheduling, so its failed launch
reaches FAILED instead of stranding the task in SCHEDULING. New executor and
orchestrator tests cover owner promotion, new-session and prepared-session
refusals, completed-task refusal, legacy promotion, and the extended transient
retry cases with the SQLite-backed task service.
