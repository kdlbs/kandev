---
id: "04-settings"
specification_version: 1
title: "Apps settings and discovery"
status: done
wave: 4
depends_on: ["02-kanban"]
finishes_after: ["03-home"]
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

- Build dynamic Apps rows beside SETTINGS_MENU_SECTIONS and the matching resolveSettingsDiscovery projection. Keep the workspace switch independent. Link to eligible workspaces from each app page. Use the canonical Kanban page as an index linking to the existing startup target and workspace workflows.
- Use the existing app declaration and keep small plugins in Plugins. Distinguish a failed workspace catalogue from a readable empty catalogue and offer retry inside the existing Settings frame.

## Out of scope

Office registration, plugin SDK changes and moving or copying existing forms.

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

Desktop and phone share the existing Settings sections and rows. The Kanban
page uses one Workspaces card with a name and permitted actions per row, and
one Preferences card linking to Startup Page. On phone the actions stack
below the name and keep their standard touch targets. Off everywhere and
load failure each have one action, Manage apps or Try again. Verify truncation and row alignment with
three workspaces before running the full browser matrix.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/src/settings-routes.tsx",
    "apps/web/components/app-sidebar/sections/settings/settings-menu-sections.ts",
    "apps/web/hooks/domains/settings/use-settings-discovery.ts",
    "apps/web/lib/settings-discovery/resolve.ts",
    "apps/web/lib/settings-discovery/catalog/preferences.ts",
    "apps/web/lib/settings-discovery/search.test.ts",
    "apps/web/components/settings/general-settings.tsx",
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
    "apps/web/src/locales/zh-tw/settings.json",
    "apps/web/lib/settings-discovery/catalog/groups.ts",
    "apps/web/lib/settings-discovery/types.ts",
    "apps/web/components/settings/workspace-app-settings-page.tsx",
    "apps/web/components/settings/settings-workspace-catalogue.ts",
    "apps/web/components/app-sidebar/sections/settings/settings-tree.tsx",
    "apps/web/components/app-sidebar/sections/settings/settings-tree-render.test.tsx",
    "apps/web/components/app-sidebar/sections/settings/settings-tree.test.ts",
    "apps/web/src/settings-routes.test.ts",
    "apps/web/components/settings/settings-breadcrumbs.ts",
    "apps/web/app/settings/workspace/workspace-apps-settings.tsx",
    "apps/web/src/settings-routes.bootstrap.tsx",
    "apps/web/src/settings-routes.initial-state.ts",
    "apps/web/src/settings-routes.bootstrap.test.ts",
    "apps/web/e2e/tests/settings/workspace-apps-settings-journeys.ts",
    "apps/web/e2e/tests/settings/workspace-apps-kanban-helpers.ts",
    "apps/web/components/settings/workspace-app-settings-page.test.tsx"
  ],
  "scenarios": [
    {
      "id": "discover",
      "ac": [
        "AC-UI-WORKSPACE-APPS-002.1"
      ],
      "owner": "04-settings",
      "setup": "Current workspace off, another readable workspace on, and an installed small plugin",
      "action": "Open Apps, use Settings search, and follow workspace Workflows, Manage apps, and Startup Page links",
      "expected": "One authorized app row and canonical search result. Bare desktop Settings restores Kanban. Manage apps reveals its workspace Apps control.",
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
      "setup": "An enabled workspace, a read-only catalogue response, a failed catalogue read, and a second tab",
      "action": "Follow Workflows as a reader, retry the failed page, then save Off and On from the second tab while the Kanban settings page stays open",
      "expected": "Read-only workspaces expose their Workflows link. The open page updates without reload. The empty state prefers the current configurable workspace, then another configurable workspace or the workspace list.",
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

A partial workspace list can hide settings or leak names. Compare two viewers after revocation. Check existing Appearance focus links and startup-page tests. Inject a workspace catalogue failure and verify retry, then disable the app and verify the host recovery link.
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

## Dependencies

02-kanban supplies the app declaration and preferences. Task 03 can finish independently before this order is closed.

## Risks

A partial workspace list can hide settings or leak names. Compare two viewers after revocation.

## Parallelism

The implementation can start from published 1B while 03-home is in review.

## Inputs

[Design](../../specs/ui/system-design/workspace-apps.md), REQ-UI-WORKSPACE-APPS-002, the source inventory above and the existing startup-page Playwright patterns.

## Results

The first managed capture covered the Settings menu and Kanban page in both
themes on desktop and phone. The menu and revised Kanban page were approved. The menu captures remain in
`../s4-previews/index.txt` from the worktree root.

The revised Kanban page passed both managed Chromium preview journeys. The
desktop and phone rows had equal top and bottom padding. Desktop label and
action centers were within one CSS pixel. Phone action targets were at least
44 CSS pixels high with an 8 CSS pixel gap. The current workspace appeared
first and the long name truncated at both sizes. All 53 focused tests and
the web typecheck passed.

The final Settings browser matrix verified search, read-only workspace
links, retry, and live changes after saves from a second tab on both form
factors. The Off state uses Manage apps. The phone visual replay passed
with the pseudo-locale heading scoped to the workspace Apps card.

The failed-catalogue journey now reloads while the catalogue returns 503,
checks that Try again remains available, then retries after restoring the
catalogue. The desktop Chromium and mobile Chrome specs each passed all 5
cases.

The final captures cover both themes at 1440 × 900 and 390 × 844,
plus Off and load failure on desktop light and phone dark. The final
capture index is in `../s4-final-previews/index.txt` from the worktree root.
[The replay summary](evidence/settings-apps-merged-replay.md) records the
merged runs and affected resolver and workspace-switch receipts.

[The review replay](evidence/settings-apps-review-replay.md) records the
permission-aware recovery, desktop route restoration, and keyboard focus
checks, plus the affected plugin and pinned Quick Chat checks on the final
Kanban-switch base.

## Resume

```json
{
  "progress": "The Apps menu and Kanban previews are approved. The merged Settings matrix and targeted follow-up checks passed.",
  "files": "See the scenario inputs and local implementation commits.",
  "evidence": "The task workspace directory s4-final-previews holds the final screenshots and checksums. The merged replay summary records the managed checks.",
  "remaining": "None. Task 03 is done and the settings acceptance and reload recovery checks passed on desktop and phone.",
  "next": "Keep the final capture index with the completed work order."
}
```
