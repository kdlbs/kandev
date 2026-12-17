---
id: 01-plugin-detail
title: Shared plugin detail and personal settings
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-PLUGINS-SETTINGS-001
  - REQ-PLUGINS-SETTINGS-003
acceptance_criteria:
  - AC-PLUGINS-SETTINGS-001.1
  - AC-PLUGINS-SETTINGS-001.2
  - AC-PLUGINS-SETTINGS-003.1
  - AC-PLUGINS-SETTINGS-003.2
  - AC-PLUGINS-SETTINGS-003.3
system_design:
  - ../../specs/plugins/system-design/plugin-settings-experience.md
---

# Shared plugin detail and personal settings

## Scope

Render the 64rem standard detail with one header, personal groups, shortcuts, installation settings, and Details. Remove the empty schema form. Keep active errors near the heading. Mount `plugin-personal-settings` with the owner-scoped registry. Give it the host `SettingsRow` presentation and existing `SettingsSection`. Preserve the legacy admin slot, custom routes, permissions, and shortcut identity.

Own `apps/web/components/settings/plugins/plugin-detail.tsx` and its detail children, the `host.ui` export, `@kdlbs/plugin-sdk`, and the author contracts. Add locale keys through the existing app localization workflow. Update `docs/plans/plugins/PLUGIN-API.md`, `docs/public/plugins-authoring.md`, and the detail behavior in `docs/public/plugins.md`. The next work order adds the shortcut-link callback to the personal slot. Voice, discovery, and config default saves have their own work orders.

## ASCII UI preview

UI-01 excerpt from the [combined preview](plan.md#ui-01--voice-mode-and-shared-plugin-detail).

```text
Settings / Plugins / Example
Example
Your preferences   [personal fields]
Keyboard shortcuts [declared bindings]
Installation settings [admin fields and actions]
> Details
```

On a phone use the same section order in one page scroll pane. Preserve the actionable Plugins breadcrumb and make disclosure targets 44px.

## Implementation acceptance

1. A fixture with both slots proves members see only the personal contribution and administrators see both. Disable removes the active contribution. The registered shortcut still appears.
2. The standard detail bounds forms, opens Details by keyboard and touch, and omits the empty form. A custom root route retains its shortcut editor.
3. The exact SDK consumer typechecks against the new row surface. The author matrix describes both scopes and their lifecycle.

## Verification

Extend the packaged plugin fixture with both contributions. Put role evidence in `e2e/tests/auth/plugin-personal-settings.spec.ts`. Extend `mobile-plugin-settings-row.spec.ts` for control geometry and Details.

```bash
pnpm --dir apps --filter @kandev/web exec vitest run lib/plugins/sdk-contract.test.ts src/settings-routes.plugin.test.ts
node --test scripts/pluginsdk/consumer-smoke.test.mjs scripts/validate-plugin-api-claims.test.mjs scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
pnpm --dir apps/web e2e:run --host --shards 1 --project auth tests/auth/plugin-personal-settings.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/plugins/mobile-plugin-settings-row.spec.ts
```

## Results

- `pnpm --dir apps --filter @kandev/web exec vitest run lib/plugins/sdk-contract.test.ts src/settings-routes.plugin.test.ts` passed.
- `node --test scripts/pluginsdk/consumer-smoke.test.mjs scripts/validate-plugin-api-claims.test.mjs scripts/validate-public-docs.test.mjs` passed; `node scripts/validate-public-docs.mjs` validated 57 pages.
- `pnpm --dir apps/web e2e:run --host --shards 1 --project auth tests/auth/plugin-personal-settings.spec.ts` passed.
- `pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/plugins/mobile-plugin-settings-row.spec.ts` passed.
