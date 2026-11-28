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

The auth system owns these parts of SSO: attempts, identity ownership, provider
policy, local-login restriction, linking, recovery passwords, and first-admin
bootstrap.

The plugin system owns the webhook relay and manifest validation. This design
uses that system through the existing `plugins.AuthLoginBridge` seam, so the
`plugins` package does not import `internal/auth`.

The external `kdlbs/kandev-plugin-oidc` repository owns OIDC protocol handling.
It applies no sign-in policy.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-AUTH-SINGLE-SIGN-ON-001` | [Attempts](#attempts), [Control flow](#control-flow), [Outcomes](#outcomes) |
| `REQ-AUTH-SINGLE-SIGN-ON-002` | [Identity ownership](#identity-ownership), [Provider policy](#provider-policy), [SSO authority](#sso-authority) |
| `REQ-AUTH-SINGLE-SIGN-ON-003` | [Local login restriction](#local-login-restriction) |
| `REQ-AUTH-SINGLE-SIGN-ON-004` | [Intents](#intents), [Local login restriction](#local-login-restriction) |
| `REQ-AUTH-SINGLE-SIGN-ON-005` | [Intents](#intents), [Setup completion](#setup-completion) |
| `REQ-AUTH-SINGLE-SIGN-ON-006` | [Official OIDC plugin](#official-oidc-plugin) |

## Components and responsibilities

| Component | Responsibility |
| --- | --- |
| `internal/plugins/manifest` | Adds `AuthProvider.Callback`. Within a manifest, provider IDs must be unique. Each provider's `initiate` and `callback` keys must be distinct, declared, and `access: public`. No two providers may share a key. |
| `plugins.Controller.webhook` | Removes any inbound `X-Kandev-Login-Binding` header and every `kandev_sso_txn*` cookie from all relayed requests. On a declared `initiate`, calls `bridge.BeginLogin`. On a declared `callback`, attaches the validated binding. |
| `plugins.Controller.writeWebhookResponse` | On a `callback`, always calls `bridge.CompleteLogin`, even without a directive, and writes the redirect that the bridge returns. On any other webhook, rejects a login directive as before. |
| `plugins.AuthLoginBridge` | `BeginLogin`, `CompleteLogin`, `SessionCookieName`. These replace `LoginExternal`. |
| `plugins` mutation routes (`install`, `sync`, `settings`, per-plugin enable, disable, config, update, uninstall) | For an `auth`-capable plugin, a route requires the SSO authority guard instead of `authn.RequireAdmin`. |
| `backendapp.pluginSSOBridge` | Adapts the bridge to `auth.Service`. `ssoProvidersForBoot` filters providers by enabled policy and, in setup mode, by the admin-rule condition. |
| `auth.attempts` (new) | Holds a bounded, single-use, in-memory attempt table. |
| `auth.Service` SSO methods | `BeginExternalLogin`, `StartLink`, `CompleteExternalLogin`, `LinkExternal`, `SetInitialPassword`. |
| `auth.resolveSignIn` (new, pure) | Turns a policy and an assertion into a role or a failure code. |
| `auth.completeSetup` (new) | The shared setup sequence that the password and SSO setup paths both use. |
| `user/store` | `UpdateRoleStatusKeepingAdmin`: an atomic check-and-update of role and status, scoped to an organization. |
| `auth/store` | Adds `auth_sso_policies` and `auth_login_settings`, and identity list and delete methods. |
| `auth/httpapi` | SSO authority routes, link start, identity routes, and the set-password route. Extends `login`, `createInvite`, and `acceptInvite`. |
| Web `app/auth/{login-page,setup-wizard,invite-page}.tsx` | Render `sso_error`, the local-login mode, and provider buttons. |
| Web `components/settings/system/single-sign-on-settings.tsx` (new) | The `/settings/system/single-sign-on` page. |
| Web `components/settings/account/linked-identities-card.tsx` (new) | Connect, Disconnect, and Set password. |

## Data and contracts

### Manifest

```yaml
id: kandev-plugin-oidc
capabilities: { auth: true }
webhooks:
  - { key: login, access: public }
  - { key: callback, access: public }
auth_providers:
  - { id: oidc, display_name: "Single sign-on", initiate: login, callback: callback }
```

`SSOProviders()` skips a provider when its `callback` key fails the manifest
rules above. Every projection uses the composite identity `pluginId/providerId`.
This includes the boot payload `SSOProvider.key`, the React keys, and the policy
routes.

### Webhook request header

`X-Kandev-Login-Binding: <base64url 32 bytes>`. Only the host sets this header,
and only on the declared `initiate` and `callback` of the selected provider.

### Login assertion v2 (`X-Kandev-Auth-Login`)

```json
{"version": 2, "auth_provider": "oidc", "binding": "<stored binding>",
 "issuer": "https://auth.example/application/o/kandev/",
 "subject": "…", "email": "a@example.com", "email_verified": true,
 "display_name": "Ana", "groups": ["kandev-admins"]}
```

The host rejects an assertion in any of these cases:

- `version` is less than 2.
- `auth_provider` is not the provider whose callback received the request.
- `binding` does not match.
- `issuer` or `subject` is empty.
- It contains more than 256 groups.
- A group is longer than 256 bytes.

### Provider policy

```json
{"plugin_id": "kandev-plugin-oidc", "provider_id": "oidc", "enabled": true,
 "display_name": "Authentik", "issuer": "https://auth.example/application/o/kandev/",
 "org_id": "", "allowed_domains": ["example.com"],
 "role_rules": [{"group": "kandev-admins", "role": "admin"}],
 "default_role": "member", "sync_role": true, "trust_unverified_email": false}
```

`issuer` is read-only through the API. The first accepted sign-in sets it, and
only `POST …/repin` clears it. `default_role` is one of `member`, `guest`, or
`deny`. A rule role is one of `admin`, `member`, or `guest`. Group comparison is
exact and case-sensitive. Domain comparison is done on lowercased values.

### HTTP API

| Route | Guard | Purpose |
| --- | --- | --- |
| `GET /api/v1/auth/sso/providers` | SSO authority | Lists every declared provider of active `auth`-capable plugins with its effective policy, pin state, and callback path. |
| `PUT /api/v1/auth/sso/providers/:pluginId/:providerId` | SSO authority | Saves a policy. |
| `POST /api/v1/auth/sso/providers/:pluginId/:providerId/repin` | SSO authority | Deletes the provider's identities and clears `issuer`. |
| `GET/PUT /api/v1/auth/sso/local-login` | SSO authority | Reads `{value, effective, envForced}` and saves `{value}`. Returns 409 under AC-AUTH-SINGLE-SIGN-ON-003.4. |
| `POST /api/v1/auth/identities/links` | `RequireRealIdentity`, same origin | Takes `{pluginId, providerId}`, starts a link attempt, and returns `{url}`. |
| `GET /api/v1/auth/identities`, `DELETE /api/v1/auth/identities/:id` | `RequireRealIdentity` | Lists and removes the caller's external identities. |
| `POST /api/v1/auth/password/initial` | `RequireRealIdentity` | Sets a password when the caller has none. |

`StatePayload` adds `localLogin`, which holds the effective value.

## Identity ownership

The host stores an SSO identity as `auth_identities.provider =
"sso:<pluginId>/<providerId>"`, with the asserted `subject`. Because the host
derives the provider key, one plugin or provider can never reach another
provider's rows.

The policy's pinned `issuer` scopes subjects to a single IdP. Re-pinning
deletes the provider's rows first, so a subject from an old issuer cannot be
reused.

Rows from v1 assertions keep their plugin-chosen provider strings. SSO
resolution never matches them, and their users must link again.

## SSO authority

The `ssoAuthority()` middleware allows a request only in these cases:

- Mode `disabled`: the synthetic identity, so the operator can stage SSO before
  enabling authentication.
- Organizations off, that is, `Org.Enabled()` is false: a real identity with
  `authz.ScopeOrgSettingsManage`.
- Organizations on: a real identity that holds the instance operator tier,
  using the same check as `org.RequireOperator`.

The `plugins` controller receives this guard through its constructor and uses
it for mutations on `auth`-capable plugins. The guard does not apply to other
plugins.

## Attempts

The `attempts` map is protected by a mutex. It maps `sha256(binding)` to this
record:

```text
{pluginID, providerID, intent, sessionID, userID, returnPath, startedAt, used}
```

Attempts follow these rules:

- **Expiry:** an entry expires 10 minutes after it starts.
- **Single use:** `take` is atomic and marks the entry used. A used entry is
  never reused.
- **One live attempt per browser:** the browser carries one `kandev_sso_txn`
  cookie. A new initiate replaces the cookie and deletes the entry named by the
  previous cookie.
- **Capacity:** on insert, expired entries are removed first. If 4096 live
  entries remain, the new attempt fails with `unavailable`. Live entries are
  never evicted.
- **Per-IP limit:** the initiate limiter is a `loginLimiter` capped at 4096
  keys. When that cap is reached, unknown keys share one overflow bucket.

The cookie has these attributes:

- Name: `kandev_sso_txn`, port-suffixed the same way as `CookieNameForRequest`.
- `Path=/api/plugins/<pluginId>/webhooks/`.
- HttpOnly, `SameSite=Lax`, `Max-Age=600`, no `Domain`.
- `Secure` when the effective scheme is HTTPS (TLS, or a trusted
  `X-Forwarded-Proto`).

`Lax` cookies accompany a top-level GET from the IdP. As a result, callbacks
use `response_mode=query`, and `form_post` is unsupported.

### Intents

The host determines the intent, never the plugin:

- **`setup`:** set by `BeginExternalLogin` in `ModeSetup`. The return path is
  `/`.
- **`link`:** created only by `POST /identities/links`. That request sets the
  cookie and records `sessionID` and `userID`. The browser then opens
  `initiateUrl?intent=link`. The initiate step accepts only an unstarted link
  entry whose cookie matches. On callback, the request's resolved session must
  have the same `sessionID` and `userID` and must be active. Otherwise the
  result is `expired`, with no fallback to `login`. Steps 1 and 2 of
  [Provider policy](#provider-policy) apply to a link, but role rules do not.
  The return path is `/settings/account/security`.
- **`login`:** used for every other initiate. The return path is `/`.

## Control flow

1. **Initiate.** The browser sends `GET …/webhooks/{initiate}`.
   `bridge.BeginLogin` checks the policy, creates or validates the attempt, and
   sets the cookie. The plugin receives the binding. The plugin stores
   `{state, nonce, PKCE verifier, binding}` and replies with a 302 to the IdP.
   This is the only redirect authored by the plugin that the host relays.
2. **Callback.** The browser sends `GET …/webhooks/{callback}?code&state`. The
   host looks up the attempt by cookie and attaches its binding. The plugin
   consumes `state` once and compares the stored binding with the header. Only
   then does it redeem the code, and it returns the v2 directive.
3. **Completion.** `CompleteLogin` performs these steps:
   1. It takes the attempt.
   2. It checks the plugin, the provider, and the binding, using a
      constant-time comparison.
   3. It applies [Provider policy](#provider-policy) and the intent.
   4. It mints a session with `createSession`, except for `link`.
4. **Response.** The controller clears the cookie and writes `303 Location:
   <returnPath>`, or the failure location from [Outcomes](#outcomes). The
   controller discards the plugin's headers and body.

## Provider policy

`resolveSignIn` checks in this order:

1. The policy is disabled: `not_allowed`.
2. `issuer` is set and differs from the assertion: `failed`. The host records
   an issuer-mismatch flag that the settings page shows.
3. The email domain is not allowed: `not_allowed`.
4. A rule matches, or the default applies: a role, or `not_allowed` for `deny`.

The host then branches on the identity:

- **Known identity:** a disabled user gets `not_allowed`. When `sync_role` is
  on, the role is written with `UpdateRoleStatusKeepingAdmin`.
- **Unknown identity, `login` or `setup`:**
  1. An unverified email without `trust_unverified_email` gets
     `email_unverified`.
  2. An email that belongs to any account gets `not_allowed`. This check uses
     the instance-wide `GetUserByEmail`, so it holds across organizations.
     Automatic linking from ADR 0050 is removed.
  3. Otherwise the host provisions the user in `policy.org_id`, with
     `is_operator = false`.

The first accepted assertion fills an empty `issuer` in the same write as the
identity insert.

`UpdateRoleStatusKeepingAdmin(ctx, userID, orgID, role, status)` runs in one
database transaction. It updates the row only when, after the change, the
organization still has another active admin, or when the target stays an
active admin. Otherwise it returns `ErrLastAdmin`. It replaces the
`ensureAnotherAdmin` scan for every role and status writer, including
`AdminSetRoleStatus`.

## Local login restriction

`effectiveLocalLogin()` returns the value of `KANDEV_AUTH_LOCAL_LOGIN` when that
variable is set, and the stored value otherwise. If the result is `none` and no
provider is offered, it returns `admins`.

These paths enforce the setting:

- `Service.Login` verifies the password, then returns `ErrLocalLoginDisabled`
  (403 `local_login_disabled`) for an excluded role.
- `CreateInvite` and `AcceptInvite` return the same error for an excluded invite
  role.
- The personal access token (PAT) path is unchanged.

The 409 guard on `PUT local-login` checks two conditions:

- The caller has an SSO identity on an enabled, pinned provider.
- `auth_identities` holds a local password row for an active admin in the
  caller's organization.

`DELETE /identities/:id` returns 409 when the account would be left with no
[usable sign-in method](../requirements/single-sign-on.md#terminology). When
the caller has no local identity, `SetInitialPassword` creates the local
identity row. An SSO-bootstrapped admin uses it to create a recovery password.

## Setup completion

`completeSetup(ctx, principal)` holds `setupMu` and runs these steps:

1. It reads durable state, not the cached mode. If any identity row exists for
   `userstore.DefaultUserID`, it calls `refreshMode` and returns
   `ErrSetupNotAvailable`.
2. It runs the backfills, `UpdateUserProfile`, and `adminCreated`.
3. It inserts the identity. This is the commit point: a local row for a
   password setup, or the `sso:` row and the issuer pin for SSO.
4. It calls `refreshMode`. If this call fails, the error is logged and does not
   undo the commit. The next request takes the path in step 1.

`Setup` and the SSO `setup` intent both call `completeSetup`. An SSO callback
that resolves to `admin` after setup has completed is handled as `login`.

## Outcomes

| Intent | Success | Failure |
| --- | --- | --- |
| `login`, `setup` | `/` | `/login?sso_error=<code>`. In setup mode this route renders `SetupWizard` (`auth-gate.tsx`), which shows the same message. |
| `link` | `/settings/account/security` | `/settings/account/security?sso_error=<code>` |

The failure codes are `expired`, `not_allowed`, `email_unverified`,
`unavailable`, and `failed`. A disabled account, an existing-email match, a
policy denial, and a domain denial all return `not_allowed`.

## Official OIDC plugin

`kdlbs/kandev-plugin-oidc` (manifest ID `kandev-plugin-oidc`) starts from
`kdlbs/kandev-plugin-template`. It uses `github.com/coreos/go-oidc/v3` and
`golang.org/x/oauth2`. Its config holds:

- `issuer`.
- `client_id`.
- `client_secret` (secret).
- `scopes`.
- `groups_claim`.
- `public_base_url`.

The redirect URI is
`<public_base_url>/api/plugins/kandev-plugin-oidc/webhooks/callback`. The host
settings page shows the same path joined to the browser origin.

Pending state is kept in memory with a 10-minute TTL and a limit of 4096
entries. When the store is full, the plugin refuses new attempts and does not
evict pending ones. The plugin consumes `state` atomically and compares the
stored binding with the header before it redeems the code. Claims come from the
validated ID token. UserInfo is used only when its `sub` equals the token's
`sub`, and the plugin takes `email` and `email_verified` together from one
source. `groups_claim` accepts either a string array or a single string.

## Failure and recovery

- **Backend restart:** pending attempts are lost. Users get `expired` and start
  again.
- **IdP outage with local login `none` or `admins`:** an admin with a recovery
  password signs in. If the effective value is `none`, the operator first sets
  `KANDEV_AUTH_LOCAL_LOGIN=admins` and restarts. AC-AUTH-SINGLE-SIGN-ON-003.4
  guarantees that a recovery password exists.
- **Plugin error, 5xx, timeout, or a callback without a directive:** the result
  is `failed`.

## Persistence

| Table | Columns |
| --- | --- |
| `auth_sso_policies` | `PRIMARY KEY (plugin_id, provider_id)`, `enabled`, `display_name`, `issuer`, `issuer_mismatch_at`, `org_id`, `allowed_domains` (JSON), `role_rules` (JSON), `default_role`, `sync_role`, `trust_unverified_email`, `updated_at`, `updated_by` |
| `auth_login_settings` | `id` (single row), `local_login`, `updated_at`, `updated_by` |

Persistence follows these rules:

- Both tables are created with `CREATE TABLE IF NOT EXISTS` in
  `auth/store/schema.go`.
- Uninstalling a plugin keeps its policy rows and identities.
- Attempts are not persisted.

## Security

- To accept an identity, the host requires all of the following:
  - The `auth` capability.
  - The provider's own declared callback.
  - A live attempt.
  - A cookie that matches the attempt.
  - A directive whose binding matches the cookie.
  - An identity scoped to the provider.
  - A matching pinned issuer.
- Plugins never see the attempt cookie or the Kandev session cookie.
- The host never relays a redirect that a plugin chose after the identity is
  accepted.
- Admin is granted only by a group rule set by the SSO authority, by setup
  bootstrap through an admin rule, or by an admin's own deliberate link.
- Logs contain the plugin ID, the provider key, the user ID, and the reason
  code. They never contain tokens, bindings, emails, or groups.

## Observability

The host logs these events:

- `Info` for `sso sign-in accepted`, `sso identity linked`, and
  `sso setup completed`.
- `Warn` for `sso sign-in rejected` (with `reason`), `sso issuer mismatch`,
  `sso role sync kept last admin`, and `sso attempts at capacity`.

## Related decisions

- [ADR 0050: Plugin external auth capability](../../../decisions/0050-plugin-external-auth-capability.md)
- [ADR 2026-11-28: Host-owned SSO sign-in policy](../../../decisions/2026-11-28-host-owned-sso-sign-in-policy.md)
- [Opt-in authentication](../../../decisions/2026-07-24-opt-in-authentication.md)
