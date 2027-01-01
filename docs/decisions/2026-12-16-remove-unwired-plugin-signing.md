# ADR-2026-12-16-remove-unwired-plugin-signing: Remove Unwired Plugin Package Signing

**Status:** accepted
**Date:** 2026-12-16
**Area:** backend, frontend, protocol

## Context

Kandev's plugin package format included an optional `checksums.txt.sig` entry and an injectable `pkgtar.VerifySignature` hook, along with a persisted `signed` boolean on `store.Record` and an amber `unsigned` badge on every installed plugin row and detail header.

In practice, `pkgtar.VerifySignature` was never wired in production, `plugin-pack` did not generate signatures, and no publisher trust root, key-distribution mechanism, or rotation/revocation policy existed (as noted for Bitbucket in [ADR-2026-08-01-bitbucket-initial-release-remains-unsigned](2026-08-01-bitbucket-initial-release-remains-unsigned.md)). As a result, 100% of installed plugins — including first-party `kdlbs/*` plugins — permanently displayed an `unsigned` warning badge and `Signed: No` in the Manifest card, adding visual noise without actionable trust signal.

## Decision

Remove the unwired plugin package-signing mechanism across the host, packaging tools, registry verifier, UI, and documentation:

- Remove `pkgtar.VerifySignature`, `checksums.txt.sig` special-casing, and `Signed` from `pkgtar.InstallResult`, `pkgtar.VerifyResult`, `store.Record`, `plugin-package-verify` JSON output, and the web `PluginRecord` contract.
- Keep mandatory `checksums.txt` SHA-256 verification for every other file in a plugin or theme archive. Any unlisted file (including `checksums.txt.sig`) is rejected before extraction.
- Preserve backwards-compatible loading of existing `~/.kandev/plugins/<id>.yml` records on disk that still contain a legacy `signed` field; omit `signed` when saving updated records.
- Remove the `unsigned` badge from installed plugin rows and plugin detail headers, and remove the `Signed` row from the Manifest card.
- Keep curated repository attribution (`by <owner>`) in the marketplace catalog without faking verified-publisher badges on installed records.

## Consequences

- Installed plugin rows and detail headers no longer display a permanent `unsigned` warning on every plugin.
- First-party plugin repositories do not need to manage signing secrets, release-workflow changes, or re-releases solely to silence an unwired UI warning.
- Package integrity continues to enforce `checksums.txt` SHA-256 digests on every install and verification pass, while marketplace curation remains the discovery trust boundary.
- Existing installations upgrade cleanly because YAML unmarshaling ignores the legacy `signed` key in `<id>.yml` files.
- Reintroducing cryptographic plugin signing in the future requires a superseding ADR that specifies the trust root, key distribution, rotation and revocation, verifier failure semantics, and UI presentation end to end.

## Alternatives Considered

- **Ship an org-managed Ed25519 key ring and `Verified` badge for official plugins.** Rejected for now because community plugins would carry no badge anyway, and introducing signing keys, multi-repo release workflow changes, and re-releases across official plugin repos adds ongoing operational complexity before cryptographic publisher verification is a product requirement.
- **Ship Sigstore / GitHub Actions OIDC verification.** Rejected due to heavier host dependencies (`sigstore-go` and TUF/X.509 stack), TUF trust-root maintenance for offline hosts, brittle workflow-identity policy matching, and CI/test friction.
- **Hide only the UI `unsigned` badge while keeping `VerifySignature` and `signed` in backend and API types.** Rejected to avoid carrying dead verification hooks, misleading always-false API fields, and stale persistence/documentation surface.
