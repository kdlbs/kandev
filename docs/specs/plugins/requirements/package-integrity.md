---
status: active
system: plugins
created: 2026-12-16
owners:
  - kandev
---

# Plugin Package Integrity Requirements

## Overview

Kandev verifies every installed plugin and theme archive against its internal `checksums.txt` manifest before extracting files or executing code. Previously, Kandev also exposed an unwired signature-verification hook, a persisted `signed` field that was always `false`, and an `unsigned` warning badge on every installed plugin. Removing that unwired signing surface eliminates false-alarm warnings on installed plugins and keeps the package-integrity contract honest and simple until a real publisher-trust model is required.

## Terms

- **Package archive:** A `.tar.gz` plugin or theme distribution package containing `manifest.yaml`, its declared files, and `checksums.txt`.
- **Legacy plugin record:** An existing `~/.kandev/plugins/<id>.yml` installation record written by an earlier Kandev release that still contains a `signed` key.

## Requirements

### REQ-PLUGINS-PACKAGE-INTEGRITY-001: Checksum-Only Package Integrity and Installed Presentation

**Intent:** Enforce mandatory `checksums.txt` SHA-256 verification on every plugin and theme package without carrying unwired package-signing fields, hooks, or permanent `unsigned` warnings in the UI.

#### Acceptance criteria

- **AC-PLUGINS-PACKAGE-INTEGRITY-001.1:** When Kandev installs or verifies a plugin or theme package archive, it shall require `checksums.txt` to list and match the SHA-256 digest of every other file in the archive, reject unlisted files (including any `checksums.txt.sig`) and checksum mismatches before extracting files or running code, and omit package-signing fields from installation and verification results.
- **AC-PLUGINS-PACKAGE-INTEGRITY-001.2:** When Kandev loads a legacy plugin record from disk that contains a `signed` field, it shall load the installation without error, omit `signed` from plugin API responses, and omit `signed` when persisting updated records.
- **AC-PLUGINS-PACKAGE-INTEGRITY-001.3:** On desktop and phone viewports, Settings > Plugins installed rows, the plugin detail header, and the plugin Manifest card shall not display an `unsigned` badge or a `Signed` metadata row, while preserving status, setup-required, version, repository, update, and declared-author presentation with zero horizontal overflow.
- **AC-PLUGINS-PACKAGE-INTEGRITY-001.4:** Public plugin documentation and registry package verification shall describe checksum-only package integrity and omit unwired signature-verification fields or claims.

### REQ-PLUGINS-PACKAGE-INTEGRITY-002: Runtime archive size limits

#### Acceptance criteria

- **AC-PLUGINS-PACKAGE-INTEGRITY-002.1:** Direct installation accepts otherwise valid packages up to 256 MiB unpacked across all files, up to 200 MiB per file. Oversized unpacked packages return HTTP 400 with a size error regardless of manifest order.
- **AC-PLUGINS-PACKAGE-INTEGRITY-002.2:** The shared registry rejects packages over 200 MiB unpacked so they cannot displace releases compatible with Kandev 0.111.0.

## Exclusions

- Cryptographic package signing (Ed25519 key rings, Sigstore/OIDC bundles, or detached release signatures).
- Verified-publisher or official-plugin trust badges on installed plugin rows or detail pages.
- Key distribution, rotation, or revocation policies.
- Changes to marketplace repository-owner attribution (`by <owner>` in Browse) or `Declared author` labeling in the Manifest card.
