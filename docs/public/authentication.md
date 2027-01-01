---
title: "Authentication & Users"
description: "Enable opt-in authentication, manage users and invites, and use personal access tokens on a shared Kandev server."
---

# Authentication & Users

Kandev ships as a single-user local tool with authentication **disabled**: nothing changes for laptop installs. When several people share one Kandev server, enable authentication to give each person their own account and their own private workspaces.

Authentication is a **supported opt-in runtime control** and is disabled in every shipped profile. Its stable switch lives under **Settings > System > Installation controls**, not Feature Toggles, and there is no separate "Authentication" configuration page.

## Quick checklist

1. Keep authentication off only for a single-user laptop bound to loopback or another private listener.
2. For any server reachable by other users or networks, enable **Authentication & users** and restart.
3. Create the first admin immediately after setup mode appears.
4. Use personal access tokens for scripts and external MCP clients.
5. Keep TLS, filesystem permissions, and agent credentials as separate security boundaries.

## What changes when authentication is on

- By default, people sign in with email and password. Browser sessions last 30 days (sliding) and can be revoked from `Settings > Account`. The signed-in user is shown in the bottom-left of the sidebar, with a log-out menu.
- **Workspaces become per-user by default.** You only see workspaces you own, including their tasks, sessions, repositories, terminals, previews, and live updates. Existing data is assigned to the admin created during setup. A workspace can then be shared with colleagues on purpose: see [Team Access](team-access.md).
- Secrets are per-user. A **Global** secret is user-global across that user's workspaces; a **Workspace** secret belongs to one of their workspaces. With authentication disabled, Global is install-global. Executor configurations are shared by default and can have a private owner; agent profiles remain shared. They can reference Global secrets only; repositories may bind Global or same-workspace secrets.
- With Organizations off, admins manage users and instance settings but do **not** see other users' private workspaces. With Organizations on, org admins manage users inside their own organization and the separate instance operator manages organizations; neither role grants workspace visibility. Install-wide system administration still has tenant-boundary gaps; see [Limitations](#limitations).
- Programmatic clients (external MCP, scripts) authenticate with personal access tokens. Agents outside Kandev can use a workspace-scoped external agent token on `/api/v1/external` instead.

## Sharing work with a team

Authentication makes each person's work private. To give a team a shared board without a shared login, see [Team Access](team-access.md): workspace visibility, member roles, and scoped permissions.

## Enabling authentication

**From the UI:** open `Settings > System > Installation controls`, turn on **Authentication & users**, review the access-risk confirmation, and confirm. After restart the instance is in setup mode: the setup wizard appears and the account you create becomes the admin. All existing workspaces, settings, and secrets carry over to that admin. Enabling warns that the first visitor can claim administrator access and that host files and agent credentials may remain shared; keep setup private until it completes.

**From the environment** (fresh servers, Docker, Kubernetes): set

```bash
KANDEV_FEATURES_AUTH=true
```

The instance boots into setup mode and the **first visitor** creates the admin account. Complete the wizard immediately after deploying. When the flag is forced on by the environment variable, it cannot be turned off from the UI.

To turn authentication **off** again, an admin turns the control off under **Settings > System > Installation controls** and confirms the warning that anyone who can reach the installation can access it after restart without signing in. Ownership data is retained. Alternatively unset the environment variable and restart. Organizations must be turned off first when both are saved on; the two settings pages link to each other's prerequisite.

A server that listens on non-loopback interfaces with authentication disabled logs a startup warning.

## Single sign-on

On servers with **Settings > Single sign-on**, a local operator can prepare a provider and decide who can sign in. The provider verifies identity. Kandev checks admission rules and maps provider groups to roles. Saving a draft keeps the current sign-in method in place.

1. **Configure a provider plugin.** For OpenID Connect (OIDC), install a compatible [authentication plugin](plugins.md) in **Settings > Plugins**. Register a confidential client with your identity provider. Store its secret in the plugin settings.
2. **Create a draft.** In **Settings > Single sign-on**, enter the installed plugin and provider IDs, the exact issuer URL, authorization endpoint, client ID and group claim. Enter the secret reference, never the secret value. Choose the instance or a specific organization.
3. **Choose who can join.** Add at least one exact email domain or group ID. Subdomains need separate entries. Confirm your local password and select **Create draft**.
4. **Register the callback.** Copy the callback URL from the saved draft to the provider’s allowed redirect URLs. Check the issuer and client ID against the plugin settings.
5. **Review access.** Map groups to units and roles. Review administrator groups separately. Check that the selected claim source returns the complete set of groups used by your rules, including an empty list when none apply. Verify local recovery before approving coverage.

Saving a live policy revokes existing managed access for that provider. Changing the required groups also pauses provider sign-in until you approve the new set. On a server still using legacy sign-in, approval prepares the configuration for a separate switch.

Members can connect an existing account in **Settings > Profile & password**. Sign in through SSO to receive or refresh managed access. Manual membership survives expiry or revocation of a managed role. If the provider is unavailable, use your local password or contact your operator.

### Prepare Team SSO storage after the rollback window

Ordinary startup keeps legacy storage at auth 1 / grants 1. You can return to v0.110.0 on the same database while it stays at 1/1. Existing 2/2 and 3/2 installations also start unchanged in legacy mode, but v0.110.0 cannot open them. Only 3/2 makes the draft controls available. Production startup refuses active mode on all three profiles.

The explicit `prepare-sso` maintenance command adds the newer SSO storage needed for staged controls. It does not activate provider sign-in. Once preparation commits, official v0.110.0 will refuse to start the database, even if Team SSO remains in legacy mode.

Stop every Kandev process that uses the database, including other hosts. First inspect the selected home without changing the database:

```bash
kandev maintenance auth prepare-sso --home-dir /path/to/kandev-home
```

Use the same file-backed configuration, data directory and service account as the stopped host. Preserve the environment settings and installed binaries separately. For PostgreSQL, install `pg_dump` and `pg_restore` tools that match your server version. Kandev tests this with PostgreSQL 19; other versions are not refused. The application role must own the SSO tables. Supply a separate maintenance superuser on a trusted endpoint. Enter its password at the terminal.

```bash
kandev maintenance auth prepare-sso --home-dir /path/to/kandev-home --recovery-user kandev_maintenance
```

The inspection prints the exact target and a confirmation token. After checking both, prepare the same target while every host remains stopped:

```bash
kandev maintenance auth prepare-sso \
  --home-dir /path/to/kandev-home \
  --execute \
  --confirm-target <token-from-inspection> \
  --confirm-offline \
  --accept-no-v0-110-rollback
```

Add `--recovery-user <name>` to the PostgreSQL command. The command keeps a private backup under `<home>/maintenance/sso-preparation/`, restores it to an isolated target, and compares schema and stored rows before preparing auth 3 / grants 2 in one transaction. It retains the configuration, `master.key` and plugin files with the backup. Protect this directory as you would the original data directory. A valid 3/2 database in legacy mode is already prepared and needs no write.

### Recover an interrupted preparation

1. Keep all writers stopped. On PostgreSQL, preparation temporarily closes new connections to the target. If interrupted, have a DBA check the recorded database name, cluster and OID from the control database. Once the maintenance process has exited, restore the original `ALLOW_CONNECTIONS=true` setting on that exact target if needed.
2. Run the inspection command again, including after a lost response. If the original pair remains, verify the cause and retry with a fresh confirmation. If you see 3/2 in legacy mode, restart the compatible host. Leave active, malformed or unknown profiles untouched for investigation. Never edit version markers.
3. For an older interrupted upgrade at 2/1, 3/1, 1/2 or auth 2 or 3 with grants absent, run explicit preparation to finish the missing steps. Prefer forward recovery. Preparation never switches login authority.
4. If you must recover from backup, quarantine the complete live target and any SQLite WAL and SHM files. Restore `database.sqlite` to a new path or use `pg_restore --exit-on-error` into an empty isolated database under the application owner. Restore the matching configuration, master key and plugin files privately. Keep outbound activity disabled and compare the schema and data with the recorded source. An interrupted backup still needs preparation.
5. Check login mode, credentials, sessions and access with a compatible host. Reconcile any writes made since the backup before switching to the recovered copy. Keep both copies until verification and reconciliation are complete.

## Users and invites

`Settings > Access Control > Users` (admin only):

- **Invite links**: mint a tokenized URL (`/invite?token=…`) and share it out of band. Optional pinned email, member or admin role, single use, 7-day default expiry. No email server needed.
- **Direct creation**: create an account with a password yourself.
- **Disable / role changes**: disabling a user immediately revokes their sessions and tokens. The last active admin cannot be demoted or disabled.

Roles are `admin`, `member`, and `guest`. With Organizations off, an admin manages users and system settings. With Organizations on, membership roles are associated with an organization and the instance operator tier is separate. An organization admin lists and changes only accounts in their own organization; another organization's accounts are treated as missing, and the last active admin guard counts only local administrators. See [Organizations](organizations.md). A guest reaches only explicitly shared workspaces. The current Users page changes accounts between admin and member; assign the API-only guest role as described in [Team Access](team-access.md#current-limits).

With Organizations off, install-wide data in `Settings > System > Data & Logs` and `Settings > System > Storage` follows the same admin/member split. Members can read the Database and Logs tabs, the backup listing, and the Host and Office retention tabs. Creating, downloading, restoring, and deleting a backup is admin only, because a backup is a copy of the whole database and downloading one would export every user's workspaces. Changing storage settings, adopting a Go cache, and running an analysis, cleanup, or quarantine restore/purge are admin only for the same reason database vacuum, optimize, and reset are: they act on the whole install. With Organizations enabled, org admins currently retain these install-wide capabilities; they are not yet restricted to the instance operator.

## Personal access tokens

`Settings > Account > API Tokens`. Tokens look like `kandev_pat_…`, are shown **once** at creation, and are sent as a bearer header:

```bash
curl -H "Authorization: Bearer kandev_pat_..." https://kandev.example.com/api/v1/workspaces
```

External MCP clients (Claude Code, Cursor connecting to `/mcp`) must be configured with a PAT once authentication is enabled. WebSocket clients that cannot send headers can pass `?token=<PAT>` on the connection URL.

Personal access tokens default to **No expiration**. During creation, choose 7, 30, or 90 days, enter 1 to 365 whole days, or choose **No expiration**. The dialog shows an estimated local expiry for finite lifetimes or **Valid until revoked** for unlimited access. The one-time result and the token list show the saved expiry or **No expiration**. Existing tokens keep the lifetime they were issued with; revoke any token you no longer trust.

**External agent tokens** are separate from personal access tokens. Create one from the same page by choosing **External agent**, then select one workspace and an access level. The token uses the `kandev_agent_` prefix and works only on `/api/v1/external`. It defaults to 30 days; choose another preset, 1 to 365 custom days, or **No expiration** only when persistent automation needs it. No-expiration tokens remain revocable and Kandev still checks the owner's current permissions on every request. The token is rejected by browser, regular HTTP, WebSocket, External MCP, Office, and token-management routes. See [External agent access](external-agent-access.md) for the API, the portable skill, the remote CLI, and the proxy setup.

With authentication enabled, user-facing Office API routes accept the same PAT bearer header. Office applies the authenticated user's workspace permissions; if both a PAT and a valid session cookie are sent, the session cookie takes precedence. With authentication disabled, Office treats a PAT-shaped bearer as if no bearer was sent. Office runtime routes require an agent JWT.

## When credential storage is unavailable

Kandev distinguishes a rejected credential from a verification dependency it cannot read. A missing, malformed, expired, or revoked session or token still returns `401` on a protected route, with `WWW-Authenticate: Bearer`. A database read failure for the credential, account, or organization returns instead:

```http
HTTP/1.1 503 Service Unavailable
Content-Type: application/json

{"error":"authentication temporarily unavailable","code":"persistence_unavailable"}
```

A `503` does not carry `WWW-Authenticate`, does not clear the session cookie, and does not revoke the credential. Keep the browser session and retry the request after storage recovers: the same cookie or PAT authenticates again without another login. The same contract applies to WebSocket upgrades, `?token=<PAT>` query credentials, and port-preview forwarding.

Requests whose session or PAT lookup remains unresolved after credential fallback receive `503` even on a public or deferred path, so an outage is not projected as an anonymous user or rewritten as a `401` downstream. A successfully verified fallback credential still authenticates the request. Credentialless health and readiness probes, and requests without a Kandev session or PAT, keep their existing behavior.

Operators can find failed verification reads in the backend log under the `auth.credential_lookup_failed` event. Its bounded fields identify the credential kind, lookup operation, and error category; raw tokens, cookies, hashes, database URLs, headers, and database error text are never logged.

## Endpoints that stay public

`/health` (liveness probes) and `/ready` (readiness probes), the login/setup/invite pages, `GET /api/v1/features`, and self-authenticating webhook receivers (automation webhooks with `X-Webhook-Secret`, office channel HMAC webhooks). Everything else requires a session or token.

Plugin webhooks (`/api/plugins/{id}/webhooks/{key}`) are **not** public by default: a plugin's manifest must explicitly declare `webhooks[].public: true` for that specific webhook to accept anonymous requests. Unflagged webhooks require a session or PAT like any other endpoint. See [Plugin manifest reference](plugins-manifest.md).

## Multiple instances on one host

Browsers match cookies by host and ignore the port. Kandev adds the port to its instance-identity cookie names when the host uses a non-default port:

| Cookie name | Name on a non-default port |
| --- | --- |
| `kandev_session` | `kandev_session_<port>` |
| `kandev-active-workspace` | `kandev-active-workspace_<port>` |
| `office-active-workspace` | `office-active-workspace_<port>` |

Default ports follow the URL scheme. HTTP `:80` and HTTPS `:443` use plain cookie names. HTTP `:443` and HTTPS `:80` keep the port suffix. This keeps sessions and workspace selections separate across instances on different ports.

**Reverse proxies must preserve the browser hostname.** The CORS and WebSocket origin gate compares the browser's `Origin` hostname with the request `Host`. It ignores `X-Forwarded-Host` and ports.

- Preserve the full public `Host`, or rewrite only its port and send the correct `X-Forwarded-Host`.
- Kandev reads that forwarded header only from peers in `KANDEV_TRUSTED_PROXIES`, the same list used for `X-Forwarded-For`.
- Rewriting a non-loopback hostname returns 403 before authentication. A loopback alias such as `localhost` to `127.0.0.1` passes this gate.

**Session-cookie migration.** Old auth-enabled builds conflict with each other via the shared unprefixed `kandev_session`; an upgraded instance ignores the legacy session token and requires one re-login (the new build never reads the unprefixed session cookie, so this holds on rollback and re-upgrade too). Workspace selections keep their validated legacy read fallback, so a pre-upgrade selection survives.

A custom `auth.cookieName` disables automatic port isolation. It must be unique per cookie host. See [configuration](configuration.md#authentication-office-plugins-and-feature-flags).

- An explicit `auth.cookieName: kandev_session` keeps the old shared-name behavior. Remove it to use port isolation.
- A custom name does not change the origin gate, which checks hostnames.
- HTTP `:80` and HTTPS `:443` both use plain names. This mechanism does not isolate those two default-port instances.

## What is isolated

When authentication is on, guarded workspace reads and actions are available only to its owner and users who can reach it through [Team Access](team-access.md). Other users receive "not found" even if they know the ID. This covers workspaces, tasks, workflows, sessions, plans, walkthroughs, terminals, VS Code, port previews, git snapshots, Workspace secrets, repository bindings, **and the workspace's third-party integration settings (GitHub/GitLab/Jira/Linear/Sentry/Azure) and automations**. A user's Global secrets are also private to that user. Admin and operator management authority does not reveal workspaces or secrets they cannot otherwise reach.

Shared across the instance by default: executor configurations, agent profiles, environments, editors, prompts, and system pages. Executor and profile owners can restrict their configuration and compute access to themselves and configuration administrators. See [Private executors and profiles](executors.md#private-executors-and-profiles).

## Limitations

- **Multi-org system administration is not operator-exclusive.** Backup, database, and storage mutations, runtime feature-toggle changes, and shared configuration mutations (including saved prompts) currently use org-admin scopes, not the instance-operator tier. An org admin can therefore affect install-wide behavior, including prompt instructions used by other organizations, and can download backups that contain their data. User administration itself is organization-scoped; see [Organizations](organizations.md#current-limits).
- **WebSocket notification routing is not a strict access boundary.** Workspace-aware fan-out normally narrows recipients by reach, but the regular path falls back to global delivery if reach and owner resolution both fail. See [WebSocket API](websocket-api.md#emitted-notifications-and-recipients).
- **Filesystem and agent credentials are not isolated.** Worktrees and repositories live under one `~/.kandev` tree owned by the OS user running the backend, and agent CLI logins (`gh auth`, `claude login`, provider API keys) authenticate as that OS user, so all app-users share the same on-disk agent credentials, and anyone with shell access to the server can read all files. Authentication isolates users' kandev *data* at the application layer, not the filesystem or per-user agent auth. For hard isolation of agent credentials, run a separate kandev instance per user (or use OS-level access control / sandboxed executors).
- Authentication does not replace TLS. Terminate HTTPS in front of Kandev (the session cookie is marked `Secure` when the request arrives over TLS or `X-Forwarded-Proto: https`).
