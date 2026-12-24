---
status: active
system: tasks
created: 2026-07-14
updated: 2026-12-15
owners:
  - kandev
---

# Quick Chat Repository Context Requirements

## Overview

This document is the migrated task-system source for the capability. The source detail below remains authoritative while the system is migrated into separate requirement and design records.

## Requirements

### REQ-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-001: Quick Chat Repository Context

**Intent:** Preserve the observable task or workflow behavior recorded by the legacy specification.

#### Acceptance criteria

- **AC-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-001.1:** When a consumer uses this capability, the system shall provide the observable behavior and exclusions documented below.

### REQ-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002: Quick Chat executor selection

Users can start an ordinary Quick Chat on their configured executor, including Kubernetes repository context.

#### Acceptance criteria

- **AC-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002.1:** For a chat without a repository,
  an explicit executor takes precedence over the workspace default. If the
  selected executor comes from a plugin, Quick Chat shall use the profile
  when the requesting user can use exactly one profile for that executor.
- **AC-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002.2:** If the user can use zero or
  multiple profiles for the selected plugin executor, a new submission shall
  stop before task or session creation. The desktop and phone setup shall
  keep the draft and attachments. The error shall direct the user to
  Executors settings if no profile is available, or to New Task if a choice
  is required.
- **AC-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002.3:** Retry and resume shall preserve
  recorded task/session executor and profile bindings after changes to workspace
  defaults or the profile list. Launch shall check current authorization and
  executor policy; unavailable recorded bindings shall block without fallback.
- **AC-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002.4:** A new repository chat shall
  use an explicit Kubernetes executor, or the workspace Kubernetes default when
  no executor is supplied. All other new repository selections shall retain the
  built-in Worktree fallback, including an explicit host executor over a Kubernetes
  default. Before repository selection, desktop and phone pickers shall explain
  the exclusion of uncommitted local changes. Show the effective destination when remote options apply.
- **AC-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002.5:** For a chat without a
  repository on a built-in executor, Quick Chat shall use the profile when the
  requesting user can use exactly one profile for that executor, and shall
  stop before task or session creation when more than one profile is usable.
- **AC-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002.6:** A new repository chat on
  Kubernetes shall accept a selected visible profile belonging to that executor.
  Without a selection, exactly one visible profile is required.
  Zero or multiple profiles without a selection shall reject before task/session allocation, retain
  the draft and attachments, and use the existing Executors settings or New Task
  guidance. Local and Worktree availability shall not be required for this path.
- **AC-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002.7:** Repository context on Kubernetes
  shall use ordinary remote task preparation with committed selected branches
  and cloneable remotes. Host-only repositories shall fail preparation without
  host fallback. Existing chats shall not migrate executors automatically.

See the [Quick Chat opening composer design](../system-design/quick-chat-opening-composer.md#executor-selection-for-ordinary-quick-chat).

## Migrated source detail

## Why

Quick chat is useful for focused questions, but its agent-only picker does not explain the
surface or let a user ground the conversation in repository code. Users need optional code
context without changing their checked-out branches or creating a kanban task.

## What

- A new quick chat presents a searchable agent-profile selector and requires an agent before
  it can start.
- A user may add zero, one, or multiple imported workspace repositories. Each selected
  repository has one explicit base branch and can appear at most once in a chat.
- Selecting a repository automatically fills its preferred branch (`main`, `master`, or the
  first available branch), including when another repository lookup is still pending.
- Every new-chat setup explains that quick chat is for questions, exploration, and small requests
  outside the tracked task workflow.
- Agent and repository fields include concise helper copy. Repository copy explains that the
  optional selection focuses the conversation on specific code and branches.
- Repo-backed quick chats use isolated host worktrees or Kubernetes clones according to
  executor selection. They never switch or modify the branch checked out in the user's source directory.
- Repository context contains committed branch state. Uncommitted files from the user's
  working directory are not copied into the chat.
- Repo-less quick chats retain their current scratch workspace and default-executor behavior.
- The desktop quick-chat dialog stays horizontally centered and can be resized from either
  horizontal edge. Its last user-selected width is restored across browser sessions and clamped
  to the current viewport.
- The quick-chat message history and opening composer retain the dialog's popover surface color.
  Send appears in the composer action row. Quick Chat has no separate setup footer.
- The new-chat action remains immediately after the last chat tab.
- Quick-chat tabs remain in creation order across reloads; later activity does not reorder them.
- On `/t/:id` and `/office/tasks/:id` task-detail routes, Quick Chat hydration follows the
  task's workspace even when the persisted active-workspace cookie or user setting points
  elsewhere. Tabs from other workspaces are not rendered or selected as fallbacks.
- Hovering either resize target highlights the dialog's outer border, not an inset line.
- The setup flow supports desktop and mobile layouts without horizontal page scrolling or
  hover-only actions. Mobile quick chat remains full-screen and does not expose resize handles.

Decision: [Kubernetes repository isolation](../../../decisions/2026-12-15-quick-chat-kubernetes-repositories.md), superseding [ADR 0038](../../../decisions/0038-quick-chat-repository-isolation.md).

## API surface

`POST /api/v1/workspaces/:id/quick-chat` accepts:

```json
{
  "title": "Codex - Chat 1",
  "agent_profile_id": "profile-id",
  "repositories": [
    { "repository_id": "repo-1", "base_branch": "main" },
    { "repository_id": "repo-2", "base_branch": "develop" }
  ],
  "prompt": "Review this request"
}
```

`prompt` and `attachments` are optional opening-message fields for terminal-backed profiles.
`attachments` uses the existing message-attachment shape. Structured profiles receive the opening
message through the subscribed chat message path. The two paths deliver the full payload once.

`agent_profile_id` is required after workspace-default resolution. `repositories` is optional
and ordered. Optional `executor_id` selects an executor with the precedence above;
there is no Quick Chat executor-profile request field. The legacy singleton repository
fields remain accepted, but callers cannot mix the singleton and plural shapes in one request.

The response remains:

```json
{ "task_id": "task-id", "session_id": "session-id" }
```

## Failure modes

- An incomplete repository row keeps Start Chat disabled.
- A missing agent, foreign repository, duplicate repository, invalid branch, or mixed request
  shape fails validation and does not launch an agent.
- If repository preparation or agent launch fails before a session is allocated, the backend
  may roll back the ephemeral task and its materialized environment resources. The setup retains its prompt,
  files, profile, and repositories for correction or retry.
- If an agent launch fails after a session is allocated, retain its task, conversation, workspace,
  and safe failure details for inspection and explicit recovery, as specified by
  [REQ-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-003](task-launch-failure-recovery.md#req-tasks-task-launch-failure-recovery-003-retained-quick-chat-setup-failures).
- If first-message delivery fails after a conversation opens, that conversation retains the
  prompt and files for an explicit retry. It does not create another conversation.
- A superseded in-flight start adds the completed session to the workspace tabs without activating
  it or deleting the retained task.

## Persistence guarantees

Quick-chat task/session rows and recorded executor/profile bindings survive backend restarts.
Workspaces follow the existing executor persistence and retention rules. Closing, deleting,
workspace deletion, or idle expiration cleans them through the existing quick-chat task deletion path.

## Scenarios

- **GIVEN** a user opens a new Quick Chat setup, **WHEN** the setup renders, **THEN** the
  setup explains its purpose and shows agent and repository helper copy.
- **GIVEN** an agent and no repositories, **WHEN** the user starts a chat, **THEN** the chat uses
  the existing repo-less scratch workspace.
- **GIVEN** an agent and two repository/branch selections, **WHEN** the user starts a chat,
  **THEN** the agent workspace contains both repositories at committed state from those branches.
- **GIVEN** a repository with an empty branch selection, **WHEN** its branch list loads, **THEN**
  the preferred branch is selected automatically even if a prior repository request is pending.
- **GIVEN** the user's source checkout is on another branch or dirty, **WHEN** a repo-backed chat
  starts, **THEN** the source checkout and its uncommitted files remain unchanged.
- **GIVEN** one repo-backed chat is active, **WHEN** another chat targets the same repository and
  base branch, **THEN** both start in distinct task-owned workspaces.
- **GIVEN** an existing quick chat, **WHEN** the user opens a new chat tab, **THEN** the Quick Chat
  versus tracked-task guidance and field helper copy remain visible.
- **GIVEN** a mobile viewport, **WHEN** the user selects an agent and repository branch, **THEN**
  all controls remain touch-accessible and the page has no horizontal overflow.
- **GIVEN** a desktop quick-chat dialog, **WHEN** the user drags either horizontal edge, **THEN**
  the centered dialog resizes within viewport limits and restores that width the next time it
  opens.
- **GIVEN** one or more quick-chat tabs, **WHEN** the tab strip renders, **THEN** the new-chat
  action sits directly after the final tab rather than at the far edge of the dialog.

## Out of scope

[Quick Chat setup and environment](quick-chat-setup-environment.md) replaces
`AC-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002.4` and the folder and executor
exclusions below once implemented.


- Remote repository URL entry or arbitrary local folders.
- Including uncommitted working-directory changes.
- Selecting the same repository more than once in a single quick chat.
- Choosing an executor in the quick-chat setup.
