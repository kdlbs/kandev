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
  - REQ-WORKSPACES-TASK-ENV-MANAGER-007
---

# Task Environment Manager System Design

## Purpose and boundaries

The environment manager is a task panel that composes existing secret,
repository, and profile contracts with one new capability: discovering and
editing env files in the task workspace. It adds one read-only backend check
that reports environment conflicts with the same rules launch uses, a
per-session launch record of the user-manageable environment, and a
read-only check that compares that record with the current definitions.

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
| `REQ-WORKSPACES-TASK-ENV-MANAGER-003` | [Secret and binding edits](#secret-and-binding-edits), [Secret change event](#secret-change-event), [Live refresh](#live-refresh) |
| `REQ-WORKSPACES-TASK-ENV-MANAGER-004` | [Launch record](#launch-record), [Reset-needed check](#reset-needed-check), [Apply notice](#apply-notice) |
| `REQ-WORKSPACES-TASK-ENV-MANAGER-005` | [Env file service](#env-file-service), [Git status](#git-status), [Promotion](#promotion) |
| `REQ-WORKSPACES-TASK-ENV-MANAGER-006` | [Phone composition](#phone-composition) |
| `REQ-WORKSPACES-TASK-ENV-MANAGER-007` | [Frontend panel](#frontend-panel) |

## Components and responsibilities

| Component | Location | Responsibility |
| --- | --- | --- |
| `envfile` parser | `apps/backend/internal/agentctl/envfile/` | Pure dotenv line model: parse, edit, render without disturbing other lines. |
| Env file service | `apps/backend/internal/agentctl/server/process/workspace_env_files.go` | Discover, classify, read, and edit env files under repository roots. |
| agentctl routes | `apps/backend/internal/agentctl/server/api/` | `GET /api/v1/workspace/env-files`, `POST /api/v1/workspace/env-files/edit`. |
| agentctl client | `apps/backend/internal/agent/runtime/agentctl/client_env_files.go` | Typed calls for the two routes. |
| WS handlers | `apps/backend/internal/agent/handlers/workspace_env_file_handlers.go`, `task_environment_handlers.go` | `workspace.env_files.list`, `workspace.env_files.edit`, `task.environment.conflicts`, `task.environment.pending`. |
| Conflict check | `environment.Conflicts` plus `lifecycle.Manager.TaskEnvironmentConflicts` | Report every conflicting key for the task's executor profile and repository bindings. |
| Environment fingerprint | `apps/backend/internal/agent/runtime/environment/fingerprint.go` | Pure: select user-manageable definitions per key and digest each key's winning identities. |
| Secret value revision | `secrets.Store.ValueRevisions` | Return a digest of each secret's stored nonce, without decryption. |
| Launch record store | `apps/backend/internal/task/repository/sqlite/session_launch_environment.go` | Persist one launch record per session. |
| Reset-needed check | `lifecycle.Manager.TaskEnvironmentPending` plus WS `task.environment.pending` | Compare the launch record with the current definitions. |
| Panel | `apps/web/components/task/environment/` | Sections, groups, rows, state icons, editors, apply notice, promotion dialog. |
| State hint | `apps/web/components/task/environment/environment-hint.tsx` | One icon with a tooltip on fine pointers and a tap-to-open drawer on coarse pointers. |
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
- **Git status:** see [Git status](#git-status).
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
      "ignore_status": "not_applicable",
      "too_large": false,
      "sha256": "…",
      "target_id": "…",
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
when a shared file's link target differs from `expected_link_target`, or when
the resolved file differs from `expected_target_id` (`conflict`).
`target_id` hashes the resolved path, so a link retargeted inside the
repository conflicts. It also rejects a path that is not a discovered `worktree` or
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
  "expected_target_id": "…",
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

### Git status

Discovery adds `ignore_status` to each file:

- `ignored` or `not_ignored`: a `worktree` file that Git does not track. One
  `git check-ignore -z --stdin --non-matching --verbose` call per repository
  root classifies all such paths; a non-matching line, or a match on a
  negated (`!`) pattern, means `not_ignored`.
- `not_applicable`: a tracked file, or a `shared` or `external` file. A
  symlink commit stores only its path, so a linked file's contents cannot be
  committed through the worktree.
- `unknown`: Git is unavailable or the call failed. The panel shows no Git
  warning. A response from an older agentctl omits the field, which the web
  client reads as `unknown`.

The panel derives the warning from `kind`, `tracked`, and `ignore_status`:
`tracked` shows the tracked warning; `not_ignored` shows the not-ignored
warning (AC-005.8).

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

### Launch record

`environment.Fingerprint(definitions, revisions, salt) LaunchFingerprint`
is pure:

1. Keep definitions whose origin is `executor profile`, `agent profile`, or
   starts with `repository `. Managed origins are excluded: the user cannot
   edit them, and they are recomputed at every launch.
2. Group by key and apply the selection rules of `Resolve` (tier, provider
   literal precedence) to find the winning identity group for each key.
   Conflicting keys record every contributing identity.
3. For each key, build a canonical string from the sorted winning entries
   `origin \x00 identity`, where identity is:
   - `secret:<id>@<value revision>` for a secret reference;
   - `slot:<workspace>:<slot>` for a workspace slot; the secret a slot
     resolves to is not part of the identity;
   - `literal:` plus the literal.
4. Store `HMAC-SHA256(salt, canonical)` per key, hex encoded, in `keys`.
5. Store a second digest per key in `definitions`, built the same way with
   every value revision left out. It changes when a binding target, literal,
   slot, or winning source changes, and not when only a secret's value
   changes. The diff uses it to tell a definition change from a value change
   (AC-004.8).

Before step 1, the definitions pass through the launch's provider policy
(`ProviderPolicy`), which mirrors the provider-credential filter
`strictEnvironmentDefinitions` applies: `agent_literals_first` for a managed
remote launch (`PreferAgentProviderLiterals`), `executor_owned` when the
destination owns provider auth (drop non-repository provider keys), and
`proxy` when the LLM proxy supplies credentials (drop every provider key). The
record stores the policy, its provider keys, and its key prefixes, so the
reset-needed check applies the same filter to current definitions and tracks
the provider value the agent actually received.

The salt is 32 random bytes per record. The digest prevents offline guessing
of short literals across records, and the record never holds a value, a
secret ID, or a literal.

`secrets.Store.ValueRevisions(ctx, ids) (map[string]string, error)` returns
`hex(SHA-256(nonce))` for each existing ID without decrypting. Every value
write generates a new nonce; a rename or policy change keeps it, so a rename
alone does not change the digest (AC-004.6). A missing ID maps to `missing`.

Launch flow: `resolveStrictEnvironment` computes the record from the same
definitions it resolves, before `Resolve` reads any value, so a secret updated
meanwhile reads as reset-needed. It stores the record on the `LaunchRequest`
once `Resolve` succeeds. The launch path
persists it through a `LaunchEnvironmentRecordStore` interface after the agent
process starts. A failed launch leaves the previous record. Persistence
failure is logged at warn level and does not fail the launch; the session then
reports the older record or none.

Record value, stored as JSON:

```json
{
  "version": 2,
  "salt": "base64…",
  "keys": { "API_URL": "hex…", "NPM_TOKEN": "hex…" },
  "definitions": { "API_URL": "hex…", "NPM_TOKEN": "hex…" },
  "provider_policy": { "mode": "agent_literals_first", "keys": ["ANTHROPIC_API_KEY"] }
}
```

A version 1 record has no `definitions`; it is treated as absent, like any
record of another version. Version 1 was never released.

### Reset-needed check

`Manager.TaskEnvironmentPending(ctx, TaskEnvironmentConflictRequest)` collects
definitions with the same collector as `TaskEnvironmentConflicts`, reads the
session's record, and calls `Fingerprint` with the record's salt and fresh
`ValueRevisions`. It returns, sorted by key:

- `added`: a key in the current fingerprint and not in the record;
- `removed`: a key in the record and not in the current fingerprint;
- `changed`: a key in both with a different digest. Its `cause` is
  `secret_value` when the `definitions` digest is unchanged, so only a value
  revision behind the key moved, and `definition` otherwise.

WS `task.environment.pending` request: `session_id`. Response:

```json
{
  "environment": true,
  "recorded": true,
  "keys": [{ "key": "API_URL", "change": "changed", "cause": "secret_value" }]
}
```

`cause` is present only on `changed` keys. `environment` is false when the
task has no task environment row, which is the state between a reset and the
next launch. The handler reads it through the caller-scoped task service
(`GetSessionTaskEnvironment`), which falls back to the session's inherited
`task_environment_id`, such as an office handoff parent's. With `environment: false` the response has
`recorded: false` and no keys.

A successful environment reset deletes the launch records of every session of
the task (`DeleteTaskLaunchEnvironments`): no session runs in the old
environment, and the next launch records the current definitions. A failed
reset keeps them. The panel reloads after its own reset.

`ResetTaskEnvironment` refuses while a session is starting or processing a
turn. An idle session can still own a live agent execution in the
environment, so reset stops every execution of the task before teardown,
through the same stop targets that archive and delete use
(`refreshTaskRuntimeStopTargets`, then a synchronous forced stop). A stop that
cannot be confirmed fails the reset before any resource is destroyed
(AC-004.9). After teardown, reset clears `task_environment_id` and
`workspace_path` on every session that references the environment
(`DetachTaskSessionsFromEnvironment`), then deletes the row and the launch
records, so the session's next launch creates a new environment instead of
resolving the deleted one. A failed detach fails the reset and keeps the row.
The reset barrier is released after these writes. A resume of an unbound
session assigns the new environment's ID before launch, as a first launch
does, so the execution, terminals, and the session agree on the binding.
Prompt authorization treats a session whose environment row is gone as
unbound.

Reset then publishes `session.environment.reset` with the task, the deleted
environment ID, and the detached session IDs; the gateway forwards it to each
session's subscribers. The web store records the reset per session, removes
the session's environment mapping, and drops that environment's shell, Git,
and root-file buffers. It refuses a later mapping back to the deleted ID, and
the first mapping to another environment ends the reset. While a session is
reset, its Terminal pane (desktop and phone) and Files pane show **Environment
reset** with the restart line instead of the deleted environment
(AC-004.9).

`recorded: false` means the session has no record. The handler reads the
session and task through the caller-scoped task service, as the conflict
check does. Only key names, which the panel already shows, cross this
boundary.

### Frontend source model

`useTaskEnvironmentSources(sessionId)` composes:

| Section | Group | Rank | Source | Editable |
| --- | --- | --- | --- | --- |
| Launch environment | Repository bindings | 1 | Task repositories from the store; `secret_bindings` from repository data; `repository.updated` events | Yes |
| Launch environment | Executor profile | 1 | Session executor profile `env_vars` from the settings store; `executor.profile.updated` and `executor.profile.deleted` events | No |
| Launch environment | Agent profile | 2 | Session agent profile env vars (`envVars` after `listAgents` normalizes the settings response); `agent.profile.updated` and `agent.profile.deleted` events | No |
| Workspace files | Env files | none | `workspace.env_files.list` | `worktree` and `shared` |
| Secret stores | Workspace secrets | none | `listSecrets({ scope: "workspace", workspace_id })`; `secret.changed` events | Yes, per existing authorization |
| Secret stores | Global secrets | none | `listSecrets()`; `secret.changed` events for the user's own secrets | No |

### Secret change event

The secrets service publishes `events.SecretChanged` after a successful
create, update (name, value, or policy), move, copy, or delete, through an
optional event publisher set at wiring. The internal payload carries the
secret ID, the workspace ID for a Workspace secret, the acting user ID, and
whether the secret is personal. A publish
failure is logged and does not fail the write.

The WebSocket broadcaster sends `secret.changed` with `{ "secret_id": "…",
"workspace_id": "…" }` only:

- Shared Workspace secret: `BroadcastToWorkspaceOrDrop(workspace_id)`.
- Personal secret, Workspace or Global: to the owner's connected clients
  through the hub's identity routing. Other workspace readers cannot list it,
  so they do not learn its ID or when it changes. Before a delete or move, the
  handler reads the secret's owner kind; an unreadable secret counts as
  personal.
- Organization secrets: dropped; the panel picks them up on visibility and
  refresh (AC-003.5).

The payload holds no name, value, or policy.

### Live refresh

`useEnvironmentLiveRefresh(sources)` subscribes through the WebSocket client to
`executor.profile.updated`, `executor.profile.deleted`, `agent.profile.updated`,
`agent.profile.deleted`, and `secret.changed`. An event that names the
session's executor or agent profile, or any `secret.changed` event, calls the
panel's `reload` after a 300 ms trailing debounce, so a burst of saves reloads
once. `reload` re-reads profiles, secrets, conflicts, and the reset-needed
check. A `repository.updated` event already updates the store, whose bindings
key re-runs the conflict and reset-needed checks. The env file listing and the
reset-needed check also re-run when the session state, its task environment
identity, or its reset marker changes, so a panel left open through a reset
and relaunch shows the new environment's files, including a reset made in
another tab while the session is idle.

Ranks mirror the launch tiers in
`apps/backend/internal/agent/runtime/environment/tier.go`. The rank tooltip
also states the one exception: for an agent provider key, an agent profile
literal wins over an executor profile literal (`PreferAgentProviderLiterals`).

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
| Executor profile | Profile name. |
| Agent profile | Profile name. |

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

`useEnvironmentPending(sessionId)` calls `task.environment.pending` and maps
`added` and `changed` keys to rows by key. A key marks every row that defines
it in Launch environment groups. It marks the referenced row in Secret stores
only when its `cause` is `secret_value` (AC-004.8). `removed` keys appear only
in the notice.

- `environment: false`: no notice, no marks, no fallback notice, and a muted
  line in place of the notice stating that the session restarts in a new
  environment with the current values (AC-004.1). Sending a message or
  opening the task page again resumes the stopped session, which ends this
  state. The fallback flag is
  ignored in this state, and the next environment has a new identity, so a
  flag set now does not carry over.

- `recorded: true`: the notice renders while any key is pending and lists the
  keys. Dismiss stores the sorted key list in
  `environmentApplyDismissed[sessionId]`; a check answering with another
  list, even an empty one, clears it.
- `recorded: false`: the panel falls back to
  `environmentApplyPending[sessionId] = { taskEnvironmentId }`, set by a saved
  secret or binding change, and renders the notice without keys while the
  task environment identity matches (AC-004.1).
- Check failure: no marks, a non-blocking warning, and the fallback notice.

**Reset environment** opens `TaskResetEnvConfirmDialog` through
`useTaskEnvironment`; the notice text adds the env file loss warning before
the dialog opens. The button sits right-aligned in its own row under the
notice text; the dismiss control stays at the top right.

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
- Toolbar: one row with a toggle chip per non-zero state count
  (reset-needed, conflict, missing reference, Git warning) and a refresh icon
  button. It replaces the refresh-only header band. Chips are `aria-pressed`
  toggle buttons with a localized label that includes the count.
- Filter: panel-local state `filter: null | "pending" | "conflict" |
  "missing" | "git"`, not persisted. A pure `filterEnvironmentSources(model,
  filter, pending)` keeps matching rows (for `git`, whole env file groups with
  a Git warning), drops empty groups and sections, and reports `matched of
  total` per group. An active filter shows a one-line status with **Show all**
  under the toolbar. A refresh keeps the filter; a filter whose count drops to
  zero clears itself.
- Notices below the toolbar: the apply notice, conflict-check failure, and
  load errors. These stay as text (AC-007.3).
- Sections, in order: **Launch environment**, **Workspace files**, **Secret
  stores**. A section heading is a full-width band: `bg-muted/40`, a top
  border, `text-xs font-semibold text-foreground` (`text-sm` on coarse
  pointers, where row keys are 13 px), sentence case, with an
  info control (AC-001.7, AC-001.8, AC-007.6). Groups in **Launch
  environment** carry a rank badge (`1` or `2`) whose tooltip explains
  precedence.
- Hierarchy (AC-007.6): section band, then group header (`text-xs
  font-medium`, full contrast), then row. Groups in one section are separated
  by `mt-1` space instead of a divider. Rows indent to the group name's text
  (`pl-9` on desktop). Row keys use `font-normal text-foreground/80`; values
  stay muted. An env file group renders `<repository>/` in
  `text-muted-foreground` and the path in `text-foreground`.
- Group header, one line: chevron, source icon, a dimmed kind label for
  **Launch environment** groups (Repository, Executor profile, Agent profile),
  name, count, state icons
  (reset-needed count, lock for read-only, Git warning for env files), info
  control with the impact statement, and actions (add, Settings link for
  read-only groups). The header is the collapse target. Groups are separated
  by space, not framed or divided.
- Row, one line on desktop: key or name, masked value in monospace, state
  icons, then actions (reveal, edit, promote, remove). Row actions show on row
  hover and focus on fine pointers, and always on coarse pointers. A
  reset-needed row has a background tinted with the warning token and a
  reset-needed icon (`IconHourglass`); it has no outline. `IconRestore` is
used only on the notice's **Reset environment** button. The apply notice is the only outlined
  element.
- State icons, each with a localized accessible name and tooltip: conflict,
  missing reference, multiline, read-only, reset-needed, linked file, broken
  link, Git not ignored, Git tracked. Icons come from the existing icon set
  and differ by shape (AC-006.2).
- `EnvironmentHint` renders a state icon or info control. On a fine pointer it
  uses the kit `Tooltip`. When `useTouchDrawer()` is true it renders a button
  that opens a `Drawer` with the same text (AC-006.3).
- Editors keep their inline text: impact statement, Git warning, confirmations,
  and errors.
- Reload on document visibility, dockview tab activation, after own
  mutations, from [live refresh](#live-refresh) events, and from refresh. Refresh also re-reads Global secrets; a change
  to an attached repository's bindings re-runs the conflict check. The
  reset-needed check re-runs on the same triggers and when the session state,
  task environment identity, or reset marker changes.
- All copy uses i18next in every supported locale.

## Phone composition

The bottom navigation **Panels** picker gains **Environment**. The panel
renders full height with sections and groups in one column; editors open in
the existing bottom sheet primitive with save and cancel in its footer. The
panel content area is the only vertical scroll owner.

Rows use two lines on a phone: key and state icons, then masked value and
actions. Icon buttons are 44px targets. State icons and info controls open a
bottom drawer through `EnvironmentHint` instead of a tooltip.

## Failure and recovery

- agentctl unavailable or session not running: the Env files group shows an
  unavailable state; other groups still load.
- Conflict check failure: the panel hides conflict badges and shows a
  non-blocking warning; saves remain allowed.
- Reset-needed check failure: see [Apply notice](#apply-notice).
- Launch record write failure: logged; the launch proceeds.
- Git status failure: `ignore_status: "unknown"`; no Git warning.
- Env file `conflict`: the editor offers reload and keeps the user's draft
  value visible until reload.
- Promotion partial failures follow [Promotion](#promotion).
- Repository save failures surface the existing validation messages.

## Persistence

New table in the task store, created by an additive migration on SQLite and
PostgreSQL:

```sql
CREATE TABLE task_session_launch_environments (
  session_id  TEXT PRIMARY KEY REFERENCES task_sessions(id) ON DELETE CASCADE,
  record      TEXT NOT NULL,
  recorded_at TIMESTAMP NOT NULL
);
```

Each successful launch upserts the session's row. A separate table keeps the
record out of the session DTO and out of `task_sessions` table-rebuild copy
lists. The table needs a `requiredstores` descriptor and a `storeconformance`
adapter entry with the task store. Secrets and bindings persist through
existing stores. Env file edits change files on disk only. The no-record
fallback notice and dismissals are in-memory UI state.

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
- The launch record holds key names, a salt, and HMAC digests. It holds no
  value, literal, or secret ID. The pending response contains key names,
  change kinds, change causes, and whether the task has an environment.
- `secret.changed` carries only a secret ID and workspace ID, and reaches only
  clients that can already list that secret: workspace members for a
  Workspace secret and the owner for a user-owned Global secret.
- `ValueRevisions` reads nonces only and never decrypts.

## Observability

agentctl logs discovery counts, truncation, and edit outcomes (path, op count,
result) at debug level. Lifecycle logs launch record write failures at warn
level with the session ID and key count. The secrets service logs a failed
`secret.changed` publish at warn level with the secret ID. No new metrics.

## Related decisions

None. This design composes existing contracts and adds no new architecture
boundary.
