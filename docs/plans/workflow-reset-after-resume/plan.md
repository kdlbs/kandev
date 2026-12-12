---
created: 2026-12-12
status: implemented
requirements:
  - REQ-AGENTS-HARNESS-SESSION-CONTINUITY-001
  - REQ-TASKS-WORKFLOW-STEP-AGENT-START-OWNERSHIP-002
system_design:
  - ../../specs/agents/system-design/harness-session-continuity.md
  - ../../specs/tasks/system-design/workflow-step-agent-start-ownership.md
legacy_specs: []
---

# Workflow context reset after resume

## Overview

[Issue #5846](https://github.com/kdlbs/kandev/issues/5846) affects a workflow
returning to a previously resumed session. One work order repairs the identity
check at reset and verifies that the step and subsequent queued work can run.
[Harness continuity](../../specs/agents/requirements/harness-session-continuity.md)
owns native identity. [Workflow entry](../../specs/tasks/requirements/workflow-step-agent-start-ownership.md)
owns prompt dispatch and failure reporting.

## Evidence and root cause

A temporary Go overlay at `820d50abf357` exercised the orchestrator and SQLite
with the existing switching provider double. Use three distinct identifiers.

1. Seed generation 1 and the executor token with A. Report live B and deliver
   a resumed status for B on the owning execution. `handleSessionStatusEvent`
   in `event_handlers_streaming.go` writes B through the guarded token store.
   The generation stays A. The session-created path in `event_handlers.go`
   also skips an existing generation on ordinary resume.
2. Reset to C. The live ID stays C, so the live check passes.
   `previousResetNativeSessionID` chooses A. The generation matches, but
   `nativeRebindMovesTokenTx` requires the token to equal A or C. The actual
   SQL matched zero rows for B. Comparing against B or C matched one row and
   still rejected a foreign execution.
3. `TestIssue5846Trace/resumed` returned `context reset native rebind was refused`.
   `validatePromptTaskStart` returned `session reset in progress`. With A still
   live and stored, both succeeded. The test used Linux and simulated ACP.
   The report lacks the pre-reset token needed to classify each field incident.

After C goes live, `resetAgentContextWithError` retains the orchestrator reset
marker on persistence failure. `processOnEnter` reports the failure and returns
before automatic dispatch. The queue checks that marker in
`event_handlers_agent.go` and puts later messages back at the head. This
requires no stuck provider call. The entry prompt may never have had a queue row.

## Scope

### In scope

- Recognize an owned, resumed identity at the next workflow reset, including
  existing sessions whose live ID and saved token agree.
- Apply the same ownership checks when the provider switches conversations
  and then fails to restore configuration. Preserve the visible error.
- Keep one transaction for generation, token, message cursor and rebind history.
- Retain the verified replacement when the provider succeeded but that
  transaction failed transiently, and retry only that commit on the next
  explicit reset.

### Out of scope

- Rewriting all resume event writers, changing provider protocols, adding a
  schema migration, rotating generations or changing UI and queue policies.
- Guessing ownership for an already blocked session where A, B and live C
  disagree. No replay without a snapshot verified by the failed reset,
  unconditional marker release or bulk repair.

## Technical approach

Paths below are relative to `apps/backend/internal/`.

1. In `orchestrator/event_handlers_workflow.go` capture identity after quiescence
   and before yielding the guard for `ResetAgentContext`. In
   `orchestrator/event_handlers_workflow_reset_rebind.go` resolve generation
   number, incarnation, committed A and expected token from the owning row.
   Accept A or a nonempty token equal to the pre-reset live B. Reject an
   unrelated token, missing owner or read error before provider mutation.
   Keep the existing no-generation and lazy paths. Never hold SQL locks across ACP.
2. Pass the snapshot into success and `reconcileFailedContextReset`. Recheck
   live C. A changed or disappearing generation cannot select the legacy path.
   If a generation first appears during a legacy reset, revalidate ownership
   before any write. Preserve the unchanged-ID and no-native-ID paths.
3. In `task/models/session_continuity.go` give `HarnessNativeRebind` an optional
   `ExpectedResumeToken`, defaulting to `PreviousNativeSessionID` for existing
   callers. In `task/repository/sqlite/harness_native_rebind.go` use this value
   only for the executor comparison. Match B or C in the resumed case, never
   any token discovered after reset. Check current task/session incarnation,
   execution, latest generation, A or C, and absence of an incomplete restore
   under the existing locks. Keep the history transition A to C, clear the
   cursor and mirror metadata after commit. Repeating C adds no history, and a
   reset that returns to the committed ID is token-only with no history row.
4. Preserve reset-time event suppression and the admission guard. On success
   release the marker through normal cleanup. On partial failure reconcile C
   but skip the step. On a refused commit after a live change, preserve the
   block and `workflow_context_reset_failed`. Distinguish preflight mismatch,
   changed live ID and transaction refusal in error context without raw tokens.
5. When the provider succeeded but the commit failed transiently, retain the
   verified snapshot and replacement C in process. The next explicit reset
   retries that commit before any provider call, and skips the provider reset
   when it succeeds. A changed execution, generation, live ID or competing
   token discards the evidence and returns to the normal guarded preflight.

The two prior values protect different records. Replacing A with B everywhere
would fail the generation check. Keeping the correction at reset covers
pre-existing drift without giving ordinary stream events generation authority.

| Provider and transport | Identity | Behavior and evidence |
| --- | --- | --- |
| Claude Code or another ACP provider reporting a changed ID | Generation A, saved and live B, reset C | Guarded commit and workflow dispatch in the simulated ACP regression |
| ACP with stable or unavailable prior ID | Token A, reset C | Existing committed-generation and missing-ID controls |
| Legacy ACP or passthrough without a generation | No generation proof | Preserve existing guarded fallback, covered by lazy and reset tests where applicable |

## Tests

- AC-AGENTS-HARNESS-SESSION-CONTINUITY-001.3 — add
  `TestWorkflowContextResetAfterResume` in
  `orchestrator/event_handlers_workflow_reset_rebind_test.go`. Extend
  `TestRebindHarnessGenerationNativeSession` and its PostgreSQL counterpart
  in `task/repository/sqlite/harness_native_rebind_test.go` for independent
  comparisons, races and replay. A SQLite-only forced history failure covers
  rollback of the token, cursor, generation and history.
- Add pending-replacement retry coverage in
  `orchestrator/event_handlers_workflow_reset_rebind_test.go`: a transient
  commit failure finishes on the next explicit reset without a second provider
  call, while a moved live identity discards the evidence and keeps admission
  blocked.
- AC-TASKS-WORKFLOW-STEP-AGENT-START-OWNERSHIP-002.4 and 002.9 — extend
  `TestWorkflowContextResetRebindsAfterPartialProviderFailure` and retain
  `TestWorkflowContextResetRefusedRebindFailsReset` plus
  `TestProcessOnEnter_ResetFailurePersistsNotice` in
  `orchestrator/event_handlers_workflow_reset_failure_test.go`.

## E2E tests

For AC-TASKS-WORKFLOW-STEP-AGENT-START-OWNERSHIP-002.3, extend
`TestProcessOnEnter_SuccessfulResetDispatchesAutoStartPrompt` in the failure
suite with the resumed fixture. Exercise workflow entry through provider prompt
capture and a subsequent queue drain. Assert each prompt reaches C once.
The backend fixture controls all three identities and the provider callback
order. Browser move controls cannot force the provider to rotate IDs on resume.

CI exposed two independent E2E readiness races. The coordinator queue test now
waits for both seeded PR aggregate states to reach the task summaries before it
navigates. The mobile navigation test closes the drawer through its close
control and waits for it to hide instead of relying on Escape and an animation
window.

## Work orders

- [x] [Task 01 – Commit a resumed session's workflow reset](task-01-guard-resumed-reset.md)

## Verification results

The pre-change regression failed with `context reset native rebind was refused`.
The resumed identity now commits as expected:

- `go test -trimpath -count=1 ./internal/orchestrator -run 'WorkflowContextReset|ResetAgentContext|ProcessOnEnter_(ResetFailure|ResumedReset|SuccessfulReset)|ExecuteQueuedMessage_.*Reset'`:
  passed.
- `go test -trimpath -race -count=1 ./internal/task/repository/sqlite -run 'RebindHarnessGenerationNativeSession'`:
  passed. The PostgreSQL variant skips without `KANDEV_TEST_POSTGRES_DSN`.
- `go test -trimpath -race -count=1 ./internal/orchestrator -run 'WorkflowContextReset|ResetAgentContext|ProcessOnEnter_(ResetFailure|ResumedReset|SuccessfulReset)|ExecuteQueuedMessage_.*Reset'`:
  passed.
- `go test -trimpath -count=1 ./internal/orchestrator`: passed.
- `go test -trimpath -count=1 -timeout 30m ./internal/task/repository/sqlite`: passed. The
  default 10m package timeout expires under concurrent load.
- `go run -trimpath ./cmd/sqlguard ./internal`: exit 0.
- `go test -trimpath -race -count=1 ./internal/persistence/storeconformance`: passed.
- `bash scripts/lint-go-changed <changed Go files>`: 0 issues.
- `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`, and `git diff --check`: passed.

The Windows/Claude Code field sequence and PostgreSQL execution remain environment
evidence outside this local run.

## Risks

A later writer may rotate the execution or token during the provider call.
Only the transaction can settle ownership. A genuine post-switch refusal still
blocks prompts until reconciliation. The original Windows/Claude Code sequence
and PostgreSQL require separate environment evidence.
