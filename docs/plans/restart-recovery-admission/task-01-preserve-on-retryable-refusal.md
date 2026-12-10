---
id: "01-preserve-on-retryable-refusal"
title: "Preserve the session and queue peer follow-ups"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-DURABLE-RESTART-RECONCILIATION-001
acceptance_criteria:
  - AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.7
  - AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.8
system_design:
  - ../../specs/platform/system-design/durable-restart-reconciliation.md
---

# Preserve the session and queue peer follow-ups

## Summary

Preserve the session during a retryable startup recovery refusal. Use the
existing peer queue for input that the guard defers.

## Scope

Classify the wrapped retryable guard refusal before terminal launch bookkeeping.
Use the typed error in a package that both the executor and the orchestrator
can import. Preserve the existing public error details and cause.

Apply the queue fallback at the peer-message launch boundaries. Check the
prepared start, preparation error, and prompt-with-resume paths. Use the
authorized target snapshot before preparing the launch. Revalidate it before
the queue insert and retain any more specific queue or ownership error.

Update the peer-message behavior in `docs/public/agent-communication.md`.
Use the existing session and workflow controls.

## Exclusions

- Runtime ownership proof, guard release, and delivery settlement.
- New API fields, switches, recovery actions, and UI controls.

## Acceptance

1. A manual Resume that reaches the retryable guard returns the existing
   refusal. The original task state, waiting session, and queue remain
   available. An ordinary launch failure still follows terminal bookkeeping.
2. A peer message with a retryable refusal returns one queue receipt for the
   original authorized session. FIFO order, sender metadata, and the original
   turn survive. Auto-run and readiness govern later dispatch.
3. If the target incarnation changes or the queue rejects the insert, the
   call returns the existing error. Nonretryable refusals remain visible.

## Regression evidence

| Scenario | Criterion | Check |
| --- | --- | --- |
| Manual Resume during remote reconciliation | 001.7 | `TestRecoverSession_RetryableRecoveryGuardPreservesState` calls `RecoverSession` with a guarded launch and reads the saved state. |
| Peer follow-up during a refused start or preparation | 001.8 | `TestPeerMessage_RecoveryGuardRefusalKeepsMessageQueued` checks the response, order, metadata, and original turn. |
| Competing starts, stopped dispatch, and queue refusal | 001.8 | Reuse the peer launch ownership tests. Extend a case if the retryable path introduces a distinct queue or identity race. |
| Nonretryable refusal and recovery wire response | 001.7 | Reuse the nonretryable prompt test and the adapter and handler guard error tests. |

Use the existing fixtures and queue store at the affected boundary. The patch
acts during admission. Existing recovery tests cover the runtime owner,
retained records, and queue policy after reconnect.

## Verification

```bash
cd apps/backend
go test -trimpath -tags fts5 -p 2 ./internal/orchestrator ./internal/orchestrator/executor ./internal/orchestrator/handlers ./internal/mcp/handlers ./internal/backendapp -run '^(TestRecoverSession_RetryableRecoveryGuardPreservesState|TestPeerMessage_RecoveryGuardRefusalKeepsMessageQueued|TestPeerMessageInitialLaunch_.*|TestQueueUserPrompt_RetryableRecoveryGuardRetainsPersistedTurnAndMessage|TestPromptTask_NonRetryableRecoveryGuardRemainsVisible|TestTransitionLaunchFailurePersistsTypedErrorAndExactTaskRepository|TestSessionRecoveryGuardError.*|TestSessionRecoveryGuardConflictResponse.*|TestWrapSessionRecoveryGuardError.*|TestRemoteRecoveryAbsencePublicRecoveryActions)$' -count=1
```

Stage the changed Go files before running the lint helper. Run the
specification and public documentation checks from the repository root.

```bash
git diff --name-only -z --diff-filter=ACM HEAD -- ':(glob)apps/backend/**/*.go' | xargs -0 -r bash scripts/lint-go-changed
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
git diff --check
```

## Likely files

- `apps/backend/internal/agentruntime/` and
  `apps/backend/internal/orchestrator/session_recovery_guard_error.go`
- `apps/backend/internal/orchestrator/task_operations.go` and
  `apps/backend/internal/orchestrator/executor/executor_execute.go`
- `apps/backend/internal/mcp/handlers/handlers.go`
- `apps/backend/internal/orchestrator/manual_recovery_guard_test.go`
- `apps/backend/internal/mcp/handlers/message_task_recovery_guard_test.go`
- `docs/public/agent-communication.md`

## Dependencies

This work order can run independently. Use the existing state rollback and
queue admission paths.

## Risk

If preparation fails before it returns a session, use the authorized input
session to check identity. A queue insert and a provisional prompt must yield
one accepted follow-up.

## Delivery

Open the replacement PR against current `main` after the checks pass. Include
the superseded draft link and the work-order results. Confirm the new PR is
open before closing #5401. Verify both PR states on GitHub.

## Results

The retryable guard refusal is now classified before executor and orchestrator
terminal launch bookkeeping. Manual Resume restores the prior session state and
error message and retains open turns, transcript records, and queued work.
Predecessor turns settle after lifecycle runtime admission and before startup
can publish boot readiness, so a turn started by queued work stays open. Peer
messages queue to the authorized target for prepared starts, workflow
preparation failures, and prompt-with-resume refusals. The attempted session
incarnation is pinned through every fallback, and a replaced incarnation is
rejected. Refused prompts close only the exact unused turn they started.
Fallback errors stay unowned so review rollback cannot delete newer queue work.
Nonretryable refusals and queue or ownership errors remain visible. Workspace
recovery admission keeps its explicit settlement.

Static-review regressions cover predecessor-turn settlement before boot
readiness, same-ID incarnation replacement on the preparation and prompt
fallbacks, unowned fallback rollback protection, and provisional-turn cleanup
for an idle target.

Checks passed:

- The focused service, handler, executor, and repository command in
  [Verification](#verification).
- `go test -trimpath -tags fts5 ./internal/orchestrator ./internal/orchestrator/executor ./internal/orchestrator/handlers ./internal/mcp/handlers ./internal/backendapp -count=1`.
- `go build -trimpath -tags fts5 ./...` from `apps/backend`.
- `golangci-lint` on the changed packages with the repository comparison base.
- `python3 scripts/list-docs.py validate`,
  `python3 scripts/lint-spec-files.py --all`,
  `node --test scripts/validate-public-docs.test.mjs`,
  `node scripts/validate-public-docs.mjs`, and `git diff --check`.

Published in [PR #5740](https://github.com/kdlbs/kandev/pull/5740). Draft
#5401 was closed with a link to the replacement.
