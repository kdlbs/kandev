---
id: "01-picker-scroll"
specification_version: 1
title: Share repository picker scrolling and navigation
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-TASKS-MIXED-REPOSITORIES-003
  - REQ-WORKSPACES-REMOTE-REPOSITORY-REGISTRATION-001
acceptance_criteria:
  - AC-TASKS-MIXED-REPOSITORIES-003.6
  - AC-WORKSPACES-REMOTE-REPOSITORY-REGISTRATION-001.9
  - AC-WORKSPACES-REMOTE-REPOSITORY-REGISTRATION-001.8
system_design:
  - ../../specs/tasks/system-design/mixed-repository-selection.md
  - ../../specs/workspaces/system-design/remote-repository-registration.md
---

# Share repository picker scrolling and navigation

## Summary

Settings omits New Task's portal container, so the modal suppresses wheel
events in the body portal. Keep the picker inside the dialog and fit its
results to the available space.

## In scope

1. Extend the picked case as `scrolls to and registers the last provider repository`.
   Use mockGitHubAddRepos with 45 distinct sortable names and a common subset
   of 20. Seed branches for selected targets. Wait for the catalog and assert
   the final option is initially outside the list's visible bounds.
2. Run the desktop case before changing production code. Expect scrollTop
   to stay zero after a real wheel event. Record the failure.
3. In AddRemoteRepositoryDialog store DialogContent's node via a stable state
   setter ref. Wrap RemoteRepositoryForm with TaskCreateDialogPopoverContainerProvider
   using that node. Preserve the modal lock and existing touch branch.
4. Include `var(--radix-popover-content-available-height)` in the desktop
   popover height cap. Allow RemoteRepositoryPickerPanel to shrink with
   `min-h-0`, keeping search and tabs fixed and PickerList as the scroll owner.
   Preserve normal list height where space permits.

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

## Out of scope

Global scroll interception, provider queries, registration payloads and drawer redesign.

## Acceptance

- In Settings and New Task, wheel scrolling exposes the entire final row before a click with the page stationary.
- Filtered results support visible arrow focus and Enter selection without early registration.
- Touch selection still returns to the dialog and the confirmed repository survives reload.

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

[Full preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/app/settings/workspace/workspace-add-remote-repository-dialog.tsx",
    "apps/web/components/task-create-dialog-remote-repo-picker.tsx",
    "apps/web/components/remote-repository-picker.tsx",
    "apps/web/components/task-create-dialog-remote-repo-chip.tsx",
    "apps/web/components/task-create-dialog-remote-repo-chip.test.tsx",
    "apps/web/components/picker-controls.tsx",
    "apps/web/components/task/mobile/mobile-picker-sheet.tsx",
    "apps/web/hooks/use-task-create-dialog-popover-container.tsx",
    "apps/packages/ui/src/dialog.tsx",
    "apps/packages/ui/src/popover.tsx",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/tests/task/create-task-remote-repo.spec.ts",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/e2e/tests/settings/repository-add-remote-helpers.ts",
    "apps/web/e2e/tests/settings/repository-add-remote.spec.ts",
    "apps/web/e2e/tests/settings/mobile-repository-add-remote.spec.ts",
    "apps/web/components/task-create-dialog-repository-picker.tsx",
    "apps/web/components/task-create-dialog-workspace-source-menu.tsx",
    "apps/web/components/task-create-dialog-repository-picker-results.tsx",
    "apps/web/components/task-create-dialog-mixed-repository-chips-surfaces.tsx",
    "apps/web/components/task-create-dialog-mixed-repository-chips.tsx",
    "apps/web/components/task-create-dialog.tsx",
    "apps/web/e2e/tests/task/mobile-create-task-remote-repo.spec.ts",
    "apps/web/e2e/helpers/task-repository-picker.ts",
    "apps/web/e2e/helpers/repository-picker-navigation.ts",
    "apps/web/e2e/helpers/repository-picker-small-viewport.ts",
    ".changelog/pr-6017.json"
  ],
  "scenarios": [
    {
      "id": "wheel",
      "owner": "01-picker-scroll",
      "ac": [
        "AC-WORKSPACES-REMOTE-REPOSITORY-REGISTRATION-001.9"
      ],
      "setup": "1024x500, 45 mock GitHub rows, empty search",
      "action": "Wheel over results to the end, click last, confirm and reload",
      "expected": "Only list moves, last row fully visible before click, saved identity matches",
      "check": "Chromium picked registration and UI-01 captures",
      "surfaces": [
        "desktop/open",
        "desktop/scrolled",
        "desktop/selected"
      ]
    },
    {
      "id": "filtered",
      "owner": "01-picker-scroll",
      "ac": [
        "AC-WORKSPACES-REMOTE-REPOSITORY-REGISTRATION-001.9"
      ],
      "setup": "1024x500, 45 rows",
      "action": "Search for no matches, change to 20 matches, ArrowDown through all and press Enter",
      "expected": "Focused final match visible, dialog remains open with correct selection",
      "check": "Chromium selects the final filtered repository by keyboard and UI-01 capture",
      "surfaces": [
        "desktop/filtered-focus"
      ]
    },
    {
      "id": "touch",
      "owner": "01-picker-scroll",
      "ac": [
        "AC-WORKSPACES-REMOTE-REPOSITORY-REGISTRATION-001.8"
      ],
      "setup": "390x844, same catalog",
      "action": "Swipe through sheet, tap last row, confirm and reload",
      "expected": "Sheet stays contained, no horizontal overflow, chosen repository persists",
      "check": "mobile-chrome picked registration and UI-02 captures",
      "surfaces": [
        "phone/sheet",
        "phone/selected"
      ]
    },
    {
      "id": "task-desktop",
      "owner": "01-picker-scroll",
      "ac": [
        "AC-TASKS-MIXED-REPOSITORIES-003.6"
      ],
      "setup": "1024x500, New Task, existing draft row and same 45 mock repositories",
      "action": "Open Add, choose GitHub, wheel and click the last match. Reopen the remote row, filter to 20, dismiss, check focus, reopen and replace via arrows and Enter",
      "expected": "Search remains visible, final row fully reachable, dismissal preserves rows, replacement changes only that row, no task submitted",
      "check": "Chromium browses and replaces a repository in a long list, UI-03",
      "surfaces": [
        "desktop/task-add",
        "desktop/task-replace"
      ]
    },
    {
      "id": "task-phone",
      "owner": "01-picker-scroll",
      "ac": [
        "AC-TASKS-MIXED-REPOSITORIES-003.6"
      ],
      "setup": "390x844, 700x390, 667x375, 640x360, 568x320 and 375x667, New Task, existing draft row and same 45 mock repositories",
      "action": "Open Add, choose GitHub, swipe and tap the last match. On 700x390, 568x320 and 640x360 swipe, and on 700x390 and 568x320 ArrowDown through all rows to the last match, measuring clipping ancestors, a full 44px results row, hit testing and stationary tabs/search/actions. Reopen the remote row, filter to 20, dismiss, check focus, reopen and replace via touch",
      "expected": "Only results scroll with tabs, search and create action stationary and reachable; results viewport fits at least one full 44px row at every size including 568x320; final row unclipped and hit-testable with touch rows at least 44px; dismissal preserves rows, replacement changes only that row, no task submitted",
      "check": "mobile-chrome browses and replaces a repository in a long list, short-viewport containment, keyboard and touch-target probes, UI-03",
      "surfaces": [
        "phone/task-add",
        "phone/task-add-compact",
        "phone/task-replace"
      ]
    }
  ]
}
```

## Verification

Use `openTaskRepositoryPicker` for Add and `remote-repo-chip-trigger` for
replacement. Share mock data and bounds assertions across all three entry
points in `e2e/helpers/repository-picker-navigation.ts`. Check the actual
last rendered identity before scrolling without moving focus. Compare UI-03
with UI-01 and UI-02. Verify the surrounding tabs remain reachable.

Run from the root. Rebuild after the initial failing test and correction.
Use the managed runner with its mock backend. For wheel, hover a visible row,
send page.mouse.wheel and poll list scrollTop and last-row bounds against both
list and viewport before targeting it. Never set scrollTop or use locator
auto-scroll as proof. Compare document and settings scroll offsets. For
filtered, assert focus and bounds before Enter. For touch, use a real touch
gesture and measure the final target before tapping. Retain the helper's
reload and API readback. Inspect captures against UI-01 and UI-02 using the
[UI review](../../../.agents/skills/qa/references/ui-review.md), including
focus, clipping, search position and safe-area clearance.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run --host --project chromium tests/settings/repository-add-remote.spec.ts tests/task/create-task-remote-repo.spec.ts)
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome tests/settings/mobile-repository-add-remote.spec.ts tests/task/mobile-create-task-remote-repo.spec.ts)
(cd apps/web && pnpm exec oxlint --deny-warnings components/{picker-controls,task-create-dialog-repository-picker,task-create-dialog-workspace-source-menu}.tsx e2e/tests/task/{mobile-,}create-task-remote-repo.spec.ts e2e/helpers/repository-picker-navigation.ts app/settings/workspace/workspace-add-remote-repository-dialog.tsx components/{task-create-dialog-remote-repo-picker,remote-repository-picker}.tsx e2e/tests/settings/{repository-add-remote-helpers.ts,repository-add-remote.spec.ts,mobile-repository-add-remote.spec.ts})
git diff --check
```

## Files likely touched

Under `apps/web/`:

- `app/settings/workspace/workspace-add-remote-repository-dialog.tsx`
- `components/task-create-dialog-remote-repo-picker.tsx`
- `components/remote-repository-picker.tsx`
- `e2e/tests/settings/repository-add-remote-helpers.ts`
- `e2e/tests/settings/repository-add-remote.spec.ts`
- `e2e/tests/settings/mobile-repository-add-remote.spec.ts`

- `components/picker-controls.tsx`
- `components/task-create-dialog-repository-picker.tsx`
- `components/task-create-dialog-workspace-source-menu.tsx`
- `e2e/tests/task/mobile-create-task-remote-repo.spec.ts`
- `e2e/helpers/repository-picker-navigation.ts`
- `e2e/helpers/repository-picker-small-viewport.ts`
- `e2e/tests/task/create-task-remote-repo.spec.ts`

## Dependencies

None.

## Risks

Confirm that portal positioning still tracks the translated dialog and that
the branch picker opens after selection. Check New Task for shared sizing regressions.

## Parallelism

sequential

## Inputs

[Registration criteria](../../specs/workspaces/requirements/remote-repository-registration.md)
and [responsive composition](../../specs/workspaces/system-design/remote-repository-registration.md#responsive-composition).
Use `apps/web/components/task-create-dialog.tsx` for portal wiring and
`apps/web/components/workflow-selector-row.tsx` for height handling.

## Results

The shared results viewport and arrow navigation were verified with the managed runner on the mock backend. Desktop and phone captures were inspected with the UI review guide; simplicity and visual quality pass on every required surface under local simulated-provider conditions. CI has not run for this working tree.

```json
[
  {
    "id": "wheel",
    "attempt": 1,
    "revision": "b5d683e292 plus new red E2E test before production changes",
    "digest": "Historical red run, input snapshot unavailable",
    "observed": "Chromium settings wheel test failed: after page.mouse.wheel(0, 1600) over the 45-row modal picker, list scrollTop stayed 0 and the last row stayed hidden.",
    "verdict": "fail",
    "evidence": [
      ".kandev/proof/workspace-picker-scroll/logs/desktop-red.log"
    ],
    "sha256": {
      ".kandev/proof/workspace-picker-scroll/logs/desktop-red.log": "6753fbbe8af41ee8f598c48a6740cd8028da41c9726e1cb91b1314cdd16efc38"
    }
  },
  {
    "id": "wheel",
    "attempt": 2,
    "revision": "b5d683e292 plus working tree implementation and tests",
    "digest": "3f8b926d32c241ab7bc046cdee115d911d8dba3b2ba40f5d844c9932ad0c0abc",
    "observed": "Chromium settings picker scrolled to the final mock-user/zz-25 row by wheel only; document and settings scroll offsets and search position stayed fixed; registration persisted after reload and API readback with no task created.",
    "verdict": "pass",
    "evidence": [
      ".kandev/proof/workspace-picker-scroll/screens/desktop-open.png",
      ".kandev/proof/workspace-picker-scroll/screens/desktop-scrolled.png",
      ".kandev/proof/workspace-picker-scroll/screens/desktop-selected.png",
      ".kandev/proof/workspace-picker-scroll/logs/desktop-final.log",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt"
    ],
    "review": {
      "desktop/open": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/desktop-open.png",
        "simplicity": "One search field above one scrolling result list; no competing controls.",
        "simplicity_verdict": "pass",
        "visual": "Dialog and picker align at 1024x500; rows are evenly spaced and the search stays above the list.",
        "visual_verdict": "pass"
      },
      "desktop/scrolled": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/desktop-scrolled.png",
        "simplicity": "Wheel scrolling reaches the last repository without moving the page or search.",
        "simplicity_verdict": "pass",
        "visual": "The final row mock-user/zz-25 is fully visible inside the popover with consistent row spacing.",
        "visual_verdict": "pass"
      },
      "desktop/selected": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/desktop-selected.png",
        "simplicity": "Selection collapses to one repository chip, a branch pill, and the confirm action.",
        "simplicity_verdict": "pass",
        "visual": "The chip, branch pill, hint text, and footer fit the modal cleanly without clipping.",
        "visual_verdict": "pass"
      }
    },
    "proof_environment": "local host Chromium 1024x500 with mock GitHub provider",
    "simulated_provider": true,
    "resolution": "Wrapped RemoteRepositoryForm in the dialog popover container and bounded the popover and list to the available height.",
    "sha256": {
      ".kandev/proof/workspace-picker-scroll/screens/desktop-open.png": "92f1596bc8090d6c5eabcca087accbe293dfd724db53dd49f85a07f131fa76be",
      ".kandev/proof/workspace-picker-scroll/screens/desktop-scrolled.png": "dbab479f0c121bd11973a3773db2f012c239d4f4ebcf718bcc89f1ce299ba9b5",
      ".kandev/proof/workspace-picker-scroll/screens/desktop-selected.png": "0933976bc8d066be2db1a0233f8ccaeabd9a764448f3cc59eef4f7903753ff90",
      ".kandev/proof/workspace-picker-scroll/logs/desktop-final.log": "492b8d9d93cdfc57c25c739dfbff0d772a7a6240775de8779282ddaeb82a5914",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt": "b74a13fe10a1d34181f5f07349b983cd8c174caf0be3d61471f00f9f0e2a792c"
    }
  },
  {
    "id": "filtered",
    "attempt": 1,
    "revision": "b5d683e292 plus new red E2E test before production changes",
    "digest": "Historical red run, input snapshot unavailable",
    "observed": "Chromium filtered keyboard test failed: the focused option was not revealed inside the modal picker during ArrowDown traversal.",
    "verdict": "fail",
    "evidence": [
      ".kandev/proof/workspace-picker-scroll/logs/desktop-red.log"
    ],
    "sha256": {
      ".kandev/proof/workspace-picker-scroll/logs/desktop-red.log": "6753fbbe8af41ee8f598c48a6740cd8028da41c9726e1cb91b1314cdd16efc38"
    }
  },
  {
    "id": "filtered",
    "attempt": 2,
    "revision": "b5d683e292 plus working tree implementation and tests",
    "digest": "3f8b926d32c241ab7bc046cdee115d911d8dba3b2ba40f5d844c9932ad0c0abc",
    "observed": "Chromium filtered query with 20 matches traversed from search by ArrowDown; the final focused match mock-user/shared-20 stayed visible; Enter selected it, the dialog stayed open with confirm enabled, and no registration POST occurred.",
    "verdict": "pass",
    "evidence": [
      ".kandev/proof/workspace-picker-scroll/screens/desktop-filtered-focus.png",
      ".kandev/proof/workspace-picker-scroll/logs/desktop-final.log",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt"
    ],
    "review": {
      "desktop/filtered-focus": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/desktop-filtered-focus.png",
        "simplicity": "Filtered results keep search and the focused row visible while Enter selects.",
        "simplicity_verdict": "pass",
        "visual": "The focus ring clearly marks mock-user/shared-20 at the list bottom while the dialog remains open.",
        "visual_verdict": "pass"
      }
    },
    "proof_environment": "local host Chromium 1024x500 with mock GitHub provider",
    "simulated_provider": true,
    "resolution": "The shared results viewport and native arrow navigation keep the modal-contained list reachable.",
    "sha256": {
      ".kandev/proof/workspace-picker-scroll/screens/desktop-filtered-focus.png": "1d72c2c38acb3197bbd8e8f3c974e360b02ce52e1a2706ad419bb26a9b59a31a",
      ".kandev/proof/workspace-picker-scroll/logs/desktop-final.log": "492b8d9d93cdfc57c25c739dfbff0d772a7a6240775de8779282ddaeb82a5914",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt": "b74a13fe10a1d34181f5f07349b983cd8c174caf0be3d61471f00f9f0e2a792c"
    }
  },
  {
    "id": "touch",
    "attempt": 1,
    "revision": "b5d683e292 plus working tree implementation and tests",
    "digest": "3f8b926d32c241ab7bc046cdee115d911d8dba3b2ba40f5d844c9932ad0c0abc",
    "observed": "mobile-chrome touch test passed: the 45-row sheet scrolled by real touch events to mock-user/zz-25, the last row was fully visible and contained, tap returned to the dialog, and registration persisted after reload and API readback without horizontal overflow.",
    "verdict": "pass",
    "evidence": [
      ".kandev/proof/workspace-picker-scroll/screens/phone-sheet.png",
      ".kandev/proof/workspace-picker-scroll/screens/phone-selected.png",
      ".kandev/proof/workspace-picker-scroll/logs/mobile-final.log",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt"
    ],
    "review": {
      "phone/sheet": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/phone-sheet.png",
        "simplicity": "One touch-scrolling list sits under a stationary search field in the bottom sheet.",
        "simplicity_verdict": "pass",
        "visual": "The sheet fits the 390x844 viewport with touch-sized rows, the last row fully visible, and no horizontal overflow.",
        "visual_verdict": "pass"
      },
      "phone/selected": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/phone-selected.png",
        "simplicity": "Tapping a row returns to the dialog with the chosen repository and branch ready to confirm.",
        "simplicity_verdict": "pass",
        "visual": "The selected chip and branch fit the phone dialog; confirm and cancel actions keep 44px targets.",
        "visual_verdict": "pass"
      }
    },
    "proof_environment": "local host mobile-chrome 390x844 with mock GitHub provider",
    "simulated_provider": true,
    "sha256": {
      ".kandev/proof/workspace-picker-scroll/screens/phone-sheet.png": "3b7e3b3fe16c1cf3663d972c7c242dcef7de24aebbbbffc663fab0839b08b4f2",
      ".kandev/proof/workspace-picker-scroll/screens/phone-selected.png": "db3666dc7cdfcb65ab2b7c97b49eacdc9dc5fba3fedb8db0d681128c64206c28",
      ".kandev/proof/workspace-picker-scroll/logs/mobile-final.log": "3e637e70f46ed7cb042d4051c8723a9056a6889eef2390165a10c976a4f1444a",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt": "b74a13fe10a1d34181f5f07349b983cd8c174caf0be3d61471f00f9f0e2a792c"
    }
  },
  {
    "id": "task-desktop",
    "attempt": 1,
    "revision": "b5d683e292 plus new red E2E test before production changes",
    "digest": "Historical red run, input snapshot unavailable",
    "observed": "Chromium New Task Add test failed before the shared viewport and navigation fixes: wheel moved the Add list but the last row could not be revealed within both list and viewport bounds.",
    "verdict": "fail",
    "evidence": [
      ".kandev/proof/workspace-picker-scroll/logs/desktop-red.log"
    ],
    "sha256": {
      ".kandev/proof/workspace-picker-scroll/logs/desktop-red.log": "6753fbbe8af41ee8f598c48a6740cd8028da41c9726e1cb91b1314cdd16efc38"
    }
  },
  {
    "id": "task-desktop",
    "attempt": 2,
    "revision": "b5d683e292 plus working tree implementation and tests",
    "digest": "3f8b926d32c241ab7bc046cdee115d911d8dba3b2ba40f5d844c9932ad0c0abc",
    "observed": "Chromium New Task Add menu scrolled by wheel to the final GitHub match with tabs and search fixed; the remote row was built, filtered to 20 matches, Escape preserved the draft and returned focus to the opener; reopening reached the final filtered match by arrows and Enter replaced only that row without creating a task.",
    "verdict": "pass",
    "evidence": [
      ".kandev/proof/workspace-picker-scroll/screens/desktop-task-add.png",
      ".kandev/proof/workspace-picker-scroll/screens/desktop-task-replace.png",
      ".kandev/proof/workspace-picker-scroll/logs/desktop-final.log",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt"
    ],
    "review": {
      "desktop/task-add": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/desktop-task-add.png",
        "simplicity": "Workspace tabs and search stay fixed while the GitHub results scroll independently.",
        "simplicity_verdict": "pass",
        "visual": "The Add popover fits 1024x500; the last row mock-user/zz-25, tabs, and Create new repository are visible without overlap.",
        "visual_verdict": "pass"
      },
      "desktop/task-replace": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/desktop-task-replace.png",
        "simplicity": "The filtered remote-row picker supports arrow focus and Enter replacement without submitting the task.",
        "simplicity_verdict": "pass",
        "visual": "The focused mock-user/shared-20 row is fully visible with a clear ring; the existing local row and footer remain intact.",
        "visual_verdict": "pass"
      }
    },
    "proof_environment": "local host Chromium 1024x500 with mock GitHub provider",
    "simulated_provider": true,
    "resolution": "Shared results viewport sizing and arrow navigation keep the task Add and replacement lists contained and reachable.",
    "sha256": {
      ".kandev/proof/workspace-picker-scroll/screens/desktop-task-add.png": "5a3130b8382de51dcc6c53a3ef01204c76ff90cfb498d437ff8fcfad9a7e4020",
      ".kandev/proof/workspace-picker-scroll/screens/desktop-task-replace.png": "fb988a402d77a03f405e4007240f44008f9b3f8278370a9a0936a5b36a6debfc",
      ".kandev/proof/workspace-picker-scroll/logs/desktop-final.log": "492b8d9d93cdfc57c25c739dfbff0d772a7a6240775de8779282ddaeb82a5914",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt": "b74a13fe10a1d34181f5f07349b983cd8c174caf0be3d61471f00f9f0e2a792c"
    }
  },
  {
    "id": "task-phone",
    "attempt": 1,
    "revision": "b5d683e292 plus new red E2E test before production changes",
    "digest": "Historical red run, input snapshot unavailable",
    "observed": "mobile-chrome New Task long-list test failed after filtering the remote picker: closing the nested phone sheet did not return focus to the remote row trigger.",
    "verdict": "fail",
    "evidence": [
      ".kandev/proof/workspace-picker-scroll/logs/mobile-red.log"
    ],
    "sha256": {
      ".kandev/proof/workspace-picker-scroll/logs/mobile-red.log": "61f378224a44750c552c7451d71dfed5c45ba91b3b918d7ad7aec10885909812"
    }
  },
  {
    "id": "task-phone",
    "attempt": 2,
    "revision": "b5d683e292 plus working tree implementation and tests",
    "digest": "3f8b926d32c241ab7bc046cdee115d911d8dba3b2ba40f5d844c9932ad0c0abc",
    "observed": "mobile-chrome New Task Add sheet swiped by real touch to the last GitHub row and tapped it; the remote row picker filtered to 20 matches, Escape preserved the draft and returned focus to the opener; reopening replaced the row by touch with no task submitted.",
    "verdict": "pass",
    "evidence": [
      ".kandev/proof/workspace-picker-scroll/screens/phone-task-add.png",
      ".kandev/proof/workspace-picker-scroll/screens/phone-task-replace.png",
      ".kandev/proof/workspace-picker-scroll/logs/mobile-final.log",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt"
    ],
    "review": {
      "phone/task-add": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/phone-task-add.png",
        "simplicity": "The single Add sheet keeps tabs, GitHub filter, and search stationary over one touch-scrolling list.",
        "simplicity_verdict": "pass",
        "visual": "The 390x844 sheet exposes mock-user/zz-25 fully above Create new repository with no horizontal overflow.",
        "visual_verdict": "pass"
      },
      "phone/task-replace": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/phone-task-replace.png",
        "simplicity": "The nested remote-row sheet filters to 20 matches and replaces by touch while preserving the draft.",
        "simplicity_verdict": "pass",
        "visual": "The sheet stays within the viewport; the shared search value and final match mock-user/shared-20 are unobstructed with touch-sized rows.",
        "visual_verdict": "pass"
      }
    },
    "proof_environment": "local host mobile-chrome 390x844 with mock GitHub provider",
    "simulated_provider": true,
    "resolution": "Restored focus to the remote row trigger when the touch picker sheet closes.",
    "sha256": {
      ".kandev/proof/workspace-picker-scroll/screens/phone-task-add.png": "943f05f0fb8f69d9e3b8e94bd09786c09b74d3fa6d5ef0be0b62f301d78b8212",
      ".kandev/proof/workspace-picker-scroll/screens/phone-task-replace.png": "c675411c0d02d5aa781cdc8d8c3b03287c221ca41348b4d7dbe1482e6ab52042",
      ".kandev/proof/workspace-picker-scroll/logs/mobile-final.log": "3e637e70f46ed7cb042d4051c8723a9056a6889eef2390165a10c976a4f1444a",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt": "b74a13fe10a1d34181f5f07349b983cd8c174caf0be3d61471f00f9f0e2a792c"
    }
  },
  {
    "id": "task-phone",
    "attempt": 3,
    "revision": "b6d5b28b80 plus new compact viewport tests before correction",
    "digest": "Correction red run, input snapshot unavailable",
    "observed": "mobile-chrome compact tests failed before correction: 700px touch rows measured 41.33px, 700x390 and 375x667 swipes scrolled the outer sheet, clipped the final row or hid tabs/search, and ArrowDown scrolled the sheet body.",
    "verdict": "fail",
    "evidence": [
      ".kandev/proof/workspace-picker-scroll/logs/correction-task-phone-red.log"
    ],
    "sha256": {
      ".kandev/proof/workspace-picker-scroll/logs/correction-task-phone-red.log": "fdf3d5e4b8d748ad37493c033407ae23e1b7b06306b1ae2e3798ec89beab5cf9"
    },
    "resolution": "Constrain the Add sheet flex chain through MobilePickerSheet, WorkspaceSourceMenu, RepositoryPicker and results viewport; keep 44px coarse-pointer choice rows; add compact viewport tests."
  },
  {
    "id": "wheel",
    "attempt": 3,
    "revision": "b6d5b28b80 plus compact sheet and touch-target correction",
    "digest": "b033ab5e0b0b97fd1be01d244e124b51580b7e28c15d1160b0a0c9e8b9c44200",
    "observed": "Chromium settings picker scrolled to the final mock-user/zz-25 row by wheel only; document and settings scroll offsets and search position stayed fixed; registration persisted after reload and API readback with no task created.",
    "verdict": "pass",
    "evidence": [
      ".kandev/proof/workspace-picker-scroll/screens/desktop-open.png",
      ".kandev/proof/workspace-picker-scroll/screens/desktop-scrolled.png",
      ".kandev/proof/workspace-picker-scroll/screens/desktop-selected.png",
      ".kandev/proof/workspace-picker-scroll/logs/desktop-final.log",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt"
    ],
    "proof_environment": "local host Chromium 1024x500 with mock GitHub provider",
    "simulated_provider": true,
    "sha256": {
      ".kandev/proof/workspace-picker-scroll/screens/desktop-open.png": "92f1596bc8090d6c5eabcca087accbe293dfd724db53dd49f85a07f131fa76be",
      ".kandev/proof/workspace-picker-scroll/screens/desktop-scrolled.png": "dbab479f0c121bd11973a3773db2f012c239d4f4ebcf718bcc89f1ce299ba9b5",
      ".kandev/proof/workspace-picker-scroll/screens/desktop-selected.png": "0933976bc8d066be2db1a0233f8ccaeabd9a764448f3cc59eef4f7903753ff90",
      ".kandev/proof/workspace-picker-scroll/logs/desktop-final.log": "02dbf1ca5294770747c9ebc26149a896c8a2e9a533a7c67a7ab8da19739b1d51",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt": "176c616facd00e4080d0fbdd4158cbeccbde2c2cd1b833404c7d8d61097455f2"
    },
    "review": {
      "desktop/open": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/desktop-open.png",
        "simplicity": "One search field above one scrolling result list; no competing controls.",
        "simplicity_verdict": "pass",
        "visual": "Dialog and picker align at 1024x500; rows are evenly spaced and the search stays above the list.",
        "visual_verdict": "pass"
      },
      "desktop/scrolled": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/desktop-scrolled.png",
        "simplicity": "Wheel scrolling reaches the last repository without moving the page or search.",
        "simplicity_verdict": "pass",
        "visual": "The final row mock-user/zz-25 is fully visible inside the popover with consistent row spacing.",
        "visual_verdict": "pass"
      },
      "desktop/selected": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/desktop-selected.png",
        "simplicity": "Selection collapses to one repository chip, a branch pill, and the confirm action.",
        "simplicity_verdict": "pass",
        "visual": "The chip, branch pill, hint text, and footer fit the modal cleanly without clipping.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Re-ran desktop wheel registration after the compact phone layout correction; desktop behavior and persistence remain unchanged."
  },
  {
    "id": "filtered",
    "attempt": 3,
    "revision": "b6d5b28b80 plus compact sheet and touch-target correction",
    "digest": "b033ab5e0b0b97fd1be01d244e124b51580b7e28c15d1160b0a0c9e8b9c44200",
    "observed": "Chromium filtered query with 20 matches traversed from search by ArrowDown; the final focused match mock-user/shared-20 stayed visible; Enter selected it, the dialog stayed open with confirm enabled, and no registration POST occurred.",
    "verdict": "pass",
    "evidence": [
      ".kandev/proof/workspace-picker-scroll/screens/desktop-filtered-focus.png",
      ".kandev/proof/workspace-picker-scroll/logs/desktop-final.log",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt"
    ],
    "proof_environment": "local host Chromium 1024x500 with mock GitHub provider",
    "simulated_provider": true,
    "sha256": {
      ".kandev/proof/workspace-picker-scroll/screens/desktop-filtered-focus.png": "1d72c2c38acb3197bbd8e8f3c974e360b02ce52e1a2706ad419bb26a9b59a31a",
      ".kandev/proof/workspace-picker-scroll/logs/desktop-final.log": "02dbf1ca5294770747c9ebc26149a896c8a2e9a533a7c67a7ab8da19739b1d51",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt": "176c616facd00e4080d0fbdd4158cbeccbde2c2cd1b833404c7d8d61097455f2"
    },
    "review": {
      "desktop/filtered-focus": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/desktop-filtered-focus.png",
        "simplicity": "Filtered results keep search and the focused row visible while Enter selects.",
        "simplicity_verdict": "pass",
        "visual": "The focus ring clearly marks mock-user/shared-20 at the list bottom while the dialog remains open.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Re-ran filtered keyboard selection after the compact phone layout correction; no desktop regression."
  },
  {
    "id": "touch",
    "attempt": 2,
    "revision": "b6d5b28b80 plus compact sheet and touch-target correction",
    "digest": "b033ab5e0b0b97fd1be01d244e124b51580b7e28c15d1160b0a0c9e8b9c44200",
    "observed": "mobile-chrome touch test passed: the 45-row sheet scrolled by real touch events to mock-user/zz-25, the last row was fully visible and contained, tap returned to the dialog, and registration persisted after reload and API readback without horizontal overflow.",
    "verdict": "pass",
    "evidence": [
      ".kandev/proof/workspace-picker-scroll/screens/phone-sheet.png",
      ".kandev/proof/workspace-picker-scroll/screens/phone-selected.png",
      ".kandev/proof/workspace-picker-scroll/logs/mobile-final.log",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt"
    ],
    "proof_environment": "local host mobile-chrome 390x844 with mock GitHub provider",
    "simulated_provider": true,
    "sha256": {
      ".kandev/proof/workspace-picker-scroll/screens/phone-sheet.png": "b967961ed78929d5ca2eaa1a4cc1c6a06d8a23d099f1869be77104208e6b9b41",
      ".kandev/proof/workspace-picker-scroll/screens/phone-selected.png": "db3666dc7cdfcb65ab2b7c97b49eacdc9dc5fba3fedb8db0d681128c64206c28",
      ".kandev/proof/workspace-picker-scroll/logs/mobile-final.log": "fa1ccdec1647a55bfd6c23a052f5c912c0f65bdd9ffbe286372b2f1a3c8fcea9",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt": "176c616facd00e4080d0fbdd4158cbeccbde2c2cd1b833404c7d8d61097455f2"
    },
    "review": {
      "phone/sheet": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/phone-sheet.png",
        "simplicity": "One touch-scrolling list sits under a stationary search field in the bottom sheet.",
        "simplicity_verdict": "pass",
        "visual": "The sheet fits the 390x844 viewport with touch-sized rows, the last row fully visible, and no horizontal overflow.",
        "visual_verdict": "pass"
      },
      "phone/selected": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/phone-selected.png",
        "simplicity": "Tapping a row returns to the dialog with the chosen repository and branch ready to confirm.",
        "simplicity_verdict": "pass",
        "visual": "The selected chip and branch fit the phone dialog; confirm and cancel actions keep 44px targets.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Re-ran phone registration after the compact sheet and touch-target correction; portrait behavior and persistence remain unchanged."
  },
  {
    "id": "task-desktop",
    "attempt": 3,
    "revision": "b6d5b28b80 plus compact sheet and touch-target correction",
    "digest": "b033ab5e0b0b97fd1be01d244e124b51580b7e28c15d1160b0a0c9e8b9c44200",
    "observed": "Chromium New Task Add menu scrolled by wheel to the final GitHub match with tabs and search fixed; the remote row was built, filtered to 20 matches, Escape preserved the draft and returned focus to the opener; reopening reached the final filtered match by arrows and Enter replaced only that row without creating a task.",
    "verdict": "pass",
    "evidence": [
      ".kandev/proof/workspace-picker-scroll/screens/desktop-task-add.png",
      ".kandev/proof/workspace-picker-scroll/screens/desktop-task-replace.png",
      ".kandev/proof/workspace-picker-scroll/logs/desktop-final.log",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt"
    ],
    "proof_environment": "local host Chromium 1024x500 with mock GitHub provider",
    "simulated_provider": true,
    "sha256": {
      ".kandev/proof/workspace-picker-scroll/screens/desktop-task-add.png": "0721e30323c81500b566b381810d870f346344985b1e2596ccc1b229411e1cc7",
      ".kandev/proof/workspace-picker-scroll/screens/desktop-task-replace.png": "fb988a402d77a03f405e4007240f44008f9b3f8278370a9a0936a5b36a6debfc",
      ".kandev/proof/workspace-picker-scroll/logs/desktop-final.log": "02dbf1ca5294770747c9ebc26149a896c8a2e9a533a7c67a7ab8da19739b1d51",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt": "176c616facd00e4080d0fbdd4158cbeccbde2c2cd1b833404c7d8d61097455f2"
    },
    "review": {
      "desktop/task-add": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/desktop-task-add.png",
        "simplicity": "Workspace tabs and search stay fixed while the GitHub results scroll independently.",
        "simplicity_verdict": "pass",
        "visual": "The Add popover fits 1024x500; the last row mock-user/zz-25, tabs, and Create new repository are visible without overlap.",
        "visual_verdict": "pass"
      },
      "desktop/task-replace": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/desktop-task-replace.png",
        "simplicity": "The filtered remote-row picker supports arrow focus and Enter replacement without submitting the task.",
        "simplicity_verdict": "pass",
        "visual": "The focused mock-user/shared-20 row is fully visible with a clear ring; the existing local row and footer remain intact.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Re-ran desktop New Task Add and replacement after the compact phone layout correction; no desktop regression."
  },
  {
    "id": "task-phone",
    "attempt": 4,
    "revision": "b6d5b28b80 plus compact sheet and touch-target correction",
    "digest": "b033ab5e0b0b97fd1be01d244e124b51580b7e28c15d1160b0a0c9e8b9c44200",
    "observed": "mobile-chrome final rerun passed 390x844 selection/replacement and compact checks: at 700x390 and 375x667 only results scroll, tabs/search/create action stay stationary and reachable, the last row is unclipped and hit-testable by touch and ArrowDown, and 700px local/remote rows measure at least 44px.",
    "verdict": "pass",
    "evidence": [
      ".kandev/proof/workspace-picker-scroll/screens/phone-task-add.png",
      ".kandev/proof/workspace-picker-scroll/screens/phone-task-add-compact.png",
      ".kandev/proof/workspace-picker-scroll/screens/phone-task-replace.png",
      ".kandev/proof/workspace-picker-scroll/logs/mobile-final.log",
      ".kandev/proof/workspace-picker-scroll/logs/mobile-adjacent-final.log",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt"
    ],
    "proof_environment": "local host mobile-chrome 390x844 with mock GitHub provider",
    "simulated_provider": true,
    "sha256": {
      ".kandev/proof/workspace-picker-scroll/screens/phone-task-add.png": "34dc1854995f2255dd232db577187f29335cf437ab9d09e8cadf2febb0e69a01",
      ".kandev/proof/workspace-picker-scroll/screens/phone-task-add-compact.png": "a0e2778bd22f76cb67b998d52fbf2736e964aa5fee780c415579037539e45b17",
      ".kandev/proof/workspace-picker-scroll/screens/phone-task-replace.png": "adfce6e66e60d5665ceb49ebedbac72e91802dd0eded2caebcd98fca7a7564b1",
      ".kandev/proof/workspace-picker-scroll/logs/mobile-final.log": "fa1ccdec1647a55bfd6c23a052f5c912c0f65bdd9ffbe286372b2f1a3c8fcea9",
      ".kandev/proof/workspace-picker-scroll/logs/mobile-adjacent-final.log": "63401913fb2cda1a9562e9799530bb6a5ac4bd24627dfa59e6d0c9c7a410afcb",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt": "176c616facd00e4080d0fbdd4158cbeccbde2c2cd1b833404c7d8d61097455f2"
    },
    "review": {
      "phone/task-add": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/phone-task-add.png",
        "simplicity": "The single Add sheet keeps tabs, GitHub filter, and search stationary over one touch-scrolling list.",
        "simplicity_verdict": "pass",
        "visual": "The 390x844 sheet exposes mock-user/zz-25 fully above Create new repository with no horizontal overflow.",
        "visual_verdict": "pass"
      },
      "phone/task-add-compact": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/phone-task-add-compact.png",
        "simplicity": "Tabs, GitHub filter, search, results, and Create new repository fit the short sheet; only results scroll.",
        "simplicity_verdict": "pass",
        "visual": "At 700x390 the final row mock-user/zz-25 is fully visible and hit-testable while tabs, search, and actions remain stationary.",
        "visual_verdict": "pass"
      },
      "phone/task-replace": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/phone-task-replace.png",
        "simplicity": "The nested remote-row sheet filters to 20 matches and replaces by touch while preserving the draft.",
        "simplicity_verdict": "pass",
        "visual": "The sheet stays within the viewport; the shared search value and final match mock-user/shared-20 are unobstructed with touch-sized rows.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Verified 390x844, 700x390 and 375x667 touch paths plus 700x390 keyboard navigation: only results scroll, controls stay reachable, final rows are unclipped and hit-testable, and 700px local/remote rows measure at least 44px."
  },
  {
    "id": "wheel",
    "attempt": 4,
    "revision": "078101034e plus short-landscape Add sheet layout correction",
    "digest": "6bfc4d4fc8b105d26db4865b498054dda66bf9adbfe8d9704fb1b48b1a41652e",
    "observed": "Chromium settings picker scrolled to the final mock-user/zz-25 row by wheel only; document and settings scroll offsets and search position stayed fixed; registration persisted after reload and API readback with no task created.",
    "verdict": "pass",
    "evidence": [
      ".kandev/proof/workspace-picker-scroll/screens/desktop-open.png",
      ".kandev/proof/workspace-picker-scroll/screens/desktop-scrolled.png",
      ".kandev/proof/workspace-picker-scroll/screens/desktop-selected.png",
      ".kandev/proof/workspace-picker-scroll/logs/desktop-final.log",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt"
    ],
    "review": {
      "desktop/open": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/desktop-open.png",
        "simplicity": "One search field above one scrolling result list; no competing controls.",
        "simplicity_verdict": "pass",
        "visual": "Dialog and picker align at 1024x500; rows are evenly spaced and the search stays above the list.",
        "visual_verdict": "pass"
      },
      "desktop/scrolled": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/desktop-scrolled.png",
        "simplicity": "Wheel scrolling reaches the last repository without moving the page or search.",
        "simplicity_verdict": "pass",
        "visual": "The final row mock-user/zz-25 is fully visible inside the popover with consistent row spacing.",
        "visual_verdict": "pass"
      },
      "desktop/selected": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/desktop-selected.png",
        "simplicity": "Selection collapses to one repository chip, a branch pill, and the confirm action.",
        "simplicity_verdict": "pass",
        "visual": "The chip, branch pill, hint text, and footer fit the modal cleanly without clipping.",
        "visual_verdict": "pass"
      }
    },
    "proof_environment": "local host Chromium 1024x500 with mock GitHub provider",
    "simulated_provider": true,
    "resolution": "Re-ran desktop wheel registration after the short-landscape phone sheet correction; desktop behavior and persistence remain unchanged.",
    "sha256": {
      ".kandev/proof/workspace-picker-scroll/screens/desktop-open.png": "92f1596bc8090d6c5eabcca087accbe293dfd724db53dd49f85a07f131fa76be",
      ".kandev/proof/workspace-picker-scroll/screens/desktop-scrolled.png": "dbab479f0c121bd11973a3773db2f012c239d4f4ebcf718bcc89f1ce299ba9b5",
      ".kandev/proof/workspace-picker-scroll/screens/desktop-selected.png": "0933976bc8d066be2db1a0233f8ccaeabd9a764448f3cc59eef4f7903753ff90",
      ".kandev/proof/workspace-picker-scroll/logs/desktop-final.log": "0ee1013e336482ad153109dca346cf8cade6e8c99c735624ed392634bc9ca78c",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt": "bc0309e4edbc303038f7631463bec845cf6009bba586bdab774ef58ec676f619"
    }
  },
  {
    "id": "filtered",
    "attempt": 4,
    "revision": "078101034e plus short-landscape Add sheet layout correction",
    "digest": "6bfc4d4fc8b105d26db4865b498054dda66bf9adbfe8d9704fb1b48b1a41652e",
    "observed": "Chromium filtered query with 20 matches traversed from search by ArrowDown; the final focused match mock-user/shared-20 stayed visible; Enter selected it, the dialog stayed open with confirm enabled, and no registration POST occurred.",
    "verdict": "pass",
    "evidence": [
      ".kandev/proof/workspace-picker-scroll/screens/desktop-filtered-focus.png",
      ".kandev/proof/workspace-picker-scroll/logs/desktop-final.log",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt"
    ],
    "review": {
      "desktop/filtered-focus": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/desktop-filtered-focus.png",
        "simplicity": "Filtered results keep search and the focused row visible while Enter selects.",
        "simplicity_verdict": "pass",
        "visual": "The focus ring clearly marks mock-user/shared-20 at the list bottom while the dialog remains open.",
        "visual_verdict": "pass"
      }
    },
    "proof_environment": "local host Chromium 1024x500 with mock GitHub provider",
    "simulated_provider": true,
    "resolution": "Re-ran filtered keyboard selection after the short-landscape correction; no desktop regression.",
    "sha256": {
      ".kandev/proof/workspace-picker-scroll/screens/desktop-filtered-focus.png": "1d72c2c38acb3197bbd8e8f3c974e360b02ce52e1a2706ad419bb26a9b59a31a",
      ".kandev/proof/workspace-picker-scroll/logs/desktop-final.log": "0ee1013e336482ad153109dca346cf8cade6e8c99c735624ed392634bc9ca78c",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt": "bc0309e4edbc303038f7631463bec845cf6009bba586bdab774ef58ec676f619"
    }
  },
  {
    "id": "touch",
    "attempt": 3,
    "revision": "078101034e plus short-landscape Add sheet layout correction",
    "digest": "6bfc4d4fc8b105d26db4865b498054dda66bf9adbfe8d9704fb1b48b1a41652e",
    "observed": "mobile-chrome touch test passed: the 45-row sheet scrolled by real touch events to mock-user/zz-25, the last row was fully visible and contained, tap returned to the dialog, and registration persisted after reload and API readback without horizontal overflow.",
    "verdict": "pass",
    "evidence": [
      ".kandev/proof/workspace-picker-scroll/screens/phone-sheet.png",
      ".kandev/proof/workspace-picker-scroll/screens/phone-selected.png",
      ".kandev/proof/workspace-picker-scroll/logs/mobile-final.log",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt"
    ],
    "review": {
      "phone/sheet": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/phone-sheet.png",
        "simplicity": "One touch-scrolling list sits under a stationary search field in the bottom sheet.",
        "simplicity_verdict": "pass",
        "visual": "The sheet fits the 390x844 viewport with touch-sized rows, the last row fully visible, and no horizontal overflow.",
        "visual_verdict": "pass"
      },
      "phone/selected": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/phone-selected.png",
        "simplicity": "Tapping a row returns to the dialog with the chosen repository and branch ready to confirm.",
        "simplicity_verdict": "pass",
        "visual": "The selected chip and branch fit the phone dialog; confirm and cancel actions keep 44px targets.",
        "visual_verdict": "pass"
      }
    },
    "proof_environment": "local host mobile-chrome 390x844 with mock GitHub provider",
    "simulated_provider": true,
    "resolution": "Re-ran phone registration after the short-landscape correction; portrait behavior and persistence remain unchanged.",
    "sha256": {
      ".kandev/proof/workspace-picker-scroll/screens/phone-sheet.png": "b967961ed78929d5ca2eaa1a4cc1c6a06d8a23d099f1869be77104208e6b9b41",
      ".kandev/proof/workspace-picker-scroll/screens/phone-selected.png": "db3666dc7cdfcb65ab2b7c97b49eacdc9dc5fba3fedb8db0d681128c64206c28",
      ".kandev/proof/workspace-picker-scroll/logs/mobile-final.log": "5ed7e3e389ecea93f58dffbd96b6c38455fd5404ddd25ec6e83d4a2323856397",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt": "bc0309e4edbc303038f7631463bec845cf6009bba586bdab774ef58ec676f619"
    }
  },
  {
    "id": "task-desktop",
    "attempt": 4,
    "revision": "078101034e plus short-landscape Add sheet layout correction",
    "digest": "6bfc4d4fc8b105d26db4865b498054dda66bf9adbfe8d9704fb1b48b1a41652e",
    "observed": "Chromium New Task Add menu scrolled by wheel to the final GitHub match with tabs and search fixed; the remote row was built, filtered to 20 matches, Escape preserved the draft and returned focus to the opener; reopening reached the final filtered match by arrows and Enter replaced only that row without creating a task.",
    "verdict": "pass",
    "evidence": [
      ".kandev/proof/workspace-picker-scroll/screens/desktop-task-add.png",
      ".kandev/proof/workspace-picker-scroll/screens/desktop-task-replace.png",
      ".kandev/proof/workspace-picker-scroll/logs/desktop-final.log",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt"
    ],
    "review": {
      "desktop/task-add": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/desktop-task-add.png",
        "simplicity": "Workspace tabs and search stay fixed while the GitHub results scroll independently.",
        "simplicity_verdict": "pass",
        "visual": "The Add popover fits 1024x500; the last row mock-user/zz-25, tabs, and Create new repository are visible without overlap.",
        "visual_verdict": "pass"
      },
      "desktop/task-replace": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/desktop-task-replace.png",
        "simplicity": "The filtered remote-row picker supports arrow focus and Enter replacement without submitting the task.",
        "simplicity_verdict": "pass",
        "visual": "The focused mock-user/shared-20 row is fully visible with a clear ring; the existing local row and footer remain intact.",
        "visual_verdict": "pass"
      }
    },
    "proof_environment": "local host Chromium 1024x500 with mock GitHub provider",
    "simulated_provider": true,
    "resolution": "Re-ran desktop New Task Add and replacement after the short-landscape correction; no desktop regression.",
    "sha256": {
      ".kandev/proof/workspace-picker-scroll/screens/desktop-task-add.png": "d782032caf34d8018f00304c5735c4c5ff32f9bcb24fd11a646446c701a78f6f",
      ".kandev/proof/workspace-picker-scroll/screens/desktop-task-replace.png": "fb988a402d77a03f405e4007240f44008f9b3f8278370a9a0936a5b36a6debfc",
      ".kandev/proof/workspace-picker-scroll/logs/desktop-final.log": "0ee1013e336482ad153109dca346cf8cade6e8c99c735624ed392634bc9ca78c",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt": "bc0309e4edbc303038f7631463bec845cf6009bba586bdab774ef58ec676f619"
    }
  },
  {
    "id": "task-phone",
    "attempt": 5,
    "revision": "078101034e plus short-landscape Add sheet layout correction",
    "digest": "6bfc4d4fc8b105d26db4865b498054dda66bf9adbfe8d9704fb1b48b1a41652e",
    "observed": "mobile-chrome final rerun passed: at 568x320 the results viewport fits full 44px rows and the final row is fully readable and hit-testable; 640x360, 667x375 and 700x390 keep tabs/search/actions stationary with only results scrolling; 390x844 selection/replacement/persistence remain green.",
    "verdict": "pass",
    "evidence": [
      ".kandev/proof/workspace-picker-scroll/screens/phone-task-add.png",
      ".kandev/proof/workspace-picker-scroll/screens/phone-task-add-compact.png",
      ".kandev/proof/workspace-picker-scroll/screens/phone-task-replace.png",
      ".kandev/proof/workspace-picker-scroll/logs/mobile-final.log",
      ".kandev/proof/workspace-picker-scroll/logs/mobile-adjacent-final.log",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt"
    ],
    "review": {
      "phone/task-add": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/phone-task-add.png",
        "simplicity": "The single Add sheet keeps tabs, GitHub filter, and search stationary over one touch-scrolling list.",
        "simplicity_verdict": "pass",
        "visual": "The 390x844 sheet exposes mock-user/zz-25 fully above Create new repository with no horizontal overflow.",
        "visual_verdict": "pass"
      },
      "phone/task-add-compact": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/phone-task-add-compact.png",
        "simplicity": "At 568x320 tabs, filter, search, results, and Create new repository fit the full-height sheet; only results scroll.",
        "simplicity_verdict": "pass",
        "visual": "The final row mock-user/zz-25 is fully readable and hit-testable while tabs, search, and actions remain stationary; the same layout is verified through 640x360, 667x375 and 700x390.",
        "visual_verdict": "pass"
      },
      "phone/task-replace": {
        "capture": ".kandev/proof/workspace-picker-scroll/screens/phone-task-replace.png",
        "simplicity": "The nested remote-row sheet filters to 20 matches and replaces by touch while preserving the draft.",
        "simplicity_verdict": "pass",
        "visual": "The sheet stays within the viewport; the shared search value and final match mock-user/shared-20 are unobstructed with touch-sized rows.",
        "visual_verdict": "pass"
      }
    },
    "proof_environment": "local host mobile-chrome 390x844 with mock GitHub provider",
    "simulated_provider": true,
    "resolution": "Verified 568x320, 640x360, 667x375, 700x390, 375x667 and 390x844: full-height compact short-landscape sheet keeps fixed controls stationary, results viewport >=44px, final row unclipped and hit-testable by touch and keyboard, and actions reachable.",
    "sha256": {
      ".kandev/proof/workspace-picker-scroll/screens/phone-task-add.png": "34dc1854995f2255dd232db577187f29335cf437ab9d09e8cadf2febb0e69a01",
      ".kandev/proof/workspace-picker-scroll/screens/phone-task-add-compact.png": "720a8f24bc96deb4316891abd5d70bd9c6923bf90578852abd0db2e293e78caf",
      ".kandev/proof/workspace-picker-scroll/screens/phone-task-replace.png": "c675411c0d02d5aa781cdc8d8c3b03287c221ca41348b4d7dbe1482e6ab52042",
      ".kandev/proof/workspace-picker-scroll/logs/mobile-final.log": "5ed7e3e389ecea93f58dffbd96b6c38455fd5404ddd25ec6e83d4a2323856397",
      ".kandev/proof/workspace-picker-scroll/logs/mobile-adjacent-final.log": "f06ed555294a2bca60688608a9c9751c09bc8c2873e687dee6a8f3e5dca50668",
      ".kandev/proof/workspace-picker-scroll/logs/checks.txt": "bc0309e4edbc303038f7631463bec845cf6009bba586bdab774ef58ec676f619"
    }
  }
]
```
