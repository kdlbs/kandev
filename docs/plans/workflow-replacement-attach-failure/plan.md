---
created: 2026-12-12
status: complete
requirements:
  - REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-001
  - REQ-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-002
system_design:
  - ../../specs/tasks/system-design/workflow-profile-readiness.md
  - ../../specs/tasks/system-design/workflow-profile-session-lifecycle.md
  - ../../specs/tasks/system-design/task-launch-failure-recovery.md
legacy_specs: []
---

# Workflow replacement workspace attachment failure

## Overview

[Issue #5854](https://github.com/kdlbs/kandev/issues/5854) reports a silent
failure in v0.108. A second step requests a fresh session on a retained
`plugin_remote` workspace. When attachment fails, keep the original conversation
usable, record the replacement as failed and explain the stopped switch in
the original chat.

Tasks owns this repair because workflow entry selects the recipient and owns
the unpromoted session. The active [workflow requirement](../../specs/tasks/requirements/workflow-profile-session-lifecycle.md)
(001.11, 001.15, 001.16) and [launch error requirement](../../specs/tasks/requirements/task-launch-failure-recovery.md)
(002.2, 002.5, 002.9) already cover it. Follow the
[readiness design](../../specs/tasks/system-design/workflow-profile-readiness.md#replacement-workspace-attachment),
[recipient lifecycle](../../specs/tasks/system-design/workflow-profile-session-lifecycle.md#failure-and-recovery)
and [error ownership](../../specs/tasks/system-design/task-launch-failure-recovery.md#error-scope-september-14-amendment).

## Reproduction and cause

1. Configure B to start a new session or select a profile with no reusable
   conversation. Complete step A on a ready plugin workspace.
2. In `orchestrator/executor/executor_environment_reuse.go`,
   `applyExecutorRunningMetadata` correctly withholds A's execution ID from B.
   In `agent/runtime/lifecycle/executor_plugin_retained.go`, the provider
   requires both a previous execution ID and B's own matching running row.
   Copying A's ID would violate [session isolation](../../specs/tasks/requirements/additional-session-workspace-reuse.md).
3. In `orchestrator/event_handlers_workflow.go`, `prepareWorkflowReplacementSession`
   has already allocated B. It calls `LaunchPreparedSession` with
   `StartAgent: false`. In `executor/executor_execute.go`, only an agent start
   claims a process attempt. The refusal still goes through
   `WithWorkflowLaunchFailureOwnership` and `transitionLaunchFailure`.
4. Production wires `SetOnSessionStateTransition` in `orchestrator/service.go`.
   Its `persistLaunchFailureTaskSessionState` in `event_handlers_streaming.go`
   returns unchanged for an empty attempt ID. The error hook and state event
   never run. The workflow marks a Dynamic route if applicable and returns.
   Legacy step entry logs the error and restores A to waiting. B stays
   `CREATED` without a reason. The task step can already have moved.

At `d38f0fb8f7f3`, temporary Go test overlays injected the reported refusal.
The production callback left B non-primary and CREATED with an empty error.
The fixture fallback wrote FAILED with the refusal. Both kept A primary and
running at the helper boundary, before caller recovery. This isolates the
write path without running a remote provider.

The minimal regression uses the existing SQLite-backed workflow attach test,
a manager refusal and the production transition callback. Omitting that
callback uses a different fallback write and can mask the bug.

## Scope and technical approach

1. [Task 01](task-01-settle-replacement.md) records the failed, unstarted
   destination with a single guarded update and the existing stamped history
   and session publication. The existing process-attempt write requires an
   attempt and the asynchronous bootstrap commit requires a running execution.
   Neither exists here. Keep both guards intact.
2. [Task 02](task-02-show-switch-failure.md) consumes that accepted outcome
   to publish one localized workflow status for A. This is separate from B's
   actionable failure. Reuse the transcript and session picker.

Cover definitive workspace attach failures after allocation for explicit new
sessions and profile switches that require a fresh session. Exclude preflight
and resolution failures, post-promotion rollback, automatic retries, backfilling old sessions, changes to plugin
attachment, step movement, runtime identity or shared error scope. No schema,
protocol, dependency or feature flag changes.

## ASCII UI preview

### UI-01. Source chat after a refused switch

Before, the composer returns without an explanation. After, the existing
scrolling transcript shows one workflow notice above the usable composer.
Desktop tabs and the phone session picker stay in place. The wording and
line breaks are illustrative. No new action, focus change or forced scroll.

```text
Desktop                                  Phone
[Source*] [Replacement: Failed]           [Source v]
[!] The next step couldn't start.        [!] The next step couldn't
    Workspace attachment failed.             start. Workspace
                                             attachment failed.
[Message...                     ]        [Message...            ]
```

Opening the failed session shows its own error history. UI-01 covers
AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.11 and
AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-002.5.

## Tests

- Workflow 001.11 and launch 002.2, 002.9 use
  `TestCreateNewSessionForStepKeepsCurrentSessionWhenWorkspaceAttachFails`
  and
  `TestCreateNewSessionForStep_MarksRouteActionRequiredWhenWorkspaceAttachFails`
  in task 01. Exercise production callbacks and read back both rows, error
  history and events.
- Workflow 001.15, 001.16 use `TestWorkflowAllocationFailedAndLaunchErrorRefusalControls`
  and the scheduling rollback tests. The repository test in task 01 races
  ownership changes against the failure write.
- Launch 002.5 and workflow 001.11 use the idempotent notice and localized
  status checks in task 02. Include an unrelated active task error.

## E2E tests

Task 02 covers UI-01 live and after reload in
`apps/web/e2e/tests/workflow/mobile-workflow-replacement-attach-failure.spec.ts`
using `mobile-chrome` and the paired `desktopTestPage` fixture. The browser
proves visibility while the backend regression owns the actual refusal.

## Work orders

- [x] [Task 01. Settle the unstarted replacement](task-01-settle-replacement.md)
- [x] [Task 02. Explain the failed switch in source chat](task-02-show-switch-failure.md)

## Verification results

Both work orders are implemented. The production transition callback still
leaves the attemptless destination `CREATED`; the orchestrator now settles it
through the guarded repository write, then publishes the session-scoped error
stamp, history and state event. The source conversation receives one
idempotent localized warning.

- The fixed, Dynamic attach and allocation regressions pass with the strict
  production callbacks installed. They read back `FAILED`, the non-primary
  source, the stamped completed lifecycle history and the matching state
  event. Route `action_required` is applied only after an accepted write, and
  retryable, already-running, stale and canceled-caller outcomes are covered.
- `TestCommitWorkflowReplacementAttachFailure` passes on SQLite, including
  stale incarnation, changed generation, start attempt, execution owner,
  parking, existing error and duplicate delivery. Its PostgreSQL counterpart
  skips because `KANDEV_TEST_POSTGRES_DSN` is not set in this environment.
- `go run ./cmd/sqlguard ./internal`, `go test -race ./internal/persistence/storeconformance`,
  the changed-Go linter and the full orchestrator package passed. The web
  typecheck, lint and i18n checks passed.
- The paired desktop/phone Playwright scenario passed (`1 passed`): live
  delivery, reload, source usability and the replacement's own history.
- Post-commit message failures remain retryable: a later settlement reuses the
  stored stamp and deterministic IDs to finish missing history or the source
  notice without releasing the reservation or publishing another terminal
  event.

## Risks

- The source can still accept prompts. A task-wide failure or a second set
  of recovery actions would give the wrong session control.
- An attach error can arrive after ownership changes. An unconditional state
  update or a fallback based only on session state can fail a successor.
- The provider can still refuse a fresh session. Supporting a new execution
  on retained plugin compute requires separate provider work.
