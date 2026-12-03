---
created: 2026-12-03
status: implemented
requirements:
  - REQ-PLUGINS-INTEGRATION-NAVIGATION-001
system_design:
  - ../../specs/plugins/system-design/integration-navigation.md
legacy_specs: []
---

# Implementation plan for workspace integration navigation for plugins

## Overview

Link an integration nav item to the plugin's published workspace state. Apply
the existing hide-disabled preference through the shared navigation hook. One
work order delivers the SDK contract, the live filter, and rendered evidence.

- [GitHub issue #5684](https://github.com/kdlbs/kandev/issues/5684)
- [Plugin navigation requirements](../../specs/plugins/requirements/integration-navigation.md)
- [Plugin navigation design](../../specs/plugins/system-design/integration-navigation.md)

## Root cause and reproduction

`setIntegrationEnabled` stores the correct value and notifies registry
subscribers. `useAppDestinations` passes every plugin nav registration to the
resolver. `pluginDestinations` has no link from an item to its integration's
state, so an integration item is offered even after its plugin reports disabled.

On `862dcfeb1eea`, a temporary Vitest case registered one plugin integration
and nav item. It published `true` for workspace A and `false` for workspace B.
The test turned on the hide-disabled preference, then changed the active
workspace from A to B. The registry held `false` for B. The test received the
entry in both navigation lists and in the built shortcut catalog. It expected
all three to omit it. The 24 existing built-in availability checks passed in
the same run. The temporary test file was removed.

Recreate this failure in `hooks/use-app-destinations.test.tsx` before editing the
host. Use the test name `hides a linked integration in the disabled active
workspace when hiding is enabled`.

## Scope

### In scope

- The optional SDK link, shared availability rule, and publisher ownership.
- Desktop and phone navigation, selectable sidebar shortcuts, and saved layout
  recovery.
- The plugin authoring reference and exact SDK consumer coverage.

### Out of scope

- Windshift source or release changes.
- Integration card switches, task panel context, and plugin route or keyboard
  command policy.

## Technical approach

Add `integrationId?: string` to `registerNavItem` in the public SDK and to the
host `NavItem`. Match the item owner and its integration registration at read
time. Keep using the existing registry subscription for state changes.

Expose the preference and validated active workspace ID from
`useNavAvailability`. In `useAppDestinations`, omit items with an
owner-matched `false` publication when the preference is on. The sidebar, app
menu, and shortcut catalog already consume this hook. The layout projection
retains the saved destination and pin IDs while visibility changes.

## ASCII UI preview

These views show the existing hide-disabled preference on and both
Integrations sections open. Provider names illustrate the relative placement.
The order and presence of eligible links are the requirements.

### UI-01 Desktop sidebar

```text
Before, workspace B           After, workspace B
Workspace B [v]               Workspace B [v]
Integrations [v]              Integrations [v]
  GitHub                        GitHub
  Windshift                     Integration settings
  Integration settings
```

The existing sidebar navigation region owns scrolling. The saved Integrations
section order applies to the eligible entries. In the shortcut picker, search
for Windshift and verify that it is absent in B and selectable in A.
This view covers `AC-PLUGINS-INTEGRATION-NAVIGATION-001.2`, `.4`, and `.5`.

### UI-02 Phone menu

```text
Menu, workspace A             Menu, workspace B
Workspace A [v]               Workspace B [v]
Integrations [v]              Integrations [v]
  GitHub                        GitHub
  Windshift                     Integration settings
  Integration settings
```

The app menu trigger opens the phone drawer. The drawer header stays fixed
above its safe-area-aware scroll region. Tap Integrations to expand its rows.
Tap an eligible row to open its route and close the drawer. The existing
44-pixel touch targets apply. This view covers
`AC-PLUGINS-INTEGRATION-NAVIGATION-001.2` and `.4`.

## Tests

| Criteria | Targeted evidence |
| --- | --- |
| `001.1` | `apps/web/lib/plugins/sdk-contract.test.ts` checks the host signature. `scripts/pluginsdk/pack-candidate.test.mjs` compiles the generic and linked consumer registrations from the packed package through `checkPackedConsumer` and its `additionalConsumers` option. |
| `001.2`, `001.3`, `001.4` | `apps/web/hooks/use-app-destinations.test.tsx` observes registry publications, the preference, and workspace changes. `apps/web/hooks/use-nav-availability.test.ts` covers the built-in policy, and `apps/web/hooks/use-integration-shortcut-entries.test.tsx` covers keyboard shortcut eligibility. |
| `001.5` | `apps/web/lib/sidebar/layout-projection.test.ts` covers unavailable saved references and return of the same destination. The desktop browser case checks the actual picker and saved layout. |

## E2E tests

| Project | Spec in `apps/web/e2e/tests/plugins/` | Scenario |
| --- | --- | --- |
| `chromium` | `integration-plugin-grouping.spec.ts` | Publish state through the installed fixture. Switch between workspaces, verify sidebar and shortcut eligibility, then restore the saved link and pin (`001.2`, `001.4`, `001.5`). |
| `mobile-chrome` | `mobile-integration-plugin-grouping.spec.ts` | Switch workspaces with the phone picker. Check the Integrations disclosure, then tap the restored link and reach its route (`001.2`, `001.4`). |

## Work orders

- [x] [Task 01 Link plugin integration navigation](task-01-link-integration-navigation.md)

## Verification results

Task 01 is complete. The host and the packed SDK accept the optional
`integrationId` link. `useNavAvailability` exposes the hide-disabled preference
and validated active workspace; `useAppDestinations` filters owner-linked
integrations published `false` for that workspace. Unknown state, unlinked
items, foreign ids, and other sections remain eligible.

- Focused Vitest: 228 checks in 16 suites passed, including the new
  `hides a linked integration in the disabled active workspace when hiding is
  enabled` regression, keyboard-shortcut eligibility, and saved-layout
  restoration cases.
- Web typecheck, plugin SDK typecheck, and the packed-consumer contract passed.
  The shared smoke source remains the historical generic consumer; the current
  `integrationId` registration compiles as an opt-in consumer from the
  packed-candidate test. The packed-consumer run used Node 24.19.0 and npm
  11.21.0 from `scripts/pluginsdk/pack-config.json`.
- Desktop Chromium: 3 specs passed, including shortcut-picker eligibility and
  unchanged saved layout revision/order across hide and restore.
- Phone Chromium: 2 specs passed, including workspace switching, the
  Integrations disclosure, and route activation after restore.
- The workspace-state browser cases use in-app soft navigation after fixture
  installation. They publish `false` and `true` through the loaded fixture and
  assert disappearance and restoration in the same document.
- Public docs, specification validation, and file linting passed.

The PR merged the draft 0.7.0 SDK metadata from main. The packed-candidate
test compiles the new integration link and task panel workspace fields.
The shared consumer also compiled an SDK package rebuilt from the 0.6.0 tag.

An 11-second delay in the checkpoint Git subprocess reproduced the Windows
shard failure at the capture deadline. The history test passed with the delay
after its fixture used a separate bounded context for snapshot capture.

## Risks

- A plugin can publish after navigation first renders. The link stays eligible
  until the plugin reports a value for the active workspace.
- Settings may display an unavailable saved reference during the hidden
  period. The editor keeps that reference for recovery or explicit removal.
- Earlier Kandev builds use their existing navigation rules for the
  contribution. Plugin authors need host support for the filter.
