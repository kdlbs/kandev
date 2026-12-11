---
id: "01-open-add-workspace-form"
title: "Open the Add Workspace form from the picker"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-CREATION-002
acceptance_criteria:
  - AC-WORKSPACES-CREATION-002.1
  - AC-WORKSPACES-CREATION-002.2
  - AC-WORKSPACES-CREATION-002.3
system_design:
  - ../../specs/workspaces/system-design/creation-entry.md
---

# Open the Add Workspace form from the picker

## Summary

Use the shared picker to open the existing Kanban workspace form on the Workspaces list. Consume the route flag after opening the form so history and reload show the regular list.

## Scope

- Change the **New kanban workspace** destination in `WorkspaceCreateItems` to `/settings/workspaces?new=1`.
- Have `WorkspacesPageClient` observe query changes with `useSearchParams`. When the matching flag is present on the current Workspaces route, open `isAdding` and clear just the flag through `router.replace` with scrolling disabled.
- Keep form submission on `createWorkspaceAction`. The current Cancel, success, and error handlers own the form after it opens.
- Add the shortcut to [Prepare a workspace](../../public/tasks-and-workflows.md#prepare-a-workspace).

## Acceptance

1. The picker opens the existing form after one Kanban selection on desktop and phone, including when Workspaces is already mounted.
2. The regular list starts with the form closed and its **Add Workspace** button opens it. Both the Office setup and Office-disabled picker routes pass their current tests.
3. Cancel and successful submission close the form. Returning by history or reload shows the closed form. Consuming the flag preserves other query parameters and the fragment.

## ASCII UI preview

**UI-01** is the shared destination after the desktop picker or phone picker sends the creation intent. The phone sheet closes on selection. Settings owns the content scroll.

```text
Workspaces                   [Add Workspace]
--------------------------------------------
Workspace Name
[My Workspace                               ]
                   [Cancel] [Add Workspace]
Workspace list
```

[Full before and after preview](plan.md#ascii-ui-preview)

## Verification

Start with the Office picker browser regression. Keep the exact URL assertion for the settled Workspaces route and add the visible **Workspace Name** field assertion. It must fail at the field assertion on the baseline. Add the mounted-page query case to the existing creation integration suite. In the mobile browser test, use `office-fixture`, `app-nav-trigger`, and `mobile-workspace-trigger`. Arm the workspace POST response wait before submitting the form.

From the repository root, run the focused Vitest and browser checks in this order. The desktop command builds the artifacts for the phone command.

```bash
pnpm --dir apps/web exec vitest run components/app-sidebar/app-sidebar-workspace-picker.test.tsx app/settings/workspace/workspaces-create.integration.test.tsx
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/office/workspace-picker.spec.ts
pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome tests/office/mobile-workspace-picker.spec.ts
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files

- `apps/web/components/workspaces/workspace-picker-content.tsx`
- `apps/web/app/settings/workspace/workspaces-page-client.tsx`
- `apps/web/components/app-sidebar/app-sidebar-workspace-picker.test.tsx`
- `apps/web/app/settings/workspace/workspaces-create.integration.test.tsx`
- `apps/web/e2e/tests/office/workspace-picker.spec.ts`
- `apps/web/e2e/tests/office/mobile-workspace-picker.spec.ts`
- `docs/public/tasks-and-workflows.md`

## Dependencies

This work order uses the existing SPA router and Office E2E fixture. The workspace dependencies and Playwright Chromium must be installed before running the checks. [E2E setup](../../../apps/web/e2e/README.md#quick-start-for-a-fresh-checkout)

## Risks

Use the live route when cleaning the query. A delayed cleanup based on an older location can overwrite a subsequent navigation.

## Parallelism

`sequential`

## Results

Implemented the picker entry and the reactive form opening.

- **New kanban workspace** now navigates to `/settings/workspaces?new=1`.
  The Office-disabled **Add workspace** row and the **New office workspace**
  row keep their existing destinations.
- `WorkspacesPageClient` observes the query with `useSearchParams`, opens the
  existing form, and consumes only the `new` flag through `router.replace`
  with scrolling disabled. It normalizes the live pathname for the SPA's
  optional trailing slash, reads the live URL before replacing so a concurrent
  navigation is not overwritten, and preserves the original pathname, other
  query parameters, and the fragment.
- Added the mounted-page integration case for both path shapes. It consumes the
  flag, cancels, confirms the consumed entry no longer opens the form, and
  sends the intent again. Extended the desktop Office picker spec with the
  field, Cancel, history, and regular-list checks. Added the phone spec that
  opens the form from the navigation drawer and submits it at the configured
  Pixel 5 viewport.
- Updated the public **Prepare a workspace** instructions with the picker
  shortcut, qualified for Office-enabled configurations.
- Verification: focused Vitest passed 43 tests; desktop `chromium` passed 2
  tests; `mobile-chrome` passed 1 test. Web lint, typecheck, documentation
  validation (495 decisions and 2,265 specifications), the specification
  linter (all files passed), and `git diff --check` passed.

PR fixup for current-head review findings:

- Back and Forward between already-consumed creation entries can keep the same
  path and query. A `popstate` listener now closes the form for that traversal;
  the mounted regression covers both path shapes.
- The verification block above lists the documentation catalog and
  specification linter commands with their recorded results.
- The phone E2E reloads after creation and confirms the workspace persists and
  the form stays closed.

CI fixup:

- E2E shard 5 failed in the unrelated LSP capacity spec because an unscoped
  toast text locator also matched the screen-reader announcer once it was
  populated. The assertion now targets the visible toast message; the exact
  spec passed locally.
