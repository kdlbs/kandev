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
| `internal/plugins/manifest` | Adds `AuthProvider.Callback`. Initiate and callback keys identify internal adapter entry points; keys cannot be ambiguous within a manifest. |
| Host auth dispatcher | Owns stable browser routes; dispatches to the currently approved adapter entry points only after validation. The generic webhook relay strips SSO metadata and credential cookies and never accepts an assertion. |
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
  - { key: login, access: authenticated }
  - { key: callback, access: authenticated }
auth_providers:
  - { id: oidc, display_name: "Single sign-on", initiate: login, callback: callback }
```

`SSOProviders()` skips a provider when its `callback` key fails the manifest
rules above. Every projection uses the composite identity `pluginId/providerId`.
This includes the boot payload `SSOProvider.key`, the React keys, and the policy
routes.
Reserve both declared keys from generic HTTP relay; only the host auth
dispatcher may invoke them. Host admission requires a valid callback contract.

### Host-to-plugin request metadata

The host strips client-supplied versions of SSO control headers case-insensitively.
Only the selected provider receives the host-generated attempt binding
(`X-Kandev-Login-Binding`) and public protocol state (`X-Kandev-Login-State`).
The host also supplies the exact redirect URI: the configured canonical
HTTPS origin and the stable host route
`/api/v1/auth/sso/callback/:pluginId/:providerId`. Internal webhook keys are
never browser callback addresses. The host start route uses the same
provider pair at `/api/v1/auth/sso/start/:pluginId/:providerId`. These
namespaces are reserved even when the provider is absent or inactive.
The host marks these dispatches with a reserved v2 version field that
ordinary relay calls cannot supply.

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
configuration check, never an approval. While both flags are off, the
policy editor can select **Default organization on first setup**. Persist
it as an explicit target distinct from an org-less regular sign-in policy.
With tenancy enabled, resolve it using the default org created by startup,
before offering or committing setup. Commit the resolved ID with setup;
reject if the default org is unavailable or the policy already has links.
When tenancy remains off, this target is not eligible for regular sign-in.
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

On first v2 startup, purge all pre-v2 browser sessions once under the auth
mutation guard. Legacy sessions have no credential-source provenance.
Commit the purge and migration marker together before serving auth; an
unsuccessful or interrupted migration must retry without serving stale
sessions. Leave PATs, legacy links and setup completion untouched by the
purge. This forces browser re-login for all pre-v2 authentication methods.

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

The common SSO authority rule allows a request only in these cases:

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

Apply the same rule at `runtimeflags.Service.SetOverride` for
`features.auth` and `features.multiTenancy`, including override deletion.
Authorize using the currently applied mode and a current actor; pending
overrides never change authority. Serialize writes and validate the
prospective pair after applying environment locks, saved overrides and
defaults: tenancy requires auth. The PATCH route must let an authorized
operator reach this check without requiring an org role. In auth-disabled
staging, queue auth first and then tenancy before restart, or supply both
as host-local config. No synthetic authority once auth is applied. On
upgrade, require explicit values for both environment pins if either legacy
override lacks provenance. Validate and persist that pair as trusted
overrides in one transaction. Do not use unproven overrides as a fallback.

The early listener still serves liveness while storage initializes. Do not
validate the pre-DB pair as decisive. After resolving the migration, validate
the effective pair and the saved/default pair that would apply without
environment pins. Removing only one pin triggers the same startup check;
when retiring both pins without saved overrides, remove tenancy first.
Require a valid final pair before constructing auth, tenancy or plugin
services or exposing app routing or readiness. Apply the same combination
checks when setting or clearing an override. On failure, report the invalid
source combination without serving the app.

In an operator-only deployment, boot never activates pre-existing native
packages solely because their records say active. Quarantine code without
durable approval of installed bytes and pause sources without approval of
their exact source configuration. Apply this at upgrades and when first
enabling tenancy, including packages staged before auth. Host-local
configuration can approve a checked `pluginId` and installed package
digest or an exact update-source configuration before startup. In an
initialized instance an operator can also approve them in Settings. Before
catalog exposure, bundle serving, RPC registration or worker startup, verify
installed package bytes against the receipt and publish effective admission
and source state. All consumers, including boot projection, tools and
webhooks, use that result, never the persisted active bit alone. Recheck on
activation and do not inherit approval after content or source changes.
Show quarantined entries for review without exposing their code or fetching
from paused sources. This cannot retroactively establish host integrity;
recover the host from a known-good baseline before adopting this boundary.

## Attempts

On the canonical HTTPS origin the host establishes a stable, random,
host-only browser binding (Secure, `Path=/`, HttpOnly, `SameSite=Lax`) before
offering SSO. Derive `__Host-kandev-sso` at HTTPS port 443 and
`__Host-kandev-sso_<port>` otherwise from the configured normalized port.
The relay strips the whole family; ports are a collision boundary, not a
cookie trust boundary. Use a dedicated hostname if another same-host
service is untrusted. Starts never rotate the binding.
One current attempt per established binding is tracked across providers and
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
One sanitized scheme/host/port classification controls route eligibility,
the request-resolved cookie name, its Secure attribute and predecessor
selection. Trust forwarded scheme/authority only from configured proxy
peers that replace the forwarded fields; reject ambiguous authority or
cookie matches. Off-origin Settings may show the canonical URI but cannot
start a bound attempt. On exact SSO routes, resolve the browser cookie
read-only and never use PAT fallback. A rejected callback does not touch
expiry or session metadata, even when tenant verification fails.

### Intents

The host determines the intent, never the plugin:

- **`setup`:** set by `BeginExternalLogin` in `ModeSetup`. The return path is
  `/`.
- **`link`:** The same-origin POST starts and dispatches the entire initiate
  step; a public GET cannot create, resume, or complete link initiation.
  Require the exact canonical Origin header and a nonempty browser
  `SessionID`, never a PAT. At commit, lock and re-read the originating session
  with the account. It must match the cookie presented on the request and
  remain live, and the browser's link reservation must not be superseded.
  Serialize with revocation and cookie replacement, not just logout.
  Recheck enabled policy, issuer, domain, eligibility and tenant without
  changing the role. Do not fall back to login on failure.
- **`login`:** use in applied `ModeEnabled` unless linking. The return path
  is `/`.

Applied `ModeDisabled` permits only configuration staging. Direct browser
start and callback requests, including those for a staged and otherwise
ready provider, do not dispatch, reserve attempts, provision, link, or
issue a session. Recheck the applied auth mode at completion. Pending flag
overrides do not make a provider eligible.

All first-party cookie issuers on the canonical origin (password login,
invite acceptance, setup and SSO login) require an established browser
binding before issuing credentials. A direct request without it gets a
bootstrap-required response and may retry after the normal browser boot;
it must not install a competing binding or run credential side effects.
At admission capture the presented session, if any. At commit take the
browser lock then the auth mutation guard. Re-read the binding's current
live session and condition the write on the same predecessor. For first
issuance there must still be no live session for that binding. A pre-existing
unbound session can be adopted only if it is the exact presented live
predecessor and the binding has no live session; consume it in that write.
Reuse a unique binding hash on the live session row. Conditionally remove
the predecessor and insert the successor in one transaction, then supersede
any pending link for that browser before releasing the lock. A request
with stale or missing predecessor when another live session exists fails
without emitting a cookie. Session revocation does not emit a canonical
cookie tombstone that could arrive after a winning issuance. No other
browser session is changed. No lock is held across verification or IdP I/O.

## Control flow

1. **Initiate.** Host dispatch checks the method, canonical origin, provider
   configuration and intent before calling the plugin. On success the plugin
   returns a redirect; the host emits only the redirect to the approved exact
   HTTPS authorization endpoint (scheme, authority, path and any approved
   fixed query parameters), with the issued state and redirect URI checked.
   No plugin cookies, headers or body are relayed. Link initiation returns
   the validated URL as JSON for same-origin UI navigation.
2. **Callback.** Resolve public state, provider, browser binding and current
   generation before dispatch. Missing, superseded or crossed state yields
   `expired` without touching a newer attempt. For an otherwise matching
   current attempt, an explicitly disabled policy yields `not_allowed`
   before checking the generation; a different generation for any other
   reason yields `expired`. Repeat this precedence at commit. The plugin
   validates its own saved state and binding before using the code.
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

Classify the exact canonical browser SSO routes before middleware may emit
generic JSON. Required-persistence or credential lookup errors on these
routes fail closed with a localized, standalone 503 retry response using
the existing web translation catalog. Do not dispatch to the plugin,
issue a session, link an account, clear a cookie, or expose the upstream
error. The response must not depend on an authenticated SPA boot. API
calls (including link-start POST) and every unrelated 503 keep their normal
typed JSON. An old callback after removal or restart stays in this namespace
and returns a safe outcome without plugin dispatch.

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

- `Service.Login` performs password verification outside the mutation guard.
  Under the guard, re-read the credential revision, account, tenant and
  effective local-login mode. If the verified revision is stale, refuse and
  require a fresh attempt. For an excluded role return `403
  local_login_disabled` without writing a session. Otherwise mint within
  the same transaction as the checks and predecessor revocation.
- `CreateInvite` authorizes the current caller and checks mode, role and
  tenant under the guard before inserting. `AcceptInvite` re-reads expiry,
  usage, role, tenant and current mode under the same guard and consumes,
  provisions and issues a session atomically. For an excluded role return
  `409 local_login_disabled` without consuming or changing any account.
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
The browser write checks its initiating session under the same guard as
replacement and revocation, including after hashing. If the session lost
authority, no credential is written.

For an outage before a password is set, `kandev auth recover-password --user-id
ID` runs with the server stopped and normal database access. It requires the
durable setup marker and an existing active SSO authority with a usable
tenant (if enabled), reads the new password from a no-echo terminal, resets
the local credential under the mutation guard, and revokes existing
sessions. It changes no roles or auth mode and creates no user. Preserve at
least one eligible active SSO authority after setup, even in `all`. When none
exists, fail closed and document restoring a known-good backup. Restart with
`KANDEV_AUTH_LOCAL_LOGIN=all` for deliberate recovery.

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

Quiesce all writers before upgrading, take and verify a restorable
pre-upgrade database and plugin-state backup, and start only v2 writers
after the migration commits. Never start a v1 binary on a committed v2
database, even briefly: a v1 writer cannot recognize the v2 setup marker
and can recreate unclassified sessions. A failed migration rolls back and
can be retried; a binary downgrade requires restoring the verified
pre-upgrade state with writers stopped. Mixed-version writes are unsupported.

Cached mode is only a rendering hint, never authority to mutate setup.
After durable completion a subsequent password setup is refused; an SSO
callback may proceed as ordinary login only if eligible under current policy.
If the post-commit refresh or session issuance fails, the next request reads
durable completion and can sign in without repeating data claims or promotion.

The **Default organization on first setup** target can be selected only
while both flags are off and the durable marker is incomplete. If SSO wins,
bind only the winning policy to the resolved organization at commit. If
password setup wins, or another provider wins, every remaining staging
target stays unavailable until an operator explicitly saves an ordinary
tenant policy. A late callback cannot convert that target or provision
an org-less account.

## Outcomes

| Intent | Success | Failure |
| --- | --- | --- |
| `login`, `setup` | `/` | Host-owned `/login/sso-outcome?sso_error=<code>`; in setup mode render `SetupWizard` with feedback. |
| `link` | `/settings/account/security` | Same route with `sso_error` for the still-active originating session; otherwise the public outcome route with `expired`. |

`AuthGate` mounts the public outcome screen by path, not the presence of
the query or absence of a session. Snapshot one allowlisted code and strip
the query through a history replacement; the path keeps the feedback
surface mounted until navigation. An already signed-in viewer can return
to the app without losing the existing session.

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
Declare `min_kandev_version` at the first stamped host release that
supports v2. Unknown and development stamps do not prove install
compatibility; the adapter independently refuses both flows without
host-supplied v2 version, binding, state and canonical redirect metadata.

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
| `auth_sessions` | Optional unique hash of canonical browser binding on the live session; no raw binding at rest |

Uninstall keeps policy and generation records, marks the provider unavailable,
and fences attempts. Pending attempts are never persisted.

## Security

- Every relay strips the reserved binding and default session cookie families
  (including port-scoped names) and the configured/request-resolved session
  name from all Cookie headers. Never send raw browser or session credentials
  to the adapter.
- Adapters assert identities only for their own approved providers. Host
  policy, not the adapter or the link operation, grants Kandev roles.

## Observability

The host logs these events:

- `Info` for `sso sign-in accepted`, `sso identity linked`, and
  `sso setup completed`.
- `Warn` for `sso sign-in rejected` (with `reason`), `sso issuer mismatch`,
  `sso role sync kept last admin`, and `sso attempts at capacity`.

Record only plugin/provider IDs, user ID and reason code. Never record
callback URLs, tokens, bindings, emails or group claims.

## Related decisions

- [ADR 0050: Plugin external auth capability](../../../decisions/0050-plugin-external-auth-capability.md)
- [ADR 2026-11-28: Host-owned SSO sign-in policy](../../../decisions/2026-11-28-host-owned-sso-sign-in-policy.md)
- [Opt-in authentication](../../../decisions/2026-07-24-opt-in-authentication.md)
