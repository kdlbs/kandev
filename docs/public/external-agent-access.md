---
title: "External agent access"
description: "Give an agent outside Kandev a scoped HTTPS API, a portable skill, and a remote CLI for discovery and task submission."
status: experimental
---

# External agent access

External agent access lets an agent outside Kandev discover one workspace and
submit tasks through ordinary HTTPS. The agent does not need a local Kandev
runtime or an MCP connection. It needs an HTTPS URL, a scoped token, and the
portable skill.

This surface is experimental. It creates tasks and reads status. It does not
edit tasks, send session messages, stop runs, or manage Office runner
assignment.

## Before you start

1. Enable **Authentication & users** under `Settings > System > Feature Toggles`
   and finish the setup wizard. External routes return `404` until then.
2. Confirm the Kandev origin is reachable over HTTPS. A reverse proxy or
   Cloudflare Tunnel can publish only `/api/v1/external/`.
3. Decide which workspace the agent may use. The token is bound to that one
   workspace.

## Create a token

Open `Settings > Account > API Tokens`, choose **External agent**, then select:

- **Name**: a label such as `Dot` or `Release bot`.
- **Workspace**: the one workspace the agent may reach.
- **Access**: one of the levels below.

| Access | What the agent can do |
| --- | --- |
| Read only | Discover the workspace, task options, and tasks |
| Submit tasks | Read, and create tasks |
| Submit tasks and request launch | Read, create, and request an explicit Kanban launch at creation |

Both submission levels can trigger the destination workflow's configured
automation. The higher level also permits `start_agent: true` when the selected
agent profile is eligible.

The token is shown once and expires 30 days after issuance. The list shows its
workspace, access, expiration, and any inactive status. Revoke a token
immediately if it may have leaked. To rotate, create a replacement token,
update the agent, verify discovery, then revoke the old token.

## Connect the agent

Provide two environment variables. Never put the token in a URL or a prompt.

```bash
export KANDEV_REMOTE_URL="https://kandev.example.com"
export KANDEV_AGENT_TOKEN="kandev_agent_..."
```

The API prefix is `/api/v1/external`. A first request proves the connection:

```bash
curl -sS \
  -H "Authorization: Bearer $KANDEV_AGENT_TOKEN" \
  "$KANDEV_REMOTE_URL/api/v1/external/workspaces"
```

A successful response contains the bound workspace. An empty list means the
workspace is gone or no longer accessible.

The agent can call the API with any HTTP client. The portable skill in
[`skills/kandev-external`](https://github.com/kdlbs/kandev/tree/main/skills/kandev-external)
describes discovery, submission, retries, and status polling. Download the ZIP
from the release that matches the installed Kandev version, or use the raw
skill files for an npm Nightly. `kandev remote openapi` prints the same release
schema offline.

## Download the release assets

Each Stable release publishes:

- `kandev-external-skill.zip`, containing `kandev-external/SKILL.md`,
  `references/api.md`, and `references/openapi.yaml`.
- `kandev-external-openapi.yaml`, the same schema as a standalone file.

Download them from the GitHub release for the version shown in
`kandev --version`. The CLI export and the published YAML are generated from
the same source revision, so they match byte for byte.

For an npm Nightly, read `commit` from `kandev --version --json` and fetch the
matching raw files:

```bash
COMMIT="$(kandev --version --json | jq -r .commit)"
BASE="https://raw.githubusercontent.com/kdlbs/kandev/$COMMIT"
mkdir -p kandev-external/references
curl -fsSL "$BASE/skills/kandev-external/SKILL.md" -o kandev-external/SKILL.md
curl -fsSL "$BASE/skills/kandev-external/references/api.md" -o kandev-external/references/api.md
curl -fsSL "$BASE/apps/backend/internal/externalagent/apiv1/openapi.yaml" \
  -o kandev-external/references/openapi.yaml
```

If `jq` is unavailable, read the `commit` field with any JSON parser.

## Submit a task

Discover IDs before writing:

```bash
curl -sS \
  -H "Authorization: Bearer $KANDEV_AGENT_TOKEN" \
  "$KANDEV_REMOTE_URL/api/v1/external/workspaces/$WORKSPACE_ID/task-options"
```

Then submit a Kanban task:

```bash
curl -sS -X POST \
  -H "Authorization: Bearer $KANDEV_AGENT_TOKEN" \
  -H "Content-Type: application/json" \
  "$KANDEV_REMOTE_URL/api/v1/external/workspaces/$WORKSPACE_ID/tasks" \
  -d '{
    "external_id": "issue-123",
    "title": "Fix the login redirect",
    "description": "Reproduce and fix the redirect loop.",
    "workflow_id": "'"$WORKFLOW_ID"'",
    "repository_ids": ["'"$REPOSITORY_ID"'"]
  }'
```

For Office, send `project_id` or the workspace's Office `workflow_id` instead of a Kanban workflow, and do not send `repository_ids`.

A submission can trigger the destination workflow's configured automation even
without `start_agent`. An explicit Kanban launch adds `start_agent: true` and
`agent_profile_id`, requires the higher access level, and uses the description
as the initial prompt.

### Retries

Keep `external_id` stable for the same unit of work. A retry with the same ID
returns the existing task with `deduplicated: true`, even if other fields are
missing or differ. Concurrent requests with that ID create at most one task.
`creation_complete: false` means the task was accepted but its synchronous setup
had not settled. Read it by ID instead of creating a replacement.

## CLI

The native `kandev remote` command uses the same URL and token:

```bash
kandev remote workspaces list
kandev remote task-options --workspace "$WORKSPACE_ID"
kandev remote tasks create --workspace "$WORKSPACE_ID" \
  --title "Fix the login redirect" --external-id issue-123 \
  --workflow "$WORKFLOW_ID" --repository "$REPOSITORY_ID"
kandev remote tasks get --workspace "$WORKSPACE_ID" --id "$TASK_ID"
kandev remote openapi
```

Successful HTTP commands print one JSON result to stdout. Failures print a
bounded diagnostic to stderr and exit nonzero. The command reads
`KANDEV_REMOTE_URL` and `KANDEV_AGENT_TOKEN`; it never starts a local runtime.
HTTPS is required except for a numeric loopback HTTP origin.

## Publish only the external prefix

Point an HTTPS reverse proxy or tunnel at the Kandev backend and expose only
`/api/v1/external/`. Return `404` for every other path on that hostname.

A locally managed Cloudflare Tunnel can use these ingress rules. Place them
before broader hostname rules.

```yaml
ingress:
  - hostname: kandev-api.example.com
    path: ^/api/v1/external/
    service: http://127.0.0.1:38429
  - hostname: kandev-api.example.com
    service: http_status:404
  - service: http_status:404
```

Keep the Kandev origin private. If the hostname uses Cloudflare Access, create a
Service Auth policy and give the agent a service token. The agent sends two
extra headers; `Authorization` still carries the Kandev token.

```http
CF-Access-Client-Id: <service token ID>
CF-Access-Client-Secret: <service token secret>
Authorization: Bearer <KANDEV_AGENT_TOKEN>
```

Cloudflare grants network access. The Kandev token still decides which workspace
and operations the agent may use. Rotate the service token and the Kandev token
independently.

## Rate limits and capacity

Protect the task collection with proxy rate limiting. For Cloudflare WAF, match
the task collection path and constrain the rule to `POST` where the plan
supports method filtering. Return `429` with `Retry-After` when possible. The
skill backs off, honors `Retry-After`, and retries a create with the same
`external_id`.

Kandev admission still applies: a create can wait for workflow capacity,
Office scheduling, or an available executor. Task creation success does not
promise that an agent starts immediately.

## Troubleshooting

| Symptom | Check |
| --- | --- |
| `404` on every external request | Authentication is disabled, setup is incomplete, or the proxy path is wrong |
| `401` | Token is missing, expired, revoked, or copied incorrectly |
| `403` | The token access level or the user's current workspace permission is insufficient |
| Empty workspace list | The workspace was deleted or the user lost access |
| `409` | Office project membership changed during creation; retry the same request with the same `external_id` |
| `500` | Internal discovery or creation failure; retry after checking the backend log |
| `503` with `persistence_unavailable` | Credential storage could not be read; retry after storage recovers |
| Browser HTML instead of JSON | The proxy is not routing the external prefix to the backend |

Failed credential reads are logged as `auth.credential_lookup_failed` with the
credential kind, operation, and error category. Raw tokens, headers, prompts,
and database error text are not logged.
