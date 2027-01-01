---
id: "01-link-integration-navigation"
title: "Link plugin integration navigation"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-INTEGRATION-NAVIGATION-001
acceptance_criteria:
  - AC-PLUGINS-INTEGRATION-NAVIGATION-001.1
  - AC-PLUGINS-INTEGRATION-NAVIGATION-001.2
  - AC-PLUGINS-INTEGRATION-NAVIGATION-001.3
  - AC-PLUGINS-INTEGRATION-NAVIGATION-001.4
  - AC-PLUGINS-INTEGRATION-NAVIGATION-001.5
system_design:
  - ../../specs/plugins/system-design/integration-navigation.md
---

# Task 01 Link plugin integration navigation

## Summary

Deliver the optional SDK link from a plugin integration nav item to its
workspace enabled state. Reuse shared navigation and sidebar layout projection
to apply the preference across desktop and phone.

## In scope

1. Add the regression `hides a linked integration in the disabled active
   workspace when hiding is enabled` to `use-app-destinations.test.tsx`. Use the
   real registry and mock built-in provider probes.
2. Verify that the case fails at the disabled-workspace visibility assertion.
3. Add the optional SDK and host field. Apply the shared filter with the
   preference and validated active workspace from `useNavAvailability`.
4. Extend the existing host SDK and packed consumer checks with linked and
   legacy registrations.
5. Link the existing E2E fixture integration nav item to an integration
   settings registration of the same plugin. Add fixture controls to its
   workspace-routed Settings component that publish through the real host API.
6. Extend the desktop and phone integration grouping specs with a
   workspace-state scenario. Use the existing workspace switchers and
   Integrations sections.
7. Update the authoring reference and detailed Host API contract. Show how to
   use the same ID in `registerNavItem`, `registerIntegrationSettings`, and
   `setIntegrationEnabled`.

## Out of scope

- External plugin upgrades, new user preferences, and data migrations.
- Integration card switches and task panel context.

## Acceptance

1. The host and the independently packed SDK accept `integrationId` for
   optional linkage. A mixed registration case keeps enabled, unlinked, and
   foreign-linked entries eligible while hiding the disabled linked entry.
2. Registry updates, workspace selection, and preference changes refresh the
   link without reload. Unknown state and the off preference retain eligibility.
   The older built-in availability cases pass.
3. The desktop and phone tests prove the link is absent in the disabled
   workspace. The desktop test checks the actual shortcut picker and saved
   layout. The phone test taps the eligible link and observes its route.

## ASCII UI preview

See [the full preview and acceptance mapping](plan.md#ascii-ui-preview). Both
states show the existing preference on and the Integrations section expanded.

```text
UI-01 Desktop sidebar, workspace B after the fix
Integrations [v]
  GitHub
  Integration settings

UI-02 Phone menu, workspace A         UI-02 Phone menu, workspace B
Integrations [v]                      Integrations [v]
  GitHub                                GitHub
  Windshift                             Integration settings
  Integration settings
```

Open the existing phone drawer from the app menu trigger. Verify that its
scroll region contains the expanded Integrations section. Check the eligible
row's touch target and that a tap closes the drawer. This covers
`AC-PLUGINS-INTEGRATION-NAVIGATION-001.2` and `.4`.

## Verification

Run the red case before the host change. Then run the focused Vitest command
again as part of the full block. Run the block from the repository root.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run hooks/use-app-destinations.test.tsx hooks/use-nav-availability.test.ts lib/navigation/resolve-destinations.test.ts lib/navigation/plugin-destinations.test.ts lib/sidebar/layout-projection.test.ts lib/plugins/sdk-contract.test.ts lib/plugins/registry.integration-settings.test.ts hooks/use-integration-shortcut-entries.test.tsx hooks/domains/sidebar/use-sidebar-shortcut-catalog.test.ts hooks/use-integration-shortcuts.test.ts hooks/use-plugin-shortcuts.test.ts components/integrations/mobile-integrations-section.test.tsx components/kanban/kanban-header-mobile.test.tsx components/navigation/app-nav-sheet.test.tsx components/settings/general-settings.test.tsx components/settings/plugins/plugin-shortcuts-card.test.tsx)
(cd apps/web && pnpm run typecheck)
(cd apps/packages/plugin-sdk && pnpm run typecheck)
node --test scripts/pluginsdk/pack-candidate.test.mjs
node scripts/pluginsdk/sync-record.mjs --check
node scripts/release/plugin-sdk.mjs --check
node scripts/pluginsdk/consumer-smoke.mjs --mode local
(cd apps/backend && go test -trimpath -tags fts5 -race -p 2 -count=1 -run '^(TestTurnCheckpoint(History|Provenance|ExportBatch)|TestCaptureTurnCheckpoint)' ./internal/agentctl/server/process)
bash scripts/lint-go-changed apps/backend/internal/agentctl/server/process/turn_checkpoint_provenance_test.go
(cd apps/web && pnpm e2e:run --host --project chromium e2e/tests/plugins/integration-plugin-grouping.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome e2e/tests/plugins/mobile-integration-plugin-grouping.spec.ts -- --retries=0)
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

The packing check uses the Node and npm versions from
`scripts/pluginsdk/pack-config.json`. Use the managed E2E runner to build and
install the updated fixture. Add a destination to workspace B's saved layout
before the test publishes `false`. Publish `true` for A and `false` for B through
the fixture's workspace Settings. Switch workspaces in the same page after
the publications. Verify that the saved revision and node order survive the
hide and restore sequence. Verify that saved pins resolve again when the item
returns.

## Files likely touched

- `apps/packages/plugin-sdk/src/index.ts`
- `apps/packages/plugin-sdk/test/packed-consumer.node.mjs`
- `apps/web/lib/plugins/types.ts`
- `apps/web/lib/plugins/sdk-contract.test.ts`
- `apps/web/hooks/use-app-destinations.ts` and `use-app-destinations.test.tsx`
- `apps/web/hooks/use-nav-availability.ts` and `use-nav-availability.test.ts`
- `apps/web/lib/sidebar/layout-projection.test.ts`
- `apps/backend/cmd/plugin-fixture/fixture-package/ui/bundle.js`
- `apps/web/e2e/tests/plugins/integration-plugin-grouping.spec.ts`
- `apps/web/e2e/tests/plugins/mobile-integration-plugin-grouping.spec.ts`
- `docs/plans/plugins/PLUGIN-API.md`
- `docs/public/plugins-authoring.md`

## Dependencies

None.

## Risks

- Scope each publication to the routed workspace ID. A wrong ID can produce a
  passing assertion for an unrelated workspace.
- Check unknown state before the first publication. A Boolean coercion can
  accidentally hide the item during plugin startup.
- Check the persisted position separately from visibility. A projection can
  hide the correct row and still discard its position during a settings save.

## Parallelism

`sequential`

## Inputs

- [Workspace integration navigation requirements](../../specs/plugins/requirements/integration-navigation.md)
- [Registration and availability design](../../specs/plugins/system-design/integration-navigation.md)
- [Existing plugin grouping package](../integration-plugin-grouping/plan.md)
- [Public SDK distribution contract](../../specs/plugins/requirements/sdk-distribution.md)

## Results

Done. The host and public SDK accept `integrationId`; the shared availability
hook exposes the preference and validated workspace; linked integration items
are filtered before destination resolution.

- Focused Vitest: 228 checks in 16 suites passed.
- Desktop Chromium: 3 specs passed; shortcut picker and saved pin behavior
  verified across workspace switches.
- Phone Chromium: 2 specs passed; disclosure and route activation verified.
- Web and SDK typecheck passed. The packed consumer passed under Node 24.19.0
  and npm 11.21.0. The shared smoke source stays compatible with historical
  candidates; the linked `integrationId` consumer is opt-in from the
  current-source pack test.
- The focused desktop and phone browser cases use in-app soft navigation after
  fixture installation and assert state changes in the same document.
- Public docs, specification validation, and changed-file Oxlint passed.
- The merged SDK metadata declares 0.7.0. All 175 SDK and release tests and the
  combined Go and npm consumer check passed. The packed candidate checked new
  integration and task panel fields.
- The checkpoint history case reproduced the Windows deadline failure with an
  11-second Git command delay. It passed with the same delay after the fixture
  adopted a one-minute capture context. The focused checkpoint race suite and
  changed-file Go lint passed.
