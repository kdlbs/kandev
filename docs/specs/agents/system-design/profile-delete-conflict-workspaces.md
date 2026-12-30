---
status: current
system: agents
requirements:
  - REQ-AGENTS-PROFILE-DELETE-WORKSPACES-001
  - REQ-AGENTS-PROFILE-DELETE-WORKSPACES-002
  - REQ-AGENTS-PROFILE-DELETE-WORKSPACES-003
  - REQ-AGENTS-PROFILE-DELETE-WORKSPACES-004
---

# Profile Delete Conflict Workspaces System Design

## Purpose and boundaries

The agent settings controller owns the profile delete-conflict inventory
(`ErrProfileInUseDetail`) and the HTTP 409 body built from it. The task
repository supplies the affected-task rows through the existing
`GetActiveTaskInfoByAgentProfile` query. The web conflict dialog
(`AgentProfileDeleteConflictDialog`) renders that inventory. This design adds
workspace identity and activity to each affected-task row, groups the dialog's
Tasks and Quick Chats sections by workspace, opens the same dialog from profile
rows, and coordinates optional archiving. The task system still owns archive
behavior. Which sessions block deletion, force semantics, and the other
conflict sections are unchanged.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-AGENTS-PROFILE-DELETE-WORKSPACES-001` | [Data and contracts](#data-and-contracts), [Control flow](#control-flow), [Failure and recovery](#failure-and-recovery) |
| `REQ-AGENTS-PROFILE-DELETE-WORKSPACES-002` | [Shared deletion flow](#shared-deletion-flow) |
| `REQ-AGENTS-PROFILE-DELETE-WORKSPACES-003` | [Task activity](#task-activity) |
| `REQ-AGENTS-PROFILE-DELETE-WORKSPACES-004` | [Archive and delete](#archive-and-delete) |

## Components and responsibilities

- `agentdto.ActiveTaskInfo` (`apps/backend/internal/agent/dto/dto.go`) gains
  `WorkspaceID` and `WorkspaceName`.
- `Repository.GetActiveTaskInfoByAgentProfile`
  (`apps/backend/internal/task/repository/sqlite/session.go`) selects
  `t.workspace_id` and the workspace name through
  `LEFT JOIN workspaces w ON w.id = t.workspace_id`, with
  `COALESCE(w.name, '')`. Its blocking predicate is unchanged; `DISTINCT` is
  replaced as described in [Task activity](#task-activity). The left join keeps
  a task whose workspace row is missing.
- `ErrProfileInUseDetail.ActiveSessions` and the 409 handler in
  `apps/backend/internal/agent/settings/handlers/profile_handlers.go` pass the
  rows through unchanged.
- `ActiveSessionInfo` (`apps/web/lib/types/agent-profile-errors.ts`) gains
  optional `workspace_id` and `workspace_name`, optional so a response from an
  older backend still renders.
- A pure helper `groupSessionsByWorkspace(sessions, resolveName)` in
  `apps/web/lib/settings/agent-profile-delete-conflict.ts` returns ordered
  groups `{ workspaceId, workspaceName, sessions }[]` per
  `AC-AGENTS-PROFILE-DELETE-WORKSPACES-001.3`. It keys groups by
  `workspace_id` (empty string for a missing ID). A group whose rows carry no
  `workspace_name` resolves it through the caller-supplied `resolveName`
  lookup before ordering, so groups sort by the name the dialog shows;
  response-provided names stay authoritative.
- `SessionConflictSection` in
  `apps/web/components/settings/agent-profile-delete-conflict-details.tsx` renders the
  section title, then one workspace group per helper result: a heading and a
  list of item titles. The heading is an `h3` so heading navigation reaches
  each workspace group. The heading label is `workspace_name`, else the name of
  the matching entry in `useAppStore((s) => s.workspaces.items)`, else
  `t("agents:conflictUnknownWorkspace")`. Each group carries
  `data-testid="profile-conflict-workspace-group"`.
- `AgentProfileDeleteTasks`
  (`apps/web/components/settings/agent-profile-delete-tasks.tsx`) renders the
  task rows, with their state, last activity and archive failure.

## Shared deletion flow

`useAgentProfileDelete`
(`apps/web/hooks/domains/settings/use-agent-profile-delete.ts`) replaces the
page-only `useProfileDelete` and the separate handler in `ProfileRow`. It owns
the delete request, the conflict, the busy state, and errors. Callers pass
`onDeleted`:

- The profile page keeps its store update and navigation to `/settings/agents`.
- `ProfileRow` (`apps/web/components/settings/agents/agent-profiles-section.tsx`)
  keeps its write-time store update, as required by the
  [accepted list-row deletion design](creation-catalogue.md#accepted-list-row-deletion-evidence-and-inventory).

Both render `AgentProfileDeleteConflictDialog`. `ProfileRow` no longer shows a
toast or navigates on conflict, and restores focus to `deleteAnchorRef` on
cancel. The dialog title names the profile. When affected tasks are the only
blockers, the introduction gives their count and consequence. Any other mix
keeps the generic introduction and consequences.

## Task activity

`GetActiveTaskInfoByAgentProfile` keeps its predicate for choosing tasks. It
joins each chosen task's sessions in `CREATED`, `STARTING`, `RUNNING`, or
`WAITING_FOR_INPUT`, for any profile, and returns their state and `updated_at`.
Go code folds the rows into one `ActiveTaskInfo` per task: the most active state
in the order of `AC-AGENTS-PROFILE-DELETE-WORKSPACES-003.1`, and the latest
`updated_at`. Folding in Go avoids a SQL `MAX` over timestamps, whose scanned
type differs between SQLite and PostgreSQL. Including other profiles matters
because archiving stops every session of the task.

Task rows link to `linkToTask(task_id)` with `target="_blank"` and
`rel="noopener noreferrer"`. Labels reuse the `common:sessionState*` keys.

## Archive and delete

The browser coordinates archiving through the existing
`POST /api/v1/tasks/:id/archive` endpoint, then sends
`DELETE /api/v1/agent-profiles/:id?force=true`. A combined backend command was
rejected: archive and profile deletion have separate owners and cannot share a
transaction, so it would have the same partial outcomes and duplicate archive
authorization and cleanup.

1. Archive the listed tasks one at a time, without `cascade`. Quick chats keep
   the cleanup that profile deletion already performs.
2. Treat HTTP 200, including `already_archived`, as archived. Treat HTTP 503
   with `pending: true` as archived: the archive is committed and only later
   housekeeping failed.
3. Treat every other error as a failure, including 404, which also hides tasks
   that the caller cannot access. Continue with the remaining tasks.
4. If a task failed, do not send the delete request. Remove archived tasks from
   the conflict and mark the failed tasks.
5. Otherwise send the forced delete, which handles the other soft blockers
   exactly as Delete anyway does. A conflict response replaces the displayed
   conflict; another error uses the existing error toast.

A synchronous in-flight guard rejects a second confirmation. While busy, the
controls are disabled and Escape does not close the dialog.

## Data and contracts

HTTP 409 body for `DELETE /api/v1/agent-profiles/:id`, `active_sessions`
entries:

```json
{
  "task_id": "t-1",
  "task_title": "Fix login",
  "is_ephemeral": false,
  "workspace_id": "ws-1",
  "workspace_name": "Backend",
  "session_state": "WAITING_FOR_INPUT",
  "last_active_at": "2026-09-25T09:58:56Z"
}
```

`workspace_id` and `workspace_name` are always present from this backend;
`workspace_name` is `""` when the workspace row is missing. `session_state` and
`last_active_at` are additive. Clients treat all four as optional. No WebSocket or persistence contract changes.

New locale key `agents:conflictUnknownWorkspace` ("Unknown workspace") in all
shipped locales; Traditional Chinese through `pnpm run i18n:zh-hant`.

## Control flow

1. `prepareProfileDeletion` calls `GetActiveTaskInfoByAgentProfile`, which now
   returns workspace identity per row.
2. The handler serializes the rows into `active_sessions`.
3. `deleteAgentProfileError` passes them through to the dialog.
4. The dialog splits rows into tasks and quick chats (`is_ephemeral`), groups
   each list with `groupSessionsByWorkspace`, and renders the groups inside
   the existing scrollable `agent-profile-delete-conflict-body`.

## Failure and recovery

- Missing workspace row or older backend without the fields: the item is
  grouped under the empty or matching ID and labelled from the store or
  "Unknown workspace" (`AC-AGENTS-PROFILE-DELETE-WORKSPACES-001.4`).
- Closing the page during archiving can leave some tasks archived with the
  profile kept. A later deletion reports only the remaining blockers.
- A session that starts after the dialog opens does not stop a forced delete.
  This is the existing Delete anyway behavior.
- Query errors keep their existing behavior: the delete request fails.

## Persistence

No schema change. The query reads existing task, session, and workspace columns.

## Security

Workspace names are shown only to callers already allowed to delete the
profile, who already see the affected task titles. No new data is exposed
beyond names of workspaces containing those tasks and their session activity.
The archive endpoint keeps its own task-write authorization for every task.

## Observability

No new logs or metrics.

## Related decisions

None. This extends an existing response shape additively.
