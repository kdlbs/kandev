---
created: 2026-12-25
status: done
requirements:
  - REQ-AGENTS-DYNAMIC-PROFILE-RECOVERY-001
system_design:
  - ../../specs/agents/system-design/dynamic-profile-route-recovery.md
legacy_specs: []
---

# Implementation Plan: Dynamic mid-turn successor launch

## Overview

Fix [#6164](https://github.com/kdlbs/kandev/issues/6164) and
[#6162](https://github.com/kdlbs/kandev/issues/6162). With mid-turn provider
failover enabled, the next candidate must start after a usage limit, including
when the agent started the turn itself. Task 01 makes the selected successor
launch correctly. Task 02 then admits agent-started turns, which depend on that
launch.

## Root causes

1. **The launch always fails (#6164).** `cleanupAgentExecutionWithReason` claims
   the failed execution's teardown without `preserveActiveTurn`. The retained
   `executors_running` row still names the failed profile, so
   `LaunchPreparedSession` asks for replacement stop ownership.
   `registerExecutionReplacementStopOwnerLocked` rejects the existing claim and
   the launch returns `ErrExecutionAlreadyRunning`. `launchDynamicRouteAction`
   drops that error.
2. **Agent-started turns never switch (#6162).** `midTurnCurrentAttempt` needs a
   prompt attempt record. `clearPromptAttemptEvidence` removes it when the
   dispatched prompt settles, before the agent starts its own turn.
3. **The successor would get the old request again.** Found while checking the
   proposed patches. `dynamicRelaunchPrompt` returns the last user prompt, and
   `ContinuationPrompt` puts it first, outside the data-only package. This
   violates AC 001.1. The first cause hides it today. For an agent-started turn
   it would repeat a request that already completed.

## Reproduction evidence

Run on `53e9dccbfb` with the tests from the issues, then reverted:

- `TestMidTurnFailover_LaunchesSuccessorAfterFailureCleanup` fails with
  `dynamic route action successor launch failed`.
- `TestMidTurnFailover_AgentStartedTurn/hands_off_once` fails with
  `route actions = 0, want 1`.
- Both pass with the proposed patches. A temporary probe then captured the
  successor's launch prompt: the last user message came first, before the
  continuation package, for prompted and agent-started turns.

## Scope

### In scope

- Replacement takeover of a failure-cleanup claim, and the launch error log.
- The continuation instruction for `auto_provider_failover` launches.
- The agent-started failure marker and its admission.
- One public documentation sentence.

### Out of scope

- The prompt used by automatic failed-route retry. It also resends the last user
  prompt today, although AC 001.3 excludes replay. A retry can follow a request
  that never ran, and the package bounds user text and has no attachments, so
  that change needs its own decision. Task 01 does restore its launch.
- Manual Retry and Try next prompts, classification, candidate order, circuits,
  Office sessions, UI, storage schema and feature flags.
- Publication is deferred to the assigned PR step.

## Technical approach

The proposed patches in the issues are the starting point, with three changes:

- Set the failure-cleanup mark in the `onClaimed` callback of
  `claimForcedExecutionCleanupWithValidationAndClaimed`. The patch marks the
  claim after the guard is released, which leaves a short window where the
  concurrent handoff still sees an unmarked claim and fails.
- Do not mark a maintenance-only terminal as `NativeAsyncFailure`. Otherwise a
  limit during context compaction would start a successor with no work to do.
- Select the continuation instruction in `dynamicRelaunchPrompt` when the
  session's route reason is `RouteReasonAutoProviderFailover`. Send no
  attachments and no delivery message ID, because the message was already
  accepted. Keep plan mode, so a planning session does not start to implement.

This reuses the current claim map, event payload and continuation package. It
adds two booleans and one constant, with no new state or schema.

| Provider path | Behavior | Evidence |
| --- | --- | --- |
| ACP v2 native error terminal with delivery identity | Marked and admitted | Lifecycle and orchestrator tests |
| ACP v2 maintenance-only error | Not marked, manual recovery | Lifecycle test |
| ACP v1 and terminals without delivery identity | Not marked, unchanged | Existing `TestNativeAsync` tests |

## Tests

| Criterion | Test |
| --- | --- |
| 001.1 launch and prompt | `dynamic_midturn_replacement_test.go`: `TestMidTurnFailover_LaunchesSuccessorAfterFailureCleanup` |
| 001.1 ownership | `execution_teardown_ownership_test.go`: `TestRegisterExecutionReplacementStopOwner_TakesOverOnlyFailureCleanup` |
| 001.5 marker | `native_notification_error_test.go`: `TestNativeAsyncNotificationErrorSafeguards` |
| 001.5 admission | `dynamic_midturn_agent_turn_test.go`: `TestMidTurnFailover_AgentStartedTurn` |

No browser test is planned. No rendered UI changes, and the integrated Go test
covers failure event, cleanup, selection and launch.

## Work orders

- [x] [Task 01: Launch the mid-turn successor](task-01-successor-launch.md)
- [x] [Task 02: Hand off agent-started turns](task-02-agent-started-turns.md)

## Verification results

Initial run on `53e9dccbfb` plus the implementation change:

- Every regression failed before its correction for the expected reason.
- Focused race tests passed (66 orchestrator tests and 9 lifecycle tests):
  - `(cd apps/backend && go test -trimpath -race ./internal/orchestrator -run 'MidTurn|NativeAsync|RegisterExecutionReplacementStopOwner|ExecutionTeardown|FailedRoute|DynamicRelaunch|LaunchDynamicRouteAction' -count=1)`
  - `(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle -run 'NativeAsync' -count=1)`
- Full package suites and build passed:
  - `(cd apps/backend && go test ./internal/orchestrator ./internal/agent/runtime/lifecycle ./internal/orchestrator/watcher)`
  - `(cd apps/backend && go build ./...)`
- Changed-file Go lint reported `0 issues.`:
  - `bash scripts/lint-go-changed <changed-go-files>`
- In `internal/backendapp` only `TestUsageHistoryToggleOffStopsWritesAndKeepsErasure`
  and `TestUsageHistoryToggleReenableCatchesUpOffPeriodWork` failed; both failed
  the same way on the untouched base commit `53e9dccbfb`.
- Spec and formatting checks passed:
  - `python3 scripts/list-docs.py validate`
  - `python3 scripts/lint-spec-files.py --all`
  - `git diff --check`

PR #6201 fixup verification (teardown claim token retention, requested-stop
join clearing `failureCleanup`, and completion preservation across takeover):

- `(cd apps/backend && go test -trimpath -race ./internal/orchestrator -run 'MidTurn|NativeAsync|RegisterExecutionReplacementStopOwner|RegisterExecutionStopOwner|SessionShutdownStopOwnerRollback|ExecutionTeardown|FailedRoute|DynamicRelaunch|LaunchDynamicRouteAction|CleanupAgentExecution' -count=1)` — passed (`ok github.com/kandev/kandev/internal/orchestrator 7.404s`).
- `bash scripts/lint-go-changed apps/backend/internal/orchestrator/execution_failure_cleanup.go apps/backend/internal/orchestrator/event_handlers_agent.go apps/backend/internal/orchestrator/execution_teardown_ownership_test.go` — passed (`0 issues.`).
- `python3 scripts/list-docs.py validate` — passed (`Validated 522 decisions and 2443 specifications.`).
- `python3 scripts/lint-spec-files.py --all` — passed (`All specification files passed.`).

## Risks

- Taking over a requested stop would restart work the user stopped. Only marked
  failure cleanup qualifies, and a test covers the requested stop.
- The successor no longer gets the whole last request, only the bounded text in
  the package. This is what AC 001.1 requires. The instruction tells it to
  inspect the workspace and plan first.
- No real provider limit was exercised. The reporter confirmed the #6164 patch
  only against a stand-in API.
