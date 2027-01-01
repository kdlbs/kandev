---
created: 2026-12-19
status: done
requirements:
  - REQ-TASKS-MIXED-REPOSITORIES-003
  - REQ-WORKSPACES-REMOTE-REPOSITORY-REGISTRATION-001
system_design:
  - ../../specs/tasks/system-design/mixed-repository-selection.md
  - ../../specs/workspaces/system-design/remote-repository-registration.md
legacy_specs: []
---

# Workspace remote repository picker scrolling

## Overview

[Issue #6014](https://github.com/kdlbs/kandev/issues/6014) affects selection
during [workspace registration](../../specs/workspaces/requirements/remote-repository-registration.md).
One work order reproduces the failure in Settings, fixes containment and checks both input modes.

## Scope

Restore desktop scrolling and visible keyboard focus for long and filtered results.
Preserve phone selection, URL paste and branch choice. Exclude catalog changes,
provider permissions, registration logic, global overlay changes and Office.

## Technical approach

In Settings, the missing container context makes PopoverContent portal to the
body, outside the modal scroll lock's allowed subtree. PickerList already has
vertical overflow. A temporary reproduction used the installed Radix Dialog
and Popover, a centered trigger, 45 buttons and a 224px list at 1024x720.
In Chromium and WebKit a 1600px wheel delta left scrollTop at zero. Changing
only the portal parent to dialog content reached the maximum of 1216px.
This isolates the lock mechanism. The full Settings journey remains to be tested.

In `apps/web/app/settings/workspace/workspace-add-remote-repository-dialog.tsx`,
follow New Task's callback ref and TaskCreateDialogPopoverContainerProvider
pattern. In `apps/web/components/task-create-dialog-remote-repo-picker.tsx`,
cap RemoteRepoPill by Radix available height. In the sibling
`remote-repository-picker.tsx`, let the flex panel shrink to that cap.
The existing list owns scrolling. Keep search and provider tabs outside it.
No provider-specific branches or new dependencies are needed.

Use the existing `apps/web/components/picker-controls.tsx` for one
RepositoryPickerResultsViewport and shared arrow navigation. Compose it in
PickerList and RepositoryPickerResults. Keep existing test IDs, refs, native
focus and disabled-row handling. ArrowUp from the first option returns to
search. Avoid a second key handler or competing scroll region. Allow the
Repositories tab and panel to shrink inside WorkspaceSourceMenu's available
height, preserving scrolling for Folders and Sets.

Settings, New Task remote row changes and Add Workspace Sources already reuse
RemoteRepoChip. Agent Projects consumes RemoteRepoPickerContent and GitHub
multi-select consumes RemoteRepositoryPickerPanel. Reuse the common results
behavior through these components. Keep each host's source scope, selection
count, URL acceptance, ranking and commit action. New Task Add retains its
mixed local/provider list, All sources default and single phone sheet.

On phones, make the Add sheet body a flex column so its tabs, search, results
viewport and create action fit the sheet's actual height. Only the results
viewport grows and scrolls; Folders and Sets retain their own scrolling.
Keep local and remote choice rows at least 44px under coarse pointers, even
when a wider layout crosses the desktop `sm` breakpoint. On short landscape
viewports (height at most 420px), let this repository sheet use the full
viewport height, hide its drag handle, and compact header and body spacing so a
complete 44px row remains visible with room for safe areas and notices without
displacing tabs, search, or actions.

## ASCII UI preview

UI-01 Desktop, Settings > Repositories > Add repository > Remote repository.
AC-WORKSPACES-REMOTE-REPOSITORY-REGISTRATION-001.9, Chromium wheel and keyboard.

```text
Before wheel       After wheel or ArrowDown
[Search       ]    [Search       ]
| team/repo01 |    | team/repo44 |
| team/repo02 |    | team/repo45 | <- select
                   [team/repo45] [main]
                   [Cancel] [Add to workspace]
```

UI-02 Phone, same entry. AC-WORKSPACES-REMOTE-REPOSITORY-REGISTRATION-001.8,
mobile-chrome touch registration.

```text
+-- bottom sheet --+
| Repository       |
| [Search        ] |
|   team/repo44    |
|   team/repo45    | <- tap
+------------------+
      v dialog
[team/repo45] [main]
[Add to workspace]
```

UI-03 New Task, Add and remote row replacement, AC-TASKS-MIXED-REPOSITORIES-003.6.
Chromium and mobile-chrome use the same catalog as UI-01.

```text
Desktop Add                     Phone Add (one sheet)
[Repositories] Folders Sets     [Back] Repositories Folders Sets
[GitHub v] [Search        ]     [GitHub v] [Search    ]
| team/repo44             |     | team/repo44         |
| team/repo45             |     | team/repo45         |
          v                               v
[team/repo45] [main]            [team/repo45] [main]
```

Source controls stay reachable. Only results scroll. Picking adds a draft
row. Reopening its repository control uses UI-01 or UI-02 without the
registration footer. Escape or Back preserves the draft.

Names and spacing are illustrative. Keep search stationary and scroll results
within the viewport. Selection returns to the dialog before confirmation.
Retain New Task's MobilePickerSheet for this temporary choice, its dynamic
height limit, safe-area padding, 44px touch targets and shared filtering.

## Tests

Use browser input to test modal scroll isolation. Existing
`apps/web/components/remote-repository-picker.test.tsx` covers focus order
in isolation. A DOM-only test cannot prove wheel delivery.

## E2E tests

Under `apps/web/e2e/tests/settings/`, extend the picked registration case in
`repository-add-remote.spec.ts` (Chromium, .9) and add a filtered keyboard case.
Extend the picked case in `mobile-repository-add-remote.spec.ts` (mobile-chrome, .8).
Keep the existing persistence assertions in `repository-add-remote-helpers.ts`.

For [mixed selection](../../specs/tasks/requirements/mixed-repository-selection.md)
AC-TASKS-MIXED-REPOSITORIES-003.6, exercise Add and remote replacement in
`apps/web/e2e/tests/task/create-task-remote-repo.spec.ts` and
`mobile-create-task-remote-repo.spec.ts` using one shared list fixture.
Check the observed last match, since task ranking can change its identity.

## Work orders

- [x] [Task 01: Share repository picker scrolling and navigation](task-01-picker-scroll.md)

## Verification results

Implementation and focused desktop and phone verification passed on the final working tree.

- Formatting: `python3 scripts/verification_format.py` reported all 14 hook-selected files clean.
- Lint: `oxlint --deny-warnings` passed for the plan files; `git diff --check` passed.
- Unit and component tests: 56 picker/chip tests passed after the final lint refactor; 79 tests across 7 files passed earlier.
- Typecheck: `pnpm run typecheck` in `apps/web` passed.
- Desktop E2E (`chromium`): 14 tests passed across `repository-add-remote.spec.ts` and `create-task-remote-repo.spec.ts`, including wheel and filtered keyboard scenarios.
- Phone E2E (`mobile-chrome`): 11 tests passed across `mobile-repository-add-remote.spec.ts` and `mobile-create-task-remote-repo.spec.ts`, including real touch swipe and focus-return checks.
- Adjacent regression E2E: 18 desktop tests and 5 mobile tests passed for mixed repositories, workspace contents, repository sets, and GitHub workspace settings.
- UI review: all nine required surfaces at 1024x500 and 390x844 received passing simplicity and visual verdicts with the local mock provider. Captures and hashes are recorded in the work order Results.
- Pending: CI has not run for this working tree; publication is not part of this step.

## Risks

A click can auto-scroll and mask blocked wheel input. A short viewport can
clip the last row even if the list moves. The shared pill also serves New Task.
