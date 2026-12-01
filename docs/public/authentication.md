---
title: "Authentication & Users"
description: "Enable opt-in authentication, manage users and invites, and use personal access tokens on a shared Kandev server."
status: experimental
---

# Authentication & Users

Kandev ships as a single-user local tool with authentication **disabled**: nothing changes for laptop installs. When several people share one Kandev server, enable authentication to give each person their own account and their own private workspaces.

Authentication is an **experimental runtime feature toggle** and is disabled in every shipped profile. It uses the same system as the other feature flags, so there is no separate "Authentication" configuration page.

## Quick checklist

1. Keep authentication off only for a single-user laptop bound to loopback or another private listener.
2. For any server reachable by other users or networks, enable **Authentication & users** and restart.
3. Create the first admin immediately after setup mode appears.
4. Use personal access tokens for scripts and external MCP clients.
5. Keep TLS, filesystem permissions, and agent credentials as separate security boundaries.

## What changes when authentication is on

- Sign in with email and password or an [approved single sign-on provider](#single-sign-on). Browser sessions last 30 days (sliding) and can be revoked from **Settings > Account**.
- **Workspaces become per-user by default.** You only see workspaces you own, including their tasks, sessions, repositories, terminals, previews, and live updates. Existing data is assigned to the admin created during setup. A workspace can then be shared with colleagues on purpose: see [Team Access](team-access.md).
- Secrets are per-user. A **Global** secret is user-global across that user's workspaces; a **Workspace** secret belongs to one of their workspaces. With authentication disabled, Global is install-global. Executor configurations are shared by default and can have a private owner; agent profiles remain shared. They can reference Global secrets only; repositories may bind Global or same-workspace secrets.
- With Organizations off, admins manage users and instance settings but do **not** see other users' private workspaces. With Organizations on, org admins manage organization-scoped resources and the separate instance operator manages organizations; neither role grants workspace visibility. The experimental multi-org path still has tenant-boundary gaps in user and system administration; see [Limitations](#limitations).
- Programmatic clients (external MCP, scripts) authenticate with personal access tokens.

## Sharing work with a team

Authentication makes each person's work private. To give a team a shared board without a shared login, see [Team Access](team-access.md): workspace visibility, member roles, and scoped permissions.

## Enabling authentication

**From the UI:** Open **Settings > System > Feature Toggles**, turn on **Authentication & users**, and restart. An uninitialized instance shows the setup wizard. Create the first admin with a password or an approved SSO setup provider. Existing workspaces, settings, and secrets carry over to that admin. Restarting or toggling authentication does not reopen completed setup.

**From the environment** (fresh servers, Docker, Kubernetes): set

```bash
KANDEV_FEATURES_AUTH=true
```

On a fresh server, the first eligible visitor can claim setup. Complete it immediately on a private listener before exposing the deployment. An environment pin cannot be changed through the UI.

The applied mode determines who can set or clear **Authentication & users** and **Organizations**. With authentication off, use the local unauthenticated settings or the host environment. With authentication on and Organizations off, a real settings-managing admin can change them. With Organizations on, only an instance operator can change them, including turning Organizations off. Turn Organizations off before disabling authentication. Existing ownership data is retained. Other toggles retain their own authority rules.

A server that listens on non-loopback interfaces with authentication disabled logs a startup warning.

## Users and invites

`Settings > Access Control > Users` (admin only):

- **Invite links**: mint a tokenized URL (`/invite?token=…`) and share it out of band. Optional pinned email, member or admin role, single use, 7-day default expiry. No email server needed.
- **Direct creation**: create an account with a password yourself.
- **Disable / role changes**: disabling a user immediately revokes their sessions and tokens. The last active admin cannot be demoted or disabled.

Roles are `admin`, `member`, and `guest`. With Organizations on, the Users API currently lists across organizations but rejects cross-organization role and status writes. An instance operator does not automatically gain access to other organizations' workspaces. A guest reaches only explicitly shared workspaces; see [Team Access](team-access.md#current-limits) for role assignment.

With Organizations off, install-wide data in `Settings > System > Data & Logs` and `Settings > System > Storage` follows the same admin/member split. Members can read the Database and Logs tabs, the backup listing, and the Host and Office retention tabs. Creating, downloading, restoring, and deleting a backup is admin only, because a backup is a copy of the whole database and downloading one would export every user's workspaces. Changing storage settings, adopting a Go cache, and running an analysis, cleanup, or quarantine restore/purge are admin only for the same reason database vacuum, optimize, and reset are: they act on the whole install. With Organizations enabled, org admins currently retain these install-wide capabilities; they are not yet restricted to the instance operator.

## Personal access tokens

`Settings > Account > API Tokens`. Tokens look like `kandev_pat_…`, are shown **once** at creation, and are sent as a bearer header:

```bash
curl -H "Authorization: Bearer kandev_pat_..." https://kandev.example.com/api/v1/workspaces
```

External MCP clients (Claude Code, Cursor connecting to `/mcp`) must be configured with a PAT once authentication is enabled. WebSocket clients that cannot send headers can pass `?token=<PAT>` on the connection URL.

With authentication enabled, user-facing Office API routes accept the same PAT bearer header. Office applies the authenticated user's workspace permissions; if both a PAT and a valid session cookie are sent, the session cookie takes precedence. With authentication disabled, Office treats a PAT-shaped bearer as if no bearer was sent. Office runtime routes require an agent JWT.

## Single sign-on

Use the official OIDC adapter once its approved package is available, or
an adapter implementing the [host-owned v2 contract](plugins-manifest.md).
An installed adapter does not authorize sign-in by itself.

1. Set `KANDEV_AUTH_CANONICAL_ORIGIN` to the exact public HTTPS origin,
   including a non-default port if used, with no trailing slash or path.
   Configure the reverse proxy and its trusted peer list before proceeding.
2. With the server on a private listener, install a verified archive.
   Set **Issuer URL**, **Client ID**, and **Client secret** in the adapter
   configuration. If the first authenticated boot will enable Organizations,
   set `auth.nativePluginApprovals` in host startup configuration to include
   that exact archive SHA-256. Pre-auth installation does not approve native
   bytes for operator-only startup.
3. In **Settings > System > Single sign-on**, approve the exact issuer and
   authorization endpoint from the discovery document. Copy the displayed
   callback to your IdP as an exact redirect URI. For the official adapter
   it is `https://YOUR-KANDEV-HOST/api/v1/auth/sso/callback/kandev-plugin-oidc/oidc`.
   Select the organization or stage the future default organization before
   first setup. Save and enable the provider.
4. Configure an exact IdP `groups` value to map to `admin` if using SSO for
   first setup. The fallback role cannot be admin. Grant membership only to
   people authorized to administer this instance; group owners control that
   grant. For an existing deployment, sign in with a password and use
   **Settings > Account > Security > Connect** to link your own identity.
   Kandev never links an account based on a matching email address alone.
5. Test sign-in from a separate browser profile before restricting passwords.
   Keep at least one active authority with a recovery password: a deployment
   admin without Organizations, or an instance operator with Organizations.

### Configure the identity provider

Use an OIDC **confidential web client**, authorization code flow with PKCE
`S256`, and a query-mode callback. The official adapter requests `openid`,
`profile`, and `email`. It reads `email`, the boolean `email_verified`, and
the optional string-array `groups` from the ID token or UserInfo. Configure
the groups claim in the provider rather than adding an arbitrary scope.

| Provider | Client configuration |
| --- | --- |
| Authentik | Create an OAuth2/OpenID provider and attach it to the application. Use the application's issuer from its discovery document. Inspect the `email` scope mapping and ensure it sets a boolean `email_verified` based on a verification process you trust. Add the approved groups through a profile scope mapping. Do not assume a default mapping marks email verified. |
| Keycloak | Create an OpenID Connect client under the intended realm, enable client authentication and standard flow, and set the exact Valid Redirect URI. Set PKCE to `S256` and map group membership to `groups`; use the exact returned value, including any leading `/`. |
| Microsoft Entra ID | Use a tenant-specific v2.0 issuer from discovery. Add a **Web** redirect URI and a client secret. Configure an ID-token groups claim for the selected application; use its emitted group IDs. Claims that require a separate directory lookup are not accepted as groups. Verify the email claim before enabling admission. |
| Okta | Create an OIDC Web Application with authorization code enabled. Use its assigned authorization server's discovery issuer and configure a `groups` claim for the users assigned to the app. Verify that the claim is present in the ID token or UserInfo. |
| Google | Create a **Web application** OAuth client and add the exact authorized redirect URI. Use the issuer and authorization endpoint from Google's discovery document. Google does not provide the required `groups` array through standard sign-in; use password setup and link an existing admin instead of relying on Google for first-admin setup. |

Check the issuer, email verification, and group values on a dedicated test
account before enabling provisioning. Do not enable **Trust unverified
email** unless the selected IdP and tenant independently enforce email
ownership. Do not publish sample tokens, client secrets, or authorization codes.

### Restrict or restore password sign-in

In **Settings > System > Single sign-on**, choose **Everyone**, **Admins**,
or **Nobody**. A restriction needs a successful sign-in on the current
provider configuration and a recovery authority with a password. With
**Admins**, the password form is under **Administrator sign-in**. If no
provider is offered under **Nobody**, Kandev falls back to **Admins**.
Existing sessions and PATs are not disabled by this setting; excluded password
invites are neither accepted nor consumed.

Before disabling, uninstalling, or replacing the endpoints of an in-use
provider, restore **Everyone** and arrange another sign-in method for
affected passwordless accounts. Confirm the warning in Settings. Endpoint
replacement removes existing links; reconnect deliberately from Security.
Disabling or replacing the adapter closes its provider approval until an
authority reviews and re-enables it.

For deliberate outage recovery, restart with `KANDEV_AUTH_LOCAL_LOGIN=all`.
The override is read-only in Settings until removed. If an active SSO authority
has no local password, stop the server and run `kandev auth recover-password
--user-id ID` against the same configured database and tenancy mode. The
command requires a terminal and a completed setup, resets only that account's
password, and revokes its sessions. It cannot grant a role, create an account,
or reopen setup. If there is no eligible active authority, keep the server
closed and restore a verified known-good snapshot.

## Upgrading across the SSO session cutover

Stop old Kandev processes before upgrading. Keep a verified backup of the
configured database and plugin state outside automatic backup rotation.
Record the database target, backup digest, and old binary version. The first
startup on the new version forces a one-time browser sign-in. PATs and the
durable setup marker remain valid. Legacy adapter links are isolated; use
Security to connect a v2 identity again.

The backend logs `sso_cutover=committed` before continuing startup. This is
not a readiness signal. If startup fails, use the read-only diagnostic
`scripts/sso-cutover-status` from the matching Kandev source checkout:

- SQLite: `scripts/sso-cutover-status sqlite "$database_path" "$recorded_canonical_path"`
  uses `sqlite3` and `jq` to verify the file and inspect the marker on one connection.
- PostgreSQL: verify the configured server independently. Use the same
  application connection settings, including `PGOPTIONS`. Record
  `current_database()`, `session_user`, `current_user`, and `current_schema()`
  from a read-only connection before upgrading. To inspect the marker, run
  `scripts/sso-cutover-status postgres --server-target-verified "$database" "$login" "$role" "$schema"`.

The matching read-only SQL:

```sql
-- SQLite (sqlite3 -readonly, after checking PRAGMA database_list)
SELECT EXISTS (SELECT 1 FROM main.sqlite_schema
  WHERE type = 'table' AND name = 'auth_sso_v2_cutover_completed');

-- PostgreSQL (psql -X -v ON_ERROR_STOP=1, in a read-only transaction)
SELECT CASE
  WHEN current_database()::text IS DISTINCT FROM :'auth_database'
    OR session_user::text IS DISTINCT FROM :'auth_user'
    OR current_user::text IS DISTINCT FROM :'auth_role'
    OR current_schema()::text IS DISTINCT FROM :'auth_schema'
  THEN 'unknown'
  WHEN EXISTS (
    SELECT 1 FROM pg_catalog.pg_tables
    WHERE schemaname = :'auth_schema' AND tablename = 'auth_sso_v2_cutover_completed'
  ) THEN 'committed'
  ELSE 'not_committed'
END;
```

Verify the server, role and readable schema before using the PostgreSQL
result. A wrong target or failed/inaccessible read is `unknown`, not marker
absence. If the marker is absent on the verified target, repair the failed
startup and retry with v2; marker absence does not prove that earlier
migrations rolled back.

The result is `committed`, `not_committed`, or `unknown` (exit 2). A failed
startup does not prove that the migration rolled back. If it committed,
retry with the new binary. To downgrade, stop all writers and restore the
identified pre-upgrade database and plugin snapshot before starting the old
binary. Do not mix writers from both versions.

## When credential storage is unavailable

Kandev distinguishes a rejected credential from a verification dependency it cannot read. A missing, malformed, expired, or revoked session or token still returns `401` on a protected route, with `WWW-Authenticate: Bearer`. A database read failure for the credential, account, or organization returns instead:

```http
HTTP/1.1 503 Service Unavailable
Content-Type: application/json

{"error":"authentication temporarily unavailable","code":"persistence_unavailable"}
```

A `503` does not carry `WWW-Authenticate`, does not clear the session cookie, and does not revoke the credential. Keep the browser session and retry the request after storage recovers: the same cookie or PAT authenticates again without another login. The same contract applies to WebSocket upgrades, `?token=<PAT>` query credentials, and port-preview forwarding.

Requests whose session or PAT lookup remains unresolved after credential fallback receive `503` even on a public or deferred path, so an outage is not projected as an anonymous user or rewritten as a `401` downstream. A successfully verified fallback credential still authenticates the request. Credentialless health and readiness probes, and requests without a Kandev session or PAT, keep their existing behavior.

The exception is an exact browser `GET` to
`/api/v1/auth/sso/start/{plugin}/{provider}` or
`/api/v1/auth/sso/callback/{plugin}/{provider}` on `auth.canonicalOrigin`
(`KANDEV_AUTH_CANONICAL_ORIGIN`). These paths use read-only session
verification without PAT fallback. During startup or a required-storage
failure they show a localized, standalone `503` page with no redirect or
cookie change. The setting must be an HTTPS origin without a path. Behind a
reverse proxy, only configured trusted peers may supply the forwarded scheme
and authority. Configuring an origin alone does not enable plugin sign-in.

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

A custom `auth.cookieName` sets the base session-cookie namespace and disables automatic port isolation. Canonical browser credential slots add host-owned suffixes; the configured value is not the exact name of every session cookie. Use a unique base per cookie host. See [configuration](configuration.md#authentication-office-plugins-and-feature-flags).

- An explicit `auth.cookieName: kandev_session` keeps the old shared-name behavior. Remove it to use port isolation.
- A custom name does not change the origin gate, which checks hostnames.
- HTTP `:80` and HTTPS `:443` both use plain names. This mechanism does not isolate those two default-port instances.

## What is isolated

When authentication is on, guarded workspace reads and actions are available only to its owner and users who can reach it through [Team Access](team-access.md). Other users receive "not found" even if they know the ID. This covers workspaces, tasks, workflows, sessions, plans, walkthroughs, terminals, VS Code, port previews, git snapshots, Workspace secrets, repository bindings, **and the workspace's third-party integration settings (GitHub/GitLab/Jira/Linear/Sentry/Azure) and automations**. A user's Global secrets are also private to that user. Admin and operator management authority does not reveal workspaces or secrets they cannot otherwise reach.

Shared across the instance by default: executor configurations, agent profiles, environments, editors, prompts, and system pages. Executor and profile owners can restrict their configuration and compute access to themselves and configuration administrators. See [Private executors and profiles](executors.md#private-executors-and-profiles).

## Limitations

- **Multi-org user listings are not fully tenant-scoped.** The Users API still lists across organizations, but cross-organization role and status changes are rejected.
- **Multi-org system administration is not operator-exclusive.** Backup, database, storage, most runtime toggles, and shared configuration (including saved prompts) still use org-admin scopes. The two trust flags and native plugin admission use instance-operator authority with Organizations enabled. Install-wide backups can still contain other organizations' data.
- **WebSocket notification routing is not a strict access boundary.** Workspace-aware fan-out normally narrows recipients by reach, but the regular path falls back to global delivery if reach and owner resolution both fail. See [WebSocket API](websocket-api.md#emitted-notifications-and-recipients).
- **Filesystem and agent credentials are not isolated.** Worktrees and repositories live under one `~/.kandev` tree owned by the OS user running the backend, and agent CLI logins (`gh auth`, `claude login`, provider API keys) authenticate as that OS user, so all app-users share the same on-disk agent credentials, and anyone with shell access to the server can read all files. Authentication isolates users' kandev *data* at the application layer, not the filesystem or per-user agent auth. For hard isolation of agent credentials, run a separate kandev instance per user (or use OS-level access control / sandboxed executors).
- Authentication does not replace TLS. Terminate HTTPS in front of Kandev (the session cookie is marked `Secure` when the request arrives over TLS or `X-Forwarded-Proto: https`).
