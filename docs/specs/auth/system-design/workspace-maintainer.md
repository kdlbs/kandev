---
status: current
system: auth
requirements:
  - REQ-AUTH-ROLES-AND-SCOPES-002
  - REQ-AUTH-ROLES-AND-SCOPES-003
---

# Workspace maintainer

## Role and scope boundary

`internal/authz` owns role normalization, maxima, scopes, and `CanManageTeamResource`. Organization units preserve the same role order in inherited membership resolution. `workspace.configure` owns ordinary workspace settings and workflow authoring; `team.config.manage` permits team-resource management attempts. Owner-only scopes remain unchanged. This satisfies AC-002.1 and AC-002.3; [automation and workflow sync authority](#automation-and-workflow-sync-authority) covers the collaborator and viewer checks for those two services.

## Resource authority and persistence

Shared secrets, MCP definitions, and workspace integration connections persist immutable `team_managed`, default false. Maintainer creates become team-managed; owners can explicitly opt in at creation. Protected resources remain owner-managed, independent of credential use eligibility. Services authorize the persisted row before changing credentials, connections, destinations, bindings, or related state. Normal MCP creates allocate fresh IDs; migration import alone preserves deterministic identities. [The authority decision](../../../decisions/2026-12-11-workspace-maintainer-management.md) records why this is separate from runtime policy. This satisfies AC-002.2 and AC-002.5.

Profile credential bindings and repository secret-assignment writes remain owner-only. Omitted or identical repository assignments are retained through unrelated edits without resolving unavailable credentials. Non-owner repository deletion checks the absence of bindings at the persistence boundary, sharing admission with binding writers.

Backend-generated workspace integration credential IDs use service ownership in the native encrypted secret store. Direct service reads, rotation, deletion, and copy work across authorized maintainers without changing caller identity. Existing rows work without rekeying or migration. These IDs remain hidden from user secret APIs and unavailable to generic profile or selected-provider credential references; personal provider credentials retain user scoping. Connection services enforce workspace and persisted resource authority before accessing these internal IDs.

Integration copies preflight source and destination authority before writes. Existing provider compensation owns later storage or external failures. Jira fresh-credential saves instead commit the encrypted token and configuration together, including a copied connection’s pending-health reset, in their shared native SQLite/PostgreSQL writer transaction; client assembly uses the existing commit gate. A custom secret store without that atomic capability, or one using a different writer, rejects fresh-credential saves before mutation. Metadata-only saves retain their native path. This does not promise a transaction across independent services.

## Runtime and automation

Shared collaborator-use and selected-workspace Org policies include maintainers. Owner-only and admin-only policies retain their existing meaning. Execution continues to use the attributable caller or automation creator; no substitution of owner identity, new personal grant, or transcript bypass is introduced. Existing slot resolution, exposure recording, executor access, and future admission checks remain native owners. This satisfies AC-002.4.

## Automation and workflow sync authority

The automation and workflow sync services keep their read authorizer and gain a scope authorizer. Both are wired to `task/service.AuthorizeWorkspaceScope`, which returns not-found without read access and `ErrForbidden` when only the scope is missing.

| Operation | Scope |
| --- | --- |
| Automation reads and history | `workspace.read` |
| Automation create, update, delete, enable, disable, manual run, stop, trigger changes, run deletion, webhook secret, credential grants | `task.write` |
| Workflow sync configuration read | `workspace.read` |
| Workflow sync save, delete, manual sync | `workspace.configure` |

Each check runs inside the service before storage or external effects. Manual runs use an authorized service entry point because `FireTrigger` also serves trusted schedulers and webhooks. Handlers map `ErrForbidden` to HTTP 403 or the WebSocket forbidden code. Calls without an identity, or with the synthetic identity, remain unscoped, so schedulers and pollers are unchanged. This satisfies AC-003.1 through AC-003.5.

## Settings and API

Role pickers expose maintainer directly and for units. Server scopes gate authoring and resource `can_manage` gates existing resource mutation; `team_managed` explains who manages it. Native services remain authoritative for HTTP, WebSocket, MCP, generic settings operations, OAuth completion, and copy paths. Desktop and phone reuse existing forms and confirmation surfaces, with protected controls unavailable in both compositions. Open drafts use current authority at dispatch, including queued saves; revocation blocks mutation while preserving draft tracking, Reset, navigation warnings, and Cancel. Failed authority reads are not confirmed resource absence. Revocation clears armed delete confirmations. No new navigation, overlay, or scroll owner is introduced.

## Verification

The implementation plan records actual checks and remaining external evidence. Regressions cover role maxima and assignments, mixed owner-only workspace changes, two maintainers sharing team resources, adjacent protected resources, credential delivery and later revocation, copy and OAuth safeguards, immutable authority, and SQLite upgrade/replay with environment-gated PostgreSQL coverage.
