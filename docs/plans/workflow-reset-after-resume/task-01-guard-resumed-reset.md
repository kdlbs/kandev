---
id: "01-guard-resumed-reset"
title: "Commit a resumed session's workflow reset"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-HARNESS-SESSION-CONTINUITY-001
  - REQ-TASKS-WORKFLOW-STEP-AGENT-START-OWNERSHIP-002
acceptance_criteria:
  - AC-AGENTS-HARNESS-SESSION-CONTINUITY-001.3
  - AC-TASKS-WORKFLOW-STEP-AGENT-START-OWNERSHIP-002.3
  - AC-TASKS-WORKFLOW-STEP-AGENT-START-OWNERSHIP-002.4
  - AC-TASKS-WORKFLOW-STEP-AGENT-START-OWNERSHIP-002.9
system_design:
  - ../../specs/agents/system-design/harness-session-continuity.md
  - ../../specs/tasks/system-design/workflow-step-agent-start-ownership.md
---

# Commit a resumed session's workflow reset

## Summary

Keep the generation predecessor and executor token separate when a workflow
resets a resumed session. Prove that the new conversation receives the step
prompt and later queued input.

## In scope

1. First add `TestWorkflowContextResetAfterResume` using
   `newNativeRebindResetService`. Start with A, have the manager report B,
   call `handleSessionStatusEvent` with status `resumed` and B, then switch to
   C on reset. Assert the fixture has generation A and token B before reset.
   Run the first verification command and record the refusal before editing production.
2. Follow the [technical approach](plan.md#technical-approach). Capture both
   expectations under the guard, carry them across the provider call and
   check them separately inside the locked transaction. Retain the existing
   reset error and queue ownership paths.
3. Extend the shared repository test and existing workflow tests. Use
   `nativeSwitchingResetManager.onReset` to simulate changes while the guard
   is released. Exercise normal dispatch and queue drain without manually
   clearing the marker or waiting for the retry timer.

## Out of scope

No migration, global token repair, generic queue retry change, UI work,
provider-specific behavior, or automatic release of an unresolved reset.

## Acceptance

1. With A committed and B live and stored on the owner, C commits on the same
   generation with a cleared cursor and one A-to-C history row. A fresh read
   yields C for resume. The step and a later queued message each run once.
2. Foreign or stale evidence cannot overwrite durable state. Unrelated prior
   tokens fail before the provider call. Rotation during reset, an incomplete
   restore or a changed live result fails closed. Repeating a commit is idempotent.
3. A configuration failure after a live switch reconciles identity when safe,
   reports failure and skips automatic dispatch. A refused commit after a
   switch leaves admission blocked. Existing missing-ID and legacy controls pass.

## Verification

Run from the repository root. Set `KANDEV_TEST_POSTGRES_DSN` for the PostgreSQL
variant and record a skip when unavailable.

```bash
(cd apps/backend && go test -trimpath -count=1 ./internal/orchestrator -run '^TestWorkflowContextResetAfterResume$' -v)
(cd apps/backend && go test -trimpath -race -count=1 ./internal/task/repository/sqlite -run 'RebindHarnessGenerationNativeSession' -v)
(cd apps/backend && go test -trimpath -race -count=1 ./internal/orchestrator -run 'WorkflowContextReset|ResetAgentContext|ProcessOnEnter_(ResetFailure|ResumedReset|SuccessfulReset)|ExecuteQueuedMessage_.*Reset')
(cd apps/backend && go run -trimpath ./cmd/sqlguard ./internal)
(cd apps/backend && go test -trimpath -race -count=1 ./internal/persistence/storeconformance)
bash scripts/lint-go-changed apps/backend/internal/orchestrator/event_handlers_workflow{,_reset_rebind,_reset_rebind_test,_reset_failure_test}.go apps/backend/internal/task/models/session_continuity.go apps/backend/internal/task/repository/sqlite/harness_native_rebind{,_test}.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow_reset_rebind.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow_reset_rebind_test.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow_reset_failure_test.go`
- `apps/backend/internal/task/models/session_continuity.go`
- `apps/backend/internal/task/repository/sqlite/harness_native_rebind.go`
- `apps/backend/internal/task/repository/sqlite/harness_native_rebind_test.go`

## Dependencies

None.

## Risks

Reading the expected token after provider replacement could authorize a
competing writer. A missing prior live ID cannot prove token drift. Preserve
the committed-ID retry when an earlier failed reset left the token at A.

## Parallelism

Sequential.

## Inputs

- [In-place context reset](../../specs/agents/system-design/harness-session-continuity.md#in-place-context-reset)
- [Reset failure containment](../../specs/tasks/system-design/workflow-step-agent-start-ownership.md#reset-failure-containment)
- [Earlier transaction and fixtures](../context-reset-native-rebind/plan.md)
- [Queue drain pattern](../../../apps/backend/internal/orchestrator/event_handlers_queue_test.go)

## Results

The regression reproduced at `820d50abf357`: `TestWorkflowContextResetAfterResume` failed with
`context reset native rebind was refused` before the production change. It passes with the
captured pre-reset token and independent generation identity.

| Scenario | Criterion | Evidence |
| --- | --- | --- |
| Resume, workflow entry and queue | 001.3, 002.3 | `TestWorkflowContextResetAfterResume`, `TestProcessOnEnter_ResumedResetDispatchesAutoStartPromptAndQueue`, and the failure-suite prompt test pass. The step prompt and queued follow-up each reach the reset conversation once. |
| Recovery and duplicate commit | 001.3 | `testRebindHarnessGenerationNativeSession` covers the verified resumed token, a verified return to the committed ID without A-to-A history, cursor clearing, and a repeated commit with one history row. A forced history failure rolls back the token, cursor, generation and history on SQLite. |
| Transient commit failure | 001.3, 002.4 | `TestWorkflowContextResetRetriesPendingReplacementAfterTransientFailure` finishes the verified commit on the next explicit reset without a second provider call. `TestWorkflowContextResetDiscardsPendingReplacementWhenLiveMoves` keeps admission blocked and makes no provider call. |
| Replacement or concurrent writer | 001.3, 002.4 | Repository cases refuse an unverified token, a different task or incarnation, a rotated execution, a newer generation, and an incomplete restore. Reset cases advance the generation or rotate the execution during the provider call. A verified B-to-A return stays token-only; a competing token or pending restore refuses and keeps admission blocked. Legacy resets accept only a generation already aligned with the live execution under the same locked guards. |
| Partial failure and refusal | 002.4, 002.9 | `TestWorkflowContextResetAfterResumeReconcilesPartialProviderFailure`, `TestWorkflowContextResetRefusedRebindFailsReset`, and `TestProcessOnEnter_ResetFailurePersistsNotice` pass. |
| Entry points | 002.3 | Move overrides and configured resets share `processOnEnter`; no client contract or worker scheduling changed. |
| E2E readiness | 002.3 | The coordinator queue spec waits for both PR aggregate states in task summaries. The mobile navigation spec closes the drawer through its close control and waits for hidden. Both focused specs pass with `--repeat-each=3`. |

Commands:

- `go test -trimpath -count=1 ./internal/orchestrator -run 'WorkflowContextReset|ResetAgentContext|ProcessOnEnter_(ResetFailure|ResumedReset|SuccessfulReset)|ExecuteQueuedMessage_.*Reset'`: passed.
- `go test -trimpath -race -count=1 ./internal/task/repository/sqlite -run 'RebindHarnessGenerationNativeSession'`: passed; PostgreSQL skipped without `KANDEV_TEST_POSTGRES_DSN`.
- `go test -trimpath -race -count=1 ./internal/orchestrator -run 'WorkflowContextReset|ResetAgentContext|ProcessOnEnter_(ResetFailure|ResumedReset|SuccessfulReset)|ExecuteQueuedMessage_.*Reset'`: passed.
- `go test -trimpath -count=1 ./internal/orchestrator`: passed.
- `go test -trimpath -count=1 -timeout 30m ./internal/task/repository/sqlite`: passed; the default 10m package timeout expires under concurrent load.
- `go run -trimpath ./cmd/sqlguard ./internal`: exit 0.
- `go test -trimpath -race -count=1 ./internal/persistence/storeconformance`: passed.
- `bash scripts/lint-go-changed <changed Go files>`: 0 issues.
- Documentation validation, spec lint, and `git diff --check`: passed.

Deviation: the expected token is persisted only in the rebind request; the existing schema and
`HarnessNativeRebind` write path already carry it, so no migration was required.
