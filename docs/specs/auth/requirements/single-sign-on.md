---
status: draft
system: auth
created: 2026-11-28
owners:
  - tbd
---

# Single Sign-On Requirements

## Overview

Teams that share an auth-enabled Kandev instance need people to sign in with
their existing identity provider (IdP), such as Authentik, Keycloak, Okta,
Microsoft Entra ID, or Google. Operators also need the IdP to decide who can
enter and which role each person receives. The host already accepts an external
identity from an `auth`-capable plugin
([ADR 0050](../../../decisions/0050-plugin-external-auth-capability.md)).
However, no usable IdP adapter exists, and the host has no sign-in protection,
policy, SSO-only mode, or first-admin bootstrap.

The auth system owns this capability because it owns identities, sessions,
roles, and login surfaces. The plugin system owns the generic webhook relay and
manifest. The official OIDC plugin is an IdP adapter that satisfies the
contract defined here.

## Terminology

- **SSO provider:** A login option declared by an active `auth`-capable plugin
  in its manifest `auth_providers`. A provider is identified by its plugin ID
  and provider ID together.
- **Sign-in attempt:** One attempt to sign in, link an identity, or complete
  setup. It starts from a Kandev screen and ends when its callback completes
  or the attempt expires.
- **Provider policy:** Rules, configured by the SSO authority, that decide
  whether an asserted identity can sign in and which role it receives.
- **Pinned issuer:** The exact issuer approved before a provider is offered.
  The approval also names the authorization endpoint. An issuer change
  requires an explicit replacement approval.
- **SSO authority:** The people who may change SSO configuration. When
  authentication is enabled and organizations are off, this is an admin. When
  organizations are on, this is an instance operator. While authentication is
  disabled, this is the implicit single user.
- **Local login:** Signing in with an email and password through
  `/api/v1/auth/login`.
- **Usable sign-in method:** A local password permitted by local login, or a
  linked identity with a successful sign-in on the current eligible provider
  configuration. This does not guarantee the IdP is online.

## Requirements

### REQ-AUTH-SINGLE-SIGN-ON-001: Bound sign-in attempt

**Intent:** Each callback signs in only the browser and attempt that started
it, and every outcome lands on a Kandev screen that explains the result.

#### Acceptance criteria

- **AC-AUTH-SINGLE-SIGN-ON-001.1:** When a callback completes in a browser that
  did not start the attempt, the system shall create no session and link no
  identity. It shall show the `expired` outcome.
- **AC-AUTH-SINGLE-SIGN-ON-001.2:** When a callback reuses a completed attempt,
  or arrives more than 10 minutes after the attempt started, the system shall
  reject it as in AC-AUTH-SINGLE-SIGN-ON-001.1.
- **AC-AUTH-SINGLE-SIGN-ON-001.3:** When one browser starts a second attempt
  before the first completes, only the second attempt shall be able to
  complete. A callback for the first attempt shall be rejected as `expired`,
  including a callback that uses the IdP state of either attempt with the
  binding of the other.
  Rejecting an old callback shall not stop the newer attempt from completing.
- **AC-AUTH-SINGLE-SIGN-ON-001.4:** When an attempt succeeds, the system shall
  redirect to the same-origin path for the attempt's purpose:
  - `/` for sign-in and setup.
  - `/settings/account/security` for linking.

  The system shall ignore any redirect target or response body supplied by
  the plugin.
- **AC-AUTH-SINGLE-SIGN-ON-001.5:** When an attempt fails for any reason, the
  system shall return the browser to the login, setup or Account Security
  surface as appropriate. If the originating link session is lost, the system
  shall show the error on a public sign-in screen without linking or signing
  in. An existing session shall not be cleared to display an error. Failures
  include rejections, unavailable providers and callbacks with no identity.
- **AC-AUTH-SINGLE-SIGN-ON-001.6:** On failure, the screen shall show a
  localized message for one of these codes on desktop and phone: `expired`,
  `not_allowed`, `email_unverified`, `unavailable`, or `failed`. A code shall
  not reveal whether a matching Kandev account exists or is disabled.
- **AC-AUTH-SINGLE-SIGN-ON-001.7:** The system shall reject an assertion
  outside the host-dispatched provider callback or without that attempt's
  binding. It shall log the plugin ID and the reason.
- **AC-AUTH-SINGLE-SIGN-ON-001.8:** When the system already holds its maximum
  number of pending attempts, a new attempt shall fail with `unavailable`.
  Attempts that are already pending shall still be able to complete.
- **AC-AUTH-SINGLE-SIGN-ON-001.9:** No plugin shall receive the browser
  binding cookie or the Kandev session cookie, including port-scoped cookies.
- **AC-AUTH-SINGLE-SIGN-ON-001.10:** After provider removal, callback-key
  replacement or server restart, an obsolete callback shall show a localized
  retry outcome without changing the browser session. If storage prevents
  verification, it shall show a localized unavailable response without
  signing in or clearing a cookie. Unrelated APIs retain their normal
  storage-unavailable responses.
- **AC-AUTH-SINGLE-SIGN-ON-001.11:** When applied authentication is disabled,
  no SSO start or callback shall dispatch to a provider, change an account,
  or issue a session, even with a staged policy or pending auth override.

### REQ-AUTH-SINGLE-SIGN-ON-002: Provider identity and sign-in policy

**Intent:** The SSO authority decides in Kandev who can sign in through each
provider and which role IdP group membership grants. One provider can never
act for another provider's identities.

**User story:** As an operator, I want to map IdP groups to Kandev roles, so
that access follows our directory instead of manual user administration.

#### Acceptance criteria

- **AC-AUTH-SINGLE-SIGN-ON-002.1:** A linked identity shall belong to one
  provider. The same issuer and subject asserted by a different provider shall
  never resolve to that identity's account.
- **AC-AUTH-SINGLE-SIGN-ON-002.2:** A provider shall not be offered until the
  SSO authority approves its exact issuer and authorization endpoint. It
  shall reject navigation to other endpoints and fail assertions from a
  different issuer. Re-pinning requires naming the replacement and confirming
  removal of existing links. No earlier attempt may commit after replacement.
- **AC-AUTH-SINGLE-SIGN-ON-002.3:** An unconfigured provider shall not be
  offered. When configuring the provider, the system shall start with:
  - Disabled until explicitly enabled.
  - No domain restriction.
  - No group rules.
  - The default role is `member`.
  - Role sync is off.
  - Unverified emails are not trusted.
- **AC-AUTH-SINGLE-SIGN-ON-002.4:** When a non-empty allowed-domain list does
  not include the asserted email's domain, the system shall reject the sign-in
  with `not_allowed`.
- **AC-AUTH-SINGLE-SIGN-ON-002.5:** When group rules exist, the system shall
  grant the highest role among the matching rules, in the order `admin`, then
  `member`, then `guest`. When no rule matches, the system shall apply the
  default role. A default of `deny` shall reject the sign-in with
  `not_allowed`.
- **AC-AUTH-SINGLE-SIGN-ON-002.6:** When role sync is on, each successful
  sign-in shall set the account's role to the resolved role. When role sync is
  off, the system shall apply the resolved role only when it creates the
  account.
- **AC-AUTH-SINGLE-SIGN-ON-002.7:** No role or status change shall leave an
  organization without an active admin, including concurrent changes. When
  role sync would demote the last admin, the system shall keep the admin role,
  complete the sign-in, and log a warning. An admin in another organization
  shall not count as a remaining admin.
  An organization admin shall not be able to change another tenant's user.
  Role sync shall never reactivate a concurrently disabled account.
- **AC-AUTH-SINGLE-SIGN-ON-002.8:** When an unknown identity asserts an email
  that the IdP did not mark as verified, and the provider does not trust
  unverified emails, the system shall reject the sign-in with
  `email_unverified`.
- **AC-AUTH-SINGLE-SIGN-ON-002.9:** When an unknown identity's email matches
  an existing account, the system shall reject the sign-in with
  `not_allowed`. It shall not link the identity to that account. Existing
  accounts gain an identity only through REQ-AUTH-SINGLE-SIGN-ON-004.
- **AC-AUTH-SINGLE-SIGN-ON-002.10:** Regular SSO sign-in and linking shall
  admit only accounts in the provider's configured active tenant, or
  org-less accounts when organizations are off. Regular SSO provisioning
  shall not grant instance operator. A provider with existing links shall
  not change tenant without explicit link removal and renewed approval.
- **AC-AUTH-SINGLE-SIGN-ON-002.11:** When a provider's policy is disabled, the
  login and setup pages shall not show it. Only an otherwise current
  attempt invalidated by disable alone returns `not_allowed`. A superseded
  attempt remains `expired` even if the replacement policy is disabled.
- **AC-AUTH-SINGLE-SIGN-ON-002.12:** Settings > System > Single sign-on shall
  list every provider declared by an active `auth`-capable plugin, including
  disabled providers, on desktop and phone. Each provider entry shall show:
  - Its plugin and provider IDs.
  - Its pinned issuer.
  - An editable button label.
  - The exact redirect URI used at the IdP, even when Settings is opened at
    a different origin.
  - A warning on any group rule that grants admin.
- **AC-AUTH-SINGLE-SIGN-ON-002.13:** Only the SSO authority shall be able to:
  - View or change provider policies.
  - Admit or manage instance-wide plugin code and trusted update sources.

  Non-authority mutations shall be refused. Updates involving an auth-capable
  version on either side require explicit approval of the candidate, including
  sync and background updates.
- **AC-AUTH-SINGLE-SIGN-ON-002.14:** Only the SSO authority shall persist or
  clear Authentication & users and Organizations overrides. Refuse invalid
  overrides. Startup liveness shall remain available during flag resolution.
  If the effective combination is invalid, startup shall exit with a
  diagnostic without publishing application readiness.
- **AC-AUTH-SINGLE-SIGN-ON-002.15:** When a deployment enters operator-only
  plugin management, unapproved native plugins shall not be exposed or
  activated, and unapproved update sources shall not be used, including
  on the first request after startup.
- **AC-AUTH-SINGLE-SIGN-ON-002.16:** The first v2 upgrade shall require
  pre-v2 browser sessions to sign in again. PATs, legacy links and setup
  completion shall remain intact; later restarts shall not invalidate new
  sessions.
  Downgrading after cutover requires restoring verified pre-upgrade state.

### REQ-AUTH-SINGLE-SIGN-ON-003: Local login restriction

**Intent:** An operator can make the IdP the only everyday sign-in path while
an administrator recovery path remains available.

#### Acceptance criteria

- **AC-AUTH-SINGLE-SIGN-ON-003.1:** The system shall provide an instance
  setting named local login. Its values are `all` (the default), `admins`,
  and `none`. Only the SSO authority can change it, from the Single sign-on
  settings page.
- **AC-AUTH-SINGLE-SIGN-ON-003.2:** When local login excludes an account, a
  correct password shall return HTTP 403 with code `local_login_disabled`, and
  the system shall create no session. An incorrect password shall keep the
  existing generic 401 response.
  The policy and account state at session issuance determine the result.
- **AC-AUTH-SINGLE-SIGN-ON-003.3:** The login page shall depend on the value:
  - When the value is `none`, the page shall show only provider buttons.
  - When the value is `admins`, the password form shall remain available
    behind an Administrator sign-in disclosure.
- **AC-AUTH-SINGLE-SIGN-ON-003.4:** A change to `admins` or `none` shall
  return HTTP 409 unless the acting user has completed SSO on the current
  eligible provider configuration and an active SSO authority has a recovery
  password. Subsequent mutations shall not remove the last eligible recovery
  authority. To remove an in-use provider deliberately, switch to `all`
  first and confirm the impact on passwordless users.
- **AC-AUTH-SINGLE-SIGN-ON-003.5:** When the stored value is `none` and no
  enabled provider is offered, the system shall enforce `admins`.
- **AC-AUTH-SINGLE-SIGN-ON-003.6:** When `KANDEV_AUTH_LOCAL_LOGIN` is set, its
  value shall override the stored setting at startup. The settings page shall
  show the value as environment-forced and read-only.
- **AC-AUTH-SINGLE-SIGN-ON-003.7:** When local login excludes a role, creating
  an invite for that role shall return HTTP 409 with code
  `local_login_disabled`. Accepting an existing invite for that role shall
  return the same code. The invite page shall tell the recipient to ask an
  administrator for access.
  Changing local login before commit shall deny an excluded operation
  without creating a session, consuming an invite or provisioning a user.
- **AC-AUTH-SINGLE-SIGN-ON-003.8:** Personal access tokens shall authenticate
  regardless of the local-login value.

### REQ-AUTH-SINGLE-SIGN-ON-004: Identity linking and recovery credentials

**Intent:** Existing accounts, including admins, can add an SSO identity on
purpose. Every admin can keep a recovery password.

#### Acceptance criteria

- **AC-AUTH-SINGLE-SIGN-ON-004.1:** A link attempt shall start only from a
  browser session on the exact configured HTTPS origin, sent by Connect in
  Settings > Account > Security. A PAT, cross-site request or plain
  navigation shall not start a link.
- **AC-AUTH-SINGLE-SIGN-ON-004.2:** When the link callback completes in the
  same browser session that started the attempt, the system shall link the
  asserted identity to that user. It shall not change the user's role or
  create a new session.
- **AC-AUTH-SINGLE-SIGN-ON-004.3:** When the starting session has signed out,
  been revoked, or changed to another user before the callback completes, the
  system shall reject the link as `expired`. It shall not fall back to
  sign-in.
  Concurrent issuance for the same browser and predecessor shall have
  one winner. Losing requests shall not issue cookies or authorize links
  under a superseded session.
  This holds even after revocation or expiry of the winning session.
  Delivery of an earlier committed response shall not replace a newer
  browser credential, including after revocation and reissuance.
  Off-origin requests shall not issue or clear the canonical session cookie.
- **AC-AUTH-SINGLE-SIGN-ON-004.4:** When the asserted identity is already
  linked to another user, the system shall reject the link and leave both
  accounts unchanged.
- **AC-AUTH-SINGLE-SIGN-ON-004.5:** The security page shall list each linked
  identity. It shall let the user disconnect an identity unless that would
  leave the account without another usable sign-in method.
- **AC-AUTH-SINGLE-SIGN-ON-004.6:** A signed-in user without a local password
  shall be able to set one from Security only while their initiating
  session remains active and current. Before an SSO authority sets a password,
  host-local recovery shall restore an existing active authority credential
  without reopening setup, creating a user or granting a role.

### REQ-AUTH-SINGLE-SIGN-ON-005: First admin through SSO

**Intent:** An operator who prepared an IdP can complete first-run setup
without a password. Only a person whom the IdP places in an admin group can
claim the instance.

#### Acceptance criteria

- **AC-AUTH-SINGLE-SIGN-ON-005.1:** In setup mode, the setup page shall show a
  provider button only when it is approved, enabled, eligible for default
  organization placement and has an `admin` group rule. The plugin and policy
  can be prepared while authentication is disabled.
  The first operator-only boot shall not offer a staged adapter until a
  host operator has explicitly approved its installed bytes.
  An uninitialized instance can explicitly stage the future default
  organization before either flag is enabled. If password setup wins,
  the scoped SSO policy stays unavailable until the operator binds it.
- **AC-AUTH-SINGLE-SIGN-ON-005.2:** When an SSO sign-in in setup mode resolves
  to `admin`, the system shall complete setup with the same promotion as a
  password setup. The pre-auth user's settings, workspaces, and secrets shall
  carry over to the admin account, and the system shall link the identity.
  With organizations enabled, the pre-auth user becomes an instance
  operator in the default organization, as in password setup.
- **AC-AUTH-SINGLE-SIGN-ON-005.3:** When an SSO sign-in in setup mode resolves
  to any role other than `admin`, or to `deny`, the system shall reject it
  with `not_allowed`. Setup mode shall remain available.
- **AC-AUTH-SINGLE-SIGN-ON-005.4:** At most one setup shall complete, whether
  it uses a password or SSO, even when the requests race or a request fails
  after the setup is durably recorded. A later setup request shall create no
  further admin identity. A later SSO callback shall be handled as a normal
  sign-in.
  Removing all linked identities or restarting shall not reopen setup.

### REQ-AUTH-SINGLE-SIGN-ON-006: Official OIDC provider

**Intent:** Operators can connect any standards-compliant OpenID Connect IdP
without writing a plugin.

#### Acceptance criteria

- **AC-AUTH-SINGLE-SIGN-ON-006.1:** The plugin `kandev-plugin-oidc`, published
  from the `kdlbs/kandev-plugin-oidc` repository, shall accept these settings:
  - Issuer URL.
  - Client ID.
  - Client secret, stored as a secret.
  - Extra scopes.
  - Groups claim name.
- **AC-AUTH-SINGLE-SIGN-ON-006.2:** The plugin shall accept an identity only
  after it validates the ID token. Validation shall use Authorization Code
  with PKCE (S256) and a nonce, and shall check the token's signature,
  issuer, audience, and expiry.
- **AC-AUTH-SINGLE-SIGN-ON-006.3:** The plugin shall consume each IdP state at
  most once. Before it redeems the authorization code, the plugin shall
  require that the binding stored with the state equals the binding the host
  presents on the callback. It shall assert the stored binding.
- **AC-AUTH-SINGLE-SIGN-ON-006.4:** The plugin shall assert `sub`, `email`,
  `email_verified`, a display name, and the configured groups claim.
  - It shall use UserInfo claims only when the UserInfo `sub` equals the ID
    token's `sub`.
  - It shall take `email` and `email_verified` from the same source.
  - It shall apply no sign-in policy.
- **AC-AUTH-SINGLE-SIGN-ON-006.5:** When the plugin's pending-state store is
  full, a new attempt shall fail without evicting pending attempts.
- **AC-AUTH-SINGLE-SIGN-ON-006.6:** The public documentation shall give setup
  steps for Authentik, Keycloak, Microsoft Entra ID, Okta, and Google. It
  shall include preparing SSO before enabling authentication.
- **AC-AUTH-SINGLE-SIGN-ON-006.7:** A supported stamped host older than the
  first v2 release shall reject the official package before activation.
  On any host, the adapter shall refuse sign-in without v2 metadata. It shall
  use Kandev's canonical redirect URI without a separate origin setting.
- **AC-AUTH-SINGLE-SIGN-ON-006.8:** Publication and curated listing shall
  require successful verification of the same archive bytes on both host
  versions and with Authentik. Missing or mismatched evidence shall block
  each release or new index record, regardless of trigger.
  Withdrawn catalog approvals must not survive a failed replacement build.

## Out of scope

- SAML, SCIM provisioning, and IdP-initiated sign-in.
- RP-initiated or back-channel logout. Signing out ends only the Kandev
  session.
- An SSO-specific maximum session age. SSO sessions keep the existing session
  lifetime.
- More than one OIDC issuer for each plugin installation.
- Workspace or organization-unit membership from IdP groups.
- Accepting an invite through SSO.
- Migrating identities created by v1 auth plugins. Those users link again
  through REQ-AUTH-SINGLE-SIGN-ON-004.
- Trusted reverse-proxy header authentication.
