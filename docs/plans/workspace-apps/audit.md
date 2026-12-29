# Navigation audit at 8c3c89b04dd7

Task HEAD, main and origin/main matched at inspection. Static source audit.
Paths below are relative to apps/web unless prefixed B for apps/backend/internal.
A search of web files excluding *.test.* (including E2E and comments) for literal features.office or useFeature("office")
matched 17 files. That excludes indirect mode consumers. The main cost is the
number of independent decisions about where Home goes.

## Cold and warm paths

- B/webapp/shell.go:38-65 injects data into the SPA HTML and distinguishes
  the app-state path. B/webapp/routes.go:84-88 distinguishes Home, Threads
  and Tasks. B/backendapp/boot_state.go:110-132 sends Home, Threads and
  unknown URLs (including plugin URLs) through addHomeKanbanRouteState.
  Lines 314-379 choose readable query, cookie, settings or first workspace,
  load workflows, repositories and board snapshots. Lines 394-405 exclude
  Office workflows. Lines 751-756 emit kanbanMulti and kanban.
  src/boot-payload.ts:196-199 recognizes both during hydration.
- Tasks loads separately in both initial state and route data
  (B/backendapp/boot_state.go:120-122,149-155,
  B/backendapp/boot_state_routes.go:18-49 including the workspace alias).
  Task detail has its own data branch at B/backendapp/boot_state.go:147-148.
  The SSR mapper lib/ssr/session-page-state.ts:140-148 still puts one
  task and workflow steps in kanban. Removing that slice breaks core.
- src/spa-routes.tsx:186-205 tries overview, detail, static, nested and
  plugin routes before falling through to Kanban even on an unknown URL.
  src/spa-top-level-routes.ts:5-6 handles /tasks and /threads separately.
  src/spa-routes.tsx:310-338 parses detail and board query hints.
  lib/links.ts:11-18,55-67 distinguishes /t/:id and /tasks/:id.
- src/kanban-route.tsx:53-94 validates explicit workspace candidates but
  prefers a regular workspace without a signal. It replaces Office mismatches
  even after server hydration. Lines 104-125,152-206,313-331 skip hydrated
  reads or fetch workspace context before rendering. Gating the final render
  leaves fetches and redirects alive.
- B/backendapp/boot_state_mappers.go:34 and lib/ssr/user-settings.ts:54,368
  map startup_page (default task_overview). components/settings/appearance-settings-state.ts:65-66
  writes it. lib/startup-page.ts:16-70 distinguishes explicit overview,
  task/session/workflow hints, last_task, threads and remembered listing.
  app/page-client.tsx:35-58,77-81 replaces after recent task resolution.
  Lines 60-71,93-98 gate onboarding on local completion, phone and graph
  focus. components/onboarding-dialog.tsx:27-31 combines agents and templates.

## Ways back into a board

- lib/navigation/workspace-home.ts:5-28 picks Office by binding, then
  Threads or overview. components/app-sidebar/app-sidebar-header.tsx:41-52
  builds the brand link, app-sidebar-primary-nav.tsx:31-48 in that directory
  builds Home, app-sidebar-workspace-picker.tsx:134-168 branches again on
  switch and line 235 counts overview candidates. app-sidebar-footer.tsx:324-334
  and components/settings/settings-close-button.tsx:18-27 prefer return URLs.
  components/task/mobile/session-mobile-top-bar.tsx:492 links straight to overview.
- components/app-sidebar/app-sidebar.tsx:87-150 treats non-Office as Kanban
  for default sections and the task list. Lines 268-275 keep workflows and
  Office collections warm. components/app-sidebar/sidebar-layout-navigation.tsx:115-119,174
  separately filters saved nodes. components/app-sidebar/app-sidebar-new-task-item.tsx:136-156
  selects a dialog and reads board steps.
- lib/navigation/core-destinations.ts:63-109 declares Home, Tasks and Threads,
  including a workspace-less palette fallback. components/global-commands.tsx:44-52,239-245,274-285
  adds archive separately and mounts core, integration and plugin shortcuts.
  components/homepage-commands.tsx:28-77 registers creation and view commands.
  components/task/new-task-button.tsx:42-57 also binds NEW_TASK.
  lib/keyboard/shortcut-overrides.ts:61 declares its configurable row.
- components/navigation/app-nav-sheet.tsx:170 and components/kanban/mobile-menu-sheet.tsx:340
  share components/navigation/app-nav-sections.tsx:168-172,233-248.
  Phone combines listings under Home and adds New Task outside the manifest.
  Sidebar-only filtering misses both these actions and the palette.

## Data and extension boundaries

- B/task/service/service_tasks.go:1073-1101 requires a workflow belonging
  to the workspace for ordinary persistent tasks. Office resolves its own
  at lines 483-485. Automation runs and agent projects also have exceptions.
  Ephemeral tasks must omit workflow. No rendered board is required.
  B/task/handlers/task_http_handlers.go:3203-3214 creates ephemeral Quick Chat.
  components/quick-chat/quick-chat-modal.tsx:239,416-430 owns setup,
  draft and modal state. components/quick-chat/quick-chat-setup.tsx:189-246
  resolves profile, environment and actions. Reuse this path.
- B/backendapp/main.go:1987,2044 and B/backendapp/boot_state_office.go:15-41
  gate Office services and boot. Lines 48-77 select bound workspaces via
  cookies and settings. src/office-routes.tsx:85-113,133-141,216-248 adds
  client gating, onboarding, setup and selection. Lines 59-80,192-197
  include workspace settings and task detail. hooks/use-in-office.ts:21-25
  falls back to Kanban when unavailable. lib/workspaces/workspace-type.ts:7-9
  derives type from office_workflow_id. Changing that field would change
  domain identity. hooks/use-office-workspace-data.ts:36-68 loads collections.
- components/app-sidebar/sections/settings/settings-menu-sections.ts:91-149
  defines static groups and a Plugins row. lib/settings-discovery/resolve.ts:198-239,259
  enumerates plugin pages and keybindings alongside dynamic entries.
  lib/settings-discovery/catalog/preferences.ts:155-160 indexes startup.
  src/settings-routes.tsx:148-161,290,439-442 owns canonical routes and redirects.
  lib/plugins/registry.ts:371-386,415,457 already registers routes, settings,
  slots and keybindings. No new runtime is required.
- B/task/service/service_resources.go:224-257 checks update authorization
  and optional expected timestamp, updates fields and publishes WorkspaceUpdated.
  B/task/service/service_errors_authz.go:80-84 separates configuration from
  management. B/task/models/models.go:2026-2053 has Office binding but no
  app preference. This makes persistence a genuine part of the first slice.
- app/actions/workspaces.ts:106-132 and
  app/settings/workspace/workspace-edit-client.tsx:399-408 use PATCH for
  workspace saves. B/task/handlers/workspace_handlers.go:179-201 does
  not yet forward an expected timestamp. The deletion route depends on
  installation support for Office cleanup. Keep that capability check
  intact. app/tasks/[id]/kanban-task-shell.tsx:61-65,77-86 separately
  exposes the Office cross-link. app/office/tasks/[id]/task-identifier-redirect.tsx:28-58
  resolves human identifiers. Both need workspace-aware destinations.
- components/page-topbar.tsx:640 and components/task/task-page-content.tsx:221
  default to overview. hooks/use-task-removal.ts:502,
  hooks/task-removal-coordinator.ts:364,431 and
  lib/ws/handlers/task-lifecycle-side-effects.ts:44 independently return to
  it after removal. lib/links.ts:80-87,95-101 encodes archive as a Tasks
  query and Threads can carry both task and session identifiers.
