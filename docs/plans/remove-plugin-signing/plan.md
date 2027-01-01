---
created: 2026-12-16
status: implemented
requirements:
  - REQ-PLUGINS-PACKAGE-INTEGRITY-001
system_design:
  - ../../specs/plugins/system-design/package-integrity.md
legacy_specs: []
---

# Implementation Plan: Remove Unwired Plugin Package Signing

## Overview

Remove the unwired plugin package-signing hook (`pkgtar.VerifySignature`), `checksums.txt.sig` handling, persisted/projected `signed` fields, and `unsigned` / `Signed` UI surfaces while preserving mandatory `checksums.txt` SHA-256 verification and backwards-compatible loading of legacy `<id>.yml` plugin records.

Implementation runs in two sequential work orders:
1. **Task 01** removes the backend, CLI, persistence, and registry-verifier signing plumbing and proves checksum-only verification plus legacy-record compatibility.
2. **Task 02** removes the frontend `signed` type, `unsigned` badges, Manifest `Signed` row, orphaned locale entries, updates desktop and phone Playwright E2E coverage, and updates public plugin documentation. Task 02 depends on Task 01 so the full-stack Playwright build exercises the updated backend API and install pipeline.

## Scope

### In scope

- Remove `pkgtar.VerifySignature`, `checksumsSigFileName`, `InstallResult.Signed`, and `VerifyResult.Signed`, enforcing `checksums.txt` coverage over every other archive file (rejecting unlisted `checksums.txt.sig` with `ErrUnlistedFile`).
- Remove `store.Record.Signed` while preserving lenient YAML loading of existing `~/.kandev/plugins/<id>.yml` records containing `signed`.
- Remove `Signed` from `service_install.go`, `service_sync.go`, `service_themes.go`, `cmd/plugin-pack`, `cmd/plugin-package-verify`, and `plugin-registry/build-index.test.mjs`.
- Remove `signed` from `apps/web/lib/types/plugins.ts`, the `unsigned` badge from `PluginRowIdentity` and `PluginDetailHeader`, the `Signed` row from `PluginManifestCard`, and the unused `unsigned`, `manifestSigned`, `yes`, and `no` keys from all `plugins.json` locale files.
- Update unit tests, desktop and phone Playwright E2E specs, and public plugin documentation (`docs/public/plugins.md`, `docs/public/plugins-manifest.md`, `docs/public/plugins-authoring.md`).

### Out of scope

- Implementing cryptographic package signing (Ed25519 or Sigstore/OIDC).
- Adding verified-publisher or official badges to installed plugin rows or detail pages.
- Changing marketplace Browse attribution (`by <owner>`) or `Declared author` labeling.
- Modifying external plugin repositories (`kdlbs/kandev-plugin-*`).

## Technical approach

This is the simplest sufficient removal: delete dead signing fields and hooks rather than masking them only in CSS, and rely on `gopkg.in/yaml.v3`'s lenient unmarshaling in `FSStore.Get` so existing on-disk `<id>.yml` files need no migration.

- **Backend & CLI (`Task 01`):**
  - `apps/backend/internal/plugins/pkgtar/pkgtar.go`: delete `checksumsSigFileName`, `VerifySignature`, `InstallResult.Signed`, `VerifyResult.Signed`; simplify `verifyPackageIntegrity` to return `error`; remove `checksumsSigFileName` skip in `verifyChecksums`.
  - `apps/backend/internal/plugins/pkgtar/themes.go`: remove `checksumsSigFileName` from `validateThemeFiles` and update `ReadThemeDirectory`.
  - `apps/backend/internal/plugins/store/store.go`: remove `Record.Signed`; add legacy-YAML load test in `fs_store_test.go`.
  - `apps/backend/internal/plugins/service_install.go`, `service_sync.go`, `service_themes.go`: drop `Signed` assignments.
  - `apps/backend/cmd/plugin-pack/pack.go`: remove `checksumsSigFileName`.
  - `apps/backend/cmd/plugin-package-verify/main.go` & `plugin-registry/build-index.test.mjs`: drop `Signed` from verifier JSON output and test fixture.
- **Web UI, i18n, E2E & Public Docs (`Task 02`):**
  - `apps/web/lib/types/plugins.ts`: remove `signed: boolean` from `PluginRecord`.
  - `apps/web/components/settings/plugins/plugin-row.tsx`: remove `plugin-unsigned-badge` from `PluginRowIdentity`.
  - `apps/web/components/settings/plugins/plugin-detail.tsx`: remove `unsigned` badge from `PluginDetailHeader`.
  - `apps/web/components/settings/plugins/plugin-manifest-card.tsx`: remove `plugins:manifestSigned` `ManifestRow`.
  - `apps/web/src/locales/*/plugins.json`: remove `unsigned`, `manifestSigned`, `yes`, `no`; regenerate `pseudo` and `zh-hk`/`zh-tw`; verify with `pnpm run i18n:check`.
  - `docs/public/plugins.md`, `docs/public/plugins-manifest.md`, `docs/public/plugins-authoring.md`, and `docs/public/extending-kandev.md`: remove unwired signing documentation.
  - `docs/specs/plugins/system-design/plugins-01.md` and `docs/plans/plugins/GRPC-CONTRACT.md`: align package-format details with the approved checksum-only integrity design.

## ASCII UI preview

Content-only removal inside unchanged desktop and phone Settings > Plugins surfaces (scroll containers, touch targets, card tap overlay, and navigation are unchanged; nearest mobile exemplar: `apps/web/e2e/tests/plugins/mobile-plugin-settings-row.spec.ts`).

### UI-01: Installed plugin row (Settings > Plugins > Installed)

Maps to `AC-PLUGINS-PACKAGE-INTEGRITY-001.3`. Structural requirements: row keeps name, status badge, optional `Setup required` badge, ID, version, repo link, latest version, and action controls; `unsigned` badge is absent on both desktop and phone.

```text
BEFORE (Desktop & Phone):
+-------------------------------------------------------------------+
| GitHub Status  [Active]  [unsigned]          [Disable] [Uninstall] >
| kandev-plugin-github-status  v0.5.0  Repo  Latest v0.6.0          |
+-------------------------------------------------------------------+

AFTER (Desktop):
+-------------------------------------------------------------------+
| GitHub Status  [Active]                      [Disable] [Uninstall] >
| kandev-plugin-github-status  v0.5.0  Repo  Latest v0.6.0          |
+-------------------------------------------------------------------+

AFTER (Phone, 393px — full card tap target, 44px action buttons below):
+-------------------------------------+
| GitHub Status  [Active]           > |
| kandev-plugin-github-status  v0.5.0 |
| Repo  Latest v0.6.0                 |
| [Settings]  [Disable]  [Uninstall]  |
+-------------------------------------+
```

### UI-02: Plugin detail header and Manifest card (Settings > Plugins > :id)

Maps to `AC-PLUGINS-PACKAGE-INTEGRITY-001.3`. Structural requirements: detail header removes the `unsigned` badge; Manifest card removes the `Signed` row while preserving `ID`, `Version`, `API version`, `Declared author`, and `Installed`. On phone, the Manifest grid stacks to a single column inside the existing `settings-scroll-container` with zero horizontal overflow.

```text
BEFORE (Detail header):
GitHub Status   Installation status [Active]  [unsigned]

AFTER (Detail header — Desktop & Phone):
GitHub Status   Installation status [Active]

BEFORE (Manifest card — 2-col desktop / 1-col phone):
+-------------------------------------------------------------------+
| Manifest                                               [View raw] |
| ID           kandev-plugin-github-status   Version    0.5.0       |
| API version  2                             Declared author  kdlbs |
| Signed       no                            Installed  Dec 16 ...  |
+-------------------------------------------------------------------+

AFTER (Manifest card — 2-col desktop / 1-col phone):
+-------------------------------------------------------------------+
| Manifest                                               [View raw] |
| ID           kandev-plugin-github-status   Version    0.5.0       |
| API version  2                             Declared author  kdlbs |
| Installed    Dec 16 ...                                           |
+-------------------------------------------------------------------+
```

Illustrative details: plugin names, versions, timestamps, and button spacing are illustrative; existing `@kandev/ui` Badge/Card tokens and localized labels remain authoritative.

## Tests

- `AC-PLUGINS-PACKAGE-INTEGRITY-001.1`:
  - `apps/backend/internal/plugins/pkgtar/pkgtar_test.go`: verify valid package install/verify succeeds without `Signed`, and an archive containing an unlisted `checksums.txt.sig` fails with `ErrUnlistedFile`.
  - `apps/backend/internal/plugins/pkgtar/theme_test.go`: verify theme package validation still passes and rejects undeclared `checksums.txt.sig`.
  - `apps/backend/cmd/plugin-pack/pack_test.go`: verify `plugin-pack` packages cleanly without `checksumsSigFileName`.
  - `apps/backend/cmd/plugin-package-verify/main_test.go`: verify JSON output omits `signed`.
- `AC-PLUGINS-PACKAGE-INTEGRITY-001.2`:
  - `apps/backend/internal/plugins/store/fs_store_test.go`: verify `FSStore.Get`/`List` loads a legacy `<id>.yml` containing `signed: false` without error, and `FSStore.Save` writes YAML without `signed`.
  - `apps/backend/internal/plugins/service_sync_test.go`: verify sideload sync creates valid records without `Signed`.
- `AC-PLUGINS-PACKAGE-INTEGRITY-001.3`:
  - `apps/web/app/settings/plugins/page.test.tsx`: verify installed rows render status and version without `plugin-unsigned-badge`.
  - `apps/web/components/settings/plugins/plugin-manifest-card.test.tsx`: verify Manifest card renders `Declared author` and omits any `Signed` row.
  - `apps/web/components/settings/plugins/plugin-row.test.tsx`: verify row renders without `signed` field or badge.
- `AC-PLUGINS-PACKAGE-INTEGRITY-001.4`:
  - `plugin-registry/build-index.test.mjs`: verify registry index build works with verifier JSON omitting `signed`.
  - `node scripts/validate-public-docs.mjs`: verify updated `docs/public/plugins*.md` pass public-docs validation.

## E2E tests

- `AC-PLUGINS-PACKAGE-INTEGRITY-001.3` (desktop): `apps/web/e2e/tests/plugins/plugins.spec.ts` (`chromium` project) — install fixture plugin via upload, assert `plugin-row-<id>` shows `Active` and `plugin-unsigned-badge` count is `0`.
- `AC-PLUGINS-PACKAGE-INTEGRITY-001.3` (phone): `apps/web/e2e/tests/plugins/mobile-plugin-settings-row.spec.ts` (`mobile-chrome` Pixel 5 project) — install fixture plugin, assert `plugin-unsigned-badge` count is `0` on the row and detail page, zero horizontal overflow, and preserved touch controls and Manifest card content.

## Work orders

- [x] [Task 01: Remove backend, CLI, and registry plugin signing plumbing](task-01-backend-package-integrity.md)
- [x] [Task 02: Remove plugin signing UI, locales, E2E expectations, and docs](task-02-web-ui-and-docs.md)

## Verification results

Task 01 and Task 02 passed all work-order scenarios. Backend integrity, legacy record compatibility, and registry output passed; the frontend removed signing fields and indicators, and checksum-only docs/locales are validated. Web unit tests passed (208 tests/17 files), typecheck passed, public docs validation passed (61 pages, plus 63 tests), specification validation/lint passed, both builds passed, and desktop/mobile plugin E2E passed (17 desktop tests and 1 phone flow). Reviewed desktop and phone captures are recorded in Task 02 Results. Resolved setup attempts and their evidence are retained there.

## Risks

- **Legacy `<id>.yml` records on existing user machines:** If `FSStore.Get` ever rejected unknown YAML keys, existing installed plugins would be skipped on startup. Mitigated by relying on `yaml.Unmarshal`'s default lenient behavior and adding an explicit regression test in `fs_store_test.go`.
- **Orphaned i18n keys:** Removing `unsigned`, `manifestSigned`, `yes`, and `no` from only `en/plugins.json` would break locale parity. Mitigated by updating all real locales, regenerating `pseudo` and `zh-hant`, and running `pnpm run i18n:check`.
- **Stale E2E build artifacts:** Playwright runs against the built backend binary and Vite bundle; rebuild both before running desktop and mobile E2E tests.
