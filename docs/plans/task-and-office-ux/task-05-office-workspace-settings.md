---
id: "05-office-workspace-settings"
title: "Simplify Office Preferences and Routing"
status: done
wave: 2
depends_on: []
plan: "plan.md"
requirements:
  - REQ-OFFICE-SETTINGS-LAYOUT-001
acceptance_criteria:
  - AC-OFFICE-SETTINGS-LAYOUT-001.1
  - AC-OFFICE-SETTINGS-LAYOUT-001.2
  - AC-OFFICE-SETTINGS-LAYOUT-001.3
system_design:
  - ../../specs/office/system-design/settings-layout.md
---

# Task 05 Simplify Office Preferences and Routing

## Summary

Group Office workspace settings by what the operator needs to do. Keep routing defaults easy to scan.

## In scope

- Replace the duplicated Configuration heading and use the shared settings group and row components.
- Show local files, repository operations, scheduled sync, and export in Configuration and sync.
- Show routing defaults and effective provider status first. Open role and event overrides in a focused settings surface.

## Out of scope

- A merged sync implementation, provider precedence changes, and new settings routes.

## Acceptance

- Preferences shows one settings heading per group. Existing sync, recovery, approval, and delete actions remain reachable.
- Routing shows its current default even when automatic fallback is off. Users can open overrides and save a change.
- Opening or closing an override keeps dirty state. Phone controls fit and keep the existing save behavior.

## ASCII UI preview

See [UI-05 Office Preferences and Routing](plan.md#ui-05-office-preferences-and-routing) and the acceptance IDs above.

```text
Preferences                    Routing
Configuration and sync         Default tier          [Balanced]
  Local files      [Sync]      Automatic fallback        [Off]
  Repository sync  [Open]      Role/event overrides     [Open]
  Export           [Export]
Phone uses one column and a full-height override form.
```

## Verification

Run from the repository root with the dependencies in the plan.

```bash
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/office/workspace-settings-ui.spec.ts tests/office/office-config-sync-provider.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --no-build --project mobile-chrome tests/office/mobile-office-config-sync-provider.spec.ts tests/office/mobile-provider-routing-profiles.spec.ts
```

## Files likely touched

- `apps/web/app/office/workspace/settings/components/settings-content.tsx`
- `apps/web/app/office/workspace/settings/components/config-section.tsx`
- `apps/web/app/office/workspace/settings/components/git-section.tsx`
- `apps/web/app/office/workspace/settings/components/office-config-sync-section.tsx`
- `apps/web/app/office/workspace/routing/page.tsx`
- `apps/web/app/office/workspace/routing/components/role-tier-card.tsx`
- `apps/web/app/office/workspace/routing/components/wake-reason-tier-card.tsx`
- `apps/web/e2e/tests/office/workspace-settings-ui.spec.ts`
- `apps/web/e2e/tests/office/mobile-provider-routing-profiles.spec.ts`

Update the relevant English and translated labels in the existing locale namespaces.

## Dependencies

None.

## Risks

- Config and routing saves have independent contributors. Keep drafts and known permission and fallback states visible.

## Parallelism

Sequential in the primary session.

## Inputs

- Read Preferences and routing in the system design. Use the SettingsGroup and SettingsRow behavior from workspace settings.

## Results

Desktop and phone checks passed for preferences, configuration sync, and routing. Phone override controls and validation remained reachable.
