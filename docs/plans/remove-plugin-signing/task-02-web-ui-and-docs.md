---
id: "02-web-ui-and-docs"
specification_version: 1
title: "Remove plugin signing UI, locales, E2E expectations, and docs"
status: done
wave: 2
depends_on:
  - "01-backend-package-integrity"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-PACKAGE-INTEGRITY-001
acceptance_criteria:
  - AC-PLUGINS-PACKAGE-INTEGRITY-001.2
  - AC-PLUGINS-PACKAGE-INTEGRITY-001.3
  - AC-PLUGINS-PACKAGE-INTEGRITY-001.4
system_design:
  - ../../specs/plugins/system-design/package-integrity.md
---

# Task 02: Remove plugin signing UI, locales, E2E expectations, and docs

## Summary

Remove `signed` from the frontend `PluginRecord` type, remove the `unsigned` badge from installed plugin rows and plugin detail headers, remove the `Signed` row from `PluginManifestCard`, clean up orphaned `plugins.json` locale keys, update desktop and phone Playwright E2E coverage, and update public plugin documentation to describe checksum-only integrity.

## In scope

- Remove `signed: boolean` from `apps/web/lib/types/plugins.ts` and all unit test fixtures referencing it.
- Remove `signed` from all `PluginRecord` test fixtures under `apps/web/lib`, `apps/web/hooks`, `apps/web/components`, and `apps/web/app` so the frontend contract is consistently checksum-only.
- Remove `plugin-unsigned-badge` from `apps/web/components/settings/plugins/plugin-row.tsx` and `plugin-detail.tsx`, and remove the `plugins:manifestSigned` row from `plugin-manifest-card.tsx`.
- Remove unused `unsigned`, `manifestSigned`, `yes`, and `no` keys from all `apps/web/src/locales/*/plugins.json` catalogs, regenerate `pseudo` and `zh-hant`, and pass `pnpm run i18n:check`.
- Update `apps/web/e2e/tests/plugins/plugins.spec.ts`, `mobile-plugin-settings-row.spec.ts`, and `theme-package-fixture.ts` to assert `plugin-unsigned-badge` is absent on desktop and phone viewports with zero horizontal overflow.
- Update `docs/public/plugins.md`, `docs/public/plugins-manifest.md`, `docs/public/plugins-authoring.md`, and `docs/public/extending-kandev.md` to remove unwired signing documentation.

## Scope refinement

Acceptance criterion `AC-PLUGINS-PACKAGE-INTEGRITY-001.4` requires public plugin documentation to describe checksum-only integrity. A repository search found an additional public claim in `docs/public/extending-kandev.md` (“signed-or-unsigned tarball”), so this page is included in the docs cleanup. No acceptance criterion is replaced or narrowed.

The implementation review also found old signing behavior in `docs/specs/plugins/requirements/plugins.md`, `docs/specs/plugins/system-design/marketplace.md`, `native-plugin-attribution.md`, `plugins-01.md`, `plugins-03.md`, and `plugins-04.md`, plus the package-format example in `docs/plans/plugins/GRPC-CONTRACT.md`. The approved package-integrity design and [ADR-2026-12-16-remove-unwired-plugin-signing](../../decisions/2026-12-16-remove-unwired-plugin-signing.md) supersede those claims; these references are updated to match `AC-PLUGINS-PACKAGE-INTEGRITY-001.1` and `.4`. No acceptance criterion is replaced or narrowed.

The independent review of implementation identity `0fbce6dea32556d9097e4fbb51c00c41edf464715b48102ae0b4ede3bb7d64f2` found stale `signing status` text in the public screenshot alt text and skipped numbers in the install pipeline list. The alt text is corrected under `AC-PLUGINS-PACKAGE-INTEGRITY-001.4`; the numbering fix is editorial and replaces no criterion. The same review identified undelivered specification lifecycle state; following spec-driven-development Phase 5 step 6, the matching requirement, system design, and plan are promoted after both work orders pass. These corrections do not replace or narrow acceptance criteria.

## Out of scope

- Backend Go packages and CLI tools (owned by Task 01).
- Adding any replacement trust or verified badge to installed plugin rows or detail pages.
- Changing Browse catalog attribution (`by <owner>`) or `Declared author` copy.

## Acceptance

- Desktop and phone Settings > Plugins installed rows, detail header, and Manifest card render without `plugin-unsigned-badge` or a `Signed` row, preserving all existing badges, links, actions, touch targets, and zero horizontal overflow.
- Frontend typecheck, unit tests, and `pnpm run i18n:check` pass with zero missing or orphaned `plugins` keys.
- Public docs pass `node scripts/validate-public-docs.mjs` and contain no claims about unwired `checksums.txt.sig` verification or `unsigned` badges.

## ASCII UI preview

Excerpt from [plan.md](plan.md#ascii-ui-preview) (`AC-PLUGINS-PACKAGE-INTEGRITY-001.3`):

```text
UI-01: Installed plugin row (Desktop):
+-------------------------------------------------------------------+
| GitHub Status  [Active]                      [Disable] [Uninstall] >
| kandev-plugin-github-status  v0.5.0  Repo  Latest v0.6.0          |
+-------------------------------------------------------------------+

UI-01: Installed plugin row (Phone, 393px):
+-------------------------------------+
| GitHub Status  [Active]           > |
| kandev-plugin-github-status  v0.5.0 |
| Repo  Latest v0.6.0                 |
| [Settings]  [Disable]  [Uninstall]  |
+-------------------------------------+

UI-02: Plugin detail header & Manifest card:
GitHub Status   Installation status [Active]

+-------------------------------------------------------------------+
| Manifest                                               [View raw] |
| ID           kandev-plugin-github-status   Version    0.5.0       |
| API version  2                             Declared author  kdlbs |
| Installed    Dec 16 ...                                           |
+-------------------------------------------------------------------+
```

## Scenarios

```json
{"version":1,"inputs":["apps/web/lib/types/plugins.ts","apps/web/lib/api/domains/plugins-api.test.ts","apps/web/lib/keyboard/plugin-shortcuts.test.ts","apps/web/lib/settings-discovery/plugin-targets.test.ts","apps/web/lib/state/slices/plugins/plugins-slice.test.ts","apps/web/lib/plugins/active-plugin.test.ts","apps/web/hooks/use-plugin-shortcuts.test.ts","apps/web/hooks/domains/plugins/use-plugin-setup-status.test.ts","apps/web/components/settings/plugins/plugin-row.tsx","apps/web/components/settings/plugins/plugin-row.test.tsx","apps/web/components/settings/plugins/plugin-detail.tsx","apps/web/components/settings/plugins/plugin-manifest-card.tsx","apps/web/components/settings/plugins/plugin-manifest-card.test.tsx","apps/web/components/settings/plugins/plugin-error-diagnostic.test.tsx","apps/web/components/settings/plugins/plugin-repository-transport.test.tsx","apps/web/components/settings/plugins/plugin-shortcuts-card.test.tsx","apps/web/components/settings/plugins/uninstall-plugin-dialog.test.tsx","apps/web/components/settings/plugins/use-plugin-actions.test.tsx","apps/web/components/settings/plugins/use-plugin-config-form.test.ts","apps/web/app/settings/plugins/page.test.tsx","apps/web/app/settings/plugins/page-auto-update.test.tsx","apps/web/src/locales/en/plugins.json","apps/web/src/locales/fr/plugins.json","apps/web/src/locales/ja/plugins.json","apps/web/src/locales/ko/plugins.json","apps/web/src/locales/pseudo/plugins.json","apps/web/src/locales/pt-pt/plugins.json","apps/web/src/locales/zh-cn/plugins.json","apps/web/src/locales/zh-hk/plugins.json","apps/web/src/locales/zh-tw/plugins.json","apps/web/e2e/tests/plugins/plugins.spec.ts","apps/web/e2e/tests/plugins/mobile-plugin-settings-row.spec.ts","apps/web/e2e/tests/plugins/theme-package-fixture.ts","docs/specs/plugins/requirements/plugins.md","docs/specs/plugins/system-design/marketplace.md","docs/specs/plugins/system-design/native-plugin-attribution.md","docs/specs/plugins/system-design/plugins-01.md","docs/specs/plugins/system-design/plugins-03.md","docs/specs/plugins/system-design/plugins-04.md","docs/plans/plugins/GRPC-CONTRACT.md","docs/public/plugins.md","docs/public/plugins-manifest.md","docs/public/plugins-authoring.md","docs/public/extending-kandev.md"],"scenarios":[{"id":"installed-plugins-no-unsigned-badge-desktop","ac":["AC-PLUGINS-PACKAGE-INTEGRITY-001.2","AC-PLUGINS-PACKAGE-INTEGRITY-001.3"],"owner":"02-web-ui-and-docs","setup":"install fixture plugin tarball on desktop Settings > Plugins","action":"inspect installed plugin row, detail header, and expanded Manifest card","expected":"row and detail header show Active without plugin-unsigned-badge; Manifest card omits Signed row and retains Declared author","check":"Playwright chromium plugins.spec.ts plus UI review of desktop capture","surfaces":["desktop"]},{"id":"installed-plugins-no-unsigned-badge-phone","ac":["AC-PLUGINS-PACKAGE-INTEGRITY-001.3"],"owner":"02-web-ui-and-docs","setup":"install fixture plugin tarball on Pixel 5 Settings > Plugins","action":"inspect installed plugin row, tap card to open detail page, expand Manifest card","expected":"no plugin-unsigned-badge or Signed row on row or detail; touch targets >= 44px and zero horizontal overflow","check":"Playwright mobile-chrome mobile-plugin-settings-row.spec.ts plus UI review of phone capture","surfaces":["phone"]},{"id":"locales-and-public-docs-clean","ac":["AC-PLUGINS-PACKAGE-INTEGRITY-001.4"],"owner":"02-web-ui-and-docs","setup":"updated locale catalogs and public plugin guides","action":"run i18n:check, typecheck, web unit tests, and validate-public-docs.mjs","expected":"all locale parity/orphan checks, unit tests, and public docs validation pass with no signing claims about plugin packages","check":"pnpm i18n:check, vitest, and tsc plus validate-public-docs.mjs (nonvisual docs/i18n boundary)","surfaces":[]}]}
```

## Verification

Highest-risk failure mode: stale `plugin-unsigned-badge` assertions in E2E tests or orphaned/mismatched keys in one of the 9 locale files breaking CI, or a layout/overflow regression when removing the badge/row on phone viewports. Exposed by running `pnpm run i18n:check`, targeted Vitest suites, `tsc --noEmit`, and both desktop (`chromium`) and phone (`mobile-chrome`) Playwright plugin E2E suites after rebuilding backend + web.

Scenarios:
- `installed-plugins-no-unsigned-badge-desktop` (`AC-PLUGINS-PACKAGE-INTEGRITY-001.2`, `AC-PLUGINS-PACKAGE-INTEGRITY-001.3`): verifies desktop installed row, detail header, and Manifest card omit signing indicators and include UI capture review.
- `installed-plugins-no-unsigned-badge-phone` (`AC-PLUGINS-PACKAGE-INTEGRITY-001.3`): verifies Pixel 5 phone row, detail header, and Manifest card omit signing indicators with preserved touch targets, zero horizontal overflow, and UI capture review.
- `locales-and-public-docs-clean` (`AC-PLUGINS-PACKAGE-INTEGRITY-001.4`): verifies i18n parity, web unit tests, typecheck, and public docs validation.

```bash
(cd apps && pnpm --filter @kandev/web run i18n:check)
(cd apps && pnpm --filter @kandev/web exec tsc --noEmit)
(cd apps && pnpm --filter @kandev/web exec vitest run app/settings/plugins/page.test.tsx app/settings/plugins/page-auto-update.test.tsx components/settings/plugins/plugin-manifest-card.test.tsx components/settings/plugins/plugin-row.test.tsx components/settings/plugins/plugin-error-diagnostic.test.tsx components/settings/plugins/plugin-repository-transport.test.tsx components/settings/plugins/plugin-shortcuts-card.test.tsx components/settings/plugins/uninstall-plugin-dialog.test.tsx components/settings/plugins/use-plugin-actions.test.tsx components/settings/plugins/use-plugin-config-form.test.ts)
node scripts/validate-public-docs.mjs
make build-backend
make build-web
(cd apps/web && E2E_PORT_OFFSET=29 KANDEV_E2E_DOCKER_PROBE_TIMEOUT=0 pnpm e2e:run --host --no-build --project chromium -- e2e/tests/plugins/plugins.spec.ts)
(cd apps/web && E2E_PORT_OFFSET=29 KANDEV_E2E_DOCKER_PROBE_TIMEOUT=0 pnpm e2e:run --host --no-build --project mobile-chrome -- e2e/tests/plugins/mobile-plugin-settings-row.spec.ts)
```

## Files likely touched

- `apps/web/lib/types/plugins.ts`
- `apps/web/lib/api/domains/plugins-api.test.ts`
- `apps/web/lib/keyboard/plugin-shortcuts.test.ts`
- `apps/web/lib/settings-discovery/plugin-targets.test.ts`
- `apps/web/lib/state/slices/plugins/plugins-slice.test.ts`
- `apps/web/lib/plugins/active-plugin.test.ts`
- `apps/web/hooks/use-plugin-shortcuts.test.ts`
- `apps/web/hooks/domains/plugins/use-plugin-setup-status.test.ts`
- `apps/web/components/settings/plugins/plugin-row.tsx`
- `apps/web/components/settings/plugins/plugin-row.test.tsx`
- `apps/web/components/settings/plugins/plugin-detail.tsx`
- `apps/web/components/settings/plugins/plugin-manifest-card.tsx`
- `apps/web/components/settings/plugins/plugin-manifest-card.test.tsx`
- `apps/web/components/settings/plugins/plugin-error-diagnostic.test.tsx`
- `apps/web/components/settings/plugins/plugin-repository-transport.test.tsx`
- `apps/web/components/settings/plugins/plugin-shortcuts-card.test.tsx`
- `apps/web/components/settings/plugins/uninstall-plugin-dialog.test.tsx`
- `apps/web/components/settings/plugins/use-plugin-actions.test.tsx`
- `apps/web/components/settings/plugins/use-plugin-config-form.test.ts`
- `apps/web/app/settings/plugins/page.test.tsx`
- `apps/web/app/settings/plugins/page-auto-update.test.tsx`
- `apps/web/src/locales/en/plugins.json`
- `apps/web/src/locales/fr/plugins.json`
- `apps/web/src/locales/ja/plugins.json`
- `apps/web/src/locales/ko/plugins.json`
- `apps/web/src/locales/pseudo/plugins.json`
- `apps/web/src/locales/pt-pt/plugins.json`
- `apps/web/src/locales/zh-cn/plugins.json`
- `apps/web/src/locales/zh-hk/plugins.json`
- `apps/web/src/locales/zh-tw/plugins.json`
- `apps/web/e2e/tests/plugins/plugins.spec.ts`
- `apps/web/e2e/tests/plugins/mobile-plugin-settings-row.spec.ts`
- `apps/web/e2e/tests/plugins/theme-package-fixture.ts`
- `docs/public/plugins.md`
- `docs/public/plugins-manifest.md`
- `docs/public/plugins-authoring.md`
- `docs/public/extending-kandev.md`
- `docs/specs/plugins/system-design/plugins-01.md`
- `docs/plans/plugins/GRPC-CONTRACT.md`

## Dependencies

- `01-backend-package-integrity`

## Risks

- Rebuilding both backend and web binaries is required before Playwright runs; running Playwright against stale build outputs will still observe the old `signed` field and `unsigned` badge.

## Parallelism

`sequential`

## Inputs

- [Plugin Package Integrity Requirements](../../specs/plugins/requirements/package-integrity.md)
- [Plugin Package Integrity System Design](../../specs/plugins/system-design/package-integrity.md)
- [Implementation Plan](plan.md)

## Results

```json
[
  {
    "id": "installed-plugins-no-unsigned-badge-desktop",
    "attempt": 1,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree)",
    "digest": "04ce9b02ac3f6ebd27a27b570989d701b9978f6d8947036d2ce5f6b374b6788d",
    "command": "(cd apps/web && E2E_PORT_OFFSET=29 KANDEV_E2E_DOCKER_PROBE_TIMEOUT=0 pnpm e2e:run --host --no-build --project chromium -- e2e/tests/plugins/plugins.spec.ts)",
    "observed": "The managed Chromium plugin suite passed all 17 tests. Installed row, detail header, and Manifest checks found no unsigned badge or Signed row; Declared author and plugin status remained visible. The test flow also covered install, corrupted-package recovery, disable/enable, and uninstall. Desktop captures were reviewed for clear hierarchy, preserved controls, and no lost plugin metadata.",
    "evidence": [
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-e2e-desktop-final.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-e2e-desktop-final-captures.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-unit.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-row-desktop.png",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-detail-header-desktop.png",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-manifest-desktop.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-e2e-desktop-final.log": "52659cd2855fce663b76181e298248d9f43712df09d22b4afb8bdb7fda44b029",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-e2e-desktop-final-captures.log": "ba016044d5e180a2b8ce7e128f7748baa8706936bb98b079b277290fd1261c82",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-unit.log": "209c06011e98fd23cc9fc43d8b0d52eb1b19c9af1928a2385bad9051006e25dd",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-row-desktop.png": "2d8ca9cbd8e4322bd5505d00cf6db328bc04d477c8000761a9031b8f05da48c7",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-detail-header-desktop.png": "8e54a5a4496db4adb2d9df278ce5baa0db684da70c8de5c68e5ef26f6bc72fb8",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-manifest-desktop.png": "1b9e0273781cc81d8ca6ac29299595c88cf6ab2abd0d48ddaf1a83751f1d9ef9"
    },
    "review": {
      "desktop": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-row-desktop.png",
        "simplicity": "The row keeps status, optional setup status, ID/version/repository details, and its actions. The detail header and Manifest card retain the information needed to identify and manage the plugin.",
        "visual": "The row and detail surfaces remain compact and readable. The Manifest card keeps Declared author and other fields without an empty Signed row; controls remain clear."
      }
    },
    "verdict": "pass"
  },
  {
    "id": "installed-plugins-no-unsigned-badge-phone",
    "attempt": 1,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree)",
    "digest": "04ce9b02ac3f6ebd27a27b570989d701b9978f6d8947036d2ce5f6b374b6788d",
    "command": "(cd apps/web && E2E_PORT_OFFSET=29 KANDEV_E2E_DOCKER_PROBE_TIMEOUT=0 pnpm e2e:run --host --no-build --project mobile-chrome -- e2e/tests/plugins/mobile-plugin-settings-row.spec.ts)",
    "observed": "The final Pixel 5 mobile-chrome flow passed. It verified the installed row, disabled detail header, Manifest card with Declared author, absence of unsigned/Signed indicators, zero horizontal overflow, controls at least 44px, and uninstall cancellation recovery. Earlier port 18101 collision was an infrastructure failure before the test; the retry used E2E_PORT_OFFSET=29 and passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-e2e-phone-final.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-e2e-phone-final-captures.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-e2e-phone-port-collision.txt",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-row-phone.png",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-detail-header-phone.png",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-manifest-phone.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-e2e-phone-final.log": "63dd0d1f5ab88b2f6c02057c6db991bc162189acca02e4ee4e3631326184c4be",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-e2e-phone-final-captures.log": "a34d38ad789d285d4c203d6e28cce6277ca61c76fefeaba00aa896c249927edb",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-e2e-phone-port-collision.txt": "fcceb83213428c4d44883994762767dd9c464a428b7e35b91a1896fabfd984c1",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-row-phone.png": "d0b6dc97385cac54ed027e20c6b368ad6dfecf274bac6d7dfadee20b5e178517",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-detail-header-phone.png": "ccf937cd0af6859b19937f123ddd356d35b4821fe7906b09d810b14e69d9545e",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-manifest-phone.png": "a0c8f72c94cf3bead409d5d12896e63c6b31da0ca0540b7bc2bd6f68c62ffbe8"
    },
    "review": {
      "phone": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-row-phone.png",
        "simplicity": "The whole row remains readable and its Settings, Disable, and Uninstall controls stay usable. The disabled detail state is clear, and uninstall cancellation returns to the plugin surface.",
        "visual": "At phone width, the row and Manifest fields fit without horizontal overflow. Declared author and status remain visible; removing the badge and Signed row leaves no awkward gap."
      }
    },
    "verdict": "pass"
  },
  {
    "id": "locales-and-public-docs-clean",
    "attempt": 1,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree)",
    "digest": "04ce9b02ac3f6ebd27a27b570989d701b9978f6d8947036d2ce5f6b374b6788d",
    "command": "pnpm --filter @kandev/web run i18n:check; NODE_OPTIONS=--max-old-space-size=8192 pnpm --filter @kandev/web exec tsc --noEmit; targeted Vitest plugin suites; node scripts/validate-public-docs.mjs; node --test scripts/validate-public-docs.test.mjs; make build-backend; make build-web; python3 scripts/list-docs.py validate; python3 scripts/lint-spec-files.py --all",
    "observed": "i18n check passed with pseudo in sync and all supported locales complete; the checker also reports 824 existing orphan catalog entries across the workspace. The targeted web suite passed 208 tests in 17 files, final typecheck exited 0, public docs validation covered 61 pages, public-docs tests passed 63/63, list-docs validated 502 decisions and 2325 specifications, spec lint passed, and both backend and web builds passed. The red Vitest run first exposed the unsigned badge and Signed row; initial typecheck attempts hit memory pressure or missing ignored generated changelog files, resolved by generating those files and running with an 8 GB Node heap. Initial raw Playwright invocation could not load its nested project config; the managed runner succeeded after fixing a duplicate declaration and Playwright callback argument.",
    "evidence": [
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-i18n.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-typecheck-final.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-unit.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-public-docs-validator.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-public-docs-tests.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-spec-list-docs.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-spec-lint.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-build-backend.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-build-web.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-red-unit-verified.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-typecheck.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-typecheck-8gb.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-e2e-desktop.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-e2e-desktop-managed.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-e2e-desktop-retry1.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-i18n.log": "6c98611b86565186dc018f879e576c692d1429eab51775724c5dd7f977c8634a",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-typecheck-final.log": "ba4ceb43b6733a00322003de84270a5bb8e1f684792e26f28ea89ac0201638e9",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-unit.log": "209c06011e98fd23cc9fc43d8b0d52eb1b19c9af1928a2385bad9051006e25dd",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-public-docs-validator.log": "ad94bca633a67dfb0523c9f471165c53bf87867a1f927a2e2047381a6341c8e4",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-public-docs-tests.log": "68d90ce9009eaf9e71822204665a75b73995c18f56ff692200f4ddccaefec9b5",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-spec-list-docs.log": "7bf127a1dc9e28e7f43cec7784a2fae44b4d62b655be4eac2189bb73d06d693c",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-build-backend.log": "ecba537c66d8e1839c8913fe9cd543f5c05df34590a9f11ddd4c4553837392dd",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-build-web.log": "878241c2172e3fecb02fefaf5cd5f34e8487b41ce4b7e0986bbd4c5b9146b1f4",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-red-unit-verified.log": "6edb766321bdafcbb82c7e83399bebe9414bc231d3f26613a593666fa2e5e16c",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-typecheck.log": "b503490e84706434ab7e534dd8e8b4d82955b4c53bdd260445ad4a1a89bca148",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-typecheck-8gb.log": "0cef72b785fb98e2c44399680d7b17bdd83c007e389ffd8688e5fdaa2a7be923",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-e2e-desktop.log": "47c4831d9154dd407193d21c1bd4533554d455831333f778f31911aaeeb982fa",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-e2e-desktop-managed.log": "5482e6cb64b24ded91344e976f713f11b1b38e8dd2efa6fadd2e6b3eaffbf938",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-e2e-desktop-retry1.log": "c5d885d2fce8dc85e183145750c1177aec2dd0fc1ae6e2acb392f5f08d84d394"
    },
    "verdict": "pass"
  },
  {
    "id": "installed-plugins-no-unsigned-badge-desktop",
    "attempt": 2,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree)",
    "digest": "f879f851190a221dd63e7fd8e12badaa9d812195d656f2f6b2db02a28200fd86",
    "command": "(cd apps/web && E2E_PORT_OFFSET=29 KANDEV_E2E_DOCKER_PROBE_TIMEOUT=0 pnpm e2e:run --host --no-build --project chromium -- e2e/tests/plugins/plugins.spec.ts)",
    "observed": "After the documentation and lifecycle corrections, the managed Chromium plugin suite passed all 17 tests. The row, detail, and Manifest code did not change; the previously reviewed captures remain representative and show preserved status/actions and Declared author with no signing indicator.",
    "evidence": [
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-03/review-e2e-desktop.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-row-desktop.png",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-detail-header-desktop.png",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-manifest-desktop.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-03/review-e2e-desktop.log": "14f161f5eee8de4511c3ec16839656126790e671f2b96f4723c7b82a85af102a",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-row-desktop.png": "2d8ca9cbd8e4322bd5505d00cf6db328bc04d477c8000761a9031b8f05da48c7",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-detail-header-desktop.png": "8e54a5a4496db4adb2d9df278ce5baa0db684da70c8de5c68e5ef26f6bc72fb8",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-manifest-desktop.png": "1b9e0273781cc81d8ca6ac29299595c88cf6ab2abd0d48ddaf1a83751f1d9ef9"
    },
    "review": {
      "desktop": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-row-desktop.png",
        "simplicity": "The installed row retains its status, optional setup state, metadata, and actions; the detail and Manifest surfaces retain plugin identity and Declared author.",
        "visual": "The reviewed desktop captures remain clear and compact. The removed signing text leaves no empty Signed row or unsigned badge."
      }
    },
    "verdict": "pass",
    "resolution": "Reran the full managed Chromium plugin suite after the documentation corrections; all 17 tests passed. The UI source and reviewed captures are unchanged."
  },
  {
    "id": "installed-plugins-no-unsigned-badge-phone",
    "attempt": 2,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree)",
    "digest": "f879f851190a221dd63e7fd8e12badaa9d812195d656f2f6b2db02a28200fd86",
    "command": "(cd apps/web && E2E_PORT_OFFSET=29 KANDEV_E2E_DOCKER_PROBE_TIMEOUT=0 pnpm e2e:run --host --no-build --project mobile-chrome -- e2e/tests/plugins/mobile-plugin-settings-row.spec.ts)",
    "observed": "After the documentation and lifecycle corrections, the final Pixel 5 mobile-chrome flow passed. UI code was unchanged; the reviewed captures still show the disabled detail state and Declared author, and the E2E asserts no signing indicators, no horizontal overflow, usable touch controls, and uninstall cancellation recovery.",
    "evidence": [
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-03/review-e2e-phone.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-row-phone.png",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-detail-header-phone.png",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-manifest-phone.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-03/review-e2e-phone.log": "012464e0af6e5fdf9cb1365fe6999e9d2b04adc5059e5d18eeaf2444e9dd6ccd",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-row-phone.png": "d0b6dc97385cac54ed027e20c6b368ad6dfecf274bac6d7dfadee20b5e178517",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-detail-header-phone.png": "ccf937cd0af6859b19937f123ddd356d35b4821fe7906b09d810b14e69d9545e",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-manifest-phone.png": "a0c8f72c94cf3bead409d5d12896e63c6b31da0ca0540b7bc2bd6f68c62ffbe8"
    },
    "review": {
      "phone": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/plugin-row-phone.png",
        "simplicity": "The row actions remain usable, the disabled detail state is clear, and cancelling uninstall returns to the plugin surface.",
        "visual": "The phone captures fit without horizontal overflow. Declared author and status remain visible without badge clutter or an empty Manifest row."
      }
    },
    "verdict": "pass",
    "resolution": "Reran the managed Pixel 5 mobile plugin flow after the documentation corrections; it passed. The UI source and reviewed captures are unchanged."
  },
  {
    "id": "locales-and-public-docs-clean",
    "attempt": 2,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree)",
    "digest": "f879f851190a221dd63e7fd8e12badaa9d812195d656f2f6b2db02a28200fd86",
    "command": "node scripts/validate-public-docs.mjs; node --test scripts/validate-public-docs.test.mjs; python3 scripts/list-docs.py validate; python3 scripts/lint-spec-files.py --all; pnpm --filter @kandev/web run i18n:check; NODE_OPTIONS=--max-old-space-size=8192 pnpm --filter @kandev/web exec tsc --noEmit; targeted Vitest plugin suites (17 files); git diff --check",
    "observed": "All four review-requested checks passed: 61 public docs pages validated, all 63 public-docs tests passed, 502 decisions and 2325 specifications validated, and all specification files passed lint. i18n passed with all supported locales complete and no missing keys; the checker continues to report 824 workspace-wide orphan entries. Typecheck exited 0 with no diagnostics and 208 tests passed in 17 files. Spot-check confirmed no signing-status claim and sequential steps 1–5. The requirement is now active, the system design current, and the plan implemented. Backend and web builds from the prior passing attempt remain applicable because this review correction changed documentation and lifecycle metadata only.",
    "evidence": [
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-03/review-public-docs.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-03/review-public-docs-tests.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-03/review-list-docs.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-03/review-spec-lint.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-03/review-i18n.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-03/review-unit.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-03/review-typecheck-result.txt",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-03/review-public-docs-inspection.txt",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-03/review-diff-check-result.txt",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-build-backend.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-build-web.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-03/review-public-docs.log": "ad94bca633a67dfb0523c9f471165c53bf87867a1f927a2e2047381a6341c8e4",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-03/review-public-docs-tests.log": "f9c1427c87d87e3ed644362d08823bb55f9f5ec7f44c0508da74cc9e6b09c56b",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-03/review-list-docs.log": "7bf127a1dc9e28e7f43cec7784a2fae44b4d62b655be4eac2189bb73d06d693c",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-03/review-spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-03/review-i18n.log": "6c98611b86565186dc018f879e576c692d1429eab51775724c5dd7f977c8634a",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-03/review-unit.log": "18d5d928fb53074078a676ce870002417d068da811e3efd859251391cd3f3827",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-03/review-typecheck-result.txt": "3e26cd5ec69b28af6e09bbabed9bf2aeac1337614621c5c6e699915c18e70b2f",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-03/review-public-docs-inspection.txt": "432b3695da1922d774ba895c3e3607435865c2f3db58a1369704186516335e16",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-03/review-diff-check-result.txt": "44e41e7a09cf7d0940d42d32846460e5b2c7af0b0a354cf3b210a8cf7e25aff7",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-build-backend.log": "ecba537c66d8e1839c8913fe9cd543f5c05df34590a9f11ddd4c4553837392dd",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-02/task-02-build-web.log": "878241c2172e3fecb02fefaf5cd5f34e8487b41ce4b7e0986bbd4c5b9146b1f4"
    },
    "verdict": "pass",
    "resolution": "Corrected stale public alt text and list numbering, promoted the paired specs and plan per spec-driven-development Phase 5 step 6, and reran the requested validators plus i18n, typecheck, and unit tests; all passed."
  },
  {
    "id": "installed-plugins-no-unsigned-badge-desktop",
    "attempt": 3,
    "revision": "3a028426bb6e814d8c804e86ca4b1e52062b3153 (formatted fixture committed; validation evidence refreshed)",
    "digest": "b29c526628dc6eefda4c033b0f01f315855e7d3d407f3691bd4ff0ed906bb16c",
    "command": "(cd apps/web && E2E_PORT_OFFSET=27 KANDEV_E2E_DOCKER_PROBE_TIMEOUT=0 pnpm e2e:run --host --no-build --project chromium -- e2e/tests/plugins/plugins.spec.ts)",
    "observed": "The managed Chromium plugin suite passed all 17 tests on the formatted task input. It verified the installed row and detail surfaces have no unsigned badge, the Manifest card has no Signed row and retains Declared author, and package recovery, enable/disable, and uninstall flows still work. Fresh row and Manifest captures were reviewed.",
    "evidence": [
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-e2e-desktop.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/plugins-pr-capture--plugin-row-desktop.png",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/plugins-pr-capture--plugin-manifest-desktop.png",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-pr-capture-manifest.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-e2e-desktop.log": "20c3a4b54da96af660ba245ec1c65c6ff1da40c2f0d5a6c10103fee780bd44e0",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/plugins-pr-capture--plugin-row-desktop.png": "9297cd0559fe203edc0f4688cd5490dd592d818ccd668c2011255bc4a13ae241",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/plugins-pr-capture--plugin-manifest-desktop.png": "8ea622aec2e3bd65c1f0420a6bdb2e58a92f1240acdb70ebd34a4c98fc113807",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-pr-capture-manifest.json": "5cf26353f9f07b7877ba09af4a15549fccec593f69a3b5cde2d26ad6d5df9076"
    },
    "review": {
      "desktop": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/plugins-pr-capture--plugin-manifest-desktop.png",
        "simplicity": "The row retains plugin identity, Active and Setup required status, repository information, and usable actions. The Manifest card retains declared author and other metadata.",
        "visual": "The current desktop captures are clear and free of transient overlays; the obsolete badge and Signed row are absent."
      }
    },
    "verdict": "pass",
    "resolution": "Reran the full managed Chromium plugin suite after the pre-commit formatter changed only line wrapping in theme-package-fixture.ts; all 17 tests passed."
  },
  {
    "id": "installed-plugins-no-unsigned-badge-phone",
    "attempt": 3,
    "revision": "3a028426bb6e814d8c804e86ca4b1e52062b3153 (formatted fixture committed; validation evidence refreshed)",
    "digest": "b29c526628dc6eefda4c033b0f01f315855e7d3d407f3691bd4ff0ed906bb16c",
    "command": "(cd apps/web && E2E_PORT_OFFSET=26 KANDEV_E2E_DOCKER_PROBE_TIMEOUT=0 pnpm e2e:run --host --no-build --project mobile-chrome -- e2e/tests/plugins/mobile-plugin-settings-row.spec.ts)",
    "observed": "The managed Pixel 5 mobile-chrome flow passed. It verified the installed row, detail header, and Manifest card have no signing indicators, Declared author remains visible, touch controls remain usable, and the page has zero horizontal overflow. Fresh row and Manifest captures were reviewed.",
    "evidence": [
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-e2e-phone.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/mobile-plugins-pr-capture--plugin-row-phone.png",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/mobile-plugins-pr-capture--plugin-manifest-phone.png",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-pr-capture-manifest.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-e2e-phone.log": "321696db7273f6e468f55ad870bd84bc391b74aba8576c26edc8592ed5872520",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/mobile-plugins-pr-capture--plugin-row-phone.png": "1081b03c03bdcfa373fcf98bd5a2aae0a66c5dabe0f334e2049c4203a8462976",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/mobile-plugins-pr-capture--plugin-manifest-phone.png": "04bba75a26a33de27706a37b31750f0e9fe8e4087eae876073f803b2791f515f",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-pr-capture-manifest.json": "5cf26353f9f07b7877ba09af4a15549fccec593f69a3b5cde2d26ad6d5df9076"
    },
    "review": {
      "phone": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/mobile-plugins-pr-capture--plugin-manifest-phone.png",
        "simplicity": "The plugin row remains readable with status and all touch actions, and the detail Manifest keeps the declared author.",
        "visual": "The current Pixel 5 captures fit the phone viewport without horizontal overflow and show no unsigned badge or Signed row."
      }
    },
    "verdict": "pass",
    "resolution": "Reran the managed Pixel 5 plugin flow after the formatter change; it passed and retained the same responsive behavior."
  },
  {
    "id": "locales-and-public-docs-clean",
    "attempt": 3,
    "revision": "3a028426bb6e814d8c804e86ca4b1e52062b3153 (formatted fixture committed; validation evidence refreshed)",
    "digest": "b29c526628dc6eefda4c033b0f01f315855e7d3d407f3691bd4ff0ed906bb16c",
    "command": "pnpm --filter @kandev/web run i18n:check; NODE_OPTIONS=--max-old-space-size=8192 pnpm --filter @kandev/web exec tsc --noEmit; targeted Vitest plugin suites (17 files); node scripts/validate-public-docs.mjs; node --test scripts/validate-public-docs.test.mjs; python3 scripts/list-docs.py validate; python3 scripts/lint-spec-files.py --all; git diff --check HEAD^ HEAD; public-doc stale-signing-claim search",
    "observed": "i18n passed with all supported locales complete and zero missing keys; the checker continues to report 824 existing workspace-wide orphan entries. Typecheck passed, 208 tests passed in 17 files, public docs validated 61 pages, all 63 public-doc tests passed, list-docs validated 502 decisions and 2325 specifications, spec lint passed, the committed diff passed whitespace checks, and the public-doc search found no stale signing-status, signed-or-unsigned, or checksums.txt.sig claims. Backend and web builds remain applicable from the prior passing attempt because the only new code change was formatting in an E2E fixture.",
    "evidence": [
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-i18n.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-typecheck-result.txt",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-unit.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-public-docs-validator.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-public-docs-tests.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-list-docs.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-spec-lint.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-diff-check-result.txt",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-public-docs-inspection.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-i18n.log": "6c98611b86565186dc018f879e576c692d1429eab51775724c5dd7f977c8634a",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-typecheck-result.txt": "5882143abb580b68dd6bc349887e18fa7d42f134d058756ee93a4713ff34e70b",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-unit.log": "903ac084ef0e9659b03022401a323a5ced81fbffa84fd85f1027a51916200f12",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-public-docs-validator.log": "ad94bca633a67dfb0523c9f471165c53bf87867a1f927a2e2047381a6341c8e4",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-public-docs-tests.log": "3bc02a118cdc49ddeabc30f0b70309fc5d03f9c8750c82fd1b789ccef4f3384d",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-list-docs.log": "7bf127a1dc9e28e7f43cec7784a2fae44b4d62b655be4eac2189bb73d06d693c",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-diff-check-result.txt": "9c04947160e031280df14fd10f1ee845598f0eedeaf299d651e4ea3d2e91324f",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-public-docs-inspection.txt": "19c709755cfa57bc2a330cb13947113fae611cab9fcd43379e54479deb5eda05"
    },
    "verdict": "pass",
    "resolution": "Reran the docs, locale, type, unit, list, and spec checks after the formatter changed an input file; all passed with the existing orphan-catalog limitation unchanged."
  },
  {
    "id": "installed-plugins-no-unsigned-badge-desktop",
    "attempt": 4,
    "revision": "d2c0c2de3ac2b6c598df32f2eaeb5f3035690152",
    "digest": "7913969f8fb9cc8ea9a45566ba84230650983e198d6fd6ff9723b82e4939028e",
    "command": "scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run tests/plugins/plugins.spec.ts -- --retries=0",
    "observed": "The managed Chromium plugin suite passed all 17 tests. The detail-header assertion now checks the exact visible “unsigned” text inside the header; the previous UI implementation rendered that text without the removed test ID. Existing desktop captures remain representative because this correction changed assertions only.",
    "evidence": [
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-e2e-desktop.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/plugins-pr-capture--plugin-row-desktop.png",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/plugins-pr-capture--plugin-manifest-desktop.png",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-pr-capture-manifest.json",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-05/task-02-e2e-desktop-pr-fixup.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-e2e-desktop.log": "20c3a4b54da96af660ba245ec1c65c6ff1da40c2f0d5a6c10103fee780bd44e0",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/plugins-pr-capture--plugin-row-desktop.png": "9297cd0559fe203edc0f4688cd5490dd592d818ccd668c2011255bc4a13ae241",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/plugins-pr-capture--plugin-manifest-desktop.png": "8ea622aec2e3bd65c1f0420a6bdb2e58a92f1240acdb70ebd34a4c98fc113807",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-pr-capture-manifest.json": "5cf26353f9f07b7877ba09af4a15549fccec593f69a3b5cde2d26ad6d5df9076",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-05/task-02-e2e-desktop-pr-fixup.log": "d075a5d2a4fe10d7a5f7a98348f8819c12d3e5f4910fc6962ee3ef3c9a870939"
    },
    "review": {
      "desktop": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/plugins-pr-capture--plugin-manifest-desktop.png",
        "simplicity": "The row retains plugin identity, Active and Setup required status, repository information, and usable actions. The Manifest card retains declared author and other metadata.",
        "visual": "The current desktop captures are clear and free of transient overlays; the obsolete badge and Signed row are absent."
      }
    },
    "verdict": "pass",
    "resolution": "Addressed the Greptile finding by locating visible “unsigned” text in the actual detail header; the desktop suite passed with retries disabled."
  },
  {
    "id": "installed-plugins-no-unsigned-badge-phone",
    "attempt": 4,
    "revision": "d2c0c2de3ac2b6c598df32f2eaeb5f3035690152",
    "digest": "7913969f8fb9cc8ea9a45566ba84230650983e198d6fd6ff9723b82e4939028e",
    "command": "scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --project mobile-chrome e2e/tests/plugins/mobile-plugin-settings-row.spec.ts -- --retries=0",
    "observed": "The Pixel 5 mobile-chrome plugin flow passed with retries disabled. The detail-header assertion now checks the exact visible “unsigned” text inside the header; the previous UI implementation rendered that text without the removed test ID. Existing phone captures remain representative because this correction changed assertions only.",
    "evidence": [
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-e2e-phone.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/mobile-plugins-pr-capture--plugin-row-phone.png",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/mobile-plugins-pr-capture--plugin-manifest-phone.png",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-pr-capture-manifest.json",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-05/task-02-e2e-phone-pr-fixup.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-e2e-phone.log": "321696db7273f6e468f55ad870bd84bc391b74aba8576c26edc8592ed5872520",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/mobile-plugins-pr-capture--plugin-row-phone.png": "1081b03c03bdcfa373fcf98bd5a2aae0a66c5dabe0f334e2049c4203a8462976",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/mobile-plugins-pr-capture--plugin-manifest-phone.png": "04bba75a26a33de27706a37b31750f0e9fe8e4087eae876073f803b2791f515f",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-pr-capture-manifest.json": "5cf26353f9f07b7877ba09af4a15549fccec593f69a3b5cde2d26ad6d5df9076",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-05/task-02-e2e-phone-pr-fixup.log": "63f6efb51f759cb56f79cb600ffe548aaf5a40fe0b0ba2f0178df3e0daa1638e"
    },
    "review": {
      "phone": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/mobile-plugins-pr-capture--plugin-manifest-phone.png",
        "simplicity": "The plugin row remains readable with status and all touch actions, and the detail Manifest keeps the declared author.",
        "visual": "The current Pixel 5 captures fit the phone viewport without horizontal overflow and show no unsigned badge or Signed row."
      }
    },
    "verdict": "pass",
    "resolution": "Addressed the Greptile finding in the mobile flow; the phone test passed with retries disabled and preserved the existing responsive checks."
  },
  {
    "id": "locales-and-public-docs-clean",
    "attempt": 4,
    "revision": "d2c0c2de3ac2b6c598df32f2eaeb5f3035690152",
    "digest": "7913969f8fb9cc8ea9a45566ba84230650983e198d6fd6ff9723b82e4939028e",
    "command": "scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run tests/plugins/plugins.spec.ts -- --retries=0; scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --project mobile-chrome e2e/tests/plugins/mobile-plugin-settings-row.spec.ts -- --retries=0; retained attempt-3 locale, typecheck, unit, docs, and spec validation evidence because those inputs did not change",
    "observed": "The supported-locale, typecheck, unit, public-docs, list-docs, and spec-lint evidence from attempt 3 remains applicable; this review correction changed only E2E assertions. The full desktop plugin suite passed 17 tests and the mobile plugin flow passed 1 test with retries disabled.",
    "evidence": [
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-i18n.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-typecheck-result.txt",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-unit.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-public-docs-validator.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-public-docs-tests.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-list-docs.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-spec-lint.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-diff-check-result.txt",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-public-docs-inspection.txt",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-05/task-02-e2e-desktop-pr-fixup.log",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-05/task-02-e2e-phone-pr-fixup.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-i18n.log": "6c98611b86565186dc018f879e576c692d1429eab51775724c5dd7f977c8634a",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-typecheck-result.txt": "5882143abb580b68dd6bc349887e18fa7d42f134d058756ee93a4713ff34e70b",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-unit.log": "903ac084ef0e9659b03022401a323a5ced81fbffa84fd85f1027a51916200f12",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-public-docs-validator.log": "ad94bca633a67dfb0523c9f471165c53bf87867a1f927a2e2047381a6341c8e4",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-public-docs-tests.log": "3bc02a118cdc49ddeabc30f0b70309fc5d03f9c8750c82fd1b789ccef4f3384d",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-list-docs.log": "7bf127a1dc9e28e7f43cec7784a2fae44b4d62b655be4eac2189bb73d06d693c",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-diff-check-result.txt": "9c04947160e031280df14fd10f1ee845598f0eedeaf299d651e4ea3d2e91324f",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-04/task-02-public-docs-inspection.txt": "19c709755cfa57bc2a330cb13947113fae611cab9fcd43379e54479deb5eda05",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-05/task-02-e2e-desktop-pr-fixup.log": "d075a5d2a4fe10d7a5f7a98348f8819c12d3e5f4910fc6962ee3ef3c9a870939",
      "~/.cache/kdev-control/runs/remove-plugin-signing/attempt-05/task-02-e2e-phone-pr-fixup.log": "63f6efb51f759cb56f79cb600ffe548aaf5a40fe0b0ba2f0178df3e0daa1638e"
    },
    "verdict": "pass",
    "resolution": "Refreshed the Task 02 digest after changing only desktop and mobile E2E assertions; reran both affected flows, while retaining the unchanged locale, unit, and docs evidence from attempt 3."
  }
]
```
