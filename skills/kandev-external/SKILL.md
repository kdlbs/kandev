---
name: kandev-external
description: Use Kandev's external HTTP API to discover delegated access and manage tasks, sessions, workspaces, workflows, agent profiles, execution settings, and workspace MCP definitions.
---

# Kandev external agent

Use this skill when you have an external Kandev token and need to inspect or
manage resources through HTTPS. The token grants a set of workspaces and
actions. The account owner's current permissions also apply on every request.

## Credentials

Read secrets from the environment:

- `KANDEV_REMOTE_URL` is the Kandev origin, for example
  `https://kandev.example.com`.
- `KANDEV_AGENT_TOKEN` is the `kandev_agent_...` bearer token.
- For a Cloudflare Access service-auth hostname, also read
  `CF_ACCESS_CLIENT_ID` and `CF_ACCESS_CLIENT_SECRET`.

Use `<KANDEV_REMOTE_URL>/api/v1/external` as the API base. Send the Kandev token
only in `Authorization: Bearer <KANDEV_AGENT_TOKEN>`. Never print a token, put
it in a URL, or include it in a prompt, transcript, task body, or log.

## Discover rights and targets

1. Read `GET /capabilities` to see the token's grants and effective operations.
2. Read `GET /workspaces` and follow `next_cursor` when present. It lists only
   workspaces currently reachable by the token and account.
3. Read `GET /workspaces/{workspace_id}/task-options` before submitting work.
   Use returned workflow, project, repository, agent, and profile IDs.
4. Re-read the target after a conflict or uncertain write. Discovery is a
   snapshot. Kandev checks current authority on each operation.

Stop if a required target is missing or a request returns `403`. Do not guess
IDs or repeat a denied write. An inaccessible target has the same `404` as a
missing target.

## Choose the token grant

The account owner chooses a workspace scope and access level in
**Settings > Account > API Tokens**:

- `selected` fixes the token to one or more accessible workspace IDs.
- `all_accessible` follows the owner's current workspace access, including
  later access changes.
- `read`, `create`, and `create_and_start` retain their task-discovery and
  submission behavior.
- `manage` requires one or more management grants: `tasks`, `sessions`,
  `workspaces`, or `agent_profiles`.
- `configure_execution` and `delete` are separate opt-ins. They only add
  authority when paired with a relevant base grant.

Use the smallest scope and grant set that supports the request. `tasks` adds
task submission, edits, moves, transfers, archive, and restore. `sessions` adds session
control and ordinary question resolution. `workspaces` adds workspace and
workflow configuration. `agent_profiles` adds global and Office profile
operations. Deletion also requires `delete` for tasks, workspaces, workflows,
workflow steps, and profiles.

`configure_execution` permits changes that affect future execution. An
execution can run commands on the Kandev host when the workspace uses a local
executor. The external API exposes no terminal or file operations. Permanent
deletion can remove tasks or task trees, workspaces, workflows, steps, and
profiles. Read the relevant preview or target before committing.

## Operations

All paths below are relative to `/api/v1/external`.

| Purpose | Operations |
| --- | --- |
| Rights and discovery | `GET /capabilities`, `GET /workspaces`, `GET /workspaces/{workspace_id}/task-options` |
| Workspaces | `POST /workspaces`, `GET`, `PATCH`, or `DELETE /workspaces/{workspace_id}` |
| Workflows | `GET` or `POST /workspaces/{workspace_id}/workflows`, `GET`, `PATCH`, or `DELETE /workspaces/{workspace_id}/workflows/{workflow_id}` |
| Workflow steps | `GET` or `POST /workspaces/{workspace_id}/workflows/{workflow_id}/steps`, `PUT .../steps/reorder`, `GET`, `PATCH`, or `DELETE .../steps/{step_id}` |
| Tasks | `GET` or `POST /workspaces/{workspace_id}/tasks`, `GET`, `PATCH`, or `DELETE .../tasks/{task_id}`, plus `/move`, `/transfer`, `/archive`, `/unarchive`, and `/delete-preflight` |
| Sessions | `GET` or `POST .../tasks/{task_id}/sessions`, plus session `/resume`, `/messages`, `/messages/{client_message_id}`, and `/stop` |
| Questions | `GET /questions` and `POST /workspaces/{workspace_id}/questions/{pending_id}/respond` |
| Global agent profiles | `GET` or `POST /agents/{agent_id}/profiles`, plus `PATCH` or `DELETE /agents/{agent_id}/profiles/{profile_id}` |
| Office profiles | `GET` or `POST /workspaces/{workspace_id}/agents`, plus `PATCH` or `DELETE /workspaces/{workspace_id}/agents/{agent_id}/profiles/{profile_id}` |
| Workspace MCP | `GET` or `POST /workspaces/{workspace_id}/mcp-servers`, plus `GET` or `PATCH /workspaces/{workspace_id}/mcp-servers/{server_id}` |
| MCP selections | `GET` or `PUT /workspaces/{workspace_id}/agent-profiles/{profile_id}/mcp-selections` |

The OpenAPI document describes exact request and response schemas. Unknown
fields are rejected. Structured CLI requests use a JSON `--body-file`, which
preserves explicit `null` for operations that clear nullable fields. Use
`kandev remote agents list` or `GET /agents` for the global agent catalog. Add
`--workspace ID` to the CLI command for the task launch catalog of that workspace.

## Submit a task

Use `GET /workspaces/{workspace_id}/task-options` to select an eligible
workflow or Office project. Keep `external_id` stable for the same unit of
work. For a new task, send `title` and either `workflow_id` or `project_id`.
Use `repository_ids` only for Kanban tasks.

```http
POST /api/v1/external/workspaces/{workspace_id}/tasks
Authorization: Bearer <KANDEV_AGENT_TOKEN>
Content-Type: application/json

{
  "external_id": "issue-123",
  "title": "Fix the login redirect",
  "description": "Reproduce and fix the redirect loop.",
  "workflow_id": "<workflow_id>",
  "repository_ids": ["<repository_id>"]
}
```

Task creation can trigger workflow automation. An explicit Kanban launch uses
`start_agent: true` and an eligible `agent_profile_id`. The `description` is
then the initial prompt. Under `manage`, it requires both `tasks` and
`sessions`. The original access levels require `create_and_start`.

On retry, the same `external_id` returns the existing task with
`deduplicated: true`. Do not invent a new ID for the same work.

## Sessions and questions

Read the task's sessions before acting. Start and resume follow the existing
task and Office admission rules. For resume, message, receipt, and stop, send
the observed `session_incarnation_id`. Stop targets the active turn identified
by the observed `expected_turn_id` and session incarnation.

Give each follow-up a caller-generated `client_message_id`. After a timeout,
read `GET .../messages/{client_message_id}` with the same session incarnation.
Retry the same message with the same ID only if needed. An identical retry
returns the recorded receipt. Changed content with that ID conflicts. Do not
send follow-up text as a question response.

`GET /questions` supports `workspace_id`, `limit`, and `cursor`. Follow
`next_cursor` even when the response has no bundles. Answer or reject the
complete pending bundle with `POST .../respond`. The first accepted
response wins. A repeated response returns the recorded outcome without
claiming or delivering another answer. Question answers and session prompts
are omitted from external mutation audit events.

## Configuration and deletion

Use `expected_updated_at` from a workspace or workflow read when patching if
you need a version fence. On `409`, re-read and reconcile the requested change.
Step edits and reorder use native workflow validation. Read again before
retrying. A step PATCH with `events` replaces the full list. Step reads can
omit actions targeting unavailable tasks. If a step PATCH returns
`workflow_step_events_unavailable`, report the conflict to the user. The
stored step is preserved.

For a task delete, call `POST .../delete-preflight` with the desired cascade,
cleanup, and discard options. Review `confirmation_id`, inspection, and
discard consent. Then send `DELETE .../tasks/{task_id}` with that ID in
`X-Kandev-Task-Delete-Confirmation` and the same cleanup options. A missing
preview returns `428`. An expired, changed, or stale preview returns `409`.
The result reports deleted IDs and any pending cleanup. After a lost response,
read the task and cleanup result before requesting a fresh preview.

Transfers require `idempotency_key`, expected source workspace/workflow/step,
and the selected destination. Reuse the same key to recover an uncertain
committed transfer receipt. After a deliberate native rejection, correct the
request and use a fresh key for a new attempt.

Workspace deletion requires the current name in `confirm_name`. Workflow,
step, and profile deletion also requires the `delete` opt-in. Profile secrets
are not returned. Creating an Office profile with `agent_profile_id` requires
`configure_execution` because it assigns a profile reference.

### Execution settings

Read saved global profile settings with
`GET /agents/{agent_id}/profiles?include_execution=true`. This requires
`agent_profiles` and `configure_execution`. The response adds `execution` with
nonsecret fields, `env_vars`, and the provider source. A basic read without the
query keeps the small summary and never returns execution values.

Each environment entry has one source: `value` for a literal, `secret_id` for a
permitted secret reference, or `workspace_provided` with
`workspace_secret_slot_id` for a workspace input. Literal values are returned
only for unbound entries, including an explicit empty literal. Bindings never
return values. `execution.unavailable` names fields that were hidden because a
saved reference is no longer visible or a legacy value embeds credentials.
Treat those fields as unknown until the owner reconciles them natively.

Create and PATCH accept the same fields. Omit a field to preserve it. An empty
`env_vars` array replaces the list with no entries. Send
`removed_workspace_secret_slot_ids` when removing workspace inputs that are no
longer present. An edit must repeat the stored slot ID for an existing
workspace source. A changed provider destination receives a new slot. Send
`provider_kind`, `provider_base_url`, and either `provider_api_key_secret_id`
or `provider_api_key_workspace_provided` with
`provider_api_key_workspace_slot_id`. `configure_execution` is required even
for an explicit false or null execution field. Nulls, unknown fields, mixed
sources, and invented IDs are rejected before native dispatch.

### Workspace MCP

MCP definitions belong to one workspace. Detailed list and read calls require
`workspaces` and `configure_execution`. Create and PATCH also require current
workspace management authority. A PATCH requires the `revision` from the read. A stale revision returns
`409 mcp_revision_conflict` without returning the concurrent definition.
Re-read and compare before retrying.

Selections belong to one global profile in one workspace. Reads need
`workspaces`, `agent_profiles`, and `configure_execution`. Replacement also
needs current workspace management authority. Use
`PUT /workspaces/{workspace_id}/agent-profiles/{profile_id}/mcp-selections`
with `expected_definition_ids`, including an explicit `[]` for a first
assignment, and the desired `definition_ids`. A changed snapshot returns
`409 mcp_selection_conflict` without writing. Re-read and retry from the new
snapshot. A selection never changes global defaults or another workspace.

Responses expose display fields, enablement, execution mode, transport, typed
connection fields, secret binding references, revisions, and an `unavailable`
list. A secret binding appears only when the account can currently see it.
Invisible bindings are omitted and `secret_bindings` appears in `unavailable`.
Inline headers, environment maps, opaque options, secret values,
credential-bearing URLs, and credential-bearing arguments are rejected on
writes. Legacy definitions with hidden native fields remain readable and mark
those fields in `unavailable`; replacing `connection` then returns
`409 mcp_connection_unavailable` so hidden settings are not erased. Edit other
metadata without `connection`, or use native settings. Revoked access, a
missing grant, a protected definition, a foreign definition, or an unavailable
secret returns an error. An empty catalog is not an error. Saving definitions
or selections creates no tasks, sessions, or schedules.

## Errors and retries

| Status | Meaning and action |
| --- | --- |
| `400` | Fix invalid input or an unknown field. |
| `401` | Token is missing, invalid, expired, or revoked. Replace or rotate it. |
| `403` | Grant or current account permission is insufficient. Stop and ask the owner to change access. |
| `404` | Target is absent or outside token reach. Do not infer hidden IDs. |
| `409` | A resource or native operation changed. Re-read and reconcile. |
| `428` | Obtain the required current task-delete preview. |
| `429` | Respect `Retry-After` and back off before another request. |
| `503` | Retry after the service or persistence lookup recovers. |

For any mutation with an uncertain response, use its ID, receipt, preview, or
resource read before attempting a new operation. Do not retry a rejected write
with the same transfer key after a deliberate native rejection.

## Native CLI

When the native `kandev` binary is installed, it uses the same URL and token:

```bash
kandev remote capabilities
kandev remote workspaces list
kandev remote task-options --workspace "$WORKSPACE_ID"
kandev remote tasks create --workspace "$WORKSPACE_ID" \
  --title "Fix the login redirect" --external-id issue-123 \
  --workflow "$WORKFLOW_ID" --repository "$REPOSITORY_ID"
kandev remote sessions message --workspace "$WORKSPACE_ID" \
  --task "$TASK_ID" --session "$SESSION_ID" --body-file ./message.json
kandev remote profiles list --agent "$AGENT_ID" --include-execution
kandev remote profiles office list --workspace "$WORKSPACE_ID"
kandev remote mcp list --workspace "$WORKSPACE_ID"
kandev remote mcp get --workspace "$WORKSPACE_ID" --id "$SERVER_ID"
kandev remote mcp selections get --workspace "$WORKSPACE_ID" \
  --profile "$PROFILE_ID"
kandev remote mcp selections replace --workspace "$WORKSPACE_ID" \
  --profile "$PROFILE_ID" --body-file ./selections.json
kandev remote openapi
```

Structured edits and answers use typed JSON files. HTTP commands print one
JSON result on success, bounded credential-free diagnostics on failure, and
exit `1` for request failures or `2` for usage errors. `kandev remote openapi`
prints this release's schema offline without credentials or network access.

## Cloudflare Access

For a Cloudflare Access service-auth hostname, send both service-token headers
and the Kandev bearer token on each request:

```http
CF-Access-Client-Id: <service token ID>
CF-Access-Client-Secret: <service token secret>
Authorization: Bearer <KANDEV_AGENT_TOKEN>
```

See [references/api.md](references/api.md) for request schemas and the complete
operation list.
