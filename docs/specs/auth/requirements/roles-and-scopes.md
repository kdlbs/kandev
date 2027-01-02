---
status: active
system: auth
created: 2026-08-22
owners:
  - tbd
---

# Org Roles and Scopes

Extends [`auth.md`](auth.md). Consumed by
[organization units](../../workspaces/requirements/org-units.md) and
[multi-tenancy](../../multi-tenancy/spec.md).

## Requirements

### REQ-AUTH-ROLES-AND-SCOPES-001: Named permission scopes and two role axes

**Intent:** Sharing a workspace turns "can this person do this here?" into a
question asked on every guarded action. Answering it with an admin boolean
spreads the policy across call sites and cannot express a viewer, so the
permission model needs one registry and one resolver.

#### Acceptance criteria

- **AC-AUTH-ROLES-AND-SCOPES-001.1:** Every guarded action maps to one named
  scope. Authorization asks whether the caller holds that scope, never whether
  the caller is an admin.
- **AC-AUTH-ROLES-AND-SCOPES-001.2:** One registry owns the scope identifiers,
  their descriptions and the role-to-scope mapping, with no second permission
  map anywhere else.
- **AC-AUTH-ROLES-AND-SCOPES-001.3:** A completeness test asserts that every
  guarded action names a registered scope and every registered scope has at
  least one call site.
- **AC-AUTH-ROLES-AND-SCOPES-001.4:** Roles are fixed and scopes are the
  extension point: there is no custom role builder, no per-user grant table and
  no UI for editing a role's scopes.
- **AC-AUTH-ROLES-AND-SCOPES-001.5:** An org role grants org scopes outright
  and nothing else; reach comes from unit membership, and a workspace role
  grants workspace scopes on one workspace; a single function resolves the
  effective scopes per user and workspace.
- **AC-AUTH-ROLES-AND-SCOPES-001.6:** Org admin adds management scopes and never
  reach. An admin reaches a workspace because it sits under a unit they belong
  to, and
  sees nothing of a private workspace they are not a member of.
- **AC-AUTH-ROLES-AND-SCOPES-001.7:** Scopes are enforced server-side and
  mirrored to the client for hiding controls only; hiding a control is never the
  enforcement.
- **AC-AUTH-ROLES-AND-SCOPES-001.8:** A disabled account holds no scopes. Its
  role rows are retained but grant nothing.

## Why

Kandev has two roles, `admin` and `member`, and they decide exactly one thing:
whether you can manage users and system settings. Everything else is decided by
sole ownership. A team that wants to work together therefore has no vocabulary
for "Ana runs agents, Bruno reviews the board, Carla administers the server but
should not be able to open a shell in someone's worktree." Roles need to carry
an explicit, auditable set of permissions rather than a single admin bit.

## What

- **Permissions are named scopes, not booleans.** Every guarded action maps to
  one scope. Authorization asks "does the caller hold scope X here?", never
  "is the caller an admin?".
- **Scopes live in one registry.** `internal/authz/registry.go` owns the scope
  identifiers, their human descriptions, and the role-to-scope mapping. A
  completeness test asserts every guarded action names a registered scope and
  every registered scope has at least one call site. There is no second
  permission map and no per-flag switch anywhere else.
- **Roles are fixed in v1; scopes are the extension point.** Kandev ships four
  org roles and four workspace roles with a static mapping. There is no custom
  role builder, no per-user grant table, and no UI for editing a role's scopes.
  Adding a capability means adding a scope and mapping it, which is a code
  change and a review.
- **Two role axes, resolved by one function.** An org role grants **org
  scopes** outright and a **default workspace role** used on workspaces that
  are visible to the whole org. A workspace role grants **workspace scopes** on
  one workspace. Effective scopes are resolved per (user, workspace) by a
  single function; nothing else derives permissions.
- **Org admin is still not a visibility role.** An admin reaches a workspace
  because it sits under a unit they belong to, exactly like any member, and
  reaches nothing in another user's personal unit. Admin adds management scopes,
  never reach. This preserves today's hard-privacy guarantee rather than
  quietly dropping it.
- **Scopes are enforced server-side and mirrored to the client.** The API is
  authoritative. The boot payload and workspace DTOs carry the caller's
  effective scopes so the UI can hide what the caller cannot do, but hiding a
  control is never the enforcement.
- **A disabled account holds no scopes.** Role rows are retained; they grant
  nothing while the account is disabled, matching how sessions already fail
  closed.

## Data model

Roles are values, not rows.

```
users.role            org role:       owner | admin | member | guest
workspace_members.role workspace role: owner | maintainer | collaborator | viewer
```

- `users.role` replaces today's `admin` / `member` values. The migration maps
  `admin -> admin` and `member -> member`; the first admin on an instance also
  becomes `owner`. `guest` is new and is never assigned by migration.
- Exactly one `owner` exists per org.
- Workspace roles are defined by
  [workspace membership](../../workspaces/requirements/org-units.md); this spec owns only what
  each one grants.

## Scope registry

**Org scopes** — granted by the org role, independent of any workspace.

| Scope | Grants |
|---|---|
| `org.members.manage` | invite, create, disable, and re-role users; mint invites |
| `org.settings.manage` | org name and org-level defaults |
| `org.config.manage` | org executors, executor profiles, environments, agents, agent profiles, editors, prompts, notification providers |
| `org.delete` | delete the org |

**Workspace scopes** — granted by the workspace role, per workspace.

| Scope | Grants |
|---|---|
| `workspace.read` | see the workspace, its board, tasks, workflows, transcripts, diffs |
| `workspace.manage` | owner-only administration, visibility, placement, and workspace deletion |
| `workspace.configure` | ordinary workspace defaults and workflow authoring |
| `team.config.manage` | create and manage team-managed workspace credentials, integrations, and MCP definitions |
| `task.write` | create, edit, move, assign, archive, delete tasks |
| `session.prompt` | start or resume a session and message an agent |
| `session.control` | stop or cancel a running agent |
| `session.exec` | terminal, shell, file writes, port previews, VS Code, LSP |
| `repository.manage` | add or remove workspace repositories |
| `secret.manage` | workspace secrets and integration credentials |
| `member.manage` | add or remove workspace members, transfer ownership |

`session.exec` is deliberately separate from `session.prompt`. Prompting an
agent is bounded by the agent's own permissions; a shell in the worktree is
not. A `viewer` who can read a transcript must not thereby get a shell.

`secret.manage` grants settings management, including supported reveal operations. Runtime use eligibility is independent; permission to use a credential delivered to an agent or shell implies access to its delivered value.

## Role mappings

**Org role → org scopes and default workspace role**

| Org role | Org scopes | Reach granted |
|---|---|---|
| `owner` | all four | none: reach comes from unit membership |
| `admin` | `org.members.manage`, `org.settings.manage`, `org.config.manage`, `unit.manage` | none: reach comes from unit membership |
| `member` | none | none: reach comes from unit membership |
| `guest` | none | none, and a guest is not given unit membership |

**Workspace role → workspace scopes**

| Workspace role | Scopes |
|---|---|
| `owner` | all workspace scopes |
| `maintainer` | `workspace.read`, `workspace.configure`, `team.config.manage`, `repository.manage`, `task.write`, `session.prompt`, `session.control`, `session.exec` |
| `collaborator` | `workspace.read`, `task.write`, `session.prompt`, `session.control`, `session.exec` |
| `viewer` | `workspace.read` |

`secret.manage`, `member.manage`, and `workspace.manage` remain owner-only. `repository.manage` also belongs to maintainers. Each workspace retains one recorded `owner_id`. Other accounts may inherit owner authority through unit membership; every account with owner authority retains lifecycle and membership permissions. Resource management authority is distinct from runtime credential-use policy; maintainers manage only team-managed resources. Profile and repository credential assignments remain owner-managed, and unrelated edits retain their saved references.

## Resolution

Effective scopes for (user `U`, workspace `W`), evaluated in order:

1. `U` is disabled, or `U`'s org is suspended → **no scopes**.
2. Org scopes = the mapping for `U.role`, always.
3. Workspace scopes are the **highest** role among:
   1. every `unit_members` row for `U` on a unit that is an ancestor of `W`'s
      unit, including that unit itself,
   2. a `workspace_members` row for (`W`, `U`), which is a direct grant,
   3. otherwise → **none**, and `W` is unreachable (404, no existence leak).

This function is the only place permissions are derived. The roles combine by
maximum, never by subtraction: a direct grant is how a `guest` gets into one
workspace, and narrowing is done by placing the workspace in a unit with fewer
members rather than by a lower grant. Reach itself is owned by
[organization units](../../workspaces/requirements/org-units.md).

## API surface

```
GET  /api/v1/auth/me                -> adds "org_scopes": [...]
GET  /api/v1/workspaces             -> each item adds "viewer_role" and "scopes": [...]
GET  /api/v1/workspaces/{id}        -> adds "viewer_role" and "scopes": [...]
PATCH /api/v1/users/{id}            -> accepts "role" (requires org.members.manage)
GET  /api/v1/authz/scopes           -> the registry: id + description, for UI labels
```

The boot payload carries `org_scopes` and, for the active workspace, its
`scopes`. Absence of a scope in the response is a UI hint; the server rejects
the action regardless.

## Permissions

Changing a user's org role requires `org.members.manage`. Three guards hold
regardless of scope:

- The last `owner` cannot be demoted or disabled.
- No user may change their own org role, matching the existing self-actions
  guard ([`self-actions-guard.md`](self-actions-guard.md)).
- `org.delete` is never granted to anyone but the `owner`.

## Failure modes

- **A guarded action names an unregistered scope** — build failure via the
  registry completeness test, not a runtime grant.
- **A registered scope has no call site** — build failure. A scope nobody
  enforces is a permission that silently does not exist.
- **A caller lacks a workspace scope but holds `workspace.read`** — 403, not
  404. Existence is already known to them, so hiding it leaks nothing and a 404
  would be confusing.
- **A caller lacks `workspace.read`** — 404. Existence is not disclosed.
- **Scope resolution cannot load the workspace or the membership row** — fail
  closed with no scopes; never fall back to the org default role, because that
  is the branch that would silently widen access on a transient DB error.
- **The client is stale about its scopes** — the server rejects the action and
  the client refreshes from the response; there is no scope cache with an
  independent TTL.

## Persistence guarantees

- Roles survive restart and survive disabling `features.auth` (they become
  inert, exactly as ownership does today).
- The registry is code, not data: it cannot drift per-instance and needs no
  migration when scopes are added.
- No effective-scope result is cached across requests. Resolution is cheap and a
  cache is how a removed member keeps their access for another minute.

## Scenarios

- **GIVEN** a guarded action, **WHEN** it names a scope absent from the
  registry, **THEN** the completeness test fails and names the action.
- **GIVEN** a registered scope with no enforcement call site, **WHEN** the
  completeness test runs, **THEN** it fails and names the scope.
- **GIVEN** an org admin and a workspace in another user's personal unit,
  **WHEN** they request it, **THEN** the response is 404 — admin is not a
  reach role.
- **GIVEN** an org admin who is a member of the root unit and a workspace
  beneath it, **WHEN** they open it, **THEN** they hold the role that membership
  gives, the same as any other member of the root.
- **GIVEN** a `viewer` on a workspace, **WHEN** they read a task transcript,
  **THEN** it succeeds; **WHEN** they open a terminal or send a prompt,
  **THEN** the response is 403.
- **GIVEN** a `guest`, **WHEN** they list workspaces, **THEN** they see only
  workspaces holding a direct grant for them, including ones under the root
  unit, because a guest holds no role there.
- **GIVEN** a `member` who inherits `collaborator` from a unit and also holds a
  `viewer` direct grant on one of its workspaces, **WHEN** they attempt
  `task.write`, **THEN** it succeeds — roles combine by maximum and a grant
  never lowers an inherited role.
- **GIVEN** the only `owner` of an org, **WHEN** an admin attempts to demote or
  disable them, **THEN** the request is refused.
- **GIVEN** any user, **WHEN** they attempt to change their own org role,
  **THEN** the request is refused.
- **GIVEN** a user whose account is disabled, **WHEN** any request is made with
  their session or token, **THEN** it fails closed and no scope is granted.
- **GIVEN** a transient failure loading a membership row, **WHEN** scopes are
  resolved, **THEN** no scopes are returned and the request fails closed rather
  than falling back to the org default role.

## Out of scope

- **Custom roles and a role editor.** Roles are fixed; scopes are the
  extension point.
- **Per-user scope grants** outside a role.
- **Scopes on personal access tokens.** A PAT carries its user's full scope
  set; narrowing a token is a separate feature.
- **Task-level or step-level human permissions.** Existing workflow
  participants name agent profiles, not people.
- **Time-bound or conditional grants.**

## Delegated workspace authoring

### REQ-AUTH-ROLES-AND-SCOPES-002: Workspace maintainers

- **AC-AUTH-ROLES-AND-SCOPES-002.1:** Multiple direct and unit-inherited maintainers have equal workflow, automation, repository, and ordinary workspace-default authoring access. Owner remains the strongest role.
- **AC-AUTH-ROLES-AND-SCOPES-002.2:** Maintainers can create and jointly manage team-owned workspace credentials, integrations, and MCP definitions, while pre-existing and owner-managed configuration remains protected in UI and every API entry point.
- **AC-AUTH-ROLES-AND-SCOPES-002.3:** Owner-only membership, ownership transfer, workspace relocation, visibility, deletion, and protected credential assignment remain denied to maintainers. Mixed unauthorized requests have no effects.
- **AC-AUTH-ROLES-AND-SCOPES-002.4:** Two maintainers can author independent workflows and automations and use centrally provisioned eligible profiles without personal provider keys. Existing credential eligibility, exposure, compute, and protected-transcript restrictions remain enforced.
- **AC-AUTH-ROLES-AND-SCOPES-002.5:** Upgrades preserve existing assignments and protected resource authority. Team management is fixed at creation and is independent of creator identity and runtime use policy.

## Configuration changes by workspace role

### REQ-AUTH-ROLES-AND-SCOPES-003: Automation and workflow sync authority

**Intent:** Read access to a shared workspace must not allow a person to change what runs in it or reveal its secrets.

- **AC-AUTH-ROLES-AND-SCOPES-003.1:** Changing, running, or stopping an automation, changing its triggers, deleting its runs, and revealing its webhook secret shall require `task.write`. Viewers shall be refused before any effect. Existing creator and owner restrictions continue to apply.
- **AC-AUTH-ROLES-AND-SCOPES-003.2:** Saving or deleting a workflow sync configuration and starting a manual sync shall require `workspace.configure`. Collaborators and viewers shall be refused before any effect.
- **AC-AUTH-ROLES-AND-SCOPES-003.3:** People with `workspace.read` shall keep read access to automations, their run history, and the workflow sync configuration.
- **AC-AUTH-ROLES-AND-SCOPES-003.4:** A caller who can read the workspace but lacks the required scope shall receive a forbidden response. A caller who cannot read it shall receive the same response as for a missing workspace.
- **AC-AUTH-ROLES-AND-SCOPES-003.5:** Scheduled runs, background sync, and installations without authentication shall keep their current behavior.
