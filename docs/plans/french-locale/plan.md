---
created: 2026-12-11
status: implemented
requirements:
  - REQ-PLATFORM-I18N-001
system_design:
  - ../../specs/platform/system-design/i18n.md
legacy_specs: []
---

# Implementation Plan: French Locale (`fr`)

## Overview

Addresses [GitHub issue #5826](https://github.com/kdlbs/kandev/issues/5826) ("Add multilanguage support with French (fr) locale").

Kandev already ships a complete `i18next` + `react-i18next` localization foundation across every routed web UI surface, including lazy per-locale catalog chunks, the Settings language switcher, `kandev_locale` cookie persistence, Go shell `<html lang>` + `Accept-Language` negotiation, locale-aware `Intl` / `date-fns` formatting, English fallback for missing keys, and CI parity/lint gates for six non-English locales (`pt-pt`, `zh-cn`, `zh-tw`, `zh-hk`, `ja`, `ko`). What is missing is French (`fr`, endonym `Français`) itself: both frontend and backend currently reject `fr` as unsupported and fall back to English.

Delivery follows three sequential stages so each step is independently verifiable and CI-green:

1. **Task 01 (Locale registration, backend catalog, and date formatting):** Register `fr` in backend negotiation, the 83-key backend catalog, sidebar query validation, native system runtime-update notifications, frontend locale registry, and `date-fns/locale/fr` lazy loading, updating all existing unit tests (including four existing tests that use `fr` / `fr_FR.UTF-8` as an unsupported-locale sentinel). Because `apps/web/src/locales/fr/` does not exist yet at this stage, `i18n:check` stays green while runtime copy falls back to `en`.
2. **Task 02 (Complete 37-namespace French UI catalog and docs):** Author all 37 `apps/web/src/locales/fr/*.json` catalogs (15,044 keys mirroring `en` key-for-key) plus `apps/web/src/locales/fr/_verbatim.json` for genuine French-English cognates, tighten frontend catalog and formatting tests to assert real French strings, and update contributor and public docs. Once `src/locales/fr/` exists, `pnpm --dir apps/web run i18n:check` and Vite's `i18n-fr` lazy chunk discovery activate automatically.
3. **Task 03 (Desktop and mobile E2E verification):** Extend the existing desktop and mobile Playwright language-switcher specs for `Français`, verify lazy chunk isolation with `lazy-catalogs.spec.ts`, and run final documentation validation.

## Scope

### In scope

- Register canonical lowercase locale `fr` with fixed endonym `Français` across backend and web runtimes (`AC-PLATFORM-I18N-001.3`, `AC-PLATFORM-I18N-001.4`, `AC-PLATFORM-I18N-001.7`).
- Collapse unambiguous French regional subtags (`fr-FR`, `fr-CA`, `fr-CH`) onto `fr` in both backend and frontend normalization, matching `ja` and `ko`.
- Ship the 83-key backend catalog `apps/backend/internal/i18n/locales/fr.json` (`share.*`, `startup.*`, `webapp.*`) and French runtime-update system notification copy in `apps/backend/internal/notifications/providers/system_provider.go`.
- Allow `"fr"` in `SidebarTaskViewQuery.Validate()` (`apps/backend/internal/task/models/sidebar_task_view.go`).
- Wire `date-fns/locale/fr` lazy loading in `apps/web/lib/i18n/date-locale.ts` and French relative/compact time catalog entries (`AC-PLATFORM-I18N-001.6`).
- Ship complete 37-namespace French web catalogs (`apps/web/src/locales/fr/*.json`) and a self-cleaning `apps/web/src/locales/fr/_verbatim.json` passing `pnpm --dir apps/web run i18n:check` with zero missing/extra keys, dropped placeholders/tags, em dashes (U+2014), or undeclared identical-to-English values (`AC-PLATFORM-I18N-001.3`).
- Update contributor and public documentation (`docs/i18n.md`, `docs/public/feature-status.md`, `docs/public/web-development.md`, `apps/web/scripts/check-i18n-keys.mjs` header comment) to list French among the seven shipped real locales (`AC-PLATFORM-I18N-001.9`).
- Cover French selection, cookie persistence, `<html lang="fr">`, reload restoration, English restoration, and lazy chunk isolation in desktop and mobile Playwright E2E specs.

### Out of scope

- Re-extracting or re-architecting Kandev's existing i18n framework (all routed web UI surfaces are already externalized and guarded by repo-wide lint, `check-nonjsx-copy.mjs`, and `pseudo-coverage.spec.ts`).
- Separate regional French variants (`fr-ca`, `fr-ch`, `fr-be`); all French variants collapse to canonical `fr`.
- `@kandev/ui` primitive default accessibility strings (`AC-PLATFORM-I18N-001.8`, tracked independently).
- Translating backend diagnostic API errors, CLI output, logs, ACP/agent output, or user-authored domain data (task titles, chat, diffs, file paths).
- RTL layout support (`<html dir>` stays `ltr`).

## Technical approach

This is the simplest sufficient solution because Kandev's i18n runtime, Vite lazy-chunk builder (`localeChunkGroups()` in `apps/web/vite.config.ts`), `LanguageSettings` component (`apps/web/components/settings/language-settings.tsx`), `i18n:check` locale discovery (`discoverRealLocales()` in `apps/web/scripts/lib/i18n-catalogs.mjs`), and `lazy-catalogs.spec.ts` chunk regex already discover new locales automatically from `src/locales/<locale>/`. No new abstraction, API endpoint, store field, or UI layout is required.

### Backend boundary

- `apps/backend/internal/i18n/i18n.go`: add `"fr": true` to `supportedLocales`. Existing `normalizeRegion` automatically collapses `fr-FR`, `fr-CA`, and `fr-CH` to `fr` because `base != "zh" && base != "pt"`.
- `apps/backend/internal/i18n/locales/fr.json`: add all 83 keys matching `en.json` verbatim in key structure and placeholders (`share.*`, `startup.*`, `webapp.*`), with no U+2014 em dashes.
- `apps/backend/internal/task/models/sidebar_task_view.go`: add `"fr"` to the `oneOf(q.Locale, ...)` allowlist in `SidebarTaskViewQuery.Validate()`.
- `apps/backend/internal/notifications/providers/system_provider.go`: add `case "fr":` to `localizedSystemMessage` and `case strings.HasPrefix(value, "fr"): return "fr"` to `systemMessageLanguage`.
- Existing test fixtures that currently use `"fr"` / `fr_FR.UTF-8` as an unsupported-locale sentinel must be updated to expect `"fr"` and add an actually unsupported locale (such as `"de"` / `de_DE.UTF-8`) so fallback coverage is preserved:
  - `apps/backend/internal/i18n/i18n_test.go` (`TestNormalize` line 32)
  - `apps/backend/internal/webapp/shell_test.go` (`TestNormalizeLocale` line 253)
  - `apps/backend/internal/notifications/providers/system_provider_test.go` (`TestLocalizedSystemRuntimeSummaryUsesSystemLocale` line 321)

### Frontend runtime and formatting boundary

- `apps/web/lib/i18n/index.ts`: add `"fr"` to `SUPPORTED_LOCALES` (before `"pseudo"`) and `fr: "Français"` to `LOCALE_LABELS`. Existing `collapseRegion` automatically collapses `fr-FR`, `fr-CA`, and `fr-CH` to `fr`.
- `apps/web/lib/i18n/date-locale.ts`: add `fr: () => import("date-fns/locale/fr").then((m) => m.fr)` to `LAZY_LOCALES` (`date-fns/locale/fr` is already installed in `apps/web/node_modules/date-fns/locale/`).
- `apps/web/lib/i18n/formats.ts`: no code change required; `intlLocale()` already forwards `"fr"` to `Intl.NumberFormat`, `Intl.DateTimeFormat`, and `Intl.RelativeTimeFormat`, and `formatRelative` / `formatSidebarElapsedTime` / `formatCompactDuration` read `common:*` catalog keys.
- `apps/web/lib/i18n/index.test.ts`: replace the unsupported-locale assertion `expect(isSupportedLocale("fr")).toBe(false)` (line 64) with `"de"`, and add `fr` / `fr-FR` coverage.

### Frontend catalogs and French localization invariants

- `apps/web/src/locales/fr/*.json`: 37 namespace files matching `apps/web/src/locales/en/*.json` (15,044 keys) in key names, plural suffixes (`_one` / `_other`, plus French `_many`), `{{placeholders}}`, and `<Trans>` numeric tag nesting.
- French CLDR plural rule invariant: `Intl.PluralRules("fr")` maps both `0` and `1` to `"one"`. Every `_one` value in `fr` that corresponds to an English count key must preserve the displayed quantity placeholder (`{{count}}` or the English key's placeholder such as `{{value}}`) so `0` renders grammatically (for example, `0 message` and `1 message`). Add `_many` forms (equivalent to `_other`) because i18next falls back to English when a count selects a category the catalog omits; the parity check permits the CLDR categories each locale actually uses.
- No U+2014 em dashes in any catalog value or public docs edit (`docs/decisions/2026-08-10-no-em-dash-public-copy.md`).
- `apps/web/src/locales/fr/_verbatim.json`: declare only genuine French-English prose cognates flagged by `looksLikeCopy` (such as `Menu`, `Total`, `Terminal`, `Local`) with concise English reasons; verify zero stale entries via `pnpm --dir apps/web run i18n:check`.

## ASCII UI preview

No new page, dialog, control, or responsive layout is introduced. `LanguageSettings` (`apps/web/components/settings/language-settings.tsx`) renders `options = selectableLocales(...)` from `SUPPORTED_LOCALES` / `LOCALE_LABELS` using the shared `@kandev/ui` `Select` component on both desktop and phone.

### UI-01: Settings > General > Appearance, Display language selector

Entry point: `/settings/preferences/appearance` (Settings > General > Appearance > Language card).
Applies to: Desktop and phone (shared inline `SettingsSection` / `SettingsCard` composition; nearest mobile exemplar is the existing Appearance language switcher tested by `apps/web/e2e/tests/i18n/mobile-language-switch.spec.ts`).

Before (French absent from dropdown):

```text
+-------------------------------------------------------------------+
| [icon] Language                                                   |
| Choose the language used across the Kandev interface              |
| +---------------------------------------------------------------+ |
| | Display language                                              | |
| | [ English                                                v ]  | |
| |   +-------------------------------------------------------+   | |
| |   | English                                               |   | |
| |   | Português (Portugal)                                  |   | |
| |   | 简体中文                                              |   | |
| |   | 繁體中文（台灣）                                       |   | |
| |   | 繁體中文（香港）                                       |   | |
| |   | 日本語                                                |   | |
| |   | 한국어                                                |   | |
| |   +-------------------------------------------------------+   | |
| | Changes the language of the Kandev interface. Applies ...     | |
| +---------------------------------------------------------------+ |
+-------------------------------------------------------------------+
```

After (French selectable by fixed endonym and active):

```text
+-------------------------------------------------------------------+
| [icon] Langue                                                     |
| Choisissez la langue utilisée dans l'interface Kandev             |
| +---------------------------------------------------------------+ |
| | Langue d'affichage                                            | |
| | [ Français                                               v ]  | |
| |   +-------------------------------------------------------+   | |
| |   | English                                               |   | |
| |   | Português (Portugal)                                  |   | |
| |   | 简体中文                                              |   | |
| |   | 繁體中文（台灣）                                       |   | |
| |   | 繁體中文（香港）                                       |   | |
| |   | 日本語                                                |   | |
| |   | 한국어                                                |   | |
| |   | Français                                              |   | |
| |   +-------------------------------------------------------+   | |
| | Modifie la langue de l'interface Kandev. S'applique ...       | |
| +---------------------------------------------------------------+ |
+-------------------------------------------------------------------+
```

Notes:
- **Structural requirements:** `Français` appears as an option in `#language-select` by its fixed endonym in all locales (`AC-PLATFORM-I18N-001.4`), in both production and dev/e2e builds (`Pseudo (QA)` remains hidden in production). Selecting `Français` updates `<html lang="fr">` (`AC-PLATFORM-I18N-001.7`), writes `kandev_locale=fr`, and re-renders the UI immediately without a full page reload.
- **Desktop and phone composition:** The card and `Select` trigger keep their existing layout, single-scroll settings container, and tap interaction on phones (390px / Pixel 5 viewport). No new scroll owner or overlay is added.
- **Illustrative details:** Exact French phrasing of the subtitle/help text is illustrative; final copy lives in `apps/web/src/locales/fr/settings.json`.
- **Rendered checks:** Verified on desktop (`chromium`) by `apps/web/e2e/tests/i18n/language-switch.spec.ts` and on phone (`mobile-chrome`) by `apps/web/e2e/tests/i18n/mobile-language-switch.spec.ts`.

## Tests

| Acceptance criterion | Unit / integration evidence |
| --- | --- |
| `AC-PLATFORM-I18N-001.3` | `apps/backend/internal/i18n/i18n_test.go` (`TestTranslatesAndFallsBack`, `TestCatalogsHaveMatchingKeys`); `apps/web/lib/i18n/index.test.ts` (`SUPPORTED_LOCALES`, `activateLocale` French catalog assertion); `apps/web/lib/i18n/lazy-catalogs.test.ts` (non-initial-bundle check for `fr`); `apps/web/scripts/check-i18n-keys.mjs` via `pnpm --dir apps/web run i18n:check` |
| `AC-PLATFORM-I18N-001.4` | `apps/web/lib/i18n/index.test.ts` (`isSupportedLocale`, `normalizeLocale`, `selectableLocales`, `activateLocale` cookie + label); `apps/web/lib/i18n/boot.test.ts` (`resolveInitialLocale` restoring `fr` cookie); `apps/backend/internal/i18n/i18n_test.go` (`TestNormalize`, `TestFromRequest` cookie and `Accept-Language` for `fr` / `fr-FR` / `fr-CA`); `apps/backend/internal/task/models/sidebar_task_view_test.go` (`TestSidebarTaskViewQueryValidation` accepting `Locale: "fr"`) |
| `AC-PLATFORM-I18N-001.6` | `apps/web/lib/i18n/date-locale.test.ts` (`resolveDateLocale` mapping `fr` -> `fr`, `dateLocale` French `formatTimeDistance`); `apps/web/lib/i18n/formats.test.ts` (French `formatRelative`, `formatSidebarElapsedTime`, `formatCompactDuration`, and `Intl` number/date wrappers) |
| `AC-PLATFORM-I18N-001.7` | `apps/backend/internal/webapp/shell_test.go` (`TestRenderShellSetsHTMLLangFromLocale` for `fr`, `TestNormalizeLocale` for `fr` and `fr-FR`); `apps/web/lib/i18n/index.test.ts` (`document.documentElement.lang === "fr"`) |
| `AC-PLATFORM-I18N-001.9` | `node scripts/validate-public-docs.mjs`, `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all` |
| Backend runtime notification parity | `apps/backend/internal/notifications/providers/system_provider_test.go` (`TestLocalizedSystemRuntimeSummaryUsesSystemLocale` for `fr_FR.UTF-8` and `de_DE.UTF-8` fallback) |

## E2E tests

- `apps/web/e2e/tests/i18n/language-switch.spec.ts` (project: `chromium`): add `fr` (`Français`, `Langue d'affichage`, `french-locale-desktop` screenshot) covering selection, `<html lang="fr">`, translated label, `kandev_locale=fr` cookie, reload persistence, and restoring English (`AC-PLATFORM-I18N-001.3`, `AC-PLATFORM-I18N-001.4`, `AC-PLATFORM-I18N-001.7`).
- `apps/web/e2e/tests/i18n/mobile-language-switch.spec.ts` (project: `mobile-chrome`): add mobile tap flow switching to `Français`, verifying `lang="fr"`, `Langue d'affichage`, `kandev_locale=fr` cookie, reload restoration, and restoring English (`AC-PLATFORM-I18N-001.3`, `AC-PLATFORM-I18N-001.4`, `AC-PLATFORM-I18N-001.7`).
- `apps/web/e2e/tests/i18n/lazy-catalogs.spec.ts` (project: `chromium`): automatically discovers `fr` from `apps/web/src/locales/` and verifies `i18n-fr-*` is not downloaded on an English boot (`AC-PLATFORM-I18N-001.3`).

## Work orders

- [x] [Task 01: Register French locale in backend, web runtime, and date formatting](task-01-register-french-locale.md)
- [x] [Task 02: Ship complete French web catalogs and update documentation](task-02-french-ui-catalogs-and-docs.md)
- [x] [Task 03: Add desktop and mobile Playwright E2E coverage for French](task-03-french-locale-e2e.md)

## Verification results

- Backend `go test` passes for `internal/i18n`, `internal/webapp`, `internal/task/models`, and `internal/notifications/providers`, including `fr` / `fr-FR` / `fr-CA` negotiation, the 83-key French backend catalog, sidebar query validation, and French runtime-update notifications.
- Web targeted Vitest suites pass (`lib/i18n`, `lib/agent-runtime-update.test.ts`, `components/canvas/canvas-task-prompt.test.ts`, `app/coordinator/queue/activity-locales.test.ts`, `components/kanban/mobile-menu-task-list-options.test.tsx`).
- `pnpm run typecheck`, `pnpm run lint`, and `pnpm run i18n:check` pass; the check reports `fr` complete with zero parity, placeholder, tag, em-dash, or undeclared-English issues.
- Desktop `language-switch.spec.ts` with `lazy-catalogs.spec.ts` and mobile `mobile-language-switch.spec.ts` pass against the rebuilt E2E production bundle.
- `node scripts/validate-public-docs.mjs`, `python3 scripts/list-docs.py validate`, and `python3 scripts/lint-spec-files.py --all` pass.

## Risks

- **Catalog volume (37 namespaces, 15,044 keys):** Automated parity checks (`i18n:check`) prove structural completeness, placeholder/tag fidelity, absence of U+2014 em dashes, and absence of undeclared English leftovers, but cannot prove idiomatic French phrasing. Prioritize careful translation of high-traffic namespaces (`common`, `settings`, `sidebar`, `kanban`, `task`, `chat`, `workflows`, `workspaces`, `office`, `system`, `agents`, `executors`, `startup`, `coordinator`) and maintain a consistent French technical glossary across all 37 files.
- **French pluralization (`0` selects `_one`, whole millions select `_many`):** Because `Intl.PluralRules("fr")` routes both `0` and `1` to `_one`, any `_one` translation that drops the displayed quantity placeholder or hardcodes `"1"` will misrender for `count = 0`. Preserve `{{count}}` (or the English key's placeholder) in every corresponding `_one` entry, and keep `_many` forms for whole millions so i18next does not fall back to English.
- **French text expansion (~15-25% longer than English):** Compact labels (buttons, tabs, sidebar elapsed units, table headers) can overflow if translated verbosely. Keep compact UI labels concise and verify desktop and mobile Settings views via Playwright screenshots.
- **Pre-existing `"fr"` unsupported-locale test fixtures:** Four existing tests explicitly use `"fr"` / `fr_FR.UTF-8` as an unsupported locale (`i18n_test.go`, `shell_test.go`, `system_provider_test.go`, `index.test.ts`). Replace those fallback cases with an unsupported locale (`"de"` / `de_DE.UTF-8`) rather than deleting fallback coverage.
- **Catalog drift against concurrent `main` PRs:** New `en` keys added on `main` while Task 02 is authored will fail `i18n:check` until mirrored in `src/locales/fr/`. Rebase and re-run `pnpm --dir apps/web run i18n:check` before opening the PR.
