---
created: 2026-12-31
status: implemented
requirements:
  - REQ-AGENTS-DYNAMIC-PROFILE-RECOVERY-001
system_design:
  - ../../specs/agents/system-design/dynamic-profile-route-recovery.md
legacy_specs: []
---

# Implementation Plan: Dynamic successor on a completed task

## Overview

Fix [#6496](https://github.com/kdlbs/kandev/issues/6496). When a task is
completed while its agent is still working and that agent then reaches a usage
limit, the next candidate must continue the conversation and leave the task
completed. Automatic failed-route Retry stays refused on completed tasks, so
the route remains in manual recovery. One work order covers the change.

## Root cause

`startDynamicRelaunchCreatedSession` launches the successor through
`startCreatedSession`, which calls `scheduleTaskForSession`. That function
refuses every start on a `COMPLETED` task, including a replacement for an agent
that was already running. The route then fails with
`dynamic route action successor launch failed`.

## Reproduction evidence

Run on `a26fdb844b` with temporary tests and a temporary scheduling bypass, all
removed afterwards:

- The mid-turn fixture with a completed task fails with
  `dynamic route action successor launch failed`.
- Admitting `COMPLETED` in `scheduleTaskForSession` makes the successor launch,
  which confirms the cause.
- With the production runtime-state hook installed, the task stays `COMPLETED`
  after launch, after the running reconcile and after the turn-end review write.
- Without that hook the test wiring takes the executor's unguarded fallback and
  the task becomes `IN_PROGRESS`. Production installs the hook in `service.go`,
  so the regression test must install it too.

## Scope

### In scope

- A continuation permission for the automatic successor's start, withheld from
  the failed-route retry.
- Regression tests for completed and cancelled tasks and the failed-route Retry
  refusal.

### Out of scope

- Manual Retry and Try next, which send a prompt and skip this check.
- Changing the prompt used by failed-route Retry on completed tasks. The retry
  still sends the captured user prompt and can repeat finished work (AC 001.3).
  That defect predates this package and needs its own design, covering requests
  that never ran and their attachments.
- Office sessions, which use the prepared-session launch.
- Workflow evaluation when a turn ends on a completed task. The successor
  behaves like the agent it replaces.
- UI, storage schema, feature flags and public documentation.
- Publication is deferred to the assigned PR step.

## Technical approach

Start from the patch in the issue.

- `task_operations.go`: add `continuesConversation` to
  `startCreatedSessionOptions`. Have `startCreatedSession` pass it to
  `scheduleTaskForSessionStart`. That function returns without a write for a
  `COMPLETED` task when the flag is set, both on the first read and after a lost
  compare-and-swap. `scheduleTaskForSession` keeps its signature and passes
  `false`. Session terminal checks still run first.
- `dynamic_launch.go`: set the flag in `startDynamicRelaunchCreatedSession`,
  except when the session's route reason is
  `RouteReasonAutoFailedRouteRetry`.

This is the smallest correction: one internal boolean at the only gate that
refuses. It needs no stored state, because a ceiling replay reaches the same
function. Marking the session `completion_follow_up` was rejected: it would
exclude the successor from workflow reuse and turn evaluation, unlike the agent
it replaces.

## Tests

| Criterion | Test in `dynamic_midturn_replacement_test.go` |
| --- | --- |
| 001.8 launch and task state | `TestMidTurnFailover_ContinuesConversationOfCompletedTask` |
| 001.8 cancelled task | `TestMidTurnFailover_DoesNotContinueCancelledTask` |
| 001.8 ceiling-deferred replay | `TestMidTurnFailover_DeferredLaunchContinuesCompletedTask` |
| 001.8 failed-route retry refused | `TestDynamicRouteAction_FailedRouteRetryRefusesCompletedTask` |

Refusal of new work on a completed task stays covered by the existing
`scheduleTaskForSession` tests; add a case only if none exists.

No browser test is planned. No rendered UI changes.

## Work orders

- [x] [Task 01: Continue on a completed task](task-01-completed-task-successor.md)

## Decisions

- 2026-12-31, user decision relayed by the assigned reviewer in session
  `bbda1f23-1914-45bd-942d-a57405ecc243`, after the P1 review thread on PR
  #6555: preserve completed-task continuation for automatic provider failover,
  but refuse automatic failed-route Retry on a completed task. This narrows
  AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.8 and adds scenario
  `completed-task-retry-refused`. The previous expectation included retry;
  the current expectation leaves that route in manual recovery. The retry still
  sends the captured user prompt and may repeat work, so changing its prompt
  needs separate design for requests that did not run and their attachments.
  Checks: red/green retry regression, completed-task successor and deferred
  replay tests, ordinary-start and cancellation refusals, focused race tests,
  changed-Go lint, specification validation and the delivery handoff.

## Verification results

The completed-task continuation is limited to the automatic mid-turn
successor. Automatic failed-route Retry now leaves a completed task in manual
recovery instead of starting another agent session. Ordinary scheduling still
refuses completed tasks, cancelled tasks do not launch successors, and the task
remains `COMPLETED` through runtime reconciliation and turn end.

- Formatter: `python3 scripts/verification_format.py --write` and its check
  mode passed for `dynamic_launch.go` and `dynamic_midturn_replacement_test.go`.
- Changed Go lint: `bash scripts/lint-go-changed` on those two files passed with
  0 issues.
- Focused regression tests: the orchestrator race selection in the work order
  passed, including the new failed-route Retry refusal case.
- Specification validation: `python3 scripts/list-docs.py validate` and
  `python3 scripts/lint-spec-files.py --all` passed.
- `git diff --check` passed.

A ceiling-deferred replay on a completed task has its own regression test,
which fails without the continuation permission. The completed-task failed-
route Retry case failed before the route-reason guard and passed after it.

Earlier QA ran an isolated instance with a simulated provider. Its automatic
switch and later follow-up left the task completed; it also exercised the
failed-route retry under the prior behavior. That retry result is historical
and superseded by the new refusal regression. The mock provider had no quota
classification, so the isolated run used a temporary classifier rule and mock
command that were not committed.

No live provider usage limit was exercised.

## Risks

- A wider permission would let new work start on completed tasks. Only the
  dynamic relaunch sets it.
- A completed task whose route waits for a retry now needs manual recovery.
  The retry prompt on non-completed tasks remains unchanged and may repeat the
  captured user prompt; a separate design is needed for that prompt contract.
- No real provider limit was exercised.
