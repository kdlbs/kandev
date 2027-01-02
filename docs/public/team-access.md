---
title: "Team Access"
description: "Share Kandev workspaces with colleagues using organization units, member roles, and scoped permissions."
status: experimental
---

# Team Access

Kandev starts private: with [authentication](authentication.md) enabled, each person sees only their own workspaces. **Team access** is how a team on a shared server gets shared boards instead, without falling back to a single login everyone knows.

Team access is **experimental** because it is available only through the experimental authenticated multi-user path. It has no separate release toggle: enabling `features.auth` is the opt-in boundary for this path.

The whole model is one idea: **workspaces live in a tree, and so do people.**

- An **organization unit** holds child units, workspaces, and members. Your departments and your teams are both units; they differ only in depth.
- Being a member of a unit reaches **every workspace beneath it**, including ones created later.
- Work that is nobody else's business lives in your **personal unit**, which takes no members.

Workspace access comes from organization units and roles assigned directly on the workspace.

> Team access requires authentication. On a single-user install with authentication off, none of this appears and nothing changes.

## Quick checklist

1. Enable [authentication](authentication.md) and create the admin account.
2. Build your structure: `Settings > Access Control > Organization units`.
3. Add people to the unit that matches their team.
4. Move a workspace into that unit to share it, or leave it in your personal unit to keep it to yourself.
5. Assign **maintainer** to teammates who need to author workflows and manage team integrations. Keep the provisioning account as owner for membership, protected configuration, and destructive actions.

## Building the tree

A Kandev workspace is coarse. It owns the default executor, environment and agent profile, the task prefix, and its Kanban workflow, so a team usually has one or two. Units are what group them.

![The Organization units page showing a tree: the organization root at the top, a Platform department beneath it, a Runtime team beneath that, and a personal unit.](../screenshots/team-access-units-tree.png)

Add a unit under any other. A department and a team are the same thing at different depths, so adding a level later is a move rather than a migration.

![The Organization units page with a New unit card open beneath the tree, its name field filled in with Security.](../screenshots/team-access-unit-create.png)

Two units are created for you and behave differently on purpose:

- The **root** is the whole organization. A workspace parked here is reached by everyone you put in the root.
- A **personal unit** belongs to one person, takes no members, and cannot be deleted. It replaces the old private flag: a workspace nobody else should see simply lives there.

## Putting people in a unit

![The members dialog for the Platform unit, listing Bruno Costa as a collaborator with an add-member row beneath.](../screenshots/team-access-unit-members.png)

Everyone in a unit reaches every workspace under it, at the role you give them. Add someone once when they join the team, not once per board.

## Moving a workspace

A workspace belongs to one organization unit. To move it, open **Settings > Workspaces > your workspace > Overview**. Under **Authentication & users**, choose the destination in **Organization unit**.

For example, if **Runtime** is under **Platform**, members of both units can open a workspace in Runtime. Moving a workspace can change which unit members have access. People with roles assigned under **Team access** keep those roles.

## Narrowing access

The highest role applies when a person has roles through unit memberships or directly on the workspace.

To change who inherits access to one workspace, move it to a unit with the membership you want. To change a person's direct role on that workspace, use **Team access**. A higher role from a unit still applies.

## What a colleague sees

Once a workspace sits in a unit your colleague is in, it simply appears. No invitation, no acceptance step.

![A kanban board titled Platform Team seen by Bruno Costa, showing three tasks in the In Progress column and the same three tasks in the sidebar task list.](../screenshots/team-access-shared-board.png)

They can open a colleague's task, read the agent conversation, test the preview, and take it over. **Takeover is reassign plus continue**: no lock is taken and no session is torn down.

Every human action is recorded against the person who took it, which is what a shared login cannot give you: message attribution comes from the authenticated session, not from the browser, so nobody can post as somebody else.

## Assigning a task to a person

A task carries two independent assignees: the **agent** that runs it, and the **person** who owns it. Setting one never changes the other, and a task can have both.

It works the same on both boards.

On a **kanban** task, the human assignee sits in the task's top bar when other people can reach the workspace. An unassigned task shows a person-plus icon; an assigned task shows the owner's initials avatar. Open it to search eligible colleagues, choose **Assign to me**, or clear the assignment with **Unassigned**.

![The kanban task top bar showing the workflow stepper and, on the right, an initials avatar for the assigned owner Bruno Costa.](../screenshots/team-access-kanban-assignee-topbar.png)

Cards on the board carry the same name, so you can see who is on what without opening anything.

![A kanban card titled Upgrade the Postgres driver with an avatar and the name Bruno Costa under the title.](../screenshots/team-access-kanban-assignee-card.png)

In **office**, it is the **Assigned to** row in the task properties panel, next to the agent **Assignee** row. The row appears when the task already has an owner or another person can reach the workspace; in a workspace only you can reach, an unassigned task omits the row.

![The task properties panel showing an Assignee row set to No assignee above an Assigned to row with the human assignee Bruno Costa selected.](../screenshots/team-access-task-assignee.png)

The list offers only active people you can see who can reach the workspace. The server is the authority: assigning someone who cannot reach it is refused with "that person cannot see this workspace", so a task is never parked on somebody who will never find it. An existing owner stays visible and clearable even after they lose access.

Assignment is advisory. It records who owns the work and gates nothing: anybody with `task.write` can reassign anything, including to themselves, and doing so takes no lock and interrupts no running session. That is the whole of takeover, and it is why assigning needs no confirmation.

The controls are hidden when authentication is disabled, because then every visitor is the same anonymous user and there is nobody to assign to.

## Roles

Two role tiers combine. Your **org role** is on your account; your **workspace role** applies to one workspace.

**Org roles**

| Role | Can |
|---|---|
| `admin` | Manage users and invites, org settings, and shared configuration (executors, agent profiles, environments, editors, prompts, notification providers) |
| `member` | Contribute; no management rights |
| `guest` | Reach **only** workspaces they hold an explicit member row on, including none of the org-visible ones |

An admin is a **management role, not a reach role**. An admin reaches a workspace because they are in a unit above it, exactly like any member, and never reaches anything in someone else's personal unit.

With Organizations enabled, user administration is scoped to the caller's organization: an org admin lists and changes only accounts in their own organization, foreign targets are treated as missing, and the last active admin guard evaluates one organization at a time. The workspace reach rules above still apply. Install-wide system administration still has cross-organization gaps; see [Organizations](organizations.md#current-limits).

**Workspace roles**

| Role | Read board & transcripts | Edit tasks | Prompt / stop agents | Terminal, shell, previews | Manage members, secrets, settings, delete |
|---|---|---|---|---|---|
| `owner` | yes | yes | yes | yes | yes |
| `maintainer` | yes | yes | yes | yes | team configuration only; no membership, relocation, or workspace deletion |
| `collaborator` | yes | yes | yes | yes | no |
| `viewer` | yes | no | no | no | no |

On an org-visible workspace, `admin` and `member` both act as `collaborator` unless an explicit row says otherwise.

Collaborators can create and manage automations. Changing workflow sync settings or starting a manual workflow sync requires the owner or a maintainer.

### Maintainer

Assign **maintainer** directly on a workspace or through an organization unit. Multiple maintainers have equal access; the highest direct or inherited role applies: owner, maintainer, collaborator, then viewer. A maintainer can author workflows and automations, register repositories, change ordinary workspace defaults, and create team-managed Shared secrets, integrations, and MCP definitions.

Existing configuration stays owner-managed after upgrade. Resources created by maintainers are team-managed, so another maintainer can edit them without the creator or owner. Their API metadata exposes `team_managed` and the caller's `can_manage`. Owners can set `team_managed: true` through the creation API; the Shared-secret creation UI does not offer this opt-in. See [Shared secret creation API](#shared-secret-creation-api). The flag cannot be changed after creation. Owner-created resources default to protected. MCP marketplace installs follow the same rule.

Management authority and runtime use are separate. Maintainers can select permitted central profiles and tools, but cannot edit a protected MCP command, URL, or credential binding. Workspace profile and repository credential assignments remain owner-managed. Ordinary repository edits preserve existing assignments, including temporarily unavailable references; maintainers cannot remove a repository with credential assignments.

A maintainer does not gain organization-wide configuration authority, private-executor access, or access to creator-protected automation transcripts. The server enforces the same restrictions for direct API calls as for the UI. Credentials already delivered to an agent or shell remain readable there under the existing execution model.

### Viewer

A viewer reads the board and the agent conversations and can do nothing else. Terminal and shell access is deliberately a **separate permission** from prompting an agent: prompting is bounded by what that agent is allowed to do, but a shell in the worktree is not, so being able to read a transcript never implies being able to run commands.

![The Team access card as seen by Carla Nunes, a viewer. The workspace Name field is greyed out, the members list shows no management buttons, there is no "Add a colleague" row, and the Delete Workspace card is absent.](../screenshots/team-access-viewer-card.png)

The UI hides what you cannot do, and the API refuses it independently, so a viewer who calls the endpoint directly gets `403`.

### Shared secret creation API

With authentication enabled, a workspace owner can create a Shared team-managed secret with `POST /api/v1/secrets`. Use the normal authenticated client and settings-write admission. Include `team_managed: true` at creation; it cannot be added to an existing protected row.

```json
{
  "name": "Team deployment credential",
  "value": "replace-with-your-secret",
  "scope": "workspace",
  "workspace_id": "workspace-id",
  "owner_kind": "workspace",
  "use_policy": "owner",
  "team_managed": true
}
```

Team management grants maintainers settings management independently of runtime eligibility. This example's `owner` use policy still limits runtime use to accounts with owner authority. Owner UI creation defaults to protected resources.

### Transferring ownership

Every workspace has exactly one accountable owner. Use **Make owner** on a member row: the new owner takes over and the previous owner becomes a collaborator. You cannot remove the owner's row; transfer first.

## Mobile

The same card works on a phone, including the role pickers and the add-member flow.

![The Team access card on a narrow phone viewport, with the members list and the add-member controls stacked vertically.](../screenshots/team-access-mobile.png)

## What stays with the owner

These are shared credentials and destructive actions, so they do not follow membership:

- Protected workspace **secrets**, **integration connections**, and **MCP definitions**
- Workspace profile and repository **credential assignments**
- Moving the workspace between units, changing visibility, and **deleting** it
- Adding, re-roling and removing **members**, and transferring ownership

Personal Workspace secrets remain owner-managed. A workspace owner can approve a personal Workspace secret that they own for one existing repository binding on a saved automation. The grant lets that automation's fixed creator use the secret. Each automation needs its own grant. The owner can revoke it at the same binding. Revocation blocks future starts, retries, prompts, and runtime attachments. A running process keeps its injected value until it stops. The grant does not transfer secret ownership. Only the automation creator can open or reply to a protected run's transcript; other workspace members see safe status, and the owner can still stop the run.

### Shared secrets

A workspace owner or maintainer can create a **Shared** secret. It belongs to the workspace, not to one person. The owner manages protected secrets; the owner and all maintainers manage team-managed secrets. Ownership transfer preserves this distinction.

Each Shared secret has a use policy:

- **Workspace owner only** is the default. Only the current owner can use it at runtime. A manager can still approve an existing repository binding for one automation; that grant does not cover MCP inputs.
- **Owner and collaborators** lets the owner, maintainers, and every collaborator use it in their own tasks and automations. Viewers are never eligible.

Use implies read access. A person who can use a Shared secret can obtain its value through an agent, a setup script, or a shell in a task that received it. The editor states this before the owner confirms collaborator sharing.

Kandev checks the current policy and the account's current workspace role at every start, resume, retry, and prompt or shell admission. Removing a member or narrowing a policy blocks the next resolution and the next prompt or shell request. A process that already received the value keeps it until it stops. Reading the task or its transcript still follows `workspace.read`.

A Shared secret cannot be copied, moved, or converted from a personal secret. It can bind to repository environment variables, an MCP definition, or a [workspace-provided profile input](#workspace-provided-profile-credentials) in the same workspace. For MCP, select it beside a remote header or local server environment input. The picker shows **Shared** and its use policy. Repository-free tasks can use the selected MCP without a repository binding.

Workspace `secret.manage` is required to edit, disable, or delete protected MCP definitions, including their commands, URLs, and bindings. Maintainers with `team.config.manage` can create definitions and manage team-managed definitions. Collaborators can inspect definitions and select permitted tools for their tasks. Shared use does not grant management authority. An unavailable credential for an effective, transport-permitted MCP stops the operation; Kandev does not silently attach a partial MCP set. This also applies to existing personal MCP references.

Automation runs resolve MCP credentials as their creator. Repository approval grants do not authorize MCP inputs. Shared MCP access does not supply an agent profile's provider key or an executor's credentials; those selections must be usable independently. Use [Org secrets](#org-secrets) for centrally managed credentials, or [workspace-provided profile inputs](#workspace-provided-profile-credentials) to select different credentials per workspace on one profile.

An admin-bound workspace secret-use handle is not a Shared secret. Only an installation administrator with `secret.manage` can create or revoke it; eligible members can read its metadata, and an operator who can edit the executor profile and has `workspace.read` plus `session.prompt` can select it for a managed remote profile in Mode A2, but its value is never revealed and it cannot be used as an environment binding. These handles cannot fill workspace-provided profile inputs. See [Admin-bound secret-use handles](executors.md#admin-bound-secret-use-handles).

A manager can select **View usage** from the Shared secret's actions menu. The list shows the latest 50 uses with the account, task, and time.

A member acts under their **own** GitHub connection wherever per-user identity is supported, so "Approve as ..." on a pull request is that person, not the workspace owner.

### Org secrets

An org administrator can create an **Org** secret in **Settings > Global Secrets** and rotate its value centrally. Workspace managers with `secret.manage` can bind eligible org secrets to repository environment variables and MCP inputs. Org references also work in agent and executor profile environment fields, provider API keys, and selected managed authentication methods. Compute-provider credentials, such as a Sprites API token, remain personal.

| Access policy | Eligible accounts |
| --- | --- |
| `admins_only` (default) | Current org administrators |
| `org` | Current org members and administrators, excluding guests |
| `selected_workspaces` | Current owners, maintainers, and collaborators in selected workspaces, including explicitly admitted guest collaborators; excludes viewers |

Use implies read access: the task's agent, scripts, and shell can obtain delivered values. Confirm the access expansion before sharing. Eligibility grants no workspace, executor, or profile access by itself. Administrators can select only workspaces they already reach; saving visible selections preserves hidden selections. Changing the policy can revoke access across the organization.

Repository-free tasks can use org-backed profile and MCP references. Without a workspace, only `org` and `admins_only` can qualify; `selected_workspaces` requires an allowed workspace even for an administrator. Background or utility execution still needs an attributable, active account.

Kandev records task exposure before releasing a value. Later prompts and shell commands check the caller's current authority and the task's current workspace. Moving a task or deleting its original workspace does not erase these restrictions. Revocation blocks callers who no longer qualify; deleting the secret blocks further prompt and shell admission for everyone on exposed tasks, including administrators. Removing a binding does not undo exposure. Existing read and stop permissions remain independent. When Kandev continues a task by itself, for example with an automatic workflow prompt, it checks the account that last ran the session, or the task creator if no account has run it. If that account no longer qualifies, an automatic workflow prompt is not sent and the task waits for someone who does. Already admitted operations and running processes can retain values; rotate the credential at its provider if necessary.

**View usage** shows recent attributed uses with private workspace and task details redacted. Unavailable saved references remain visible for repair or removal and can remain during unrelated edits. Org secrets cannot be copied, moved, or converted to another ownership kind. See [automation credentials](automation-and-mcp.md#automation-credentials) for supported personal overrides and [Organizations](organizations.md#current-limits) for tenant and migration limits.

### Workspace-provided profile credentials

Use **Workspace-provided** when one Agent or Executor profile needs a different credential in each consuming workspace. The profile declares a named input; each workspace binds that input to an eligible local Shared secret or Org secret. Repository-free tasks use the same bindings.

1. In the concrete Agent or Executor profile, choose **Workspace-provided** for an environment entry and save. A supported Agent profile can also use this source for its OpenAI-compatible provider API key.
2. Open **Settings > Workspaces > _workspace_ > Profile credentials**. With workspace `secret.manage`, select an eligible secret for each declared input and save.
3. Start the task with that profile. The caller must still qualify under the secret's current policy and retain workspace, profile, and executor access.

An unbound profile can be saved before any workspace is configured. The workspace page groups inputs by concrete profile and shows missing or unavailable bindings. Non-managers can inspect safe availability information but cannot change bindings. Personal secret references keep their existing behavior; personal secrets cannot fill these inputs. Pending changes participate in the shared Settings save/discard navigation guard. A conflict identifies the affected input and preserves the draft; reload and review that input before retrying. Saves remain atomic and accept at most 200 changes. Removing a binding remains available after a transient catalog-loading failure, while selecting a new credential requires a loaded eligible catalog.

Each input has one source, with no fallback to a literal, personal default, or another workspace. Missing workspace context or an unavailable effective binding blocks execution. Optional host model discovery instead reports not configured without probing workspace credentials. Generic Executor configuration, provisioning credentials such as `SPRITES_API_TOKEN`, and the controller-owned `KANDEV_COPILOT_APP_GRANT` selector do not support this source. MCP definitions and assignments remain separate.

Rotation or rebinding affects the next supported fresh resolution. A healthy retained Kubernetes worker can reattach using its existing credentials and exposure history; backend restart alone does not deliver a newly bound value. Rebuilding a missing session-Pod auth volume resolves current authorized inputs and fails closed when a required source is unavailable. A shared task controller rebuilds only its control credentials; session inputs resolve when a new instance is created. It does not refresh credentials already held by running processes, open terminals, or retained environments. Starting an agent from a terminal-only workspace closes existing terminal connections while applying the current profile inputs; workspace files are preserved. Reopen the terminals after the agent starts. Removing an input or binding does not revoke a value already delivered: task exposure remains tied to the old secret, and later prompt and shell admission still checks that secret's current policy.

Copied profiles receive fresh input identities and start unbound. Removing and recreating an input or changing a provider recipient also requires rebinding. Portable exports do not transfer workspace binding authority or secret values; review the destination workspace before execution.

## Upgrading an existing server

Every workspace you already own moves into **your personal unit**, so it stays exactly as private as it was. A workspace with no owner, created before authentication existed, moves to the root, which is where everyone already reached it.

An upgrade never widens access. Sharing is an explicit act afterwards: move a workspace into a unit, or add people to the unit it is already in.

Older binaries can ignore workspace-provided source markers. Before downgrading, restore a backup from before this configuration existed, or explicitly remove and reconfigure every affected input while running a version that understands it. Do not open slot configuration with an older reader.

## Permission reference

Every guarded action names a scope. These strings appear in the API and are what the UI gates on.

| Scope | Grants |
|---|---|
| `workspace.read` | See the workspace, its board, tasks, and transcripts |
| `workspace.manage` | Owner-only workspace administration, including visibility, relocation, and deletion |
| `workspace.configure` | Author workflows and change ordinary workspace settings and defaults |
| `team.config.manage` | Create and manage team-managed workspace credentials, integrations, and MCP definitions |
| `task.write` | Create, edit, move, assign, archive, delete tasks |
| `session.prompt` | Start or resume a session and message an agent |
| `session.control` | Stop or cancel a running agent |
| `session.exec` | Terminal, shell, file writes, port previews, VS Code, LSP |
| `repository.manage` | Add or remove workspace repositories |
| `secret.manage` | Workspace secrets, integration credentials, and MCP definition management |
| `member.manage` | Add or remove members, transfer ownership |
| `org.members.manage` | Invite, create, disable and re-role users |
| `org.settings.manage` | Org-wide settings and defaults |
| `unit.manage` | Create, rename, move and delete units, and place workspaces in them |
| `org.config.manage` | Org secrets, executors, agent profiles, environments, editors, prompts, notification providers |

`GET /api/v1/authz/scopes` returns this list with descriptions.

## Private compute on a shared board

Workspace membership and executor access are separate. A collaborator can read
a task's history without gaining permission to prompt its agent or open a shell
on another user's private executor. Executor/profile owners and configuration
administrators can use private compute, subject to the workspace permissions
required by the action. A workspace owner alone has no private-compute bypass.
See [Private executors and profiles](executors.md#private-executors-and-profiles)
for ownership controls and inherited restrictions.

## Current limits

- **"Organization" means one tenant.** With the Organizations feature off there is exactly one, implicitly, and its root unit covers everyone on the server. To run one server for several independent teams or customers, see [Organizations](organizations.md).
- **The `guest` role cannot be assigned in the UI yet.** `Settings > Access Control > Users` can change accounts between admin and member only, so assign a guest through the API: `PATCH /api/v1/users/{id}` with `{"role": "guest"}`.
- **Roles are fixed.** There is no custom-role builder; scopes are the extension point and adding one is a code change.
- **No standalone groups.** A unit answers "who is in this team", so a set of people that ignores the tree, like every site reliability engineer across three departments, is not modelled yet.
- **No presence.** There are no cursors, typing indicators, or "who else is viewing" markers.
- **Concurrent prompting is serialized, not blocked.** If two people prompt the same session at once, both messages queue in arrival order and both are attributed. Kandev deliberately does not lock a session to one human: a lock would strand the session when someone closes their laptop.
- **Filesystem and agent credentials are not isolated per user.** As with authentication generally, application-layer scoping is the boundary between users' Kandev data; it does not sandbox the filesystem or per-user agent logins. See the limits in [Authentication & Users](authentication.md).
