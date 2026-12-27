---
id: "01-backend-package-integrity"
specification_version: 1
title: "Remove backend, CLI, and registry plugin signing plumbing"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-PACKAGE-INTEGRITY-001
acceptance_criteria:
  - AC-PLUGINS-PACKAGE-INTEGRITY-001.1
  - AC-PLUGINS-PACKAGE-INTEGRITY-001.2
  - AC-PLUGINS-PACKAGE-INTEGRITY-001.4
system_design:
  - ../../specs/plugins/system-design/package-integrity.md
---

# Task 01: Remove backend, CLI, and registry plugin signing plumbing

## Summary

Remove the unwired `VerifySignature` hook, `checksums.txt.sig` exemptions, and `Signed` struct/JSON/YAML fields across `pkgtar`, `store`, plugin services, `plugin-pack`, `plugin-package-verify`, and `plugin-registry` tests while preserving mandatory `checksums.txt` SHA-256 verification and backwards-compatible loading of legacy `<id>.yml` records.

## In scope

- Remove `checksumsSigFileName`, `VerifySignature`, `InstallResult.Signed`, and `VerifyResult.Signed` from `apps/backend/internal/plugins/pkgtar/pkgtar.go` and `themes.go`, so `checksums.txt` must cover every other file in the archive.
- Remove `Signed` from `store.Record`, `service_install.go`, `service_sync.go`, and `service_themes.go`.
- Add/update tests in `pkgtar_test.go`, `theme_test.go`, `fs_store_test.go`, and `service_sync_test.go`, including proving legacy `<id>.yml` files with `signed: false` load cleanly and re-save without `signed`.
- Remove `checksumsSigFileName` from `apps/backend/cmd/plugin-pack/pack.go`, remove `Signed` from `apps/backend/cmd/plugin-package-verify/main.go`, and remove `signed: false` from `plugin-registry/build-index.test.mjs`.

## Out of scope

- Web UI components, TypeScript types, i18n catalogs, Playwright E2E tests, and `docs/public/` pages (owned by Task 02).
- Cryptographic signing or publisher-verification features.

## Acceptance

- `pkgtar.Install` and `pkgtar.Verify` enforce `checksums.txt` over every other file, reject unlisted `checksums.txt.sig` with `ErrUnlistedFile`, and expose no `VerifySignature` hook or `Signed` field.
- `FSStore.Get`/`List` load a legacy `<id>.yml` containing `signed: false` without error, and `FSStore.Save` and plugin API JSON serialization omit `signed`.
- `plugin-package-verify` JSON output omits `signed`, and `plugin-registry` tests pass without a `signed` field.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/plugins/pkgtar/pkgtar.go","apps/backend/internal/plugins/pkgtar/pkgtar_test.go","apps/backend/internal/plugins/pkgtar/package_integrity_test.go","apps/backend/internal/plugins/pkgtar/themes.go","apps/backend/internal/plugins/pkgtar/theme_test.go","apps/backend/internal/plugins/store/store.go","apps/backend/internal/plugins/store/fs_store.go","apps/backend/internal/plugins/store/fs_store_test.go","apps/backend/internal/plugins/service_install.go","apps/backend/internal/plugins/service_sync.go","apps/backend/internal/plugins/service_sync_test.go","apps/backend/internal/plugins/service_themes.go","apps/backend/cmd/plugin-pack/pack.go","apps/backend/cmd/plugin-pack/pack_test.go","apps/backend/cmd/plugin-package-verify/main.go","apps/backend/cmd/plugin-package-verify/main_test.go","docs/decisions/2026-12-16-remove-unwired-plugin-signing.md","plugin-registry/build-index.mjs","plugin-registry/build-index.test.mjs"],"scenarios":[{"id":"pkgtar-checksum-only","ac":["AC-PLUGINS-PACKAGE-INTEGRITY-001.1"],"owner":"01-backend-package-integrity","setup":"build valid package tarball and tarball with unlisted checksums.txt.sig","action":"run pkgtar.Install and pkgtar.Verify unit tests","expected":"valid checksummed archive installs cleanly; unlisted checksums.txt.sig fails with ErrUnlistedFile","check":"go test ./internal/plugins/pkgtar ./cmd/plugin-pack (nonvisual backend boundary)","surfaces":[]},{"id":"legacy-record-compat","ac":["AC-PLUGINS-PACKAGE-INTEGRITY-001.2"],"owner":"01-backend-package-integrity","setup":"write legacy <id>.yml containing signed: false to FSStore dir","action":"load via FSStore.Get/List, marshal JSON, and persist via FSStore.Save","expected":"record loads without error; JSON and rewritten YAML omit signed","check":"go test ./internal/plugins/store ./internal/plugins (nonvisual persistence and service boundary)","surfaces":[]},{"id":"registry-verifier-omits-signed","ac":["AC-PLUGINS-PACKAGE-INTEGRITY-001.1","AC-PLUGINS-PACKAGE-INTEGRITY-001.4"],"owner":"01-backend-package-integrity","setup":"run plugin-package-verify against valid package and run plugin-registry unit tests","action":"inspect JSON stdout and run node --test on plugin-registry","expected":"verifier JSON contains id, version, sha256, kind and omits signed; build-index tests pass","check":"go test ./cmd/plugin-package-verify and node --test plugin-registry/*.test.mjs (nonvisual CLI/registry boundary)","surfaces":[]}]}
```

## Verification

Highest-risk failure mode: an existing user's `<id>.yml` file on disk containing `signed: false` failing to unmarshal on boot and causing `FSStore.List` to silently skip an installed plugin. Exposed by the `legacy-record-compat` test in `apps/backend/internal/plugins/store/fs_store_test.go`, which writes raw YAML with `signed: false`, reads it back via `Get`/`List`, and verifies round-trip `Save` and JSON serialization omit `signed`.

Scenarios:
- `pkgtar-checksum-only` (`AC-PLUGINS-PACKAGE-INTEGRITY-001.1`): verifies valid checksummed plugin/theme archives succeed and an unlisted `checksums.txt.sig` fails with `ErrUnlistedFile` (nonvisual `pkgtar` and `plugin-pack` boundary).
- `legacy-record-compat` (`AC-PLUGINS-PACKAGE-INTEGRITY-001.2`): verifies legacy `<id>.yml` with `signed: false` loads cleanly and omits `signed` in JSON and re-saved YAML (nonvisual `store` and `plugins` service boundary).
- `registry-verifier-omits-signed` (`AC-PLUGINS-PACKAGE-INTEGRITY-001.1`, `AC-PLUGINS-PACKAGE-INTEGRITY-001.4`): verifies `plugin-package-verify` omits `signed` and `plugin-registry` tests pass (nonvisual CLI/registry boundary).

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/plugins/pkgtar ./internal/plugins/store ./internal/plugins ./cmd/plugin-pack ./cmd/plugin-package-verify)
node --test plugin-registry/*.test.mjs
```

## Files likely touched

- `apps/backend/internal/plugins/pkgtar/pkgtar.go`
- `apps/backend/internal/plugins/pkgtar/pkgtar_test.go`
- `apps/backend/internal/plugins/pkgtar/package_integrity_test.go`
- `apps/backend/internal/plugins/pkgtar/themes.go`
- `apps/backend/internal/plugins/pkgtar/theme_test.go`
- `apps/backend/internal/plugins/store/store.go`
- `apps/backend/internal/plugins/store/fs_store_test.go`
- `apps/backend/internal/plugins/service_install.go`
- `apps/backend/internal/plugins/service_sync.go`
- `apps/backend/internal/plugins/service_sync_test.go`
- `apps/backend/internal/plugins/service_themes.go`
- `apps/backend/cmd/plugin-pack/pack.go`
- `apps/backend/cmd/plugin-pack/pack_test.go`
- `apps/backend/cmd/plugin-package-verify/main.go`
- `apps/backend/cmd/plugin-package-verify/main_test.go`
- `plugin-registry/build-index.test.mjs`

## Dependencies

None.

## Risks

- Dropping `checksumsSigFileName` from `verifyChecksums` means any hand-crafted archive with an unlisted `checksums.txt.sig` will fail with `ErrUnlistedFile`. `plugin-pack` has always rejected `checksums.txt.sig`, so published packages do not contain it.

## Parallelism

`sequential`

## Inputs

- [Plugin Package Integrity Requirements](../../specs/plugins/requirements/package-integrity.md)
- [Plugin Package Integrity System Design](../../specs/plugins/system-design/package-integrity.md)
- [ADR-2026-12-16-remove-unwired-plugin-signing](../../decisions/2026-12-16-remove-unwired-plugin-signing.md)

## Results

```json
[
  {
    "id": "pkgtar-checksum-only",
    "attempt": 1,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree)",
    "digest": "d653f67c39a4a4aa88d85ed68efc3c9c2b75be259c4723f4fa5a92018bf23e1b",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/plugins/pkgtar ./internal/plugins/store ./internal/plugins ./cmd/plugin-pack ./cmd/plugin-package-verify)",
    "observed": "Before production changes, the focused cases failed as expected: Install, Verify, and theme Verify accepted an unlisted checksums.txt.sig. After the change, focused checksum cases and the full package command passed; valid plugin and theme packages still verify and install.",
    "evidence": [
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-01/task-01-red.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-01/task-01-green-focused.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-01/task-01-full-go.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-01/task-01-red.log": "6913a563c6d2bc42fd6a8c3ef2e079944ade3597e57f1f3784861c54f5685204",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-01/task-01-green-focused.log": "943bdbd1da74041b61a8d1c8edac7324d3b0e9a1a6748391a6847f7c081dea0b",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-01/task-01-full-go.log": "82cefd535437327166cb1c427d3d44b15a76eba8167b7ae9601c8968d5f2175a"
    },
    "verdict": "pass"
  },
  {
    "id": "legacy-record-compat",
    "attempt": 1,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree)",
    "digest": "d653f67c39a4a4aa88d85ed68efc3c9c2b75be259c4723f4fa5a92018bf23e1b",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/plugins/pkgtar ./internal/plugins/store ./internal/plugins ./cmd/plugin-pack ./cmd/plugin-package-verify)",
    "observed": "Before production changes, the legacy fixture loaded but JSON retained signed:false. After removing the field, FSStore.Get and List load the legacy YAML, JSON omits signed, FSStore.Save rewrites the YAML without signed, and sideload records omit signed; the full Go command passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-01/task-01-red.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-01/task-01-green-focused.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-01/task-01-full-go.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-01/task-01-red.log": "6913a563c6d2bc42fd6a8c3ef2e079944ade3597e57f1f3784861c54f5685204",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-01/task-01-green-focused.log": "943bdbd1da74041b61a8d1c8edac7324d3b0e9a1a6748391a6847f7c081dea0b",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-01/task-01-full-go.log": "82cefd535437327166cb1c427d3d44b15a76eba8167b7ae9601c8968d5f2175a"
    },
    "verdict": "pass"
  },
  {
    "id": "registry-verifier-omits-signed",
    "attempt": 1,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree)",
    "digest": "d653f67c39a4a4aa88d85ed68efc3c9c2b75be259c4723f4fa5a92018bf23e1b",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 ./cmd/plugin-package-verify); node --test plugin-registry/*.test.mjs",
    "observed": "Before production changes, plugin-package-verify emitted signed:false. After removal, verifier JSON retains id, version, sha256, and kind without signed; all 56 plugin-registry tests passed against a fixture with no signed field.",
    "evidence": [
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-01/task-01-red.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-01/task-01-full-go.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-01/task-01-registry.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-01/task-01-red.log": "6913a563c6d2bc42fd6a8c3ef2e079944ade3597e57f1f3784861c54f5685204",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-01/task-01-full-go.log": "82cefd535437327166cb1c427d3d44b15a76eba8167b7ae9601c8968d5f2175a",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-01/task-01-registry.log": "793a9d4029d6a5382dd1bf9d48d4d05c92ed2ebac7a2873a066d08c47b141459"
    },
    "verdict": "pass"
  }
]
```

No package-signing references remain in backend package integrity code, persistence, services, CLI, or registry test fixtures. The remaining `checksums.txt.sig` mentions are regression fixtures proving ordinary-file checksum enforcement.
