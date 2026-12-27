---
status: current
system: plugins
created: 2026-12-16
requirements:
  - REQ-PLUGINS-PACKAGE-INTEGRITY-001
  - REQ-PLUGINS-PACKAGE-INTEGRITY-002
owners:
  - kandev
---

# Plugin Package Integrity System Design

## Purpose and boundaries

The plugin system owns package packaging, archive verification, persisted plugin installation records, marketplace package verification output, and the Settings > Plugins installed/detail surfaces. This design removes the unwired package-signing mechanism (`VerifySignature`, `checksums.txt.sig`, `signed` fields, and `unsigned` badges) while preserving mandatory `checksums.txt` SHA-256 integrity checks and backwards-compatible loading of existing installation records.

Marketplace attribution (`by <owner>` in Browse and `Declared author` in `PluginManifestCard`) remains owned by [native-plugin-attribution.md](native-plugin-attribution.md) and is unchanged except for removing the stale reference to `signed` status.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `AC-PLUGINS-PACKAGE-INTEGRITY-001.1` | [Archive packaging and verification](#archive-packaging-and-verification) |
| `AC-PLUGINS-PACKAGE-INTEGRITY-001.2` | [Persistence and API projection](#persistence-and-api-projection) |
| `AC-PLUGINS-PACKAGE-INTEGRITY-001.3` | [Settings UI and mobile parity](#settings-ui-and-mobile-parity) |
| `AC-PLUGINS-PACKAGE-INTEGRITY-001.4` | [Registry verification and public documentation](#registry-verification-and-public-documentation) |
| `AC-PLUGINS-PACKAGE-INTEGRITY-002.1` | [Archive budgets](#archive-budgets) |
| `AC-PLUGINS-PACKAGE-INTEGRITY-002.2` | [Archive budgets](#archive-budgets) |

## Archive budgets

Direct installs and general verification share a 256 MiB unpacked budget. Registry verification applies 200 MiB for older hosts. Both check declared sizes against remaining capacity and count actual bytes, allowing an extra MiB for tar metadata in the stream. Inspection and extraction preserve `ErrPackageTooLarge` for HTTP 400. Theme and URL download limits remain independent.

## Archive packaging and verification

- `apps/backend/internal/plugins/pkgtar/pkgtar.go`:
  - Remove `checksumsSigFileName`, the package-level `VerifySignature` hook, `InstallResult.Signed`, and `VerifyResult.Signed`.
  - Change `verifyPackageIntegrity(files map[string][]byte) error` to require `checksums.txt`, parse SHA-256 entries via `parseChecksums`, and validate every other archive entry via `verifyChecksums`.
  - Remove the `checksumsSigFileName` exemption from `verifyChecksums` so every file other than `checksums.txt` must be listed with a matching SHA-256 digest; any unlisted file (including a stray `checksums.txt.sig`) fails with `ErrUnlistedFile` before extraction.
- `apps/backend/internal/plugins/pkgtar/themes.go`:
  - Remove `checksumsSigFileName` from `validateThemeFiles`'s `allowed` map and adapt `ReadThemeDirectory` to the `error`-only `verifyPackageIntegrity` return signature.
- `apps/backend/cmd/plugin-pack/pack.go`:
  - Remove `checksumsSigFileName` so `collectPackageFiles` only guards against pre-supplied `checksums.txt`.
- `apps/web/e2e/tests/plugins/theme-package-fixture.ts`:
  - Remove the unused `file !== "checksums.txt.sig"` filter when building test theme tarballs.

## Persistence and API projection

- `apps/backend/internal/plugins/store/store.go`:
  - Remove `Signed bool` from `store.Record` and update package comments to reflect checksum-only integrity.
- `apps/backend/internal/plugins/store/fs_store.go`:
  - `FSStore.Get` unmarshals `<id>.yml` using `gopkg.in/yaml.v3`'s default lenient `yaml.Unmarshal(data, &record)`, which silently ignores unknown fields such as a legacy `signed: false` line. No on-disk migration is needed; subsequent `FSStore.Save` writes omit `signed`.
- `apps/backend/internal/plugins/service_install.go`, `service_sync.go`, `service_themes.go`:
  - Remove `Signed` field assignments when constructing `store.Record`.
- `apps/web/lib/types/plugins.ts`:
  - Remove `signed: boolean` from `PluginRecord`.

## Settings UI and mobile parity

This is a content-only removal inside unchanged desktop and phone settings surfaces; navigation, touch targets, scroll ownership, and card tap geometry do not change.

- `apps/web/components/settings/plugins/plugin-row.tsx`:
  - Remove the `plugin.signed === false` badge (`data-testid="plugin-unsigned-badge"`) from `PluginRowIdentity`. Keep `display_name`, `PluginStatusBadge`, `needsSetup` badge, ID, version, `PluginRepoLink`, `PluginUpdateInfo`, actions, and chevron unchanged.
- `apps/web/components/settings/plugins/plugin-detail.tsx`:
  - Remove the `plugin.signed === false` badge from `PluginDetailHeader`. Keep title, installation status badge, description, and `PluginErrorDiagnostic` unchanged.
- `apps/web/components/settings/plugins/plugin-manifest-card.tsx`:
  - Remove the `plugins:manifestSigned` `ManifestRow` (`Yes`/`No`) from `PluginManifestCard`. Keep ID, version, API version, `Declared author`, Installed timestamp, capabilities, webhooks, and raw manifest toggle unchanged.
- Localization (`apps/web/src/locales/*/plugins.json`):
  - Remove `unsigned`, `manifestSigned`, `yes`, and `no` (confirmed unused outside `plugin-row.tsx`, `plugin-detail.tsx`, and `plugin-manifest-card.tsx`) across `en`, `fr`, `ja`, `ko`, `pt-pt`, `zh-cn`, then regenerate `pseudo` (`pnpm run i18n:pseudo`) and `zh-hk`/`zh-tw` (`pnpm run i18n:zh-hant`), and verify with `pnpm run i18n:check`.
- Mobile parity:
  - Nearest shipped mobile exemplar: `apps/web/e2e/tests/plugins/mobile-plugin-settings-row.spec.ts` (Pixel 5 `mobile-chrome` project).
  - Rendered desktop and phone checks prove that installed plugin rows, detail header, and Manifest card render cleanly without `plugin-unsigned-badge` or a `Signed` row, with zero horizontal overflow (`scrollWidth <= clientWidth`) and preserved touch targets.

## Registry verification and public documentation

- `apps/backend/cmd/plugin-package-verify/main.go`:
  - Remove `Signed bool` from the JSON `output` struct; `plugin-registry/build-index.mjs` already consumes only `id`, `version`, `sha256`, `kind`, `license`, and `file_extensions`.
- `plugin-registry/build-index.test.mjs`:
  - Remove `signed: false` from the `verifiedPackage` fixture helper.
- Public docs:
  - `docs/public/plugins.md`: Remove the "Signed vs. unsigned packages" section, the `checksums.txt.sig` step, the `unsigned` badge description, and `signed` from the `<id>.yml` layout description; state clearly that `checksums.txt` SHA-256 verification is enforced on every install.
  - `docs/public/plugins-manifest.md`: Remove the `signed` row from the runtime record fields table.
  - `docs/public/plugins-authoring.md`: Remove the optional `checksums.txt.sig` entry from the package tree example.

## Failure and compatibility behavior

- Missing `checksums.txt`, mismatched SHA-256 digest, or unlisted archive file (including a stray `checksums.txt.sig`) fails install/verify before extraction or subprocess launch.
- Existing installations whose `<id>.yml` contains `signed: false` load normally on startup (`FSStore.List` / `FSStore.Get`) and drop the legacy key on the next record save.
- No persisted user configuration, plugin data directory, or marketplace catalog schema version changes.

## Related ADRs

- [ADR-2026-12-16-remove-unwired-plugin-signing](../../../decisions/2026-12-16-remove-unwired-plugin-signing.md)
- [ADR-2026-08-01-bitbucket-initial-release-remains-unsigned](../../../decisions/2026-08-01-bitbucket-initial-release-remains-unsigned.md)
