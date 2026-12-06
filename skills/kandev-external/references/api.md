# Kandev external API reference

Base URL: `<KANDEV_REMOTE_URL>/api/v1/external`

All endpoints require `Authorization: Bearer <KANDEV_AGENT_TOKEN>`. The token
is bound to one workspace and one access level. Every response sets
`Cache-Control: no-store`.

## Access levels

| Token access | Enables |
| --- | --- |
| `read` | Discovery and task reads |
| `create` | Adds task submission |
| `create_and_start` | Adds an explicit Kanban launch at creation |

The token owner's current Kandev permissions also apply.

## Operations

### `GET /workspaces`

Returns the accessible bound workspace. An inaccessible workspace returns an
empty `workspaces` array.

```json
{
  "workspaces": [{ "id": "ws-1", "name": "Homelab", "mode": "kanban" }]
}
```

`mode` is `kanban` or `office`.

### `GET /workspaces/{workspace_id}/task-options`

Returns the IDs needed to create work:

```json
{
  "workflows": [{ "id": "wf-1", "name": "Board" }],
  "repositories": [
    { "id": "repo-1", "name": "app", "default_branch": "main" }
  ],
  "agents": [
    { "id": "agent-1", "name": "Claude Code", "profiles": [{ "id": "profile-1", "name": "Sonnet" }] }
  ],
  "projects": [{ "id": "project-1", "name": "Launch" }],
  "capabilities": { "create_task": true, "start_agent": false }
}
```

`projects` is populated for Office workspaces.

### `GET /workspaces/{workspace_id}/tasks`

Query parameters:

- `page`: default `1`
- `page_size`: default `50`, maximum `100`

The order is updated descending, then title, then ID. A concurrent change can
repeat or skip a row across pages. Deduplicate by ID.

```json
{
  "tasks": [
    {
      "id": "task-1",
      "title": "Fix the login redirect",
      "state": "in_progress",
      "priority": "high",
      "workflow_id": "wf-1",
      "workflow_step_id": "step-1",
      "queued_for_step_id": "step-2",
      "primary_session_id": "session-1",
      "external_id": "issue-123",
      "updated_at": "2026-12-05T10:00:00Z"
    }
  ],
  "total": 1
}
```

Archived tasks are omitted. Detail by ID can read an archived task. Ephemeral
and configuration tasks are not exposed.

### `GET /workspaces/{workspace_id}/tasks/{task_id}`

Returns one task with the same fields as the list item. A task outside the
bound workspace returns the same `404` as an unknown task.

### `POST /workspaces/{workspace_id}/tasks`

Required: `external_id`, and for a new task `title` plus either `workflow_id`
or `project_id`. Use a Kanban `workflow_id`, or for Office use `project_id` or
the workspace's Office `workflow_id`.

Optional: `description`, `priority`, `repository_ids`, `start_agent`,
`agent_profile_id`.

- `repository_ids` is Kanban only.
- `start_agent` is Kanban only. It requires `create_and_start`, an eligible
  `agent_profile_id`, and a non-empty `description` used as the initial prompt.
- A retry with the same `external_id` ignores every other field and returns the
  existing task.
- Unknown fields are rejected.

Response:

```json
{
  "task": { "id": "task-1", "title": "Fix the login redirect" },
  "external_id": "issue-123",
  "deduplicated": true,
  "creation_complete": true
}
```

`deduplicated` is true when the task already existed. `creation_complete`
reports whether the task's synchronous creation work had settled at the time
of the response.

## Errors

Errors use one JSON shape:

```json
{ "error": "task not found" }
```

| Status | Meaning |
| --- | --- |
| `400` | Invalid input or unknown field |
| `401` | Missing, invalid, expired, or revoked token |
| `403` | Token or user lacks the required access |
| `404` | Resource absent or outside the bound workspace |
| `409` | Office project workspace membership changed during creation |
| `413` | Request body exceeds 1 MiB |
| `500` | Internal discovery or creation failure |
| `503` | Credential or persistence lookup unavailable |

A `401` includes `WWW-Authenticate: Bearer`. A `503` is retryable; a `401` is
not retryable with the same token.
