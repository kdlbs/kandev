---
id: "02-french-ui-catalogs-and-docs"
title: "Ship complete French web catalogs and update documentation"
status: done
wave: 2
depends_on:
  - "01-register-french-locale"
plan: "plan.md"
requirements:
  - REQ-PLATFORM-I18N-001
acceptance_criteria:
  - AC-PLATFORM-I18N-001.3
  - AC-PLATFORM-I18N-001.4
  - AC-PLATFORM-I18N-001.6
  - AC-PLATFORM-I18N-001.9
system_design:
  - ../../specs/platform/system-design/i18n.md
---

# Task 02: Ship complete French web catalogs and update documentation

## Summary

Create the complete 37-namespace French web translation catalog (`apps/web/src/locales/fr/*.json`, mirroring `apps/web/src/locales/en/*.json` key-for-key) and a self-cleaning `apps/web/src/locales/fr/_verbatim.json` for genuine French-English cognates. Update frontend unit tests to assert real French catalog messages and relative/compact time formatting, and synchronize contributor and public documentation to include French among the seven shipped real locales.

## In scope

- Author all 37 `apps/web/src/locales/fr/*.json` files matching the exact namespaces, keys, key order, plural suffixes (`_one` / `_other`, plus French `_many`), `{{placeholders}}`, and `<Trans>` numeric tag indices of `apps/web/src/locales/en/*.json`:
  - `account`, `agents`, `auth`, `automations`, `canvases`, `chat`, `common`, `configChat`, `coordinator`, `diff`, `editors`, `executors`, `failedInbox`, `github`, `gitlab`, `inboxHistory`, `integrations`, `jira`, `kanban`, `linear`, `lsp`, `needsYouInbox`, `office`, `orgs`, `plugins`, `review`, `sentry`, `settings`, `sidebar`, `startup`, `stats`, `system`, `task`, `tasks`, `threads`, `workflows`, `workspaces`.
- Translate values only: keep keys, placeholders, `<n>` tags, command tokens, keyboard shortcuts, filenames, URLs, comparison tokens, and brand names intact; use no Unicode em dashes (U+2014); keep `{{count}}` in `_one` forms because French CLDR maps `0` and `1` to `_one`.
- Add `apps/web/src/locales/fr/_verbatim.json` only for genuine French-English prose cognates flagged by `looksLikeCopy`, each with a concise English reason, with zero stale entries.
- Update frontend tests to assert real French catalog resolution:
  - `apps/web/lib/i18n/index.test.ts` (`expectLocaleActivation` for `["French", "fr-FR", FR_LOCALE, "Langue d'affichage"]`)
  - `apps/web/lib/i18n/formats.test.ts` (`formatRelative`, `formatSidebarElapsedTime`, `formatCompactDuration` in French)
  - `apps/web/lib/i18n/lazy-catalogs.test.ts` (verify `fr` is not loaded eagerly on init and loads on demand)
  - Extend per-locale regression suites that explicitly enumerate catalogs (`apps/web/app/coordinator/queue/activity-locales.test.ts`, `apps/web/components/canvas/canvas-task-prompt.test.ts`, `apps/web/lib/agent-runtime-update.test.ts`) with `fr`.
- Update shipped-locale documentation and comments:
  - `docs/i18n.md` (mention French `fr`, endonym `Français`, and seven real locales gating the build)
  - `docs/public/feature-status.md` (add `Français` to the Web UI localization row, using no U+2014 em dashes)
  - `docs/public/web-development.md` (add French (`fr`) to the required locale list, using no U+2014 em dashes)
  - `apps/web/scripts/check-i18n-keys.mjs` (update header comment listing the complete real-locale catalogs)

## Out of scope

- Modifying `apps/web/src/locales/en/*.json` or `apps/web/src/locales/pseudo/*.json`.
- Backend locale registration and `apps/backend/internal/i18n/locales/fr.json` (completed in Task 01).
- Desktop and mobile Playwright E2E specs (owned by Task 03).

## Acceptance

- `pnpm --dir apps/web run i18n:check` discovers `fr` automatically and exits 0 with zero missing/extra namespaces or keys, zero placeholder or `<Trans>` mismatches, zero empty/em-dash values, zero undeclared identical-to-English values, and zero stale `_verbatim.json` entries.
- Activating `fr` (including `fr-FR`) loads the lazy `fr` resource bundles, resolves `settings:displayLanguage` to `"Langue d'affichage"`, and renders French `formatRelative`, `formatSidebarElapsedTime`, and `formatCompactDuration` outputs.
- `node scripts/validate-public-docs.mjs` passes after updating `docs/public/feature-status.md` and `docs/public/web-development.md`.

## ASCII UI preview

See `UI-01: Settings > General > Appearance, Display language selector` in [plan.md](plan.md#ascii-ui-preview) (`AC-PLATFORM-I18N-001.3`, `AC-PLATFORM-I18N-001.4`).

```text
| [icon] Langue                                                 |
| Langue d'affichage                                            |
| [ Français                                               v ]  |
```

With Task 02 complete, the Settings heading, label, helper copy, and the rest of the web UI render from `apps/web/src/locales/fr/*.json` on both desktop and phone without altering layout or interaction.

## Verification

```bash
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm exec vitest run lib/i18n lib/agent-runtime-update.test.ts components/canvas/canvas-task-prompt.test.ts app/coordinator/queue/activity-locales.test.ts components/kanban/mobile-menu-task-list-options.test.tsx)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm run lint)
(cd . && node scripts/validate-public-docs.mjs)
```

## Files likely touched

- `apps/web/src/locales/fr/*.json` (37 namespace files)
- `apps/web/src/locales/fr/_verbatim.json`
- `apps/web/lib/i18n/index.test.ts`
- `apps/web/lib/i18n/formats.test.ts`
- `apps/web/lib/i18n/lazy-catalogs.test.ts`
- `apps/web/lib/agent-runtime-update.test.ts`
- `apps/web/components/canvas/canvas-task-prompt.test.ts`
- `apps/web/app/coordinator/queue/activity-locales.test.ts`
- `apps/web/scripts/check-i18n-keys.mjs`
- `docs/i18n.md`
- `docs/public/feature-status.md`
- `docs/public/web-development.md`

## Dependencies

- `01-register-french-locale`

## Risks

- Translating 15,044 keys across 37 namespaces can introduce subtle placeholder, `<Trans>` index, or terminology inconsistencies if done inconsistently; enforce a single French UI glossary (for example, `workspace` -> `espace de travail`, `workflow` -> `flux de travail`, `task` -> `tâche`, `session` -> `session`, `executor` -> `exécuteur`, `agent` -> `agent`, `branch` -> `branche`, `repository` -> `dépôt`) and validate every namespace with `pnpm --dir apps/web run i18n:check`.
- French uses apostrophes (`l'`, `d'`, `s'`) and guillemets/quotes; keep JSON properly escaped and avoid U+2014 em dashes anywhere in locale values or `docs/public/` pages.

## Parallelism

`sequential`

## Inputs

- `docs/specs/platform/requirements/i18n.md` (`REQ-PLATFORM-I18N-001`, `AC-PLATFORM-I18N-001.3`, `.4`, `.6`, `.9`)
- `docs/specs/platform/system-design/i18n.md`
- `docs/i18n.md` and `apps/web/LOCALIZATION.md`
- `apps/web/src/locales/en/*.json`, `apps/web/src/locales/_verbatim.json`, and `apps/web/src/locales/pt-pt/_verbatim.json`
- Precedent commit `994807230d7a` (`feat(i18n): add Korean UI translation catalog (#4119)`)

## Results

Implemented on 2026-12-11.

- Added all 37 `apps/web/src/locales/fr/*.json` catalogs with 15,044 base keys matching `en` key-for-key, including placeholder and `<Trans>` fidelity, `_one`/`_other` parity, retained displayed quantity placeholders in French `_one` forms, and 469 `_many` forms for French whole millions, with no U+2014 em dashes.
- Added `apps/web/src/locales/fr/_verbatim.json` with 248 French-specific declared identical terms (technical terms, cognates, and placeholder-only frames), reusing the 93 shared declarations where French matches the shared registry, verified free of stale entries.
- Updated French assertions in `lib/i18n/index.test.ts`, `formats.test.ts`, `lazy-catalogs.test.ts`, `lib/agent-runtime-update.test.ts`, `components/canvas/canvas-task-prompt.test.ts`, `app/coordinator/queue/activity-locales.test.ts`, and `components/kanban/mobile-menu-task-list-options.test.tsx`.
- Updated `docs/i18n.md`, `docs/public/feature-status.md`, `docs/public/web-development.md`, and the `check-i18n-keys.mjs` header to list French among the seven shipped real locales.
- `pnpm run i18n:check` reports `fr, ja, ko, pt-pt, zh-cn, zh-hk, zh-tw complete` with zero missing/extra keys, placeholder or tag mismatches, em dashes, or undeclared English values. Targeted Vitest, typecheck, lint, public-doc validation, spec validation, and spec lint pass.
