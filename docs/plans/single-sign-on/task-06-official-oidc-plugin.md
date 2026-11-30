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
  exact-artifact promotion path. Tag and manual jobs request promotion
  without direct publish credentials; only the broker can publish it.
  Task 07 independently gates the registry on its centrally approved binding.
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
  On both triggers, verify live Stable host-release and asset bindings
  before upload and before finalization, not just signed receipts.
  Qualify asset A, then replace it at the same version/commit, withdraw
  the release, or change it to prerelease without changing the receipt.
  Each blocks publication; unchanged A passes. Cover changes both before
  upload and while the release is still draft. Staged hosts never qualify.
  For both triggers, hold finalization after the last host check and
  attempt normal host withdrawal, reclassification and asset replacement
  through the release authority. Assert they cannot overlap a successful
  publish; if exclusive authority is unavailable, no draft becomes public.
  Verify provider-enforced update/delete protection and a separate
  creation rule for the tagger only. The publisher cannot administer or
  bypass either rule. After the last client check, hold finalization and
  attempt tag movement/deletion as the publisher; the provider refuses
  both. Separately make the tag absent behind that barrier and require
  the provider to refuse implicit creation at finalization with the
  publisher identity; the draft never becomes public. Exercise both
  triggers. This test keeps creation protection active; loss of the trusted
  policy boundary requires provider-atomic ref validation or no publish.
  For both triggers, verify the exact draft ID, approved tag and uploaded
  archive bytes before finalizing by ID. Reject a different draft,
  conflicting tag association or different archive bytes with no public
  release. Hold one writer and exercise the other trigger and recovery;
  neither can change the draft before provider-confirmed completion.
  On the disposable GitHub target use the separate Administration-read
  identity for the fresh effective-immutability check, including recovery.
  Require positive publication under that split. Tag, manual and recovered
  drafts with disabled or unreadable policy must stay private. Verify that
  the policy hold lasts through confirmed finalization.
- Journal each operation and writer epoch using compare-and-set. Drop
  create, upload and finalize acknowledgements after provider receipt and
  terminate the sender. Try tag, manual and recovery successors. None may
  mutate while the old sender retains provider authority or its action
  is unresolved. After fencing and authoritative reconciliation, resume
  only the original IDs. Reject a same-digest asset with a different ID.
  Separately prove authoritative terminal failure/non-creation and that
  only then may a new mutation proceed. In both proofs discard the entire
  provider response, including request ID. Use only the durable pre-send
  intent and independently obtained provider evidence to recover the exact
  IDs or prove terminal non-creation. A fault seam verifies blocking, not
  the evidence source. No production release-admission change without that proof.
  Verify the immutable result's tag, peeled commit and asset digest
  before handing off to the registry.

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
