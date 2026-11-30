# ADR-2026-11-28-host-owned-sso-sign-in-policy: Host owns SSO sign-in policy; an official plugin owns OIDC

**Status:** proposed
**Date:** 2026-11-28
**Area:** backend, frontend, protocol

## Context

[ADR 0050](0050-plugin-external-auth-capability.md) introduced the `auth`
plugin capability. An `auth`-capable plugin asserts an external identity on its
webhook response. The host then maps that identity to a user and mints the
session. The capability exists, but operators still cannot use single sign-on
(SSO) safely:

- **No IdP plugin is published.** The `kandev-plugin-google-oidc` package that
  ADR 0050 names is not public.
- **Login CSRF.** The relay drops plugin `Set-Cookie` headers, so a plugin
  cannot bind its OIDC `state` to the browser that started sign-in. A plugin
  that follows the contract is therefore open to login cross-site request
  forgery (CSRF).
- **Shared identity namespace.** The plugin chooses the identity `provider`
  string. As a result, any `auth`-capable plugin can resolve identities
  created through another plugin.
- **Account takeover through email linking.** Automatic linking matches the
  email across the whole instance. Linking then grants the matched account's
  organization and operator tier on the strength of an email claim.
- **Admin rule blocks SSO-only setups.** ADR 0050 states that the host "never
  creates or elevates an admin". This rule prevents first-admin bootstrap
  through the identity provider (IdP), group-to-role mapping, and an SSO-only
  instance.
- **Unclear failures.** A rejected login returns a JSON 403 body to a
  top-level browser navigation.

## Decision

1. **The host owns each sign-in attempt and browser callback route.**
   Provider webhooks are internal adapter entry points, not public SSO routes.
   - The host maintains one current attempt per canonical browser binding.
     Protocol state identifies that attempt independently of the browser
     cookie. Stale callbacks do not consume a newer attempt.
   - The relay never gives plugins the browser or session cookie. The host
     supplies scoped attempt metadata, validates initiate redirects, and
     chooses the destination for every callback outcome.
2. **V2 identities are distinct from legacy identities.** Their persisted
   ownership key is the host-derived plugin/provider pair. An explicit
   issuer and authorization-endpoint approval is required before offering a
   provider. Confirmed replacement of either pin atomically saves the new
   pair, removes that provider's v2 links and fences older attempts.
   Tenant membership is checked before
   linking, sign-in, or role sync.
3. **No automatic email linking.** An unknown identity whose email already
   exists is rejected. An existing account gains an identity only through a
   link that its signed-in owner starts from the same origin.
4. **Login assertion v2.** The assertion adds these fields: `version`,
   `auth_provider`, `binding`, `issuer`, `email_verified`, and `groups`.
   Assertions from v1 plugins are rejected (fail closed). Identities created
   by v1 plugins are no longer reachable.
   Upgrade forces one browser re-login because v1 session provenance is
   unavailable; it does not rotate PATs or reopen setup.
5. **The host owns sign-in policy and instance plugin trust.** The SSO
   authority governs policy, instance-wide plugin code and update sources:
   - When authentication is disabled, the SSO authority is the single user,
     so SSO can be prepared before authentication is enabled.
   - When organizations are off, it is an admin.
   - When organizations are on, it is the instance operator.

   Native plugins have instance trust regardless of manifest capability.
   Activation involving an auth-capable old or new package requires
   approval of the exact candidate. Public sign-in does not grant operator
   authority; first-admin setup preserves the existing placement and
   operator-grant rules.
   The same authority governs auth and tenancy overrides. Operator-only
   deployments quarantine unapproved legacy plugin bytes and update sources.
6. **Auth transitions are serialized.** Last-admin protection is
   tenant-scoped; setup completion is durable and independent of credential
   deletion. Restrictive login preserves a password-bearing SSO authority,
   with host-local credential recovery for passwordless bootstrap.
   Local credential issuance and browser session replacement participate in
   the guard so policy changes and linking cannot act on stale authorization.
7. **Kandev publishes a generic OIDC plugin.** The `kdlbs/kandev-plugin-oidc`
   plugin (manifest ID `kandev-plugin-oidc`) is the reference IdP adapter.
   SAML and other IdPs use the same contract.

## Consequences

- Every IdP plugin gets the same policy, the same CSRF and binding protection,
  and the same outcomes.
- A plugin's authority shrinks to asserting validated claims for its own
  provider namespace.
- The host gains new state:
  - An in-memory attempt table. A restart cancels attempts in progress.
  - Provider policies, v2 identities and durable setup completion.
  - An instance-wide local-login setting.
- An IdP administrator who controls groups can grant Kandev admin through an
  admin rule. The settings page shows this risk next to the rule.
- Instance-wide plugin administration will move from org admins to instance
  operators when organizations are enabled. Auth plugin updates need approval.
- Users who relied on automatic email linking must link from Settings >
  Account > Security once.
- When this ADR is accepted, ADR 0050 is amended to point here for the admin
  rule, the linking rule, and the directive payload.

## Alternatives Considered

- **First-party OIDC in the backend.** This removes the plugin hop. It was
  rejected because it reverses ADR 0050's direction and duplicates the plugin
  path that SAML still needs. The host work in this decision is required
  either way.
- **Policy inside each IdP plugin.** Each plugin would reimplement the rules,
  and the host could not guard last-admin or lockout states.
- **Plugin-set binding cookies.** These reopen the cookie fixation that ADR
  0050 closed.
- **Verified-email auto-linking scoped to a tenant.** This keeps the
  convenience but still lets an IdP email claim stand in for proof of account
  ownership. An explicit link is simpler and safe.
- **Trusted reverse-proxy headers (forward auth).** This is safe only when the
  backend is reachable solely through the proxy. It also has no group roles or
  linking without a header contract. It remains a possible separate proposal.
