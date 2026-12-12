---
id: "01-select-parent-session"
title: "Select the active parent primary for child completion"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-SUBTASK-COMPLETION-TRIGGER-004
acceptance_criteria:
  - AC-TASKS-SUBTASK-COMPLETION-TRIGGER-004.1
  - AC-TASKS-SUBTASK-COMPLETION-TRIGGER-004.2
  - AC-TASKS-SUBTASK-COMPLETION-TRIGGER-004.3
  - AC-TASKS-SUBTASK-COMPLETION-TRIGGER-004.4
system_design:
  - ../../specs/tasks/system-design/subtask-completion-parent-commit.md
---

# Task 01. Select the active parent primary

## Summary

Keep the parent coordinator in control when a newer helper is waiting.
Select the source once for the trigger and preserve the destination step's
existing session policy.

## In scope

1. Reproduce [the two-session case](plan.md#reproduction-and-root-cause)
   in `TestProcessOnChildrenCompleted_PrefersActivePrimary` in
   `event_handlers_children_completed_primary_test.go`. Use
   `setupTestRepo`, `seedSession`, `SetSessionPrimary`, `seedExecutorRunning`,
   `createEngineService` and distinct execution IDs. Confirm the precondition
   with `ListTaskSessions`. Configure `OnEnterResetAgentContext` followed by
   `OnEnterAutoStartAgent`. Wait for `waitForChildrenCompletedOnEnter`.
   Inspect `fakeStepHistoryRecorder.Calls()`, `restartProcessCalls` and
   `capturedPromptCalls` under the appropriate locks. Read primary flags back
   from storage. Repeat delivery of the same child set. Run the red check below
   before editing production code and confirm B is selected.
2. In `parentCompletionContext`, replace the single newest-row lookup with
   `ListActiveTaskSessionsByTaskID`. Skip nil entries and use
   `preferPrimarySession` in repository order. Log and return false for
   errors or no selection, before any operation mark. Preserve the existing
   checks on the parent and the downstream call chain.
3. Exercise fallback with an idle or terminal primary and two active
   alternatives of distinct ages. For no eligible sessions, use an inactive
   primary alone. For a read failure, wrap the test repository to fail only
   the active list read. Check the operation is unmarked and the same wave
   succeeds after restoring the read. Add the fallback cases to
   `TestProcessOnChildrenCompleted_ActiveSessionFallback` in the same primary
   test file. Extend the existing busy test by setting the running session
   primary and adding a newer waiting session.
4. In the successful parent branch of the existing Chromium case, use
   `seedTaskSession` with distinct `startedAt` values and `setPrimarySession`
   for A. Verify the setup before the last child completes. After the card
   moves, poll `listWorkflowHistory(A)` for the expected source, destination
   and `on_children_completed` trigger. Check B lacks that move and
   `listTaskSessions` still reports only A primary. Follow the polling pattern
   in `workflow-pr-merged.spec.ts`.
5. In the coordination how-to under **Wait for child tasks**, explain active
   primary precedence, fallback and configured destination changes.

## Out of scope

No shared SQL, schema, API, promotion policy, manual move, other event,
plan attribution, logging infrastructure or UI changes. No retroactive
reassignment of history or work.

## Acceptance

- On immediate entry, history identifies A once. Only A's execution is reset
  and prompted on reuse. A stays primary. A busy coordinator gets one queued
  wake. A deferred WIP admission keeps its existing queue recipient rules.
- Configured switches continue to work. Without an active primary, the
  newest active session wins even with an inactive primary present.
- No eligible row or an unreadable list causes no parent action, session
  creation or operation mark. A later eligible delivery can still run.

## Verification

Run from the repository root. First confirm the regression fails on the
wrong recipient before the fix.

```bash
(cd apps/backend && go test -trimpath ./internal/orchestrator -run '^TestProcessOnChildrenCompleted_PrefersActivePrimary$' -count=1)
```

After the correction, run the focused suite, lint, browser and documentation
checks from the same root.

```bash
set -e
(cd apps/backend && go test -trimpath ./internal/orchestrator -run 'ChildrenCompleted|TestProcessOnEnter_SameProfileNewPromptRecipient|TestWorkflowSessionTargetUsesTaskEffectiveSourceProfile|TestProcessOnEnter_SuccessfulResetDispatchesAutoStartPrompt' -count=1)
bash scripts/lint-go-changed apps/backend/internal/orchestrator/event_handlers_children_completed.go apps/backend/internal/orchestrator/event_handlers_children_completed_test.go apps/backend/internal/orchestrator/event_handlers_children_completed_busy_test.go apps/backend/internal/orchestrator/event_handlers_children_completed_primary_test.go
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run --project chromium tests/workflow/workflow-children-completed.spec.ts)
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.test.py
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/orchestrator/event_handlers_children_completed.go`
- `apps/backend/internal/orchestrator/event_handlers_children_completed_primary_test.go`
- `apps/backend/internal/orchestrator/event_handlers_children_completed_busy_test.go`
- `apps/web/e2e/tests/workflow/workflow-children-completed.spec.ts`
- `docs/public/coordination.md`

## Dependencies

None.

## Risks

A card move alone can pass while the wrong conversation receives the prompt.
Wait for entry completion and positive history evidence before checking the
helper. Use timestamps separated by at least a second to avoid storage ties.

## Parallelism

`sequential`

## Inputs

- [Parent conversation selection](../../specs/tasks/requirements/subtask-completion-trigger.md)
  and [parent session selection](../../specs/tasks/system-design/subtask-completion-parent-commit.md#parent-session-selection).
- `apps/backend/internal/orchestrator/event_handlers_github_pr_workflow.go`
  for the preference helper only. PR events have different eligibility.
- `apps/backend/internal/orchestrator/event_handlers_workflow_reset_failure_test.go`
  for successful reset and auto-start, and `step_history_test.go` for the recorder.

## Results

The regression reproduced the misroute against the unchanged backend:
`TestProcessOnChildrenCompleted_PrefersActivePrimary` observed `session-b`,
and the extended busy case prompted the running parent mid-turn instead of
queueing. After `parentCompletionContext` folded the active list through
`preferPrimarySession`, both checks passed.

| Lifecycle evidence | Criteria | Check and result |
| --- | --- | --- |
| Two live sessions, ownership and duplicate delivery | 004.1, 004.2 | Passed: `TestProcessOnChildrenCompleted_PrefersActivePrimary` records history for `session-a`, resets `exec-a`, prompts `exec-a` with `VERIFY`, keeps `session-a` primary, and ignores redelivery. |
| Busy session and subsequent queue drain | 004.1 | Passed: extended `TestProcessOnChildrenCompleted_QueuesAutoStartWhileParentIsRunning` keeps the running primary as the wake recipient with a newer waiting helper present and queues exactly one wake. |
| Inactive owner, empty set, read recovery | 004.3, 004.4 | Passed: `TestProcessOnChildrenCompleted_ActiveSessionFallback` selects the newest active session without an active primary, skips an inactive primary without consuming the cycle and succeeds on retry, and retries the same wave after an active-list read failure. `TestProcessOnChildrenCompleted_DoesNotCreateSessionForParent` remains green. |
| Child state event and last child's turn | 004.1, 004.2 | Passed: Chromium `workflow-children-completed.spec.ts` observed the parent move, `session-a`'s `on_children_completed` history, no move for the helper, and `session-a` as the only primary. `TestOnChildrenCompleted_LastChildCompletesInItsOwnTurn` remains green. |

Configured-switch controls `TestProcessOnEnter_SameProfileNewPromptRecipient`
and `TestWorkflowSessionTargetUsesTaskEffectiveSourceProfile` passed.
`TestProcessOnEnter_SuccessfulResetDispatchesAutoStartPrompt` passed.

### Commands

- `(cd apps/backend && go test -trimpath ./internal/orchestrator -run 'ChildrenCompleted|TestProcessOnEnter_SameProfileNewPromptRecipient|TestWorkflowSessionTargetUsesTaskEffectiveSourceProfile|TestProcessOnEnter_SuccessfulResetDispatchesAutoStartPrompt' -count=1)` passed.
- `(cd apps/backend && go test -trimpath ./internal/orchestrator -count=1)` passed.
- `(cd apps/backend && GOMAXPROCS=2 go test -trimpath -race -count=1 ./internal/orchestrator -run 'ChildrenCompleted|TestProcessOnEnter_SameProfileNewPromptRecipient|TestWorkflowSessionTargetUsesTaskEffectiveSourceProfile|TestProcessOnEnter_SuccessfulResetDispatchesAutoStartPrompt')` passed.
- `(cd apps/backend && go build -trimpath ./...)` passed.
- `bash scripts/lint-go-changed apps/backend/internal/orchestrator/event_handlers_children_completed.go apps/backend/internal/orchestrator/event_handlers_children_completed_test.go apps/backend/internal/orchestrator/event_handlers_children_completed_busy_test.go apps/backend/internal/orchestrator/event_handlers_children_completed_primary_test.go` passed with zero issues.
- `(cd apps/web && pnpm e2e:run --host --project chromium tests/workflow/workflow-children-completed.spec.ts)` passed with one Chromium test.
- `node --test scripts/validate-public-docs.test.mjs` passed 63 tests.
- `node scripts/validate-public-docs.mjs` validated 59 pages.
- `python3 scripts/list-docs.py validate` validated 496 decisions and 2271 specifications.
- `python3 scripts/lint-spec-files.test.py` passed 36 tests.
- `python3 scripts/lint-spec-files.py --all` passed.
- `git diff --check` passed.

Review fixup:

- `go test -trimpath -race ./internal/agentctl/server/process -run '^TestPublishPostedMessageRejectedPostInABatchKeepsTheNextPairing$' -count=100` passed after synchronizing harness event observation. The wait prevents a sent message chunk from being overtaken by the posted event.
- `transient-retry.spec.ts` now asserts the first recovery row because cancelling a retry can leave a cancellation notice beside the retained turn failure. The full Chromium spec passed 6 tests.
- The public guide now states that starting a session does not retry a skipped child completion and documents the manual step-move recovery. Public documentation tests and validator, specification validation and lint, and `git diff --check` passed again.

New regression cases live in
`event_handlers_children_completed_primary_test.go`; the existing test files
stayed within their file-size limits. Pause, restart and stale admission after
selection retain existing behavior. This change adds no durable work, replay
mechanism or ownership lease. Both event paths share the selector before
operation locking.
