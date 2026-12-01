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
- Declare `auth`, the reserved adapter webhooks and `min_kandev_version`.
  Before staging, fetch the current signed floor record from a protected
  release-team source. Pin the source and verification key independently
  of candidate inputs. The record names the planned first Stable version
  with production v2 sign-in, not ABI support alone. Set the manifest
  minimum to that version.
- Replace template release rebuilds with candidate-only CI. Stage the exact
  archive and its build evidence for Task 07; remove direct upload and
  publish paths. Do not call or require the production release broker.
  Task 07 owns tag/manual promotion wiring and all publication acceptance.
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
- Candidate CI verifies the active floor record's provenance before
  staging. Its receipt binds archive digest, source commit, staged
  artifact ID, approved minimum and the signed record's identity and
  digest. Reject missing, forged or superseded records even if the
  manifest version agrees. Reject a different manifest minimum.
  Verify the staged bytes and that tag/manual runs cannot publish.
  No broker or live release is required.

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
  node --test scripts/stage-candidate.test.mjs &&
  make verify-package-host KANDEV_TOOLING="$KANDEV_TOOLING_CHECKOUT/apps/backend"
)
```

The packaging pin must be a full commit SHA for the v2 tooling and verified
before building. Task 07 runs the installed-artifact smoke against both hosts.
Candidate CI uses `make verify-package` (all platforms) against the same
pinned tooling, stages that archive, and never substitutes the local
`verify-package-host` output at publication.
If the floor changes before qualification, stage a new candidate against
the newly approved version and issue fresh receipts. Task 07 must rerun
qualification and approve that digest. Never rebuild an approved archive.

## Files likely touched

- The new `kdlbs/kandev-plugin-oidc` repository.
- Candidate workflow and packaging tests in the plugin repository.

## Dependencies

Task 01 for the v2 protocol, and the release team's planned compatibility
floor for candidate staging. No dependency on a published host.

## Risks

- IdPs that require `form_post` are unsupported.

## Parallelism

`parallel-safe` because the work happens in a separate repository.

## Inputs

- Design section: Official OIDC plugin.
- `docs/public/plugins-authoring.md` and `kdlbs/kandev-plugin-template`.

## Results

Not started. Task 01 has not passed its host protocol gate.
The official repository is not reachable with the current GitHub identity:
`gh repo view kdlbs/kandev-plugin-oidc` could not resolve it, and
`git ls-remote --exit-code https://github.com/kdlbs/kandev-plugin-oidc.git HEAD`
returned `Repository not found` (128). The public template was reachable at
`972ead935dd97b2150844eea28a83cd0e19f7ae0`.

The official repository must be made accessible or bootstrapped from that
template. Candidate staging also needs the release team's active signed
compatibility floor and independently configured verification key. No plugin
source, commit, staged archive, or Task 06 gate result exists yet.
