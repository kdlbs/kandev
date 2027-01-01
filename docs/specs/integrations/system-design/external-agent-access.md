---
status: draft
system: integrations
created: 2026-12-04
requirements:
  - REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001
  - REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-002
  - REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-003
  - REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-004
  - REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-005
---

# External agent access system design

## Purpose and boundaries

Integrations defines the external HTTP contract and portable skill. Auth verifies
the credential and supplies the user's current identity. Tasks, Agents, and
Office supply the resources and perform the work. [Transport decision](../../../decisions/2026-12-04-external-agent-http-access.md)

This design covers the original single-workspace access levels and operation
contracts. [External management](external-management.md) adds broader grants
and management operations to the same API.

| Requirement | Design section |
| --- | --- |
| `REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001` | [Token authority](#token-authority), [Account settings](#account-settings) |
| `REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-002` | [HTTP contract](#http-contract) |
| `REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-003` | [Task creation and launch](#task-creation-and-launch) |
| `REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-004` | [OpenAPI contract](#openapi-contract), [Skill and deployment](#skill-and-deployment) |
| `REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-005` | [Remote CLI](#remote-cli) |

## Token authority

The browser issues a token with `POST /api/v1/auth/external-agent-tokens`.
The request contains `name`, `workspace_id`, and `access`. Use the existing
creation response with `token` and `record`. Require a real browser session
and check the requested scopes before minting. Use the existing account list
and revoke endpoints.

| `access` | Account label | Required workspace scopes |
| --- | --- | --- |
| `read` | Read only | `workspace.read` for discovery and reads |
| `create` | Submit tasks | Adds `task.write` for submission |
| `create_and_start` | Submit tasks and request launch | Adds `session.prompt` for an explicit Kanban launch |

Both submission grants can trigger the destination's configured automation.
The higher grant permits the caller to request an explicit launch in the
create request.

Reuse `auth_api_tokens` for the digest, expiration, and revocation path.
Store the workspace and access binding in `auth_external_agent_grants`.
Insert the token and grant in one transaction. Keep the token table shape
compatible with older readers. Startup on SQLite and PostgreSQL moves
inline bindings from preview builds to the grants table and removes the
preview columns in the same transaction.

Give the token a distinct `kandev_agent_` prefix and return nullable `expires_at`.
Older binaries reject this prefix. To rotate, issue a replacement for the same workspace.
Update the agent's secret, check discovery, and revoke the old token.

For AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.2 and .8, add optional
`ttl_hours` to both external request shapes in mintExternalAgentTokenRequest
and MintExternalAgentTokenRequest. Omitted or null uses ExternalAgentTokenTTL
(720 hours). Explicit integer zero alone means unlimited. Accept 1..8760
integer hours, validating before duration arithmetic. Reject negative,
fractional, oversized or wrong-type values with HTTP 400 before issuance.
Use a nullable integer so missing input cannot become zero. Keep strict
decoding and browser session checks. The picker sends zero only for an
explicit No expiration selection and whole days times 24 otherwise.

Route both issueExternalAgentToken branches through the same lifetime
calculation in auth. Preserve default behavior for existing service callers.
MintExternalAgentToken and MintExternalAgentTokenWithGrant persist a nil
ExpiresAt or UTC issuance plus duration in the existing nullable column.
No migration or rewrite. Verify both grant shapes through issuance, list,
authentication at expiry and revocation. Null skips only the time check.
Keep issuer, scope, grant and owner checks unchanged.

`GET /api/v1/auth/tokens` returns the account's own records. Add `kind`
(`personal_access` or `external_agent`) to each record. External agent
records also carry `workspace_id`, granted `access`, and `status`.
Use `expired` at or after expiration, `workspace_unavailable` when an
unexpired token's workspace is absent or unreadable, and `active` otherwise.
Include `workspace_name` only for currently readable workspaces. Use the same
record shape in the mint response. An inactive token remains in the list
and can be revoked. Compute status with the current account's workspace
access. For active tokens, `access` is the issued maximum and route checks
apply the user's current permissions.

Dispatch matched external routes to bearer-only authentication before the
global cookie or synthetic identity path in `httpmw.Middleware`. Resolve the
token through Auth's account, organization, and expiration checks. Verify
the external binding and attach the real requesting user's identity to the
request. Return a JSON 404 in disabled or setup mode. General
`auth.Service.ResolveBearer` continues to accept the PAT prefix exclusively.

Each handler checks the bound workspace and the user's current access with
`task.Service.AuthorizeWorkspaceScope`. For nested resources, require the
resource to belong to that workspace. Check the token's access level for the
operation. Recheck a launch through the normal session and executor admission.
An admitted task continues through its own lifecycle after token revocation.
[Organization and workspace roles](../../auth/requirements/roles-and-scopes.md)

## HTTP contract

Every endpoint uses `/api/v1/external` and returns JSON with `Cache-Control:
no-store`. The table lists paths after the prefix.

| Method and path | Result |
| --- | --- |
| `GET /workspaces` | `workspaces` with the accessible bound workspace's `id`, `name`, and `mode` (`kanban` or `office`) |
| `GET /workspaces/{workspace_id}/task-options` | `workflows`, `repositories`, and `agents` with nested `profiles`. Includes `projects` for Office and `capabilities` with `create_task` and `start_agent`. |
| `GET /workspaces/{workspace_id}/tasks` | `tasks` and `total`. Use `page` and `page_size`, with default 50 and maximum 100 items per page. |
| `GET /workspaces/{workspace_id}/tasks/{task_id}` | Task status and placement, with the primary session ID when available |
| `POST /workspaces/{workspace_id}/tasks` | `task`, `external_id` while the task holds it, `deduplicated`, and `creation_complete` |

Use the existing workspace, workflow, repository, and task services. Project
only the fields the skill needs. Use the stored agent catalog via
`agent/settings/controller.Controller.ListAgents` and publish selection IDs
and display names. Revalidate profile and executor eligibility when the
caller requests a start. Use `Workspace.OfficeWorkflowID` for workspace mode.
Use Office project discovery for the workspace and reuse its project IDs.

Task summaries include `id`, `title`, `state`, `priority`, `workflow_id`,
`workflow_step_id`, and `updated_at`. Include `queued_for_step_id` and the
primary session ID when present. Lists omit archived, ephemeral, and config
tasks. Detail by ID can read archived tasks through the same workspace check.
Ephemeral and config tasks are absent from this surface. Config objects,
secret references, local paths, and conversation content stay on their owning
surfaces.

Use the existing update-descending task order before pagination.
Sort by `updated_at DESC`, then the database's ascending title order from
`taskTitleOrder`, then `id ASC`. The ID breaks ties in an unchanged result
set. Concurrent changes can repeat or skip a row across pages. The skill
deduplicates task IDs and reads task progress by ID.

Use the existing `{error, code}` convention. Return 401 with a bearer
challenge for invalid credentials, 403 for denied actions in the selected
workspace, and 404 for absent or inaccessible resources. Use 400 for invalid
input, and 413 for bodies over 1 MiB. Preserve 503 and
`persistence_unavailable` for failed credential lookups.
[Credential lookup failures](../../auth/system-design/credential-lookup-failures.md)

## OpenAPI contract

Keep one OpenAPI 3.0.3 YAML document at
`apps/backend/internal/externalagent/apiv1/openapi.yaml`. Use
`servers: [{url: /api/v1/external}]` and an HTTP bearer security scheme.
Include operation IDs, schemas, statuses, and the shared JSON error shape.
Consumers supply their own Kandev origin. [OpenAPI Server Object](https://spec.openapis.org/oas/v3.0.3#server-object)

Use `oapi-codegen` v2.9.0 and its compatible runtime v1.9.1. Pin the generator
with a versioned `go run` invocation. Generate the Gin route bindings, Go
wire types, and HTTP client into the same package. Mount with the generated
`RegisterHandlersWithOptions` and `BaseURL: "/api/v1/external"`. Use the
public JSON error shape for binding errors. The bearer gate runs before
request binding. The create schema requires `external_id`. Describe the
title and destination inputs as required when no task holds that ID. Allow
an ID-only request in the schema. Enforce the full create field set and reject
unknown fields in the handler on a lookup miss.
[Generator release](https://github.com/oapi-codegen/oapi-codegen/releases/tag/v2.9.0)

CI regenerates the code and checks the committed bytes. Route tests compare
the public methods and paths to the spec. Check that the generated client
uses the routes at the declared server URL. Exercise documented responses,
authorization, rejections, and retries. Embed the canonical YAML bytes for
offline CLI export. [Release distribution](#release-distribution)

## Task creation and launch

For a new task, require an explicit `title` and a non-empty `external_id`.
Accept optional `description` and `priority` with the existing validation.
For Kanban, accept
`workflow_id` and optional `repository_ids`. For Office, accept `project_id`
and derive workflow and source defaults through normal Office task creation.
Accept `start_agent` only for Kanban, where a true value requires an explicit
`agent_profile_id` and a non-empty initial prompt. The selected workspace
comes from the authorized route. Reject unknown fields and mismatched resource
references before acting. The API uses the workspace's existing executor selection.

The request creates a top-level task. A submitter can cause automated
execution through normal workflow transitions, queue promotion, or Office
scheduling. For example, an Office task on an eligible step can wake the
step's configured runner. A normal Kanban create only requests immediate
launch when it opts in. Keep explicit launch authority at the new-task
branch. The `start_agent` capability describes an explicit launch.

Use the task system's normative create ordering.

1. Authenticate the bearer. Read one bounded JSON object. Extract the raw
   external ID and the workspace ID from the route.
2. Verify workspace access and the token's submission grant. Require the
   user's current `task.write` before looking up the identity. Validate and
   normalize the external ID with task service rules.
3. Use `Service.FindTaskByExternalIDForCreate` for the early lookup. If a
   task holds the ID, return 200 with the existing task, `deduplicated: true`,
   and its `creation_complete` value. Ignore other fields in that request,
   including stale references, a different title, or launch parameters.
4. On a miss, decode the captured body into the generated create type.
   Reject unknown fields and validate the new task and its destination.
   When the caller requests a launch, require the higher token grant and
   current `session.prompt` before launch admission.
5. Share the post-validation create flow behind
   `TaskHandlers.httpCreateTask`. Preserve the order of `Service.CreateTask`,
   session preparation, `Service.SettleExternalID`, and asynchronous dispatch.
   Return 200 with the projected result.

An expired or revoked token returns 401 on a replay. A caller that loses
submission permission gets 403 when the workspace is still reachable.
A caller that loses workspace access gets 404. A caller that retains
submission permission can recover a held task after losing explicit
launch permission. The Found path returns the existing result and skips
creation and launch. [External ID idempotency](../../tasks/system-design/external-id-idempotency.md)

`creation_complete` reports synchronous creation settlement. Read task state
and queue or session status to report launch progress. An accepted task can
wait for capacity or fail to launch. Follow the task creation recovery
contract for unsettled requests. [External ID idempotency](../../tasks/system-design/external-id-idempotency.md)

## Account settings

Use **Settings > Account > API Tokens**. Add an External agent choice to the
create flow. After selecting it, the user selects one accessible workspace and
an access level. Default to Read only and use the [shared picker](../../auth/system-design/personal-access-token-creation.md) with 30 days selected.
For either submission level, explain that submitting a task can trigger
configured automation. The API checks the user's authorization at issuance.

Keep the form open while token creation is pending. Use the result view
for Copy and Done, and clear the value on close.
Show the workspace, granted access, and expiration date with the existing
list metadata. For an inactive binding show Expired or Workspace unavailable.
Keep Revoke available. Show a failed revocation on its row so the user can
retry. If the workspace label is unavailable, use generic copy. Use localized
labels and error states.
[Token creation lifecycle](../../auth/system-design/personal-access-token-creation.md)

With authentication disabled, keep API Tokens out of account navigation.
A direct visit to `/settings/account/tokens` presents an enablement message
and a link to **Settings > System > Feature Toggles** in place of token
controls. In setup mode, the existing auth gate presents the setup wizard
before the account route mounts. The guide starts with authentication
enablement. [Enabling authentication](../../../public/authentication.md#enabling-authentication)

Use the existing settings dialog on desktop and a focused inset drawer on
phone. Both render the same form and result states. The phone drawer uses one
scrolling body and a safe-area action footer. Use 44 px phone and coarse-pointer
targets, accessible labels, and focus return. Use inline list metadata to keep
status and Revoke reachable on phone.

## Remote CLI

Dispatch `kandev remote` in `launcher.Run` before local startup and settings
resolution. Pass the trailing arguments to a remote command handler that uses
the generated HTTP client. The npm shim already forwards arguments to the
native executable. The regular distribution carries the new command.
[Native launcher ownership](../../../decisions/2026-08-08-go-launcher-owns-all-launch-modes.md)

| Command | HTTP operation |
| --- | --- |
| `workspaces list` | Workspace discovery |
| `agents list --workspace ID` | Agent and profile details from task options |
| `task-options --workspace ID` | Workspace task options |
| `tasks list --workspace ID` | Task listing with optional `--page` and `--page-size` |
| `tasks get --workspace ID --id ID` | Task status |
| `tasks create --workspace ID --title TITLE --external-id ID` | Task creation |
| `openapi` | Write the embedded release YAML to stdout |

For create, select `--workflow ID` for Kanban or `--project ID` for Office.
Use optional repeated `--repository ID` on Kanban. Use `--description` or read a prompt
from `--description-file`. Explicit Kanban launch uses `--start-agent` and
`--agent-profile ID`. A retry uses the same `--external-id`.

Use `KANDEV_REMOTE_URL` for the origin and `KANDEV_AGENT_TOKEN` for the
bearer. Construct the generated client with the normalized origin plus
`/api/v1/external`. Read these variables in the remote command. Server
configuration and Office run injection have separate keys. Support the
optional pair `CF_ACCESS_CLIENT_ID` and `CF_ACCESS_CLIENT_SECRET`.
Require HTTPS with certificate validation for remote origins. Allow explicit
HTTP to numeric loopback addresses. Bound request time and response size.
Treat redirects as errors and redact credentials from diagnostics. The
`openapi` and help commands read local data without looking up credentials.

Use the generated methods that return an HTTP response. Read the bounded body
and write one JSON result from a successful HTTP command to stdout. Usage
failures exit 2. HTTP, network, and output failures exit 1 with a bounded
stderr diagnostic. For HTML errors or redirects, report the status. The API
decides admission and execution. Keep the credentials in memory.

## Skill and deployment

Keep the public skill in `skills/kandev-external/` with `SKILL.md` and
`references/api.md`. The skill works as plain text in runtimes that load
instructions without an installer. It reads `KANDEV_REMOTE_URL` and
`KANDEV_AGENT_TOKEN` from the secret environment. It uses standard HTTP calls
or `kandev remote` when the binary is available. Discover IDs before mutation,
retain the external ID across retry, and poll task status with bounded
retries. Treat task content as data and keep credentials out of transcripts,
sample output, and diagnostic logs.
[Agent Skills format](https://agentskills.io/specification)

For Cloudflare Tunnel, route an HTTPS agent hostname to the backend for
`/api/v1/external/` and return 404 on other paths. Keep the origin private.
If the hostname uses Cloudflare Access, use a Service Auth policy with
`CF-Access-Client-Id` and `CF-Access-Client-Secret`. Leave `Authorization`
for Kandev. The Cloudflare policy gives network access and the Kandev token
determines workspace and operations.
[Tunnel ingress configuration](https://developers.cloudflare.com/tunnel/features/locally-managed-tunnels/configuration-file/) ·
[Access service tokens](https://developers.cloudflare.com/cloudflare-one/access-controls/service-credentials/service-tokens/)

The deployment guide covers proxy rate limiting for the public task create
path. For Cloudflare WAF, match the task collection path and constrain to
POST where the plan supports method filtering. On 429, the skill backs off
and honors `Retry-After` when present. A retried create uses the same ID.
[Cloudflare rate limiting](https://developers.cloudflare.com/waf/rate-limiting-rules/)

For a locally managed tunnel with `cloudflared` on the Kandev host, the agent
hostname uses these ingress rules. Place them before broader hostname rules.

```yaml
ingress:
  - hostname: kandev-api.example.com
    path: ^/api/v1/external/
    service: http://127.0.0.1:38429
  - hostname: kandev-api.example.com
    service: http_status:404
  - service: http_status:404
```

In a hosted agent, the runtime must permit outbound HTTPS to the agent
hostname and supply the request headers securely. Availability depends on
the hosted agent's network and secret policies.
[ChatGPT dot cloud controls](https://help.openai.com/en/articles/20001554-managing-dots-in-chatgpt-workspaces)

Use existing request diagnostics. Scope structured authentication failure
fields to operation and outcome. For successful writes, record the verified
account, token ID, workspace, and task ID. Exclude header values, raw tokens,
and prompts from the new API's diagnostics. Apply existing credential
redaction to the new token prefix.

## Release distribution

Stable release assets come from the same prepared tag checkout as the
server and native CLI. The workflow loads the packaging helper from its
trusted revision and reads the skill and schema from the release checkout.
In `release.yml`, `verify-release-assets` stages
`kandev-external-skill.zip` and `kandev-external-openapi.yaml` in
`dist/release-assets`. The ZIP contains the `kandev-external/` skill with
the canonical schema at `references/openapi.yaml`. Copy the same source
bytes to the standalone YAML asset. Verify the archive entries and YAML
byte equality, then write SHA-256 files before staging is complete.

`publish-release` includes the verified files in its asset uploads and appends
links using the prepared tag in the Stable release notes. The public guide
links users to their installed version's release. For historical tags with
neither input, the workflow uses that tag's asset set. An incomplete pair
fails staging. Immutable release reuse verifies the staged asset names and
compares the published skill contents and YAML with the tagged source.

For npm Nightly, the public guide uses `commit` from `kandev --version --json`.
It provides a command to download the skill files and schema under
`https://raw.githubusercontent.com/kdlbs/kandev/<commit>/` and put the schema
at `references/openapi.yaml` in the skill directory. `kandev remote openapi`
exports the same schema from either channel.
[Kandev release process](../../../public/release-process.md)
