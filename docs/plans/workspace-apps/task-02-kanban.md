---
id: "02-kanban"
specification_version: 1
title: "Kanban switch"
status: done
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

Capture the Apps card on, off, unsaved, saving and in conflict in both themes.
Capture enabled and disabled Home and their navigation, and the direct
task link with its return affordance while Kanban is off. On phones the
menu owns navigation, the shared button supplies a 44px chat target,
and the Apps card remains fully visible above the next section. Also
check the saved sidebar, picker, read-only settings and pseudo locale.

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
    "apps/web/components/settings/keyboard-shortcuts-card.test.tsx",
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
    "apps/web/app/settings/workspace/workspace-edit-save.test-helpers.tsx",
    "apps/web/app/settings/workspace/workspace-edit-idle-policy-draft.ts",
    "apps/web/app/settings/workspace/workspace-edit-general-draft.ts",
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
    "apps/web/src/spa-routes.tasks-preferences.test.tsx",
    "apps/backend/cmd/plugin-fixture/fixture-package/ui/bundle.js",
    "apps/backend/internal/backendapp/workspace_clone_test.go",
    "apps/web/e2e/fixtures/plugins/prompt-history-plugin/bundle.js",
    "apps/web/hooks/journey-metadata-resources.ts",
    "apps/web/lib/api/domains/workflow-api.ts",
    "apps/web/lib/plugins/plugin-context-api.test.ts",
    "apps/web/lib/plugins/plugin-context-api.ts",
    "apps/web/lib/plugins/use-plugin-task-creation-context.ts",
    "apps/web/lib/state/slices/kanban/types.ts",
    "apps/web/lib/ws/handlers/workflows.ts",
    "apps/web/components/app-sidebar/sidebar-layout-navigation.test.tsx",
    "apps/web/components/app-sidebar/shortcut-section-actions.tsx",
    "apps/web/src/spa-routes.plugin-context.test.tsx",
    "apps/web/lib/sidebar/layout-types.ts",
    "apps/web/lib/sidebar/layout-projection.test.ts",
    "apps/web/components/app-sidebar/new-task-presentation.tsx",
    "apps/web/e2e/tests/settings/workspace-apps-kanban-helpers.ts",
    "apps/web/e2e/tests/settings/workspace-apps-kanban-visual.ts"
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
      "check": "Run save in both Playwright files below and review rendered states, focus and keyboard access. Compare with lib/navigation/workspace-apps.test.ts case save. TestWorkspaceApps verifies migration, competing saves, forbidden updates and cross-member event readback. Test home selection with two eligible test registrations. Reject unknown switch and Home keys on write. Verify a seeded unknown value survives an unrelated edit and fresh read. Check fresh creation and event versions, clone readback, HTTP 400 and 409, Office-bound refusal and atomic unit move.",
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
      "check": "Run detail in both Playwright files below and review rendered states, focus and keyboard access. Compare with lib/navigation/workspace-apps.test.ts case detail. Verify the plugin host creation context on cold enabled, disabled and unset workspaces and via SPA navigation from empty Home. Create using the returned workflow and step.",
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

### Review regressions

- A direct task link must load workflow metadata for plugin actions even
  when Kanban is off. Only the first plugin page load waits for this data.
  Refreshing workflow steps must preserve a partially filled plugin form.
- A reordered sidebar keeps its visible workspace actions, including plugin
  controls. Honor a hidden row and avoid duplicating pinned chat or terminal
  shortcuts.
- A direct task page hides the create command and Threads jump when Kanban
  is off. If a remote change removes an open New Task dialog, recover the
  title and description from the workspace draft. Never restore a submitted
  draft.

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

The recovery replay checks the session response and task URL after retry.

```json
[
  {
    "id": "save",
    "attempt": 1,
    "revision": "e5c6f26369e421bea11175fc4ca709786b748df6",
    "digest": "3995d1f52e9e104586947682994bb45e982496f27960cc4d24115ab4bab716ae",
    "verdict": "pass",
    "observed": "Both projects saved the workspace preference and recovered from a conflict. An independent viewer read the value and could not change it.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/integrated-review.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/auth.log",
      "docs/plans/workspace-apps/evidence/task-02-highlight-review.md",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-dark.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-dark.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/desktop-latest.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/merged-units.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/integrated-review.log": "49fa4cfba091560139055fba026e953572f4826c67dfa50dcbbed70c2b9c9f96",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry.log": "cc07dca38d911391ea28413d673de6a28c9a3a1e59693fb78bcd7446768f035d",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry.log": "57f468e20f3fa5fe4e756700b5bb48acc1fb5358c2602bc7b83734ec249c3d0f",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome.log": "1d0013b8ab98407ea590c0d6051ca1695d12d95e3360fb09adac720944fdfb88",
      "/root/.cache/kdev-control/runs/blank-home/follow/auth.log": "77ff270e340c2e590d251c0d63f8228c48af937be945428686c3c8ad736c5b68",
      "docs/plans/workspace-apps/evidence/task-02-highlight-review.md": "de5446b2636836f81cadcd6f2075eb393cedabc8f1dc935bbb7951eb7a41d940",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png": "9d4af48fcfb131d15988413c3f381676486b4765c98d863594b28ae23996fce0",
      "/root/.cache/kdev-control/runs/blank-home/follow/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png": "6531bd8d47d531cb9a3ef308fed8f2f95bdb317c698c4b6b9f5036df7724f44f",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png": "5216028a809790b89ebd75c86b19e7393f5b4bf2d0cd9d8b3bed967a60515d16",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-dark.png": "a21090b51b9e46b42ab83aa27bae81212a500d12df96ea835c4dae4cc4111c4c",
      "/root/.cache/kdev-control/runs/blank-home/follow/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png": "e60e3da4fd79593f0ac79ff1cec0a0e22d1e41beac9857fd549483b5861c5147",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-dark.png": "3395c6b5b29629555755214ac0032ebbb72240a06345c9aea05396aa688b77da",
      "/root/.cache/kdev-control/runs/blank-home/follow/desktop-latest.log": "b08a1cfa57fc720d4a38a1ecdfbbecdcc8c95693ebfe39037e4034fc1351e1a0",
      "/root/.cache/kdev-control/runs/blank-home/follow/merged-units.log": "9cf4bb64d9efb29caab6c7bda0ecce86846495e9f9bc3e5ebf428326e6a27231"
    },
    "review": {
      "desktop/off": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png",
        "simplicity": "One switch exposes the current workspace state.",
        "simplicity_verdict": "pass",
        "visual": "The switch and its explanatory text fit the settings group.",
        "visual_verdict": "pass"
      },
      "desktop/read-only": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png",
        "simplicity": "The viewer can read the state and disabled reason.",
        "simplicity_verdict": "pass",
        "visual": "The disabled switch and explanation fit the row.",
        "visual_verdict": "pass"
      },
      "desktop/conflict": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png",
        "simplicity": "Retry is available with the draft retained.",
        "simplicity_verdict": "pass",
        "visual": "The settings group and retry surface both remain in view.",
        "visual_verdict": "pass"
      },
      "phone/off": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-dark.png",
        "simplicity": "One switch exposes the current workspace state.",
        "simplicity_verdict": "pass",
        "visual": "The switch and its explanatory text fit the settings group.",
        "visual_verdict": "pass"
      },
      "phone/read-only": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png",
        "simplicity": "The viewer can read the state and disabled reason.",
        "simplicity_verdict": "pass",
        "visual": "The disabled switch and explanation fit the row.",
        "visual_verdict": "pass"
      },
      "phone/conflict": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-dark.png",
        "simplicity": "Retry is available with the draft retained.",
        "simplicity_verdict": "pass",
        "visual": "The settings group and retry surface both remain in view.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "routes",
    "attempt": 1,
    "revision": "e5c6f26369e421bea11175fc4ca709786b748df6",
    "digest": "3995d1f52e9e104586947682994bb45e982496f27960cc4d24115ab4bab716ae",
    "verdict": "pass",
    "observed": "Cold Home and in-app navigation omitted board data when disabled. The workspace picker and menu stayed reachable on desktop and phone.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/integrated-review.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/auth.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-off-1440x900-light.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-off-390x844-light.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-off-390x844-light.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/desktop-latest.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/merged-units.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/integrated-review.log": "49fa4cfba091560139055fba026e953572f4826c67dfa50dcbbed70c2b9c9f96",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry.log": "cc07dca38d911391ea28413d673de6a28c9a3a1e59693fb78bcd7446768f035d",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry.log": "57f468e20f3fa5fe4e756700b5bb48acc1fb5358c2602bc7b83734ec249c3d0f",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome.log": "1d0013b8ab98407ea590c0d6051ca1695d12d95e3360fb09adac720944fdfb88",
      "/root/.cache/kdev-control/runs/blank-home/follow/auth.log": "77ff270e340c2e590d251c0d63f8228c48af937be945428686c3c8ad736c5b68",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-off-1440x900-light.png": "e8eed46f56c7261d7a0b334d8d5179ecaa3ed4bbeb1b2bccb519b887ca4d5f40",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png": "7081120cef138e7c3b6da747dbc2dcb488ff77b533bbec2211a0c7649d439183",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png": "39dfd4cd6f63911a5e648ed7342027865dc97758b800e3e323265a571c766d03",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-off-390x844-light.png": "942e016683131bce0845b8b9d592c60dd892f35ced224bd720e48a361a918ce5",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png": "64725ec0d8f24ff5d73c71e3572f22bb82d259510f668b36c7669e510b742085",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-off-390x844-light.png": "ab82d1fe9d52d5a31ed832d4749e48333d5b04d502e2ea7eff8901a31ec6bc20",
      "/root/.cache/kdev-control/runs/blank-home/follow/desktop-latest.log": "b08a1cfa57fc720d4a38a1ecdfbbecdcc8c95693ebfe39037e4034fc1351e1a0",
      "/root/.cache/kdev-control/runs/blank-home/follow/merged-units.log": "9cf4bb64d9efb29caab6c7bda0ecce86846495e9f9bc3e5ebf428326e6a27231"
    },
    "review": {
      "desktop/shell": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-off-1440x900-light.png",
        "simplicity": "A single composer starts a chat from Home.",
        "simplicity_verdict": "pass",
        "visual": "The workspace shell leaves room for the heading and input.",
        "visual_verdict": "pass"
      },
      "desktop/picker": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png",
        "simplicity": "The picker offers the alternate enabled workspace.",
        "simplicity_verdict": "pass",
        "visual": "The normal workspace rows remain readable.",
        "visual_verdict": "pass"
      },
      "desktop/menu": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png",
        "simplicity": "Home remains available and Kanban actions disappear.",
        "simplicity_verdict": "pass",
        "visual": "The existing navigation adapts to the available space.",
        "visual_verdict": "pass"
      },
      "phone/shell": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-off-390x844-light.png",
        "simplicity": "A single composer starts a chat from Home.",
        "simplicity_verdict": "pass",
        "visual": "The workspace shell leaves room for the heading and input.",
        "visual_verdict": "pass"
      },
      "phone/picker": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png",
        "simplicity": "The picker offers the alternate enabled workspace.",
        "simplicity_verdict": "pass",
        "visual": "The normal workspace rows remain readable.",
        "visual_verdict": "pass"
      },
      "phone/menu": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-off-390x844-light.png",
        "simplicity": "Home remains available and Kanban actions disappear.",
        "simplicity_verdict": "pass",
        "visual": "The existing navigation adapts to the available space.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "detail",
    "attempt": 1,
    "revision": "c9d3a2b03fd9219d101046e980ac2ddc49da3af0",
    "digest": "709d9ef841c24928e53172b1d548092cfcda73430b5a85a0544f867866bc733e",
    "verdict": "fail",
    "observed": "After the session and URL checks passed, the phone timed out taking the Home screenshot.",
    "resolution": "Repeated the same phone test on the unchanged build.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-detail.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-detail.log": "f3057a9c0ffcb3abbd3b8c48899c5f4ed169654f231463aaaa7f59c52b02f3f3"
    }
  },
  {
    "id": "detail",
    "attempt": 2,
    "revision": "e5c6f26369e421bea11175fc4ca709786b748df6",
    "digest": "3995d1f52e9e104586947682994bb45e982496f27960cc4d24115ab4bab716ae",
    "verdict": "pass",
    "observed": "Both projects confirmed the session response, active chat, task path and session ID after recovery. Returning reached Home and enabling Kanban restored the listing.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/integrated-review.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/auth.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-detail.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-detail2.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-detail/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-detail.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-detail/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-detail/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-detail2/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-detail.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-detail2/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-detail2/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/desktop-latest.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/merged-units.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/integrated-review.log": "49fa4cfba091560139055fba026e953572f4826c67dfa50dcbbed70c2b9c9f96",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry.log": "cc07dca38d911391ea28413d673de6a28c9a3a1e59693fb78bcd7446768f035d",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry.log": "57f468e20f3fa5fe4e756700b5bb48acc1fb5358c2602bc7b83734ec249c3d0f",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome.log": "1d0013b8ab98407ea590c0d6051ca1695d12d95e3360fb09adac720944fdfb88",
      "/root/.cache/kdev-control/runs/blank-home/follow/auth.log": "77ff270e340c2e590d251c0d63f8228c48af937be945428686c3c8ad736c5b68",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-detail.log": "fb71f0060cf6c6f730a44b730407280fa6e74159d54d012434fbf9e0c8d30b81",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-detail2.log": "1aa55ad8536ce19958c3a7a9ee9373d86a9fce5c7827de26a65b633b31fb825a",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-detail/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-detail.png": "e1eedd79774b4ee1c3c7d5336736df963569f4651991f055e1924cc363562f91",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-detail/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png": "8ec5f028736c2c263749f79c61eba83caebe3d935d828f20d2f5364a726d0e49",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-detail/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png": "71fcc398b04873572f2ee693681c40bca2f4035d9e6d952c2a2bee103de6090c",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-detail2/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-detail.png": "7f4d2a2a06dc6b01df02f91a43b77be8f6155a8244fff9ff349d08543b695df5",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-detail2/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png": "f06070eb762dd67b88423bb6e900c66eca174cd59f0ae11d405cc8911d8fdc6b",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-detail2/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png": "e19a750c0e5bdfa05cff112a77b43b0df4fc57cc9689c3311d4a2ab60d136cc6",
      "/root/.cache/kdev-control/runs/blank-home/follow/desktop-latest.log": "b08a1cfa57fc720d4a38a1ecdfbbecdcc8c95693ebfe39037e4034fc1351e1a0",
      "/root/.cache/kdev-control/runs/blank-home/follow/merged-units.log": "9cf4bb64d9efb29caab6c7bda0ecce86846495e9f9bc3e5ebf428326e6a27231"
    },
    "review": {
      "desktop/task": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/chromium-detail/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-detail.png",
        "simplicity": "The direct link opens its authorized session.",
        "simplicity_verdict": "pass",
        "visual": "The existing session layout remains in place.",
        "visual_verdict": "pass"
      },
      "desktop/return": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/chromium-detail/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png",
        "simplicity": "Returning from a session reaches the inline composer.",
        "simplicity_verdict": "pass",
        "visual": "The composer is visible in the workspace shell.",
        "visual_verdict": "pass"
      },
      "desktop/restored": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/chromium-detail/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png",
        "simplicity": "Re-enabling restores saved Threads.",
        "simplicity_verdict": "pass",
        "visual": "The normal Threads navigation and listing remain visible.",
        "visual_verdict": "pass"
      },
      "phone/task": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-detail2/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-detail.png",
        "simplicity": "The direct link opens its authorized session.",
        "simplicity_verdict": "pass",
        "visual": "The existing session layout remains in place.",
        "visual_verdict": "pass"
      },
      "phone/return": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-detail2/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png",
        "simplicity": "Returning from a session reaches the inline composer.",
        "simplicity_verdict": "pass",
        "visual": "The composer is visible in the workspace shell.",
        "visual_verdict": "pass"
      },
      "phone/restored": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-detail2/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png",
        "simplicity": "Re-enabling restores saved Threads.",
        "simplicity_verdict": "pass",
        "visual": "The normal Threads navigation and listing remain visible.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Repeated the phone task-link case on the same build and captured the Home screen."
  },
  {
    "id": "history",
    "attempt": 1,
    "revision": "e5c6f26369e421bea11175fc4ca709786b748df6",
    "digest": "3995d1f52e9e104586947682994bb45e982496f27960cc4d24115ab4bab716ae",
    "verdict": "pass",
    "observed": "Retained chats opened from the existing launcher after a reload on both form factors.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/integrated-review.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/auth.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ka-55a42--Chats-on-Home-after-reload-chromium/quick-chat-history.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome/settings-mobile-workspace--9d02b--Chats-on-Home-after-reload-mobile-chrome/quick-chat-history.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/desktop-latest.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/merged-units.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/integrated-review.log": "49fa4cfba091560139055fba026e953572f4826c67dfa50dcbbed70c2b9c9f96",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry.log": "cc07dca38d911391ea28413d673de6a28c9a3a1e59693fb78bcd7446768f035d",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry.log": "57f468e20f3fa5fe4e756700b5bb48acc1fb5358c2602bc7b83734ec249c3d0f",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome.log": "1d0013b8ab98407ea590c0d6051ca1695d12d95e3360fb09adac720944fdfb88",
      "/root/.cache/kdev-control/runs/blank-home/follow/auth.log": "77ff270e340c2e590d251c0d63f8228c48af937be945428686c3c8ad736c5b68",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ka-55a42--Chats-on-Home-after-reload-chromium/quick-chat-history.png": "47cf482398d984ead92db962d216258880692fdde4852f2df0c665bc0d6f7a77",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome/settings-mobile-workspace--9d02b--Chats-on-Home-after-reload-mobile-chrome/quick-chat-history.png": "edf2f0aa3fd851cb90b753b7d2e146da11245aad77ca54a2a552cf0dc7d82984",
      "/root/.cache/kdev-control/runs/blank-home/follow/desktop-latest.log": "b08a1cfa57fc720d4a38a1ecdfbbecdcc8c95693ebfe39037e4034fc1351e1a0",
      "/root/.cache/kdev-control/runs/blank-home/follow/merged-units.log": "9cf4bb64d9efb29caab6c7bda0ecce86846495e9f9bc3e5ebf428326e6a27231"
    },
    "review": {
      "desktop/history": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ka-55a42--Chats-on-Home-after-reload-chromium/quick-chat-history.png",
        "simplicity": "The existing launcher keeps older conversations reachable.",
        "simplicity_verdict": "pass",
        "visual": "Retained conversations appear inside Quick Chat.",
        "visual_verdict": "pass"
      },
      "phone/history": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome/settings-mobile-workspace--9d02b--Chats-on-Home-after-reload-mobile-chrome/quick-chat-history.png",
        "simplicity": "The existing launcher keeps older conversations reachable.",
        "simplicity_verdict": "pass",
        "visual": "Retained conversations appear inside Quick Chat.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "save",
    "attempt": 2,
    "revision": "79bec384b4078507dae47d2bd82c4fc5ddb4ef76",
    "digest": "22d8726b32b25c168b68658257cfc860e3d631ed87f0868908fcb2d1e0d569b3",
    "verdict": "pass",
    "observed": "Both projects saved the workspace preference and recovered from a conflict. An independent viewer read the value and could not change it.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/direct/unit.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-dark.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-dark.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/direct/unit.log": "4e6073823239f90d2160e5cac4c071ec7baa37f66e49eaf4e4403f804bf93aa4",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium.log": "2a40045af97cea35d45688b3b9cf5da7428a79b03b33c35b335c765df8c7a97f",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome.log": "619fc4aaae981631fe09202a34967959415e96c46281a764a4ed5ba8bc7acdbc",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth.log": "4a10d288a778e7d105e107a0e523ec8d937f0856081d08ac92fd184d83affe11",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png": "f40270adab1772eefa45ab48553b84e81e3446b7bc53c26708f8c354190cf294",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png": "6531bd8d47d531cb9a3ef308fed8f2f95bdb317c698c4b6b9f5036df7724f44f",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png": "10a3dae6c1b9a034d5b66f0612b5ac0e125b0e8456ab576ea1308ab37b005ed4",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-dark.png": "a21090b51b9e46b42ab83aa27bae81212a500d12df96ea835c4dae4cc4111c4c",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png": "e60e3da4fd79593f0ac79ff1cec0a0e22d1e41beac9857fd549483b5861c5147",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-dark.png": "f4d2344c8679d3383fb6b5d64ce4768c8b9077b163afca7caf8e2cc5973a408c"
    },
    "review": {
      "desktop/off": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png",
        "simplicity": "One switch exposes the current workspace state.",
        "simplicity_verdict": "pass",
        "visual": "The switch and its explanatory text fit the settings group.",
        "visual_verdict": "pass"
      },
      "desktop/read-only": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png",
        "simplicity": "The viewer can read the state and disabled reason.",
        "simplicity_verdict": "pass",
        "visual": "The disabled switch and explanation fit the row.",
        "visual_verdict": "pass"
      },
      "desktop/conflict": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png",
        "simplicity": "Retry is available with the draft retained.",
        "simplicity_verdict": "pass",
        "visual": "The settings group and retry surface both remain in view.",
        "visual_verdict": "pass"
      },
      "phone/off": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-dark.png",
        "simplicity": "One switch exposes the current workspace state.",
        "simplicity_verdict": "pass",
        "visual": "The switch and its explanatory text fit the settings group.",
        "visual_verdict": "pass"
      },
      "phone/read-only": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png",
        "simplicity": "The viewer can read the state and disabled reason.",
        "simplicity_verdict": "pass",
        "visual": "The disabled switch and explanation fit the row.",
        "visual_verdict": "pass"
      },
      "phone/conflict": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-dark.png",
        "simplicity": "Retry is available with the draft retained.",
        "simplicity_verdict": "pass",
        "visual": "The settings group and retry surface both remain in view.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Rechecked after integrating the Kanban fixes and submitting Home messages with creation."
  },
  {
    "id": "routes",
    "attempt": 2,
    "revision": "79bec384b4078507dae47d2bd82c4fc5ddb4ef76",
    "digest": "22d8726b32b25c168b68658257cfc860e3d631ed87f0868908fcb2d1e0d569b3",
    "verdict": "pass",
    "observed": "Cold Home and in-app navigation omitted board data when disabled. The workspace picker and menu stayed reachable on desktop and phone.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/direct/unit.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-off-1440x900-light.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-off-390x844-light.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-off-390x844-light.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/direct/unit.log": "4e6073823239f90d2160e5cac4c071ec7baa37f66e49eaf4e4403f804bf93aa4",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium.log": "2a40045af97cea35d45688b3b9cf5da7428a79b03b33c35b335c765df8c7a97f",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome.log": "619fc4aaae981631fe09202a34967959415e96c46281a764a4ed5ba8bc7acdbc",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth.log": "4a10d288a778e7d105e107a0e523ec8d937f0856081d08ac92fd184d83affe11",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-off-1440x900-light.png": "e8eed46f56c7261d7a0b334d8d5179ecaa3ed4bbeb1b2bccb519b887ca4d5f40",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png": "12f56c307674e2b92b23b72adcc88984743613a1c87e15d0e4ec16843911cb6a",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png": "39dfd4cd6f63911a5e648ed7342027865dc97758b800e3e323265a571c766d03",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-off-390x844-light.png": "017a0207072b65553ac4f0767e3ccee773030f1ea481cecc42692ed9df150736",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png": "64725ec0d8f24ff5d73c71e3572f22bb82d259510f668b36c7669e510b742085",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-off-390x844-light.png": "ab82d1fe9d52d5a31ed832d4749e48333d5b04d502e2ea7eff8901a31ec6bc20"
    },
    "review": {
      "desktop/shell": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-off-1440x900-light.png",
        "simplicity": "A single composer starts a chat from Home.",
        "simplicity_verdict": "pass",
        "visual": "The workspace shell leaves room for the heading and input.",
        "visual_verdict": "pass"
      },
      "desktop/picker": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png",
        "simplicity": "The picker offers the alternate enabled workspace.",
        "simplicity_verdict": "pass",
        "visual": "The normal workspace rows remain readable.",
        "visual_verdict": "pass"
      },
      "desktop/menu": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png",
        "simplicity": "Home remains available and Kanban actions disappear.",
        "simplicity_verdict": "pass",
        "visual": "The existing navigation adapts to the available space.",
        "visual_verdict": "pass"
      },
      "phone/shell": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-off-390x844-light.png",
        "simplicity": "A single composer starts a chat from Home.",
        "simplicity_verdict": "pass",
        "visual": "The workspace shell leaves room for the heading and input.",
        "visual_verdict": "pass"
      },
      "phone/picker": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png",
        "simplicity": "The picker offers the alternate enabled workspace.",
        "simplicity_verdict": "pass",
        "visual": "The normal workspace rows remain readable.",
        "visual_verdict": "pass"
      },
      "phone/menu": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-off-390x844-light.png",
        "simplicity": "Home remains available and Kanban actions disappear.",
        "simplicity_verdict": "pass",
        "visual": "The existing navigation adapts to the available space.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Rechecked after integrating the Kanban fixes and submitting Home messages with creation."
  },
  {
    "id": "detail",
    "attempt": 3,
    "revision": "79bec384b4078507dae47d2bd82c4fc5ddb4ef76",
    "digest": "22d8726b32b25c168b68658257cfc860e3d631ed87f0868908fcb2d1e0d569b3",
    "verdict": "fail",
    "resolution": "Check the editor after both returns and move the capture to the return after archival.",
    "observed": "After task recovery and the return to Home, the phone timed out capturing task-return.png.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome.log": "619fc4aaae981631fe09202a34967959415e96c46281a764a4ed5ba8bc7acdbc"
    }
  },
  {
    "id": "detail",
    "attempt": 4,
    "revision": "79bec384b4078507dae47d2bd82c4fc5ddb4ef76",
    "digest": "22d8726b32b25c168b68658257cfc860e3d631ed87f0868908fcb2d1e0d569b3",
    "verdict": "pass",
    "observed": "Both projects confirmed the session response, active chat, task path and session ID after recovery. Returning reached Home and enabling Kanban restored the listing.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/direct/unit.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/detail.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/detail-mobile-chrome.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/detail-chromium.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-mobile-chrome.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-chromium.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-chromium/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-detail.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-chromium/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-chromium/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-mobile-chrome/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-detail.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-mobile-chrome/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-mobile-chrome/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/direct/unit.log": "4e6073823239f90d2160e5cac4c071ec7baa37f66e49eaf4e4403f804bf93aa4",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium.log": "2a40045af97cea35d45688b3b9cf5da7428a79b03b33c35b335c765df8c7a97f",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome.log": "619fc4aaae981631fe09202a34967959415e96c46281a764a4ed5ba8bc7acdbc",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth.log": "4a10d288a778e7d105e107a0e523ec8d937f0856081d08ac92fd184d83affe11",
      "/root/.cache/kdev-control/runs/blank-home/direct/detail.log": "050d438a98310794df3c3784afc706cd7724f45ae0d4417d8d0afeb7bf44124e",
      "/root/.cache/kdev-control/runs/blank-home/direct/detail-mobile-chrome.log": "3f0747eafc05733274faee4fb70904c1c7586e893deeddf906f3220061930250",
      "/root/.cache/kdev-control/runs/blank-home/direct/detail-chromium.log": "d00b8cf68219864b84c4a2d79d750b1833de5bfae0b886001dfc5d99dee10f96",
      "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-mobile-chrome.log": "1c0b2334df986eac650eb62039650645eb156251467ff4aec7cfbeca5cffbfa8",
      "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-chromium.log": "3c1e2447cacff45e29344aecce9f5cdede201a3aa896adb07c44b16b3db9bb71",
      "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-chromium/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-detail.png": "301c948b10af4d2f4033417a2095f3a6bb728e02f56bfba879227281a6965d91",
      "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-chromium/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png": "8ec5f028736c2c263749f79c61eba83caebe3d935d828f20d2f5364a726d0e49",
      "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-chromium/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png": "71fcc398b04873572f2ee693681c40bca2f4035d9e6d952c2a2bee103de6090c",
      "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-mobile-chrome/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-detail.png": "7f4d2a2a06dc6b01df02f91a43b77be8f6155a8244fff9ff349d08543b695df5",
      "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-mobile-chrome/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png": "f06070eb762dd67b88423bb6e900c66eca174cd59f0ae11d405cc8911d8fdc6b",
      "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-mobile-chrome/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png": "e19a750c0e5bdfa05cff112a77b43b0df4fc57cc9689c3311d4a2ab60d136cc6"
    },
    "review": {
      "desktop/task": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-chromium/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-detail.png",
        "simplicity": "The direct link opens its authorized session.",
        "simplicity_verdict": "pass",
        "visual": "The existing session layout remains in place.",
        "visual_verdict": "pass"
      },
      "desktop/return": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-chromium/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png",
        "simplicity": "Returning from a session reaches the inline composer.",
        "simplicity_verdict": "pass",
        "visual": "The composer is visible in the workspace shell.",
        "visual_verdict": "pass"
      },
      "desktop/restored": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-chromium/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png",
        "simplicity": "Re-enabling restores saved Threads.",
        "simplicity_verdict": "pass",
        "visual": "The normal Threads navigation and listing remain visible.",
        "visual_verdict": "pass"
      },
      "phone/task": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-mobile-chrome/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-detail.png",
        "simplicity": "The direct link opens its authorized session.",
        "simplicity_verdict": "pass",
        "visual": "The existing session layout remains in place.",
        "visual_verdict": "pass"
      },
      "phone/return": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-mobile-chrome/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png",
        "simplicity": "Returning from a session reaches the inline composer.",
        "simplicity_verdict": "pass",
        "visual": "The composer is visible in the workspace shell.",
        "visual_verdict": "pass"
      },
      "phone/restored": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/after-archive-mobile-chrome/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png",
        "simplicity": "Re-enabling restores saved Threads.",
        "simplicity_verdict": "pass",
        "visual": "The normal Threads navigation and listing remain visible.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "The recovery document also stalled a desktop screenshot. Checked the editor on both returns and captured Home after archiving. Both projects passed twice without retries."
  },
  {
    "id": "history",
    "attempt": 2,
    "revision": "79bec384b4078507dae47d2bd82c4fc5ddb4ef76",
    "digest": "22d8726b32b25c168b68658257cfc860e3d631ed87f0868908fcb2d1e0d569b3",
    "verdict": "pass",
    "observed": "Retained chats opened from the existing launcher after a reload on both form factors.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/direct/unit.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ka-55a42--Chats-on-Home-after-reload-chromium/quick-chat-history.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--9d02b--Chats-on-Home-after-reload-mobile-chrome/quick-chat-history.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/direct/unit.log": "4e6073823239f90d2160e5cac4c071ec7baa37f66e49eaf4e4403f804bf93aa4",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium.log": "2a40045af97cea35d45688b3b9cf5da7428a79b03b33c35b335c765df8c7a97f",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome.log": "619fc4aaae981631fe09202a34967959415e96c46281a764a4ed5ba8bc7acdbc",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth.log": "4a10d288a778e7d105e107a0e523ec8d937f0856081d08ac92fd184d83affe11",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ka-55a42--Chats-on-Home-after-reload-chromium/quick-chat-history.png": "47cf482398d984ead92db962d216258880692fdde4852f2df0c665bc0d6f7a77",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--9d02b--Chats-on-Home-after-reload-mobile-chrome/quick-chat-history.png": "0648ad73c1c5bd8c4d6611d6ef304bd796d6f1d564cfa151c4033b42a22a6119"
    },
    "review": {
      "desktop/history": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ka-55a42--Chats-on-Home-after-reload-chromium/quick-chat-history.png",
        "simplicity": "The existing launcher keeps older conversations reachable.",
        "simplicity_verdict": "pass",
        "visual": "Retained conversations appear inside Quick Chat.",
        "visual_verdict": "pass"
      },
      "phone/history": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--9d02b--Chats-on-Home-after-reload-mobile-chrome/quick-chat-history.png",
        "simplicity": "The existing launcher keeps older conversations reachable.",
        "simplicity_verdict": "pass",
        "visual": "Retained conversations appear inside Quick Chat.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Rechecked after integrating the Kanban fixes and submitting Home messages with creation."
  }
]
```

## Earlier Home verification

```json
[
  {
    "id": "save",
    "attempt": 1,
    "revision": "8ccb6f31de02dafce71d9310fbd3f3692ae98cba",
    "digest": "b73a6afc8595c95cea16375f1d5f388d6bb94552ea36f98c2d82e7ad70f536bd",
    "verdict": "pass",
    "observed": "The single outer border highlights Kanban changes during the unsaved, saving and error states. The owner retry persisted the draft and the viewer remained read-only.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-highlight-review.md"
    ],
    "review": {
      "desktop/off": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png",
        "simplicity": "The switch reads Off.",
        "simplicity_verdict": "pass",
        "visual": "The switch reads Off.",
        "visual_verdict": "pass"
      },
      "desktop/read-only": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/auth-attempt14/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png",
        "simplicity": "The viewer can read the disabled switch.",
        "simplicity_verdict": "pass",
        "visual": "The viewer can read the disabled switch.",
        "visual_verdict": "pass"
      },
      "desktop/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png",
        "simplicity": "One card border and a visible retry bar.",
        "simplicity_verdict": "pass",
        "visual": "One card border and a visible retry bar.",
        "visual_verdict": "pass"
      },
      "phone/off": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-dark.png",
        "simplicity": "The switch reads Off.",
        "simplicity_verdict": "pass",
        "visual": "The switch reads Off.",
        "visual_verdict": "pass"
      },
      "phone/read-only": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/auth-attempt14/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png",
        "simplicity": "The viewer can read the disabled switch.",
        "simplicity_verdict": "pass",
        "visual": "The viewer can read the disabled switch.",
        "visual_verdict": "pass"
      },
      "phone/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-dark.png",
        "simplicity": "One card border and a visible retry bar.",
        "simplicity_verdict": "pass",
        "visual": "One card border and a visible retry bar.",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-highlight-review.md": "de5446b2636836f81cadcd6f2075eb393cedabc8f1dc935bbb7951eb7a41d940",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png": "d898865768741f0f6ba5118f56d46f4ec3ede8621e624b41f18b184ca0116e32",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/auth-attempt14/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png": "a7d2e1e327582a7abd0d8b7d4c64340d8f23ff33687dca9d19d3235809b919d8",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png": "689f603aae8719514801fdb9bb7d88428481e4aae4ef11743db42dcd1bf2f71a",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-dark.png": "a21090b51b9e46b42ab83aa27bae81212a500d12df96ea835c4dae4cc4111c4c",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/auth-attempt14/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png": "e60e3da4fd79593f0ac79ff1cec0a0e22d1e41beac9857fd549483b5861c5147",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-dark.png": "3395c6b5b29629555755214ac0032ebbb72240a06345c9aea05396aa688b77da"
    }
  },
  {
    "id": "routes",
    "attempt": 1,
    "revision": "8ccb6f31de02dafce71d9310fbd3f3692ae98cba",
    "digest": "b73a6afc8595c95cea16375f1d5f388d6bb94552ea36f98c2d82e7ad70f536bd",
    "verdict": "pass",
    "observed": "The desktop and phone journeys preserved scoped Home, eligible navigation, workspace picking and both listing boot guards.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-highlight-review.md"
    ],
    "review": {
      "desktop/shell": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-off-1440x900-light.png",
        "simplicity": "Home keeps its single chat action.",
        "simplicity_verdict": "pass",
        "visual": "Home keeps its single chat action.",
        "visual_verdict": "pass"
      },
      "desktop/picker": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png",
        "simplicity": "The picker switches between allowed workspaces.",
        "simplicity_verdict": "pass",
        "visual": "The picker switches between allowed workspaces.",
        "visual_verdict": "pass"
      },
      "desktop/menu": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png",
        "simplicity": "Core Home and settings remain reachable.",
        "simplicity_verdict": "pass",
        "visual": "Core Home and settings remain reachable.",
        "visual_verdict": "pass"
      },
      "phone/shell": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-off-390x844-dark.png",
        "simplicity": "Home keeps its single chat action.",
        "simplicity_verdict": "pass",
        "visual": "Home keeps its single chat action.",
        "visual_verdict": "pass"
      },
      "phone/picker": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png",
        "simplicity": "The picker switches between allowed workspaces.",
        "simplicity_verdict": "pass",
        "visual": "The picker switches between allowed workspaces.",
        "visual_verdict": "pass"
      },
      "phone/menu": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-off-390x844-dark.png",
        "simplicity": "Core Home and settings remain reachable.",
        "simplicity_verdict": "pass",
        "visual": "Core Home and settings remain reachable.",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-highlight-review.md": "de5446b2636836f81cadcd6f2075eb393cedabc8f1dc935bbb7951eb7a41d940",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-off-1440x900-light.png": "15a1ce7d8c4e12856ac1e3852fc6cabf16a0017e2642cbcc7a77a10cf8eb6595",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png": "d4aa7181c59fddfce1f76703e994f035416ad2e117323b8316820d87b13e68fa",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png": "230d7e9c7b2e9be1e4dbf21af4701c4dc4a8a60a042be4b14d7263c3ccb1c02f",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-off-390x844-dark.png": "cdc5a739b0b1133cd9c3811cbbaf2d740dea3ed72695d34c87b21898610bd66c",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png": "ca34e591045545291c457af81864821cac451807c9ddcd2d04b92b78dc2b7c19",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-off-390x844-dark.png": "595a741905c4f45b5e6046b608919351cb8aadff7a40e6dc51598bda7c8b253a"
    }
  },
  {
    "id": "detail",
    "attempt": 1,
    "revision": "8ccb6f31de02dafce71d9310fbd3f3692ae98cba",
    "digest": "b73a6afc8595c95cea16375f1d5f388d6bb94552ea36f98c2d82e7ad70f536bd",
    "verdict": "pass",
    "observed": "The direct task, recovery and return journeys passed. Both browsers read the plugin creation context and created an authorized task while Kanban was off.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-highlight-review.md"
    ],
    "review": {
      "desktop/task": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/task-off-1440x900-light.png",
        "simplicity": "The direct task shows its Home affordance.",
        "simplicity_verdict": "pass",
        "visual": "The direct task shows its Home affordance.",
        "visual_verdict": "pass"
      },
      "desktop/return": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png",
        "simplicity": "Task return reaches the scoped Home.",
        "simplicity_verdict": "pass",
        "visual": "Task return reaches the scoped Home.",
        "visual_verdict": "pass"
      },
      "desktop/restored": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png",
        "simplicity": "Re-enabling restores saved Threads.",
        "simplicity_verdict": "pass",
        "visual": "Re-enabling restores saved Threads.",
        "visual_verdict": "pass"
      },
      "phone/task": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/task-off-390x844-dark.png",
        "simplicity": "The direct task shows its Home affordance.",
        "simplicity_verdict": "pass",
        "visual": "The direct task shows its Home affordance.",
        "visual_verdict": "pass"
      },
      "phone/return": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png",
        "simplicity": "Task return reaches the scoped Home.",
        "simplicity_verdict": "pass",
        "visual": "Task return reaches the scoped Home.",
        "visual_verdict": "pass"
      },
      "phone/restored": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png",
        "simplicity": "Re-enabling restores saved Threads.",
        "simplicity_verdict": "pass",
        "visual": "Re-enabling restores saved Threads.",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-highlight-review.md": "de5446b2636836f81cadcd6f2075eb393cedabc8f1dc935bbb7951eb7a41d940",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/task-off-1440x900-light.png": "14ae79660e7ae365d46d760138dab1fa300ebf715770cb0665d99ff68b4d3a1c",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png": "84f49d207aca5fdc230530b12b1771d61f6aa23013d5538e5f4933531771128f",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png": "1250fb56b9b5743a2756f77812632a1c7dd2bf4e7f93c15310fab29b49e24e8e",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/task-off-390x844-dark.png": "f4984c0e94fd4178d8d8b4b97c46e1ce964d1b5912753a44fbb4d1281c8ef2bf",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png": "dbe8189cf6179f64794d64338e1110d3344d1dfbc8747021b8f53c7136fd2911",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png": "88a94bd4dd1a3cb725be4418de5a2b7c1dde723fe6b55a7d555bc31f922e2e84"
    }
  },
  {
    "id": "history",
    "attempt": 1,
    "revision": "8ccb6f31de02dafce71d9310fbd3f3692ae98cba",
    "digest": "b73a6afc8595c95cea16375f1d5f388d6bb94552ea36f98c2d82e7ad70f536bd",
    "verdict": "pass",
    "observed": "The mobile and desktop launchers reopened the original Quick Chats and their retained messages.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-highlight-review.md"
    ],
    "review": {
      "desktop/history": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-0ad62-n-interim-Home-after-reload-chromium/quick-chat-history.png",
        "simplicity": "The existing sessions appear in the launcher.",
        "simplicity_verdict": "pass",
        "visual": "The existing sessions appear in the launcher.",
        "visual_verdict": "pass"
      },
      "phone/history": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--ac45f-n-interim-Home-after-reload-mobile-chrome/quick-chat-history.png",
        "simplicity": "The existing sessions appear in the launcher.",
        "simplicity_verdict": "pass",
        "visual": "The existing sessions appear in the launcher.",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-highlight-review.md": "de5446b2636836f81cadcd6f2075eb393cedabc8f1dc935bbb7951eb7a41d940",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-0ad62-n-interim-Home-after-reload-chromium/quick-chat-history.png": "64370a1f8d36df7d9ed550fbfda0eef0aa9009b06aad684fbbd2b427d06210c0",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--ac45f-n-interim-Home-after-reload-mobile-chrome/quick-chat-history.png": "edf2f0aa3fd851cb90b753b7d2e146da11245aad77ca54a2a552cf0dc7d82984"
    }
  },
  {
    "id": "save",
    "attempt": 2,
    "revision": "2866b2b03be81f8851128fae76ca09159c54e3f0",
    "digest": "84a0d05455c37ad9e57cc3e63d19ca4066396d0681e35bfa51fe2e21f2e0102b",
    "verdict": "pass",
    "observed": "Authorized changes persisted and the viewer remained read-only. Save conflict recovery passed.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md": "315d338ee07efefaf4c281ed829aefcf6a6c56891c0da9098c71b53130dd65c1",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png": "d898865768741f0f6ba5118f56d46f4ec3ede8621e624b41f18b184ca0116e32",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png": "6531bd8d47d531cb9a3ef308fed8f2f95bdb317c698c4b6b9f5036df7724f44f",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png": "689f603aae8719514801fdb9bb7d88428481e4aae4ef11743db42dcd1bf2f71a",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-dark.png": "a21090b51b9e46b42ab83aa27bae81212a500d12df96ea835c4dae4cc4111c4c",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png": "e60e3da4fd79593f0ac79ff1cec0a0e22d1e41beac9857fd549483b5861c5147",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-dark.png": "f4d2344c8679d3383fb6b5d64ce4768c8b9077b163afca7caf8e2cc5973a408c"
    },
    "review": {
      "desktop/off": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png",
        "simplicity": "The switch reads Off.",
        "simplicity_verdict": "pass",
        "visual": "The switch reads Off.",
        "visual_verdict": "pass"
      },
      "desktop/read-only": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png",
        "simplicity": "The viewer can read the disabled switch.",
        "simplicity_verdict": "pass",
        "visual": "The viewer can read the disabled switch.",
        "visual_verdict": "pass"
      },
      "desktop/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png",
        "simplicity": "One card border and a visible retry bar.",
        "simplicity_verdict": "pass",
        "visual": "One card border and a visible retry bar.",
        "visual_verdict": "pass"
      },
      "phone/off": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-dark.png",
        "simplicity": "The switch reads Off.",
        "simplicity_verdict": "pass",
        "visual": "The switch reads Off.",
        "visual_verdict": "pass"
      },
      "phone/read-only": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png",
        "simplicity": "The viewer can read the disabled switch.",
        "simplicity_verdict": "pass",
        "visual": "The viewer can read the disabled switch.",
        "visual_verdict": "pass"
      },
      "phone/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-dark.png",
        "simplicity": "One card border and a visible retry bar.",
        "simplicity_verdict": "pass",
        "visual": "One card border and a visible retry bar.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Replayed the affected journeys and focused checks after the plugin and sidebar review."
  },
  {
    "id": "routes",
    "attempt": 2,
    "revision": "2866b2b03be81f8851128fae76ca09159c54e3f0",
    "digest": "84a0d05455c37ad9e57cc3e63d19ca4066396d0681e35bfa51fe2e21f2e0102b",
    "verdict": "pass",
    "observed": "The custom layout showed pinned actions once. The workspace picker, palette and phone navigation remained usable.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md": "315d338ee07efefaf4c281ed829aefcf6a6c56891c0da9098c71b53130dd65c1",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-off-1440x900-light.png": "15a1ce7d8c4e12856ac1e3852fc6cabf16a0017e2642cbcc7a77a10cf8eb6595",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png": "523ec0f502ffdc240e3fb384312e578c1242b1f4a40d82bc4236337f1491167d",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png": "230d7e9c7b2e9be1e4dbf21af4701c4dc4a8a60a042be4b14d7263c3ccb1c02f",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-off-390x844-dark.png": "cdc5a739b0b1133cd9c3811cbbaf2d740dea3ed72695d34c87b21898610bd66c",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png": "ca34e591045545291c457af81864821cac451807c9ddcd2d04b92b78dc2b7c19",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-off-390x844-dark.png": "595a741905c4f45b5e6046b608919351cb8aadff7a40e6dc51598bda7c8b253a"
    },
    "review": {
      "desktop/shell": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-off-1440x900-light.png",
        "simplicity": "Home keeps its single chat action.",
        "simplicity_verdict": "pass",
        "visual": "Home keeps its single chat action.",
        "visual_verdict": "pass"
      },
      "desktop/picker": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png",
        "simplicity": "The picker switches between allowed workspaces.",
        "simplicity_verdict": "pass",
        "visual": "The picker switches between allowed workspaces.",
        "visual_verdict": "pass"
      },
      "desktop/menu": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png",
        "simplicity": "Core Home and settings remain reachable.",
        "simplicity_verdict": "pass",
        "visual": "Core Home and settings remain reachable.",
        "visual_verdict": "pass"
      },
      "phone/shell": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-off-390x844-dark.png",
        "simplicity": "Home keeps its single chat action.",
        "simplicity_verdict": "pass",
        "visual": "Home keeps its single chat action.",
        "visual_verdict": "pass"
      },
      "phone/picker": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png",
        "simplicity": "The picker switches between allowed workspaces.",
        "simplicity_verdict": "pass",
        "visual": "The picker switches between allowed workspaces.",
        "visual_verdict": "pass"
      },
      "phone/menu": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-off-390x844-dark.png",
        "simplicity": "Core Home and settings remain reachable.",
        "simplicity_verdict": "pass",
        "visual": "Core Home and settings remain reachable.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Replayed the affected journeys and focused checks after the plugin and sidebar review."
  },
  {
    "id": "detail",
    "attempt": 2,
    "revision": "125521796f54454f65ddaaf028b8184ff63f9f11",
    "digest": "1c0a57ff765435270dc138ec7da3202e30bf9a452165804573e1b94bb40436a7",
    "verdict": "fail",
    "observed": "Chromium timed out waiting for the workflow steps request before leaving Home.",
    "resolution": "Moved the shared loader above the listing gate that renders disabled Home.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md": "315d338ee07efefaf4c281ed829aefcf6a6c56891c0da9098c71b53130dd65c1"
    }
  },
  {
    "id": "detail",
    "attempt": 3,
    "revision": "766d3dc0375ff679519497ea7f3e8ab4e72e321e",
    "digest": "721642b9eba53e58e37db07b4ab4745f069eb06977d27846a461025e04b79fee",
    "verdict": "fail",
    "observed": "Phone recovery reached the expected URL but the predicate matcher timed out. The same symptom occurred in the desktop trace.",
    "resolution": "Wait for the successful retry and rendered chat, then assert both URL fields directly.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md": "315d338ee07efefaf4c281ed829aefcf6a6c56891c0da9098c71b53130dd65c1"
    }
  },
  {
    "id": "detail",
    "attempt": 4,
    "revision": "2866b2b03be81f8851128fae76ca09159c54e3f0",
    "digest": "84a0d05455c37ad9e57cc3e63d19ca4066396d0681e35bfa51fe2e21f2e0102b",
    "verdict": "pass",
    "observed": "Direct links, recovery and return passed. The shell loaded workflow steps before navigation to the plugin, which created and reloaded a task.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md": "315d338ee07efefaf4c281ed829aefcf6a6c56891c0da9098c71b53130dd65c1",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/task-off-1440x900-light.png": "81eb19b478d2e2b74217e4f4b632592fd451cc4b429bd2439dbb91cde94a63c1",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png": "84f49d207aca5fdc230530b12b1771d61f6aa23013d5538e5f4933531771128f",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png": "ec1857d50511a7ce2da95c07090b88ec95cf897e2e055c57c615416ce79cc829",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/task-off-390x844-dark.png": "ee5528c00dff0782eefd170d697ad759668ae68da0f57d19f57919e9b37e7a83",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png": "dbe8189cf6179f64794d64338e1110d3344d1dfbc8747021b8f53c7136fd2911",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png": "88a94bd4dd1a3cb725be4418de5a2b7c1dde723fe6b55a7d555bc31f922e2e84"
    },
    "review": {
      "desktop/task": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/task-off-1440x900-light.png",
        "simplicity": "The direct task shows its Home affordance.",
        "simplicity_verdict": "pass",
        "visual": "The direct task shows its Home affordance.",
        "visual_verdict": "pass"
      },
      "desktop/return": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png",
        "simplicity": "Task return reaches the scoped Home.",
        "simplicity_verdict": "pass",
        "visual": "Task return reaches the scoped Home.",
        "visual_verdict": "pass"
      },
      "desktop/restored": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png",
        "simplicity": "Re-enabling restores saved Threads.",
        "simplicity_verdict": "pass",
        "visual": "Re-enabling restores saved Threads.",
        "visual_verdict": "pass"
      },
      "phone/task": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/task-off-390x844-dark.png",
        "simplicity": "The direct task shows its Home affordance.",
        "simplicity_verdict": "pass",
        "visual": "The direct task shows its Home affordance.",
        "visual_verdict": "pass"
      },
      "phone/return": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png",
        "simplicity": "Task return reaches the scoped Home.",
        "simplicity_verdict": "pass",
        "visual": "Task return reaches the scoped Home.",
        "visual_verdict": "pass"
      },
      "phone/restored": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png",
        "simplicity": "Re-enabling restores saved Threads.",
        "simplicity_verdict": "pass",
        "visual": "Re-enabling restores saved Threads.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Replayed the affected journeys and focused checks after the plugin and sidebar review."
  },
  {
    "id": "history",
    "attempt": 2,
    "revision": "2866b2b03be81f8851128fae76ca09159c54e3f0",
    "digest": "84a0d05455c37ad9e57cc3e63d19ca4066396d0681e35bfa51fe2e21f2e0102b",
    "verdict": "pass",
    "observed": "Existing Quick Chats reopened with saved messages on both viewports.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md": "315d338ee07efefaf4c281ed829aefcf6a6c56891c0da9098c71b53130dd65c1",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-0ad62-n-interim-Home-after-reload-chromium/quick-chat-history.png": "5f2aac08b5970356d6bd58074383403bada8776428c37bb74e4f2e6ce5d1a34c",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--ac45f-n-interim-Home-after-reload-mobile-chrome/quick-chat-history.png": "94e5b4a45715ea50f9d99adb802127ffefb4cfd873f1e1ed48e32c35e1380fe8"
    },
    "review": {
      "desktop/history": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-0ad62-n-interim-Home-after-reload-chromium/quick-chat-history.png",
        "simplicity": "The existing sessions appear in the launcher.",
        "simplicity_verdict": "pass",
        "visual": "The existing sessions appear in the launcher.",
        "visual_verdict": "pass"
      },
      "phone/history": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--ac45f-n-interim-Home-after-reload-mobile-chrome/quick-chat-history.png",
        "simplicity": "The existing sessions appear in the launcher.",
        "simplicity_verdict": "pass",
        "visual": "The existing sessions appear in the launcher.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Replayed the affected journeys and focused checks after the plugin and sidebar review."
  },
  {
    "id": "save",
    "attempt": 3,
    "revision": "a530fd82de9e5d43a5b94c493395d20cb115991d",
    "digest": "1bf7fa1725f64afd3e982f0abb592e1af411a6ab40ca8397516a0fac355fd2c9",
    "verdict": "pass",
    "observed": "Both projects saved the workspace preference and recovered from a conflict. An independent viewer read the value and could not change it.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/unit4.log",
      "/root/.cache/kdev-control/runs/blank-home/settings-final.log",
      "docs/plans/workspace-apps/evidence/task-02-highlight-review.md",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/auth.log",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-dark.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-dark.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/unit4.log": "0fd30245bfdd446e40d378603fd2cbac2ba695bd614ea98bbe5c21d43e9197ee",
      "/root/.cache/kdev-control/runs/blank-home/settings-final.log": "595e665a6d32b6c80a73581fc90612759ec282ef4c4ddf5c6f8b90feb1990691",
      "docs/plans/workspace-apps/evidence/task-02-highlight-review.md": "de5446b2636836f81cadcd6f2075eb393cedabc8f1dc935bbb7951eb7a41d940",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium.log": "84db6643095fc5adf630ff8bcbd8476a7939601f2f500234aee30c7386ca4f4a",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome.log": "828e28e08237ea69dd8d5944e00a3160c6e8fc8b49c19f5ae9d16ce744874bbc",
      "/root/.cache/kdev-control/runs/blank-home/check4/auth.log": "311f2b9686c67e4bdae074a579bf7b719662899d05d28fb40d30cf9559c8ce75",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png": "d898865768741f0f6ba5118f56d46f4ec3ede8621e624b41f18b184ca0116e32",
      "/root/.cache/kdev-control/runs/blank-home/check4/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png": "a7d2e1e327582a7abd0d8b7d4c64340d8f23ff33687dca9d19d3235809b919d8",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png": "689f603aae8719514801fdb9bb7d88428481e4aae4ef11743db42dcd1bf2f71a",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-dark.png": "a21090b51b9e46b42ab83aa27bae81212a500d12df96ea835c4dae4cc4111c4c",
      "/root/.cache/kdev-control/runs/blank-home/check4/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png": "e60e3da4fd79593f0ac79ff1cec0a0e22d1e41beac9857fd549483b5861c5147",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-dark.png": "3395c6b5b29629555755214ac0032ebbb72240a06345c9aea05396aa688b77da"
    },
    "resolution": "Rechecked on the integrated Home branch after the shared route, tests and documentation changed.",
    "review": {
      "desktop/off": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png",
        "simplicity": "One switch exposes the current workspace state.",
        "simplicity_verdict": "pass",
        "visual": "The switch and its explanatory text fit the settings group.",
        "visual_verdict": "pass"
      },
      "desktop/read-only": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png",
        "simplicity": "The viewer can read the state and disabled reason.",
        "simplicity_verdict": "pass",
        "visual": "The disabled switch and explanation fit the row.",
        "visual_verdict": "pass"
      },
      "desktop/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png",
        "simplicity": "Retry is available with the draft retained.",
        "simplicity_verdict": "pass",
        "visual": "The settings group and retry surface both remain in view.",
        "visual_verdict": "pass"
      },
      "phone/off": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-dark.png",
        "simplicity": "One switch exposes the current workspace state.",
        "simplicity_verdict": "pass",
        "visual": "The switch and its explanatory text fit the settings group.",
        "visual_verdict": "pass"
      },
      "phone/read-only": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png",
        "simplicity": "The viewer can read the state and disabled reason.",
        "simplicity_verdict": "pass",
        "visual": "The disabled switch and explanation fit the row.",
        "visual_verdict": "pass"
      },
      "phone/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-dark.png",
        "simplicity": "Retry is available with the draft retained.",
        "simplicity_verdict": "pass",
        "visual": "The settings group and retry surface both remain in view.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "routes",
    "attempt": 3,
    "revision": "a530fd82de9e5d43a5b94c493395d20cb115991d",
    "digest": "1bf7fa1725f64afd3e982f0abb592e1af411a6ab40ca8397516a0fac355fd2c9",
    "verdict": "pass",
    "observed": "Cold Home and in-app navigation omitted board data when disabled. The workspace picker and menu stayed reachable on desktop and phone.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/unit4.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/auth.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-off-1440x900-light.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-off-390x844-light.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-off-390x844-light.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/unit4.log": "0fd30245bfdd446e40d378603fd2cbac2ba695bd614ea98bbe5c21d43e9197ee",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium.log": "84db6643095fc5adf630ff8bcbd8476a7939601f2f500234aee30c7386ca4f4a",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome.log": "828e28e08237ea69dd8d5944e00a3160c6e8fc8b49c19f5ae9d16ce744874bbc",
      "/root/.cache/kdev-control/runs/blank-home/check4/auth.log": "311f2b9686c67e4bdae074a579bf7b719662899d05d28fb40d30cf9559c8ce75",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-off-1440x900-light.png": "e8eed46f56c7261d7a0b334d8d5179ecaa3ed4bbeb1b2bccb519b887ca4d5f40",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png": "a4f83e39d13607ab66257229ebf291b053ffd0c7fbc42f5bb11d9c829c1aff71",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png": "39dfd4cd6f63911a5e648ed7342027865dc97758b800e3e323265a571c766d03",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-off-390x844-light.png": "1a26c5a00c06a0507e4c68b8e64cf62a17bf210930793dd8fa53899b00f1bcdd",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png": "64725ec0d8f24ff5d73c71e3572f22bb82d259510f668b36c7669e510b742085",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-off-390x844-light.png": "ab82d1fe9d52d5a31ed832d4749e48333d5b04d502e2ea7eff8901a31ec6bc20"
    },
    "resolution": "Rechecked on the integrated Home branch after the shared route, tests and documentation changed.",
    "review": {
      "desktop/shell": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-off-1440x900-light.png",
        "simplicity": "A single composer starts a chat from Home.",
        "simplicity_verdict": "pass",
        "visual": "The workspace shell leaves room for the heading and input.",
        "visual_verdict": "pass"
      },
      "desktop/picker": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png",
        "simplicity": "The picker offers the alternate enabled workspace.",
        "simplicity_verdict": "pass",
        "visual": "The normal workspace rows remain readable.",
        "visual_verdict": "pass"
      },
      "desktop/menu": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png",
        "simplicity": "Home remains available and Kanban actions disappear.",
        "simplicity_verdict": "pass",
        "visual": "The existing navigation adapts to the available space.",
        "visual_verdict": "pass"
      },
      "phone/shell": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-off-390x844-light.png",
        "simplicity": "A single composer starts a chat from Home.",
        "simplicity_verdict": "pass",
        "visual": "The workspace shell leaves room for the heading and input.",
        "visual_verdict": "pass"
      },
      "phone/picker": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png",
        "simplicity": "The picker offers the alternate enabled workspace.",
        "simplicity_verdict": "pass",
        "visual": "The normal workspace rows remain readable.",
        "visual_verdict": "pass"
      },
      "phone/menu": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-off-390x844-light.png",
        "simplicity": "Home remains available and Kanban actions disappear.",
        "simplicity_verdict": "pass",
        "visual": "The existing navigation adapts to the available space.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "detail",
    "attempt": 5,
    "revision": "aa569556d564",
    "digest": "1bf7fa1725f64afd3e982f0abb592e1af411a6ab40ca8397516a0fac355fd2c9",
    "verdict": "fail",
    "observed": "The mobile session-only retry timed out waiting for the canonical task URL on the combined run.",
    "resolution": "The same route was exercised again on the merged sidebar build.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome.log": "828e28e08237ea69dd8d5944e00a3160c6e8fc8b49c19f5ae9d16ce744874bbc"
    }
  },
  {
    "id": "detail",
    "attempt": 6,
    "revision": "a530fd82de9e5d43a5b94c493395d20cb115991d",
    "digest": "1bf7fa1725f64afd3e982f0abb592e1af411a6ab40ca8397516a0fac355fd2c9",
    "verdict": "pass",
    "observed": "Direct links still reached the requested session. Returning landed on the inline composer, and re-enabling restored the listing.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/unit4.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/auth.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/detail-replay.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-detail.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/detail-replay/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-detail.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/detail-replay/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/detail-replay/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/unit4.log": "0fd30245bfdd446e40d378603fd2cbac2ba695bd614ea98bbe5c21d43e9197ee",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium.log": "84db6643095fc5adf630ff8bcbd8476a7939601f2f500234aee30c7386ca4f4a",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome.log": "828e28e08237ea69dd8d5944e00a3160c6e8fc8b49c19f5ae9d16ce744874bbc",
      "/root/.cache/kdev-control/runs/blank-home/check4/auth.log": "311f2b9686c67e4bdae074a579bf7b719662899d05d28fb40d30cf9559c8ce75",
      "/root/.cache/kdev-control/runs/blank-home/check4/detail-replay.log": "5df1c2bb2e5c29a7ae795d5197342725f23c74ca93a3e38b28ce72d9ca324f4e",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-detail.png": "a07b98dbcfa4460ef2c463e204b11ee20572ea88a7ec5e69b65a411ee2750828",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png": "36d86e4370f7dd9b78f051bfc97a9ba82bba7480b6ab5f3225ae209ba22a9736",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png": "ec1857d50511a7ce2da95c07090b88ec95cf897e2e055c57c615416ce79cc829",
      "/root/.cache/kdev-control/runs/blank-home/check4/detail-replay/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-detail.png": "1c0dba1ec6e5656edf6d92ebd11e7472292d01c8d2d53306f179442dfdbf315f",
      "/root/.cache/kdev-control/runs/blank-home/check4/detail-replay/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png": "dadc063026aad83ee72525a03c46e7bb5b8a7fb80e161e55c822ed06f08d3ae6",
      "/root/.cache/kdev-control/runs/blank-home/check4/detail-replay/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png": "e19a750c0e5bdfa05cff112a77b43b0df4fc57cc9689c3311d4a2ab60d136cc6"
    },
    "resolution": "The isolated replay passed without a code change. The retry opened the expected task session and returned to Home.",
    "review": {
      "desktop/task": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-detail.png",
        "simplicity": "The direct link opens its authorized session.",
        "simplicity_verdict": "pass",
        "visual": "The existing session layout remains in place.",
        "visual_verdict": "pass"
      },
      "desktop/return": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png",
        "simplicity": "Returning from a session reaches the inline composer.",
        "simplicity_verdict": "pass",
        "visual": "The composer is visible in the workspace shell.",
        "visual_verdict": "pass"
      },
      "desktop/restored": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png",
        "simplicity": "Re-enabling restores saved Threads.",
        "simplicity_verdict": "pass",
        "visual": "The normal Threads navigation and listing remain visible.",
        "visual_verdict": "pass"
      },
      "phone/task": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/detail-replay/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-detail.png",
        "simplicity": "The direct link opens its authorized session.",
        "simplicity_verdict": "pass",
        "visual": "The existing session layout remains in place.",
        "visual_verdict": "pass"
      },
      "phone/return": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/detail-replay/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png",
        "simplicity": "Returning from a session reaches the inline composer.",
        "simplicity_verdict": "pass",
        "visual": "The composer is visible in the workspace shell.",
        "visual_verdict": "pass"
      },
      "phone/restored": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/detail-replay/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png",
        "simplicity": "Re-enabling restores saved Threads.",
        "simplicity_verdict": "pass",
        "visual": "The normal Threads navigation and listing remain visible.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "history",
    "attempt": 3,
    "revision": "a530fd82de9e5d43a5b94c493395d20cb115991d",
    "digest": "1bf7fa1725f64afd3e982f0abb592e1af411a6ab40ca8397516a0fac355fd2c9",
    "verdict": "pass",
    "observed": "Retained chats opened from the existing launcher after a reload on both form factors.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/unit4.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/auth.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ka-55a42--Chats-on-Home-after-reload-chromium/quick-chat-history.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--9d02b--Chats-on-Home-after-reload-mobile-chrome/quick-chat-history.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/unit4.log": "0fd30245bfdd446e40d378603fd2cbac2ba695bd614ea98bbe5c21d43e9197ee",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium.log": "84db6643095fc5adf630ff8bcbd8476a7939601f2f500234aee30c7386ca4f4a",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome.log": "828e28e08237ea69dd8d5944e00a3160c6e8fc8b49c19f5ae9d16ce744874bbc",
      "/root/.cache/kdev-control/runs/blank-home/check4/auth.log": "311f2b9686c67e4bdae074a579bf7b719662899d05d28fb40d30cf9559c8ce75",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ka-55a42--Chats-on-Home-after-reload-chromium/quick-chat-history.png": "b3b15bbab1d4dbc0f742cec1b12ddaaa9df20a66bbf757ea47492f950b4de9cd",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--9d02b--Chats-on-Home-after-reload-mobile-chrome/quick-chat-history.png": "edf2f0aa3fd851cb90b753b7d2e146da11245aad77ca54a2a552cf0dc7d82984"
    },
    "resolution": "Rechecked on the integrated Home branch after the shared route, tests and documentation changed.",
    "review": {
      "desktop/history": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ka-55a42--Chats-on-Home-after-reload-chromium/quick-chat-history.png",
        "simplicity": "The existing launcher keeps older conversations reachable.",
        "simplicity_verdict": "pass",
        "visual": "Retained conversations appear inside Quick Chat.",
        "visual_verdict": "pass"
      },
      "phone/history": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--9d02b--Chats-on-Home-after-reload-mobile-chrome/quick-chat-history.png",
        "simplicity": "The existing launcher keeps older conversations reachable.",
        "simplicity_verdict": "pass",
        "visual": "Retained conversations appear inside Quick Chat.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "detail",
    "attempt": 7,
    "revision": "a51da9305e2a",
    "digest": "4dca42ab93bf0bd6112ff366fcd444b42440807bc801ba682a67abb55111469d",
    "verdict": "fail",
    "observed": "The combined phone run timed out while opening the task URL from the retry button.",
    "resolution": "Replay the phone link case in isolation.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome.log": "1d0013b8ab98407ea590c0d6051ca1695d12d95e3360fb09adac720944fdfb88"
    }
  },
  {
    "id": "save",
    "attempt": 4,
    "revision": "dca273cb02da7dbddc4df57bfe600f4afb884444",
    "digest": "e1c2500d27a3f2dc070ba524b95ae9ccd5ff83eedfcb19b0afba971f933e070f",
    "verdict": "pass",
    "observed": "Authorized changes persisted and the viewer remained read-only. Save conflict recovery passed.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-two-tabs.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-two-tabs.md": "9458dd91026678b36923d384b97d1b1dabacc1b07e1989093a8cbb245e81e102",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png": "d898865768741f0f6ba5118f56d46f4ec3ede8621e624b41f18b184ca0116e32",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png": "a7d2e1e327582a7abd0d8b7d4c64340d8f23ff33687dca9d19d3235809b919d8",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png": "689f603aae8719514801fdb9bb7d88428481e4aae4ef11743db42dcd1bf2f71a",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-dark.png": "a21090b51b9e46b42ab83aa27bae81212a500d12df96ea835c4dae4cc4111c4c",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png": "e60e3da4fd79593f0ac79ff1cec0a0e22d1e41beac9857fd549483b5861c5147",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-dark.png": "3395c6b5b29629555755214ac0032ebbb72240a06345c9aea05396aa688b77da"
    },
    "review": {
      "desktop/off": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png",
        "simplicity": "The switch reads Off.",
        "simplicity_verdict": "pass",
        "visual": "The switch reads Off.",
        "visual_verdict": "pass"
      },
      "desktop/read-only": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png",
        "simplicity": "The viewer can read the disabled switch.",
        "simplicity_verdict": "pass",
        "visual": "The viewer can read the disabled switch.",
        "visual_verdict": "pass"
      },
      "desktop/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png",
        "simplicity": "One card border and a visible retry bar.",
        "simplicity_verdict": "pass",
        "visual": "One card border and a visible retry bar.",
        "visual_verdict": "pass"
      },
      "phone/off": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-dark.png",
        "simplicity": "The switch reads Off.",
        "simplicity_verdict": "pass",
        "visual": "The switch reads Off.",
        "visual_verdict": "pass"
      },
      "phone/read-only": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png",
        "simplicity": "The viewer can read the disabled switch.",
        "simplicity_verdict": "pass",
        "visual": "The viewer can read the disabled switch.",
        "visual_verdict": "pass"
      },
      "phone/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-dark.png",
        "simplicity": "One card border and a visible retry bar.",
        "simplicity_verdict": "pass",
        "visual": "One card border and a visible retry bar.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Replayed the affected journeys and focused checks after the plugin and sidebar review."
  },
  {
    "id": "routes",
    "attempt": 4,
    "revision": "dca273cb02da7dbddc4df57bfe600f4afb884444",
    "digest": "e1c2500d27a3f2dc070ba524b95ae9ccd5ff83eedfcb19b0afba971f933e070f",
    "verdict": "pass",
    "observed": "The customized desktop sidebar retained utilities and plugin actions. Quick Chat stayed available on the rail. The workspace picker, palette and phone navigation remained usable.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-two-tabs.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-two-tabs.md": "9458dd91026678b36923d384b97d1b1dabacc1b07e1989093a8cbb245e81e102",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-off-1440x900-light.png": "15a1ce7d8c4e12856ac1e3852fc6cabf16a0017e2642cbcc7a77a10cf8eb6595",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png": "523ec0f502ffdc240e3fb384312e578c1242b1f4a40d82bc4236337f1491167d",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png": "230d7e9c7b2e9be1e4dbf21af4701c4dc4a8a60a042be4b14d7263c3ccb1c02f",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-off-390x844-dark.png": "cdc5a739b0b1133cd9c3811cbbaf2d740dea3ed72695d34c87b21898610bd66c",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png": "ca34e591045545291c457af81864821cac451807c9ddcd2d04b92b78dc2b7c19",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-off-390x844-dark.png": "595a741905c4f45b5e6046b608919351cb8aadff7a40e6dc51598bda7c8b253a"
    },
    "review": {
      "desktop/shell": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-off-1440x900-light.png",
        "simplicity": "Home keeps its single chat action.",
        "simplicity_verdict": "pass",
        "visual": "Home keeps its single chat action.",
        "visual_verdict": "pass"
      },
      "desktop/picker": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png",
        "simplicity": "The picker switches between allowed workspaces.",
        "simplicity_verdict": "pass",
        "visual": "The picker switches between allowed workspaces.",
        "visual_verdict": "pass"
      },
      "desktop/menu": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png",
        "simplicity": "Core Home and settings remain reachable.",
        "simplicity_verdict": "pass",
        "visual": "Core Home and settings remain reachable.",
        "visual_verdict": "pass"
      },
      "phone/shell": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-off-390x844-dark.png",
        "simplicity": "Home keeps its single chat action.",
        "simplicity_verdict": "pass",
        "visual": "Home keeps its single chat action.",
        "visual_verdict": "pass"
      },
      "phone/picker": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png",
        "simplicity": "The picker switches between allowed workspaces.",
        "simplicity_verdict": "pass",
        "visual": "The picker switches between allowed workspaces.",
        "visual_verdict": "pass"
      },
      "phone/menu": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-off-390x844-dark.png",
        "simplicity": "Core Home and settings remain reachable.",
        "simplicity_verdict": "pass",
        "visual": "Core Home and settings remain reachable.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Replayed the affected journeys and focused checks after the plugin and sidebar review."
  },
  {
    "id": "detail",
    "attempt": 8,
    "revision": "dca273cb02da7dbddc4df57bfe600f4afb884444",
    "digest": "e1c2500d27a3f2dc070ba524b95ae9ccd5ff83eedfcb19b0afba971f933e070f",
    "verdict": "pass",
    "observed": "The filled plugin field survived a workflow edit and a Kanban toggle from another tab. The direct task palette omitted Create New Task.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-two-tabs.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-two-tabs.md": "9458dd91026678b36923d384b97d1b1dabacc1b07e1989093a8cbb245e81e102",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/task-off-1440x900-light.png": "1345437bc996e398c4c571f02903f3e11c9f9bd1ab8b434937e07a584cfa11b0",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png": "84f49d207aca5fdc230530b12b1771d61f6aa23013d5538e5f4933531771128f",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png": "ec1857d50511a7ce2da95c07090b88ec95cf897e2e055c57c615416ce79cc829",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/task-off-390x844-dark.png": "74a2282431db31d66233766ee4a9081ea1cd81cc1cb96767ff5afb6df5551f9f",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png": "dbe8189cf6179f64794d64338e1110d3344d1dfbc8747021b8f53c7136fd2911",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png": "88a94bd4dd1a3cb725be4418de5a2b7c1dde723fe6b55a7d555bc31f922e2e84"
    },
    "review": {
      "desktop/task": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/task-off-1440x900-light.png",
        "simplicity": "The direct task shows its Home affordance.",
        "simplicity_verdict": "pass",
        "visual": "The direct task shows its Home affordance.",
        "visual_verdict": "pass"
      },
      "desktop/return": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png",
        "simplicity": "Task return reaches the scoped Home.",
        "simplicity_verdict": "pass",
        "visual": "Task return reaches the scoped Home.",
        "visual_verdict": "pass"
      },
      "desktop/restored": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png",
        "simplicity": "Re-enabling restores saved Threads.",
        "simplicity_verdict": "pass",
        "visual": "Re-enabling restores saved Threads.",
        "visual_verdict": "pass"
      },
      "phone/task": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/task-off-390x844-dark.png",
        "simplicity": "The direct task shows its Home affordance.",
        "simplicity_verdict": "pass",
        "visual": "The direct task shows its Home affordance.",
        "visual_verdict": "pass"
      },
      "phone/return": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png",
        "simplicity": "Task return reaches the scoped Home.",
        "simplicity_verdict": "pass",
        "visual": "Task return reaches the scoped Home.",
        "visual_verdict": "pass"
      },
      "phone/restored": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png",
        "simplicity": "Re-enabling restores saved Threads.",
        "simplicity_verdict": "pass",
        "visual": "Re-enabling restores saved Threads.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Replayed the affected journeys and focused checks after the plugin and sidebar review."
  },
  {
    "id": "history",
    "attempt": 4,
    "revision": "dca273cb02da7dbddc4df57bfe600f4afb884444",
    "digest": "e1c2500d27a3f2dc070ba524b95ae9ccd5ff83eedfcb19b0afba971f933e070f",
    "verdict": "pass",
    "observed": "Existing Quick Chats reopened with saved messages on both viewports.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-two-tabs.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-two-tabs.md": "9458dd91026678b36923d384b97d1b1dabacc1b07e1989093a8cbb245e81e102",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-0ad62-n-interim-Home-after-reload-chromium/quick-chat-history.png": "5f2aac08b5970356d6bd58074383403bada8776428c37bb74e4f2e6ce5d1a34c",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--ac45f-n-interim-Home-after-reload-mobile-chrome/quick-chat-history.png": "77a08d4a2e4f3ea56455caaa559f5b7c1d0e35c55e6f9716ed757ec69e7b57b2"
    },
    "review": {
      "desktop/history": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-0ad62-n-interim-Home-after-reload-chromium/quick-chat-history.png",
        "simplicity": "The existing sessions appear in the launcher.",
        "simplicity_verdict": "pass",
        "visual": "The existing sessions appear in the launcher.",
        "visual_verdict": "pass"
      },
      "phone/history": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--ac45f-n-interim-Home-after-reload-mobile-chrome/quick-chat-history.png",
        "simplicity": "The existing sessions appear in the launcher.",
        "simplicity_verdict": "pass",
        "visual": "The existing sessions appear in the launcher.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Replayed the affected journeys and focused checks after the plugin and sidebar review."
  },
{"id":"save","attempt":4,"revision":"9068b039daf0b17de528b24c713b720bf1d4c561","digest":"bfab04c1a1e67f22976945c4fa19a14f69a736309f9cc07e14095082c9a3a0d9","verdict":"pass","observed":"Two-tab save enabled Kanban without losing the plugin draft. Prior viewer and conflict checks remain applicable.","evidence":["docs/plans/workspace-apps/evidence/task-02-refresh.md"],"sha256":{"docs/plans/workspace-apps/evidence/task-02-refresh.md":"21656a4629f7457c9d622136ac72bd10aaf0f57810c108e36aaaeba4d723777a","/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png":"d898865768741f0f6ba5118f56d46f4ec3ede8621e624b41f18b184ca0116e32","/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png":"a7d2e1e327582a7abd0d8b7d4c64340d8f23ff33687dca9d19d3235809b919d8","/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png":"689f603aae8719514801fdb9bb7d88428481e4aae4ef11743db42dcd1bf2f71a","/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-dark.png":"a21090b51b9e46b42ab83aa27bae81212a500d12df96ea835c4dae4cc4111c4c","/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png":"e60e3da4fd79593f0ac79ff1cec0a0e22d1e41beac9857fd549483b5861c5147","/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-dark.png":"3395c6b5b29629555755214ac0032ebbb72240a06345c9aea05396aa688b77da"},"resolution":"Focused replay and verified unchanged captures from dca273cb02da.","review":{"desktop/off":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png","simplicity":"The switch reads Off.","simplicity_verdict":"pass","visual":"The switch reads Off.","visual_verdict":"pass"},"desktop/read-only":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png","simplicity":"The viewer can read the disabled switch.","simplicity_verdict":"pass","visual":"The viewer can read the disabled switch.","visual_verdict":"pass"},"desktop/conflict":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png","simplicity":"One card border and a visible retry bar.","simplicity_verdict":"pass","visual":"One card border and a visible retry bar.","visual_verdict":"pass"},"phone/off":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-dark.png","simplicity":"The switch reads Off.","simplicity_verdict":"pass","visual":"The switch reads Off.","visual_verdict":"pass"},"phone/read-only":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png","simplicity":"The viewer can read the disabled switch.","simplicity_verdict":"pass","visual":"The viewer can read the disabled switch.","visual_verdict":"pass"},"phone/conflict":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-dark.png","simplicity":"One card border and a visible retry bar.","simplicity_verdict":"pass","visual":"One card border and a visible retry bar.","visual_verdict":"pass"}}},
{"id":"routes","attempt":4,"revision":"9068b039daf0b17de528b24c713b720bf1d4c561","digest":"bfab04c1a1e67f22976945c4fa19a14f69a736309f9cc07e14095082c9a3a0d9","verdict":"pass","observed":"Picker and pinned actions remained available. The chat dot followed activity on both the pin and rail.","evidence":["docs/plans/workspace-apps/evidence/task-02-refresh.md"],"sha256":{"docs/plans/workspace-apps/evidence/task-02-refresh.md":"21656a4629f7457c9d622136ac72bd10aaf0f57810c108e36aaaeba4d723777a","/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-off-1440x900-light.png":"15a1ce7d8c4e12856ac1e3852fc6cabf16a0017e2642cbcc7a77a10cf8eb6595","/root/.cache/kdev-control/runs/workspace-apps-1b/refresh/green-desktop/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png":"b4b59258a3a00272c958b2db61fe558f93960b2dbc983ee2a35fc75c71650837","/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png":"230d7e9c7b2e9be1e4dbf21af4701c4dc4a8a60a042be4b14d7263c3ccb1c02f","/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-off-390x844-dark.png":"cdc5a739b0b1133cd9c3811cbbaf2d740dea3ed72695d34c87b21898610bd66c","/root/.cache/kdev-control/runs/workspace-apps-1b/refresh/green-phone/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png":"1cdf87e94b2467fa2f83a0d3a073e98958768b78e3164f7208c820fbafca51a6","/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-off-390x844-dark.png":"595a741905c4f45b5e6046b608919351cb8aadff7a40e6dc51598bda7c8b253a"},"resolution":"Focused replay and verified unchanged captures from dca273cb02da.","review":{"desktop/shell":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-off-1440x900-light.png","simplicity":"Home keeps its single chat action.","simplicity_verdict":"pass","visual":"Home keeps its single chat action.","visual_verdict":"pass"},"desktop/picker":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/refresh/green-desktop/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png","simplicity":"The picker switches between allowed workspaces.","simplicity_verdict":"pass","visual":"The picker switches between allowed workspaces.","visual_verdict":"pass"},"desktop/menu":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png","simplicity":"Core Home and settings remain reachable.","simplicity_verdict":"pass","visual":"Core Home and settings remain reachable.","visual_verdict":"pass"},"phone/shell":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-off-390x844-dark.png","simplicity":"Home keeps its single chat action.","simplicity_verdict":"pass","visual":"Home keeps its single chat action.","visual_verdict":"pass"},"phone/picker":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/refresh/green-phone/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png","simplicity":"The picker switches between allowed workspaces.","simplicity_verdict":"pass","visual":"The picker switches between allowed workspaces.","visual_verdict":"pass"},"phone/menu":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-off-390x844-dark.png","simplicity":"Core Home and settings remain reachable.","simplicity_verdict":"pass","visual":"Core Home and settings remain reachable.","visual_verdict":"pass"}}},
{"id":"detail","attempt":6,"revision":"9068b039daf0b17de528b24c713b720bf1d4c561","digest":"bfab04c1a1e67f22976945c4fa19a14f69a736309f9cc07e14095082c9a3a0d9","verdict":"pass","observed":"Cold and warm plugin creation passed on both viewports. Step refresh retained context on direct task entry.","evidence":["docs/plans/workspace-apps/evidence/task-02-refresh.md"],"sha256":{"docs/plans/workspace-apps/evidence/task-02-refresh.md":"21656a4629f7457c9d622136ac72bd10aaf0f57810c108e36aaaeba4d723777a","/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/task-off-1440x900-light.png":"1345437bc996e398c4c571f02903f3e11c9f9bd1ab8b434937e07a584cfa11b0","/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png":"84f49d207aca5fdc230530b12b1771d61f6aa23013d5538e5f4933531771128f","/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png":"ec1857d50511a7ce2da95c07090b88ec95cf897e2e055c57c615416ce79cc829","/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/task-off-390x844-dark.png":"74a2282431db31d66233766ee4a9081ea1cd81cc1cb96767ff5afb6df5551f9f","/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png":"dbe8189cf6179f64794d64338e1110d3344d1dfbc8747021b8f53c7136fd2911","/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png":"88a94bd4dd1a3cb725be4418de5a2b7c1dde723fe6b55a7d555bc31f922e2e84"},"resolution":"Focused replay and verified unchanged captures from dca273cb02da.","review":{"desktop/task":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/task-off-1440x900-light.png","simplicity":"The direct task shows its Home affordance.","simplicity_verdict":"pass","visual":"The direct task shows its Home affordance.","visual_verdict":"pass"},"desktop/return":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png","simplicity":"Task return reaches the scoped Home.","simplicity_verdict":"pass","visual":"Task return reaches the scoped Home.","visual_verdict":"pass"},"desktop/restored":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png","simplicity":"Re-enabling restores saved Threads.","simplicity_verdict":"pass","visual":"Re-enabling restores saved Threads.","visual_verdict":"pass"},"phone/task":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/task-off-390x844-dark.png","simplicity":"The direct task shows its Home affordance.","simplicity_verdict":"pass","visual":"The direct task shows its Home affordance.","visual_verdict":"pass"},"phone/return":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png","simplicity":"Task return reaches the scoped Home.","simplicity_verdict":"pass","visual":"Task return reaches the scoped Home.","visual_verdict":"pass"},"phone/restored":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png","simplicity":"Re-enabling restores saved Threads.","simplicity_verdict":"pass","visual":"Re-enabling restores saved Threads.","visual_verdict":"pass"}}},
{"id":"history","attempt":4,"revision":"9068b039daf0b17de528b24c713b720bf1d4c561","digest":"bfab04c1a1e67f22976945c4fa19a14f69a736309f9cc07e14095082c9a3a0d9","verdict":"pass","observed":"A pinned chat ran and finished while closed in both themes. Prior chat history views are unchanged.","evidence":["docs/plans/workspace-apps/evidence/task-02-refresh.md"],"sha256":{"docs/plans/workspace-apps/evidence/task-02-refresh.md":"21656a4629f7457c9d622136ac72bd10aaf0f57810c108e36aaaeba4d723777a","/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-0ad62-n-interim-Home-after-reload-chromium/quick-chat-history.png":"5f2aac08b5970356d6bd58074383403bada8776428c37bb74e4f2e6ce5d1a34c","/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--ac45f-n-interim-Home-after-reload-mobile-chrome/quick-chat-history.png":"77a08d4a2e4f3ea56455caaa559f5b7c1d0e35c55e6f9716ed757ec69e7b57b2"},"resolution":"Focused replay and verified unchanged captures from dca273cb02da.","review":{"desktop/history":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-0ad62-n-interim-Home-after-reload-chromium/quick-chat-history.png","simplicity":"The existing sessions appear in the launcher.","simplicity_verdict":"pass","visual":"The existing sessions appear in the launcher.","visual_verdict":"pass"},"phone/history":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--ac45f-n-interim-Home-after-reload-mobile-chrome/quick-chat-history.png","simplicity":"The existing sessions appear in the launcher.","simplicity_verdict":"pass","visual":"The existing sessions appear in the launcher.","visual_verdict":"pass"}}}
]
```

## Previous results

Focused Go and web regressions, race-enabled SQLite and PostgreSQL store
conformance, SQL guard, changed-file lint and formatting, and frontend
typecheck passed. The managed Chromium and mobile Chrome suites exercised
Tasks 01 and 02. The auth project verified the viewer from separate desktop
and phone contexts.

The proof directory contains settings, Home and palette captures at
1440×900 and 1024×768, and settings, Home and menu captures at 390×844, in
light and dark. It also contains pseudo-locale settings and Home captures,
workspace picker, save conflict, viewer, task, return, restored listing and
Quick Chat history captures. Separate phone menu captures show the Settings
entry after scrolling. Dimensions and hashes are recorded in
`/root/.cache/kdev-control/runs/workspace-apps-1b/visual-index.txt`.

The first desktop and phone browser attempts passed the four interaction
journeys. Capture setup initially touched local storage before reaching the
app origin. Later runs initialized the page first, captured the fully
opened phone menu and removed the redundant Home breadcrumb. A phone
journey initially waited for the document load on a deliberately failed
request. The final journey observes the retry control and destination.
Earlier focused runs caught stale settings, boot scope and access
revocation issues. Browser reruns also corrected chat message seeding and
initialization of the authenticated socket probe. Raw attempts remain in
the proof directory.

The final replay includes the empty readable workspace case and a shared
workspace query helper for listing boot. The regular keyboard editor keeps
its core commands when the app shortcut is hidden. Changed Go lint and the
focused suites passed after these adjustments. The final screenshots and
their hashes are indexed in
`/root/.cache/kdev-control/runs/workspace-apps-1b/visual-index-r8.txt`.

```json
[
{"id":"save","attempt":1,"revision":"34e20da5f4786a7830ad6388c87e877a00c3b69a","digest":"5a5974b5c5948568c3b8199cb7a86a08da0ab226d53fee546800cd88a6b44295","verdict":"pass","observed":"An authorized owner saved Off and a viewer independently read the same value after reload on both form factors. A stale conditional save was rejected, retry retained and applied the draft, and a viewer write was rejected. Revoking the viewer removed access in the open phone session. SQLite and PostgreSQL passed the previous-stable upgrade, persisted readback and replay checks.","evidence":["/root/.cache/kdev-control/runs/workspace-apps-1b/go-final-r5.log","/root/.cache/kdev-control/runs/workspace-apps-1b/store-conformance.log","/root/.cache/kdev-control/runs/workspace-apps-1b/web-verified-final.log","/root/.cache/kdev-control/runs/workspace-apps-1b/auth-attempt7.log","/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7.log","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7.log"],"sha256":{"/root/.cache/kdev-control/runs/workspace-apps-1b/go-final-r5.log":"99e7525d79010377288317e77302accacebf8d5e9712eb5c50025bc78781ff32","/root/.cache/kdev-control/runs/workspace-apps-1b/store-conformance.log":"b04d6a345bd8c730f966dccb28abb8ea24e2ff4f04f56588c737291a7505eca4","/root/.cache/kdev-control/runs/workspace-apps-1b/web-verified-final.log":"ba633701e9b4aa59609584534f98163e2c4bfa62f047e52238ea8c3619583ffc","/root/.cache/kdev-control/runs/workspace-apps-1b/auth-attempt7.log":"c1b9a69ffbdf85ac7c1296e6b53590323d8c4fbd2d09aad505615ba646101375","/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7.log":"2a777281f93a2e79642d0d42915a8ab44c31540f086d7dd1371a856b5810cc43","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7.log":"62e8c5ba73237251f10e8174c8674424a3557adc70b9fe5ec7feb0d3fd5e8f92","/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-1440x900-light.png":"12273711282e5ff038adff97836ac277a68bc9ffffd9d15d5728e719d075cbef","/root/.cache/kdev-control/runs/workspace-apps-1b/auth-attempt7/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png":"617d916d9fb73b7495b5d5d81d52fb41323b7e5ff7346dfb82f7181747501530","/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7/settings-workspace-apps-ka-1c1c0-flict-and-supports-recovery-chromium/conflict.png":"bfa50e6fa7fcdc2df591547da9badb6e84f9c2fcfda840109ee71b35c63f71b8","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-390x844-light.png":"bf40a64bdd984d8bae15a54286ab045968d6d0d2564198b6d34901b0b1000367","/root/.cache/kdev-control/runs/workspace-apps-1b/auth-attempt7/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png":"82bb08d0b34c52c6a8ca53a8abcd8c23a401070237d5fd6e92ab2088dc6db548","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7/settings-mobile-workspace--f0b40-flict-and-supports-recovery-mobile-chrome/conflict.png":"30ce1dd56c06aa7752fe9ab28c46feaeb4bb5dd2bb6ec49168ff37480a71efd1"},"review":{"desktop/off":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-1440x900-light.png","simplicity":"The workspace Overview presents one Kanban switch and the existing Save action.","simplicity_verdict":"pass","visual":"The Kanban label, description and right-aligned switch share the existing bordered settings group.","visual_verdict":"pass"},"desktop/read-only":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/auth-attempt7/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png","simplicity":"The viewer can read the setting and the reason it is disabled.","simplicity_verdict":"pass","visual":"The disabled control and explanation stay within the same row and section.","visual_verdict":"pass"},"desktop/conflict":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7/settings-workspace-apps-ka-1c1c0-flict-and-supports-recovery-chromium/conflict.png","simplicity":"The existing Save bar offers retry and the Off draft stays selected.","simplicity_verdict":"pass","visual":"The Save error uses the standard feedback treatment.","visual_verdict":"pass"},"phone/off":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-390x844-light.png","simplicity":"The switch and its consequence are readable together.","simplicity_verdict":"pass","visual":"The description wraps without moving the switch below its label.","visual_verdict":"pass"},"phone/read-only":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/auth-attempt7/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png","simplicity":"The viewer can read the reason for the disabled switch on phone.","simplicity_verdict":"pass","visual":"The text wraps within the available width.","visual_verdict":"pass"},"phone/conflict":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7/settings-mobile-workspace--f0b40-flict-and-supports-recovery-mobile-chrome/conflict.png","simplicity":"The Save bar offers retry and retains the draft on phone.","simplicity_verdict":"pass","visual":"The retry control remains visible within the phone viewport.","visual_verdict":"pass"}}},
{"id":"routes","attempt":1,"revision":"34e20da5f4786a7830ad6388c87e877a00c3b69a","digest":"5a5974b5c5948568c3b8199cb7a86a08da0ab226d53fee546800cd88a6b44295","verdict":"pass","observed":"Cold boot and client-only Tasks entry avoided board/list payloads. Scope stayed on the disabled workspace until selecting an enabled workspace. Browser Back restored disabled Home and the saved New Task row remained in storage. Unknown paths kept existing plugin precedence. The desktop palette and phone navigation omitted board actions. The supported viewports passed the theme and pseudo checks.","evidence":["/root/.cache/kdev-control/runs/workspace-apps-1b/go-final-r5.log","/root/.cache/kdev-control/runs/workspace-apps-1b/web-verified-final.log","/root/.cache/kdev-control/runs/workspace-apps-1b/visual-index.txt","/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7.log","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7.log"],"sha256":{"/root/.cache/kdev-control/runs/workspace-apps-1b/go-final-r5.log":"99e7525d79010377288317e77302accacebf8d5e9712eb5c50025bc78781ff32","/root/.cache/kdev-control/runs/workspace-apps-1b/web-verified-final.log":"ba633701e9b4aa59609584534f98163e2c4bfa62f047e52238ea8c3619583ffc","/root/.cache/kdev-control/runs/workspace-apps-1b/visual-index.txt":"bdb92211e98b74b7181da2e80cf8e091c2479fbc0b8ade03f1abb982f47d14d1","/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7.log":"2a777281f93a2e79642d0d42915a8ab44c31540f086d7dd1371a856b5810cc43","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7.log":"62e8c5ba73237251f10e8174c8674424a3557adc70b9fe5ec7feb0d3fd5e8f92","/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-1440x900-light.png":"21f2b3971aeaa4ec5cd872ba4eff8877656211d3eb593c79bae9d03d8e1f57db","/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png":"973f68500d192c3f34e89282207900b769b32d1c797df2dcb6d614f36109cd50","/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png":"ee1c66ddcad8336680a3a69e43736afc940495b6fd965286992942697f0d3b27","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-390x844-light.png":"9be3ca808ad726ced12c290e06a99b81eed2661d2ab33ec86af6e70e68030ca9","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png":"77103a83b283ad4c9466e556146be809557ef8880fb3bafb219caebcd9d1be9b","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-390x844-light.png":"4be2ca78a0a860335f8f09ca6bc68a827616870669602aaf5e87fd73bb095c2f"},"review":{"desktop/shell":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-1440x900-light.png","simplicity":"The selected disabled workspace displays the core Home and its chat action.","simplicity_verdict":"pass","visual":"The heading and sole primary action sit in the centre column with the standard sidebar.","visual_verdict":"pass"},"desktop/picker":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png","simplicity":"The picker offers a second enabled workspace.","simplicity_verdict":"pass","visual":"The picker uses the normal workspace rows.","visual_verdict":"pass"},"desktop/menu":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png","simplicity":"The palette retains Home and omits the disabled listing commands.","simplicity_verdict":"pass","visual":"The command palette retains its normal search and result layout.","visual_verdict":"pass"},"phone/shell":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-390x844-light.png","simplicity":"Interim Home keeps the chat action and shared phone menu.","simplicity_verdict":"pass","visual":"The heading and action remain within the phone gutters.","visual_verdict":"pass"},"phone/picker":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png","simplicity":"The phone workspace picker offers an enabled workspace from core Home.","simplicity_verdict":"pass","visual":"The workspace rows remain readable in the picker.","visual_verdict":"pass"},"phone/menu":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-390x844-light.png","simplicity":"The menu keeps core navigation and Quick Chat when Kanban is off.","simplicity_verdict":"pass","visual":"The existing sheet contains the picker and its remaining rows.","visual_verdict":"pass"}}},
{"id":"detail","attempt":1,"revision":"34e20da5f4786a7830ad6388c87e877a00c3b69a","digest":"5a5974b5c5948568c3b8199cb7a86a08da0ab226d53fee546800cd88a6b44295","verdict":"pass","observed":"Both task URLs opened the explicit session. Session-only entry recovered after retry. Return and remote archive reached the workspace Home, and enabling the app restored the saved Threads listing. Workflow settings were editable while Off. The authorized plugin operation was accepted and its retry returned the same task ID.","evidence":["/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7.log","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7.log"],"sha256":{"/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7.log":"2a777281f93a2e79642d0d42915a8ab44c31540f086d7dd1371a856b5810cc43","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7.log":"62e8c5ba73237251f10e8174c8674424a3557adc70b9fe5ec7feb0d3fd5e8f92","/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-detail.png":"1f09e24a9a188d0d93305f2c18ba5fc7a50fb95c3b20b10f07a8e83655bc8452","/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png":"93ccc1ffb00c2113bd33e2873734b713e2d30a6e688690791b37d5fdbb6e405e","/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png":"1250fb56b9b5743a2756f77812632a1c7dd2bf4e7f93c15310fab29b49e24e8e","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-detail.png":"1c0dba1ec6e5656edf6d92ebd11e7472292d01c8d2d53306f179442dfdbf315f","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png":"4264a6d0e55b88b7c116e774b89907055873baca40883254f2d8e2c8fb05322b","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png":"88a94bd4dd1a3cb725be4418de5a2b7c1dde723fe6b55a7d555bc31f922e2e84"},"review":{"desktop/task":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-detail.png","simplicity":"The explicit task and session open while Kanban is disabled.","simplicity_verdict":"pass","visual":"The task keeps its existing session layout.","visual_verdict":"pass"},"desktop/return":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png","simplicity":"The task return reaches the same workspace's core Home.","simplicity_verdict":"pass","visual":"The interim heading and action remain within the available content area.","visual_verdict":"pass"},"desktop/restored":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png","simplicity":"Re-enabling Kanban restores the saved Threads destination.","simplicity_verdict":"pass","visual":"Threads renders its existing navigation and listing controls.","visual_verdict":"pass"},"phone/task":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-detail.png","simplicity":"The explicit task and session open while Kanban is disabled.","simplicity_verdict":"pass","visual":"The task keeps its existing session layout.","visual_verdict":"pass"},"phone/return":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png","simplicity":"The task return reaches the same workspace's core Home.","simplicity_verdict":"pass","visual":"The interim heading and action remain within the available content area.","visual_verdict":"pass"},"phone/restored":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png","simplicity":"Re-enabling Kanban restores the saved Threads destination.","simplicity_verdict":"pass","visual":"Threads renders its existing navigation and listing controls.","visual_verdict":"pass"}}},
{"id":"history","attempt":1,"revision":"34e20da5f4786a7830ad6388c87e877a00c3b69a","digest":"5a5974b5c5948568c3b8199cb7a86a08da0ab226d53fee546800cd88a6b44295","verdict":"pass","observed":"Both original Quick Chat session IDs appeared in the existing launcher after reloading disabled Home. The original conversation showed its previous message, and opening it created no chat.","evidence":["/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7.log","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7.log"],"sha256":{"/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7.log":"2a777281f93a2e79642d0d42915a8ab44c31540f086d7dd1371a856b5810cc43","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7.log":"62e8c5ba73237251f10e8174c8674424a3557adc70b9fe5ec7feb0d3fd5e8f92","/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7/settings-workspace-apps-ka-0ad62-n-interim-Home-after-reload-chromium/quick-chat-history.png":"eed42290c76ee0fd50c5665b06ad9dddc7be6c9c54b37682a76639a4abc9d9eb","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7/settings-mobile-workspace--ac45f-n-interim-Home-after-reload-mobile-chrome/quick-chat-history.png":"1a2c57c163eae925261a90ada36810832ee8ded1b769033abe17538b2bcab832"},"review":{"desktop/history":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt7/settings-workspace-apps-ka-0ad62-n-interim-Home-after-reload-chromium/quick-chat-history.png","simplicity":"The interim Home action opens the original Quick Chats after reload.","simplicity_verdict":"pass","visual":"The existing Quick Chat dialog presents the two retained tabs.","visual_verdict":"pass"},"phone/history":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt7/settings-mobile-workspace--ac45f-n-interim-Home-after-reload-mobile-chrome/quick-chat-history.png","simplicity":"The interim Home action opens the original Quick Chats after reload.","simplicity_verdict":"pass","visual":"The existing Quick Chat dialog presents the two retained tabs.","visual_verdict":"pass"}}},
{"id":"save","attempt":2,"revision":"e2cb7efb90dd0be1ce785d67e4336c3813548b66","digest":"118ea7db53e4f4bdbd857d4c1d9e94a63062a4143238b8d90486fb1972c2a0dd","verdict":"pass","observed":"An authorized owner saved Off and a viewer independently read the same value after reload on both form factors. A stale conditional save was rejected, retry retained and applied the draft, and a viewer write was rejected. Revoking the viewer removed access in the open phone session. SQLite and PostgreSQL passed the previous-stable upgrade, persisted readback and replay checks.","evidence":["/root/.cache/kdev-control/runs/workspace-apps-1b/go-final-r5.log","/root/.cache/kdev-control/runs/workspace-apps-1b/store-conformance.log","/root/.cache/kdev-control/runs/workspace-apps-1b/web-confirmed-r8.log","/root/.cache/kdev-control/runs/workspace-apps-1b/auth-attempt8.log","/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8.log","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8.log"],"sha256":{"/root/.cache/kdev-control/runs/workspace-apps-1b/go-final-r5.log":"99e7525d79010377288317e77302accacebf8d5e9712eb5c50025bc78781ff32","/root/.cache/kdev-control/runs/workspace-apps-1b/store-conformance.log":"b04d6a345bd8c730f966dccb28abb8ea24e2ff4f04f56588c737291a7505eca4","/root/.cache/kdev-control/runs/workspace-apps-1b/web-confirmed-r8.log":"84585b159440cb01c45d677acbac470b97202ff4248616357fb0d04686c6ecf5","/root/.cache/kdev-control/runs/workspace-apps-1b/auth-attempt8.log":"d989051d424a82d859df6da30fb592713a9c98fce8f9c60fe773834f3b46181b","/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8.log":"aa06c067525158abb423d99269cb8c3d1a73f5452de09f5342cdaf4cf7629459","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8.log":"386227196597ac43e409c25f1f5f8489704e3aee4a497ee4f3dcdbe9a12ec203","/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-1440x900-light.png":"12273711282e5ff038adff97836ac277a68bc9ffffd9d15d5728e719d075cbef","/root/.cache/kdev-control/runs/workspace-apps-1b/auth-attempt8/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png":"2b3e6737966f3cf9e056757db29e7385dd8d96d48cde0367e12f475b436eb1fe","/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8/settings-workspace-apps-ka-1c1c0-flict-and-supports-recovery-chromium/conflict.png":"bfa50e6fa7fcdc2df591547da9badb6e84f9c2fcfda840109ee71b35c63f71b8","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-390x844-light.png":"bf40a64bdd984d8bae15a54286ab045968d6d0d2564198b6d34901b0b1000367","/root/.cache/kdev-control/runs/workspace-apps-1b/auth-attempt8/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png":"82bb08d0b34c52c6a8ca53a8abcd8c23a401070237d5fd6e92ab2088dc6db548","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8/settings-mobile-workspace--f0b40-flict-and-supports-recovery-mobile-chrome/conflict.png":"30ce1dd56c06aa7752fe9ab28c46feaeb4bb5dd2bb6ec49168ff37480a71efd1"},"review":{"desktop/off":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-1440x900-light.png","simplicity":"The workspace Overview presents one Kanban switch and the existing Save action.","simplicity_verdict":"pass","visual":"The Kanban label, description and right-aligned switch share the existing bordered settings group.","visual_verdict":"pass"},"desktop/read-only":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/auth-attempt8/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png","simplicity":"The viewer can read the setting and the reason it is disabled.","simplicity_verdict":"pass","visual":"The disabled control and explanation stay within the same row and section.","visual_verdict":"pass"},"desktop/conflict":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8/settings-workspace-apps-ka-1c1c0-flict-and-supports-recovery-chromium/conflict.png","simplicity":"The existing Save bar offers retry and the Off draft stays selected.","simplicity_verdict":"pass","visual":"The Save error uses the standard feedback treatment.","visual_verdict":"pass"},"phone/off":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-390x844-light.png","simplicity":"The switch and its consequence are readable together.","simplicity_verdict":"pass","visual":"The description wraps without moving the switch below its label.","visual_verdict":"pass"},"phone/read-only":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/auth-attempt8/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png","simplicity":"The viewer can read the reason for the disabled switch on phone.","simplicity_verdict":"pass","visual":"The text wraps within the available width.","visual_verdict":"pass"},"phone/conflict":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8/settings-mobile-workspace--f0b40-flict-and-supports-recovery-mobile-chrome/conflict.png","simplicity":"The Save bar offers retry and retains the draft on phone.","simplicity_verdict":"pass","visual":"The retry control remains visible within the phone viewport.","visual_verdict":"pass"}},"resolution":"Replayed after aligning settings with readable workspaces and sharing the listing workspace query."},
{"id":"routes","attempt":2,"revision":"e2cb7efb90dd0be1ce785d67e4336c3813548b66","digest":"118ea7db53e4f4bdbd857d4c1d9e94a63062a4143238b8d90486fb1972c2a0dd","verdict":"pass","observed":"Cold boot and client-only Tasks entry avoided board/list payloads. Scope stayed on the disabled workspace until selecting an enabled workspace. Browser Back restored disabled Home and the saved New Task row remained in storage. Unknown paths kept existing plugin precedence. The desktop palette and phone navigation omitted board actions. Startup search and the shortcut editor used the readable enabled Kanban union, including the empty list. The supported viewports passed the theme and pseudo checks.","evidence":["/root/.cache/kdev-control/runs/workspace-apps-1b/go-boot-r8.log","/root/.cache/kdev-control/runs/workspace-apps-1b/go-lint-r8.log","/root/.cache/kdev-control/runs/workspace-apps-1b/web-confirmed-r8.log","/root/.cache/kdev-control/runs/workspace-apps-1b/visual-index-r8.txt","/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8.log","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8.log"],"sha256":{"/root/.cache/kdev-control/runs/workspace-apps-1b/go-boot-r8.log":"2319a017c1ed100e3e02fd099a1384aa8f7b4179f8761768929985fbd760bce3","/root/.cache/kdev-control/runs/workspace-apps-1b/go-lint-r8.log":"e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47","/root/.cache/kdev-control/runs/workspace-apps-1b/web-confirmed-r8.log":"84585b159440cb01c45d677acbac470b97202ff4248616357fb0d04686c6ecf5","/root/.cache/kdev-control/runs/workspace-apps-1b/visual-index-r8.txt":"7b0a28f33af075fd124c7364dfc1f4b2f1e0ee4a52671eefc30d40849a650407","/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8.log":"aa06c067525158abb423d99269cb8c3d1a73f5452de09f5342cdaf4cf7629459","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8.log":"386227196597ac43e409c25f1f5f8489704e3aee4a497ee4f3dcdbe9a12ec203","/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-1440x900-light.png":"21f2b3971aeaa4ec5cd872ba4eff8877656211d3eb593c79bae9d03d8e1f57db","/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png":"db30f427abbffeb3af5b1b564090a10820893c238a0f94a3da035e93275b1cf5","/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png":"ee1c66ddcad8336680a3a69e43736afc940495b6fd965286992942697f0d3b27","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-390x844-light.png":"9be3ca808ad726ced12c290e06a99b81eed2661d2ab33ec86af6e70e68030ca9","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png":"77103a83b283ad4c9466e556146be809557ef8880fb3bafb219caebcd9d1be9b","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-390x844-light.png":"4be2ca78a0a860335f8f09ca6bc68a827616870669602aaf5e87fd73bb095c2f"},"review":{"desktop/shell":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-1440x900-light.png","simplicity":"The selected disabled workspace displays the core Home and its chat action.","simplicity_verdict":"pass","visual":"The heading and sole primary action sit in the centre column with the standard sidebar.","visual_verdict":"pass"},"desktop/picker":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png","simplicity":"The picker offers a second enabled workspace.","simplicity_verdict":"pass","visual":"The picker uses the normal workspace rows.","visual_verdict":"pass"},"desktop/menu":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png","simplicity":"The palette retains Home and omits the disabled listing commands.","simplicity_verdict":"pass","visual":"The command palette retains its normal search and result layout.","visual_verdict":"pass"},"phone/shell":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-390x844-light.png","simplicity":"Interim Home keeps the chat action and shared phone menu.","simplicity_verdict":"pass","visual":"The heading and action remain within the phone gutters.","visual_verdict":"pass"},"phone/picker":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png","simplicity":"The phone workspace picker offers an enabled workspace from core Home.","simplicity_verdict":"pass","visual":"The workspace rows remain readable in the picker.","visual_verdict":"pass"},"phone/menu":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-390x844-light.png","simplicity":"The menu keeps core navigation and Quick Chat when Kanban is off.","simplicity_verdict":"pass","visual":"The existing sheet contains the picker and its remaining rows.","visual_verdict":"pass"}},"resolution":"Replayed after aligning settings with readable workspaces and sharing the listing workspace query."},
{"id":"detail","attempt":2,"revision":"e2cb7efb90dd0be1ce785d67e4336c3813548b66","digest":"118ea7db53e4f4bdbd857d4c1d9e94a63062a4143238b8d90486fb1972c2a0dd","verdict":"pass","observed":"Both task URLs opened the explicit session. Session-only entry recovered after retry. Return and remote archive reached the workspace Home, and enabling the app restored the saved Threads listing. Workflow settings were editable while Off. The authorized plugin operation was accepted and its retry returned the same task ID.","evidence":["/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8.log","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8.log"],"sha256":{"/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8.log":"aa06c067525158abb423d99269cb8c3d1a73f5452de09f5342cdaf4cf7629459","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8.log":"386227196597ac43e409c25f1f5f8489704e3aee4a497ee4f3dcdbe9a12ec203","/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-detail.png":"c24b5a09110c3637f9eecb9cdae002c2e600c4f084cefe40a69efa01d5c673c9","/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png":"93ccc1ffb00c2113bd33e2873734b713e2d30a6e688690791b37d5fdbb6e405e","/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png":"1250fb56b9b5743a2756f77812632a1c7dd2bf4e7f93c15310fab29b49e24e8e","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-detail.png":"1c0dba1ec6e5656edf6d92ebd11e7472292d01c8d2d53306f179442dfdbf315f","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png":"4264a6d0e55b88b7c116e774b89907055873baca40883254f2d8e2c8fb05322b","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png":"88a94bd4dd1a3cb725be4418de5a2b7c1dde723fe6b55a7d555bc31f922e2e84"},"review":{"desktop/task":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-detail.png","simplicity":"The explicit task and session open while Kanban is disabled.","simplicity_verdict":"pass","visual":"The task keeps its existing session layout.","visual_verdict":"pass"},"desktop/return":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png","simplicity":"The task return reaches the same workspace's core Home.","simplicity_verdict":"pass","visual":"The interim heading and action remain within the available content area.","visual_verdict":"pass"},"desktop/restored":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png","simplicity":"Re-enabling Kanban restores the saved Threads destination.","simplicity_verdict":"pass","visual":"Threads renders its existing navigation and listing controls.","visual_verdict":"pass"},"phone/task":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-detail.png","simplicity":"The explicit task and session open while Kanban is disabled.","simplicity_verdict":"pass","visual":"The task keeps its existing session layout.","visual_verdict":"pass"},"phone/return":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png","simplicity":"The task return reaches the same workspace's core Home.","simplicity_verdict":"pass","visual":"The interim heading and action remain within the available content area.","visual_verdict":"pass"},"phone/restored":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png","simplicity":"Re-enabling Kanban restores the saved Threads destination.","simplicity_verdict":"pass","visual":"Threads renders its existing navigation and listing controls.","visual_verdict":"pass"}},"resolution":"Replayed after aligning settings with readable workspaces and sharing the listing workspace query."},
{"id":"history","attempt":2,"revision":"e2cb7efb90dd0be1ce785d67e4336c3813548b66","digest":"118ea7db53e4f4bdbd857d4c1d9e94a63062a4143238b8d90486fb1972c2a0dd","verdict":"pass","observed":"Both original Quick Chat session IDs appeared in the existing launcher after reloading disabled Home. The original conversation showed its previous message, and opening it created no chat.","evidence":["/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8.log","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8.log"],"sha256":{"/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8.log":"aa06c067525158abb423d99269cb8c3d1a73f5452de09f5342cdaf4cf7629459","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8.log":"386227196597ac43e409c25f1f5f8489704e3aee4a497ee4f3dcdbe9a12ec203","/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8/settings-workspace-apps-ka-0ad62-n-interim-Home-after-reload-chromium/quick-chat-history.png":"cf44b8c0b0d6aee3d2a8dc4976ffc3ac1246fcf6688471f3589156bbaa065a34","/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8/settings-mobile-workspace--ac45f-n-interim-Home-after-reload-mobile-chrome/quick-chat-history.png":"1a2c57c163eae925261a90ada36810832ee8ded1b769033abe17538b2bcab832"},"review":{"desktop/history":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/desktop-attempt8/settings-workspace-apps-ka-0ad62-n-interim-Home-after-reload-chromium/quick-chat-history.png","simplicity":"The interim Home action opens the original Quick Chats after reload.","simplicity_verdict":"pass","visual":"The existing Quick Chat dialog presents the two retained tabs.","visual_verdict":"pass"},"phone/history":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/phone-attempt8/settings-mobile-workspace--ac45f-n-interim-Home-after-reload-mobile-chrome/quick-chat-history.png","simplicity":"The interim Home action opens the original Quick Chats after reload.","simplicity_verdict":"pass","visual":"The existing Quick Chat dialog presents the two retained tabs.","visual_verdict":"pass"}},"resolution":"Replayed after aligning settings with readable workspaces and sharing the listing workspace query."},
{"id":"save","attempt":3,"revision":"2626140a1df15c70d61cddcd82de1f4268a5d22d","digest":"bb3807c185940d0aab9c51d7aea1bb8458320b841d263a3ffad975c79e7d0ca6","verdict":"fail","observed":"Both managed layout journeys got HTTP 200 on retry, but the settings form remained dirty after a concurrent rename.","evidence":["docs/plans/workspace-apps/evidence/task-02-review-corrections.md"],"sha256":{"docs/plans/workspace-apps/evidence/task-02-review-corrections.md":"f4e19df900e22ac11a4d2606b099a3ca1eb53c07de1c0b6bf2a6092521867b74"},"resolution":"Kept the failed check and added a regression for the conflict rebase before retrying."},
{"id":"save","attempt":4,"revision":"906836a64e8bca288a284e75a908cefb4eeaab04","digest":"45b3cd02d0b154c5457d60b8208a4306536b036b326a4eeecd61b4fb68838ea3","verdict":"pass","observed":"Fresh create and update event versions support conditional saves. The clone response, event and readback agree. Invalid, stale, unauthorized and Office-bound updates are refused and leave preferences intact. An authorized unit move and preference patch apply together. Settings shows the On, Off, saving and conflict states on both form factors and supports retry.","evidence":["docs/plans/workspace-apps/evidence/task-02-review-corrections.md"],"sha256":{"docs/plans/workspace-apps/evidence/task-02-review-corrections.md":"f4e19df900e22ac11a4d2606b099a3ca1eb53c07de1c0b6bf2a6092521867b74","/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/desktop-attempt11/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png":"73841de5e37ef0fc0135cc0cf77057008217ea5241783dfe675e53d8395d0e87","/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/auth-attempt11/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png":"617d916d9fb73b7495b5d5d81d52fb41323b7e5ff7346dfb82f7181747501530","/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/desktop-attempt11/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png":"1f1b69502b6b0acf15821e1607fc9a277f972fda7485e3de12d6251e5558fcce","/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/phone-attempt11/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-light.png":"e9e12ea1fa0e42397b6f9f1a96ddf443ac434a3b6f055c310bf7719448db0169","/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/auth-attempt11/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png":"82bb08d0b34c52c6a8ca53a8abcd8c23a401070237d5fd6e92ab2088dc6db548","/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/phone-attempt11/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-light.png":"ed1cb14e9ccccd8496d2ae82667fdb0cf4233036d203ac99ae524721006640f6"},"resolution":"Reran the affected checks after the shared review corrections.","review":{"desktop/off":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/desktop-attempt11/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png","simplicity":"One switch exposes the current workspace state.","simplicity_verdict":"pass","visual":"The switch and its explanatory text fit the settings group.","visual_verdict":"pass"},"desktop/read-only":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/auth-attempt11/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png","simplicity":"The viewer can read the state and disabled reason.","simplicity_verdict":"pass","visual":"The disabled switch and explanation fit the row.","visual_verdict":"pass"},"desktop/conflict":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/desktop-attempt11/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png","simplicity":"Retry is available with the draft retained.","simplicity_verdict":"pass","visual":"The settings group and retry surface both remain in view.","visual_verdict":"pass"},"phone/off":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/phone-attempt11/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-light.png","simplicity":"One switch exposes the current workspace state.","simplicity_verdict":"pass","visual":"The switch and its explanatory text fit the settings group.","visual_verdict":"pass"},"phone/read-only":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/auth-attempt11/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png","simplicity":"The viewer can read the state and disabled reason.","simplicity_verdict":"pass","visual":"The disabled switch and explanation fit the row.","visual_verdict":"pass"},"phone/conflict":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/phone-attempt11/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-light.png","simplicity":"Retry is available with the draft retained.","simplicity_verdict":"pass","visual":"The settings group and retry surface both remain in view.","visual_verdict":"pass"}}},
{"id":"routes","attempt":3,"revision":"906836a64e8bca288a284e75a908cefb4eeaab04","digest":"45b3cd02d0b154c5457d60b8208a4306536b036b326a4eeecd61b4fb68838ea3","verdict":"pass","observed":"Never-set Threads, plugin and unknown boot keep board state. Disabled boot and SPA entry omit board and task data. Home, sidebar, menu, palette and picker stay scoped, and active settings survive a disabled workspace.","evidence":["docs/plans/workspace-apps/evidence/task-02-review-corrections.md"],"sha256":{"docs/plans/workspace-apps/evidence/task-02-review-corrections.md":"f4e19df900e22ac11a4d2606b099a3ca1eb53c07de1c0b6bf2a6092521867b74","/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/desktop-attempt11/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-1440x900-light.png":"5a6048d72368dd9e389f3ca23bc6b58ebf91335d7872415557ddffa699b8ad1b","/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/desktop-attempt11/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png":"db30f427abbffeb3af5b1b564090a10820893c238a0f94a3da035e93275b1cf5","/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/desktop-attempt11/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png":"2690f95760993a7a70a491ab2a9e89a8ba58e78d23fc5100abe48ac253b720ac","/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/phone-attempt11/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-390x844-light.png":"9be3ca808ad726ced12c290e06a99b81eed2661d2ab33ec86af6e70e68030ca9","/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/phone-attempt11/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png":"77103a83b283ad4c9466e556146be809557ef8880fb3bafb219caebcd9d1be9b","/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/phone-attempt11/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-390x844-light.png":"ab82d1fe9d52d5a31ed832d4749e48333d5b04d502e2ea7eff8901a31ec6bc20"},"resolution":"Reran the affected checks after the shared review corrections.","review":{"desktop/shell":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/desktop-attempt11/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-1440x900-light.png","simplicity":"The page offers one primary chat action.","simplicity_verdict":"pass","visual":"Core Home and its navigation remain within the viewport.","visual_verdict":"pass"},"desktop/picker":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/desktop-attempt11/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png","simplicity":"The picker offers the alternate enabled workspace.","simplicity_verdict":"pass","visual":"The normal workspace rows remain readable.","visual_verdict":"pass"},"desktop/menu":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/desktop-attempt11/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png","simplicity":"Home remains available and Kanban actions disappear.","simplicity_verdict":"pass","visual":"The existing navigation adapts to the available space.","visual_verdict":"pass"},"phone/shell":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/phone-attempt11/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-390x844-light.png","simplicity":"The page offers one primary chat action.","simplicity_verdict":"pass","visual":"Core Home and its navigation remain within the viewport.","visual_verdict":"pass"},"phone/picker":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/phone-attempt11/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png","simplicity":"The picker offers the alternate enabled workspace.","simplicity_verdict":"pass","visual":"The normal workspace rows remain readable.","visual_verdict":"pass"},"phone/menu":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/phone-attempt11/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-390x844-light.png","simplicity":"Home remains available and Kanban actions disappear.","simplicity_verdict":"pass","visual":"The existing navigation adapts to the available space.","visual_verdict":"pass"}}},
{"id":"detail","attempt":3,"revision":"906836a64e8bca288a284e75a908cefb4eeaab04","digest":"45b3cd02d0b154c5457d60b8208a4306536b036b326a4eeecd61b4fb68838ea3","verdict":"pass","observed":"Cold plugins get an authorized creation context for unset, On and Off, and warm plugin navigation from disabled Home fetches it without board data. The real task action accepts the resulting IDs and repeats idempotently. Direct links, workflow editing, task return and Threads recovery also passed.","evidence":["docs/plans/workspace-apps/evidence/task-02-review-corrections.md"],"sha256":{"docs/plans/workspace-apps/evidence/task-02-review-corrections.md":"f4e19df900e22ac11a4d2606b099a3ca1eb53c07de1c0b6bf2a6092521867b74","/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/desktop-attempt11/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-detail.png":"b220166c4fc44e34ca11d0d1bc2df020f4b3de1fa92b5ad47b3e96e39ab94253","/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/desktop-attempt11/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png":"93ccc1ffb00c2113bd33e2873734b713e2d30a6e688690791b37d5fdbb6e405e","/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/desktop-attempt11/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png":"1250fb56b9b5743a2756f77812632a1c7dd2bf4e7f93c15310fab29b49e24e8e","/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/phone-attempt11/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-detail.png":"a954a4c4e3f39483b6dd47b0b0da82ec32286748fb7dce4c547a432193e422fe","/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/phone-attempt11/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png":"4264a6d0e55b88b7c116e774b89907055873baca40883254f2d8e2c8fb05322b","/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/phone-attempt11/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png":"88a94bd4dd1a3cb725be4418de5a2b7c1dde723fe6b55a7d555bc31f922e2e84"},"resolution":"Reran the affected checks after the shared review corrections.","review":{"desktop/task":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/desktop-attempt11/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-detail.png","simplicity":"The direct link opens its authorized session.","simplicity_verdict":"pass","visual":"The existing session layout remains in place.","visual_verdict":"pass"},"desktop/return":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/desktop-attempt11/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png","simplicity":"The return action reaches the workspace Home.","simplicity_verdict":"pass","visual":"The Home heading and chat action remain visible.","visual_verdict":"pass"},"desktop/restored":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/desktop-attempt11/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png","simplicity":"Re-enabling restores saved Threads.","simplicity_verdict":"pass","visual":"The normal Threads navigation and listing remain visible.","visual_verdict":"pass"},"phone/task":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/phone-attempt11/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-detail.png","simplicity":"The direct link opens its authorized session.","simplicity_verdict":"pass","visual":"The existing session layout remains in place.","visual_verdict":"pass"},"phone/return":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/phone-attempt11/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png","simplicity":"The return action reaches the workspace Home.","simplicity_verdict":"pass","visual":"The Home heading and chat action remain visible.","visual_verdict":"pass"},"phone/restored":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/phone-attempt11/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png","simplicity":"Re-enabling restores saved Threads.","simplicity_verdict":"pass","visual":"The normal Threads navigation and listing remain visible.","visual_verdict":"pass"}}},
{"id":"history","attempt":3,"revision":"906836a64e8bca288a284e75a908cefb4eeaab04","digest":"45b3cd02d0b154c5457d60b8208a4306536b036b326a4eeecd61b4fb68838ea3","verdict":"pass","observed":"Disabled Home reopens both Quick Chats, preserves the original message and does not add a chat.","evidence":["docs/plans/workspace-apps/evidence/task-02-review-corrections.md"],"sha256":{"docs/plans/workspace-apps/evidence/task-02-review-corrections.md":"f4e19df900e22ac11a4d2606b099a3ca1eb53c07de1c0b6bf2a6092521867b74","/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/desktop-attempt11/settings-workspace-apps-ka-0ad62-n-interim-Home-after-reload-chromium/quick-chat-history.png":"eed42290c76ee0fd50c5665b06ad9dddc7be6c9c54b37682a76639a4abc9d9eb","/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/phone-attempt11/settings-mobile-workspace--ac45f-n-interim-Home-after-reload-mobile-chrome/quick-chat-history.png":"edf2f0aa3fd851cb90b753b7d2e146da11245aad77ca54a2a552cf0dc7d82984"},"resolution":"Reran the affected checks after the shared review corrections.","review":{"desktop/history":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/desktop-attempt11/settings-workspace-apps-ka-0ad62-n-interim-Home-after-reload-chromium/quick-chat-history.png","simplicity":"Both existing chats appear in the launcher.","simplicity_verdict":"pass","visual":"The existing tabs and conversation fit the shared chat surface.","visual_verdict":"pass"},"phone/history":{"capture":"/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/phone-attempt11/settings-mobile-workspace--ac45f-n-interim-Home-after-reload-mobile-chrome/quick-chat-history.png","simplicity":"Both existing chats appear in the launcher.","simplicity_verdict":"pass","visual":"The existing tabs and conversation fit the shared chat surface.","visual_verdict":"pass"}}},
{"id":"routes","attempt":4,"revision":"9c947197645432768e36e6d83b0039d40b939659","digest":"d9d34ae2b555f300817492a2385bdd23c3f9fe9d64e6c7d401d074ec0e1f941b","verdict":"fail","observed":"The phone matrix passed. Chromium did not find the default utility row on the live Off Home sidebar because the layout renderer also owns the projected default.","evidence":["docs/plans/workspace-apps/evidence/task-02-visual-corrections.md"],"sha256":{"docs/plans/workspace-apps/evidence/task-02-visual-corrections.md":"8a9c5d9aca54ad18c3737dcbade33b552450612008d7d1418849b404ad2f04bf"},"resolution":"Kept the failed check and verified the default and custom layout branches before rebuilding."},
{"id":"detail","attempt":4,"revision":"5c572ea30842965bed8395c8a34a32965bcc1756","digest":"8bd957fde0a247aebfa16981dbec37c40303045872eb4303f3a4a447c3f3ed1b","verdict":"fail","observed":"The desktop session-only recovery URL check expired and reported the expected canonical task and session URL in its timeout output.","evidence":["docs/plans/workspace-apps/evidence/task-02-visual-corrections.md"],"sha256":{"docs/plans/workspace-apps/evidence/task-02-visual-corrections.md":"8a9c5d9aca54ad18c3737dcbade33b552450612008d7d1418849b404ad2f04bf"},"resolution":"Kept the grouped result and ran the exact desktop recovery case again on the same build."},
{"id":"save","attempt":5,"revision":"5c572ea30842965bed8395c8a34a32965bcc1756","digest":"8bd957fde0a247aebfa16981dbec37c40303045872eb4303f3a4a447c3f3ed1b","verdict":"pass","observed":"Fresh create and update event versions support conditional saves. The clone response, event and readback agree. Invalid, stale, unauthorized and Office-bound updates are refused and leave preferences intact. An authorized unit move and preference patch apply together. Settings shows the On, Off, unsaved, saving and conflict states on both form factors, aligns the Kanban icon and keeps the full phone card visible.","evidence":["docs/plans/workspace-apps/evidence/task-02-visual-corrections.md"],"sha256":{"docs/plans/workspace-apps/evidence/task-02-visual-corrections.md":"8a9c5d9aca54ad18c3737dcbade33b552450612008d7d1418849b404ad2f04bf","/root/.cache/kdev-control/runs/6215v13/1.png":"a24625c983a276b6935dd40b8886ad5b20f987a73a59a09961a9c021c91a99bb","/root/.cache/kdev-control/runs/6215v13/2.png":"6531bd8d47d531cb9a3ef308fed8f2f95bdb317c698c4b6b9f5036df7724f44f","/root/.cache/kdev-control/runs/6215v13/3.png":"631c3f3a78db8300c69685d94d30990fbd611972b0b48c8f18d8b73daf0dab6c","/root/.cache/kdev-control/runs/6215v13/4.png":"e3becc18038db70f76aca2ec6ec98e610e27a8b405aa33e2d77c0ec97f96cb6c","/root/.cache/kdev-control/runs/6215v13/5.png":"e60e3da4fd79593f0ac79ff1cec0a0e22d1e41beac9857fd549483b5861c5147","/root/.cache/kdev-control/runs/6215v13/6.png":"c2f14b0a8360c483fcb0d36397bd907e79d09c9024d71d6c58468e384edd0de4"},"resolution":"Replayed affected checks after the coordinator visual corrections.","review":{"desktop/off":{"capture":"/root/.cache/kdev-control/runs/6215v13/1.png","simplicity":"One labeled switch.","simplicity_verdict":"pass","visual":"The row and switch fit.","visual_verdict":"pass"},"desktop/read-only":{"capture":"/root/.cache/kdev-control/runs/6215v13/2.png","simplicity":"State and reason are readable.","simplicity_verdict":"pass","visual":"The reason fits the row.","visual_verdict":"pass"},"desktop/conflict":{"capture":"/root/.cache/kdev-control/runs/6215v13/3.png","simplicity":"Retry keeps the draft.","simplicity_verdict":"pass","visual":"The retry bar is visible.","visual_verdict":"pass"},"phone/off":{"capture":"/root/.cache/kdev-control/runs/6215v13/4.png","simplicity":"One labeled switch.","simplicity_verdict":"pass","visual":"The row and switch fit.","visual_verdict":"pass"},"phone/read-only":{"capture":"/root/.cache/kdev-control/runs/6215v13/5.png","simplicity":"State and reason are readable.","simplicity_verdict":"pass","visual":"The reason fits the row.","visual_verdict":"pass"},"phone/conflict":{"capture":"/root/.cache/kdev-control/runs/6215v13/6.png","simplicity":"Retry keeps the draft.","simplicity_verdict":"pass","visual":"The retry bar is visible.","visual_verdict":"pass"}}},
{"id":"routes","attempt":5,"revision":"5c572ea30842965bed8395c8a34a32965bcc1756","digest":"8bd957fde0a247aebfa16981dbec37c40303045872eb4303f3a4a447c3f3ed1b","verdict":"pass","observed":"Never-set Threads, plugin and unknown boot keep board state. Disabled boot and SPA entry omit board and task data. The default desktop utilities stay immediately above Home with one Quick Chat and one Quick terminal. Saved actions retain their configured positions. Both Home modes, the sidebar, phone menu, palette and picker stay scoped. The phone chat action keeps a 44px target.","evidence":["docs/plans/workspace-apps/evidence/task-02-visual-corrections.md"],"sha256":{"docs/plans/workspace-apps/evidence/task-02-visual-corrections.md":"8a9c5d9aca54ad18c3737dcbade33b552450612008d7d1418849b404ad2f04bf","/root/.cache/kdev-control/runs/6215v13/7.png":"15a1ce7d8c4e12856ac1e3852fc6cabf16a0017e2642cbcc7a77a10cf8eb6595","/root/.cache/kdev-control/runs/6215v13/8.png":"d4aa7181c59fddfce1f76703e994f035416ad2e117323b8316820d87b13e68fa","/root/.cache/kdev-control/runs/6215v13/9.png":"230d7e9c7b2e9be1e4dbf21af4701c4dc4a8a60a042be4b14d7263c3ccb1c02f","/root/.cache/kdev-control/runs/6215v13/10.png":"f4480ada08f038e2566ddfa50dfb0d21caf5379e47bd8b87a639de21668f5997","/root/.cache/kdev-control/runs/6215v13/11.png":"ca34e591045545291c457af81864821cac451807c9ddcd2d04b92b78dc2b7c19","/root/.cache/kdev-control/runs/6215v13/12.png":"ab82d1fe9d52d5a31ed832d4749e48333d5b04d502e2ea7eff8901a31ec6bc20"},"resolution":"Replayed affected checks after the coordinator visual corrections.","review":{"desktop/shell":{"capture":"/root/.cache/kdev-control/runs/6215v13/7.png","simplicity":"One primary chat action.","simplicity_verdict":"pass","visual":"Home and navigation fit.","visual_verdict":"pass"},"desktop/picker":{"capture":"/root/.cache/kdev-control/runs/6215v13/8.png","simplicity":"An enabled workspace is selectable.","simplicity_verdict":"pass","visual":"The picker rows fit.","visual_verdict":"pass"},"desktop/menu":{"capture":"/root/.cache/kdev-control/runs/6215v13/9.png","simplicity":"Home remains available.","simplicity_verdict":"pass","visual":"The navigation fits.","visual_verdict":"pass"},"phone/shell":{"capture":"/root/.cache/kdev-control/runs/6215v13/10.png","simplicity":"One primary chat action.","simplicity_verdict":"pass","visual":"Home and navigation fit.","visual_verdict":"pass"},"phone/picker":{"capture":"/root/.cache/kdev-control/runs/6215v13/11.png","simplicity":"An enabled workspace is selectable.","simplicity_verdict":"pass","visual":"The picker rows fit.","visual_verdict":"pass"},"phone/menu":{"capture":"/root/.cache/kdev-control/runs/6215v13/12.png","simplicity":"Home remains available.","simplicity_verdict":"pass","visual":"The navigation fits.","visual_verdict":"pass"}}},
{"id":"detail","attempt":5,"revision":"5c572ea30842965bed8395c8a34a32965bcc1756","digest":"8bd957fde0a247aebfa16981dbec37c40303045872eb4303f3a4a447c3f3ed1b","verdict":"pass","observed":"Cold plugins get an authorized creation context for unset, On and Off, and warm plugin navigation from disabled Home fetches it without board data. The real task action accepts the resulting IDs and repeats idempotently. Direct links, workflow editing, task return and Threads recovery also passed.","evidence":["docs/plans/workspace-apps/evidence/task-02-visual-corrections.md"],"sha256":{"docs/plans/workspace-apps/evidence/task-02-visual-corrections.md":"8a9c5d9aca54ad18c3737dcbade33b552450612008d7d1418849b404ad2f04bf","/root/.cache/kdev-control/runs/6215v13/13.png":"a09baa97179aedfe62fc1a64da68c3a1c2d0dc91f61c257b05b69b42bfe95bed","/root/.cache/kdev-control/runs/6215v13/14.png":"962b5d802786f1cb166d0b86f8b7f9f99f658c34bbeb35244e1eb61ae8d20caa","/root/.cache/kdev-control/runs/6215v13/15.png":"71fcc398b04873572f2ee693681c40bca2f4035d9e6d952c2a2bee103de6090c","/root/.cache/kdev-control/runs/6215v13/16.png":"d2615375c9de238f71dd528486d29b310049aa39bc2959d49d6b76cc1f9cf056","/root/.cache/kdev-control/runs/6215v13/17.png":"dbe8189cf6179f64794d64338e1110d3344d1dfbc8747021b8f53c7136fd2911","/root/.cache/kdev-control/runs/6215v13/18.png":"88a94bd4dd1a3cb725be4418de5a2b7c1dde723fe6b55a7d555bc31f922e2e84"},"resolution":"Replayed affected checks after the coordinator visual corrections.","review":{"desktop/task":{"capture":"/root/.cache/kdev-control/runs/6215v13/13.png","simplicity":"The direct link opens its session.","simplicity_verdict":"pass","visual":"The return affordance is visible.","visual_verdict":"pass"},"desktop/return":{"capture":"/root/.cache/kdev-control/runs/6215v13/14.png","simplicity":"Return opens scoped Home.","simplicity_verdict":"pass","visual":"The chat action is visible.","visual_verdict":"pass"},"desktop/restored":{"capture":"/root/.cache/kdev-control/runs/6215v13/15.png","simplicity":"Saved Threads returns.","simplicity_verdict":"pass","visual":"Listing controls are visible.","visual_verdict":"pass"},"phone/task":{"capture":"/root/.cache/kdev-control/runs/6215v13/16.png","simplicity":"The direct link opens its session.","simplicity_verdict":"pass","visual":"The return affordance is visible.","visual_verdict":"pass"},"phone/return":{"capture":"/root/.cache/kdev-control/runs/6215v13/17.png","simplicity":"Return opens scoped Home.","simplicity_verdict":"pass","visual":"The chat action is visible.","visual_verdict":"pass"},"phone/restored":{"capture":"/root/.cache/kdev-control/runs/6215v13/18.png","simplicity":"Saved Threads returns.","simplicity_verdict":"pass","visual":"Listing controls are visible.","visual_verdict":"pass"}}},
{"id":"history","attempt":4,"revision":"5c572ea30842965bed8395c8a34a32965bcc1756","digest":"8bd957fde0a247aebfa16981dbec37c40303045872eb4303f3a4a447c3f3ed1b","verdict":"pass","observed":"Disabled Home reopens both Quick Chats, preserves the original message and does not add a chat.","evidence":["docs/plans/workspace-apps/evidence/task-02-visual-corrections.md"],"sha256":{"docs/plans/workspace-apps/evidence/task-02-visual-corrections.md":"8a9c5d9aca54ad18c3737dcbade33b552450612008d7d1418849b404ad2f04bf","/root/.cache/kdev-control/runs/6215v13/19.png":"a7edb36f9e6aa0bf0c3608bf623c7ee901daaf11ae5af89cb4219579cebbdcbe","/root/.cache/kdev-control/runs/6215v13/20.png":"1a2c57c163eae925261a90ada36810832ee8ded1b769033abe17538b2bcab832"},"resolution":"Replayed affected checks after the coordinator visual corrections.","review":{"desktop/history":{"capture":"/root/.cache/kdev-control/runs/6215v13/19.png","simplicity":"Both chats can be reopened.","simplicity_verdict":"pass","visual":"Tabs and messages fit.","visual_verdict":"pass"},"phone/history":{"capture":"/root/.cache/kdev-control/runs/6215v13/20.png","simplicity":"Both chats can be reopened.","simplicity_verdict":"pass","visual":"Tabs and messages fit.","visual_verdict":"pass"}}}
]
```
