---
created: 2026-12-03
status: implemented
requirements:
  - REQ-TASKS-COMPLETION-001
  - REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-001
system_design:
  - ../../specs/tasks/system-design/workflow-profile-session-lifecycle.md
legacy_specs: []
---

# Implementation Plan: Completing-step session continuity

## Overview

Fix [issue #5690](https://github.com/kdlbs/kandev/issues/5690). When a task
enters a completing final step, it must stay `COMPLETED` and keep its current
session. Today a workflow-default profile switch reopens the task and creates
an idle session. One backend work order covers the fix. The task system owns
the fix because it owns task state, workflow entry, and session recipients.

## Evidence and root cause

Trigger conditions:

- The destination is a completing step (final, **Complete task when entering
  this step** enabled).
- The step has no own profile, no explicit session target, and no on-enter
  actions.
- The workflow default profile differs from the current session's profile.

Code path on `main` at `73f673288c5c`, in
`apps/backend/internal/orchestrator/event_handlers_workflow.go`:

1. `applyEngineTransitionWithMode` calls `markTaskCompletedForTerminalStep`,
   which writes `COMPLETED`. It skips the `REVIEW` write for terminal targets.
   Then it calls `launchProcessOnEnter` unconditionally.
2. `processOnEnterWithCompletion` → `maybySwitchSessionForProfile` →
   `prepareWorkflowStepSession`. `resolveStepAgentProfile` falls back to the
   workflow default profile, so `shouldKeepCurrentWorkflowStepSession` is false.
3. `switchSessionForStepWithPoliciesAndCandidateAndRoute` calls
   `UpdateTaskState(SCHEDULING)` with no state check. This overwrites
   `COMPLETED`. The source session is retired under its end policy, and a
   workflow-default session is created and promoted to primary.
4. The runtime reconciler (`event_handlers_streaming.go`, CAS from
   `IN_PROGRESS`/`SCHEDULING`) then turns `SCHEDULING` into `REVIEW`.

`handleTaskMoved` (manual or queued moves) reaches the same switch.
`processParentChildrenCompletedForTerminalStepMove` completes the task first,
then on-enter processing runs.

Other runtime state writers already keep `COMPLETED`.
`reconcileTaskStateForRuntimeLocked` refuses `IN_PROGRESS`/`FAILED` over
`COMPLETED`, and the reconciler CAS excludes terminal states. The profile
switch's unconditional `SCHEDULING` write is the only writer that skips this
check. The issue's log sequence matches this path exactly:
`COMPLETED → SCHEDULING`, then a new session, then `SCHEDULING → REVIEW`.

Minimal reproduction: a focused service test. A workflow has default profile
P0, a source step with profile P1, and a completing final step with no
profile and no actions. The task has a P1 session in `WAITING_FOR_INPUT`. Run
the terminal-step completion followed by `processOnEnter` for the final step.
Expect `COMPLETED` and the same session. Today the result is `SCHEDULING` and a
new P0 session.

## Requirement conformance

- [AC-TASKS-COMPLETION-001.2 and 001.12](../../specs/tasks/requirements/task-completion.md)
  are violated: the task does not stay completed after completing entry on
  automated and manual paths. No requirement change is needed for these.
- [AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.18 and 001.19](../../specs/tasks/requirements/workflow-profile-session-lifecycle.md)
  are added by this package. 001.18 says the workflow default does not route
  a completing step that has no agent work. 001.19 says a profile switch never
  changes the state of a terminal task. The [system design control flow](../../specs/tasks/system-design/workflow-profile-session-lifecycle.md#control-flow)
  records both rules (steps 2 and 8). The
  [task-completion design](../../specs/tasks/system-design/task-completion.md)
  is unchanged; it is at its size limit and the switch is owned by the
  profile-session design.

## Scope

### In scope

- One predicate, `completingEntryKeepsCurrentSession(ctx, task, step)`. It is
  true when all of these hold:
  - `step.SessionTarget == nil`
  - `step.AgentProfileID == ""`
  - the task has no fixed-step replacement for the step (`stepProfileInputs`)
  - `len(step.Events.OnEnter) == 0`
  - `workflowStepIsTerminal(ctx, step.ID)`
- Profile resolution uses this predicate in session preparation
  (`prepareWorkflowStepSession`), destination preflight
  (`resolveWorkflowMovePreflightProfile`), and the primary-session candidate
  reader (`effectiveWorkflowProfileForTask`). When it is true, all three
  resolve an empty profile, so the existing keep-current branch handles the
  entry and primary ranking imposes no default-profile constraint.
- The switch writes `SCHEDULING` only when the loaded task state is not
  terminal (`models.IsTerminalTaskState`). The failure restore stays tied to
  `schedulingWritten`.

### Out of scope

- Steps with an explicit agent profile, a task replacement, an explicit
  target, or on-enter actions on a completing step. Their routing is unchanged.
  Only rule 001.19 now protects their task state.
- Whether an `auto_start_agent` turn on a completing step should reopen the
  task. Existing runtime guards already keep `COMPLETED` there.
- Non-completing final steps, Office tasks (their completion goes through the
  Office status pipeline), UI, translations, schema, APIs, and public docs.
- Repairing tasks that already ended in `REVIEW` with an extra session. Users
  complete those by hand, as before.

## Technical approach

In `event_handlers_workflow.go`:

1. Add `completingEntryKeepsCurrentSession` next to `resolveStepAgentProfile`.
2. In `prepareWorkflowStepSession`, after the `SessionTarget` branch, set
   `effectiveProfile = ""` when the predicate holds. The existing
   `shouldKeepCurrentWorkflowStepSession` path then keeps the session and
   records the entry route and source binding, as it does for no-profile steps.
   The exact-model check returns false for an empty profile. Confirm this in
   the regression test.
3. In `resolveWorkflowMovePreflightProfile`, return `""` under the same
   predicate. A broken or missing default profile then cannot block the move.
4. In `switchSessionForStepWithPoliciesAndCandidateAndRoute`, guard the
   `SCHEDULING` write with `!models.IsTerminalTaskState(priorTaskState)`.
5. Resolve the profile expected by primary-session ranking through the same
   predicate, so a completing step without agent work imposes no constraint
   and cannot rank a stale workflow-default session above the kept profile.

The completion write happens synchronously before `launchProcessOnEnter` and
before `handleTaskMoved` runs on-enter. So the switch reads the completed state.
No new lock or CAS is needed. Keep functions within lint limits. If
`prepareWorkflowStepSession` grows too large, put the predicate inside a small
helper that resolves the profile.

## Tests

New file `apps/backend/internal/orchestrator/workflow_completing_step_session_test.go`.
`event_handlers_workflow_profile_test.go` is over the 800-line limit. Reuse its
profile-switch fixtures (`newProfileSwitchFixture` or the nearest equivalent)
and real repository task and session rows.

| Test | Evidence | Criteria |
| --- | --- | --- |
| `TestProcessOnEnter_CompletingStepKeepsSessionAndCompletion` | Default P0 ≠ session P1, final step without profile/actions: task stays `COMPLETED`, the same session stays primary, no session is created, the source is not retired. RED before the fix. | COMPLETION-001.2, PROFILE-SESSIONS-001.18 |
| `TestPrepareWorkflowStepSession_CompletingStepRoutingBoundaries` | Table: an explicit step profile, an on-enter action, or a non-completing final step still switches to the resolved profile. | PROFILE-SESSIONS-001.18 (non-regression) |
| `TestSwitchSessionForStep_TerminalTaskStateUnchanged` | Table: a switch with the task `COMPLETED`, `FAILED`, or `CANCELLED` leaves the state unchanged. A nonterminal task still goes to `SCHEDULING`, its failure restore still works, and a completion committed during preflight is not overwritten. | PROFILE-SESSIONS-001.19, 001.16 |
| `TestEffectiveWorkflowProfileForTask_CompletingStepKeepsNoConstraint` | A completing step without agent work resolves no expected profile, and primary ranking keeps the expected recipient ahead of a stale workflow-default session. | PROFILE-SESSIONS-001.18 |
| `TestHandleTaskMoved_CompletingStepKeepsSessionAndCompletion` | The manual move handler completes the task and keeps the current session as primary without creating or retiring a session. | COMPLETION-001.12, PROFILE-SESSIONS-001.18 |
| `TestPrepareWorkflowStepSession_CompletingStepLookupFailureAbortsEntry` | A failed completing-step finality lookup aborts the entry instead of falling back to the workflow default profile. | PROFILE-SESSIONS-001.18 |
| `TestPreflightWorkflowStepCredentials_CompletingStepIgnoresDefaultProfile` | Preflight for the qualifying step does not check the default profile's credentials or executor admission. | PROFILE-SESSIONS-001.18 |

The manual move handler is exercised directly; the shared `processOnEnter`
test is not its only evidence.

No E2E test is planned: the defect is backend state and routing with no UI or
device-specific surface. Physical-device validation is unavailable in this
environment, so issue closure relies on the service regressions and CI; any
physical-device sign-off remains an external release gate.

## Work orders

- [x] [Task 01: Keep completion and session on completing entry](task-01-completing-entry-session.md) (done)

## Verification strategy

Run from the repository root:

```bash
(cd apps/backend && go test -trimpath ./internal/orchestrator -run '^TestProcessOnEnter_CompletingStepKeepsSessionAndCompletion$' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/orchestrator -run 'CompletingStep|TestEffectiveWorkflowProfileForTask|TestHandleTaskMoved|TestPrepareWorkflowStepSession|TestPreflightWorkflowStepCredentials|TestProcessOnEnter|TestSwitchSessionForStep|TestResolveStepAgentProfile|TerminalStep|WorkflowCompletion' -count=1)
bash scripts/lint-go-changed apps/backend/internal/orchestrator/event_handlers_workflow.go apps/backend/internal/orchestrator/primary_session_candidate.go apps/backend/internal/orchestrator/workflow_completing_step_session_test.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Verification results

The new regression failed before the fix: entering the completing step changed
the task state from `COMPLETED` to `REVIEW` after the profile switch wrote a
preparing state and allocated a workflow-default session. After the fix, all
regressions pass. A review follow-up found the primary-session reader still
resolved the workflow default; it now shares the same predicate, so a stale
default-profile session is no longer ranked ahead of the kept profile. The
fixup also made the `SCHEDULING` write state-conditional, so a completion that
commits during preflight is not overwritten, and made a completing-step
finality lookup failure abort the entry instead of falling back to the default
profile. Manual move coverage now exercises `handleTaskMoved` directly.

The focused race run for completing steps, profile session preparation,
preflight, switch, process-on-enter, manual move, terminal,
workflow-completion and primary-selection tests passes. The full
`internal/orchestrator` package passes. Changed-file Go lint reports no issues.
Specification and decision validation, specification lint, and `git diff
--check` pass.

## Risks

- **Narrow predicate scope.** Workflows that rely on the default profile to
  create a session in a final "Done" step lose that session. This is the
  reported defect. Authors who want a separate Done agent can set the step's
  own profile.
- **Skipped `SCHEDULING` for terminal tasks.** A switch on a completed task
  (one with an explicit profile) now shows no preparing state. The destination
  session still launches, and the runtime guards keep `COMPLETED`.
- **Preflight and preparation drift.** Both must use the same predicate, or a
  move could pass preflight but switch anyway. The tests cover both.

## Documentation impact

None for public docs. The help text already says the step "marks the task
complete … you can still continue the conversation", and this fix restores
that behavior.
