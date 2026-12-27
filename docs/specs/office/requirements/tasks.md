---
status: draft
system: office
created: 2026-05-02
owners:
  - cfl
---
# Office Tasks Requirements

## Overview

Office tasks are the unit of work in office mode: a single task carries a description, a workspace, an assignee, optional reviewers and approvers, blockers, parent/child relationships, a chat thread, and a per-agent session of working memory. Users and agents need to drive these tasks end-to-end - hand off context across a tree of subtasks, request review and approval, edit properties inline, see the agent's work in the chat, react to property changes without an agent having to poll, and preserve each participant's conversation across many short-lived agent runs.

This spec consolidates the office task surface: lifecycle, parent/child handoffs, approval flow, advanced execution mode, blocker cycle detection, the reactivity pipeline, per-(task, agent) session identity, inline editable properties, and the chat / activity views.

## Requirements

### REQ-OFFICE-TASKS-001: Office Tasks

**Intent:** Office tasks are the unit of work in office mode: a single task carries a description, a
workspace, an assignee, optional reviewers and approvers, blockers, parent/child relationships, a
chat thread, and a per-agent session of working memory. Users and agents need to drive these tasks
end-to-end - hand off context across a tree of subtasks, request review and approval, edit
properties inline, see the agent's work in the chat, react to property changes without an agent
having to poll, and preserve each participant's conversation across many short-lived agent runs.
This spec consolidates the office task surface: lifecycle, parent/child handoffs, approval flow,
advanced execution mode, blocker cycle detection, the reactivity pipeline, per-(task, agent) session
identity, inline editable properties, and the chat / activity views.

#### Acceptance criteria

- **AC-OFFICE-TASKS-001.1:** A task progresses through statuses `todo → in_progress → in_review → done`, with `blocked` and `cancelled` as branchable states. Status transitions are user- or agent-driven and feed the reactivity pipeline (section E).
- **AC-OFFICE-TASKS-001.2:** Every office task has zero or more **task sessions**: one per `(task_id, agent_profile_id)` pair. A session represents one agent's persistent conversation thread on the task, not a single launch.
- **AC-OFFICE-TASKS-001.3:** Sessions cycle through `CREATED → STARTING → RUNNING → IDLE → RUNNING → IDLE → ...` for as many turns as the agent is woken. A session is terminal (`COMPLETED` / `FAILED` / `CANCELLED`) only when the agent leaves the task's participants list.
- **AC-OFFICE-TASKS-001.4:** Wakeups (section E) drive transitions IDLE → RUNNING. Turn-complete events drive RUNNING → IDLE, tearing down the executor and agent process entirely; the conversation is preserved via the stored ACP session token.
- **AC-OFFICE-TASKS-001.5:** Kanban / quick-chat sessions keep their per-launch model and `WAITING_FOR_INPUT` semantics - office's IDLE state is office-scoped.
- **AC-OFFICE-TASKS-001.6:** Tasks form a tree via `parent_id`. Parent tasks act as the default home for shared specs, plans, and coordination documents.
- **AC-OFFICE-TASKS-001.7:** Child tasks can read parent-owned documents and write parent-owned coordination documents by default. Document handoffs reuse the existing **blocker mechanism**: a consumer task is blocked-by the producer task and reads the resulting documents from its wakeup prompt context. There is no separate "required documents" data type.
- **AC-OFFICE-TASKS-001.8:** Agents can list related tasks (parent, children, siblings, blockers, blocked) and can read/write allowed task documents via MCP or CLI tools.
- **AC-OFFICE-TASKS-001.9:** An Office task whose observed state is `blocked` shall not be moved to `done` by the automatic terminal-step or turn-complete path. The automatic terminal write shall succeed only when the stored state and workflow step still match the observed values; a stale automatic write shall change nothing and publish no completion side effects. Manual status changes, approval redirects, and non-Office completion keep their existing paths.

- **AC-OFFICE-TASKS-001.10:** The Office task list and advanced task header shall show **Live** only while at least one session for that exact task is running. An idle, queued, starting, or input-waiting session shall not trigger Live. An agent working on a different task shall not trigger it on the current task.
- **AC-OFFICE-TASKS-001.11:** When a task's workflow status is in review and the Live badge is absent, those surfaces shall show **In review** as localized workflow status text. The label shall not imply an agent has finished, a reviewer is currently working, or the owner must take action.
- **AC-OFFICE-TASKS-001.12:** A task already running when the list opens shall show Live after initial data loads. The badge shall update when work starts or stops without a page reload, and the same meaning shall apply on desktop and phone.

- **AC-OFFICE-TASKS-001.13:** Sending a follow-up in Advanced mode to the current eligible assignee must produce one durable user contribution and one Office wake under the same pause, budget and permission rules as a task comment. Opening the workbench alone must not issue a prompt. A missing, changed or ambiguous recipient must never silently redirect a draft.
- **AC-OFFICE-TASKS-001.14:** Both views must show the pending, blocked or failed delivery and resulting reply across reload. A failed submission retains the draft. Retrying an accepted message must not duplicate the turn. On resume the agent retains its conversation, receives the latest request and current scope, and has the assigned approved skills available.
- **AC-OFFICE-TASKS-001.15:** At phone widths the title, navigation and mode control must not overlap. Chat, files, changes and terminal must each be usable at full available width. Switching panels preserves the draft, working session and desktop arrangement.

- **AC-OFFICE-TASKS-001.16:** Each new scheduler wake for the same participant can deliver its own instruction once, even when the workspace stays available. A repeated delivery of the same instruction for that wake must not start another turn. A conflicting instruction for the same attempt must fail visibly without replacing the original.
- **AC-OFFICE-TASKS-001.17:** If initial delivery fails permanently and the session fails, the corresponding Office run leaves the claimed state with a failure reason. A late failure cannot settle a newer run. A fresh Office retry preserves the task conversation.

The current schema stores the agent identity in `task_sessions.agent_profile_id`.
The schema does not yet enforce one live Office row per pair. A future migration
must define an Office-only discriminator because Kanban rows also use this
column.

## System design

The migrated technical source is split into [part 1](../system-design/tasks-01.md), [part 2](../system-design/tasks-02.md).
