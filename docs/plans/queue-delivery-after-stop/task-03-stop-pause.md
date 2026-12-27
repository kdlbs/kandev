---
id: "03-stop-pause"
specification_version: 1
title: "End a Stop pause on the next user message"
status: done
wave: 2
depends_on:
  - 01-silent-cancel-fence
  - 02-requeue-unsent
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001
acceptance_criteria:
  - AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.6
  - AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.11
  - AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.12
system_design:
  - ../../specs/ui/system-design/message-queue-stop-pause.md
---

# Task 03: End a Stop pause on the next user message

## Summary

Stop still parks pending messages. When the user sends the next message, Auto-run turns
ON and the parked messages follow it. A deliberate OFF is unchanged.

## In scope

- Add `auto_run_stop_id`, `PauseAutoRunForStop`, and `ResumeAutoRunAfterStop` to the SQLite/PostgreSQL and memory repositories.
- Apply the state table in the design to every `auto_run` write, including transfer, purge, and incarnation change.
- Read the Stop ID once when a user request arrives, and carry it explicitly.
- Direct composer prompts: compare and resume in the acceptance callback.
- Queued user messages: compare and resume in the insert or merge transaction, for every path in the design's table.
- Add `QueueComposerPrompt` for the four `QueueUserPrompt` calls in `message_handlers.go`.
- Update the Stop and Auto-run text in the public docs.

## Out of scope

- New controls, layout, or copy.
- Restart and Send Now policy, and wakeup hold rules other than its end on a queued user message.

## Acceptance

- With A parked, a direct user message B runs before A. A queued user message B runs after A. Neither needs another action.
- A Stop newer than the message keeps the queue paused, and a replay never resumes it.
- OFF chosen with the switch survives Stop and a user message.
- Agent messages, rejected messages, and restarts do not resume the queue.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/messagequeue/repository.go",
    "apps/backend/internal/orchestrator/messagequeue/repository_sqlite.go",
    "apps/backend/internal/orchestrator/messagequeue/repository_memory.go",
    "apps/backend/internal/orchestrator/messagequeue/service.go",
    "apps/backend/internal/orchestrator/messagequeue/repository_stop_pause_test.go",
    "apps/backend/internal/orchestrator/messagequeue/repository_auto_run_test.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/agent_delivery_submission.go",
    "apps/backend/internal/orchestrator/silent_restart_recovery.go",
    "apps/backend/internal/orchestrator/queue_stop_pause_test.go",
    "apps/backend/internal/task/handlers/message_handlers.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/steer.go",
    "apps/backend/internal/orchestrator/external_user_follow_up.go",
    "apps/backend/internal/orchestrator/handlers/queue_handlers.go",
    "apps/backend/internal/orchestrator/messagequeue/types.go",
    "apps/backend/internal/task/handlers/message_stop_pause_test.go",
    "apps/backend/internal/mcp/handlers/message_task_stop_pause_test.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/backendapp/adapters_delivery_submission.go",
    "apps/web/e2e/tests/chat/queued-prompt-cancel.spec.ts",
    "apps/web/e2e/tests/chat/mobile-queued-prompt-cancel.spec.ts",
    "apps/web/e2e/tests/chat/queued-prompt-cancel.helpers.ts",
    "docs/public/sessions-and-review.md",
    "docs/public/coordination.md",
    "apps/backend/internal/orchestrator/event_handlers_clarification_pause.go",
    "apps/backend/internal/orchestrator/silent_cancellation_settlement_test.go",
    "apps/backend/internal/orchestrator/cancellation_completion_lock_order_test.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/queue_unsent_requeue_test.go",
    "apps/backend/internal/orchestrator/event_handlers_queue_round64_test.go",
    "apps/backend/internal/orchestrator/queue_user_resume.go",
    "apps/backend/internal/orchestrator/queue_user_resume_test.go",
    "apps/backend/internal/orchestrator/handlers/queue_append_stop_pause_test.go",
    "apps/backend/internal/task/handlers/message_capacity_admission_test.go",
    "apps/backend/internal/task/service/service_messages.go"
  ],
  "scenarios": [
    {
      "id": "state-table",
      "ac": [
        "AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.6",
        "AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.12"
      ],
      "owner": "03-stop-pause",
      "setup": "each repository in every state of the design table",
      "action": "apply each write, transfer, and reconstruction",
      "expected": "the documented Auto-run value and Stop ID",
      "check": "Go repository tests on memory, SQLite, and PostgreSQL",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "only-user-resumes",
      "ac": [
        "AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.11",
        "AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.12"
      ],
      "owner": "03-stop-pause",
      "setup": "A parked by Stop",
      "action": "send an agent prompt, a rejected user prompt, then an accepted user prompt",
      "expected": "only the accepted user prompt B turns Auto-run ON, and the agent receives B then A",
      "check": "Go orchestrator test, including the resume-and-prompt retry",
      "surfaces": []
    },
    {
      "id": "queued-user-message-keeps-fifo",
      "ac": [
        "AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.11"
      ],
      "owner": "03-stop-pause",
      "setup": "A parked by Stop while user message B must queue",
      "action": "admit B through each user path in the design table",
      "expected": "insert and resume commit together, a forced rollback leaves neither, and the agent receives A then B",
      "check": "Go orchestrator and handler tests",
      "surfaces": []
    },
    {
      "id": "newer-stop-wins",
      "ac": [
        "AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.12"
      ],
      "owner": "03-stop-pause",
      "setup": "A parked by Stop 1 and user message B received",
      "action": "hold B at a test barrier, commit Stop 2, then release B through the direct callback and through a queue insert",
      "expected": "Auto-run stays OFF with the ID from Stop 2 in both cases; the queued B stays after A",
      "check": "Go orchestrator test with deterministic barriers",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "replay-after-newer-stop",
      "ac": [
        "AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.11",
        "AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.12"
      ],
      "owner": "03-stop-pause",
      "setup": "queued B resumed the queue, then Stop 2 paused it",
      "action": "replay B through the capacity, atomic feedback, and identified queue paths",
      "expected": "no insert occurs and Auto-run stays OFF, although the feedback replay notifies again",
      "check": "Go repository test on SQLite and PostgreSQL, and handler tests",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "user-versus-peer-workflow-wait",
      "ac": [
        "AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.11",
        "AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.12"
      ],
      "owner": "03-stop-pause",
      "setup": "queue paused by Stop and a prompt held for workflow admission",
      "action": "queue a composer prompt, and separately an MCP peer message through QueueUserPromptWithReceipt",
      "expected": "only the composer prompt turns Auto-run ON",
      "check": "Go task handler and MCP handler tests",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "queued-message-ends-hold",
      "ac": [
        "AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.11",
        "AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.12"
      ],
      "owner": "03-stop-pause",
      "setup": "session held after Stop",
      "action": "queue a user message, then repeat with a newer Stop, an arming hold, Auto-run OFF, and a peer message",
      "expected": "only the first case ends the wakeup hold",
      "check": "Go orchestrator test",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "stop-then-continue",
      "ac": [
        "AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.11"
      ],
      "owner": "03-stop-pause",
      "setup": "running turn with one parked message",
      "action": "Stop, reload, then send a message",
      "expected": "switch is OFF after Stop, the new message is answered first, then the parked message runs once and the queue is empty",
      "check": "managed Playwright",
      "surfaces": [
        "desktop",
        "phone"
      ],
      "cadence": "integrated"
    }
  ]
}
```

## Verification

Write the regression first and confirm that it fails for the stated reason.
Backend scenarios are nonvisual; their boundary is the Go service or repository.

```bash
(cd apps/backend && go test -trimpath -race ./internal/orchestrator/messagequeue -run 'AutoRun|StopPause|TransferSession' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/orchestrator -run 'QueueStopPause|AutoRun|CancelAgent|WakeupHold|RestartNoAutostart' -count=1)
(cd apps/backend && go test -trimpath ./internal/task/handlers ./internal/orchestrator/handlers -run 'Message|Queue|StopPause' -count=1)
(cd apps/backend && go test -trimpath ./internal/mcp/handlers -run 'MessageTask|StopPause' -count=1)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run tests/chat/queued-prompt-cancel.spec.ts)
(cd apps/web && pnpm e2e:run --no-build --project mobile-chrome tests/chat/mobile-queued-prompt-cancel.spec.ts)
```

## Files likely touched

- `apps/backend/internal/orchestrator/messagequeue/repository.go`
- `apps/backend/internal/orchestrator/messagequeue/repository_sqlite.go`
- `apps/backend/internal/orchestrator/messagequeue/repository_memory.go`
- `apps/backend/internal/orchestrator/messagequeue/service.go`
- `apps/backend/internal/orchestrator/messagequeue/repository_stop_pause_test.go`
- `apps/backend/internal/orchestrator/messagequeue/repository_auto_run_test.go`
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/agent_delivery_submission.go`
- `apps/backend/internal/orchestrator/silent_restart_recovery.go`
- `apps/backend/internal/orchestrator/queue_stop_pause_test.go`
- `apps/backend/internal/task/handlers/message_handlers.go`
- `apps/backend/internal/orchestrator/service.go`
- `apps/backend/internal/orchestrator/steer.go`
- `apps/backend/internal/orchestrator/external_user_follow_up.go`
- `apps/backend/internal/orchestrator/handlers/queue_handlers.go`
- `apps/backend/internal/orchestrator/messagequeue/types.go`
- `apps/backend/internal/task/handlers/message_stop_pause_test.go`
- `apps/backend/internal/mcp/handlers/message_task_stop_pause_test.go`
- `apps/backend/internal/backendapp/adapters.go`
- `apps/backend/internal/backendapp/adapters_delivery_submission.go`
- `apps/web/e2e/tests/chat/queued-prompt-cancel.spec.ts`
- `apps/web/e2e/tests/chat/mobile-queued-prompt-cancel.spec.ts`
- `apps/web/e2e/tests/chat/queued-prompt-cancel.helpers.ts`
- `apps/backend/internal/orchestrator/queue_user_resume.go`
- `apps/backend/internal/orchestrator/queue_user_resume_test.go`
- `apps/backend/internal/orchestrator/handlers/queue_append_stop_pause_test.go`
- `apps/backend/internal/task/handlers/message_capacity_admission_test.go`
- `apps/backend/internal/task/service/service_messages.go`
- `docs/public/sessions-and-review.md`
- `docs/public/coordination.md`

## Dependencies

01-silent-cancel-fence, 02-requeue-unsent.

## Risks

- The PostgreSQL test needs the repository's PostgreSQL test environment. If it is unavailable locally, record it as unrun and rely on the CI job.
- `userInitiatedPrompt` and `QueuedByUser` also cover agent and coordinator messages. Using either here would let them resume a stopped queue.
- A user path that omits the ID leaves the queue paused. The design's path table is the checklist.

## Parallelism

`sequential`

## Inputs

- `finishCancelledAgentTurn` and `preparePromptDispatchAcceptance` in `task_operations.go`.
- `repository_auto_run_test.go` for the shared repository test pattern.

## Results

Completed. Added `auto_run_stop_id` to `queue_session_state` (fresh schema and replay-safe migration), `GetAutoRunStopID`, `PauseAutoRunForStop*`, and `ResumeAutoRunAfterStop*` in SQLite and memory repositories, `QueuedMessage.ResumeStopID` (`json:"-"`), atomic resume on insert/merge/admission (skipping replays), `DirectPromptStartOptions.ResumeStopID` for composer `message.add`, `QueueComposerPrompt` for the four composer queue sites, and Stop pause ID forwarding on queue handler, external follow-up, and steer fallback. Updated `docs/public/sessions-and-review.md`, `docs/public/coordination.md`, and both `queued-prompt-cancel` E2E specs.

- `go test -trimpath -race ./internal/orchestrator/messagequeue -run 'AutoRun|StopPause|TransferSession' -count=1` -> ok (1.466s)
- `go test -trimpath -race ./internal/orchestrator -run 'QueueStopPause' -count=1` -> ok (1.773s)
- `go test -trimpath ./internal/orchestrator/handlers -run 'Message|Queue|StopPause' -count=1` -> ok (33.246s)
- `go test -trimpath ./internal/task/handlers -run 'Message|Queue|StopPause' -count=1` -> ok (3.680s)
- `go test -trimpath ./internal/mcp/handlers -run 'MessageTask|StopPause' -count=1` -> ok (20.120s)
- `go run ./cmd/sqlguard ./internal` -> OK
- `go test -trimpath -race ./internal/persistence/storeconformance -count=1` -> ok (170.431s)
- `pnpm --dir apps/web e2e:run tests/chat/queued-prompt-cancel.spec.ts` -> 1 passed (55.2s)
- `pnpm --dir apps/web e2e:run --no-build --project mobile-chrome tests/chat/mobile-queued-prompt-cancel.spec.ts` -> 1 passed (51.1s)

Review follow-up:

- Appending to the queue tail carries the Stop ID for a merge and for a new entry.
- A fresh queued user message also ends the wakeup hold it observed.
- Every path reads the Stop ID on arrival, including steer and the queue handler.
- The resume-and-prompt retry keeps the Stop ID.
- A failed resume write after direct acceptance is retried up to three times.
- The replay test now seeds its session identity. The earlier filter did not select it.

The Stop pause state table, transfers, insert, append, and replay tests run on
memory, SQLite, and PostgreSQL 16. The replay test needs identity admission and
runs on SQLite and PostgreSQL.

- `go test -trimpath -race ./internal/orchestrator/messagequeue -count=1` with `KANDEV_TEST_POSTGRES_DSN` -> ok (80.337s)
- `go test -trimpath -race ./internal/orchestrator -run 'QueueStopPause|QueueUnsent|WakeupHold|UserQueueAdmission|SilentCancel|AutoRunPauseFails|ResumeAndPrompt' -count=1` -> ok (5.407s)
