---
created: 2026-12-20
status: implemented
requirements:
  - REQ-TASKS-MIXED-REPOSITORIES-004
system_design:
  - ../../specs/tasks/system-design/mixed-repository-selection.md
legacy_specs: []
---

# Mobile repository picker

## Overview

Show where the task will run before the user writes a prompt. Replace the isolated plus with a compact button. Give Add the same alignment and tap area as the selected items in the bottom sheet.

One work order covers the button and sheet together. Both read the same [task draft](../../specs/tasks/requirements/mixed-repository-selection.md#req-tasks-mixed-repositories-004-workspace-contents-and-shared-add-menu). Tasks owns this change because the selected sources define the input for task creation.

## Scope

### In scope

New Task and editable New Subtask share the inline selector. Keep inherited restrictions, error recovery, repository sets, folders and branch controls. Include localized labels and update the phone instructions in the task guide with the implementation.

### Out of scope

Keep the desktop popover, Quick Chat toolbar, prompt tools, search order, executor rules and saved preferences. No API or storage changes.

## ASCII UI preview

### UI-01: New Task before the prompt

The supplied phone view shows only a plus. The existing button hides its text visually. Proposed states below are alternatives at the same location. Keep the optional title field in its current order.

```text
Phone today                 Phone with one repository
+                           [ </> kandev   Y main  v ]
[ Write a prompt ... ]      [ Write a prompt ... ]

Phone with no selection            Phone with three items
[ + Add repository or folder v ]   [ </> kandev  +2  v ]

Phone with one folder       Phone awaiting remote details
[ dir assets  v ]           [ </> Remote repository  v ]
```

The whole button opens UI-02. The empty button goes directly to UI-03. Names, icons and spacing are illustrative. The label, chevron and state are required. The button fits its content and aligns with the prompt's leading edge. Keep one line at standard size. Allow translated actions to wrap.

### UI-02: Phone management sheet

```text
Today                         Proposed
Repositories (1)    Done      Repositories (1)            Done
[ kandev from: main x ]       +------------------------------+
                              | </> kandev    Y main v    x  |
Add                           |------------------------------|
                              | +  Add repository or folder >|
                              +------------------------------+

Mixed selection                    Locked selection
Workspace contents (2)    Done     Repositories (1)      Done
| </> kandev      Y main v   x |   | </> kandev       Y main |
| dir assets                 x |
| +  Add repository or folder >|
```

Keep the header fixed. Scroll the group vertically with the sheet body. Each item occupies the full available width. The name, branch and remove actions have separate targets. Keep any base, policy, retry or error details with their item. Place the optional fresh branch switch outside the group. Hide unavailable edits on locked rows. Removing the last item leaves Done and the labeled Add row available.

### UI-03: Phone Add and desktop reference

```text
Phone after Add                  Desktop unchanged
Add to workspace       Back      [ kandev  from: main x ] [ + Add ]
Repositories  Folders  Sets      [ + Add Repository/Folder ] (empty)
[ Search or paste URL     ]
All sources v   Sort Refresh
  kandev          added
  tools
```

Use one stable sheet for all three tabs. Group tabs in a segmented control without an extra divider. Give search its own row on portrait phones. Use smaller hints and a compact source label. Keep search, tabs and the header above scrolling results. Back returns to UI-02. With no selections, Done replaces Back. Selection closes the sheet and updates UI-01. Preserve the existing disabled Folders reason when the executor cannot use folders.

## Technical approach

1. In `apps/web/components/task-create-dialog-mixed-repository-chips.tsx`, use `useResponsiveBreakpoint().isMobile` for inline phones as well as the existing coarse pointer condition. Preserve toolbar routing. Pass the resolved selections through `MobileMixedRepositorySurface` instead of maintaining a second count.
2. Follow the icon, context and chevron pattern of `task/mobile/mobile-pill-button.tsx` in the existing drawer trigger. Keep its ref, portal and dialog semantics. A 36px face fits inside a 44px target. Use a subtle tinted surface and visible focus. Trim long names and branch text independently. Reserve the count and chevron. Preserve full safe labels for assistive technology.
3. In `task-create-dialog-mixed-repository-chips-surfaces.tsx`, keep `MobilePickerSheet` for this temporary choice. Use one inset group with thin dividers. Align the plus and accent label under the source icon and name. The trailing chevron points forward. The entire Add row opens the existing tabs. Use the same localized label on the empty button. Use a contents title when folders are present.
4. Give the existing row components a sheet-specific layout. Use the same Tabler icon weight and theme tokens throughout. Preserve the local, remote and folder callbacks. Avoid duplicated controls, hover dependencies and new animation. Reuse the sheet's safe area and dynamic height. Contain overscroll in the active list.

## Tests

Extend `apps/web/components/task-create-dialog-mixed-repository-chips.test.tsx`. Use the existing navigation, last removal and locked row tests. Cover safe names, pending branches and counts in a table of inputs. Use rendered checks for geometry.

## E2E tests

All suffixes below refer to `AC-TASKS-MIXED-REPOSITORIES-004`. Run the cases under `apps/web/e2e/tests/task/` with the [work order commands](task-01-mobile-picker.md#verification).

| Views | Criteria | Project and case |
| --- | --- | --- |
| UI-01, UI-02, UI-03 | .4, .7, .10 | mobile-chrome, `mobile-create-task-repository-selection.spec.ts`, extend “marks an existing repository and ignores a duplicate selection” through removal and reopen |
| UI-01, UI-02 | .7, .10 | mobile-chrome, `mobile-create-task-mixed-repositories.spec.ts`, “uses one repository sheet and submits ordered mixed rows” |
| UI-01, UI-02, UI-03 | .7, .10 | mobile-chrome, `mobile-create-task-workspace-contents.spec.ts`, “mobile task creation adds a folder through one contents sheet”, and `mobile-create-subtask-mixed-repositories.spec.ts`, “edits inherited sources in one repository sheet” |
| UI-01, UI-03 | .2, .4, .10 | chromium, `create-task-mixed-repositories.spec.ts`, “removing the last row leaves an explicit empty draft” and a narrow fine-pointer check |

## Work orders

- [x] [Task 01. Show the mobile selection and group the sheet actions](task-01-mobile-picker.md)

## Decisions

2026-12-20. The user requested visible access, better use of closed space and a clear Add action. The proposed design updates 004.2, 004.4 and 004.7 and adds 004.10. The phone summary replaces the generic Add label for selected contents. The sheet uses the full action label. The user authorized implementation of this design. Check entry, management, mixed sources and desktop behavior. The [original](../mixed-repository-selection/plan.md), [contents](../workspace-contents-creation/plan.md) and [executor](../executor-aware-workspace-sources/plan.md) packages retain their historical results.

2026-12-20. The user flagged oversized field hints, the source label, the tab divider and cramped space in UI-03. Refine 004.7 within the existing Add view. Keep the 44px targets, native source selector and touch input sizing. Recheck all scenarios with particular attention to entry, mixed sources and fit.

## Verification results

Implementation checks on 2026-12-20 used the working tree on `c3b72fdf3729d2e56e8b7367b60ffa31220ae113`. See [commands](task-01-mobile-picker.md#verification) and [scenario results](task-01-mobile-picker.md#results). The checkout includes new plan files and CSS. No staged files.

- Before the change, five component assertions failed. The browser reported `Repositories (1)` and `Repositories (8)` in place of the first name and extra count. The new summary reads the ordered selections and excludes empty local placeholders.
- The first integrated phone run passed 13 of 14 checks. The prompt kept the draft, but the assertion read it as an input. Checking rendered text fixed the assertion. The focused run passed all three cases.
- A 320px dark theme capture with French text at 125% showed a clipped repository and branch. A label width assertion reproduced it. In narrow groups the branch now moves below the repository. The focused check passed.
- The frozen install, 11 component tests, locale generation and checks, type check and scoped lint passed. Locale validation required plural forms. Lint required simpler helpers and fewer repeated literals. The retained locale diff includes only picker keys.
- Local runs use `proof_environment=local_simulated` and `simulated_provider=true`. The app uses a seeded workspace, local Git repositories and mock provider data. Chromium emulates a Pixel 5 at 393 × 727 with touch. Other sizes include 568 × 320, 568 × 450 and widths 320, 360, 390 and 768. Desktop Chrome uses a fine pointer at 1280 × 720, 767 × 850 and 768 × 850. English uses the light theme. The French case uses the dark theme.
- The host runner used loopback, the bundled browser libraries and `CAPTURE_PR_ASSETS=1`. After a fresh build, `--reuse-build` verified compatible artifacts and rebuilt changed inputs. Initial setup attempts required clearing inherited service configuration, loading browser libraries and rebuilding after locale generation.
- The original runs passed all 15 phone cases and all 3 desktop cases. All 63 public documentation tests passed. Public page validation, specification validation, specification lint, formatting and the whitespace check passed.
- The highest review priority is the summary after changes to branch or selection order. The component test restores a repository with an edited branch after removing a folder. The browser tests read saved task contents from the API. No physical device or live provider was used.

### Add sheet correction

- In the initial dark phone view at 393 × 852, the drawer changed from 483px to 376px to 323px. The source label and hints were 16px. Search had just 109px of space. The focused set and folder cases failed on hint size and sheet height.
- In the updated view the drawer stays at 682px. All three hints and the displayed source label use 13px at normal text size. Search spans 345px. The native controls retain their 16px input text and 44px targets. The segmented control aligns with search. No extra line separates the two.
- The first landscape check showed only 9px of a 48px folder row at 568 × 320. The path now stays in place while the breadcrumb, folder list and confirmation scroll together on short screens. A complete row and the confirmation both passed the viewport check.
- The test instance used the current web build and the same isolated database. Fresh Chromium sessions checked its direct Tailscale address with touch emulation in dark mode. The test service stayed running for the user.
- The final 8 GB systemd runs passed 16 mobile and 3 desktop browser tests, 40 component tests, locale validation, type checks and scoped lint. The source label now uses simple conditions after a lint warning. All 63 public documentation tests and both specification checks passed.

### Integration with Quick Chat

The latest Quick Chat changes kept the toolbar source icon and added a desktop dismissal check. The integrated version preserves both. All 16 phone tests, 3 desktop tests and 40 component tests passed after integration. The isolated test service was stopped after user testing.

### Review fixes

At 767px a mouse click on the repository option reached the parent sheet. Nested pickers now use drawers. The regression test selects a repository and branch with a mouse before resizing to desktop. The short phone test now uses Tab, Shift+Tab and Enter to reach and activate the picker controls.

## Risks

A count can hide an incorrect branch or include an empty placeholder. Compare the summary with the open sheet and saved task. Shared row styles could affect Quick Chat or desktop. Scope the group to inline management.
