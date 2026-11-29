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
| `plugins.Controller.webhook` | Classifies SSO routes before generic webhook dispatch. Strips reserved request headers and both credential-cookie families from every relay. |
| `plugins.AuthLoginBridge` | Begins and completes host-owned attempts and supplies the request-resolved session cookie name. Replaces `LoginExternal`. |
| Plugin lifecycle service | Admits code and update sources under the shared authority rule before activation, regardless of entry point. |
| `backendapp.pluginSSOBridge` | Adapts the bridge to `auth.Service`. Public discovery omits unapproved providers and, in setup, providers without an admin rule. |
| `auth.attempts` (new) | Holds a bounded, single-use, in-memory attempt table. |
| `auth.Service` SSO methods | `BeginExternalLogin`, `StartLink`, `CompleteExternalLogin`, `LinkExternal`, `SetInitialPassword`. |
| `auth.resolveSignIn` (new, pure) | Turns a policy and an assertion into a role or a failure code. |
| `auth.completeSetup` (new) | The shared setup sequence that the password and SSO setup paths both use. |
| `user/store`, `auth/store` | Share a transaction for authorization and auth invariant changes. Store setup completion, versioned external identities, provider policies and local-login settings. |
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

### Host-to-plugin request metadata

The host strips client-supplied versions of SSO control headers case-insensitively.
Only the selected provider receives the host-generated attempt binding
(`X-Kandev-Login-Binding`) and public protocol state (`X-Kandev-Login-State`).
The host also supplies the exact redirect URI, derived from the configured
canonical HTTPS origin and the registered callback path.

### Login assertion v2 (`X-Kandev-Auth-Login`)

```json
{"version": 2, "auth_provider": "oidc", "binding": "<stored binding>",
 "issuer": "https://auth.example/application/o/kandev/",
 "subject": "…", "email": "a@example.com", "email_verified": true,
 "display_name": "Ana", "groups": ["kandev-admins"]}
```

The host rejects an assertion in any of these cases:

- `version` is not exactly 2.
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

The authority specifies the exact HTTPS issuer and authorization endpoint
before the provider can be offered. An issuer is never learned from a login.
`default_role` is `member`, `guest`, or `deny`. Rule roles also allow `admin`.
The initial approval is a settings save with no prior pin. Discovery is a
configuration check, never an approval. In setup with organizations enabled,
the authority may select the default organization before its row exists; the
setup transaction resolves that selection to the default org it initializes.
Group names are case-sensitive; domains are lowercased before comparison.

### HTTP API

| Route | Guard | Purpose |
| --- | --- | --- |
| `GET /api/v1/auth/sso/providers` | SSO authority | Lists installed declarations, including policy-disabled ones, and returns the exact canonical redirect URI. |
| `PUT /api/v1/auth/sso/providers/:pluginId/:providerId` | SSO authority | Saves policy; does not change the approved issuer or move existing links between organizations. |
| `POST /api/v1/auth/sso/providers/:pluginId/:providerId/repin` | SSO authority | Requires the expected policy revision, explicit new issuer and authorization endpoint, and confirmation of link removal. |
| `GET/PUT /api/v1/auth/sso/local-login` | SSO authority | Reads `{value, effective, envForced}` and saves `{value}`. Returns 409 under AC-AUTH-SINGLE-SIGN-ON-003.4. |
| `POST /api/v1/auth/identities/links` | Active browser session, exact canonical Origin | Takes `{pluginId, providerId}`, runs initiate and returns the validated IdP URL. |
| `GET /api/v1/auth/identities`, `DELETE /api/v1/auth/identities/:id` | `RequireRealIdentity` | Lists and removes the caller's external identities. |
| `POST /api/v1/auth/password/initial` | Active browser session, exact canonical Origin | Sets a password when the caller has none. |

`StatePayload` adds `localLogin`, which holds the effective value.

## Identity ownership

The dedicated `auth_sso_identities` table owns v2 links. Its key is
`(plugin_id, provider_id, subject)`, with unique `(user_id, plugin_id,
provider_id)`. A plugin or provider cannot resolve another provider's rows.
V1 links remain in `auth_identities`; v2 never reads or deletes them, even if a
legacy provider string resembles a v2 key. Local credentials stay there.

Re-pin is a single transaction that verifies the expected policy revision,
removes only that provider's v2 rows, installs the explicit replacement pin,
and advances its generation. No unpinned window exists. Any change that
affects admission or authentication advances that generation. For plugin
replacement or configuration, suspend admission until the activated revision
matches the approved revision; do not publish a new generation paired with
the old or unchecked adapter. Completion rechecks generation, issuer and tenant
inside the same transaction as identity, role, setup, and session writes.
Provider tenancy cannot change while links exist. Reset the provider with
explicit link removal to change its tenant; apply the same fencing and
recovery rules as re-pin. Retain the generation across uninstall/reinstall.

## SSO authority

The `ssoAuthority()` middleware allows a request only in these cases:

- Mode `disabled`: the synthetic identity, so the operator can stage SSO before
  enabling authentication.
- Organizations off, that is, `Org.Enabled()` is false: a real identity with
  `authz.ScopeOrgSettingsManage`.
- Organizations on: a real identity that holds the instance operator tier,
  using the same check as `org.RequireOperator`.

Authorize instance-wide plugin code admission, lifecycle and update-source
mutation at the shared service boundary, not only the HTTP controller. Native
plugins have instance trust regardless of manifest capabilities. Cover direct
install, enable, config, sync, marketplace sources, and background updates.
Inspect both installed and candidate manifests before replacement. Any update
involving `auth` on either side requires authority approval for the exact
candidate artifact digest and source; the poller may discover, not activate
it unapproved. Scope ordinary plugin use and workspace preferences as today.

## Attempts

On the canonical HTTPS origin the host establishes a stable, random,
host-only browser binding (`__Host-kandev-sso`, `Path=/`, HttpOnly,
`SameSite=Lax`, Secure) before offering SSO. Starts never rotate it. One
current attempt per established binding is tracked across providers and
intents; a fresh binding after cleanup starts a new browser context.

Each attempt has independent public random state and a private per-attempt
binding, plus browser binding hash, provider, policy generation, intent,
expiry, and, for linking, session and user IDs. Host state maps only to the
current entry. Starts replace that entry; a stale/mismatched callback cannot
consume it or emit a binding-cookie deletion. A matching callback reserves
the entry once. A newer start may supersede an in-flight reservation; check
ownership again at the commit boundary under the same per-browser lock used
for starts. Hold that lock only for the bounded database commit, never for
plugin/IdP I/O. Retire only the matching entry; callback responses never set
or clear the browser binding cookie.

Entries expire after 10 minutes. Reap expired rows before admission; at 4096
live entries, reject a new browser's attempt with `unavailable`, without
eviction. Cap the initiate limiter at 4096 keys with an overflow bucket.
Callbacks use top-level GET (`response_mode=query`); `form_post` is excluded.

Resolve the public origin from operator configuration, never browser headers.
Direct or trusted-proxy requests must match its scheme, host and port exactly.
Ignore untrusted forwarding headers, including forwarded scheme. Off-origin
settings may show the canonical URI but cannot initiate a bound attempt.

### Intents

The host determines the intent, never the plugin:

- **`setup`:** set by `BeginExternalLogin` in `ModeSetup`. The return path is
  `/`.
- **`link`:** The same-origin POST starts and dispatches the entire initiate
  step; a public GET cannot create, resume, or complete link initiation.
  Require the exact canonical Origin header and a nonempty browser
  `SessionID`, never a PAT. At commit, lock and re-read the originating session
  with the account; it must match the current browser session and still be
  active. Session deletion/revocation and this check serialize on the auth
  mutation guard. Recheck enabled policy, issuer, domain, eligibility and
  tenant without changing the role. Do not fall back to login on failure.
- **`login`:** used for every other initiate. The return path is `/`.

## Control flow

1. **Initiate.** Host dispatch checks the method, canonical origin, provider
   configuration and intent before calling the plugin. On success the plugin
   returns a redirect; the host emits only the redirect to the approved exact
   HTTPS authorization endpoint (scheme, authority, path and any approved
   fixed query parameters), with the issued state and redirect URI checked.
   No plugin cookies, headers or body are relayed. Link initiation returns
   the validated URL as JSON for same-origin UI navigation.
2. **Callback.** Resolve public state, provider, browser binding and current
   generation before dispatch. Missing, stale or crossed state yields
   `expired` without touching any newer attempt. The plugin validates its own
   saved state and binding before using the code.
3. **Completion.** Recheck the reservation and policy generation under their
   commit guards. Apply tenant/policy and intent, then write the link or
   session. Only the host writes application session cookies.
4. **Response.** Host-owned dispatch maps every exit, including missing or
   disabled plugins, rate limits, pre-dispatch errors, and transport failures.
   Use a reserved typed result (`expired` or `unavailable`) for adapter state
   rejection or capacity; protocol rejection, timeouts and malformed or
   absent results map to `failed`. A result cannot coexist with an assertion.
   The host strips these directives everywhere. The response is a host
   redirect per [Outcomes](#outcomes), or a typed start error for link POST.

## Provider policy

`resolveSignIn` checks in this order:

1. Disabled policy, inactive/missing tenant, or account outside the policy
   tenant: `not_allowed`. Check tenant eligibility before linking, role
   updates or minting sessions. Orgs-off accepts only org-less accounts.
2. An issuer different from the configured pin: `failed`, with a settings
   diagnostic. Recheck the pinned generation in the commit.
3. A denied domain or role rule: `not_allowed`.

For known active accounts, sync changes role only, never status or tenant.
For new regular sign-ins, validate email trust and reject globally existing
email addresses without linking. Provision in the configured active tenant
with no operator grant. Setup is a separate branch: require the admin rule,
then promote the pre-auth account and use the existing default-organization
placement and operator grant. A policy targeted elsewhere cannot bootstrap.
Explicit linking does not provision or promote an account.

Use one database auth-mutation guard row for the whole instance, including
orgs-off. PostgreSQL locks that row before reading any guard inputs; SQLite
acquires its write reservation before the reads. This serializes rare auth
mutations, not ordinary credential checks. Lock and re-read the caller and
target, authorize user administration in the caller's tenant, and count
remaining active admins only in the affected tenant (the instance when orgs
are off). Route every role/status writer and provider-induced role sync
through this guard; a sync must never undo a concurrent disable. Verify with
two independent PostgreSQL connections, as well as SQLite.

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

Restricting local login requires the caller to have successfully signed in
through an eligible provider at its current generation and at least one
active password-bearing SSO authority. With organizations enabled, this is
an instance operator; an org admin is not a substitute. In `admins` mode the
password path also admits instance operators, independent of org role.

Use the auth-mutation guard for mode changes, credential/role/status changes,
provider removals and re-pins. Block a change that would remove the last
eligible recovery authority. For planned provider loss, first restore `all`,
warn about affected passwordless accounts and require explicit confirmation
before disabling, uninstalling or re-pinning a provider with linked users.

Overrides that widen access (`all`, or `admins` instead of `none`) do not
require evidence from an unavailable IdP. A startup override that restricts
access requires an eligible active authority with a password and recorded
SSO success under current policy; otherwise reject it at startup.

Account Disconnect cannot remove the last usable method. Eligibility checks
use the current provider generation, active tenant, policy and recorded
successful sign-in, not just whether a button is offered. Changing an
unrelated display label does not invalidate sign-in eligibility.

An SSO-bootstrapped authority can set an initial password from Security.
For an outage before one is set, `kandev auth recover-password --user-id ID`
runs with the server stopped and normal database access. It requires the
durable setup marker and an existing active SSO authority with a usable
tenant (if enabled), reads the new password from a no-echo terminal, resets
the local credential under the mutation guard, and revokes existing sessions.
It changes no roles or auth mode and creates no user. Preserve at least one
eligible active SSO authority after setup, even in `all`. If the database has
no eligible authority, fail closed and document restoring a known-good
backup. Restart with `KANDEV_AUTH_LOCAL_LOGIN=all` for deliberate recovery.

## Setup completion

`Setup` and the SSO setup intent share one transaction that locks the auth
mutation guard, checks the durable singleton setup marker, performs
transaction-scoped promotion, data claims, placement and credential/link
creation, then commits the marker with those writes. The marker is monotonic,
independent of identity rows, and survives provider loss and auth toggling.
Auth mode derives from the marker when enabled. Migrate already initialized
installations before enabling v2 using the preexisting durable bootstrap
evidence (the default user's committed local setup identity, even if disabled).
Ambiguous legacy state fails closed for operator repair, not first-admin setup.

Cached mode is only a rendering hint, never authority to mutate setup.
After durable completion a subsequent password setup is refused; an SSO
callback may proceed as ordinary login only if eligible under current policy.
If the post-commit refresh or session issuance fails, the next request reads
durable completion and can sign in without repeating data claims or promotion.

## Outcomes

| Intent | Success | Failure |
| --- | --- | --- |
| `login`, `setup` | `/` | `/login?sso_error=<code>`. In setup mode this route renders `SetupWizard` (`auth-gate.tsx`), which shows the same message. |
| `link` | `/settings/account/security` | Same route with `sso_error` for the still-active originating session; otherwise `/login?sso_error=expired` with public, localized retry feedback. |

Give `/login` with an allowlisted SSO outcome an explicit AuthGate render
branch, including when a viewer is already signed in. The feedback page then
includes a return-to-app action and leaves that session intact. Setup mode
still renders `SetupWizard`. Remove the outcome query once consumed.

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

The plugin uses the exact host-supplied canonical redirect URI for both
authorization and code exchange. The settings projection shows that exact
URI even when opened from a different origin. Discovery must match the
approved issuer and authorization endpoint. No independent plugin base URL.

Pending state is kept in memory with a 10-minute TTL and a limit of 4096
entries. When the store is full, the plugin refuses new attempts and does not
evict pending ones. The plugin associates the host-supplied state with the
binding and consumes only a matching entry before code redemption. Claims come from the
validated ID token. UserInfo is used only when its `sub` equals the token's
`sub`, and the plugin takes `email` and `email_verified` together from one
source. `groups_claim` accepts either a string array or a single string.

## Failure and recovery

- **Backend restart:** pending attempts are lost. Users get `expired` and start
  again.
- **IdP outage:** use `KANDEV_AUTH_LOCAL_LOGIN=admins` with a recovery authority
  or the host-local procedure if no password was ever set. Provider health is
  not inferred from manifest presence.
- **Plugin error, timeout, or missing result:** use the host-owned outcome
  contract above. A signed-in viewer sees feedback without losing the
  existing session.

## Persistence

| Table | Columns |
| --- | --- |
| `auth_sso_policies` | Composite provider key, approved issuer/endpoint, generation, policy and diagnostics |
| `auth_sso_identities` | Composite provider and subject keys; user ID and link metadata |
| Auth singleton state | Monotonic setup completion and local-login settings; transaction lock for auth mutations |

Uninstall keeps policy and generation records, marks the provider unavailable,
and fences attempts. Pending attempts are never persisted.

## Security

- To accept an identity, the host requires all of the following:
  - The `auth` capability.
  - The provider's own declared callback.
  - A live attempt.
  - A cookie that matches the attempt.
  - A directive matching the private per-attempt binding.
  - An identity scoped to the provider.
  - A matching pinned issuer.
- Every relay strips the reserved binding and default session cookie families
  (including port-scoped names) and the configured/request-resolved session
  name from all Cookie headers. Never send raw browser or session credentials
  to the adapter.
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
