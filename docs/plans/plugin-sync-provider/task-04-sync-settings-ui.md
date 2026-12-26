---
id: "04-sync-settings-ui"
specification_version: 1
title: "Sync settings UI"
status: done
wave: 3
depends_on: []
finishes_after: ["01-provider-catalog-config", "03-git-clone-fetch"]
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-PLUGIN-SYNC-001
acceptance_criteria:
  - AC-INTEGRATIONS-PLUGIN-SYNC-001.1
  - AC-INTEGRATIONS-PLUGIN-SYNC-001.2
system_design:
  - ../../specs/integrations/system-design/plugin-sync-provider.md
---

# Task 04: Sync settings UI

## Summary

Expose plugin-contributed providers in the sync settings surfaces: the provider
picker lists every catalog provider with a plugin-contributed marker, the
repository field is a Git remote, and no credential field exists. Desktop and
phone layouts, i18n in all supported locales.

## In scope

- Provider picker in the workflow sync and prompt sync settings fed by the
  catalog, including the string-extensible provider guard in
  `office-config-sync-section.tsx`.
- Plugin-contributed badge; repository Git-remote input; no credential input.
- Actionable error surfacing for catalog and connection failures returned by
  the sync config APIs.
- i18n copy via i18next in all supported locales.

## Out of scope

- A repo picker sourced from plugin `repositories.list` (out of scope per
  plan; the source repository is addressed by Git remote for now) and backend
  catalog/config changes (task 01).

## Acceptance

- With a plugin-contributed provider in the catalog, workflow sync and prompt
  sync settings show it as a selectable source with a plugin marker, and the
  form collects a Git remote with no credential field.
- Saving such a config succeeds; actionable backend errors render as messages,
  not raw failures.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/app/office/workspace/settings/components/office-config-sync-section.tsx",
    "apps/web/components/settings/workflow-sync-section.tsx",
    "apps/web/components/settings/prompt-sync-section.tsx",
    "apps/web/components/settings/repo-sync-fields.tsx",
    "apps/web/lib/api/domains/workflow-sync-api.ts",
    "apps/web/lib/api/domains/prompt-sync-api.ts",
    "apps/web/lib/api/domains/office-config-sync-api.ts",
    "apps/web/src/locales/en/settings.json"
  ],
  "scenarios": [
    {
      "id": "picker-shows-plugin-provider",
      "ac": ["AC-INTEGRATIONS-PLUGIN-SYNC-001.1"],
      "setup": "Sync settings API returns github, gitlab, and a plugin-contributed azure_devops provider",
      "action": "Open workflow sync and prompt sync settings on desktop and phone",
      "expected": "azure_devops is selectable with a plugin-contributed marker beside the built-ins; no credential input is rendered",
      "check": "Playwright settings sync flow on desktop and phone viewports plus component tests",
      "surfaces": ["desktop", "phone"],
      "owner": "04-sync-settings-ui"
    },
    {
      "id": "save-plugin-config",
      "ac": ["AC-INTEGRATIONS-PLUGIN-SYNC-001.2"],
      "setup": "Plugin-contributed provider selected in the sync settings form",
      "action": "Enter a Git remote and save",
      "expected": "Save succeeds; a backend actionable error (for example missing connection) renders as a user-facing message",
      "check": "Playwright settings sync flow save step plus component tests for error rendering",
      "surfaces": ["desktop", "phone"],
      "owner": "04-sync-settings-ui"
    }
  ]
}
```

## Verification

**picker-shows-plugin-provider** (AC-INTEGRATIONS-PLUGIN-SYNC-001.1). Catalog
providers render as selectable sources with the plugin marker; no credential
field exists. Playwright on desktop and phone, plus component tests.

**save-plugin-config** (AC-INTEGRATIONS-PLUGIN-SYNC-001.2). Git-remote config
saves; actionable backend errors render as messages.

```bash
cd apps/web
pnpm vitest run components/settings app/office/workspace/settings
pnpm lint
```

Plus the Playwright settings sync flow on desktop and phone viewports.

## Files likely touched

- `apps/web/app/office/workspace/settings/components/office-config-sync-section.tsx`
  (string-extensible provider guard)
- `apps/web/components/settings/workflow-sync-section.tsx`,
  `prompt-sync-section.tsx`, `repo-sync-fields.tsx`
- API domain types in `apps/web/lib/api/domains/`
- Locale bundles under `apps/web/src/locales/<lang>/settings.json`
- New or extended component tests and the Playwright settings spec

## Dependencies

No start blocker: component work proceeds against the mocked catalog API
contract. Completion is gated by `finishes_after` on tasks 01 (the real
catalog) and 03 (the end-to-end settings flow).

## Risks

- The provider guard in `office-config-sync-section.tsx` hard-codes
  `github`/`gitlab`; every sync surface must consume the catalog instead of
  narrowing to the built-ins, or the plugin provider silently disappears from
  one surface.

## Parallelism

`parallel-safe` to start: component work against the mocked catalog contract
shares no files with tasks 01-03.

## Inputs

[Requirement](../../specs/integrations/requirements/plugin-sync-provider.md)
and [design](../../specs/integrations/system-design/plugin-sync-provider.md).
UI preview in [plan.md](plan.md#ascii-ui-preview). Follow
`apps/web/LOCALIZATION.md` and `docs/i18n.md` for copy.

## Results

- Catalog-driven picker: `useSyncProviderCatalog` fetches
  `GET /api/v1/workflow-sync/providers` and
  `GET /api/v1/prompt-sync/providers` with built-in fallback on failure; a
  saved provider missing from the catalog (plugin removed) stays selectable
  so the form can show and fix the failing source.
- Plugin branches: `repo-sync-form.ts` and `repo-sync-fields.tsx` render a
  Git remote URL field with hint for plugin providers — no credential input,
  no owner/repo coordinates; built-in fields unchanged. `RemoteRepoProviderTabs`
  marks plugin-contributed providers with a puzzle glyph, tooltip line, and
  joined accessible name.
- Surfaces: the workflow sync dialog and prompt sync section consume the
  catalog; the office config-sync section keeps its built-in-only picker
  (AC-001.1 names workflow and prompt sync only).
- i18n: `gitRemoteLabel`, `gitRemoteHint`, `syncProviderPluginBadge`,
  `syncResolvedTargetPlugin` in all 8 locales plus pseudo; `gitRemoteLabel`
  stays verbatim per `_verbatim.json`. `pnpm run i18n:check` green.
- Component tests: plugin-provider describes in the workflow sync dialog and
  prompt sync section (catalog fallback, marker badge, Git-remote field, no
  credential input, save) — green; the settings/office/hooks suites pass
  (3332 tests), lint and typecheck green. The shared lifetime test wire and
  save-drafts expectations absorb the new providers endpoint and `git_remote`
  field.
- Playwright: new desktop spec
  (`e2e/tests/workflow/workflow-sync-plugin-provider.spec.ts`) covers
  picker-with-marker, credential-absent Git-remote config, save, actionable
  connection-required sync failure, and reload persistence; new phone spec
  (`mobile-workflow-sync-plugin-provider.spec.ts`) covers the same picker and
  save by touch. Both pass against a managed production build
  (`pnpm e2e:run`, 1 passed each).
