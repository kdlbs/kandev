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
completed. A person's explicit manual Retry or Try next may also continue a
completed task while preserving its completed state. Automatic failed-route
Retry and due policy retries stay refused on completed tasks, so those routes
remain in manual recovery. One work order covers the change.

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

- A continuation permission for the automatic `auto_provider_failover`
  successor's start, withheld from automatic failed-route and policy retries.
- A separate permission for explicit manual Retry/Try next, carried through
  prompt dispatch and its missing-execution fresh-start fallback. Ordinary
  prompts do not receive this permission.
- Regression tests for completed and cancelled tasks, failed-route Retry
  refusal, due policy retry refusal, and manual route actions across resumable
  and cold paths.

### Out of scope

- Changing the prompt used by failed-route Retry on other task states. That
  retry still sends the captured user prompt and can repeat finished work
  (AC 001.3). The prompt defect predates this package and needs its own design,
  covering requests that never ran and their attachments.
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
- `dynamic_launch.go`: set the flag in `startDynamicRelaunchCreatedSession`
  only when the captured route reason is `RouteReasonAutoProviderFailover`.
  Give explicit manual route actions separate permission in `promptTaskOptions`
  and carry it through `handlePromptDispatchFailure` to the
  missing-execution fallback's `startCreatedSessionOptions`. Store the route
  reason in the deferred payload so automatic replay cannot infer prompt
  behavior from a session projection that a failed replay later changed.
  Preserve manual permission from stored launch origin, including older
  payloads without a route reason. Refuse completed-task automatic
  non-continuation relaunches before resetting the session, terminally drop
  their deferred records, and leave the session in manual recovery. Refuse
  route actions on cancelled tasks.

Marking the session `completion_follow_up` was rejected: it would exclude the
successor from workflow reuse and turn evaluation, unlike the agent it replaces.

## Tests

| Criterion | Test |
| --- | --- |
| 001.8 launch and task state | `TestMidTurnFailover_ContinuesConversationOfCompletedTask` |
| 001.8 cancelled task | `TestMidTurnFailover_DoesNotContinueCancelledTask` |
| 001.8 ceiling-deferred replay | `TestMidTurnFailover_DeferredLaunchContinuesCompletedTask` |
| 001.8 failed-route retry refused | `TestDynamicRouteAction_FailedRouteRetryRefusesCompletedTask` |
| 001.8 deferred retry replay safety | `TestDynamicRouteAction_FailedRouteRetryDeferredOnCeilingDropsAfterTwoSweeps` |
| 001.8 due policy retry refused | `TestDynamicPolicyRecoveryDoesNotContinueCompletedTask` |
| 001.8 manual Retry/Try next, resumable and cold | `TestDynamicRouteAction_ManualRecoveryStartsOnCompletedTask` |
| 001.8 manual ceiling replay and legacy payload | `TestDynamicRouteAction_ManualRecoveryCeilingReplayStartsOnCompletedTask` |
| 001.8 manual action on cancelled task | `TestDynamicRouteAction_ManualRecoveryOnCancelledTaskIsRefused` |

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
  the current expectation leaves that route in manual recovery. Deferred
  relaunches preserve their route reason in the payload, so a failed replay
  cannot turn a later failed-route Retry into a completed-task continuation.
  The retry prompt on other task states still sends the captured user prompt;
  changing it needs separate design for requests that did not run and their
  attachments.
  Checks: red/green retry regression, completed-task successor and deferred
  replay tests, ordinary-start and cancellation refusals, focused race tests,
  changed-Go lint, specification validation and the delivery handoff.

- 2027-01-01, the user superseded the previous exclusion and chose to allow
  explicit manual Retry and Try next on completed tasks. Their route-action
  origin grants continuation through prompt dispatch and cold fresh-start
  fallback; automatic failed-route Retry and due policy retry remain refused.
  The task stays `COMPLETED` during launch, run and turn end. The retry prompt
  is unchanged. The correction adds resumable/cold manual-action,
  cancelled-task refusal and manual-origin replay regressions.

- 2026-12-31, CodeRabbit's P1 review comment 5112577944 on PR #6555 confirmed
  that a due policy retry is not the automatic successor of AC 001.1 or 001.5.
  Only a captured `auto_provider_failover` route may continue a completed task. Add scenario
  `completed-task-policy-retry-refused`; keep the policy route in manual
  recovery and do not change its prompt behavior.

## Verification results

The provider-failover successor and explicit manual Retry/Try next receive
completed-task continuation permission from their distinct origins. Automatic
failed-route Retry and due policy retries stay in manual recovery; ordinary
starts and cancelled-task launches remain refused. The automatic successor and
manual route actions keep the task `COMPLETED` through launch, running
reconciliation and turn end.

- Formatter: `python3 scripts/verification_format.py --write` and check mode
  passed for the changed Go and Markdown files. The `gofmt (backend)` hook
  passed.
- Changed Go lint: `bash scripts/lint-go-changed` passed with 0 issues on all
  seven changed Go files.
- Focused race tests: the work-order selection passed, including provider
  failover, ordinary starts, cancellation, automatic failed-route Retry and
  due policy refusal, manual Retry and Try next across resumable and cold
  paths, and current plus legacy manual-origin replay across two sweeps.
- Pre-commit hooks passed for all eleven changed files.
- Specification validation: `python3 scripts/list-docs.py validate` and
  `python3 scripts/lint-spec-files.py --all` passed.
- `git diff --check` passed.

The two-sweep failed-route Retry test reproduced a second-sweep launch before
the captured-reason refusal. Its current regression verifies that the first
sweep drops the deferred record, no sweep launches an agent, the session stays
`WAITING_FOR_INPUT` with `action_required` manual recovery, and task state stays
`COMPLETED`. The policy-recovery regression also failed before the permission
was narrowed; it now verifies the real due recovery sweep launches no agent and
returns the session to manual recovery on a completed task.

Earlier QA ran an isolated instance with a simulated provider. Its automatic
switch and later follow-up left the task completed; it also exercised the
failed-route retry under the prior behavior. That retry result is historical
and superseded by the new refusal regression. The mock provider had no quota
classification, so the isolated run used a temporary classifier rule and mock
command that were not committed.

No live provider usage limit was exercised.
No Office route action was exercised.

## Risks

- A wider permission would let new work start on completed tasks. Only the
  captured `auto_provider_failover` relaunch and explicit manual route-action
  origin set it; ordinary prompts and automatic retries do not.
- A completed task whose route waits for a retry now needs manual recovery.
  The retry prompt on other task states remains unchanged and may repeat the
  captured user prompt; a separate design is needed for that prompt contract.
- No real provider limit was exercised.
