---
created: 2026-12-16
status: done
requirements:
  - REQ-UI-MOBILE-TASK-LAYOUT-001
  - REQ-UI-MOBILE-TASK-LAYOUT-002
system_design:
  - ../../specs/ui/system-design/mobile-task-layout.md
legacy_specs: []
---

# Mobile task layout

## Overview

Follow the List to Create to chat journey in Task 01. Start with the wide phone where creation can block the rest of the flow.

## Scope

Restore reachable actions and tab spacing. Exclude backend, copy, navigation and desktop redesign.

## Technical approach

Keep the existing components and state. In task-create-dialog.tsx and task-create-dialog-footer.tsx align TaskCreateDialogContent and TaskCreateDialogFooter at md and separate form scrolling from submission. Use the visual viewport for keyboard-sized dialog bounds. In mobile-tasks-page-client.tsx and sidebar-view-chips.tsx inset the phone-only tab faces. The phone composer action sizing is already present in base commit `004d2389ba9e`; preserve it and add regression coverage for usage, resizing, and consecutive sending.

Task 02 independently tightens the phone Files and Changes panels. Apply local padding overrides in TaskFilesPanel and MobileChangesPanel, align measured file rows with their virtualizer estimates and flow tree statistics beside short names. Keep shared primitives unchanged.

## ASCII UI preview

UI-01. Phone List + opens creation (.1). The screenshot loses the right edge. Fill the screen and pin the footer, including when Create is disabled or the keyboard reduces height.

```text
Before: [worktree hint ...       | offscreen actions
After:  +------------------------+
        | Repositories           |
        | Prompt                 |
        | Agent / workspace      | scroll
        | Workflow / step        |
        | Advanced settings v    |
        | Options and hints      |
        +------------------------+
        | [Cancel] [Create task] | fixed
        +------------------------+
```

UI-02. Phone task chat with usage (.2). The draft scrolls above both action groups. Omit empty usage space.

```text
Before: |           usage cost |
        +--- clipped actions --+
After:  | Continue working...  |
        |           usage cost |
        | [+] [Model v] [...] [Send] |
```

UI-03. Phone List at rest (.3). Keep the tabs above scrolling results.

```text
Before: --------header--------     After: --------header--------
        [All tasks] Archived
        First result                      [All tasks] Archived

                                          First result
```

UI-04. Desktop reference (.4), unchanged entry points.

```text
List with sidebar    Centered dialog          Task chat
[views] | results    [prompt and settings]    [editor           ]
        |            [hint] [Cancel] [Create] [tools ...] [Send]
```

Grouping and containment are required. Labels and widths illustrate existing localized actions. Verify each view against the corresponding scenario.

UI-05. Views > Files and Views > Changes, phone (.1 to .3 of REQ-UI-MOBILE-TASK-LAYOUT-002). The screenshots show nested insets and stacked counts even on short paths. Use a single gutter and contiguous rows. Toolbars and review progress stay fixed while each tree scrolls.

```text
Before Files                  Before Changes
    > apps             ...        plan.md       ...
                                  +90
Phone Files                   Phone Changes
[path ...] [+] [...] [find]   [Diff] [Review] [more]
v apps                 ...    Unstaged (7)  [Stage all]
  v web                ...    v docs
    index.ts           ...      plan.md +90 A       ...
  config.ts            ...      long-file-name.md   ...
                                  +25 -14 M
                              ----------- 0/7 reviewed

Desktop unchanged
[Files | tree ...] [Editor] [Changes | file +/- actions]
```

Names and icons illustrate grouping. Keep existing toolbar commands, wrapping fallback and separate menu targets. Check geometry, menu dismissal and navigation in Task 02.

## Tests

Rendered geometry and touch dispatch need a browser. Use the existing fixtures and extend the following Playwright cases.

## E2E tests

- AC-UI-MOBILE-TASK-LAYOUT-001.1 in `apps/web/e2e/tests/task/mobile-task-create-composition.spec.ts` (mobile-chrome), phone Create Task retains visible touch submission.
- AC-UI-MOBILE-TASK-LAYOUT-001.2 in `apps/web/e2e/tests/chat/mobile-composer-focus-after-send.spec.ts` (mobile-chrome), keeps the composer focused across consecutive touch sends.
- AC-UI-MOBILE-TASK-LAYOUT-001.3 in `apps/web/e2e/tests/task/mobile-list-saved-views.spec.ts` (mobile-chrome), saved views: phone List selects the saved view for its active workspace.
- AC-UI-MOBILE-TASK-LAYOUT-001.4 in `apps/web/e2e/tests/task/mobile-task-create-composition.spec.ts` (mobile-chrome), delayed More options leaves Plan mode readable and hit-testable; in `apps/web/e2e/tests/task/task-create-composition.spec.ts` (chromium), responsive task layout retains desktop controls and its Ctrl+Enter tooltip.

- AC-UI-MOBILE-TASK-LAYOUT-002.1 in task/mobile-large-file-tree-virtualization.spec.ts and git/mobile-large-changes-virtualization.spec.ts, extend bounded row window and tree directory checks on mobile-chrome.
- AC-UI-MOBILE-TASK-LAYOUT-002.2 in task/mobile-changes-panel.spec.ts, extend compact file rows and deep tree rows on mobile-chrome.
- AC-UI-MOBILE-TASK-LAYOUT-002.3 in the same mobile suites and task/large-file-tree-virtualization.spec.ts and git/large-changes-virtualization.spec.ts on chromium, verify last-row navigation and desktop resize recovery.

## Work orders

- [x] [Task 01 – Mobile task layout](task-01-mobile-layout.md)
- [x] [Task 02 – Compact Files and Changes](task-02-panel-spacing.md)

## Verification results

Implementation and verification are complete. Typecheck, lint, focused unit tests, production build, mobile and desktop browser tests, specification validation, spec lint, work-order validation, and implement handoff passed. Both work orders have current digests and complete surface reviews. The exact results, retained failed attempts, screenshots, and limitations are in the [verification report](evidence/verification.md).

## Risks

The 640px dialog transition can hide submission even when the element is mounted. A fixed editor height can clip Send only after usage appears. Shared chip styling can affect desktop.

Stale row estimates can cause jumps when opening deeply nested changes.
