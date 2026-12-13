---
id: "01-persist-and-deliver-office-chat"
title: "Persist and deliver Office chat"
status: in_progress
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-OFFICE-AGENT-CHAT-001
  - REQ-OFFICE-AGENT-CHAT-002
acceptance_criteria:
  - AC-OFFICE-AGENT-CHAT-001.1
  - AC-OFFICE-AGENT-CHAT-001.2
  - AC-OFFICE-AGENT-CHAT-001.3
  - AC-OFFICE-AGENT-CHAT-001.5
  - AC-OFFICE-AGENT-CHAT-002.1
  - AC-OFFICE-AGENT-CHAT-002.2
  - AC-OFFICE-AGENT-CHAT-002.3
  - AC-OFFICE-AGENT-CHAT-002.4
  - AC-OFFICE-AGENT-CHAT-002.6
  - AC-OFFICE-AGENT-CHAT-002.8
  - AC-OFFICE-AGENT-CHAT-002.9
system_design:
  - ../../specs/office/system-design/agent-chat.md
---

# Persist and deliver Office chat

Connect the dedicated Office conversation to the existing scheduler and runtime reply bridge. Keep external connector setup and new delegation permissions outside this order.

## Acceptance

1. A manager can get an empty chat with no run or stored backing state. The first send creates one reusable conversation and records a reply from the selected mock agent. A terminal-only execution profile reports unsupported and stores no message.
2. A repeated submission, concurrent initial send, pause, or interruption between save and queue leaves a consistent transcript. A pause before launch appears as paused and retry queues the same message with a key tied to the unlaunched run. Restart and retry never duplicate a wakeup.
3. Task lists and search omit chat backing rows. A read-only or foreign workspace principal cannot get chat content through the chat route, generic task, session or run reads, private run events, dashboard summaries, or live events. The agent's ordinary task scope continues to govern delegation, with the selected project and assignment checked again before task-targeted enqueue.
4. Only the original sender sees a retry action. Ordinary task deletion preserves the Office-owned backing task, while workspace cleanup removes the conversation mapping.

## Implementation and verification

Follow the Office repo migration and transaction patterns in `apps/backend/internal/office/repository/sqlite`. Keep the auth checks adjacent to `apps/backend/internal/backendapp/office_scope.go` and the task scope checks in `internal/task/service/service_access.go`. Use `internal/office/scheduler/run.go` for admission, plus the existing prompt and reply path in `internal/office/service`. The current channel implementation proves storage reuse, while a targeted launch test must establish that a dedicated projectless chat task can complete a turn. Establish that behavior before exposing the route.

From `apps/backend`:

```sh
go test -tags fts5 ./internal/office/repository/sqlite ./internal/office/service ./internal/office/runtime ./internal/task/service -run 'Chat'
go test -tags fts5 ./internal/backendapp -run 'OfficeScope'
go test -tags fts5 ./internal/gateway/websocket -run 'RunSubscribe'
```

The SQLite tests exercise concurrent first send, duplicate submissions, receipt retention, project binding and visibility. The runtime tests cover a generic employee's eligible assignments and delegation permission. The desktop browser test sends to a mock provider, restarts the backend and reopens the transcript. It also checks refusal for a paused agent and retry after resuming.

With `KANDEV_TEST_POSTGRES_DSN` set, the same command also exercises first send, replay, reply and history on PostgreSQL. That test passed on PostgreSQL 16. The remaining admission cases include a workspace pause, which is separate from pausing an agent.
