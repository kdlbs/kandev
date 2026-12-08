---
title: "External agent access"
description: "Delegate scoped HTTPS access to tasks, sessions, workspaces, workflows, and agent profiles."
status: experimental
---

# External agent access

External agent access lets an application outside Kandev use a scoped HTTP
API. It can submit and manage work within the workspaces and actions selected
by the token owner. Connect through HTTPS without installing a Kandev runtime
or MCP client.

This surface is experimental. The API follows the owner's current account and
workspace permissions on every request. Access changes take effect even when
the token stays active.

## Before you start

1. Enable **Authentication & users** under **Settings > System > Feature
   Toggles** and complete setup. External routes return `404` until
   authentication is enabled.
2. Make the Kandev origin reachable over HTTPS. A reverse proxy or Cloudflare
   Tunnel can expose only `/api/v1/external/`.
3. Decide which workspaces and actions the client needs. Give it the smallest
   set that supports the task.

## Create and rotate a token

Open **Settings > Account > API Tokens**, choose **External agent**, and set a
name, workspace reach, access level, and, for Manage Kandev, the required
actions.

### Workspace reach

| Choice | Effect |
| --- | --- |
| Selected workspaces | The token can reach only the listed workspaces. Each must be accessible when the token is issued. |
| All workspaces I can access | The token follows the owner's current workspace access. Later shares and revocations affect it. |

An all-accessible token with the `workspaces` grant can create a personal
workspace under the account's normal workspace-creation rules. A token with
only `agent_profiles` can use organization-wide profile operations without
existing workspaces only when the account has organization configuration
authority.

On installations with organizations, an instance operator needs organization
membership to issue and use an external agent token. The member's permissions
in that organization determine the token's reach.

### Access and management grants

| Access or grant | Allows |
| --- | --- |
| Read only | Discover reachable workspaces and read task status. |
| Submit tasks | Read and submit tasks. Submission can trigger configured workflow automation. |
| Submit tasks and request launch | Also request an explicit eligible Kanban launch when creating a task. |
| `tasks` | Submit, edit, move, transfer, archive, and restore tasks. |
| `sessions` | Start, resume, message, and stop sessions. List and resolve ordinary clarification questions. |
| `workspaces` | Create, read, and edit workspaces, workflows, and steps. |
| `agent_profiles` | Manage global and workspace-owned Office profiles where the account has authority. |
| `configure_execution` | Change execution-related settings when used with `workspaces` or `agent_profiles`. This is a separate opt-in. |
| `delete` | Permanently delete eligible tasks, workspaces, workflows, steps, and profiles with the matching base grant. This is a separate opt-in. |

Manage Kandev starts with the actions available to your account for the
chosen workspaces. Choose at least one base grant. Configure agent execution
and Permanent deletion start unchecked. A profile reference in an Office
profile create requires `configure_execution`.

Execution settings control later runs. When a workspace uses a local executor,
an agent can run commands on the Kandev host under that policy. The external
API exposes no terminal or file operations. Deletion can remove the
resources listed above, so review native confirmation and cleanup responses
before continuing.

The token is shown once and expires 30 days after issuance. Copy it to the
client's secret store. To rotate it, issue a replacement, verify discovery
with the replacement, then revoke the old token. Revoke a token immediately if
it may have leaked. If revocation fails, retry from the token's row.

## Connect a client

Set the origin and token in the client's environment. Do not put the token in
a URL, task description, prompt, or source file.

```bash
export KANDEV_REMOTE_URL="https://kandev.example.com"
export KANDEV_AGENT_TOKEN="kandev_agent_..."
```

The API base is `$KANDEV_REMOTE_URL/api/v1/external`. Start with rights and
workspace discovery:

```bash
curl -sS -H "Authorization: Bearer $KANDEV_AGENT_TOKEN" \
  "$KANDEV_REMOTE_URL/api/v1/external/capabilities"

curl -sS -H "Authorization: Bearer $KANDEV_AGENT_TOKEN" \
  "$KANDEV_REMOTE_URL/api/v1/external/workspaces"
```

Follow `next_cursor` when the response is paginated. Then read task options:

```bash
curl -sS -H "Authorization: Bearer $KANDEV_AGENT_TOKEN" \
  "$KANDEV_REMOTE_URL/api/v1/external/workspaces/$WORKSPACE_ID/task-options"
```

The `capabilities` operation list is current when read. Kandev rechecks the
token grant and account permission for every later operation. An inaccessible
resource returns the same `404` as an unknown resource.

## Submit a task

Use `external_id` as a stable caller-supplied ID for one unit of work. For a
new task, provide a title and either a Kanban `workflow_id` or an Office
`project_id`. Use `repository_ids` only for Kanban.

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

Task creation can trigger configured workflow automation. To request an
explicit Kanban launch, send `start_agent: true`, an eligible
`agent_profile_id`, and a non-empty `description`. The description becomes the
initial prompt. A `create_and_start` token can request this launch. Under
Manage Kandev, both `tasks` and `sessions` grants are required.

A retry with the same `external_id` returns the existing task with
`deduplicated: true`. `creation_complete: false` means Kandev accepted the task
while synchronous setup was still running. Read the task after this response.
Keep the same ID for another retry.

## Manage resources

The OpenAPI contract is available in
[the external API schema](https://github.com/kdlbs/kandev/blob/main/apps/backend/internal/externalagent/apiv1/openapi.yaml).
The release-matched portable skill lists all request fields and retry rules.
The main operation groups are:

| Resource | Operations |
| --- | --- |
| Workspaces | Create, read, update, and delete workspaces. Workspace deletion uses the current name and native cleanup. |
| Workflows and steps | List, create, update, reorder, and delete workflows and steps. Execution changes need `configure_execution`, and deletes need `delete`. |
| Tasks | List active or archived tasks, read, edit, move, transfer, archive, restore, preflight deletion, and delete. |
| Sessions | List sessions, request start or resume, send follow-up messages, read message receipts, and stop a turn. |
| Questions | List pending ordinary clarification bundles and answer or reject a bundle. |
| Agent profiles | Discover global agents, manage global profiles, and manage Office profiles in reachable workspaces. |

Transfer requires `idempotency_key`, expected source placement, and a
destination. Reuse the same key to recover an uncertain committed transfer
receipt. After a deliberate native rejection, correct the request and use a
fresh key.

Session messages require the observed `session_incarnation_id` and a stable
`client_message_id`. After a timeout, query the receipt with the same message
ID and incarnation. Identical retries return the recorded result. Changed
content with the same ID conflicts. Stop targets only the active turn
identified by the observed `expected_turn_id` and session incarnation.

When listing questions, follow `next_cursor` even if a page is empty. A task
or session can leave the result set while Kandev builds the page.

Task deletion uses `POST .../delete-preflight` followed by `DELETE` with the
returned ID in `X-Kandev-Task-Delete-Confirmation`. Send the same cleanup
options at commit. A missing preview returns `428`. An expired or stale
preview returns `409`. The delete result reports deleted tasks and any pending
cleanup. If the response is lost, read the task and cleanup result before
requesting another preview.

Workspace and workflow PATCH routes accept optional `expected_updated_at` from
the read response. Re-read and reconcile after a `409`. For other uncertain
writes, read the resource or operation receipt before starting another write.

Workflow step reads omit queue actions for unavailable tasks. A PATCH with
`events` replaces the full list. Any step PATCH returns
`409 workflow_step_events_unavailable` when a stored event targets a missing
or inaccessible task. Kandev preserves the stored step.

## Use the native CLI

Use the native `kandev remote` command to call this API with the same URL and
token. Remote commands run independently of the local backend. Structured
request bodies use JSON files.

```bash
kandev remote capabilities
kandev remote workspaces list
kandev remote agents list
kandev remote task-options --workspace "$WORKSPACE_ID"
kandev remote tasks list --workspace "$WORKSPACE_ID" --archive active
kandev remote tasks create --workspace "$WORKSPACE_ID" \
  --title "Fix the login redirect" --external-id issue-123 \
  --workflow "$WORKFLOW_ID" --repository "$REPOSITORY_ID"
kandev remote tasks transfer --workspace "$WORKSPACE_ID" --id "$TASK_ID" \
  --body-file ./transfer.json
kandev remote sessions message --workspace "$WORKSPACE_ID" \
  --task "$TASK_ID" --session "$SESSION_ID" --body-file ./message.json
kandev remote profiles office list --workspace "$WORKSPACE_ID"
kandev remote openapi
```

Successful HTTP commands print one JSON result to stdout. Request failures
print bounded, credential-free diagnostics to stderr and exit `1`. Usage
errors exit `2`. `kandev remote openapi` prints this release's schema offline.
For Cloudflare Access service auth, set `CF_ACCESS_CLIENT_ID` and
`CF_ACCESS_CLIENT_SECRET` together.

Download `kandev-external-skill.zip` and `kandev-external-openapi.yaml` from
the Stable release matching `kandev --version`. The CLI's offline OpenAPI
output and the published YAML come from the same source schema. For npm
Nightlies, use the commit printed by `kandev --version --json` to fetch the
matching raw skill and OpenAPI files.

## Publish only the external prefix

Point an HTTPS reverse proxy or tunnel at the Kandev backend. Expose only
`/api/v1/external/` and return `404` for every other path on that hostname.
For a locally managed Cloudflare Tunnel, put the specific rule before broader
hostname rules:

```yaml
ingress:
  - hostname: kandev-api.example.com
    path: ^/api/v1/external/
    service: http://127.0.0.1:38429
  - hostname: kandev-api.example.com
    service: http_status:404
  - service: http_status:404
```

Keep the Kandev origin private. If Cloudflare Access is enabled, use a Service
Auth policy. It provides network access. The Kandev token controls workspace
reach and actions. Rotate the service token and Kandev token independently.

## Rate limits and capacity

Apply proxy rate limits to external writes, including task submission and
transfer, session messages, question responses, configuration changes, and
task deletion preflight and commit. If the proxy supports it, limit by the
authenticated client identity. Return `429` with `Retry-After` when possible.
Clients must honor that delay and use the operation's stable retry ID.

Kandev admission also applies. A task or session request can wait for
workflow capacity, Office scheduling, or an available executor. A successful
task request can remain queued before an agent starts. A full session queue
can return `429`.

## Audit and retention

Accepted external mutations are written to backend structured logs with the
token ID, account owner, operation, resource IDs, and result. The event names
include `external_agent.task_management`,
`external_agent.resource_management`, `external_agent.session_management`,
and `external_agent.profile_management`. Events omit raw credentials, request
bodies, prompts, question answers, profile secrets, and local paths.
Use these logs for operator attribution. Kandev exposes no complete
user-facing audit log.

Backend file logs retain up to 256 MiB and a maximum age of three UTC days.
Retention for stdout and stderr is controlled by the service manager,
container runtime, or log platform. See [backend log retention](operations.md#backend-delivery-retention).

## Troubleshooting

| Status or symptom | Check |
| --- | --- |
| `404` on every external request | Authentication is disabled, setup is incomplete, or the proxy path is wrong. |
| `401` | Token is missing, expired, revoked, or copied incorrectly. |
| `403` | The token grant or the owner's current permission is insufficient. |
| Empty workspace list | The owner has no currently reachable workspace in the token scope. |
| `409` | Re-read the resource, check its version, or obtain a fresh delete preview. For transfer, follow the idempotency-key rule. |
| `428` | Obtain a current task-delete preview. |
| `429` | Honor `Retry-After` and reduce request rate. |
| `500` or `503` | Check backend and persistence health. Retry after recovery. |
| Browser HTML response | Route the external prefix to the backend in the proxy. |

Failed credential reads use the existing authentication logs. External
management events omit raw tokens, headers, prompts, and database error text.
