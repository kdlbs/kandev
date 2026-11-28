# ADR-2026-11-28-host-owned-sso-sign-in-policy: Host owns SSO sign-in policy; an official plugin owns OIDC

**Status:** proposed
**Date:** 2026-11-28
**Area:** backend, frontend, protocol

## Context

[ADR 0050](0050-plugin-external-auth-capability.md) lets an `auth`-capable
plugin assert an external identity on its webhook response. The host then maps
that identity to a user and mints the session. The capability is in production,
but operators still cannot use single sign-on (SSO) safely:

- No IdP plugin is published. The `kandev-plugin-google-oidc` package named in
  ADR 0050 is not in a public repository.
- A plugin cannot set cookies (the relay drops `Set-Cookie`). As a result, it
  cannot bind an OIDC `state` value to the browser that started sign-in. A
  plugin that follows the documented contract therefore remains open to login
  cross-site request forgery (CSRF). In that attack, a victim completes an
  attacker-started callback and is signed in as the attacker.
- ADR 0050 says the host "never creates or elevates an admin". This rule
  prevents first-admin bootstrap through the IdP, mapping IdP groups to roles,
  and an SSO-only instance.
- Each plugin would need its own policy for allowed users, email domains, and
  unverified emails. Every IdP plugin would have to reimplement that policy, and
  the same rules would not be enforced in one place.
- A successful login directive is relayed as the plugin's raw response. A
  rejected login returns a JSON 403 body during top-level browser navigation.

## Decision

1. **The host owns the sign-in transaction.** An auth provider declares both an
   `initiate` webhook and a `callback` webhook. When the initiate webhook runs,
   the host creates a single-use, short-lived login transaction. It stores the
   transaction in host memory, sets an HttpOnly browser-binding cookie, and
   passes the binding value to the plugin. The host accepts a login directive
   only from the declared callback. The directive must echo the binding, and
   the browser must present the same binding cookie. After it accepts or
   rejects the directive, the host replaces the plugin response with a redirect
   to a host-chosen same-origin path, so plugin bodies and `Location` headers
   are not used.
2. **Login assertion v2.** The directive adds the declared `auth_provider` ID,
   `binding`, `email_verified`, and `groups` fields. A directive without the
   binding is rejected. Existing v1 plugins cannot sign users in until they are
   updated. This is an intentional fail-closed break because no public v1 IdP
   plugin exists.
3. **The host owns the sign-in policy.** Each provider has a policy that
   operators configure in Kandev. It controls email trust, allowed email
   domains, group-to-role rules, the default role or denial, whether the role
   syncs on each login, and the organization for new accounts. ADR 0050's
   "never creates or elevates an admin" rule is replaced by this rule: **the
   host grants admin only when an operator-configured group rule maps the
   identity to admin, or when a first-admin bootstrap occurs.** Automatic
   email linking to an existing admin remains forbidden.
4. **Kandev provides a generic OIDC plugin as the reference IdP adapter.**
   `kdlbs/kandev-plugin-oidc` implements Authorization Code with PKCE and
   validates ID tokens. It relays claims without applying policy. SAML and other
   IdPs continue to use the same plugin contract.

## Consequences

- All IdP plugins receive the same policy, the same login-CSRF protection, and
  the same post-login navigation. A plugin's authority is limited to asserting
  validated claims.
- New host state includes an in-memory transaction table, a provider-policy
  table, and an instance-wide local-login setting. A backend restart cancels
  sign-ins in progress, and the user must click the provider button again.
- An IdP administrator who can change groups can grant Kandev admin when an
  operator maps that group to admin. The settings page shows this effect next
  to the rule.
- Each plugin manifest must declare `callback` on every auth provider. The
  manifest validation and `SSOProviders()` skip rules must enforce it.
- ADR 0050 remains accepted for the capability, directive transport, and
  host-minted session. This ADR amends ADR 0050's admin rule and directive
  payload when it is accepted.

## Alternatives Considered

- **First-party OIDC in the backend.** This would remove the plugin hop and
  ensure that one OIDC implementation is maintained. It was rejected because it
  reverses ADR 0050's direction and duplicates the plugin path that SAML still
  needs. The host-side changes in this decision apply in either case.
- **Policy inside each IdP plugin.** This keeps the host small, but each plugin
  must implement policy correctly, and the host cannot provide one settings
  page or enforce last-admin and lockout guards.
- **Allow plugins to set a binding cookie.** This would reopen the cookie
  fixation risk that ADR 0050 closed by dropping plugin `Set-Cookie`, and every
  plugin would still need to validate the cookie correctly.
- **Trusted reverse-proxy headers (forward auth).** This uses no plugin and
  works with Authentik or oauth2-proxy. It was rejected for v1 because it is
  safe only when the backend is reachable through the proxy, and it does not
  support group-based roles or account linking without a header contract. It
  remains a separate future option.
