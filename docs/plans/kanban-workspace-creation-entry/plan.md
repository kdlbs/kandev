---
created: 2026-12-11
status: implemented
requirements:
  - REQ-WORKSPACES-CREATION-002
system_design:
  - ../../specs/workspaces/system-design/creation-entry.md
legacy_specs: []
---

# Open the Kanban workspace creation form

## Overview

The shared workspace picker sends **New kanban workspace** to `/settings/workspaces`. The page initializes `isAdding` to false and opens it only when the user presses the page's **Add Workspace** button. That accounts for the second click reported in [issue #5824](https://github.com/kdlbs/kandev/issues/5824).

To reproduce, open the workspace picker in Office and select **New kanban
workspace**. The Workspaces list appears with its form closed. The existing
Office picker test asserts the destination URL and misses the form.

The single work order covers the shared menu action, its destination, and the browser tests. The [workspace creation requirement](../../specs/workspaces/requirements/creation.md#req-workspaces-creation-002-workspace-picker-entry) defines the same behavior on desktop and phone.

## Technical approach

- In `apps/web/components/workspaces/workspace-picker-content.tsx`, send the **New kanban workspace** row to the Workspaces route with `?new=1`. Its existing callback handles navigation and menu dismissal.
- In `apps/web/app/settings/workspace/workspaces-page-client.tsx`, observe the query with the app router and open the existing form. Remove the flag from the current history entry after reading it. Keep the form state local to the page and preserve other query parameters and the fragment.
- The regular list route and the Office-disabled picker open Workspaces with its form closed. **New office workspace** opens the Office wizard. Submitting the Kanban form uses the existing workspace creation request and acknowledgement handling.
- Add the picker shortcut to [Prepare a workspace](../../public/tasks-and-workflows.md#prepare-a-workspace) when the repair ships.

## ASCII UI preview

**UI-01** shows Workspaces immediately after **New kanban workspace**. On desktop, open the sidebar picker or the settings switcher. On a phone, tap the workspace picker in the navigation drawer or in workspace settings.

```text
Current                                  Proposed
Workspaces          [Add Workspace]     Workspaces          [Add Workspace]
-----------------------------------     -----------------------------------
Workspace list                          Workspace Name
                                        [My Workspace                      ]
                                                  [Cancel] [Add Workspace]
                                        Workspace list
```

The phone picker opens in the existing bottom sheet, then dismisses to the same single-column form. The Settings content area scrolls the form and list. The field comes before the Cancel and Add Workspace form buttons. Spacing is illustrative. The existing mobile workspace picker in `AppNavSheet` supplies the touch and safe-area behavior. This preview covers `AC-WORKSPACES-CREATION-002.1` through `.3`.

## Tests

- Update the **New kanban workspace** routing case in `app-sidebar-workspace-picker.test.tsx`. Its Office wizard and Office-disabled cases protect the other picker actions.
- Add **consumes the creation flag when Workspaces is already open** to `workspaces-create.integration.test.tsx`. Open the form by changing the query, verify that the flag is consumed and unrelated URL parts stay present, cancel, then send the same intent again. This covers `AC-WORKSPACES-CREATION-002.1` and `.3`.

## E2E tests

- `office/workspace-picker.spec.ts`, `chromium`. Extend **offers separate kanban and office workspace creation actions** to require a visible Workspace Name field after the Kanban action. Confirm that Cancel, browser history, and a regular list visit show the closed form, and that the list button opens it. This covers `AC-WORKSPACES-CREATION-002.1` through `.3`.
- `office/mobile-workspace-picker.spec.ts`, `mobile-chrome`. Add **opens and submits the Kanban workspace form from phone navigation**. Open the navigation drawer, tap through the workspace picker, and submit the inline form. Assert that the drawer dismisses, the new workspace appears, and the form closes. This covers `AC-WORKSPACES-CREATION-002.1` and `.3`.

## Work orders

- [x] [Task 01: Open the Add Workspace form from the picker](task-01-open-add-workspace-form.md)

## Verification results

- Chromium reproduced the issue on `4f2e0673088c` using the existing Office
  fixture. The Workspaces URL and the page's Add Workspace button were visible.
  The assertion for the **Workspace Name** field failed.
- The control test passed. Workspaces opened with the form closed and the page
  button opened it. The temporary test file was removed after the run.
- The documentation catalog, specification linter and its 36 tests, and
  `git diff --check` passed.
- Implementation verified: the focused Vitest suites passed 43 tests across the
  picker and creation integration files. The desktop `chromium` Office picker
  spec passed 2 tests and the `mobile-chrome` picker spec passed 1 test. Web
  lint, typecheck, the documentation catalog, the specification linter, and
  `git diff --check` passed.
- Review fixup: the form-opening effect normalizes the live pathname for the
  SPA's optional trailing slash before it opens the form, then replaces the
  flag while preserving the original pathname, other parameters, and fragment.
  The mounted regression covers both path shapes and confirms the consumed
  entry no longer opens the form. The phone spec uses the project's configured
  Pixel 5 viewport, and the public shortcut note is limited to Office-enabled
  configurations. Re-verification passed 43 Vitest tests, 2 desktop tests, and
  1 phone test.
- Current-head review fixup: a `popstate` listener closes the form when Back or
  Forward returns to an already-consumed entry with an identical path and
  query. The work order lists the documentation validation commands and their
  results, and the phone E2E reloads after creation to confirm persistence and
  a closed form. Re-verification passed 43 Vitest tests, 2 desktop tests, and 1
  phone test.
- CI fixup: E2E shard 5 flaked in the unrelated LSP capacity spec because an
  unscoped toast text locator also matched the screen-reader announcer. The
  assertion now targets the visible toast message; the exact spec passed
  locally.

## Risks

- A mount-only query read can miss an action when Workspaces is already open. The integration case changes the query after the page mounts.
- Leaving the flag in history can reopen the form on return. The desktop browser test covers dismissal and return.
