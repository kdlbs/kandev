---
id: "01-register-french-locale"
title: "Register French locale in backend, web runtime, and date formatting"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-I18N-001
acceptance_criteria:
  - AC-PLATFORM-I18N-001.4
  - AC-PLATFORM-I18N-001.6
  - AC-PLATFORM-I18N-001.7
system_design:
  - ../../specs/platform/system-design/i18n.md
---

# Task 01: Register French locale in backend, web runtime, and date formatting

## Summary

Register canonical locale `fr` (endonym `Français`) across the Go backend and web i18n runtime, ship the 83-key backend French catalog and system runtime-update notification strings, allow `fr` in sidebar task view query validation, and lazily wire `date-fns/locale/fr`. Update all existing unit tests, replacing the four tests that previously used `fr` / `fr_FR.UTF-8` as an unsupported-locale sentinel with `de` / `de_DE.UTF-8`.

## In scope

- Add `"fr": true` to `supportedLocales` in `apps/backend/internal/i18n/i18n.go`.
- Add `apps/backend/internal/i18n/locales/fr.json` with all 83 keys matching `en.json` (`share.*`, `startup.*`, `webapp.*`), preserving every `{{placeholder}}` and `_one`/`_other` suffix and using no U+2014 em dashes.
- Add `"fr"` to the `oneOf(q.Locale, ...)` check in `apps/backend/internal/task/models/sidebar_task_view.go`.
- Add French runtime-update notification formatting and `fr` prefix matching in `apps/backend/internal/notifications/providers/system_provider.go`.
- Add `"fr"` to `SUPPORTED_LOCALES` (before `"pseudo"`) and `fr: "Français"` to `LOCALE_LABELS` in `apps/web/lib/i18n/index.ts`.
- Add `fr: () => import("date-fns/locale/fr").then((m) => m.fr)` to `LAZY_LOCALES` in `apps/web/lib/i18n/date-locale.ts`.
- Update backend unit tests (`i18n_test.go`, `shell_test.go`, `sidebar_task_view_test.go`, `system_provider_test.go`) and frontend unit tests (`index.test.ts`, `boot.test.ts`, `date-locale.test.ts`, `formats.test.ts` Intl wrapper case, `lazy-catalogs.test.ts`), replacing old `fr` unsupported-locale assertions with `de` / `de_DE.UTF-8`.

## Out of scope

- Creating the 37-namespace frontend catalog under `apps/web/src/locales/fr/` (owned by Task 02). Until Task 02 lands, frontend UI strings resolve via English fallback while `<html lang="fr">`, cookie persistence, `Intl`, `date-fns/locale/fr`, and backend browser-rendered copy operate in French.
- Updating `docs/i18n.md` and `docs/public/*` shipped-locale lists (owned by Task 02 once the full catalog ships).
- Desktop and mobile Playwright E2E specs (owned by Task 03).

## Acceptance

- Backend `Normalize`, `Supported`, `FromRequest` (cookie and `Accept-Language` for `fr`, `fr-FR`, `fr-CA`), `RenderShell`, `SidebarTaskViewQuery.Validate()`, and `localizedSystemMessage` accept `fr` / `fr-FR` and emit `<html lang="fr">` and French backend copy, while unknown locales (`de`, `klingon`) still fall back to `en`.
- Frontend `SUPPORTED_LOCALES`, `LOCALE_LABELS`, `isSupportedLocale`, `normalizeLocale`, `selectableLocales`, `resolveInitialLocale`, and `activateLocale` accept `fr` and `fr-FR`, expose `Français` in both production and non-production builds, persist `kandev_locale=fr`, and set `<html lang="fr">`.
- `resolveDateLocale("fr")` resolves `date-fns/locale/fr` (`code === "fr"`), `formatTimeDistance` renders French distance phrasing (for example `il y a environ 1 heure`, `il y a 3 jours`), and `formatNumber` / `formatDate` forward `"fr"` to `Intl`.

## ASCII UI preview

See `UI-01: Settings > General > Appearance, Display language selector` in [plan.md](plan.md#ascii-ui-preview) (`AC-PLATFORM-I18N-001.4`, `AC-PLATFORM-I18N-001.7`).

```text
| Display language                                              |
| [ Français                                               v ]  |
```

In Task 01, `Français` appears at the bottom of the human locales in `#language-select` on desktop and phone with no layout change; selecting it sets `<html lang="fr">` and `kandev_locale=fr`, while UI copy uses the English fallback until Task 02 ships `apps/web/src/locales/fr/*.json`.

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath -p 2 ./internal/i18n/... ./internal/webapp/... ./internal/task/models/... ./internal/notifications/providers/... ./internal/startup/...)
(cd apps/web && pnpm exec vitest run lib/i18n)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm run lint)
(cd apps/web && pnpm run i18n:check)
```

## Files likely touched

- `apps/backend/internal/i18n/i18n.go`
- `apps/backend/internal/i18n/i18n_test.go`
- `apps/backend/internal/i18n/locales/fr.json`
- `apps/backend/internal/webapp/shell_test.go`
- `apps/backend/internal/task/models/sidebar_task_view.go`
- `apps/backend/internal/task/models/sidebar_task_view_test.go`
- `apps/backend/internal/notifications/providers/system_provider.go`
- `apps/backend/internal/notifications/providers/system_provider_test.go`
- `apps/web/lib/i18n/index.ts`
- `apps/web/lib/i18n/index.test.ts`
- `apps/web/lib/i18n/boot.test.ts`
- `apps/web/lib/i18n/date-locale.ts`
- `apps/web/lib/i18n/date-locale.test.ts`
- `apps/web/lib/i18n/formats.test.ts`
- `apps/web/lib/i18n/lazy-catalogs.test.ts`

## Dependencies

None.

## Risks

- Four existing tests (`i18n_test.go`, `shell_test.go`, `system_provider_test.go`, `index.test.ts`) currently assert that `fr` / `fr_FR.UTF-8` is unsupported; failing to replace those sentinel cases with `de` / `de_DE.UTF-8` will fail tests or silently drop unsupported-locale fallback coverage.
- Do not call `loadLocale("fr")` in tests expecting a `settings` bundle to exist yet in Task 01; `src/locales/fr/` is introduced in Task 02.

## Parallelism

`sequential`

## Inputs

- `docs/specs/platform/requirements/i18n.md` (`REQ-PLATFORM-I18N-001`, `AC-PLATFORM-I18N-001.4`, `.6`, `.7`)
- `docs/specs/platform/system-design/i18n.md`
- `apps/backend/internal/i18n/locales/en.json` and `apps/backend/internal/i18n/locales/pt-pt.json`
- Precedent commit `d168f7a8e800` (`feat(i18n): register Korean locale negotiation (#4077)`)

## Results

Implemented on 2026-12-11.

- Backend: added `fr` to `supportedLocales`, the sidebar view locale allowlist, and runtime-update notification formatting; added `locales/fr.json` with all 83 keys. `Normalize` collapses `fr-FR`, `fr-CA`, and `fr-CH` onto `fr`, while `de` still falls back to `en`.
- Web: added `fr` to `SUPPORTED_LOCALES` / `LOCALE_LABELS` and wired `date-fns/locale/fr` through `LAZY_LOCALES`; `activateLocale` persists `kandev_locale=fr` and sets `<html lang="fr">`.
- Tests updated: backend normalization, shell, sidebar, and notification suites; frontend locale predicates, boot restore, date-locale mapping and distances, `Intl` forwarding, and lazy catalog loading.
- Verified with `go test` for the four affected backend packages and `pnpm exec vitest run lib/i18n` plus `pnpm run typecheck`, `pnpm run lint`, and `pnpm run i18n:check`.
