---
id: "03-changelog-icon"
specification_version: 1
title: "Give Changelog its own icon"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-SETTINGS-COMPOSITION-001
acceptance_criteria:
  - AC-UI-SETTINGS-COMPOSITION-001.7
system_design:
  - ../../specs/ui/system-design/settings-composition.md
---

# Task 03: Give Changelog its own icon

## Summary

Use the release notes sparkles icon for Changelog and keep the refresh icon for Updates.

## In scope

- The Changelog menu entry and one assertion in the existing sidebar journey.

## Out of scope

- Other menu icons, labels and destinations.

## Acceptance

- Updates and Changelog render different icons.

## ASCII UI preview

See the [full preview](plan.md#ascii-ui-preview).

UI-03: Settings menu, System section (AC-UI-SETTINGS-COMPOSITION-001.7)

```text
Before               After
(refresh) Updates    (refresh)  Updates
(refresh) Changelog  (sparkles) Changelog
```

Phone renders the same menu data.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/app-sidebar/sections/settings/settings-menu-sections.ts",
    "apps/web/e2e/tests/system/sidebar-navigation.spec.ts"
  ],
  "scenarios": [
    {
      "id": "distinct-icons",
      "setup": "Open System settings",
      "action": "Inspect the Updates and Changelog rows",
      "expected": "Updates shows refresh and Changelog shows sparkles",
      "check": "Managed Playwright sidebar-navigation",
      "surfaces": [
        "desktop"
      ],
      "ac": [
        "AC-UI-SETTINGS-COMPOSITION-001.7"
      ],
      "owner": "03-changelog-icon"
    }
  ]
}
```

## Verification

Run the new assertion before the change and confirm it fails for the expected reason. Then run:

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run -- e2e/tests/system/sidebar-navigation.spec.ts)
```

## Files likely touched

- `apps/web/components/app-sidebar/sections/settings/settings-menu-sections.ts`
- `apps/web/e2e/tests/system/sidebar-navigation.spec.ts`

## Dependencies

None.

## Risks

- None.

## Parallelism

`parallel-safe`

## Inputs

- The [system design](../../specs/ui/system-design/settings-composition.md) and the existing tests listed above.

## Results

The new assertion failed because Changelog had no sparkles icon. Verification passed.

```json
[
  {
    "id": "distinct-icons",
    "attempt": 1,
    "revision": "ac47e7a835+dirty",
    "digest": "11509ee22e9e53f0ae15503bd31dd437a0670b2d893eb6c37b7eb7bad65fad7b",
    "observed": "Updates showed refresh and Changelog showed sparkles. All destinations opened.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/chat-settings-polish/desktop.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/chat-settings-polish/desktop.log": "c326383c2e3e2bb38cbe816ed3aa48f9adb1ca9b6f5187a57c213464fb5b6cf2",
      "/Users/cfl12/.cache/kdev-control/runs/chat-settings-polish/settings-menu.png": "24fe5b35b69a65d354b59ff2e387688f3e1c9ab41c9d6d75ddf62e44e4128ab7"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/chat-settings-polish/settings-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "The two rows can be told apart at a glance.",
        "visual_verdict": "pass",
        "visual": "The icon matches the size and weight of its neighbors."
      }
    }
  }
]
```
