---
id: "01-persist-and-deliver-office-chat"
title: "Persist and deliver Office chat"
status: done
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
  - AC-OFFICE-AGENT-CHAT-002.1
  - AC-OFFICE-AGENT-CHAT-002.2
  - AC-OFFICE-AGENT-CHAT-002.3
  - AC-OFFICE-AGENT-CHAT-002.4
system_design:
  - ../../specs/office/system-design/agent-chat.md
---

# Persist and deliver Office chat

Connect the dedicated Office conversation to the existing scheduler and runtime reply bridge. Keep external connector setup and new delegation permissions outside this order.

## Acceptance

1. A manager can get an empty chat with no run or stored backing state. The first send creates one reusable conversation and records a reply from the selected mock agent.
2. A repeated submission, concurrent initial send, pause, or interruption between save and queue leaves a consistent transcript. Restart and retry use the same stored message and never duplicate its wakeup.
3. Task lists and search omit chat backing rows. A read-only or foreign workspace principal cannot get chat content through the chat route, generic task, session or run reads, or live events. The agent's ordinary task scope continues to govern delegation.

## Implementation and verification

Follow the Office repo migration and transaction patterns in `apps/backend/internal/office/repository/sqlite`. Keep the auth checks adjacent to `apps/backend/internal/backendapp/office_scope.go` and the task scope checks in `internal/task/service/service_access.go`. Use `internal/office/scheduler/run.go` for admission, plus the existing prompt and reply path in `internal/office/service`. The current channel implementation proves storage reuse, while a targeted launch test must establish that a dedicated projectless chat task can complete a turn. Establish that behavior before exposing the route.

From `apps/backend`:

```sh
go test -trimpath -tags fts5 ./internal/office/repository/sqlite ./internal/office/service ./internal/office/scheduler ./internal/task/service ./internal/backendapp ./internal/gateway/websocket -run OfficeAgentChat
```

Name the focused tests `TestOfficeAgentChat*`. Include SQLite and PostgreSQL repository coverage where the harness supports both, restart and retry tests for save-before-admission and admit-before-response, an authenticated mock-reply case, and scope tests for direct and live reads. Use the existing scheduler tests and backend integration harness for the affected entry paths. Record results for each lifecycle case, including a paused workspace and a renamed or disabled target. No migration of old task transcripts is needed.
