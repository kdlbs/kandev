---
title: "Organizations"
description: "Evaluate experimental multi-organization scoping on one Kandev server, including its current isolation gaps."
status: experimental
---

# Organizations

An organization is an experimental **tenant identifier** above users. Normal authorized request paths use it to scope workspaces, tasks, sessions, secrets, and user administration. The current implementation is not yet a hard boundary between mutually untrusting tenants: install-wide system operations have cross-organization gaps, and ordinary WebSocket notification fan-out can fail open on resolution errors. See [Current limits](#current-limits).

Use organizations to evaluate tenant-aware behavior or organize trusted groups on one server. If groups must be isolated from one another, run separate Kandev instances until the current gaps are closed. If everyone on your server is one team, use [Team Access](team-access.md) instead, which is about sharing *within* one organization.

Organizations are an **experimental runtime feature** and are disabled in every shipped profile. They require [authentication](authentication.md); enabling organizations with authentication off is refused, because a tenant boundary with nobody to belong to it is not a boundary. Feature Toggles blocks enabling Organizations while saved **Authentication & users** is off and links to **Settings > System > Installation controls**. Saving Authentication off while Organizations is saved on is blocked with the inverse link to Feature Toggles.

## Quick checklist

1. Enable **Authentication & users** under **Settings > System > Installation controls**, confirm, restart, and complete the setup wizard.
2. Enable **Organizations** in `Settings > System > Feature Toggles` and restart. When changing both features together, save and restart authentication first; when disabling them together, turn organizations off first, then disable authentication under Installation controls.
3. Everything you already had lands in one default organization; the first admin becomes the instance operator.
4. Create further organizations in `Settings > Access Control > Organizations` and give each one its first administrator.
5. Review the current isolation gaps before adding organizations that do not trust one another.

## Enabling

`Settings > System > Feature Toggles`, turn on **Organizations**, restart. Or set the environment variable on a fresh server:

```bash
KANDEV_FEATURES_AUTH=true
KANDEV_FEATURES_MULTI_TENANCY=true
```

On the first boot with the flag on, Kandev migrates itself:

- A single **default organization** is created.
- Existing users and workspaces are put into it. Centrally owned Org secrets receive the default organization idempotently; personal and Shared secret ownership keeps its existing rules.
- The first admin is granted the **instance operator** tier, so the instance is never left with organizations and nobody able to manage them.
- Invitations created before organizations existed (an empty organization ID) are assigned to the default organization, so admins can still list and revoke them.
- Any workspace membership that would straddle two organizations is dropped.

Nothing becomes visible to anyone new. The migration is idempotent, so a second boot changes nothing.

### Recovering an invalid startup

Startup refuses to run when the resolved configuration has **Organizations** on and **Authentication & users** off, whatever source set the values (environment, persisted override, or profile). The error names both features. To repair it without editing the database:

1. Use a protected maintenance environment: bind Kandev to loopback or block remote traffic. While authentication is off, requests receive a synthetic admin identity, including install-wide routes such as backup download.
2. Temporarily force organizations off, for example `KANDEV_FEATURES_MULTI_TENANCY=false`, and stop forcing authentication off with an environment value.
3. Start Kandev in that maintenance environment and enable **Authentication & users** under **Settings > System > Installation controls**.
4. Restart Kandev with authentication enabled. Complete first-admin setup if prompted and verify that you can sign in.
5. Restore the previous value of `KANDEV_FEATURES_MULTI_TENANCY` or remove the temporary override if it was previously unset. Leave `KANDEV_FEATURES_AUTH=false` unset. Restart again.
6. Confirm that anonymous visitors must sign in and that the operator can open Organizations before restoring remote access.

Kandev never silently disables authentication or rewrites stored preferences. If the operator account itself was previously suspended, recover it separately before assuming this path will restore access.

## Two tiers, deliberately separate

| Tier | Manages | Can read your workspaces? |
|---|---|---|
| **Instance operator** | Organization lifecycle and first administrators | **No** |
| **Organization admin** | Users, invites, settings and shared configuration; system routes have install-wide gaps | Only what team access already grants them |

The operator tier is an *administration* tier, not a visibility one. An operator creates and manages organizations, except that the organization their own account belongs to cannot be suspended or deleted. The operator bit by itself grants no permission inside an organization; access to the operator's own workspaces comes from that account's organization and team membership, exactly like everyone else. Install-wide backup, database, storage, and feature-toggle operations are not yet restricted to this tier; org admins currently retain them.

## Managing organizations

`Settings > Access Control > Organizations` is visible only to the instance operator. A non-operator gets a not-found response from those routes, so the page does not appear for them. The entry sits with the other access settings rather than under System, because an organization is a boundary above users; System is for operating the instance. It is hidden entirely until the feature is enabled.

![The Organizations settings page listing Acme Corp with a Default badge and Active status, Globex Industries as Active, and Initech as Suspended. Each row has Add administrator, Suspend or Resume, and a delete action. Above the list is a New organization form and a card explaining what an organization separates.](../screenshots/tenancy-organizations.png)

### Creating one

Create the organization, then give it a first administrator. That second step is not optional bookkeeping: direct account creation inherits the creating admin's organization, so a brand-new organization has no way to get its first user. This operator-only path breaks that circularity. The new admin can then create accounts in that organization, subject to the user-management gaps below.

![A dialog titled "First administrator for Acme Corp" with display name, email and password fields, explaining that an administrator can only create accounts in their own organization so a new organization needs its first one created here.](../screenshots/tenancy-first-admin.png)

### Suspending

Suspension is the reversible lever, for a billing lapse or an investigation. Every session and token for that organization fails closed immediately, running work is refused, and **nothing is deleted**. Resuming restores access exactly as it was.

An operator cannot suspend or delete the organization their own account belongs to. Those controls stay disabled with an explanation, and a direct request returns `409` without changing the organization, its accounts, or sessions. Renaming your own organization remains available, and other organizations keep the full suspend, resume, and delete journeys.

A suspended user is told what actually happened rather than that their password is wrong, so they contact an administrator instead of resetting a credential that works.

![The sign-in form showing the message "Your organization is currently unavailable. Contact your Kandev administrator." beneath a correctly filled email and password.](../screenshots/tenancy-suspended-login.png)

### Deleting

Deletion removes every workspace, task, session and account in the organization. It requires typing the organization's slug verbatim, and the last remaining organization cannot be deleted.

**Deletion is not retroactive across backups.** It is irreversible on the live server, but a backup taken while the organization existed still contains it, secrets included, and restoring that backup brings it back. This is not a temporary gap that a later release closes: erasing an organization from backups already written needs key material kept outside the database snapshot, which is a separate decision with its own recovery tradeoffs.

If you need an organization's data gone from your backups, the lever is deleting the backup files, not waiting for them to age out. Snapshots do not all expire, and one class never does:

| Snapshot | Where it comes from | Does it age out? |
|---|---|---|
| `kandev-*.db` | Written automatically before an upgrade migration | Only the newest two survive, and only pruned on a boot that changes version |
| `manual-*.db` | `Settings > System > Data & Logs > Backups` or database cleanup backup preparation | **Never.** Delete it deliberately |
| `kandev-pre-reset-*.db` | Factory Reset | Excluded from the Backups delete action on purpose, since it is the lifeline if a reset goes wrong |

A manual snapshot, whether created from Backups or by cleanup backup preparation, is exactly what a careful operator takes right before a destructive deletion, and it will hold that organization indefinitely. Remove it from `Settings > System > Data & Logs > Backups`, or from the `backups/` directory beside the database.

![A confirmation dialog titled "Delete Globex Industries" warning that this removes every workspace, task, session and account in the organization and cannot be undone, with a field to type the slug to confirm.](../screenshots/tenancy-delete-confirm.png)

## What the boundary looks like in use

Two organizations on one server. Ana is in Acme; her team's board is shared with her whole organization through [team access](team-access.md).

![Acme's kanban board seen by Bruno Costa, showing three Acme tasks.](../screenshots/tenancy-acme-board.png)

Gary is an administrator of Globex on the **same server**. In workspace and task views, he sees his own organization. Acme's org-visible workspace is not merely hidden from him; guarded domain reads return not found. This example does not cover the Users, System, or WebSocket notification gaps listed below.

![Globex's kanban board seen by Gary Vasquez, showing only the Globex Secret Project workspace and one Globex task.](../screenshots/tenancy-globex-board.png)

## How normal domain access is scoped

- **Your organization comes from your account, never from the request.** Guarded domain routes do not accept an organization selector that moves the caller between tenants. There is no organization switcher, and one person belongs to exactly one organization; someone who needs two uses two accounts.
- **The tenant check runs before any workspace role.** For guarded workspace reads and actions, a workspace in another organization is unreachable by an org admin, by the instance operator, and even by a stale membership row.
- **It fails closed.** An account somehow carrying no organization reaches nothing while the feature is on, rather than matching everything.
- **New accounts inherit their creator's organization.** Admin-created users and invite links both carry the minting admin's organization, so accepting an invite can never place someone in a tenant the inviter cannot see.
- **Email is unique across the whole server**, not per organization. One address is one person, which is why signing in needs no organization picker.
- **User administration is organization-scoped.** An organization admin lists, creates, invites, revokes invites, promotes, demotes, enables, and disables accounts only inside their own organization. A target in another organization is treated as missing (`404`) and its sessions and tokens are left untouched; a foreign invite is treated as missing without revocation. The last active admin guard is evaluated inside one organization, so an administrator in another organization does not satisfy it. With Organizations off, account administration keeps the previous single-team behavior even though stored organization IDs are retained.

## Current limits

These are real and worth knowing before you put two untrusting groups on one server.

- **Do not use one instance as a hard boundary between untrusted tenants yet.** Install-wide backup, database, storage, and runtime-feature mutations still use the org-admin settings scope rather than the instance-operator tier, so an org admin can affect other tenants or download a backup containing their data. User administration is organization-scoped, but it is not a substitute for these install-wide controls.
- **Ordinary WebSocket notification fan-out is not fail-closed.** Workspace-aware delivery normally narrows recipients by reach, but its regular path falls back to global delivery if reach and owner resolution both fail. Selected sensitive notifications use a fail-closed path; the general notification stream does not yet provide a hard tenant boundary. See [WebSocket API](websocket-api.md#emitted-notifications-and-recipients).
- **Org-owned secrets use exact tenant identity; personal and Shared secrets keep their existing scopes.** Enabling Organizations assigns existing centrally owned Org rows to the default organization. Disabling it does not reclassify tenant-owned rows as unscoped. No per-organization encryption keys are implemented: the instance master key still protects all stored values. See [Org secrets](team-access.md#org-secrets).
- **Org-secret upgrades are additive, not downgrade compatible.** Back up the database and matching `master.key` before upgrading. An older binary may not understand the new ownership or task-exposure restrictions; restore a matching pre-upgrade backup to downgrade. Portable references carry no values or workspace eligibility policy. Review and repair them against target-side access before enabling imported automation.
- **Filesystem and agent credentials are shared.** Worktrees and clones live under one `~/.kandev` tree owned by the OS user running Kandev, and agent CLI logins (`gh auth`, `claude login`, provider API keys) authenticate as that OS user. Organizations are an **application-layer** boundary over Kandev's data: they are not a sandbox. Two organizations that must not share agent credentials need separate Kandev instances or separate OS users today.
- **Executors and agent profiles are still instance-wide.** They are shared configuration, and sharing a profile does not grant access to its personal or Org credentials. Credentials are checked separately at use.
- **No per-organization billing, quotas or usage metering.** Suspension is the only lever.
- **No per-organization export or backup.** Backups are instance-wide and contain every organization.
- **No supported cross-organization collaboration**, by design: no shared workspaces, no moving a user or workspace between organizations, and no cross-organization search.
- **Users cannot be moved between organizations.** Moving a person would leave their workspaces behind in the old tenant.

## Turning it off

Flip the toggle off and restart. Organization assignments are retained, so re-enabling restores the previous boundary without another migration. With it off, the instance behaves as a single organization again: the Organizations page disappears and account administration returns to the unscoped single-team behavior. Retained organization IDs are not treated as active tenancy while the feature is off.
