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
  - AC-AUTH-SINGLE-SIGN-ON-006.5
system_design:
  - ../../specs/auth/system-design/single-sign-on.md
---

# Task 06: Official OIDC plugin

## Summary

Build `kdlbs/kandev-plugin-oidc` (manifest ID `kandev-plugin-oidc`). It is a
protocol-only OpenID Connect (OIDC) adapter on the assertion v2 contract. The
release and documentation belong to Task 07.

## In scope

- Create a repository from `kdlbs/kandev-plugin-template` using
  `/create-kandev-plugin`.
- Write the manifest. It declares the `auth` capability and the public `login`
  and `callback` webhooks.
- Define the config schema, with `client_secret` marked secret.
- Implement the OIDC flow:
  - Discovery.
  - PKCE S256.
  - Nonce.
  - A bounded state store with single consumption.
  - Comparing the stored binding with the presented binding before code
    redemption.
  - ID token validation with `coreos/go-oidc/v3`.
- Accept UserInfo claims only when their `sub` matches the ID token.
- Map the groups claim and emit the v2 directive.

## Out of scope

- Policy and button labels (the host owns both).
- SAML, multiple issuers, and IdP logout.
- Publishing the release, which belongs to Task 07.

## Acceptance

- `go test ./...` runs against an `httptest` OIDC provider and covers these
  cases:
  - Bad signature.
  - Wrong audience.
  - Expired token.
  - Nonce replay.
  - State reuse.
  - Crossed binding.
  - Mismatched UserInfo `sub`.
  - Mixed-source email.
  - A full state store.

## Verification

```bash
(cd ../kandev-plugin-oidc && go test ./... && make package)
```

## Files likely touched

- The new `kdlbs/kandev-plugin-oidc` repository.

## Dependencies

Task 01, which defines the v2 contract and the callback rules.

## Risks

- IdPs that require `form_post` are unsupported.

## Parallelism

`parallel-safe` because the work happens in a separate repository.

## Inputs

- Design section: Official OIDC plugin.
- `docs/public/plugins-authoring.md` and `kdlbs/kandev-plugin-template`.

## Results

Pending.
