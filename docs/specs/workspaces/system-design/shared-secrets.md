---
status: draft
system: workspaces
requirements:
  - REQ-WORKSPACES-SHARED-SECRETS-001
  - REQ-WORKSPACES-SHARED-SECRETS-002
  - REQ-WORKSPACES-SHARED-SECRETS-003
  - REQ-WORKSPACES-SHARED-SECRETS-004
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

- Management and reveal require `authz.ScopeSecretManage`.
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
| `collaborators` | `authz.WorkspaceRoleOwner`, `authz.WorkspaceRoleCollaborator` |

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

- The create form shows **Ownership** (Personal or Shared) only when the workspace decision includes `secret.manage` and authentication is on.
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
