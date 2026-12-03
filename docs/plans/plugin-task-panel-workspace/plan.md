---
created: 2026-12-03
status: done
requirements:
  - REQ-PLUGINS-PLUGINS-001
system_design:
  - ../../specs/plugins/system-design/plugins-03.md
legacy_specs: []
---

# Fix plan for plugin task panel workspace context

## Overview

Give plugin task panels the workspace of the task on screen. Plugins can use
this ID for workspace settings when they decide to offer a panel or load its
content. [GitHub issue #5685](https://github.com/kdlbs/kandev/issues/5685)

The public SDK omits `workspaceId` from `PluginTaskPanelContext`. The desktop
menu, phone navigation, phone picker, and shared panel renderer each build a
context that omits that field. `PluginTaskPanelProps` inherits the omission.

On main at `862dcfeb1eea`, a temporary Vitest probe put the displayed task in
workspace A and set workspace B as active. It called the real host renderer
with a plugin that accepted the panel. Both desktop and mobile cases failed
because the predicate and component received no `workspaceId`. All 28
existing transfer reconciliation tests passed. A second temporary probe
confirmed that reconciliation writes the destination ID into
`taskOverview.byId[taskId].workspaceId` while the detail route stays open.
Both probes were removed.

## Scope

One work order covers the SDK field, the web host, the contract docs, and
focused tests. The plugin system owns the SDK and its desktop and mobile
contribution paths. [Plugin requirements](../../specs/plugins/requirements/plugins.md#req-plugins-plugins-001-plugin-system)

The work order uses the shipped workspace transfer path as an input.
Per-workspace integration navigation has its own issue.
[GitHub issue #5684](https://github.com/kdlbs/kandev/issues/5684)

## Technical approach

1. Define the field in the public SDK. The host already aliases the SDK type.
2. Resolve a context from the displayed task and its workspace. Use the
   task's live overview first and the matching layout task detail during
   hydration or a workspace switch.
3. Use that context in desktop discovery, phone discovery, and the mounted
   panel. Reuse the current predicate check, fallback, and panel IDs.
4. Update the plugin API reference and authoring guide with the host behavior.
   Record the field as a required context addition: existing registrations stay
   compatible because the host supplies it, but plugin tests that construct the
   context or props directly must add it.

See the [plugin system design](../../specs/plugins/system-design/plugins-03.md#task-panel-workspace-context)
and [transfer reconciliation design](../../specs/tasks/system-design/cross-workspace-task-transfer.md#client-reconciliation).

## ASCII UI preview

Workspace A enables the fixture panel. Workspace B disables it. These views
show the effect of opening a task from another workspace or transferring the
open task. `Workspace Notes` is a test fixture title. The plugin supplies the
name and content of its panel.

~~~text
UI-01 Desktop workbench
Task in A   [+] -> Add panel > Workspace Notes -> dockview panel
Task in B   [+] -> Add panel > other panel rows

UI-02 Phone task view
Task in A   [Chat ... Panels] -> Panels sheet > Workspace Notes
                          tap -> full-height panel
Task in B   [Chat ... Panels] -> Panels sheet > other panel rows
~~~

The phone reuses the scrollable `MobilePickerSheet` and fixed bottom
navigation. An existing row such as Port Forwarding can keep Panels available
in workspace B. The checks exercise the dockview row and the phone picker
with `AC-PLUGINS-PLUGINS-001.23` and `.24`.

## Tests

- `AC-PLUGINS-PLUGINS-001.23` — Extend `PluginTaskPanel` tests to check the
  field in both callback inputs with a different active workspace. Cover
  matching layout task data and the unresolved workspace state.
- `AC-PLUGINS-PLUGINS-001.24` — Change accepted task workspace data with the
  same task and session IDs. Check that the component sees the new workspace
  while visible and that a rejecting predicate hides its content.
- `AC-PLUGINS-PLUGINS-001.25` — Reuse panel tests for registrations without
  the new field in their callback logic. Check the packed SDK from an
  independent consumer.

## E2E tests

| Project | Existing spec | Regression |
| --- | --- | --- |
| `chromium` | `plugins/plugin-task-panel.spec.ts` | Open the scoped fixture panel on a deep-linked task. Check its workspace prop. Transfer the task and check that the existing panel content and add-panel row respect the new workspace. |
| `mobile-chrome` | `plugins/mobile-plugin-task-panel.spec.ts` | Open the scoped panel from Panels on an enabled task. Check the workspace prop on the full-height panel. Open a disabled task and check that the picker omits the row. |

Both specs also run the existing Notes panel checks for
`AC-PLUGINS-PLUGINS-001.25`. See [the work order](task-01-task-panel-context.md)
for exact commands and traceability.

## Work orders

- [x] [Task 01: Supply the task workspace to plugin panels](task-01-task-panel-context.md)

## Verification results

The specification catalog, specification linter, and all 36 linter tests
passed. The PR documentation coverage preflight accepted this work order
for the planned SDK and host changes.

Implementation checks passed: focused Vitest coverage for the panel, desktop
menu, phone navigation, picker, mobile session layout, SDK contract, and
transfer reconciliation; web lint and typecheck; SDK typecheck and tests; a
packed-SDK consumer compile that includes a legacy registration;
public-documentation tests and validator; and specification catalog and lint
validation. Playwright passed the desktop scoped-panel transfer spec in the
host E2E harness and the phone workspace-scoped spec against the same build.

CI required a new shared SDK version for the public context change. The fixup
sets draft SDK `0.7.0` for Go and npm. Stable release preparation supplies the
host version and minimum. The SDK record checks and nine release metadata
tests passed with Node `24.19.0` and npm `11.21.0`.

## Risks

The task overview cache follows the active workspace. A cross-workspace
route can still hold valid task detail during that cache transition. The
fallback must match the task ID, and the live task record must take precedence
once transfer reconciliation accepts it.
