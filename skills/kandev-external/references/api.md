# Kandev external API reference

Base URL: `<KANDEV_REMOTE_URL>/api/v1/external`

All external routes require `Authorization: Bearer <KANDEV_AGENT_TOKEN>`. The
token is checked against its issued workspace reach and grants. Kandev also
checks the account owner's current permissions on every request. Responses
use `Cache-Control: no-store`. Request JSON is limited to 1 MiB and rejects
unknown fields.

## Token grant

Mint tokens from a signed-in Account API request:

```http
POST /api/v1/auth/external-agent-tokens
```

The legacy body remains `{ "name", "workspace_id", "access" }`. An extended
body uses `workspace_scope` with `mode: "selected"` and non-empty distinct
`workspace_ids`, or `mode: "all_accessible"` without IDs. The `access` value is
`read`, `create`, `create_and_start`, or `manage`. Manage requires a non-empty
`management_grants` list from `tasks`, `sessions`, `workspaces`,
`agent_profiles`, `configure_execution`, and `delete`.

The first four are base grants. `configure_execution` and `delete` are
separate opt-ins and require a matching base grant. The account form shows the
resource coverage and local-executor risk before minting. Both request shapes
accept optional `ttl_hours`: omitted or `null` uses the 30-day default, `0`
means no expiration, and `1` through `8760` sets whole hours. Invalid values
return `400` without issuing a token.

A secret is returned once and can be revoked from the account API Tokens page.
The mint response and token list include nullable `expires_at`; `null` means
no expiration. No-expiration tokens remain revocable and Kandev still checks
the owner's current permissions on every request. Rotate by minting and
verifying a replacement before revoking the old token.

## Discovery

| Method and path | Purpose |
| --- | --- |
| `GET /capabilities` | Issued scope, management grants, and currently effective operations. |
| `GET /workspaces?limit=&cursor=` | Reachable workspaces in stable ID order. May include effective workspace operations and `next_cursor`. |
| `GET /workspaces/{workspace_id}/task-options` | Workflow, project, repository, agent, profile, and task capability choices. |
| `GET /agents` | Installed global agent families for profile discovery. |

Discovery shows current authorization. A later operation can return `403`
after a permission change. Inaccessible resources use the same `404` as
unknown resources.

## Workspace and workflow operations

All paths are relative to the base URL.

| Method | Path | Grant |
| --- | --- | --- |
| `POST` | `/workspaces` | `workspaces`, all-accessible scope, and native create permission |
| `GET`, `PATCH`, `DELETE` | `/workspaces/{workspace_id}` | `workspaces`. Deletion also needs `delete` and current workspace management permission. |
| `GET`, `POST` | `/workspaces/{workspace_id}/workflows` | `workspaces` |
| `GET`, `PATCH`, `DELETE` | `/workspaces/{workspace_id}/workflows/{workflow_id}` | `workspaces`. Execution changes need `configure_execution`. Deletion needs `delete`. |
| `GET`, `POST` | `/workspaces/{workspace_id}/workflows/{workflow_id}/steps` | `workspaces`. Execution changes need `configure_execution`. |
| `PUT` | `/workspaces/{workspace_id}/workflows/{workflow_id}/steps/reorder` | `workspaces` and `configure_execution` |
| `GET`, `PATCH`, `DELETE` | `/workspaces/{workspace_id}/workflows/{workflow_id}/steps/{step_id}` | `workspaces`. Execution changes need `configure_execution`. Deletion needs `delete`. |

Workspace and workflow PATCH bodies accept optional `expected_updated_at` from
the corresponding read. A stale version returns `409`. Step changes keep the
native validation and last-accepted-write behavior.

Workspace deletion uses `confirm_name` with its DELETE body. It follows native
workspace cleanup behavior.

## Task operations

| Method | Path | Grant |
| --- | --- | --- |
| `GET`, `POST` | `/workspaces/{workspace_id}/tasks` | Read or task submission. Under `manage`, submission needs `tasks`. |
| `GET`, `PATCH`, `DELETE` | `/workspaces/{workspace_id}/tasks/{task_id}` | Read or `tasks`. DELETE also needs `delete` and a current preview. |
| `POST` | `/workspaces/{workspace_id}/tasks/{task_id}/move` | `tasks` |
| `POST` | `/workspaces/{workspace_id}/tasks/{task_id}/transfer` | `tasks` and access to source and destination |
| `POST` | `/workspaces/{workspace_id}/tasks/{task_id}/archive` or `/unarchive` | `tasks` |
| `POST` | `/workspaces/{workspace_id}/tasks/{task_id}/delete-preflight` | `tasks` and `delete` |

`GET /workspaces/{workspace_id}/tasks` accepts `page`, `page_size`, and the
management filter `archive=active|archived|all`. Pages can shift as tasks
change. Deduplicate by task ID and re-read a task before acting on it.

Task submission requires `external_id`. A new task also needs `title` and one
of `workflow_id` or `project_id`. `repository_ids` is for Kanban. For an
explicit Kanban launch, send `start_agent: true`, an eligible
`agent_profile_id`, and a non-empty `description`. Under `manage`, the launch
requires both `tasks` and `sessions`.

Keep `external_id` stable when retrying the same task submission. The response
returns the existing task with `deduplicated: true` when that ID already
exists in the workspace.

For `POST .../transfer`, include `idempotency_key`, expected source workspace,
workflow, step, task update time, and destination. Reuse the same key to
recover an uncertain committed transfer receipt. After a deliberate native
rejection, use a fresh key for a corrected attempt.

Task deletion is a two-step operation. First POST the desired cascade and
cleanup options to `.../delete-preflight`. Review the returned
`confirmation_id`, inspection, and discard consent. Then DELETE the task with
that ID in `X-Kandev-Task-Delete-Confirmation` and the same cleanup options.
A missing preview returns `428`. An expired, changed, or stale preview returns
`409`. The result reports deleted task IDs and pending cleanup state. After a
lost response, read the task and cleanup result before requesting a new
preview.

## Sessions and questions

| Method | Path | Grant |
| --- | --- | --- |
| `GET`, `POST` | `/workspaces/{workspace_id}/tasks/{task_id}/sessions` | `sessions`. Start also requires current `session.prompt`. |
| `POST` | `/workspaces/{workspace_id}/tasks/{task_id}/sessions/{session_id}/resume` | `sessions` and current `session.prompt` |
| `POST` | `/workspaces/{workspace_id}/tasks/{task_id}/sessions/{session_id}/messages` | `sessions` and current `session.prompt` |
| `GET` | `/workspaces/{workspace_id}/tasks/{task_id}/sessions/{session_id}/messages/{client_message_id}?session_incarnation_id=` | `sessions` |
| `POST` | `/workspaces/{workspace_id}/tasks/{task_id}/sessions/{session_id}/stop` | `sessions` and current `session.control` |
| `GET /questions?workspace_id=&limit=&cursor=` | List ordinary pending clarification bundles | `sessions` |
| `POST` | `/workspaces/{workspace_id}/questions/{pending_id}/respond` | `sessions` and current `session.prompt` |

For resume, follow-up, receipt, and stop, include the observed
`session_incarnation_id`. Stop targets the active turn identified by the
observed `expected_turn_id` and session incarnation.
Each follow-up needs a caller-supplied `client_message_id`. An identical retry
returns the original result. Changed content under the same ID conflicts.
After a timeout, read its message receipt using the same ID and incarnation.

Question response accepts the complete bundle answer or one rejection. A
single-winner resolver returns the recorded outcome to a racing or repeated
caller. Parent-question protocols are not exposed through this endpoint.
Question answers and prompts are omitted from mutation audit events.

## Agent profiles

| Method | Path | Grant |
| --- | --- | --- |
| `GET`, `POST` | `/agents/{agent_id}/profiles` | `agent_profiles`. Global operations also need current organization configuration authority. `include_execution=true` also needs `configure_execution`. |
| `PATCH`, `DELETE` | `/agents/{agent_id}/profiles/{profile_id}` | `agent_profiles`. Execution changes need `configure_execution`. Deletion needs `delete`. |
| `GET`, `POST` | `/workspaces/{workspace_id}/agents` | `agent_profiles` and Office workspace authority |
| `PATCH`, `DELETE` | `/workspaces/{workspace_id}/agents/{agent_id}/profiles/{profile_id}` | `agent_profiles` and Office workspace authority. Execution changes need `configure_execution`. Deletion needs `delete`. |

Office profile creation accepts `name` and `role`, with optional `icon` and
`agent_profile_id`. Assigning the base profile reference requires
`configure_execution`. Profile secrets and runtime credentials are never
returned.

A global profile read defaults to the basic summary. Add
`include_execution=true` to return the `execution` object. It contains
nonsecret fields and `env_vars`. Each environment entry uses one source:

- `value` for a literal. It is returned only for an unbound entry.
- `secret_id` for a permitted secret reference.
- `workspace_provided: true` with `workspace_secret_slot_id` for a workspace
  input. The server issues the slot on create or a changed destination.

Provider settings use `provider_kind`, `provider_base_url`, and one key
source: `provider_api_key_secret_id`, or
`provider_api_key_workspace_provided` with
`provider_api_key_workspace_slot_id`. Read the workspace variant before an
edit and repeat its slot ID. Omit a field to preserve it. An empty `env_vars`
replaces the list. Add `removed_workspace_secret_slot_ids` when removing
workspace inputs. Nulls, unknown fields, mixed sources, and invented IDs are
rejected. Writes require `configure_execution`, including explicit false or
null execution intent.

An unbound empty literal is returned as `value: ""` for legacy reads; writes
require a nonempty literal or a reference. Bound entries never carry a value.
`execution.unavailable` names references and legacy literal, environment-key,
CLI-flag, command, or URL fields that are concealed because the account cannot
see the reference or the value embeds credentials. Inline credentials are
rejected on writes. A removal-only update without an `env_vars` replacement is
rejected.

## Workspace MCP

| Method | Path | Grant |
| --- | --- | --- |
| `GET` | `/workspaces/{workspace_id}/mcp-servers` | `workspaces`, `configure_execution`, and workspace read access |
| `POST` | `/workspaces/{workspace_id}/mcp-servers` | `workspaces`, `configure_execution`, and current workspace management authority |
| `GET` | `/workspaces/{workspace_id}/mcp-servers/{server_id}` | `workspaces`, `configure_execution`, and workspace read access |
| `PATCH` | `/workspaces/{workspace_id}/mcp-servers/{server_id}` | `workspaces`, `configure_execution`, current workspace management authority, and `expected_revision` |
| `GET` | `/workspaces/{workspace_id}/agent-profiles/{profile_id}/mcp-selections` | `workspaces`, `agent_profiles`, and `configure_execution` |
| `PUT` | `/workspaces/{workspace_id}/agent-profiles/{profile_id}/mcp-selections` | `workspaces`, `agent_profiles`, `configure_execution`, current workspace management authority, and `expected_definition_ids` |

Create and update accept `runtime_name`, `display_name`, `description`,
`enabled`, `execution_mode` (`remote`, `managed_package`, or
`existing_executable`), `transport` (`stdio`, `http`, `sse`, or
`streamable_http`), `connection` typed fields, and `secret_bindings`. Update
also requires `expected_revision`. Responses return the committed `id` and
`revision`. A stale revision returns `409 mcp_revision_conflict` without the
concurrent definition.

A selection replacement is scoped to one global profile in one workspace. Send
the observed `definition_ids` as `expected_definition_ids`, including an
explicit empty array for a first assignment, and the desired `definition_ids`.
A changed snapshot returns `409 mcp_selection_conflict` without writing.
Re-read and retry from the returned snapshot.

Kubernetes blocks MCP transports by default. For a selected `streamable_http`
server, set `"allow_streamable_http": true` in the executor profile's MCP
policy JSON. Preserve any existing restrictions and check that the policy
allows the server name. A saved selection alone does not enable the transport.

Typed connection fields are `command`, `args`, `url`, `package_type`,
`package_name`, `package_version`, `package_registry`,
`package_executable`, `package_runtime_arguments`, and `package_arguments`.
Inline headers, environment maps, opaque options, and secret values are
rejected. Credential-bearing URLs and arguments are rejected on writes. A read
returns `unavailable` for fields that could not be projected safely, including
invisible secret bindings and legacy native connection fields. A connection
PATCH on a definition with hidden native or credential-bearing typed fields
returns `409 mcp_connection_unavailable`. Replacing `secret_bindings` while any
current binding is invisible returns `409 mcp_secret_bindings_unavailable`.
Edit metadata without those fields to avoid erasing hidden settings. Definition saves and selection writes create no tasks,
sessions, or schedules.

## Errors and response control

| Status | Meaning |
| --- | --- |
| `400` | Invalid request or unknown field. |
| `401` | Missing, invalid, expired, or revoked token. |
| `403` | Grant or current account permission denied for a visible resource. |
| `404` | Missing resource or a resource outside token reach. |
| `409` | Version, idempotency, confirmation, or native state conflict. |
| `413` | Request body exceeds 1 MiB. |
| `428` | Current task-delete preview is required. |
| `429` | Native capacity or proxy rate limit. Respect `Retry-After` when supplied. |
| `503` | Authorization or persistence lookup is unavailable. Retry after recovery. |

Errors use `{ "error": "...", "code": "..." }` when a stable code applies.
Do not retry a denied `403` with the same grant. For an uncertain write, read
the operation's resource or receipt before starting another operation.

## Audit and retention

Accepted external mutations are written to backend structured logs with the
issuing identity, token ID, operation, resource IDs, and result. Events omit
raw credentials, request bodies, prompts, question answers, profile secrets,
and local paths. The structured event names include
`external_agent.task_management`, `external_agent.resource_management`,
`external_agent.session_management`, and `external_agent.profile_management`.

The backend file logs retain up to 256 MiB and a maximum age of three UTC days.
Retention for stdout and stderr is controlled by the deployment's log sink.
See [backend log retention](../../../docs/public/operations.md#backend-delivery-retention)
for the installed runtime details.
