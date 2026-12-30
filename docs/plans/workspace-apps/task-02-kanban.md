---
id: "02-kanban"
specification_version: 1
title: "Kanban switch"
status: in_progress
wave: 2
depends_on: ["01-resolver"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-WORKSPACE-APPS-001
acceptance_criteria:
  - AC-UI-WORKSPACE-APPS-001.1
  - AC-UI-WORKSPACE-APPS-001.2
  - AC-UI-WORKSPACE-APPS-001.3
system_design:
  - ../../specs/ui/system-design/workspace-apps.md
---

# Task 02 · Kanban switch

## Summary

A workspace can turn Kanban off and recover it from core settings. Home and task links keep working without the board.

## In scope

- Add nullable app_preferences, conditional patch through updateWorkspaceAction and httpUpdateWorkspace, DTO/event projection and authorized workspace Save. Keep legacy Office routing operational through its existing mode check. Use the Kanban registration from 1A. Reject unknown app IDs in changes and preserve existing unknown keys on reads and unrelated saves.
- Resolve Home before board effects and both Tasks boot calls. Keep shared context and a usable empty PageShell with picker, Settings and a single Start a chat action opening Quick Chat. Keep previous chats accessible from the launcher on desktop and phone.
- Apply active ownership to the resolver and every navigation surface. Filter startup and board shortcut settings and discovery by readable union in their current locations until the Settings slice. Preserve direct details and core creation.

## Out of scope

Apps group, Office conversion and inline composer.

## Acceptance

- Preserve legacy startup and explicit Home behavior. After a successful switch, suppress every Kanban entry point while retaining authorized task and session detail.
- Preserve the recovery path and confirm it after reload on both form factors.

## ASCII UI preview

[Combined views](plan.md#ascii-ui-preview)

### UI-01 · Kanban switch

AC-UI-WORKSPACE-APPS-001.1, AC-UI-WORKSPACE-APPS-001.2, AC-UI-WORKSPACE-APPS-001.3

```text
Desktop sidebar | Phone menu -> Workspace settings -> Kanban [On/Off] -> Save
Home -> eligible start or Start a chat | Task link -> task
```

Required layout states for desktop and phone include default, Off, interim Home, saved sidebar, picker, read-only, save conflict, cold start and task return.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/task/dto/dto.go",
    "apps/backend/internal/task/service/service_requests.go",
    "apps/backend/internal/task/service/service_resources.go",
    "apps/backend/internal/task/handlers/workspace_handlers.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/task/repository/sqlite/workspace.go",
    "apps/backend/internal/task/repository/sqlite/workspace_field_updates.go",
    "apps/backend/internal/backendapp/boot_state.go",
    "apps/backend/internal/backendapp/boot_state_routes.go",
    "apps/backend/internal/backendapp/workspace_apps_test.go",
    "apps/backend/internal/task/service/workspace_apps_test.go",
    "apps/backend/internal/task/repository/sqlite/workspace_apps_test.go",
    "apps/web/lib/navigation/workspace-home.ts",
    "apps/web/lib/navigation/core-destinations.ts",
    "apps/web/src/spa-routes.tsx",
    "apps/web/src/kanban-route.tsx",
    "apps/web/app/page-client.tsx",
    "apps/web/lib/startup-page.ts",
    "apps/web/lib/types/http.ts",
    "apps/web/app/actions/workspaces.ts",
    "apps/web/app/settings/workspace/workspace-edit-client.tsx",
    "apps/web/app/settings/workspace/workspace-edit-save.ts",
    "apps/web/lib/state/slices/workspace/workspace-slice.ts",
    "apps/web/components/app-sidebar/app-sidebar.tsx",
    "apps/web/components/app-sidebar/app-sidebar-header.tsx",
    "apps/web/components/app-sidebar/app-sidebar-primary-nav.tsx",
    "apps/web/components/app-sidebar/app-sidebar-footer.tsx",
    "apps/web/components/app-sidebar/app-sidebar-workspace-picker.tsx",
    "apps/web/components/app-sidebar/sidebar-layout-navigation.tsx",
    "apps/web/components/app-sidebar/app-sidebar-new-task-item.tsx",
    "apps/web/components/navigation/app-nav-sections.tsx",
    "apps/web/components/global-commands.tsx",
    "apps/web/components/homepage-commands.tsx",
    "apps/web/components/task/new-task-button.tsx",
    "apps/web/components/task/mobile/session-mobile-top-bar.tsx",
    "apps/web/components/settings/settings-close-button.tsx",
    "apps/web/components/settings/general-settings.tsx",
    "apps/web/lib/settings-discovery/resolve.ts",
    "apps/web/hooks/use-app-destinations.ts",
    "apps/web/components/integrated-control/workspace-overview.tsx",
    "apps/web/components/workspace-home.tsx",
    "apps/web/lib/navigation/workspace-home.test.ts",
    "apps/web/lib/navigation/workspace-apps.ts",
    "apps/web/lib/navigation/workspace-apps.test.ts",
    "apps/web/e2e/tests/settings/workspace-apps-kanban.spec.ts",
    "apps/web/e2e/tests/settings/mobile-workspace-apps-kanban.spec.ts",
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
    "apps/web/lib/state/slices/workspace/types.ts",
    "apps/web/components/settings/keyboard-shortcuts-card.tsx",
    "apps/web/components/page-topbar.tsx",
    "apps/web/components/task/task-page-content.tsx",
    "apps/web/hooks/use-task-removal.ts",
    "apps/web/hooks/task-removal-coordinator.ts",
    "apps/web/lib/ws/handlers/task-lifecycle-side-effects.ts",
    "apps/web/hooks/use-quick-chat-launcher.ts",
    "apps/web/components/quick-chat/quick-chat-modal.tsx",
    "apps/backend/internal/backendapp/boot_state_mappers.go",
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/backendapp/journey_read_test.go",
    "apps/backend/internal/backendapp/services.go",
    "apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json",
    "apps/backend/internal/task/models/workspace_apps.go",
    "apps/backend/internal/task/models/workspace_field_updates.go",
    "apps/backend/internal/task/repository/sqlite/workspace_clone.go",
    "apps/backend/internal/task/service/service.go",
    "apps/backend/internal/task/service/service_errors_authz.go",
    "apps/backend/internal/task/service/service_events.go",
    "apps/backend/internal/task/service/service_workspace_field_updates_test.go",
    "apps/backend/internal/task/service/workspace_apps.go",
    "apps/web/app/settings/workspace/workspace-apps-settings.tsx",
    "apps/web/app/settings/workspace/workspace-edit-save.integration.test.tsx",
    "apps/web/components/navigation/app-nav-sheet.tsx",
    "apps/web/components/navigation/mobile-sidebar-layout-navigation.tsx",
    "apps/web/components/task/task-load-progress-state.tsx",
    "apps/web/e2e/tests/auth/workspace-apps-kanban-access.spec.ts",
    "apps/web/e2e/tests/settings/workspace-apps-kanban-journeys.ts",
    "apps/web/hooks/domains/coordinator/use-workspace-overview.ts",
    "apps/web/hooks/domains/sidebar/use-sidebar-layout-navigation.ts",
    "apps/web/hooks/domains/task/use-open-task-graph.ts",
    "apps/web/hooks/use-workspace-apps.ts",
    "apps/web/lib/navigation/resolve-destinations.ts",
    "apps/web/lib/navigation/types.ts",
    "apps/web/lib/routing/route-bootstrap.ts",
    "apps/web/lib/settings-discovery/types.ts",
    "apps/web/lib/state/slices/workspace/selectors.ts",
    "apps/web/lib/types/backend.ts",
    "apps/web/lib/workspaces/workspace-version.ts",
    "apps/web/lib/ws/handlers/task-transfer.ts",
    "apps/web/lib/ws/handlers/tasks.ts",
    "apps/web/lib/ws/handlers/workspaces.ts",
    "apps/web/lib/ws/refresh-workspace-access.ts",
    "apps/web/lib/ws/use-websocket.tsx",
    "apps/web/src/workspace-listing-gate.tsx",
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/events/types.go",
    "apps/backend/internal/gateway/websocket/user_notifications.go",
    "apps/backend/internal/task/service/service_members.go",
    "apps/backend/pkg/websocket/actions.go",
    "apps/web/components/navigation/use-task-view-navigation.tsx",
    "apps/web/components/task/mobile/responsive-task-picker.tsx",
    "apps/web/lib/types/user-events.ts",
    "apps/web/src/spa-routes.tasks-preferences.test.tsx"
  ],
  "scenarios": [
    {
      "id": "save",
      "ac": [
        "AC-UI-WORKSPACE-APPS-001.1"
      ],
      "owner": "02-kanban",
      "setup": "two members and a read-only viewer",
      "action": "save Off, reload both, try forbidden and stale writes, reapply",
      "expected": "same persisted result for both, rejected writes leave it intact and conflict recovers",
      "check": "Run save in both Playwright files below and review rendered states, focus and keyboard access. Compare with lib/navigation/workspace-apps.test.ts case save. TestWorkspaceApps verifies migration, competing saves, forbidden updates and cross-member event readback. Test home selection with two eligible test registrations. Reject unknown switch and Home keys on write. Verify a seeded unknown value survives an unrelated edit and fresh read.",
      "surfaces": [
        "desktop/off",
        "desktop/read-only",
        "desktop/conflict",
        "phone/off",
        "phone/read-only",
        "phone/conflict"
      ]
    },
    {
      "id": "routes",
      "ac": [
        "AC-UI-WORKSPACE-APPS-001.2"
      ],
      "owner": "02-kanban",
      "setup": "Off with Threads, saved custom sidebar and second enabled workspace",
      "action": "load root, unknown, archive and threads, use picker, command, shortcut, brand and Back",
      "expected": "interim Home stays scoped, no app actions or board/list requests, enabled workspace unaffected",
      "check": "Run routes in both Playwright files below and review rendered states, focus and keyboard access. Compare with lib/navigation/workspace-apps.test.ts case routes. TestWorkspaceApps verifies both Go boot branches. Inspect network and embedded payload during cold reload. Repeat without boot data, then remove an open task remotely.",
      "surfaces": [
        "desktop/shell",
        "desktop/picker",
        "desktop/menu",
        "phone/shell",
        "phone/picker",
        "phone/menu"
      ]
    },
    {
      "id": "detail",
      "ac": [
        "AC-UI-WORKSPACE-APPS-001.3"
      ],
      "owner": "02-kanban",
      "setup": "Off with existing session, plugin creation and authorized workflow",
      "action": "open both task URL forms with session, create via plugin, return and enable",
      "expected": "correct session and one new task survive, workflow editable and listing preferences restored",
      "check": "Run detail in both Playwright files below and review rendered states, focus and keyboard access. Compare with lib/navigation/workspace-apps.test.ts case detail.",
      "surfaces": [
        "desktop/task",
        "desktop/return",
        "desktop/restored",
        "phone/task",
        "phone/return",
        "phone/restored"
      ]
    },
    {
      "id": "history",
      "owner": "02-kanban",
      "ac": [
        "AC-UI-WORKSPACE-APPS-001.3"
      ],
      "setup": "Seed two Quick Chats and disable Kanban",
      "action": "Open the launcher from interim Home and resume an existing chat from history",
      "expected": "Original session opens with prior messages and no duplicate creation",
      "check": "Run history in both managed Kanban specs. Compare session ID before and after reload.",
      "surfaces": [
        "desktop/history",
        "phone/history"
      ]
    }
  ]
}
```

## Verification

Follow S1 and S3. Capture workspace controls, interim Home, changed sidebar, palette and phone menu in light and dark outside the repository. Verify the shared Save bar handles conflicts and the disabled state remains readable.

A stale redirect or second boot read can resurrect a disabled board. Cold-load a disabled workspace with Threads saved and inspect both payload and screen. TestWorkspaceApps must cover legacy upgrade, two writers, denial, event readback and absent snapshots on both boot paths. Check the upgrade fixture and manifest. Run store conformance with KANDEV_TEST_POSTGRES_DSN for PostgreSQL and record database coverage separately.
Run the scenario cases above on both projects. Record independent readback,
screens and keyboard review per state. Install dependencies once per fresh
worktree. Apply the package checks in [the plan](plan.md#tests).

```bash
set -e
pnpm --dir apps install --frozen-lockfile
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/service ./internal/task/repository/sqlite ./internal/backendapp -run TestWorkspaceApps)
(cd apps/backend && go run -trimpath ./cmd/sqlguard ./internal)
(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
pnpm --dir apps/web exec vitest run lib/navigation/workspace-apps.test.ts lib/navigation/workspace-home.test.ts
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/settings/workspace-apps-kanban.spec.ts
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-workspace-apps-kanban.spec.ts
git diff --check
```

## Files likely touched

- `apps/backend/internal/task/models/models.go`
- `apps/backend/internal/task/dto/dto.go`
- `apps/backend/internal/task/service/service_requests.go`
- `apps/backend/internal/task/service/service_resources.go`
- `apps/backend/internal/task/handlers/workspace_handlers.go`
- `apps/backend/internal/task/repository/sqlite/base_migrations.go`
- `apps/backend/internal/task/repository/sqlite/workspace.go`
- `apps/backend/internal/task/repository/sqlite/workspace_field_updates.go`
- `apps/backend/internal/backendapp/boot_state.go`
- `apps/backend/internal/backendapp/boot_state_routes.go`
- `apps/backend/internal/backendapp/workspace_apps_test.go`
- `apps/backend/internal/task/service/workspace_apps_test.go`
- `apps/backend/internal/task/repository/sqlite/workspace_apps_test.go`
- `apps/web/lib/navigation/workspace-home.ts`
- `apps/web/lib/navigation/core-destinations.ts`
- `apps/web/src/spa-routes.tsx`
- `apps/web/src/kanban-route.tsx`
- `apps/web/app/page-client.tsx`
- `apps/web/lib/startup-page.ts`
- `apps/web/lib/types/http.ts`
- `apps/web/app/actions/workspaces.ts`
- `apps/web/app/settings/workspace/workspace-edit-client.tsx`
- `apps/web/app/settings/workspace/workspace-edit-save.ts`
- `apps/web/lib/state/slices/workspace/workspace-slice.ts`
- `apps/web/components/app-sidebar/app-sidebar.tsx`
- `apps/web/components/app-sidebar/app-sidebar-header.tsx`
- `apps/web/components/app-sidebar/app-sidebar-primary-nav.tsx`
- `apps/web/components/app-sidebar/app-sidebar-footer.tsx`
- `apps/web/components/app-sidebar/app-sidebar-workspace-picker.tsx`
- `apps/web/components/app-sidebar/sidebar-layout-navigation.tsx`
- `apps/web/components/app-sidebar/app-sidebar-new-task-item.tsx`
- `apps/web/components/navigation/app-nav-sections.tsx`
- `apps/web/components/global-commands.tsx`
- `apps/web/components/homepage-commands.tsx`
- `apps/web/components/task/new-task-button.tsx`
- `apps/web/components/task/mobile/session-mobile-top-bar.tsx`
- `apps/web/components/settings/settings-close-button.tsx`
- `apps/web/components/settings/general-settings.tsx`
- `apps/web/lib/settings-discovery/resolve.ts`
- `apps/web/hooks/use-app-destinations.ts`
- `apps/web/components/integrated-control/workspace-overview.tsx`
- `apps/web/components/workspace-home.tsx`
- `apps/web/lib/navigation/workspace-home.test.ts`
- `apps/web/lib/navigation/workspace-apps.ts`
- `apps/web/lib/navigation/workspace-apps.test.ts`
- `apps/web/e2e/tests/settings/workspace-apps-kanban.spec.ts`
- `apps/web/e2e/tests/settings/mobile-workspace-apps-kanban.spec.ts`
- `apps/web/e2e/fixtures/test-base.ts`
- All supported settings locale files listed in Scenarios.

## Dependencies

01-resolver.

## Risks

A stale redirect or second boot read can resurrect a disabled board. Cold-load a disabled workspace with Threads saved and inspect both payload and screen.

## Parallelism

sequential

## Inputs

[Design](../../specs/ui/system-design/workspace-apps.md), REQ-UI-WORKSPACE-APPS-001, the source inventory above and the existing startup-page Playwright patterns.

## Results

Pending.
