---
status: draft
system: auth
requirements:
  - REQ-AUTH-SINGLE-SIGN-ON-001
  - REQ-AUTH-SINGLE-SIGN-ON-002
  - REQ-AUTH-SINGLE-SIGN-ON-003
  - REQ-AUTH-SINGLE-SIGN-ON-004
  - REQ-AUTH-SINGLE-SIGN-ON-005
  - REQ-AUTH-SINGLE-SIGN-ON-006
---

# Single Sign-On System Design

## Purpose and boundaries

The auth system owns sign-in transactions, provider policy, local-login
restriction, identity linking, and first-admin bootstrap. The plugin system
owns the webhook relay and manifest validation. This design uses both through
the existing `plugins.AuthLoginBridge` seam, so the `plugins` package does not
import `internal/auth`. The external `kdlbs/kandev-plugin-oidc` repository owns
OIDC protocol handling and does not apply sign-in policy.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-AUTH-SINGLE-SIGN-ON-001` | [Sign-in transaction](#sign-in-transaction), [Control flow](#control-flow) |
| `REQ-AUTH-SINGLE-SIGN-ON-002` | [Provider policy](#provider-policy), [Persistence](#persistence) |
| `REQ-AUTH-SINGLE-SIGN-ON-003` | [Local login restriction](#local-login-restriction) |
| `REQ-AUTH-SINGLE-SIGN-ON-004` | [Intents](#intents) |
| `REQ-AUTH-SINGLE-SIGN-ON-005` | [Intents](#intents) |
| `REQ-AUTH-SINGLE-SIGN-ON-006` | [Official OIDC plugin](#official-oidc-plugin) |

## Components and responsibilities

| Component | Responsibility |
| --- | --- |
| `internal/plugins/manifest` | Adds `AuthProvider.Callback`. An auth-capable plugin's provider must name declared, public `initiate` and `callback` webhooks. |
| `plugins.Controller.webhook` / `writeWebhookResponse` | Removes inbound `X-Kandev-Login-Binding`. It asks the bridge to begin a transaction on `initiate`, attaches the cookie binding on `callback`, and accepts a login directive only on `callback`. It then writes the host redirect that the bridge returns. |
| `plugins.AuthLoginBridge` | Replaces `LoginExternal` with `BeginLogin` and `CompleteLogin`. `SessionCookieName` remains. |
| `backendapp.pluginSSOBridge` | Adapts the bridge to `auth.Service`. It also filters `ssoProvidersForBoot` by enabled policy. |
| `auth.loginTransactions` (new) | Stores bounded single-use transactions in memory, keyed by the binding hash. |
| `auth.Service` SSO methods | `BeginExternalLogin`, `CompleteExternalLogin`, and `LinkExternal` run through the policy resolver. The setup branch reuses the backfills and `adminCreated` hook from `Setup`. |
| `auth.resolveSignIn` (new, pure) | Converts a policy and an assertion into a role, a denial, or an error code. |
| `auth/store` | Adds the `auth_sso_policies` and `auth_login_settings` tables and identity list/delete methods. |
| `auth/httpapi` | Adds the operator policy and local-login API and the self-service identity API. It extends `login` and `acceptInvite` with the local-login check. |
| Web `app/auth/login-page.tsx`, `setup-wizard.tsx`, `invite-page.tsx` | Render `sso_error`, local-login mode, and provider buttons. |
| Web `components/settings/system/single-sign-on-settings.tsx` (new) | Provides the operator page at `/settings/system/single-sign-on`. |
| Web account security route | Adds a Linked identities card with Connect and Disconnect actions. |

## Data and contracts

### Manifest

```yaml
capabilities: { auth: true }
webhooks:
  - { key: login, access: public }
  - { key: callback, access: public }
auth_providers:
  - { id: oidc, display_name: "Authentik", initiate: login, callback: callback }
```

`SSOProviders()` already skips providers whose initiate webhook is not public.
It also skips a provider whose `callback` is missing, undeclared, or not public.

### Webhook request header

`X-Kandev-Login-Binding: <base64url 32 bytes>`. The host sets this header and
always removes any client-supplied value before relaying. On `initiate`, the
header carries the new binding. On `callback`, it carries the cookie value or is
absent.

### Login assertion v2 (`X-Kandev-Auth-Login`)

```json
{"version": 2, "auth_provider": "oidc", "binding": "<echoed>",
 "provider": "oidc:https://auth.example/application/o/kandev/",
 "subject": "…", "email": "a@example.com", "email_verified": true,
 "display_name": "Ana", "groups": ["kandev-admins"]}
```

`auth_provider` must name the provider whose callback received the request.
The identity key remains `provider`/`subject`, as in ADR 0050. The host rejects
a directive that has `version` < 2, a missing `binding`, or more than 256
groups.

### Provider policy

```json
{"plugin_id": "kandev-oidc", "provider_id": "oidc", "enabled": true,
 "org_id": "", "allowed_domains": ["example.com"],
 "role_rules": [{"group": "kandev-admins", "role": "admin"}],
 "default_role": "member", "sync_role": true,
 "trust_unverified_email": false}
```

`default_role` is one of `member`, `guest`, or `deny`. A rule `role` is one of
`admin`, `member`, or `guest`. The resolver uses `usermodels.NormalizeRole`,
compares group names exactly and with case sensitivity, and compares domains
after lowercasing.

### HTTP API

| Route | Guard | Purpose |
| --- | --- | --- |
| `GET/PUT /api/v1/auth/sso/policies[/:pluginId/:providerId]` | `RequireRealIdentity`, `org.RequireOperator` | List offered providers with their effective policy, then save one policy. |
| `GET/PUT /api/v1/auth/sso/local-login` | same | Read `{value, effective, envForced}` and save `{value}`. Returns 409 under AC-AUTH-SINGLE-SIGN-ON-003.4. |
| `GET /api/v1/auth/identities`, `DELETE /api/v1/auth/identities/:id` | `RequireRealIdentity` | Show and remove the caller's own external identities. |

`StatePayload` adds `localLogin` (effective value). `SSOProvider` adds
`linkUrl` (`initiateUrl?intent=link`).

## Sign-in transaction

`loginTransactions` uses a mutex-guarded map from `sha256(binding)` to
`{pluginID, providerID, intent, userID, returnPath, expiresAt}`. Entries expire
after 10 minutes. The map has a 4096-entry limit and evicts the oldest entry
when full. A take operation is atomic and single-use, so a lookup also deletes
the entry. Initiate requests use the same per-IP fixed-window limiter as
`loginLimiter`.

The binding cookie is `kandev_sso_txn` (suffixed with the port in the same way
as `CookieNameForRequest`), `Path=/api/plugins/`, HttpOnly, `SameSite=Lax`,
`Max-Age=600`, and `Secure` on HTTPS. `Lax` cookies are sent on top-level GET
navigation from the IdP. Callbacks therefore must use GET with
`response_mode=query`. `form_post` is not supported.

### Intents

The host determines the intent in `BeginExternalLogin`. It does not use the
plugin to determine intent.

- `setup`: The auth mode is `ModeSetup`. On completion, if the mode is still
  setup, the host holds `setupMu` and runs the `Setup` sequence. In that
  sequence, the external identity insert replaces the local identity insert as
  the commit point. Otherwise, the transaction falls back to `login`.
- `link`: The request has `?intent=link` and a real session identity. On
  completion, the host calls `LinkExternal(userID, …)` without changing the role
  or minting a session. The return path is `/settings/account/security`.
- `login`: The host uses this intent in all other cases. The return path is `/`.

## Control flow

1. The browser sends `GET /api/plugins/{id}/webhooks/{initiate}`. The controller
   calls `bridge.BeginLogin(c, pluginID, providerID)`. The bridge checks the
   policy, sets the cookie, and returns the binding. The controller then relays
   the request to the plugin with the binding header. The plugin stores
   `{state, nonce, PKCE verifier, binding}` and responds with a 302 redirect to
   the IdP. This is the only plugin-authored redirect that the host relays.
2. The IdP redirects to `GET …/webhooks/{callback}?code&state`. The controller
   attaches the binding cookie as the header and relays the callback to the
   plugin. The plugin validates the request and returns the v2 directive.
3. `CompleteLogin` takes the transaction, compares the stored and cookie
   bindings with the directive using a constant-time comparison, and checks the
   plugin and provider. It loads the policy, calls `resolveSignIn`, and
   provisions, links, or syncs the account. It mints the session through the
   existing `createSession` and cookie path.
4. The controller clears `kandev_sso_txn` and writes `303 Location:
   <returnPath>` or `/login?sso_error=<code>`. Link errors go to
   `/settings/account/security?sso_error=<code>`. The controller discards the
   plugin headers and body.

## Provider policy

`resolveSignIn` runs these checks in order:

1. Disabled policy: `not_allowed`.
2. Domain not allowed: `not_allowed`.
3. Rule match or default: role, or `not_allowed` for `deny`.
4. Unknown identity:
   - Unverified email without trust: `email_unverified`.
   - Verified email that matches an admin: `not_allowed`, through
     `ErrSSOAdminLinkForbidden`.
   - Verified email that matches an active non-admin: link the identity.
   - No matching account: provision it in `policy.org_id`.
5. Known identity: a disabled user returns `account_disabled`. With
   `sync_role`, the role update goes through the last-admin guard in
   `service_users.go`, so an `ErrLastAdmin` result keeps the admin role and logs
   a warning.

## Local login restriction

`effectiveLocalLogin()` uses `KANDEV_AUTH_LOCAL_LOGIN` if set, otherwise the
stored value. If the result is `none` and no provider is offered, it returns
`admins`. `Service.Login` verifies the password first. It returns
`ErrLocalLoginDisabled` (HTTP 403 `local_login_disabled`) when the account role
is outside the effective value. `AcceptInvite` checks the invite role in the
same way. The PAT path is unchanged. `DELETE /identities/:id` returns 409 when
it would remove the last sign-in method of an account that local login
excludes, or of an account without a password.

## Official OIDC plugin

`kdlbs/kandev-plugin-oidc` starts from `kdlbs/kandev-plugin-template`. It uses
`github.com/coreos/go-oidc/v3` and `golang.org/x/oauth2`. The plugin uses
operator config with the client secret marked `secret`. It runs discovery from
the issuer, uses PKCE S256, and stores `state` in memory with a 10-minute TTL.
It reads claims from the ID token and, when needed, from userinfo. For
`groups_claim`, the plugin accepts a string array or a single string. The
redirect URI is `<public_base_url>/api/plugins/kandev-oidc/webhooks/callback`.
The plugin emits only the v2 directive and a static error page when protocol
validation fails.

## Failure and recovery

- A missing, expired, reused, or mismatched transaction returns `expired`.
- A plugin error, 5xx, or timeout on `callback` returns `failed` and logs the
  error. On `initiate`, the existing webhook error handling continues to apply.
- A backend restart drops pending transactions, and users must start sign-in
  again.
- An IdP outage while local login is `none` falls back to recovery only through
  `KANDEV_AUTH_LOCAL_LOGIN=admins` and a restart, or by disabling the plugin
  (AC-AUTH-SINGLE-SIGN-ON-003.5).

## Persistence

| Table | Columns |
| --- | --- |
| `auth_sso_policies` | `plugin_id`, `provider_id` (PK), `enabled`, `org_id`, `allowed_domains` (JSON), `role_rules` (JSON), `default_role`, `sync_role`, `trust_unverified_email`, `updated_at`, `updated_by` |
| `auth_login_settings` | `id` (single row), `local_login`, `updated_at`, `updated_by` |

Both tables use `CREATE TABLE IF NOT EXISTS` in `auth/store/schema.go` and the
dialect-specific timestamp type. No existing row changes. Uninstalling a plugin
keeps its policy rows and linked identities. Transactions are not persisted.

## Security

- Accepting a login directive requires the `auth` capability, a declared
  callback, a live transaction, a matching cookie, and a matching directive
  binding. A plugin cannot sign in a browser that did not start the
  transaction.
- The host chooses every post-directive redirect, so a plugin-controlled open
  redirect is not possible.
- Admin is granted only by an operator rule, setup bootstrap, or an existing
  admin's deliberate link.
- Policy and local-login changes require the operator tier. Policy responses
  never include plugin secrets.
- Logs contain the plugin ID, provider key, user ID, and reason code. They never
  contain tokens, bindings, emails, or groups.

## Observability

The host writes structured `Info` logs for `sso sign-in accepted` and `sso
identity linked`. It writes `Warn` logs for `sso sign-in rejected` with
`reason`, and for `sso role sync kept last admin`.

## Related decisions

- [ADR 0050: Plugin external auth capability](../../../decisions/0050-plugin-external-auth-capability.md)
- [ADR 2026-11-28: Host-owned SSO sign-in policy](../../../decisions/2026-11-28-host-owned-sso-sign-in-policy.md)
- [Opt-in authentication](../../../decisions/2026-07-24-opt-in-authentication.md)
