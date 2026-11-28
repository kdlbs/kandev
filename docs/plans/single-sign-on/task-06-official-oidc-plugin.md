---
id: "06-official-oidc-plugin"
title: "Official OIDC plugin"
status: pending
wave: 2
depends_on:
  - "01-bound-sign-in-transaction"
plan: "plan.md"
requirements:
  - REQ-AUTH-SINGLE-SIGN-ON-006
acceptance_criteria:
  - AC-AUTH-SINGLE-SIGN-ON-006.1
  - AC-AUTH-SINGLE-SIGN-ON-006.2
  - AC-AUTH-SINGLE-SIGN-ON-006.3
  - AC-AUTH-SINGLE-SIGN-ON-006.4
system_design:
  - ../../specs/auth/system-design/single-sign-on.md
---

# Task 06: Official OIDC plugin

## Summary

Publish `kdlbs/kandev-plugin-oidc`. It is a generic OpenID Connect adapter on
the assertion v2 contract. Also publish IdP setup guides in the public
documentation.

## In scope

- The new repository from `kdlbs/kandev-plugin-template` (use
  `/create-kandev-plugin`). It includes:
  - A manifest with the `auth` capability and public `login` and `callback`
    webhooks.
  - The config schema, with `client_secret` marked secret.
  - Discovery, PKCE S256, nonce and state handling, and ID token validation
    (`coreos/go-oidc/v3`).
  - The userinfo fallback, groups claim mapping, and the v2 directive.
- The curated marketplace entry.
- `docs/public/authentication.md` SSO section, with guides for Authentik,
  Keycloak, Entra ID, Okta, and Google.

## Out of scope

- Sign-in policy, which the host owns. Also out of scope: SAML, multiple
  issuers, and IdP logout.

## Acceptance

- Plugin `go test ./...` passes against an `httptest` OIDC provider. Tests
  cover a bad signature, wrong audience, nonce replay, expired token, and a
  missing binding.
- A manual sign-in against a real Authentik instance succeeds, and the issue
  records the result.

## Verification

```bash
(cd ../kandev-plugin-oidc && go test ./... && make package)
(cd apps/web && pnpm e2e:raw --project=auth tests/auth/sso-login.spec.ts)
```

## Files likely touched

- `kdlbs/kandev-plugin-oidc` (new repository)
- `docs/public/authentication.md`
- The curated plugin registry entry, using the current marketplace process

## Dependencies

Task 01, which provides the v2 contract and the callback key.

## Risks

- Authentik's default email mapping may emit `email_verified: false`
  [INFERENCE]. The guide must show the operator how to fix the mapping or
  enable the policy's trust toggle.
- IdPs that require `form_post` are unsupported. The guide must say so.

## Parallelism

`parallel-safe` (separate repository)

## Inputs

- Design section: Official OIDC plugin.
- `docs/public/plugins-authoring.md` and `kdlbs/kandev-plugin-template`.

## Results

Pending.
