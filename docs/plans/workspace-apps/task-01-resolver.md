---
id: "01-resolver"
specification_version: 1
title: "One Home resolver"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-WORKSPACE-APPS-001
acceptance_criteria:
  - AC-UI-WORKSPACE-APPS-001.1
system_design:
  - ../../specs/ui/system-design/workspace-apps.md
---

# Task 01 · One Home resolver (1A)

## Summary

Consolidate existing destination policy without changing behavior. Register Kanban alone and keep Office compatibility within the resolver.

## In scope

1. Write characterization tests against existing public helpers and consumer behavior first. Establish a passing baseline before touching production code. Cover all three startup choices, remembered listings, encoded IDs, missing workspace, Office flag and binding combinations, explicit links and Back.
2. Centralize policy in lib/navigation/workspace-home.ts with the Kanban declaration in lib/navigation/workspace-apps.ts. Keep existing exports as thin delegates where useful. Keep route parsing, side effects and rendering outside the pure decision.
3. Convert or verify delegation for every input below. In particular preserve brand and primary Home, workspace picker cookie writes, palette's unscoped overview exception, valid footer and settings returns, phone task bar, page topbar override, Home affordance, task load errors, local and remote removal, Office deletion fallback, startup and unknown routes after plugin resolution. Keep explicit board view and graph commands separate from Home.

## Out of scope

Settings, storage, toggles, boot optimizations, new UI, new copy and Office registration.

## Acceptance

- Exact destinations, history behavior and first-run behavior match the passing baseline.
- Every Home decision reaches one policy. Wrappers and consumers contain no second app-selection branch.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/lib/navigation/workspace-apps.ts",
    "apps/web/lib/navigation/workspace-home.ts",
    "apps/web/lib/navigation/core-destinations.ts",
    "apps/web/lib/startup-page.ts",
    "apps/web/app/page-client.tsx",
    "apps/web/src/spa-routes.tsx",
    "apps/web/src/kanban-route.tsx",
    "apps/web/components/app-sidebar/app-sidebar-header.tsx",
    "apps/web/components/app-sidebar/app-sidebar-primary-nav.tsx",
    "apps/web/components/app-sidebar/app-sidebar-workspace-picker.tsx",
    "apps/web/components/app-sidebar/app-sidebar-workspace-navigation.ts",
    "apps/web/components/app-sidebar/app-sidebar-footer.tsx",
    "apps/web/components/settings/settings-close-button.tsx",
    "apps/web/components/task/mobile/session-mobile-top-bar.tsx",
    "apps/web/components/page-topbar.tsx",
    "apps/web/components/task/task-page-content.tsx",
    "apps/web/components/task/task-load-progress-state.tsx",
    "apps/web/hooks/use-home-affordance.ts",
    "apps/web/hooks/use-task-removal.ts",
    "apps/web/hooks/task-removal-coordinator.ts",
    "apps/web/lib/ws/handlers/task-lifecycle-side-effects.ts",
    "apps/web/app/office/workspace/settings/components/danger-zone-section.tsx",
    "apps/web/lib/navigation/workspace-home.test.ts",
    "apps/web/lib/navigation/core-destinations.test.ts",
    "apps/web/lib/startup-page.test.ts",
    "apps/web/src/spa-routes.plugin.test.tsx",
    "apps/web/src/spa-routes.workspace.test.tsx",
    "apps/web/app/page-client.test.tsx",
    "apps/web/components/app-sidebar/app-sidebar-workspace-navigation.test.ts",
    "apps/web/src/kanban-route-startup.test.tsx",
    "apps/web/src/kanban-route.test.ts",
    "apps/web/components/settings/settings-navigation-provider.test.tsx",
    "apps/web/lib/navigation/resolve-destinations.test.ts",
    "apps/web/lib/ws/handlers/tasks.deleted.test.ts",
    "apps/web/hooks/use-task-removal.test.ts",
    "apps/web/hooks/use-task-removal-coordinator.test.ts",
    "apps/web/components/app-sidebar/app-sidebar-workspace-picker.test.tsx",
    "apps/web/components/app-sidebar/app-sidebar-footer.test.tsx",
    "apps/web/components/app-sidebar/app-sidebar-header.test.tsx",
    "apps/web/components/page-topbar.test.tsx",
    "apps/web/components/app-sidebar/app-sidebar-primary-nav.test.tsx",
    "apps/web/components/task/mobile/session-mobile-top-bar.test.tsx",
    "apps/web/components/task/task-load-progress-state.test.tsx",
    "apps/web/components/task/task-page-content.test.tsx",
    "apps/web/hooks/use-home-affordance.test.ts",
    "apps/web/app/office/workspace/settings/components/danger-zone-section.test.ts",
    "apps/web/app/tasks/tasks-workspace-error.tsx",
    "apps/web/components/settings/canvas-host-frame.tsx",
    "apps/web/components/settings/settings-layout-client.tsx",
    "apps/web/src/spa-route-chrome.tsx",
    "apps/web/e2e/tests/settings/startup-page.spec.ts",
    "apps/web/e2e/tests/settings/mobile-startup-page.spec.ts",
    "apps/web/e2e/tests/settings/startup-page-helpers.ts",
    "apps/web/e2e/fixtures/test-base.ts"
  ],
  "scenarios": [
    {
      "id": "defaults",
      "ac": [
        "AC-UI-WORKSPACE-APPS-001.1"
      ],
      "owner": "01-resolver",
      "setup": "Unmodified ordinary, Office and unresolved workspace fixtures with all startup choices",
      "action": "Pin every consumer listed below before migration and replay after each change",
      "expected": "Identical encoded destinations, selection, return precedence and push or replace behavior",
      "check": "Vitest workspace-home.test.ts defaults plus consumer suites below. Compare baseline and final results.",
      "surfaces": []
    },
    {
      "id": "fallback",
      "ac": [
        "AC-UI-WORKSPACE-APPS-001.1"
      ],
      "owner": "01-resolver",
      "setup": "Plugin, unknown path, task and session hints, remembered listing and last task",
      "action": "Resolve cold and client navigation with and without explicit hints",
      "expected": "Plugin and detail win. Unknown paths retain the existing fallback. No extra history entry or automatic resume on explicit Home.",
      "check": "Vitest startup-page.test.ts fallback and spa-routes.plugin.test.tsx",
      "surfaces": []
    },
    {
      "id": "startup",
      "ac": [
        "AC-UI-WORKSPACE-APPS-001.1"
      ],
      "owner": "01-resolver",
      "setup": "Existing startup-page Playwright fixtures",
      "action": "Run unchanged desktop and phone flows before and after the migration",
      "expected": "Same Home and startup destinations and no visible changes",
      "check": "Compare existing managed startup-page suites below, including focus and phone navigation.",
      "surfaces": [
        "desktop/startup",
        "phone/startup"
      ]
    }
  ]
}
```

## Verification

A common failure is resuming a recent task on explicit Home or changing the workspace-less palette URL. Assert exact href and history operations. Run the tests on both sides of the migration. Inspect each remaining direct builder call and document why it represents an explicit destination. Include additional consumer suites in inputs when added.

```bash
set -e
pnpm --dir apps install --frozen-lockfile
pnpm --dir apps/web pretest
pnpm --dir apps/web exec vitest run \
  lib/navigation/workspace-home.test.ts lib/navigation/core-destinations.test.ts \
  lib/startup-page.test.ts src/spa-routes.plugin.test.tsx src/spa-routes.workspace.test.tsx \
  app/page-client.test.tsx components/app-sidebar/app-sidebar-workspace-navigation.test.ts \
  src/kanban-route-startup.test.tsx src/kanban-route.test.ts \
  components/settings/settings-navigation-provider.test.tsx \
  lib/navigation/resolve-destinations.test.ts lib/ws/handlers/tasks.deleted.test.ts \
  hooks/use-task-removal.test.ts hooks/use-task-removal-coordinator.test.ts \
  components/app-sidebar/app-sidebar-workspace-picker.test.tsx \
  components/app-sidebar/app-sidebar-footer.test.tsx \
  components/app-sidebar/app-sidebar-header.test.tsx components/page-topbar.test.tsx \
  components/app-sidebar/app-sidebar-primary-nav.test.tsx \
  components/task/mobile/session-mobile-top-bar.test.tsx \
  components/task/task-load-progress-state.test.tsx components/task/task-page-content.test.tsx \
  hooks/use-home-affordance.test.ts \
  app/office/workspace/settings/components/danger-zone-section.test.ts
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/settings/startup-page.spec.ts
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-startup-page.spec.ts
rg -n 'linkToTaskOverview|workspaceHomeHref|homeDestinationHref|resolveHomeHref|resolveStartup|resolveKanbanRoute' apps/web -g '*.ts' -g '*.tsx' -g '!*.test.*'
git diff --check
```

## Files likely touched

- `apps/web/lib/navigation/workspace-apps.ts`
- `apps/web/lib/navigation/workspace-home.ts`
- `apps/web/lib/navigation/core-destinations.ts`
- `apps/web/lib/startup-page.ts`
- `apps/web/app/page-client.tsx`
- `apps/web/src/spa-routes.tsx`
- `apps/web/src/kanban-route.tsx`
- `apps/web/components/app-sidebar/app-sidebar-header.tsx`
- `apps/web/components/app-sidebar/app-sidebar-primary-nav.tsx`
- `apps/web/components/app-sidebar/app-sidebar-workspace-picker.tsx`
- `apps/web/components/app-sidebar/app-sidebar-workspace-navigation.ts`
- `apps/web/components/app-sidebar/app-sidebar-footer.tsx`
- `apps/web/components/settings/settings-close-button.tsx`
- `apps/web/components/task/mobile/session-mobile-top-bar.tsx`
- `apps/web/components/page-topbar.tsx`
- `apps/web/components/task/task-page-content.tsx`
- `apps/web/components/task/task-load-progress-state.tsx`
- `apps/web/hooks/use-home-affordance.ts`
- `apps/web/hooks/use-task-removal.ts`
- `apps/web/hooks/task-removal-coordinator.ts`
- `apps/web/lib/ws/handlers/task-lifecycle-side-effects.ts`
- `apps/web/app/office/workspace/settings/components/danger-zone-section.tsx`
- `apps/web/lib/navigation/workspace-home.test.ts`
- `apps/web/lib/navigation/core-destinations.test.ts`
- `apps/web/lib/startup-page.test.ts`
- `apps/web/src/spa-routes.plugin.test.tsx`
- `apps/web/src/spa-routes.workspace.test.tsx`
- `apps/web/app/page-client.test.tsx`
- `apps/web/components/app-sidebar/app-sidebar-workspace-navigation.test.ts`

## Dependencies

None.

## Risks

Explicit overview, bare startup and a return URL currently have different precedence. Collapsing them into one unconditional href changes behavior.

## Parallelism

sequential

## Inputs

[Design](../../specs/ui/system-design/workspace-apps.md), AC-UI-WORKSPACE-APPS-001.1 compatibility clause and existing navigation fixtures.

## Results

Pending.
