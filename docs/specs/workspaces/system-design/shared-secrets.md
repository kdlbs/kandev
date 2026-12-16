---
status: draft
system: workspaces
requirements:
  - REQ-WORKSPACES-SHARED-SECRETS-001
  - REQ-WORKSPACES-SHARED-SECRETS-002
  - REQ-WORKSPACES-SHARED-SECRETS-003
  - REQ-WORKSPACES-SHARED-SECRETS-004
  - REQ-WORKSPACES-SHARED-SECRETS-005
---

# Shared secrets system design

## Purpose and boundaries

`internal/secrets` owns secret storage, ownership kind, use policy, and the usage record.
`internal/task/service` owns workspace roles through `authz.ResolveWorkspace` and task admission.
The runtime lifecycle owns environment merge. It asks the secrets service for each value.
`internal/automation` owns credential choice projection and Workspace grants.

The [decision record](../../../decisions/2026-11-30-workspace-shared-secrets.md) states the ownership choice.
[Repository secrets](repository-secrets.md) own bindings, merge order, and collision rules. This design does not change them.
[Automation credentials](automation-credentials.md) own creator identity, credential choices, and protected runs.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-WORKSPACES-SHARED-SECRETS-001` | [Data model](#data-model), [Management authority](#management-authority), [API contract](#api-contract), [Web UI](#web-ui) |
| `REQ-WORKSPACES-SHARED-SECRETS-002` | [Use eligibility](#use-eligibility), [Runtime resolution](#runtime-resolution), [Prompt and shell admission](#prompt-and-shell-admission) |
| `REQ-WORKSPACES-SHARED-SECRETS-003` | [Automations](#automations), [Web UI](#web-ui) |
| `REQ-WORKSPACES-SHARED-SECRETS-004` | [Usage record](#usage-record), [Web UI](#web-ui) |
| `REQ-WORKSPACES-SHARED-SECRETS-005` | [MCP delivery extension](#mcp-delivery-extension) |

## Data model

The `secrets` table in `internal/secrets/sqlite_store.go` gains two columns through idempotent `migrate.Apply` steps:

| Column | Values | Default |
| --- | --- | --- |
| `owner_kind` | `user`, `workspace` | `user` |
| `use_policy` | `owner`, `collaborators` | `owner` |

`owner_kind = 'workspace'` requires `scope = 'workspace'` and a non-empty `workspace_id`.
`user_id` keeps the creating account for diagnostics only. It never grants authority on a workspace-owned row.
`use_policy` is meaningful only for workspace-owned rows. Personal rows keep `owner`.
A later organization kind adds a new `owner_kind` value without rewriting existing rows.

`Secret` and `SecretListItem` in `internal/secrets/models.go` gain `OwnerKind` (`owner_kind`) and `UsePolicy` (`use_policy`).
`SecretListItem` also gains `CanManage` for the caller.

A new table `shared_secret_uses` is owned by the same store:

```text
id TEXT PK, secret_id TEXT, workspace_id TEXT, task_id TEXT, session_id TEXT,
automation_run_id TEXT, actor_user_id TEXT, env_key TEXT, grant_authorized BOOLEAN,
used_at TIMESTAMP
INDEX (secret_id, used_at DESC), INDEX (task_id)
```

The `secrets` descriptor in `internal/persistence/requiredstores/catalog.go` adds `shared_secret_uses` to `RequiredTables`.
The `storeconformance` adapter covers both dialects.

## Management authority

Every existing owner-filtered query (`user_id = '' OR ? = '' OR user_id = ?`) adds `owner_kind = 'user'`.
Existing personal paths therefore never read, change, or delete a workspace-owned row, including the creator's.

New store methods filter on `owner_kind = 'workspace' AND workspace_id = ?` and apply no account filter:
`CreateShared`, `GetShared`, `UpdateShared` (name, value, and policy), `DeleteShared`, `RevealShared`, and `ListShared`.
`secrets.Service` calls them only after an injected `SharedSecretAuthority` check.
The backend app wires that check to `task.Service.WorkspaceDecisionByID`:

- Management and reveal of protected rows require `authz.ScopeSecretManage`. Team-managed rows also admit `team.config.manage`; management never bypasses runtime use policy.
- Listing requires `authz.ScopeWorkspaceRead`.

Ownership transfer through `task.Service.TransferWorkspaceOwnership` changes the decision. It needs no secret migration.

`Copy` and `Move` reject a workspace-owned source with `ErrSharedSecretNotTransferable`.
Secret reference and delete-conflict checks treat Shared secrets like Workspace secrets.
`DeleteShared` deletes only the secret row. Its `shared_secret_uses` rows remain so a task that already received the value keeps its admission restriction.
`DeleteWorkspaceSecrets` deletes Shared secrets and their usage rows with their workspace.

With authentication off, the caller is synthetic. `Create` rejects `owner_kind = workspace`, and existing rows keep their behavior.

## API contract

The HTTP routes in `internal/secrets/handlers.go` and the `secrets.*` WebSocket actions stay the same. Their payloads extend:

- `POST /api/v1/secrets` accepts `owner_kind` and `use_policy`. Workspace ownership requires `scope = workspace`.
- `PUT /api/v1/secrets/:id` accepts `use_policy` for a workspace-owned secret. A personal secret rejects it with 400.
- `GET /api/v1/secrets?scope=workspace&workspace_id=...` returns the caller's personal Workspace secrets and every Shared secret in that workspace.
- `GET /api/v1/secrets/:id/uses?workspace_id=...` returns up to 50 usage entries, newest first, with `actor_name`, `task_id`, `task_title`, `env_key`, and `used_at`. It requires `secret.manage`.
- A non-manager request to change a Shared secret returns 403. A caller without workspace read access gets 404.

## Use eligibility

`secrets.Service.SharedSecretUsable(ctx, secret, userID)` returns whether an account can use a Shared secret.
It resolves the account's current `authz.Decision` for `secret.WorkspaceID` through the injected authority:

| Policy | Eligible roles |
| --- | --- |
| `owner` | `authz.WorkspaceRoleOwner` |
| `collaborators` | `authz.WorkspaceRoleOwner`, `authz.WorkspaceRoleMaintainer`, `authz.WorkspaceRoleCollaborator` |

A viewer or a non-member is never eligible. A synthetic or unscoped identity is eligible only when authentication is off.
A failed role lookup denies use. The caller reports the Shared secret as unavailable.

## Runtime resolution

`Manager.resolveEnvironmentDefinition` in `internal/agent/runtime/lifecycle/environment_resolution.go` resolves repository definitions that carry `WorkspaceID`.
Instead of calling `RevealForWorkspace` directly, it calls a new `secrets.RuntimeResolver.ResolveWorkspaceValue(ctx, use, secretID, workspaceID)`. The `use` value carries the task, session, run, and key.

1. If the row is personal, apply the existing `RevealForWorkspace` behavior as the launch account.
2. If the row is workspace-owned, check `SharedSecretUsable` for the launch account in `ctx`.
   An ineligible account gets `runtimeenv.SecretError` with the key and the reason `shared_secret_not_permitted`.
3. Insert the `shared_secret_uses` row, then decrypt and return the value. An insert failure fails the launch before agent start.

The automation launch already restores the creator identity, so the same path serves automations.
Start, resume, retry, and recovery re-resolve the environment, so each one rechecks role and policy.
A process that already received the value keeps it.

## Prompt and shell admission

`task.Service.authorizeAutomationCredentialScope` in `internal/task/service/service_access.go` already runs for task scopes.
For `authz.ScopeSessionPrompt` and `authz.ScopeSessionExec`, a new `authorizeSharedSecretUse(ctx, taskID)` runs after the automation check.

1. Load the task's `shared_secret_uses` rows through the injected `SharedSecretTaskUses` reader and group them by `secret_id`.
2. For each secret that still exists, accept a use recorded with `grant_authorized` for this caller; the existing protected-run check has already confirmed the grant is active.
   Otherwise require `SharedSecretUsable` for the caller.
   A secret that no longer exists denies callers other than the workspace owner.
3. A denial returns `ErrForbidden` with the code `shared_secret_not_permitted`. Read access stays unchanged.

`AuthorizeEnvironmentScope` gains the same call next to `authorizeAutomationCredentialRunUse`, which covers terminal routes.
A task with no usage rows performs one indexed lookup.

## Automations

`backendapp.lifecycleAutomationCredentialValidator.ValidateAutomationCredentials` resolves required repository bindings as the creator through the same `RuntimeResolver`.
It accepts an eligible creator for enabled-save, enablement, and launch, and reports `shared_secret_not_permitted` otherwise.
These checks record no usage. `ResolveWorkspaceValue` takes a `ValidateOnly` flag that skips the insert and returns no value.

`Service.projectRepositoryWorkspaceChoices` in `internal/automation/credential_choices.go` projects a workspace-owned binding as follows:

- When the creator is eligible, the new state is `CredentialChoiceSharedAvailable` (`shared_available`) with `CanGrant = false`.
- When the policy is `owner` and the creator is not the owner, the existing `approval_needed` projection applies. `CanGrant` holds when the viewer has `secret.manage`.

`workspaceSecretOwnedBy` in `internal/automation/workspace_credential_grants.go` accepts a workspace-owned secret of the automation's workspace when the grantor holds `secret.manage`.
A granted Shared secret records its use with the task, run, creator, and environment key before the value is returned to the launch.
Admission honors that grant-authorized record only after the existing protected-run check confirms the grant is still active.
Grant revisions, revocation, and protected-run rules stay unchanged.
Runs that resolve a Shared secret through policy are ordinary runs, not protected runs.
A policy-authorized Shared binding does not restrict a normal-task automation from manual runs; only choices that require the automation-run settings contract do.

## Usage record

The resolver writes the record before it releases the value. A failed write fails closed.
`ListSharedSecretUses(ctx, secretID, workspaceID, limit)` joins task titles in the task store through the backend app adapter, and account names through the users service.
A deleted task appears without a link.
The structured log `shared secret used` records `secret_id`, `task_id`, `session_id`, and `env_key`. It never records a value.

## Web UI

`apps/web/components/settings/secrets-settings.tsx` and `secrets-list-item-row.tsx` own the Workspace secrets page at `app/settings/workspace/[id]/secrets/page.tsx`.

- The owner create form shows **Ownership** (Personal or Shared) when authentication is on. Maintainers create Shared team-managed rows. Owners can opt into `team_managed: true` through the API; the current owner UI defaults to protected rows.
  Shared reveals **Who can use it** with **Workspace owner only** (default) and **Owner and collaborators**.
- Selecting **Owner and collaborators**, at create or edit, opens a confirmation that states the read implication.
  The confirmation opens in a bottom drawer on phones and for coarse pointers. A fine-pointer desktop opens a dialog.
- A Shared row shows the full name, a **Shared** badge, and a policy label. On phones, the labels sit below the name.
  A manager can edit, reveal, view usage, or delete from the row's actions menu.
  Other members see a read-only row. Copy and Move are absent on Shared rows.
- **View usage** opens a dialog on desktop and a full-height drawer on phone. The list shows the account, task link, and relative time.
- `repository-secret-bindings.tsx` labels Shared secrets in its selector.
- `automation-credential-choice-controls.tsx` renders `shared_available` as status text with no action.

`lib/api/domains/secrets-api.ts` adds `owner_kind`, `use_policy`, `can_manage`, and `listSecretUses`.
All copy uses i18next in the `settings` and `automations` namespaces for every supported locale.

## Failure and security notes

The policy grants use, and use exposes the value to the agent and to anyone who can prompt it or open its shell.
Prompt and shell admission therefore uses the same eligibility rule as resolution.
Transcript readers can see values that the agent prints. This matches personal secrets and is excluded by the requirements.
Every eligibility lookup error denies use.

## Verification focus

- Store: an owner filter hides workspace rows from personal paths. Both dialects pass conformance.
- Service: manager, collaborator, and viewer matrix for management and listing. Ownership transfer moves management.
- Resolver: each policy against the owner, collaborator, viewer, and removed member. The usage row is written, and a write failure blocks launch.
- Admission: prompt and exec denial after a policy narrows or a role is lowered. Read access stays.
- Automation: a collaborator creator enables and runs without a grant under `collaborators`. Under `owner`, the grant path works with the workspace as owner.
- E2E: an owner creates a Shared secret and binds it. A collaborator runs a task, and the owner sees the usage entry, on desktop and phone.

## MCP delivery extension

This extension adds MCP delivery to the existing workspace contract for [issue #5728, step 1](https://github.com/kdlbs/kandev/issues/5728#issuecomment-7418025064). The agent system continues to own catalog definitions, effective selection, transport policy, and accepted attachment state. This system owns credential eligibility and historical use. See the [implementation plan](../../../plans/mcp-shared-secrets/plan.md).

### Resolution request and wiring

Retain `MCPSecretBinding {input_name, secret_id}`. Extend the internal `MCPSecretResolver` request with trusted workspace/task/session/run identity, definition/input identity, and validation-only intent. Derive the actor from authenticated or restored execution authority, not request JSON or catalog authorship. Reuse `WorkspaceSecretUse`, with a namespaced `EnvKey` such as `mcp.<definition-id>.<input-name>`; this runtime delivery reuses the existing binding/use tables.

`backendapp/agents.go` creates the MCP resolver before `backendapp/main.go` creates and wires the Shared-aware secrets service. Complete the callback wiring at that existing service-composition boundary, or delegate through the manager's existing `secretRuntimeResolver`. Do not retain the raw-store/unscoped fallback for catalog bindings, create another secrets service, or copy policy into mcpconfig. An unwired authenticated runtime path fails closed. Preserve the existing user-visible-secret restrictions.

Catalog save validates new or changed reference visibility and Shared use eligibility, after management authorization. Changed bindings, recipient changes, and stdio environment changes must satisfy `SharedSecretUsable` for the acting account; a maintainer cannot add or retarget an owner-only binding. Validation reads metadata and policy without revealing values. Same-workspace Shared metadata uses `GetWorkspaceSecret`; Global/personal references keep their existing visibility rules. Preserve an unchanged unavailable reference across unrelated edits so it can be diagnosed or removed. Saving never resolves a value or writes a use. Reject new duplicate destination names, including case-insensitive duplicate HTTP headers, and literal/secret ambiguity; do not invent cross-destination conflicts between an MCP header and a profile environment variable.

### Selection, validation, and delivery

Keep the existing selection snapshot and session exclusions as the sole composition owner. Compose applicable repository/profile/task/session/automation contributions, subtract exclusions, check enabled state, and apply provider/executor policy and runtime-name validation before resolving bindings. Do not enumerate all workspace definitions as a substitute. Validate-only and real delivery share this traversal; validation returns no executable server values and writes no runtime-use rows. Existing personal validation may decrypt internally under the current secrets service contract, but no value crosses the validation boundary.

Resolve each surviving binding through `ResolveWorkspaceValue`. A real Shared-secret delivery supplies the task/session/run/input context, checks current authority, and inserts the existing usage row before returning the value. Personal-secret delivery writes no Shared use row. If later bindings or provider acceptance fail, retain earlier Shared use rows conservatively; those values have crossed the resolver boundary. Do not claim that a use proves provider acceptance or a successful tool connection.

A selected bound-secret failure aborts the operation. Remove both suppression points: `mcpconfig.Resolver.resolveDefinition` converting secret errors to a decision, and `Manager.launchBuildExecutorRequest` logging resolver errors and proceeding to `CreateInstance`. Preserve sanitized failure evidence outside executable server values. All resolver errors, including name collisions and catalog read failures, prevent runtime creation. Disabled, missing-definition, excluded, and unsupported-transport decisions retain their separate existing contracts.

### Actor, lifecycle, and admission

Use the admitted launch actor at initial delivery and the operation actor on interactive reconfiguration. Restore durable execution authority where recovery is autonomous; restore automation creator authority using existing task/executor admission. Never substitute the catalog author, current workspace owner, or last successful caller when authority is absent or denied. Carry `automation_run_id` through retained execution metadata as existing environment resolution does. Reset and restart use existing executor admission to restore the durable session actor before credential preparation. Background status/completion notifications carry no user credential authority: defer their MCP update until the next admitted prompt or process operation, then resolve as that caller. Do not persist or reuse the last selection editor as a credential actor. A prompt preparation failure before provider dispatch is known-unsent: settle an initial durable submission before reporting the correlated lifecycle failure, and preserve unsent classification for ordinary dispatch recovery.

Reuse `prepareExecutionMCP` and the existing prepared operation across supported start/load/resume/reset/reconfiguration paths. It already pairs ephemeral delivery with safe accepted-setup metadata. Preserve process-generation guards, startup/prompt lock ordering, deadlines, capability-based deferral, and caller cancellation. An unsupported live change remains deferred until an actual process start; tests must not treat a same-process acknowledgement as new CLI configuration delivery.

Audit rows make existing `AuthorizeSharedSecretTaskUse` apply to prompts and terminals. Preserve the original prompt/exec action when coordinator permission selection upgrades its scope to `workspace.manage`; the higher scope must not bypass Shared-secret checks. Check authenticated internal/recovery entry paths explicitly instead of relying on identity-less bypasses. Existing transcript access, repository grants, deleted-secret owner exception, and task-wide historical exposure remain unchanged. Removing an MCP selection does not erase exposure.

### Automation preflight

Extend `lifecycleAutomationCredentialValidator.ValidateAutomationCredentials` and its lifecycle request with the automation MCP contribution. Use saved creator authority and the same effective-selection traversal in validation-only mode at enabled-save, enablement, and launch. Before a run exists, use the automation's profile/repository/definition selections; at launch also use the actual target task/session where applicable. Represent the actual target as a typed context containing both task and session IDs; an explicitly empty target suppresses stale saved target pointers when creating a new task. Only reuse-thread validation without a bound target may fall back to the saved continuation task. A normal-task template contributes only when creating a task; existing targets use their own selections. Known continuations and reserved retries include the actual session, including its exclusions and selections. Preserve existing process-bound selection semantics; preflight success is not lasting authorization.

The delivery path rechecks authority and supplies a real run ID. Owner-only MCP secrets do not gain per-automation grants in this phase. Personal profile choices remain keyed to profile inputs and cannot override an MCP input with a matching name. Membership/creator changes between validation and execution must be caught at delivery. Workspace-less legacy/probe paths cannot obtain catalog Shared bindings.

### Management, references, and UI

Apply separate catalog read and management authorizers at the service boundary. Read retains workspace reach; updates and deletes require authority over the persisted row: `secret.manage` for protected definitions, or `team.config.manage` for team-managed definitions. Creation and marketplace installation have no existing row: require workspace reach and either scope, force maintainer-created rows to team management, and default owner-created rows to protected unless the owner explicitly opts in at creation. This includes edits that only change command, URL, transport, or plaintext configuration. Reuse native workspace decisions and authentication-disabled handling. Keep task/session selection authorization separate. Org administrator status does not supply private-workspace reach.

Extend `backendapp.secretReferenceChecker` to enumerate catalog bindings, reuse workspace redaction for inaccessible targets, and include MCP references in normal delete conflicts. Keep usage rows on forced deletion. Update frontend reference presentation for the MCP reference kind.

Reuse `useWorkspaceSecretOptions`, `MCPSecretSelect`, existing settings surfaces, and authoritative workspace decisions. Label Shared ownership and use policy; show definitions read-only without management scope and reject stale direct mutations in the backend. Preserve selected missing references, shared Save ownership, keyboard access, and wrapping/touch geometry. Localize copy in all supported locales. Render safe MCP/input failure reasons without raw store errors, values, full URLs, headers, or arguments. For `failure_code: secret_resolution_failed`, the existing persisted `failure_summary` carries JSON with only `runtime_name` and `input_name`. The UI translates those safe fields; legacy or malformed summaries use the generic localized reason. Other failure codes retain their existing representation. No new settings panel or credential editor is needed.

### Compatibility and verification boundary

Successful existing personal references retain their identity and scope. Two intentional behavior changes apply: catalog mutation requires the persisted definition’s management authority, and an unresolved selected bound credential fails the whole operation instead of silently dropping one MCP. Public docs explain both compatibility changes. The maintainer role adds `team_managed` columns to Shared secrets and MCP definitions; legacy rows default to protected. Runtime delivery adds no further schema, automatic rebind, ownership migration, grant, configuration, or dependency. Older binaries do not enforce the new runtime boundary; downgrade is a loss of enforcement, not an accepted rollout strategy.

The scenario matrix and exact commands in the plan distinguish static source evidence, new regression expectations, isolated rendered/E2E evidence, and conditional Kubernetes verification. Real shared-dev settings and schedules remain untouched by this package.

## Maintainer management extension

[Workspace maintainer authority](../../auth/system-design/workspace-maintainer.md) extends management with an immutable `team_managed` marker. Existing rows remain protected; new maintainer-created Shared secrets and MCP definitions are team-managed. All maintainers manage those rows, while owner-only `secret.manage` remains necessary for protected rows. Runtime `collaborators` use policy includes maintainers; `owner` remains owner-only. This management distinction does not grant new runtime credential eligibility.
