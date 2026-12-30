---
id: "04-settings"
specification_version: 1
title: "Apps settings and discovery"
status: pending
wave: 4
depends_on: ["03-home"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-WORKSPACE-APPS-002
acceptance_criteria:
  - AC-UI-WORKSPACE-APPS-002.1
  - AC-UI-WORKSPACE-APPS-002.2
system_design:
  - ../../specs/ui/system-design/workspace-apps.md
---

# Task 04 · Apps settings and discovery

## Summary

Settings groups and search share one app catalog. A failed contribution cannot trap the user.

## In scope

- Build dynamic Apps rows beside SETTINGS_MENU_SECTIONS and the matching resolveSettingsDiscovery projection. Keep the workspace switch independent. Link to eligible workspaces from each app page. Move the startup card, contributor and target to the canonical Kanban page and redirect old focus links. Update startup-page helpers and tests.
- Share href resolution with headers and existing plugin targets. Isolate lazy app failures inside core. Exercise a second full app via test data only.

## Out of scope

Office registration, plugin SDK changes and workspace form copies.

## Acceptance

- Show one authorized destination across menu, header and search. Keep workflows workspace-local and expose recovery outside the Apps group.
- Preserve the recovery path and confirm it after reload on both form factors.

## ASCII UI preview

[Combined views](plan.md#ascii-ui-preview)

### UI-02 · Apps settings and discovery

AC-UI-WORKSPACE-APPS-002.1, AC-UI-WORKSPACE-APPS-002.2

```text
Desktop Settings tree | Phone settings list -> Apps -> app page
Search / header -> same target | No enabled apps -> group absent
```

Required layout states for desktop and phone include one or several apps, no group, search focus, inactive here, revoked access, broken page, Off and reactivation.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/src/settings-routes.tsx",
    "apps/web/components/app-sidebar/sections/settings/settings-menu-sections.ts",
    "apps/web/components/app-sidebar/sections/settings/settings-menu-branches.ts",
    "apps/web/hooks/domains/settings/use-settings-discovery.ts",
    "apps/web/lib/settings-discovery/resolve.ts",
    "apps/web/lib/settings-discovery/catalog/preferences.ts",
    "apps/web/lib/settings-discovery/search.test.ts",
    "apps/web/components/settings/general-settings.tsx",
    "apps/web/components/settings/appearance-settings-state.ts",
    "apps/web/components/settings/startup-page-settings-card.tsx",
    "apps/web/components/settings/app-settings.tsx",
    "apps/web/e2e/tests/settings/startup-page-helpers.ts",
    "apps/web/e2e/tests/settings/startup-page.spec.ts",
    "apps/web/e2e/tests/settings/mobile-startup-page.spec.ts",
    "apps/web/lib/navigation/workspace-apps.ts",
    "apps/web/e2e/tests/settings/workspace-apps-settings.spec.ts",
    "apps/web/e2e/tests/settings/mobile-workspace-apps-settings.spec.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/src/locales/en/settings.json",
    "apps/web/src/locales/fr/settings.json",
    "apps/web/src/locales/ja/settings.json",
    "apps/web/src/locales/ko/settings.json",
    "apps/web/src/locales/pseudo/settings.json",
    "apps/web/src/locales/pt-pt/settings.json",
    "apps/web/src/locales/zh-cn/settings.json",
    "apps/web/src/locales/zh-hk/settings.json",
    "apps/web/src/locales/zh-tw/settings.json"
  ],
  "scenarios": [
    {
      "id": "discover",
      "ac": [
        "AC-UI-WORKSPACE-APPS-002.1"
      ],
      "owner": "04-settings",
      "setup": "active Off, another readable On, small plugin and two app records",
      "action": "use menu, header, legacy target, app and plugin search",
      "expected": "one authorized row and canonical target each, workflows remain workspace-local",
      "check": "Run discover in both Playwright files below and review rendered states, focus and keyboard access. Compare with lib/settings-discovery/search.test.ts case discover. Follow S4. Verify workspace links and the empty group, stale URL and failed contribution recovery states.",
      "surfaces": [
        "desktop/group",
        "desktop/search",
        "phone/group",
        "phone/search"
      ]
    },
    {
      "id": "recover",
      "ac": [
        "AC-UI-WORKSPACE-APPS-002.2"
      ],
      "owner": "04-settings",
      "setup": "throwing app, configured values and two viewers",
      "action": "disable from core, revoke last readable grant, open stale URL, enable again as owner",
      "expected": "frame survives, group and results vanish, Off control restores values",
      "check": "Run recover in both Playwright files below and review rendered states, focus and keyboard access. Compare with lib/settings-discovery/search.test.ts case recover.",
      "surfaces": [
        "desktop/error",
        "desktop/empty",
        "desktop/reactivated",
        "phone/error",
        "phone/empty",
        "phone/reactivated"
      ]
    }
  ]
}
```

## Verification

A partial workspace list can hide settings or leak names. Compare two viewers after revocation. Check existing appearance deep links and startup-page tests after moving the target. Inject an app render failure and verify the host switch still saves.
Run the scenario cases above on both projects. Record independent readback,
screens and keyboard review per state. Install dependencies once per fresh
worktree. Apply the package checks in [the plan](plan.md#tests).

```bash
set -e
pnpm --dir apps install --frozen-lockfile
pnpm --dir apps/web exec vitest run lib/settings-discovery/search.test.ts
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/settings/workspace-apps-settings.spec.ts tests/settings/startup-page.spec.ts
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-workspace-apps-settings.spec.ts tests/settings/mobile-startup-page.spec.ts
git diff --check
```

## Files likely touched

- `apps/web/src/settings-routes.tsx`
- `apps/web/components/app-sidebar/sections/settings/settings-menu-sections.ts`
- `apps/web/components/app-sidebar/sections/settings/settings-menu-branches.ts`
- `apps/web/hooks/domains/settings/use-settings-discovery.ts`
- `apps/web/lib/settings-discovery/resolve.ts`
- `apps/web/lib/settings-discovery/catalog/preferences.ts`
- `apps/web/lib/settings-discovery/search.test.ts`
- `apps/web/components/settings/general-settings.tsx`
- `apps/web/components/settings/appearance-settings-state.ts`
- `apps/web/components/settings/startup-page-settings-card.tsx`
- `apps/web/components/settings/app-settings.tsx`
- `apps/web/e2e/tests/settings/startup-page-helpers.ts`
- `apps/web/e2e/tests/settings/startup-page.spec.ts`
- `apps/web/e2e/tests/settings/mobile-startup-page.spec.ts`
- `apps/web/lib/navigation/workspace-apps.ts`
- `apps/web/e2e/tests/settings/workspace-apps-settings.spec.ts`
- `apps/web/e2e/tests/settings/mobile-workspace-apps-settings.spec.ts`
- `apps/web/e2e/fixtures/test-base.ts`
- All supported settings locale files listed in Scenarios.

## Dependencies

03-home.

## Risks

A partial workspace list can hide settings or leak names. Compare two viewers after revocation.

## Parallelism

sequential

## Inputs

[Design](../../specs/ui/system-design/workspace-apps.md), REQ-UI-WORKSPACE-APPS-002, the source inventory above and the existing startup-page Playwright patterns.

## Results

Pending.
