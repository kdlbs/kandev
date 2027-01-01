---
created: 2026-12-26
status: done
requirements:
  - REQ-PLATFORM-TURN-CONTINUITY-001
  - REQ-TASKS-IDLE-QUEUE-DRAIN-001
  - REQ-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001
  - REQ-TASKS-PARENT-CHILD-MESSAGE-INTERRUPT-001
system_design:
  - ../../specs/platform/system-design/acp-prompt-error-continuity.md
  - ../../specs/ui/system-design/message-queue-send-now.md
  - ../../specs/tasks/system-design/idle-queue-drain.md
  - ../../specs/ui/system-design/message-queue-stop-pause.md
  - ../../specs/tasks/system-design/parent-child-message-interrupt.md
legacy_specs: []
---

# Fix Plan: Deliver queued messages after Stop and Send Now

## Overview

Two Send Now clicks a few seconds apart can leave a session refusing every
prompt, and queued messages can be lost. Separately, Stop pauses a queue
until the user finds the Auto-run switch. The orders fix the blocked session
first, then message loss, then the pause, then sender feedback.

## Root cause

Observed on 2026-12-26 in one Codex session, from backend logs, the raw ACP log,
and the database:

1. Send Now replaced the running turn with message A at 22:48:50.
2. A second Send Now cancelled A at 22:48:54. Codex answered with a retained
   prompt failure (`-32800`).
3. `handleAgentTurnFailed` yields while a cancellation is in flight.
   `runSilentCancellationOwned` never acknowledges the failure. Explicit Cancel
   does. The prompt settlement fence therefore stayed closed.
4. Message B failed with `ErrPromptSettlementPending`. Send Now restored it, then
   the FIFO drain hit the same error. `handleQueuedMessageExecutionError` does not
   treat that error as requeueable, so it discarded B and left its dispatch claim.
5. A later user message failed with the same error.

The pause has a different cause. `finishCancelledAgentTurn` turns Auto-run OFF
and nothing turns it ON when the user continues. All five messages pending in
existing sessions belonged to three sessions with Auto-run OFF after a Stop.

The fence gap is confirmed from code and logs. No automated reproduction exists
yet; Task 01 starts with one.

## Scope

### In scope

- Acknowledge a retained failure from every silent cancellation.
- Requeue a queued message that was provably not sent.
- End a Stop pause on the next accepted user message.
- Report a paused queue to the sending agent.

### Out of scope

- Automatically resending message A. Codex reported a cancelled request and free
  text, which does not prove that the agent never received it. A resend could
  run an instruction twice. The message stays in the conversation.
- Making parent messages interrupt by default.
- Resuming queues that were paused before the upgrade.
- Repairing the affected live session.
- Publication is deferred to the assigned PR step.

## Technical approach

| Order | Change | Why it is sufficient |
| --- | --- | --- |
| 01 | Call `acknowledgeRetainedPromptFailure` at the end of `runSilentCancellationOwned` | Reuses the explicit Cancel step at the one function all silent cancellations share |
| 02 | Accept `RequestNotSentError` in `handleQueuedMessageExecutionError`, except `ErrExecutionNotFound` | Reuses typed evidence and the existing requeue path |
| 03 | Add one Stop ID column and two repository operations; user messages carry the ID they saw | One comparison separates Stop from a deliberate OFF and an older Stop from a newer one |
| 04 | Add `queue_paused` where the response is built | One snapshot read covers every `queued` return |

Order 03 changes a persisted table shared by SQLite and PostgreSQL. The column
is additive with a default, so an older binary can still use the database.

No rendered control, layout, or copy changes, so no UI preview is included. The
existing switch reflects the new state.

## Tests

| Criteria | Evidence |
| --- | --- |
| `AC-PLATFORM-TURN-CONTINUITY-001.3`, `.7` | `orchestrator/silent_cancellation_settlement_test.go` |
| `AC-TASKS-IDLE-QUEUE-DRAIN-001.5` | `orchestrator/queue_unsent_requeue_test.go` |
| `AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.6`, `.11`, `.12` | `messagequeue/repository_stop_pause_test.go` (memory, SQLite, and PostgreSQL), `orchestrator/queue_stop_pause_test.go`, `orchestrator/queue_user_resume_test.go`, `orchestrator/handlers/queue_append_stop_pause_test.go`, `task/handlers/message_stop_pause_test.go`, `mcp/handlers/message_task_stop_pause_test.go` |
| `AC-TASKS-PARENT-CHILD-MESSAGE-INTERRUPT-001.6` | `mcp/handlers/message_task_queue_paused_test.go` |

## E2E tests

Extend the existing Stop journeys for `AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.11`:
`tests/chat/queued-prompt-cancel.spec.ts` (desktop) and
`tests/chat/mobile-queued-prompt-cancel.spec.ts` (`mobile-chrome`).

## Work orders

- [x] [Task 01: Release the prompt fence after silent cancellation](task-01-silent-cancel-fence.md)
- [x] [Task 02: Keep unsent queued messages](task-02-requeue-unsent.md)
- [x] [Task 03: End a Stop pause on the next user message](task-03-stop-pause.md)
- [x] [Task 04: Tell senders when a queue is paused](task-04-paused-sender-feedback.md)

## Verification results

All backend tests, persistence checks, spec linters, and both Playwright E2E specs passed locally:

- `(cd apps/backend && go test -trimpath -race ./internal/orchestrator/messagequeue -run 'AutoRun|StopPause|TransferSession' -count=1)` -> ok (1.466s)
- `(cd apps/backend && go test -trimpath -race ./internal/orchestrator -run 'TestSilentCancellation|TestCancelAgent_Settlement|TestRetainedTurnFailure|TestQueueUnsent|QueueStopPause|AutoRun|CancelAgent|WakeupHold|RestartNoAutostart' -count=1)` -> ok (1.773s)
- `(cd apps/backend && go test -trimpath ./internal/orchestrator/handlers -run 'Message|Queue|StopPause' -count=1)` -> ok (33.246s)
- `(cd apps/backend && go test -trimpath ./internal/task/handlers -run 'Message|Queue|StopPause' -count=1)` -> ok (3.680s)
- `(cd apps/backend && go test -trimpath ./internal/mcp/handlers -run 'MessageTask|StopPause' -count=1)` -> ok (20.120s)
- `(cd apps/backend && go test -trimpath ./internal/mcp/server ./internal/sysprompt -run '.' -count=1)` -> ok (16.970s / 0.036s)
- `(cd apps/backend && go run ./cmd/sqlguard ./internal)` -> OK
- `(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1)` -> ok (170.431s)
- `python3 scripts/list-docs.py validate && python3 scripts/lint-spec-files.py --all` -> OK
- `pnpm --dir apps/web exec oxlint e2e/tests/chat/queued-prompt-cancel.spec.ts e2e/tests/chat/mobile-queued-prompt-cancel.spec.ts` -> 0 warnings, 0 errors
- `(cd apps/web && pnpm e2e:run tests/chat/queued-prompt-cancel.spec.ts)` -> 1 passed (55.2s)
- `(cd apps/web && pnpm e2e:run --no-build --project mobile-chrome tests/chat/mobile-queued-prompt-cancel.spec.ts)` -> 1 passed (51.1s)

Review follow-up:

- `go test -trimpath -race ./internal/orchestrator/messagequeue -count=1` with a PostgreSQL 16 `KANDEV_TEST_POSTGRES_DSN` -> ok (80.337s)
- Queue, Stop, steer, message, and resume selections of `./internal/orchestrator`, `./internal/orchestrator/handlers`, `./internal/task/handlers`, `./internal/task/service`, `./internal/mcp/handlers`, and `./internal/coordinator` -> ok
- `go vet ./internal/orchestrator/... ./internal/task/handlers` -> ok
- `pnpm e2e:run tests/chat/queued-prompt-cancel.spec.ts` -> 1 passed (54.3s). A first attempt stopped before the test because the backend was not ready within 30s on a loaded host.
- `pnpm e2e:run --no-build --project mobile-chrome tests/chat/mobile-queued-prompt-cancel.spec.ts` -> 1 passed (1.0m)

## Risks

- Acknowledging before reconciliation would admit a prompt too early. Task 01
  acknowledges only after it succeeds.
- A requeued message could retry in a tight loop. Task 02 relies on readiness and
  the sweep backoff, and tests that no immediate drain is scheduled.
- An `auto_run` write that ignores the Stop ID could resume a deliberate pause.
  Task 03 clears the ID in the shared write helper.
- A delayed resume could undo a newer Stop. Task 03 compares the ID and tests the
  race with barriers.
- A crash after direct acceptance can leave the backlog paused. No accepted
  message is lost, and the next user message resumes it.
- Existing Stop tests can assert that a queue stays paused after a follow-up.
  Task 03 updates only assertions that contradict criterion 001.11.
