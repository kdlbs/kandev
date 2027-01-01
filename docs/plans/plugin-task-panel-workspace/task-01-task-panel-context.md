---
id: "01-task-panel-context"
title: "Supply the task workspace to plugin panels"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-PLUGINS-001
acceptance_criteria:
  - AC-PLUGINS-PLUGINS-001.23
  - AC-PLUGINS-PLUGINS-001.24
  - AC-PLUGINS-PLUGINS-001.25
system_design:
  - ../../specs/plugins/system-design/plugins-03.md
---

# Task 01: Supply the task workspace to plugin panels

## Summary

Add a required `workspaceId` to the context and props for desktop and phone
task panels. Reuse the live task projection so an accepted workspace transfer
updates panel visibility and props in the open task view.

## In scope

- Extend `PluginTaskPanelContext` in the public SDK. Keep the web types as SDK
  aliases. Pass a single resolved context to each predicate and its component.
- Make the current task ID and workspace ID available from `TaskLayout`.
  If the context task ID differs from the displayed task ID, defer the context.
  Use the live workspace field in `taskOverview.byId[taskId]` first. Use the
  matching layout task pair as the fallback.
- Use the same context resolution in `PluginTaskPanel`, the desktop add-panel
  menu, and `SessionMobileBottomNav`. Pass the phone context to
  `PluginPanelPicker` for option filtering. Continue to show built-in tools
  under their existing conditions.
- Update the task panel entries in `PLUGIN-API.md` and the public plugin
  authoring guide. Tell authors to use the task workspace for its settings
  and set the host minimum when the plugin requires the field.

## Out of scope

- Changes to the transfer API, workspace selection, plugin installation,
  panel revocation, or layout persistence.
- Changes to the integration navigation contract in issue #5684.

## Acceptance

- Desktop discovery, phone discovery, and the renderer supply the same
  workspace for the displayed task. While its workspace is unknown, the
  host defers plugin visibility calls and component renders.
- Without a page reload, a transfer publishes the new workspace ID to
  visibility and to a component that still qualifies. Panels whose predicate
  rejects the new workspace use the existing unavailable state.
- Previous plugin consumer shapes compile and existing mounted panels keep
  their identity. A plugin that omits `visible` still appears for a known task.

## ASCII UI preview

~~~text
UI-01 Desktop   [+] -> Workspace Notes -> dockview tab
UI-02 Phone     [Panels] -> Workspace Notes -> full-height panel
~~~

The row appears for a task in workspace A and is absent for a task in B.
See the [plan preview](plan.md#ascii-ui-preview) for both states and the
existing touch surface. It covers `AC-PLUGINS-PLUGINS-001.23` and `.24`.

## Verification

Extend the `PluginTaskPanel` props test as **supplies the task workspace in the
desktop/mobile panel**. Give the fixture task workspace A and the active
workspace B. Check the `visible` argument and the rendered props. Run the
case before the fix to reproduce the missing field. Update the live task row
with the same task and session IDs. Check the refreshed props and a
rejecting predicate. Cover an absent overview with a matching layout task.
Cover missing workspace data with a layout pair for a different task.

Extend the existing desktop menu and phone navigation and picker suites for
workspace filtering. Keep cases for plugins without a predicate and for
phone tools that use the same Panels button.

Add an opt-in fixture panel in the existing E2E bundle with a workspace
allowlist supplied through Playwright's init script. Have it show the
received workspace ID in a test attribute. Keep the default Notes panel
available to the existing tests. On desktop, use `seedWorkspaceMove`,
`transferBody`, and `apiClient.transferTask` to move the open task.
Wait for the canonical task GET and check the same route, the updated
eligibility, and the stale content removal. On phone, use touch to open the
Panels sheet and select the scoped panel. Check both workspaces and retain
the current touch target checks. Compare the rendered result with the plan
preview.

Extend the existing packed-consumer fixture to read `workspaceId` as a
`string` in both public callback types. Include a registration whose
component references only older props.

~~~bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps && pnpm --filter @kandev/web exec vitest run \
  components/task/plugin-task-panel.test.tsx \
  components/task/dockview-add-panel-items.test.tsx \
  components/task/mobile/session-mobile-bottom-nav.test.tsx \
  components/task/mobile/plugin-panel-picker.test.tsx \
  components/task/mobile/session-mobile-layout.test.tsx \
  lib/plugins/sdk-contract.test.ts \
  lib/ws/handlers/task-transfer.test.ts)
(cd apps && pnpm --filter @kdlbs/plugin-sdk typecheck)
node scripts/pluginsdk/sync-record.mjs --check
node scripts/release/plugin-sdk.mjs --check
node scripts/pluginsdk/consumer-smoke.mjs --mode local
(cd apps/web && pnpm e2e:run --project chromium tests/plugins/plugin-task-panel.spec.ts)
(cd apps/web && pnpm e2e:run --no-build --project mobile-chrome tests/plugins/mobile-plugin-task-panel.spec.ts)
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
git diff --check
~~~

Run the mobile command against the Vite build and plugin fixture from the
desktop command. If the source changes, run the desktop build again first.

## Files likely touched

- `apps/packages/plugin-sdk/src/index.ts`
- `apps/packages/plugin-sdk/test/packed-consumer.node.mjs`
- `pluginsdk/sdk-release.json`, `apps/packages/plugin-sdk/sdk-release.json`,
  and `apps/packages/plugin-sdk/package.json` for the shared SDK version.
- `apps/web/components/task/task-layout.tsx` and a shared task panel context
  module in `apps/web/components/task/`
- `apps/web/components/task/plugin-task-panel.tsx` and
  `dockview-add-panel-items.tsx`, with their existing tests
- `apps/web/components/task/mobile/session-mobile-bottom-nav.tsx` and
  `plugin-panel-picker.tsx`, with their existing tests
- `apps/web/e2e/tests/plugins/plugin-task-panel.spec.ts` and
  `mobile-plugin-task-panel.spec.ts`
- `apps/web/e2e/fixtures/plugins/prompt-history-plugin/bundle.js`. Regenerate
  the packaged fixture at `apps/backend/cmd/plugin-fixture/fixture-package/ui/bundle.js`.
- `docs/plans/plugins/PLUGIN-API.md` and `docs/public/plugins-authoring.md`

## Dependencies

The existing task workspace transfer and reconciliation path supplies the
destination task record. This work order has no prerequisite work order.

## Risks

An open route can retain its original task detail across a transfer. Prefer
the accepted live workspace for the exact task ID. A workspace value from
another task or the global workspace selection would apply the wrong
integration settings.

## Parallelism

`sequential`

## Inputs

- [Plugin system requirement](../../specs/plugins/requirements/plugins.md#req-plugins-plugins-001-plugin-system)
- [Task panel workspace design](../../specs/plugins/system-design/plugins-03.md#task-panel-workspace-context)
- [Transfer reconciliation](../../specs/tasks/system-design/cross-workspace-task-transfer.md#client-reconciliation)
- [Task panel contract](../plugins/PLUGIN-API.md)

## Results

Implemented the required `workspaceId` field on `PluginTaskPanelContext` and
`PluginTaskPanelProps`; existing registrations remain compatible because the
host supplies it, while direct context or props construction adds it. A shared `task-panel-context.tsx` provider and hook
resolve the displayed task's workspace from the live `taskOverview.byId` record
first, then from the matching `TaskLayout` pair, and defer while it is unknown.
A layout that names a different task defers before either workspace source is
accepted, so an outgoing surface cannot borrow the incoming task's context.
Each visibility predicate receives its own shallow context copy, keeping
predicate mutations out of later predicates, component props, and the mounted
conversation scope. Desktop add-panel discovery, phone Panels navigation and
picker, and the mounted panel use that context. An accepted transfer
re-evaluates the predicate and updates component props without a reload.

Verification:

- Focused Vitest run: 7 files, 139 tests passed, including
  `session-mobile-layout.test.tsx`, predicate isolation, mismatched-layout
  deferral, and task-transfer reconciliation.
- `pnpm --filter @kandev/web run lint` and `run typecheck` passed.
- `pnpm --filter @kdlbs/plugin-sdk typecheck` and `pnpm test` passed. A packed
  SDK tarball compiled the updated consumer shapes, including a legacy
  registration that does not read `workspaceId`.
- Public-documentation tests and validator, specification catalog validation,
  and specification lint passed.
- Playwright passed the desktop scoped-panel transfer spec (`chromium`) in the
  host E2E harness and the phone workspace-scoped picker/panel spec
  (`mobile-chrome`) against the same build. The fixture panel is registered
  only when the test supplies its workspace allowlist.
- The original implementation run passed a direct packed-SDK consumer
  compile with the available Node version.

CI fixup updated the shared SDK version to draft `0.7.0`. The two record
checks passed with the packaging versions in `scripts/pluginsdk/pack-config.json`.
All nine tests in `scripts/pluginsdk/sync-record.test.mjs` and
`scripts/release/plugin-sdk.test.mjs` passed under those same versions.
