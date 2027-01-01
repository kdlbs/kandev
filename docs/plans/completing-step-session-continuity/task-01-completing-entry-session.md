---
id: "01-completing-entry-session"
title: "Keep completion and session on completing entry"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-COMPLETION-001
  - REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-001
acceptance_criteria:
  - AC-TASKS-COMPLETION-001.2
  - AC-TASKS-COMPLETION-001.12
  - AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.16
  - AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.20
  - AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.21
system_design:
  - ../../specs/tasks/system-design/workflow-profile-session-lifecycle.md
---

# Task 01: Keep completion and session on completing entry

## Summary

A completing final step that has no agent work keeps the current session. The
workflow default profile does not route it. A profile switch never overwrites
a terminal task state. Root cause and file anchors are in [plan.md](plan.md).

## In scope

- Write the regression tests named in the plan in a new
  `workflow_completing_step_session_test.go`. Run
  `TestProcessOnEnter_CompletingStepKeepsSessionAndCompletion` before the fix.
  It must fail because the task state is `SCHEDULING` (or reopens as `REVIEW`)
  or because a new session was created.
- Add `completingEntryKeepsCurrentSession`. Apply it in
  `prepareWorkflowStepSession`, `resolveWorkflowMovePreflightProfile`, and the
  primary-session candidate profile reader.
- Write `SCHEDULING` in
  `switchSessionForStepWithPoliciesAndCandidateAndRoute` only through a
  state-conditional write for a nonterminal task.
- Record results and set this work order to `done` and `plan.md` to
  `implemented`.

## Out of scope

Routing for steps with an explicit profile, a task replacement, an explicit
target, or on-enter actions. Office completion, UI, schema, public docs, and
repair of existing tasks.

## Acceptance

1. Entering a qualifying completing step leaves the task `COMPLETED`. The
   current session stays primary and is not retired, and no session is created.
   This holds on the engine-transition path and on the manual-move path.
2. Steps with an explicit profile, steps with on-enter actions, and
   non-completing final steps still switch as before. Preflight does not
   evaluate the default profile for qualifying steps.
3. A profile switch on a `COMPLETED`, `FAILED`, or `CANCELLED` task keeps its
   state. Nonterminal switches still show `SCHEDULING` and restore it on failure.

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/orchestrator -run '^TestProcessOnEnter_CompletingStepKeepsSessionAndCompletion$' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/orchestrator -run 'CompletingStep|TestEffectiveWorkflowProfileForTask|TestHandleTaskMoved|TestPrepareWorkflowStepSession|TestPreflightWorkflowStepCredentials|TestProcessOnEnter|TestSwitchSessionForStep|TestResolveStepAgentProfile|TerminalStep|WorkflowCompletion' -count=1)
bash scripts/lint-go-changed apps/backend/internal/orchestrator/event_handlers_workflow.go apps/backend/internal/orchestrator/primary_session_candidate.go apps/backend/internal/orchestrator/workflow_completing_step_session_test.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

Run the first command before the fix and record the failing assertion. Run all
the commands after the fix. A compile error or a missing fixture is not
evidence that the test fails for the expected reason.

## Files likely touched

- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/orchestrator/primary_session_candidate.go`
- `apps/backend/internal/orchestrator/workflow_completing_step_session_test.go` (new)
- This plan and work order (status and results)

## Dependencies

None.

## Results

Implemented `completingEntryKeepsCurrentSession` and applied it to session
preparation, move preflight, and the primary-session candidate profile reader.
Entering a completing step without agent work now resolves no profile, keeps
the current session, and never retires it. The `SCHEDULING` write is
state-conditional for a nonterminal task, and a failed nonterminal switch still
restores the prior state. A finality lookup failure aborts the entry instead of
falling back to the workflow default. Primary ranking no longer treats a stale
workflow-default session as compatible ahead of the kept profile, and the
manual move handler has direct regression coverage.

Verification passed:

- `TestProcessOnEnter_CompletingStepKeepsSessionAndCompletion` failed before
  the fix because the task reopened as `REVIEW`; it passes after the fix.
- `TestEffectiveWorkflowProfileForTask_CompletingStepKeepsNoConstraint` failed
  before the review follow-up because the completing step still resolved the
  workflow default; it passes after the shared resolver was applied.
- The new manual move and lookup-failure regressions pass, along with routing
  boundaries, terminal task states, failure restoration, and preflight.
- The focused race run and the full `internal/orchestrator` package pass.
- Changed-file Go lint, specification validation and lint, and
  `git diff --check` pass.
