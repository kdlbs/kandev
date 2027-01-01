---
id: "03-french-locale-e2e"
title: "Add desktop and mobile Playwright E2E coverage for French"
status: done
wave: 3
depends_on:
  - "01-register-french-locale"
  - "02-french-ui-catalogs-and-docs"
plan: "plan.md"
requirements:
  - REQ-PLATFORM-I18N-001
acceptance_criteria:
  - AC-PLATFORM-I18N-001.3
  - AC-PLATFORM-I18N-001.4
  - AC-PLATFORM-I18N-001.7
system_design:
  - ../../specs/platform/system-design/i18n.md
---

# Task 03: Add desktop and mobile Playwright E2E coverage for French

## Summary

Prove end-to-end French locale selection, immediate UI re-render, `kandev_locale=fr` cookie persistence, `<html lang="fr">` reload restoration, English restoration, and lazy `i18n-fr` chunk isolation against the built production E2E bundle on both desktop (`chromium`) and phone (`mobile-chrome`).

## In scope

- Add the French entry (`id: "fr"`, `option: "Français"`, `displayLanguage: "Langue d'affichage"`, `screenshot: "french-locale-desktop"`) to the parameterized loop in `apps/web/e2e/tests/i18n/language-switch.spec.ts`.
- Add a mobile tap test in `apps/web/e2e/tests/i18n/mobile-language-switch.spec.ts` selecting `Français`, verifying `<html lang="fr">`, `Langue d'affichage`, `kandev_locale=fr` cookie persistence, reload restoration, and English restoration.
- Rebuild the E2E web and backend artifacts (`make build-web-e2e` and `make build-backend`) and run `language-switch.spec.ts`, `lazy-catalogs.spec.ts` (`chromium`), and `mobile-language-switch.spec.ts` (`mobile-chrome`).
- Run `python3 scripts/list-docs.py validate` and `python3 scripts/lint-spec-files.py --all` to verify the complete specification and plan package.

## Out of scope

- Changing `apps/web/e2e/tests/i18n/lazy-catalogs.spec.ts` (it already discovers `fr` dynamically from `apps/web/src/locales/`).
- Changing `apps/web/e2e/tests/i18n/pseudo-coverage.spec.ts` (no new route or screen was added).
- Adding new E2E fixtures or device overrides (`mobile-language-switch.spec.ts` already runs under the `mobile-chrome` Pixel 5 project).

## Acceptance

- Desktop `language-switch.spec.ts` passes for `Français`, verifying `lang="fr"`, `Langue d'affichage`, `kandev_locale=fr`, reload persistence, English restoration, and capturing `french-locale-desktop`.
- Mobile `mobile-language-switch.spec.ts` passes on `mobile-chrome` for `Français`, verifying tap interaction, `lang="fr"`, `Langue d'affichage`, cookie persistence, reload restoration, and English restoration without layout or touch regressions.
- `lazy-catalogs.spec.ts` passes against the rebuilt E2E production bundle, proving `i18n-fr-*` is not eagerly downloaded on an English boot.

## ASCII UI preview

See `UI-01: Settings > General > Appearance, Display language selector` in [plan.md](plan.md#ascii-ui-preview) (`AC-PLATFORM-I18N-001.4`, `AC-PLATFORM-I18N-001.7`).

```text
Desktop & Phone (Settings > General > Appearance):
  Langue d'affichage
  [ Français                  v ]   -> <html lang="fr">, cookie kandev_locale=fr
```

Compare the rendered desktop screenshot (`french-locale-desktop`) and mobile viewport interaction against `UI-01` to confirm clean label fit without truncation or horizontal overflow.

## Verification

```bash
(cd . && make build-web-e2e && make build-backend)
(cd apps/web && pnpm e2e:run --host --project chromium -- tests/i18n/language-switch.spec.ts tests/i18n/lazy-catalogs.spec.ts)
(cd apps/web && pnpm e2e:run --host --project mobile-chrome -- tests/i18n/mobile-language-switch.spec.ts)
(cd . && python3 scripts/list-docs.py validate && python3 scripts/lint-spec-files.py --all)
```

## Files likely touched

- `apps/web/e2e/tests/i18n/language-switch.spec.ts`
- `apps/web/e2e/tests/i18n/mobile-language-switch.spec.ts`

## Dependencies

- `01-register-french-locale`
- `02-french-ui-catalogs-and-docs`

## Risks

- Running Playwright without rebuilding `make build-web-e2e` and `make build-backend` tests stale Go/SPA artifacts and will fail to see `fr` in `#language-select` or the `i18n-fr-*` chunk; always rebuild before running E2E.

## Parallelism

`sequential`

## Inputs

- `docs/specs/platform/requirements/i18n.md` (`REQ-PLATFORM-I18N-001`, `AC-PLATFORM-I18N-001.3`, `.4`, `.7`)
- `docs/specs/platform/system-design/i18n.md`
- `apps/web/e2e/tests/i18n/language-switch.spec.ts`
- `apps/web/e2e/tests/i18n/mobile-language-switch.spec.ts`
- `apps/web/e2e/tests/i18n/lazy-catalogs.spec.ts`

## Results

Implemented and verified on 2026-12-11.

- Added the `fr` case (`Français`, `Langue d'affichage`, `french-locale-desktop`) to the parameterized desktop loop in `language-switch.spec.ts`.
- Added the mobile tap flow in `mobile-language-switch.spec.ts`, covering selection, immediate re-render, `lang="fr"`, `kandev_locale=fr`, reload restoration, and restoration to English.
- Rebuilt the E2E web and backend artifacts and ran the specs on the host runner against the production bundle:
  - `chromium`: `language-switch.spec.ts` plus `lazy-catalogs.spec.ts`, 10 passed. The lazy-catalog spec discovers `fr` from `src/locales/` and confirms `i18n-fr-*` is not downloaded on an English boot.
  - `mobile-chrome`: `mobile-language-switch.spec.ts`, 3 passed, including the new French case.
- `python3 scripts/list-docs.py validate` and `python3 scripts/lint-spec-files.py --all` pass.
