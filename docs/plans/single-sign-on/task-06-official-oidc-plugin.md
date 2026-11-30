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
  - AC-AUTH-SINGLE-SIGN-ON-006.7
  - AC-AUTH-SINGLE-SIGN-ON-006.8
system_design:
  - ../../specs/auth/system-design/single-sign-on.md
  - ../../specs/auth/system-design/single-sign-on-deployment.md
---

# Task 06: Official OIDC plugin

## Summary

Build `kdlbs/kandev-plugin-oidc` (manifest ID `kandev-plugin-oidc`). It is a
protocol-only OpenID Connect (OIDC) adapter on the assertion v2 contract. The
release and documentation belong to Task 07.

## In scope

- Create a repository from `kdlbs/kandev-plugin-template` using
  `/create-kandev-plugin`.
- Declare the `auth` capability, reserved internal adapter webhooks, and
  `min_kandev_version` at the first stamped release supporting assertion v2.
- Replace template release rebuilds with a staged candidate and approved
  exact-artifact promotion path. Publish as an immutable GitHub release;
  only that job has publish permissions. Task 07 independently gates the
  Kandev registry on its centrally approved binding.
- Define the config schema, with `client_secret` marked secret.
- Implement the OIDC flow:
  - Compare configured/discovered issuer and discovered authorization
    endpoint against host pins on start and callback, before protocol use.
  - PKCE S256.
  - Nonce.
  - A bounded state store with single consumption.
  - Comparing the stored binding with the presented binding before code
    redemption.
  - ID token validation with `coreos/go-oidc/v3`.
- Accept UserInfo claims only when their `sub` matches the ID token.
- Map the groups claim and emit the v2 directive.
- Use host-issued state and the exact host-supplied canonical redirect URI
  in both OIDC steps; no plugin-specific base URL.
- Refuse to start or complete when host-supplied v2 metadata is absent,
  including on unstamped development hosts.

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
  - With otherwise valid state and binding where applicable, change each
    discovery pin independently, including cached discovery. Neither
    mismatch produces an authorization redirect or code exchange.
  - Missing v2 metadata on each flow; no IdP exchange or assertion.
- Exercise both release triggers against a disposable publication target:
  missing evidence, wrong digest, wrong artifact/commit and unapproved
  records refuse upload. With valid evidence, the uploaded bytes equal
  the staged archive, without rebuilding, and the resulting release is
  immutable. Test the promotion entry point used by both triggers.
  For both triggers, absent, untrusted or mismatched host provenance or
  smoke binding must also refuse upload, including a correctly stamped
  launcher lacking verified byte provenance. Verify the signed host
  manifest and both smoke-host receipts from Task 07 in the promotion gate.
  Bind the plugin repository, exact destination tag and tag commit, and
  package version. Resolve the destination tag before upload; its commit,
  normalized version and the verified archive manifest must match approval.
  Both triggers reject with zero uploads when an otherwise valid approval
  is supplied for a different destination tag at the same commit.
  Both triggers also reject evidence from a staged host or a same-version,
  same-commit published host whose bytes differ from the tested asset.
  Require tag rules blocking update/deletion without publisher bypass
  before upload and through finalization. In the disposable fixture, test
  that normal tag movement is denied. Separately simulate loss of the
  protection and tag deletion or movement after draft upload; both triggers
  must abort before publication. Re-read the exact tag before finalization,
  never silently recreate it, and verify the immutable result's tag,
  peeled commit and asset digest before handing off to the registry.

## Verification

```bash
# Set to absolute paths before running from the Kandev repo root.
: "${OIDC_REPO:?Checkout of kdlbs/kandev-plugin-oidc}"
: "${KANDEV_TOOLING_CHECKOUT:?Checkout at the commit pinned in .kandev-tooling-ref}"
(
  cd "$OIDC_REPO" || exit
  test "$(git -C "$KANDEV_TOOLING_CHECKOUT" rev-parse HEAD)" = "$(cat .kandev-tooling-ref)" &&
  npm ci &&
  go test ./... &&
  node --test scripts/promote-release.test.mjs &&
  make verify-package-host KANDEV_TOOLING="$KANDEV_TOOLING_CHECKOUT/apps/backend"
)
```

The packaging pin must be a full commit SHA for the v2 tooling and verified
before building. Task 07 runs the installed-artifact smoke against both hosts.
Candidate CI uses `make verify-package` (all platforms) against the same
pinned tooling, stages that archive, and never substitutes the local
`verify-package-host` output at publication.

## Files likely touched

- The new `kdlbs/kandev-plugin-oidc` repository.
- `.github/workflows/release.yml`, `scripts/promote-release.mjs` and its
  tests in the plugin repository.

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
