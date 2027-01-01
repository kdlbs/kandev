---
status: current
system: integrations
created: 2026-12-06
requirements:
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-001
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-002
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-003
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-004
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-005
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-006
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-007
---

# External management system design

## Purpose and ownership

Add management to the existing external HTTP API. Integrations owns the
public operation and grant contract. Auth owns token verification and account
authorization. Each resource owner performs its mutations, including cleanup,
event publication, and recovery. The caller supplies an origin and a bearer
token through its own environment.
[Delegation decision](../../../decisions/2026-12-06-external-management-delegation.md)

| Requirement | Design section |
| --- | --- |
| `REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-001` | [Grant model](#grant-model), [Request authorization](#request-authorization), [Account settings](#account-settings) |
| `REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-002` | [Task management](#task-management) |
| `REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-003` | [Sessions and questions](#sessions-and-questions) |
| `REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-004` | [Workspace and workflow configuration](#workspace-and-workflow-configuration), [Execution configuration](#execution-configuration) |
| `REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-005` | [Agent profiles](#agent-profiles), [Execution configuration](#execution-configuration) |
| `REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-006` | [HTTP and clients](#http-and-clients) |
| `REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-007` | [Shared execution settings](#shared-execution-settings) |

## Grant model

Reuse `POST /api/v1/auth/external-agent-tokens` from a signed-in browser
session. The existing `{name, workspace_id, access}` request continues to
issue the original grant. An extended request has `name`, `workspace_scope`,
`access`, and, for `manage`, a non-empty `management_grants` array.
Require exactly one workspace representation per request.

| Field | Contract |
| --- | --- |
| `workspace_scope` | Object with `mode` and optional `workspace_ids`. Mode `selected` requires one or more distinct IDs. Mode `all_accessible` carries no IDs. |
| `access` | `read`, `create`, `create_and_start`, or `manage`. The first three retain their original action rules. |
| `management_grants` | A set of `tasks`, `sessions`, `workspaces`, `agent_profiles`, `configure_execution`, and `delete`. Manage Kandev starts with the available grants from the first four. The last two are separate opt-ins. |

All grants include the original discovery and task status reads in permitted
workspaces. The `tasks` management grant adds submission, edit, move,
transfer, archive, and restore. The `sessions` grant adds session
and clarification operations. A create request with explicit launch needs
both tasks and sessions under `manage` and follows the original
Kanban launch contract. The `workspaces` grant adds workspace and workflow
configuration. The `agent_profiles` grant covers the profile operations
below. New operation families require an explicit grant decision.

The `configure_execution` grant permits execution settings changes in
addition to the corresponding `workspaces` or `agent_profiles` grant.
The `delete` grant also requires the applicable `tasks`, `workspaces`,
or `agent_profiles` grant. It covers task delete previews and commits,
workspace deletion, workflow and step deletion, and profile deletion.
Deleting one of the workspaces in an explicit selection is allowed
with `workspaces`, `delete`, and current workspace management authority.
Native confirmation and cleanup rules apply.

At issuance, verify read access to every explicit workspace ID. For ordinary
submit levels, require their current write and prompt scopes on at least one
eligible workspace. For management, a workspace can contribute different
permissions from another workspace. Verify each selected family can operate
in at least one eligible workspace or as an authorized organization-level
operation. The workspace family can use the native create-workspace policy
when the user selects all workspaces. An account with organization
configuration authority can issue that profile grant before it has any
workspace. The form describes this per-resource behavior. Recheck all
permissions on use.

Require at least one base management grant. Reject either opt-in when its
required base grant is absent. Apply the same role and target checks on
every use of the opt-in.

Store single-workspace and extended grants in `auth_external_agent_grants`, keyed by
`auth_api_tokens.id` and deleted with its token. Store the mode, access,
selected IDs, and management grants as validated values with JSON arrays
for the two sets. Preserve the original single-workspace response shape
with a stored mode that resolves to one selected workspace. Insert the
digest row and grant in one transaction. Preserve the original
`auth_api_tokens` schema so older binaries can read personal tokens with
`SELECT *`. Move inline bindings from preview builds before removing the
two preview columns in the same transaction. Keep malformed or conflicting
credentials unusable. Test preview migration and previous-release token
reads on SQLite and PostgreSQL.

Continue using the `kandev_agent_` prefix, digest storage, [external token expiration](external-agent-access.md),
one-time secret response, and account-owned revoke route. For rotation,
mint a replacement with the desired grant, verify it in the client, and
revoke the old token. Extend the account record with `workspace_scope`,
issued `management_grants`, currently visible names for selected workspaces,
and `can_manage` for management tokens. Set `can_manage` when the grant
and live authorization permit at least one management mutation, including
an available account-level operation. Use the same evaluation for discovery.
An active token can retain read access with `can_manage: false`. An
expired token still appears in the list. An extended token with absent or
unreadable selected IDs shows their unavailable count. Keep the existing
response fields for original grants. Transient lookup errors use the
existing error path and carry no inaccessible names.

## Request authorization

Extend `authn.ExternalAgentBinding` with the normalized grant and make it
available in the authenticated request context. Resolve it only inside the
external route group, through `auth.Service.ResolveExternalAgentToken`.
Treat the caller as the account that owns the credential. Account and
organization status and workspace reach come from current authorization.
The path, request body, token label, and HTTP client cannot choose an
identity or organization.

At each operation, check the issued grant and the application's native
scopes. Use `task.Service.AuthorizeWorkspaceScope` and related resource
authorization for workspace operations. Use the existing organization
scope registry for organization operations. Check the current account at
issuance and bearer validation. An instance operator needs a tenant
membership. The tenant role and workspace permissions supply the authority.

On a workspace-qualified route, resolve the stored resource before
calling the mutation. Check the task's stored workspace, the session's
owning task, the step's owning workflow, and the Office profile's
owning workspace. Compare the stored workspace with the path workspace
and the token's reach. For nested results, verify the stored parent ID
as well. Return the same 404 for a mismatch as for an absent result.
Transfer checks canonical source and destination ownership and scope.
On the global profile route, require an installation-wide profile
belonging to the path agent.

Carry the grant and real identity through the owning service's mutation
and cleanup contexts. Apply existing version and membership fences at
the authoritative write so a move or concurrent ownership change
cannot extend the operation beyond its grant.
[Roles and scopes](../../auth/requirements/roles-and-scopes.md)

Filter cross-workspace results to the intersection of the granted set and
the account's visible workspaces before paging, counting, or projecting.
Use original 401, 403, 404, and lookup-unavailable semantics. Inaccessible
targets share the same 404 shape as missing targets. A caller that can
reach the resource receives 403 when its grant or action scope is absent.
Any policy lookup failure stops the request before mutation.

Record one structured admission or mutation event with the account ID,
token ID, operation, resource IDs, and result. Use the existing external
task creation logging pattern. Allowlist the emitted fields and apply
`securityutil.Sanitize` or `securityutil.SanitizeError` to any variable
diagnostic text. Omit raw bearer values, question answers, prompts,
profile secrets, request bodies, and local paths. A retry that reads a
recorded result does not repeat the mutation event.

The backend logs are the attribution source. File logging follows the
configured rotation and retention. For stdout or stderr, retention is
provided by the deployment's log sink. Attribution is available for the
period covered by the retained logs.

## Execution configuration

The opt-in controls changes to the execution policy used by later runs.
Admitting tasks, sending prompts, and starting eligible sessions can
already run agents under the configured policy. When Kandev uses a local
executor, that execution can run commands on the Kandev host.

Use explicit request field allowlists in the external adapters. A basic
configuration update can change descriptive fields and supported model
selection with native validation. A basic create uses native defaults for
execution settings. Basic edits preserve existing execution settings.
Require `configure_execution` for input that sets runtime flags,
passthrough, command prefix, permission mode or approval behavior,
environment or secret bindings, tool or MCP selection, provider routing,
or executor and environment bindings. Also require it for workflow
prompts, step order or start policy, agent selection, automation actions,
and any template choice that sets those fields.

Separate public schemas and mapping checks from the full native DTO.
Reject unknown fields and unauthorized settings before mutation, including
explicitly empty, false, or null values. Check related profiles and
executors with their native access and eligibility rules. Use the owning
service's partial update or merge under its mutation fence so concurrent
basic edits preserve the current execution settings. The opt-in permits
configured execution changes through these operations. Direct terminal
and file access follow their existing contracts.

## HTTP and clients

Use the existing OpenAPI 3.0.3 document at
`apps/backend/internal/externalagent/apiv1/openapi.yaml` and mount under
`/api/v1/external`. Route the generated interface to thin domain adapters
in `backendapp`; existing task handlers continue to own task request
handling. Use capabilities that correspond to real operations. Include
the status and retry contract for each route. Use the existing bounded
JSON parsing and `{error, code}` convention. Return the native conflict,
precondition, or unavailable code with a projected public body. Keep
credential verification ahead of request binding.
[Original OpenAPI contract](external-agent-access.md#openapi-contract)

Add `GET /capabilities` for the caller's issued grants and effective
account-level operations, including permitted organization operations.
Extend `GET /workspaces` with optional effective workspace operations.
Use public operation IDs and distinguish writes from reads. When a role
change removes every management write, return an empty effective write
set even if read permissions remain. A paginated
workspace list accepts `limit` and `cursor` and returns an optional
`next_cursor`, ordered by workspace ID. Use the authorization service's
membership projection and report failed membership reads. Preserve the
original singleton response shape for existing callers. Treat discovery as
an observation and check permissions again on every operation.

Generate the Gin bindings, wire types, and Go client from the same
document. Add management subcommands to `kandev remote` using the existing
origin, token, optional Cloudflare headers, JSON output, and diagnostics.
Use JSON files for structured edits and question responses. A client
without the CLI can send the same requests over HTTPS. Keep the portable
skill as the entry point and describe operation discovery, target
selection, preflight, and replay for each family. The existing release
packager takes the schema and skill from the same revision. Exercise both
the generic HTTP and CLI paths against representative operations.
[Release distribution](external-agent-access.md#release-distribution)

Use the deployment proxy for rate limits. Extend the public guide's
existing rate-limit section to cover management writes, including delete
preflight and commit. Where the proxy supports it, limit per authenticated
client identity. A client handles a proxy's `429` and `Retry-After` using
the operation's retry contract.
[External access rate limits](../../../public/external-agent-access.md#rate-limits-and-capacity)

## Task management

Keep the existing create flow and workspace-local external ID semantics.
Add `archive=active|archived|all` to the task list for task managers.
Keep `page` and `page_size` with the native task order so both original
and management clients can use the same list. Tasks can change pages
when their update time or archive state changes. Clients deduplicate
IDs across pages and re-read a task before acting on it. Workspace and
question discovery use cursors over their respective stable order keys.
Use the following operations relative to
`/workspaces/{workspace_id}/tasks/{task_id}`.

| Operation | Owning flow |
| --- | --- |
| `PATCH /` | Task updates and native edit version checks. |
| `POST /move`, `POST /transfer` | Existing move and placement services. A transfer checks both workspaces and the destination workflow or project. |
| `POST /archive`, `POST /unarchive` | Native task or Office tree lifecycle. Keep the normal stop, promotion, and event paths. |
| `POST /delete-preflight`, `DELETE /` | Task grant and `delete`. Use the native task-tree preview and deletion with the exact cleanup options and preview ticket. |

For deletion, use `TaskDeletePreflightWithOptions`,
`WithTaskDeleteConfirmationOptions`, and
`taskservice.HandoffService.DeleteTaskTreeWithOptions`.
Bind the external preview to the issuing credential for use on the external
surface. Preserve the native binding to account, root, options, effective
tree, and row versions. Accept `X-Kandev-Task-Delete-Confirmation` and the
same typed cleanup options at commit. A missing preview requires 428.
An expired, mismatched, or stale preview returns 409. Preserve the
native protections on local changes. Project the committed deletion result
and native pending cleanup flags when the service provides them. After a
lost response, read the task before asking for a new preview and use a
recorded cleanup result to report cleanup progress. Keep the authenticated
context during bounded cleanup.
[Task creation idempotency](../../tasks/system-design/external-id-idempotency.md)

## Sessions and questions

List sessions under the task path. Expose a start operation on a task and
resume, messages, message receipt, and stop operations under
`/workspaces/{workspace_id}/tasks/{task_id}/sessions/{session_id}`.
Check each session's task relationship. Use the orchestrator's launch
admission and normal Office scheduler paths where applicable.
`session.prompt` gates start, resume, and follow-up. `session.control`
gates stop and any interrupting message delivery.

Reuse `orchestrator.Service.SendExternalUserFollowUp` and the existing
external message admission contract for a caller-supplied
`client_message_id`. Resolve the task, session, and incarnation under
the grant before using the receipt. An identical retry observes the
original result. Changed content under the same ID conflicts. Report
whether follow-up work was admitted, deferred, or already recorded.
Keep stop tied to the observed session and the native stale-target rules.
[External task conversation](external-mcp-task-conversation.md)

Add `GET /questions` with optional `workspace_id`, `limit`, and
`cursor`. Reuse the pending clarification query and projection behind
External MCP, including its cursor order. Include the qualifying
workspace ID, task ID, session ID, pending bundle ID, questions, option
IDs, and context. Filter by grant and current read permission before
paging. Skip a bundle if its task or session becomes unavailable to the
caller during projection. Use the last scanned row for the next cursor.
Mark whether the account can answer in the workspace.

Add `POST /workspaces/{workspace_id}/questions/{pending_id}/respond`
for a complete set of answers or one rejection. Resolve the owning
task and session through `clarification.Resolver` and require that
workspace and `session.prompt` in the same resolution admission.
Share the single-winner claim and delivery path with the UI and External
MCP. Return the recorded winner to a valid racing or repeated caller
and 409 for a bundle that closed without an answer. Ordinary clarification
resolution uses the existing parent-question and provider permission
boundaries.
[External question resolution](../requirements/external-question-answering.md)

## Workspace and workflow configuration

Use `task.Service.CreateWorkspace`, `UpdateWorkspace`, and
`DeleteWorkspaceWithConfirmName` behind workspace create, read, patch, and
delete operations. Workspace creation needs the all-workspaces grant and
the native creation policy. Identity supplies owner and organization.
Deletion additionally needs `delete` and `workspace.manage` in the
target workspace. Use its current name and the native cleanup lifecycle.
Use `configure_execution` for default agent, executor, or environment
changes.

Expose workflow list and create under `/workspaces/{workspace_id}/workflows`.
Read, edit, and delete by workflow ID under that path.
`task.Service.CreateWorkflow` enforces `repository.manage`. Its
`UpdateWorkflow` and `DeleteWorkflow` use `authorizeWorkflowAction` with
`CollaborationControl` to enforce `workspace.configure`. For step writes,
the external adapter calls `task.Service.AuthorizeWorkspaceScope` with
`authz.ScopeWorkspaceConfigure` on the workflow's stored workspace before
using the workflow controller. Keep the controller's validation,
executor admission, and system-workflow protections. Require `delete`
for workflow and step deletion and `configure_execution` for the
execution settings described above.

Step reads omit queue actions targeting a task that has been deleted or is
outside the caller's current access. Step edits require every stored task
target to be available. Event replacements also validate the submitted
task targets. Return `409 workflow_step_events_unavailable` when the stored
events include an unavailable target. Carry the version read during the
visibility check into the native step write fence. A concurrent step
edit returns a version conflict.

Return `updated_at` on workspace and workflow reads and accept optional
`expected_updated_at` on their PATCH routes. Map it to
`UpdateWorkspaceRequest.ExpectedUpdatedAt` and
`UpdateWorkflowRequest.ExpectedUpdatedAt`. The native repository paths
`UpdateWorkspaceFields` and `UpdateWorkflowIfUnchanged` perform the
write-time check. Map `ErrTaskVersionConflict` to 409. Step edits and
reorders use the normal workflow validation and notifications, with the
last accepted write determining the values it sets. Preserve fields
outside an edit under the existing step write fence or a partial
update.

## Agent profiles

Expose global agent discovery and profile CRUD through `/agents` and
`/agents/{agent_id}/profiles`. The external adapter checks the
`agent_profiles` grant and explicitly calls the organization scope check
for `authz.ScopeOrgConfigManage` before invoking the controller. The
ordinary agent settings routes apply this check in Gin middleware. Verify
the stored profile's agent and scope before dispatch. For Office profile
operations, require the workspace reach and native Office authorization.

Use the agent settings controller and Office agent service with current
validation, edit interlock, in-use checks, and notifications. For profile
create and update, enforce the execution configuration field boundary
before mapping to the native DTO. Require `delete` for deletion. Use
an explicit public projection of profile fields and permitted references.
Keep secret values and runtime credentials out of reads, diagnostics,
and write responses.

## Shared execution settings

Use the generated external interface and authenticated request context.
Leave browser interlocks intact. Extend capability discovery with effective
operations. Check resource grants and current authority on every call.
Require `configure_execution` for all new writes and for detailed settings
reads. Keep basic profile projections unchanged for existing callers.

### Global profiles

Extend create and patch in `externalagent/profiles` and the task handler
mapper. Add an opt-in `include_execution=true` to profile listing for
reconciliation. Return the same execution projection on explicit execution
writes. Require `agent_profiles` and organization configuration authority.
Check field presence before decoding defaults, including removal IDs and
false intent. Reject null, unknown fields and mixed sources. Omission
preserves settings. An empty environment list requests replacement with
no entries, subject to the native removal check.

Map `env_vars` by key to a literal, `secret_id` or `workspace_provided`.
Echo `workspace_secret_slot_id` for retained inputs and pass explicit
`removed_workspace_secret_slot_ids` to the controller on replacement.
Expose provider kind, base URL and either the existing direct reference
or workspace intent and `provider_api_key_workspace_slot_id`. Derive read
intent from stored slots. Only accept matching existing IDs on edits.
Delegate to `profile_crud.go` and `profile_slots.go` for exclusive sources,
supported providers, concrete profile restrictions, recipient changes,
private executor checks and edit conflicts. Never transfer an old binding
to a new destination. Keep Office schemas separate.

### Workspace MCP

Under `/workspaces/{workspace_id}` expose these external operations.

- `GET` and `POST /mcp-servers`, plus `GET` and `PATCH /mcp-servers/{server_id}`.
  Require `workspaces` and token reach. Use the same configured
  `mcpconfig.CatalogService` as settings, including team versus protected
  management and secret policy hooks. Derive ownership on create. Map runtime
  and display names, description, enablement, execution mode, transport,
  typed connection fields and input-to-secret bindings. Require
  `expected_revision` on patch and return the committed ID and revision.
- `GET` and `PUT /agent-profiles/{profile_id}/mcp-selections`.
  Require workspace access as above and `agent_profiles`. Validate the
  concrete owner and native selection permission in that workspace.
  Use `SelectionService` with profile scope and direct definition IDs.
  Require `expected_definition_ids` on replacement, including an explicit
  empty array for first assignment. Compare under the native write fence.
  Reject foreign definitions. Return the committed snapshot. Never change
  global defaults or selections in another workspace.

### Projection and recovery

Build allowlisted responses from saved configuration before runtime
resolution. Return literal values only for known nonsecret inputs. Omit
values on bound inputs even if stale text exists. Reject inline credentials
and opaque options on new writes. Treat ambiguous legacy literals, embedded
URL credentials, sensitive headers and unclassified options as unavailable
when safe projection cannot be established. Never serialize native errors,
conflict rows, raw bodies or resolved secrets. Check reference visibility
and native binding eligibility independently. Recheck changed recipients
even when a secret ID is unchanged.

Use explicit forbidden or concealed missing-resource errors per existing
scope rules, unavailable errors for missing dependencies and a per-resource
unavailable state for incomplete projections. Never substitute empty values.
Map stale writes to conflict and require reread before retry. Compare
environment by key, bindings by input and selections as sets, preserving
ordered arguments. Skip unchanged writes. Reconcile one resource at a time
and resume by reading after an uncertain result. Use existing workspace
credential bindings and runtime resolution for subsequent explicit runs.
No new storage, task dispatch or schedule updates are required.

## Account settings

Extend the existing External agent form and row in
`apps/web/components/settings/account/api-tokens.tsx` and
`api-tokens-rows.tsx`. Use the live workspace and account permission data
for the selection UI. The server verifies the grant at issuance.
Default to one workspace and Read only. Selecting a set shows a
multi-select list. Selecting all shows that the set follows account
access. Selecting Manage Kandev selects the base actions available for
that reach. The form explains unavailable actions. Place
Configure agent execution and Permanent deletion below the base actions,
both unchecked. Explain which resources can be deleted and that a local
executor can run commands on the Kandev host. Keep the automation notice
when tasks can be submitted. Show installation-wide profile authority
when it applies. Display expiry, reach, issued grants, and current access
in the account list. Show Read-only access when read rights remain and
`can_manage` is false. Keep the form open during creation. Show issuance
errors next to the footer and failed revocations next to the affected
token. Use the existing secure one-time copy interaction.

Keep the desktop dialog and existing phone inset drawer. Reuse form and
result state, current workspace selectors, and localized copy. The
dialog and drawer have one vertical scroll body and a fixed action footer.
The drawer adds safe-area padding.
Use the existing API Tokens drawer and mobile picker as the interaction
precedents. Scope 44 px hit targets to phone and coarse pointers. Keep
selection, Create, Copy, Done, and Revoke usable with keyboard and touch,
and return focus when the dialog closes.
[Token settings delivery and preview](../../../plans/external-management/plan.md#ascii-ui-preview)
