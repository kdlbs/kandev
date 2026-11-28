---
status: draft
system: auth
created: 2026-11-28
owners:
  - tbd
---

# Single Sign-On Requirements

## Overview

Teams that share an auth-enabled Kandev instance need members to sign in with
their existing identity provider (IdP), such as Authentik, Keycloak, Okta,
Microsoft Entra ID, or Google. Operators need the IdP to control who can enter
and which role each person receives. The host already accepts an external
identity from an `auth`-capable plugin
([ADR 0050](../../../decisions/0050-plugin-external-auth-capability.md)). No
usable IdP adapter exists, and the host does not provide sign-in protection,
policy, an SSO-only mode, or first-admin bootstrap.

The auth system owns this capability because it owns identities, sessions,
roles, and login surfaces. The plugin system owns the generic webhook relay and
manifest. The official OIDC plugin is an IdP adapter that satisfies the
contract defined here.

## Terminology

- **SSO provider:** A login option declared by an active `auth`-capable plugin
  through manifest `auth_providers`.
- **Sign-in transaction:** One attempt to sign in or link an identity. It starts
  when the user clicks a provider button and ends when the callback completes or
  the attempt expires.
- **Provider policy:** Operator-configured rules that decide whether an asserted
  identity can sign in and which organization role it receives.
- **Local login:** Email and password sign-in through `/api/v1/auth/login`.

## Requirements

### REQ-AUTH-SINGLE-SIGN-ON-001: Bound sign-in transaction

**Intent:** An SSO callback signs in only the browser that started it, and the
person always lands on a Kandev page that explains the result.

#### Acceptance criteria

- **AC-AUTH-SINGLE-SIGN-ON-001.1:** When a callback completes in a browser that
  did not start the same sign-in transaction, the system shall create no session,
  link no identity, and show the login page with a sign-in-expired message.
- **AC-AUTH-SINGLE-SIGN-ON-001.2:** When a callback reuses a completed
  transaction or arrives more than 10 minutes after the transaction started, the
  system shall reject it in the same way as AC-AUTH-SINGLE-SIGN-ON-001.1.
- **AC-AUTH-SINGLE-SIGN-ON-001.3:** When sign-in succeeds, the system shall
  redirect the browser to the same-origin path recorded when the transaction
  started. The path shall be `/` for sign-in, `/settings/account/security` for
  linking, and `/` for bootstrap. The system shall ignore any plugin-supplied
  redirect target or response body.
- **AC-AUTH-SINGLE-SIGN-ON-001.4:** When sign-in is rejected, the system shall
  redirect to `/login` with one of the error codes `expired`, `not_allowed`,
  `email_unverified`, `account_disabled`, or `failed`. The login page shall
  show the matching localized message on desktop and phone. The page shall not
  reveal whether a matching Kandev account exists.
- **AC-AUTH-SINGLE-SIGN-ON-001.5:** When a plugin emits a login directive from
  any webhook other than a declared provider callback, or from a provider
  callback without the bound transaction value, the system shall reject the
  directive and log the plugin ID and the rejection reason.

### REQ-AUTH-SINGLE-SIGN-ON-002: Provider sign-in policy

**Intent:** Operators decide in Kandev who can sign in through each provider and
which role IdP group membership grants.

**User story:** As an operator, I want to map IdP groups to Kandev roles, so
that access follows our directory instead of manual user administration.

#### Acceptance criteria

- **AC-AUTH-SINGLE-SIGN-ON-002.1:** When an SSO provider has no saved policy,
  the system shall apply this default policy: provider enabled, no domain
  restriction, no group rules, default role `member`, no role sync, and no
  trust for unverified emails.
- **AC-AUTH-SINGLE-SIGN-ON-002.2:** When the asserted email's domain is not in a
  non-empty allowed-domain list, the system shall reject the sign-in with
  `not_allowed`.
- **AC-AUTH-SINGLE-SIGN-ON-002.3:** When group rules exist, the system shall
  grant the highest role from all matching rules (`admin`, then `member`, then
  `guest`). When no rule matches, it shall apply the default role. A default of
  `deny` shall reject the sign-in with `not_allowed`.
- **AC-AUTH-SINGLE-SIGN-ON-002.4:** When role sync is on, each successful
  sign-in shall set the account role to the resolved role. When role sync is
  off, the system shall apply the resolved role only when it creates the
  account.
- **AC-AUTH-SINGLE-SIGN-ON-002.5:** When role sync would demote or disable the
  last active admin, the system shall keep the admin role, complete the sign-in,
  and log a warning.
- **AC-AUTH-SINGLE-SIGN-ON-002.6:** When an unknown identity asserts an email
  that the IdP did not mark as verified and the provider does not trust
  unverified emails, the system shall reject the sign-in with
  `email_unverified`. It shall not link to or create an account.
- **AC-AUTH-SINGLE-SIGN-ON-002.7:** When an unknown identity's verified email
  matches an existing admin account, the system shall reject the automatic link
  with `not_allowed`. Admins can link identities only through
  REQ-AUTH-SINGLE-SIGN-ON-004.
- **AC-AUTH-SINGLE-SIGN-ON-002.8:** When the system creates an account through
  SSO, the account shall join the provider policy's organization. When
  organizations are off, the account shall have no organization.
- **AC-AUTH-SINGLE-SIGN-ON-002.9:** When a provider policy is disabled, the
  login page shall not show the provider and the system shall reject the
  provider's callbacks with `not_allowed`.
- **AC-AUTH-SINGLE-SIGN-ON-002.10:** The system shall let only instance
  operators view and edit provider policies, on a Settings > System > Single
  sign-on page on desktop and phone. An admin-mapped group rule shall display a
  warning that IdP group membership grants Kandev admin.

### REQ-AUTH-SINGLE-SIGN-ON-003: Local login restriction

**Intent:** An operator can make the IdP the only sign-in path for everyone
except a recovery path.

#### Acceptance criteria

- **AC-AUTH-SINGLE-SIGN-ON-003.1:** The system shall provide the instance
  setting local login with the values `all` (default), `admins`, and `none`.
  Only instance operators can change it, from the Single sign-on settings page.
- **AC-AUTH-SINGLE-SIGN-ON-003.2:** When local login excludes an account, a
  correct password shall return HTTP 403 with code `local_login_disabled`. No
  session shall be created. An incorrect password shall keep the existing
  generic 401 response.
- **AC-AUTH-SINGLE-SIGN-ON-003.3:** When local login is `none`, the login page
  shall show only provider buttons. When it is `admins`, the password form shall
  stay available behind an "Administrator sign-in" disclosure.
- **AC-AUTH-SINGLE-SIGN-ON-003.4:** The system shall reject a change to `none`
  with HTTP 409 when the acting operator has no linked SSO identity or no
  enabled provider is offered.
- **AC-AUTH-SINGLE-SIGN-ON-003.5:** When the stored value is `none` and no
  enabled provider is currently offered, the system shall enforce `admins`.
- **AC-AUTH-SINGLE-SIGN-ON-003.6:** When `KANDEV_AUTH_LOCAL_LOGIN` is set, its
  value shall override the stored setting at startup. The settings page shall
  show the value as environment-forced and read-only.
- **AC-AUTH-SINGLE-SIGN-ON-003.7:** When local login excludes an invite's role,
  invite acceptance with a password shall return `local_login_disabled`. The
  invite page shall direct the person to the provider buttons.
- **AC-AUTH-SINGLE-SIGN-ON-003.8:** Personal access tokens shall continue to
  authenticate regardless of the local-login value.

### REQ-AUTH-SINGLE-SIGN-ON-004: Identity linking for existing accounts

**Intent:** Existing local accounts, including admins, can add an SSO identity
deliberately before an operator restricts local login.

#### Acceptance criteria

- **AC-AUTH-SINGLE-SIGN-ON-004.1:** When a signed-in user starts Connect for a
  provider from Settings > Account > Security and completes the callback, the
  system shall link the asserted identity to that user. The system shall not
  create a session or change the user's role.
- **AC-AUTH-SINGLE-SIGN-ON-004.2:** When the asserted identity is already linked
  to another user, the system shall reject the link and leave both accounts
  unchanged.
- **AC-AUTH-SINGLE-SIGN-ON-004.3:** The security page shall list each linked
  provider identity. It shall let the user disconnect an identity unless that
  removal would leave the account with no usable sign-in method. An account has
  no usable sign-in method when it has no other linked identity and either has
  no password or is excluded by local login.

### REQ-AUTH-SINGLE-SIGN-ON-005: First admin through SSO

**Intent:** An operator who has configured an IdP can complete first-run setup
without a local password.

#### Acceptance criteria

- **AC-AUTH-SINGLE-SIGN-ON-005.1:** When authentication is in setup mode and an
  enabled provider is offered, the setup page shall show the provider buttons
  alongside the password wizard.
- **AC-AUTH-SINGLE-SIGN-ON-005.2:** When the first SSO sign-in passes the
  provider policy in setup mode, the system shall promote the pre-auth user to
  admin, keep its settings, workspaces, and secrets, link the identity, and end
  setup mode. This shall follow the same rules as a password setup.
- **AC-AUTH-SINGLE-SIGN-ON-005.3:** When the password wizard or another SSO
  sign-in completes setup first, a concurrent setup callback shall be treated as
  a normal sign-in under REQ-AUTH-SINGLE-SIGN-ON-002.

### REQ-AUTH-SINGLE-SIGN-ON-006: Official OIDC provider

**Intent:** Operators can connect any standards-compliant OpenID Connect IdP
without writing a plugin.

#### Acceptance criteria

- **AC-AUTH-SINGLE-SIGN-ON-006.1:** The `kdlbs/kandev-plugin-oidc` plugin shall
  accept an issuer URL, client ID, client secret, button label, extra scopes,
  groups claim name, and Kandev public base URL. Its settings shall display the
  redirect URI to register in the IdP.
- **AC-AUTH-SINGLE-SIGN-ON-006.2:** The plugin shall use Authorization Code with
  PKCE (S256) and a nonce. It shall accept an identity only after it validates
  the ID token signature, issuer, audience, expiry, and nonce.
- **AC-AUTH-SINGLE-SIGN-ON-006.3:** The plugin shall assert `sub`, `email`,
  `email_verified`, a display name, and the configured groups claim. It shall
  read missing claims from the userinfo endpoint and apply no sign-in policy.
- **AC-AUTH-SINGLE-SIGN-ON-006.4:** The public documentation shall give setup
  steps for Authentik, Keycloak, Microsoft Entra ID, Okta, and Google.

## Out of scope

- SAML, SCIM provisioning, and IdP-initiated sign-in.
- RP-initiated or back-channel logout. Signing out ends only the Kandev session.
- An SSO-specific maximum session age. SSO sessions keep the existing session
  lifetime.
- More than one OIDC issuer for each plugin installation.
- Workspace or organization-unit membership from IdP groups.
- Trusted reverse-proxy header authentication.
