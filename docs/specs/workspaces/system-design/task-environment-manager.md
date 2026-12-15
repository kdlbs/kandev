---
status: current
system: workspaces
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-001
  - REQ-WORKSPACES-TASK-ENV-MANAGER-002
  - REQ-WORKSPACES-TASK-ENV-MANAGER-003
  - REQ-WORKSPACES-TASK-ENV-MANAGER-004
  - REQ-WORKSPACES-TASK-ENV-MANAGER-005
  - REQ-WORKSPACES-TASK-ENV-MANAGER-006
---

# Task Environment Manager System Design

## Purpose and boundaries

The environment manager is a task panel that composes existing secret,
repository, and profile contracts with one new capability: discovering and
editing env files in the task workspace. It adds one read-only backend check
that reports environment conflicts with the same rules launch uses.

This design uses and does not change:

- Secret CRUD, reveal, references, and Shared ownership from
  [repository secrets](repository-secrets.md) and [shared secrets](shared-secrets.md).
- Repository `secret_bindings` complete-set update semantics.
- Environment resolution in `apps/backend/internal/agent/runtime/environment`.
- Reset Environment (`resetTaskEnvironment`) and its confirmation dialog.
- Workspace file containment in `WorkspaceTracker.resolveSafePath`.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-WORKSPACES-TASK-ENV-MANAGER-001` | [Frontend panel](#frontend-panel), [Conflict check](#conflict-check) |
| `REQ-WORKSPACES-TASK-ENV-MANAGER-002` | [Impact model](#impact-model) |
| `REQ-WORKSPACES-TASK-ENV-MANAGER-003` | [Secret and binding edits](#secret-and-binding-edits) |
| `REQ-WORKSPACES-TASK-ENV-MANAGER-004` | [Apply notice](#apply-notice) |
| `REQ-WORKSPACES-TASK-ENV-MANAGER-005` | [Env file service](#env-file-service), [Promotion](#promotion) |
| `REQ-WORKSPACES-TASK-ENV-MANAGER-006` | [Phone composition](#phone-composition) |

## Components and responsibilities

| Component | Location | Responsibility |
| --- | --- | --- |
| `envfile` parser | `apps/backend/internal/agentctl/envfile/` | Pure dotenv line model: parse, edit, render without disturbing other lines. |
| Env file service | `apps/backend/internal/agentctl/server/process/workspace_env_files.go` | Discover, classify, read, and edit env files under repository roots. |
| agentctl routes | `apps/backend/internal/agentctl/server/api/` | `GET /api/v1/workspace/env-files`, `POST /api/v1/workspace/env-files/edit`. |
| agentctl client | `apps/backend/internal/agent/runtime/agentctl/client_env_files.go` | Typed calls for the two routes. |
| WS handlers | `apps/backend/internal/agent/handlers/workspace_env_file_handlers.go` | `workspace.env_files.list`, `workspace.env_files.edit`, `task.environment.conflicts`. |
| Conflict check | `environment.Conflicts` plus `lifecycle.Manager.TaskEnvironmentConflicts` | Report every conflicting key for the task's executor profile and repository bindings. |
| Panel | `apps/web/components/task/environment/` | Groups, rows, editors, impact text, apply notice, promotion dialog. |
| Source model | `apps/web/components/task/environment/environment-sources-model.ts` | Pure grouping, labels, masking, and impact selection. |
| Panel registration | `apps/web/lib/state/layout-manager/`, `apps/web/lib/state/dockview-extra-panel-actions.ts`, mobile bottom nav | Desktop add-panel entry and phone Panels entry. |

## Data and contracts

### Env file service

Discovery runs per repository root of the task workspace (each repository
tracker root; the workspace root for a single-repository task).

- **Match:** basename `.env` or `.env.<suffix>`.
- **Walk:** depth at most 6 below the repository root. Skip `.git`,
  `node_modules`, `vendor`, `.venv`, `venv`, `dist`, `build`, `target`, `.next`,
  and `__pycache__`. Follow directory symlinks, visiting each resolved
  directory once so link cycles terminate.
- **Limits:** 100 files per task; 256 KiB per file. A file above the size
  limit is listed with `too_large` and no entries. Truncation sets
  `truncated: true`.
- **Classification:** `EvalSymlinks` the full path, resolving linked files and
  linked parent directories.
  - A regular file inside the repository root: `kind: "worktree"`.
  - A regular file anywhere else: `kind: "shared"`, with its canonical
    `link_target`. A link in the worktree is the user's own choice of target.
  - Anything else, including broken links: `kind: "external"`. The service
    returns no content for external files.
- **Tracked:** one `git ls-files -z -- <paths>` per repository root.
- **Scope:** only paths inside a repository worktree are listed or edited;
  other workspace source folders are not scanned. Remote executors receive
  file copies, so their matches are normally `worktree`.
- **Repository identity:** agentctl names files by `repository_name` (empty for
  a single-repository workspace). The web client maps the name to the attached
  repository.

List response (values included; the transport is the authorized session file
channel already used by `workspace.file.get`):

```json
{
  "truncated": false,
  "files": [
    {
      "repository_name": "api",
      "path": ".env",
      "kind": "shared",
      "link_target": "/home/me/src/api/.env",
      "tracked": false,
      "too_large": false,
      "sha256": "…",
      "entries": [
        { "key": "API_URL", "value": "https://…", "line": 3, "editable": true },
        { "key": "CERT", "value": "", "line": 7, "editable": false, "reason": "multiline" }
      ]
    }
  ]
}
```

Edit request. The service rejects the edit when the file's current SHA-256
differs from `expected_sha256`, when its kind differs from `expected_kind`, or
when a shared file's link target differs from `expected_link_target`
(`conflict`). It also rejects a path that is not a discovered `worktree` or
`shared` file (`not_editable`), an invalid key (`invalid_key`), a rename onto a
key the file already defines (`key_exists`), and a result above the file size
limit.

```json
{
  "repository_name": "api",
  "path": ".env",
  "expected_sha256": "…",
  "expected_kind": "shared",
  "expected_link_target": "/home/me/src/api/.env",
  "ops": [
    { "op": "rename", "key": "API_HOST", "new_key": "API_URL" },
    { "op": "set", "key": "API_URL", "value": "https://new" },
    { "op": "remove", "key": "OLD" }
  ]
}
```

`set` replaces the value of the last definition of an existing key in place
and keeps `export` and the original quote style when the new value permits it.
Otherwise it quotes with double quotes. `set` on a new key appends one line
with the file's line ending. `rename` changes the key of every definition in
place and keeps each line's prefix, spacing, quotes, and line ending.
`remove` deletes every definition line of the key. Edits are serialized within
one agentctl process and re-check the hash under that lock. Edits from two
agentctl processes to one shared target are not serialized with each other;
the hash recheck narrows but does not close that window. The service resolves the full
path, including linked parent directories, opens the target's directory as an
`os.Root`, and writes through an exclusively created temporary file and a
rename, preserving the file mode, so a shared symlink stays a symlink. The
response returns the new `sha256` and entries.

Keys use the POSIX identifier rule of repository bindings.

### Conflict check

`environment.Conflicts(definitions []Definition) []*ConflictError` applies the
same selection rules as `Validate` but returns every conflicting key instead of
the first error. `Validate` keeps its behavior.

`Manager.TaskEnvironmentConflicts(ctx, TaskEnvironmentConflictRequest)` takes
the task, workspace, executor profile, agent profile, and optional
`*RepositoryBindingDraft`. It collects executor-profile, agent-profile, and
repository definitions as launch does, replaces one repository's bindings with
the draft when supplied, and returns `Conflicts`. It does not reveal secrets.
The handler reads the session and task through the caller-scoped task service.

WS `task.environment.conflicts` request: `session_id`, optional
`draft: { repository_id, secret_bindings }`. Response:
`{ "conflicts": [{ "key": "NPM_TOKEN", "origins": [{ "kind": "executor_profile" }, { "kind": "repository", "name": "api" }] }] }`.
Origin kinds are `repository`, `executor_profile`, `agent_profile`, or `other`; the web client
localizes them.
No secret IDs or values cross this boundary.

### Frontend source model

`useTaskEnvironmentSources(sessionId)` composes:

| Group | Source | Editable |
| --- | --- | --- |
| Repository bindings | Task repositories from the store; `secret_bindings` from repository data; `repository.updated` events | Yes |
| Workspace secrets | `listSecrets({ scope: "workspace", workspace_id })` | Yes, per existing authorization |
| Env files | `workspace.env_files.list` | `worktree` and `shared` |
| Executor profile | Session executor profile `env_vars` from the settings store | No |
| Agent profile | Session agent profile `env_vars` | No |
| Global secrets | `listSecrets()` | No |

Secret names for bindings resolve from the secrets a binding may reference:
Workspace, Global, and Org secrets usable in the workspace. An ID absent from
all of them renders as a missing reference.

### Impact model

`impactFor(row)` returns one localized statement key and its parameters:

| Row | Statement parameters |
| --- | --- |
| Workspace secret | Referencing bindings from `listSecretReferences(id)`; Shared label and use policy. |
| Repository binding | Repository name; `getRepositoryActiveSessionCountAction(id)`. |
| Worktree env file | None; mentions reset loss. |
| Shared env file | `link_target`. |
| Tracked env file | Adds the commit warning to the kind statement. |

Confirmation is required for Shared secrets and shared env files
(AC-002.3). Binding drafts call the conflict check before save (AC-002.4).

## Control flow

### Secret and binding edits

1. The user edits a row; the editor shows the impact statement.
2. Workspace secret: `createSecret` / `updateSecret` / delete through the
   existing reference check and `SecretsDeleteDialog` conflict view.
3. Binding: the editor builds the repository's complete binding set from the
   latest repository data, runs `task.environment.conflicts` with that draft,
   shows any warning, then calls `updateRepositoryAction(id, { secret_bindings,
   expected_updated_at })` with the `updated_at` of that read. The repository
   PATCH returns 409 with `error_code: repository_version_conflict` when the
   repository changed since, and the editor asks the user to refresh.
4. On success the panel marks the session's apply notice pending.

### Apply notice

A per-session UI slice entry `environmentApplyPending[sessionId] = { taskEnvironmentId }`
records the task environment identity at save time. The notice renders while
the session is active and the current task environment identity equals the
recorded one. Reset creates a new identity, which hides the notice. Dismiss
deletes the entry. **Reset environment** opens `TaskResetEnvConfirmDialog`
through `useTaskEnvironment`; the notice text adds the env file loss warning
before the dialog opens.

### Promotion

Frontend orchestration in `promote-env-entry.ts`:

1. Reject when the repository already binds the key or the binding set is
   invalid.
2. Run `task.environment.conflicts` with the binding added. When the key
   conflicts, stop before any write and require **Promote anyway**.
3. `createSecret({ scope: "workspace", workspace_id, name, value })`.
4. `updateRepositoryAction` with the binding added and `expected_updated_at`.
   On a version conflict, or when a fresh read shows the binding absent, call
   `deleteSecret` for the new secret and report the binding error, a changed
   repository, or a secret the rollback could not delete. When the fresh read
   shows the binding, continue as saved. When the fresh read fails, keep the
   secret and report that the outcome is unconfirmed.
5. When "remove from file" is selected, `workspace.env_files.edit` with
   `remove`. On failure report partial success and keep the secret and
   binding. Removing from a shared file requires confirmation naming the
   link target.
6. Mark the apply notice pending.

## Frontend panel

- Component id and panel id `environment`; title key `task:environmentPanel`.
- Added to `KNOWN_PANEL_IDS`, `REUSABLE_PANEL_IDS`, renderable components, the
  panel title map, and the dockview add-panel menu. It is not structural.
- Panel layout: header with refresh; apply notice; collapsible groups in the
  required order; each group shows a scope badge and its impact statement.
- Rows: key or name, masked value, state badges (missing, conflict, multiline,
  read-only reason), and actions: reveal (secrets only), edit, remove,
  promote (env file entries).
- Reload on document visibility, dockview tab activation, after own
  mutations, and from refresh. Refresh also re-reads Global secrets; a change
  to an attached repository's bindings re-runs the conflict check.
- All copy uses i18next in every supported locale.

## Phone composition

The bottom navigation **Panels** picker gains **Environment**. The panel
renders full height with groups in one column; editors open in the existing
bottom sheet primitive with save and cancel in its footer. The panel content
area is the only vertical scroll owner.

## Failure and recovery

- agentctl unavailable or session not running: the Env files group shows an
  unavailable state; other groups still load.
- Conflict check failure: the panel hides conflict badges and shows a
  non-blocking warning; saves remain allowed.
- Env file `conflict`: the editor offers reload and keeps the user's draft
  value visible until reload.
- Promotion partial failures follow [Promotion](#promotion).
- Repository save failures surface the existing validation messages.

## Persistence

No schema change. Secrets and bindings persist through existing stores. Env
file edits change files on disk only. The apply notice is in-memory UI state.

## Security

- Env file values cross only the authorized session workspace channel used by
  file reads; routine logs record paths and counts, never values.
- The env file service writes only `worktree` and `shared` files reached from
  a repository worktree path. The kind and canonical target are re-resolved at
  edit time and must match the listing, which rejects a link changed after
  listing. Writes go through a handle on the target's directory.
- External targets are never read.
- Secret reveal, edit, and delete keep their existing authorization. Profile
  literal values are masked without a reveal action.
- The conflict response contains keys and origin labels only.

## Observability

agentctl logs discovery counts, truncation, and edit outcomes (path, op count,
result) at debug level. No new metrics.

## Related decisions

None. This design composes existing contracts and adds no new architecture
boundary.
