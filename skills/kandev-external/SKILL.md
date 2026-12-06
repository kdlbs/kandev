---
name: kandev-external
description: Discover and submit work in a Kandev workspace through the external agent HTTP API. Use when an agent outside Kandev has KANDEV_REMOTE_URL and KANDEV_AGENT_TOKEN and needs to create or monitor tasks.
---

# Kandev external agent

Use this skill when you have a Kandev external agent token and need to submit
work or follow its progress. The token is bound to one workspace and one access
level. Treat the workspace and every task as the boundary of what you may read.

## Credentials

Read secrets from the environment:

- `KANDEV_REMOTE_URL` is the Kandev origin, for example
  `https://kandev.example.com`.
- `KANDEV_AGENT_TOKEN` is the `kandev_agent_...` bearer token.
- If the host uses Cloudflare Access service auth, also read
  `CF_ACCESS_CLIENT_ID` and `CF_ACCESS_CLIENT_SECRET`.

Never print a token, put it in a URL, or copy it into a task description,
prompt, transcript, or log. Send it only as `Authorization: Bearer`.

Every request uses the base URL `<KANDEV_REMOTE_URL>/api/v1/external`.

## Discover before you write

1. List the bound workspace:

   ```http
   GET /api/v1/external/workspaces
   ```

2. Read the workflow, repository, agent, and Office project IDs:

   ```http
   GET /api/v1/external/workspaces/{workspace_id}/task-options
   ```

3. Use the returned `capabilities` to confirm what the token can do.
   `create_task` is required for submission. `start_agent` is required for an
   explicit Kanban launch.

An empty workspace list means the workspace is gone or no longer accessible.
Stop and ask the operator for a new token instead of guessing IDs.

## Submit a task

Choose a stable external ID before the first request. Keep it for every retry
of the same unit of work. A good value is an issue key, run ID, or UUID.

Kanban:

```http
POST /api/v1/external/workspaces/{workspace_id}/tasks
Authorization: Bearer <KANDEV_AGENT_TOKEN>
Content-Type: application/json

{
  "external_id": "issue-123",
  "title": "Fix the login redirect",
  "description": "Reproduce and fix the redirect loop.",
  "priority": "high",
  "workflow_id": "<workflow_id>",
  "repository_ids": ["<repository_id>"]
}
```

Office:

```json
{
  "external_id": "issue-123",
  "title": "Review the launch plan",
  "description": "Check the plan against the current milestones.",
  "project_id": "<project_id>"
}
```

An explicit Kanban launch is optional and needs the higher token grant:

```json
{
  "external_id": "issue-123",
  "title": "Fix the login redirect",
  "description": "Reproduce and fix the redirect loop.",
  "workflow_id": "<workflow_id>",
  "start_agent": true,
  "agent_profile_id": "<agent_profile_id>"
}
```

When `start_agent` is true, `description` is the initial prompt and must not be
empty. Submission can also trigger the destination workflow's configured
automation without an explicit launch.

The response is:

```json
{
  "task": { "id": "<task_id>", "title": "Fix the login redirect" },
  "external_id": "issue-123",
  "deduplicated": false,
  "creation_complete": true
}
```

## Retry safely

- On a timeout, connection failure, `429`, or `5xx`, retry the same request with
  the same `external_id`.
- A retry returns the existing task with `deduplicated: true` even when other
  fields differ. Do not create a second task with a new ID for the same work.
- `creation_complete: false` means Kandev accepted the task but its synchronous
  setup had not settled. Read the task by ID; do not submit a replacement.
- Honor `Retry-After` when present. Otherwise use bounded exponential backoff
  with jitter.

## Follow progress

```http
GET /api/v1/external/workspaces/{workspace_id}/tasks?page=1&page_size=50
GET /api/v1/external/workspaces/{workspace_id}/tasks/{task_id}
```

Task lists use a stable updated-descending order. A concurrent change can
repeat or skip a row across pages, so deduplicate by `id` and read individual
tasks by ID when the result matters. Poll at a bounded interval, then stop.

## Errors

- `401`: the token is missing, invalid, expired, or revoked. Stop and ask for a
  new token.
- `403`: the token or user lacks the requested access. Do not retry the same
  operation unless the operator changes permissions.
- `404`: the task or workspace is absent or outside the bound workspace. Stop.
- `400`: the request is invalid. Fix the request before retrying.
- `413`: the body is over 1 MiB. Reduce it before retrying.
- `503`: credential or persistence lookup is temporarily unavailable. Retry
  with backoff.

## Command line alternative

If the native `kandev` binary is available, use the same environment variables:

```bash
kandev remote workspaces list
kandev remote task-options --workspace "$WORKSPACE_ID"
kandev remote tasks create --workspace "$WORKSPACE_ID" \
  --title "Fix the login redirect" --external-id issue-123 \
  --workflow "$WORKFLOW_ID" --repository "$REPOSITORY_ID"
kandev remote tasks get --workspace "$WORKSPACE_ID" --id "$TASK_ID"
kandev remote openapi
```

The HTTP commands print one JSON result on success. `kandev remote openapi`
prints YAML instead. None of these commands require a local Kandev runtime.

## Cloudflare Access

When the hostname is protected by Cloudflare Access service auth, send both
headers on every request. Keep `Authorization` for the Kandev token.

```http
CF-Access-Client-Id: <service token ID>
CF-Access-Client-Secret: <service token secret>
Authorization: Bearer <KANDEV_AGENT_TOKEN>
```

See [references/api.md](references/api.md) for the full operation list.
