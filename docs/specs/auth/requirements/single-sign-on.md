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
- **Pinned issuer:** The IdP issuer that a provider has accepted. Identities
  from a different issuer are rejected until the SSO authority re-pins the
  provider.
- **SSO authority:** The people who may change SSO configuration. When
  authentication is enabled and organizations are off, this is an admin. When
  organizations are on, this is an instance operator. While authentication is
  disabled, this is the implicit single user.
- **Local login:** Signing in with an email and password through
  `/api/v1/auth/login`.
- **Usable sign-in method:** Either a local password that local login permits
  for the account, or a linked identity on an enabled provider with a pinned
  issuer.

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
- **AC-AUTH-SINGLE-SIGN-ON-001.4:** When an attempt succeeds, the system shall
  redirect to the same-origin path for the attempt's purpose:
  - `/` for sign-in and setup.
  - `/settings/account/security` for linking.

  The system shall ignore any redirect target or response body supplied by
  the plugin.
- **AC-AUTH-SINGLE-SIGN-ON-001.5:** When an attempt fails for any reason, the
  system shall return the browser to the screen that started the attempt. The
  screen is the login page, the setup page in setup mode, or Account security
  for linking. Failures include rejection, a plugin error, a timeout, and a
  callback that returns no identity.
- **AC-AUTH-SINGLE-SIGN-ON-001.6:** On failure, the screen shall show a
  localized message for one of these codes on desktop and phone: `expired`,
  `not_allowed`, `email_unverified`, `unavailable`, or `failed`. A code shall
  not reveal whether a matching Kandev account exists or is disabled.
- **AC-AUTH-SINGLE-SIGN-ON-001.7:** When a plugin returns an identity from any
  webhook other than a declared provider callback, or without the attempt's
  binding, the system shall reject the identity. It shall log the plugin ID
  and the reason.
- **AC-AUTH-SINGLE-SIGN-ON-001.8:** When the system already holds its maximum
  number of pending attempts, a new attempt shall fail with `unavailable`.
  Attempts that are already pending shall still be able to complete.
- **AC-AUTH-SINGLE-SIGN-ON-001.9:** The system shall never forward the
  attempt-binding cookie to any plugin.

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
- **AC-AUTH-SINGLE-SIGN-ON-002.2:** The first accepted sign-in shall pin the
  provider's issuer. When a later assertion names a different issuer, the
  system shall fail the sign-in with `failed` and show a warning on the
  settings page. Re-pinning the provider shall require the SSO authority to
  confirm the removal of the provider's existing linked identities.
- **AC-AUTH-SINGLE-SIGN-ON-002.3:** When a provider has no saved policy, the
  system shall apply this default policy:
  - The provider is enabled.
  - There is no domain restriction.
  - There are no group rules.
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
- **AC-AUTH-SINGLE-SIGN-ON-002.8:** When an unknown identity asserts an email
  that the IdP did not mark as verified, and the provider does not trust
  unverified emails, the system shall reject the sign-in with
  `email_unverified`.
- **AC-AUTH-SINGLE-SIGN-ON-002.9:** When an unknown identity's email matches
  an existing account, the system shall reject the sign-in with
  `not_allowed`. It shall not link the identity to that account. Existing
  accounts gain an identity only through REQ-AUTH-SINGLE-SIGN-ON-004.
- **AC-AUTH-SINGLE-SIGN-ON-002.10:** When the system creates an account
  through SSO, the account shall join the policy's organization, or no
  organization when organizations are off. The account shall never receive
  the instance operator tier.
- **AC-AUTH-SINGLE-SIGN-ON-002.11:** When a provider's policy is disabled, the
  login and setup pages shall not show the provider. The system shall reject
  callbacks for that provider with `not_allowed`.
- **AC-AUTH-SINGLE-SIGN-ON-002.12:** Settings > System > Single sign-on shall
  list every provider declared by an active `auth`-capable plugin, including
  disabled providers, on desktop and phone. Each provider entry shall show:
  - Its plugin and provider IDs.
  - Its pinned issuer.
  - An editable button label.
  - The redirect URI to register with the IdP.
  - A warning on any group rule that grants admin.
- **AC-AUTH-SINGLE-SIGN-ON-002.13:** Only the SSO authority shall be able to:
  - View or change provider policies.
  - Install, configure, enable, disable, update, or uninstall an
    `auth`-capable plugin.

  Other callers shall receive HTTP 403.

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
- **AC-AUTH-SINGLE-SIGN-ON-003.3:** The login page shall depend on the value:
  - When the value is `none`, the page shall show only provider buttons.
  - When the value is `admins`, the password form shall remain available
    behind an Administrator sign-in disclosure.
- **AC-AUTH-SINGLE-SIGN-ON-003.4:** A change to `admins` or `none` shall
  return HTTP 409 unless two conditions hold:
  - The acting user has a usable sign-in method through SSO.
  - At least one active admin in the same organization has a local password.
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
- **AC-AUTH-SINGLE-SIGN-ON-003.8:** Personal access tokens shall authenticate
  regardless of the local-login value.

### REQ-AUTH-SINGLE-SIGN-ON-004: Identity linking and recovery credentials

**Intent:** Existing accounts, including admins, can add an SSO identity on
purpose. Every admin can keep a recovery password.

#### Acceptance criteria

- **AC-AUTH-SINGLE-SIGN-ON-004.1:** A link attempt shall start only from a
  signed-in same-origin request, sent by Connect on Settings > Account >
  Security. A cross-site page or a plain navigation shall not start a link.
- **AC-AUTH-SINGLE-SIGN-ON-004.2:** When the link callback completes in the
  same browser session that started the attempt, the system shall link the
  asserted identity to that user. It shall not change the user's role or
  create a new session.
- **AC-AUTH-SINGLE-SIGN-ON-004.3:** When the starting session has signed out,
  been revoked, or changed to another user before the callback completes, the
  system shall reject the link as `expired`. It shall not fall back to
  sign-in.
- **AC-AUTH-SINGLE-SIGN-ON-004.4:** When the asserted identity is already
  linked to another user, the system shall reject the link and leave both
  accounts unchanged.
- **AC-AUTH-SINGLE-SIGN-ON-004.5:** The security page shall list each linked
  identity. It shall let the user disconnect an identity unless that would
  leave the account without another usable sign-in method.
- **AC-AUTH-SINGLE-SIGN-ON-004.6:** A signed-in user whose account has no
  local password shall be able to set one from the security page.

### REQ-AUTH-SINGLE-SIGN-ON-005: First admin through SSO

**Intent:** An operator who prepared an IdP can complete first-run setup
without a password. Only a person whom the IdP places in an admin group can
claim the instance.

#### Acceptance criteria

- **AC-AUTH-SINGLE-SIGN-ON-005.1:** In setup mode, the setup page shall show a
  provider button only when the provider is enabled and has at least one group
  rule that grants `admin`. The plugin and policy can be prepared while
  authentication is disabled.
- **AC-AUTH-SINGLE-SIGN-ON-005.2:** When an SSO sign-in in setup mode resolves
  to `admin`, the system shall complete setup with the same promotion as a
  password setup. The pre-auth user's settings, workspaces, and secrets shall
  carry over to the admin account, and the system shall link the identity.
- **AC-AUTH-SINGLE-SIGN-ON-005.3:** When an SSO sign-in in setup mode resolves
  to any role other than `admin`, or to `deny`, the system shall reject it
  with `not_allowed`. Setup mode shall remain available.
- **AC-AUTH-SINGLE-SIGN-ON-005.4:** At most one setup shall complete, whether
  it uses a password or SSO, even when the requests race or a request fails
  after the setup is durably recorded. A later setup request shall create no
  further admin identity. A later SSO callback shall be handled as a normal
  sign-in.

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
  - Kandev public base URL.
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
