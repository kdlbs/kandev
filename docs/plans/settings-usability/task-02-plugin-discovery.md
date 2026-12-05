---
id: 02-plugin-discovery
title: Find installed plugins and their shortcuts
status: done
wave: 2
depends_on:
  - 01-plugin-detail
plan: plan.md
requirements:
  - REQ-PLUGINS-SETTINGS-002
acceptance_criteria:
  - AC-PLUGINS-SETTINGS-002.1
  - AC-PLUGINS-SETTINGS-002.2
  - AC-PLUGINS-SETTINGS-002.3
system_design:
  - ../../specs/plugins/system-design/plugin-settings-experience.md
---

# Find installed plugins and their shortcuts

## Scope

Extend the existing discovery resolver with visible installed records and declared shortcut entries. Share the target builder between the Shortcut card, the personal contribution's scoped link function, and Settings search. Use the existing Settings target navigation and preserve the ordinary Plugins destination. Update the scoped slot contract and the two public docs that describe shortcut discovery. Search uses metadata and does not fetch plugin config.

Own `use-settings-discovery.ts`, `lib/settings-discovery`, `PluginShortcutsCard`, the personal slot shortcut-link prop, and the affected localization and generated discovery inventory. This uses the existing Kandev search entry points and shortcut overrides.

## ASCII UI preview

UI-02 excerpt from the [combined preview](plan.md#ui-02--search-and-shortcut-destination).

```text
Search settings [dictation]
  Start or stop dictation in the focused composer
  Plugins / Voice Mode
```

Selecting either the search result or the link within Voice opens the same shortcut row, with the control in view. Phone searches from the Settings index.

## Implementation acceptance

1. The resolver finds a visible installed plugin by name or description and finds its declared shortcuts. It keeps permitted disabled results and removes uninstalled records.
2. Desktop and phone search scroll to the intended shortcut row. The same-page shortcut link and direct fragment work without changing a value.

## Verification

Extend the resolver and shortcut unit tests. Use the packaged fixture in the existing desktop and mobile settings discovery specs. The real Voice query strings are checked in work order 04.

```bash
pnpm --dir apps install --frozen-lockfile
pnpm --dir apps --filter @kandev/web exec vitest run lib/settings-discovery/catalog.test.ts lib/settings-discovery/search.test.ts lib/settings-discovery/target.test.ts components/settings/plugins/plugin-shortcuts-card.test.tsx lib/plugins/sdk-contract.test.ts
node --test scripts/settings-contract-ci.test.mjs scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/settings/settings-discovery.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-settings-discovery.spec.ts
```

## Results

- Discovery, catalog, target, shortcut-card, SDK, and hook unit suites passed.
- Desktop settings-discovery E2E passed, including fragment reveal and history behavior.
- The packaged Voice auth E2E found the dictation shortcut and revealed the same row from search.
