---
status: draft
system: agents
created: 2026-12-27
owners:
  - cfl12
---

# Cursor Todos Requirements

## Overview

Cursor reports its todo list through a vendor request, `cursor/update_todos`,
instead of a standard ACP plan update. Kandev rejects that request, so Cursor
sessions never show a todo list. The agent system owns this contract because it
normalizes provider observations. The [todo panel requirements](../../ui/requirements/agent-todo-list-panel.md)
own how the list is presented.

## Terminology

- **Full update:** A todo report that replaces the whole list.
- **Partial update:** A todo report, marked for merging, that carries only added or changed items.

## Requirements

### REQ-AGENTS-CURSOR-TODOS-001: Cursor todo list

**Intent:** A user running Cursor sees the agent's current todo list on the same
surfaces, and with the same durability, as any other agent that reports one.

#### Acceptance criteria

- **AC-AGENTS-CURSOR-TODOS-001.1:** When Cursor sends a full update, the session's todo list shall become exactly the reported items, in the reported order. A full update with no items shall clear the list.
- **AC-AGENTS-CURSOR-TODOS-001.2:** When Cursor sends a partial update, the system shall change only the reported items, matched by item identity, keep every other item and its position, and append new items at the end.
- **AC-AGENTS-CURSOR-TODOS-001.3:** The system shall answer a Cursor todo report with success. A malformed report shall leave the current list unchanged and shall not interrupt the agent's turn.
- **AC-AGENTS-CURSOR-TODOS-001.4:** The system shall preserve the pending, in-progress, completed and cancelled states that Cursor reports.
- **AC-AGENTS-CURSOR-TODOS-001.5:** When a session resumes and Cursor replays its earlier todo reports, the next partial update shall apply to the replayed items. The replay alone shall not change the displayed list.
- **AC-AGENTS-CURSOR-TODOS-001.6:** When a partial update arrives and no earlier items are known, the list shall contain the reported items.
- **AC-AGENTS-CURSOR-TODOS-001.7:** Todo lists from other agents, and the rejection of other unsupported vendor requests, shall not change.

## Out of scope

- Todo lists for agents that do not report one, currently Codex and recent Copilot sessions.
- Backfilling lists for Cursor sessions that ran before this change.
- Hiding Cursor's "Update TODOs" tool rows in the transcript.
- Other Cursor vendor requests, such as `cursor/create_plan`.
