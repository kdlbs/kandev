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
completed while its agent is still working, and that agent then reaches a usage
limit, the next candidate must continue the conversation and leave the task
completed. One work order covers the change.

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

- A continuation permission for the automatic successor's start.
- Regression tests for completed and cancelled tasks.

### Out of scope

- Manual Retry and Try next, which send a prompt and skip this check.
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
- `dynamic_launch.go`: set the flag in `startDynamicRelaunchCreatedSession`.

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

Refusal of new work on a completed task stays covered by the existing
`scheduleTaskForSession` tests; add a case only if none exists.

No browser test is planned. No rendered UI changes.

## Work orders

- [x] [Task 01: Continue on a completed task](task-01-completed-task-successor.md)

## Verification results

The completed-task continuation is narrowly enabled by the automatic dynamic
relaunch path. Ordinary scheduling still refuses completed tasks, cancelled
tasks do not launch successors, and the task remains `COMPLETED` through
runtime reconciliation and the turn-end review write.

- Formatter: `python3 scripts/verification_format.py --write` and its check
  mode passed for the three changed Go files.
- Changed Go lint: `bash scripts/lint-go-changed` on the three changed Go files
  passed with 0 issues.
- Focused regression tests: the orchestrator race-test selection in the work
  order passed.
- Specification validation: `python3 scripts/list-docs.py validate` and
  `python3 scripts/lint-spec-files.py --all` passed.
- `git diff --check` passed.

A ceiling-deferred replay on a completed task has its own regression test,
which fails without the continuation permission.

Review QA also ran an isolated instance with a simulated provider. The task was
moved to Done while the first candidate was working. The automatic switch, the
failed-route retry and a later follow-up left it completed. A successor that
also reached its limit or exited at startup left it completed too. A cancelled
task started no successor. Without the permission the same run failed with the
error in the issue. The mock provider has no quota classification, so the run
used a temporary classifier rule and mock command that were not committed.

No live provider usage limit was exercised.

## Risks

- A wider permission would let new work start on completed tasks. Only the
  dynamic relaunch sets it.
- The failed-route retry shares the changed function. It was exercised in the
  isolated run and has no completed-task regression test.
- No real provider limit was exercised.
