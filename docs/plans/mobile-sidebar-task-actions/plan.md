---
created: 2026-12-03
status: implemented
requirements:
  - REQ-UI-MOBILE-SIDEBAR-TASK-ACTIONS-001
system_design:
  - ../../specs/ui/system-design/mobile-sidebar-task-actions.md
legacy_specs: []
---

# Implementation Plan — Mobile Sidebar Task Actions

## Overview

Deliver the touch fix and the phone sheet in one work order. The sheet replaces the phone menu content that cancels swipes. It also provides the fixed header and one surface for nested actions.

## Scope

- Both phone sidebar entry points, the existing explicit task action button, and the long-press shortcut.
- Native list scrolling, a fixed task header with Close, an overflow cue, and in-sheet nested navigation with scroll and focus restoration.
- Existing task, selection, plugin, and confirmation behavior. Update the phone usage instructions in the [public task guide](../../public/tasks-and-workflows.md) when the sheet ships.

Tablet and desktop action menus, other mobile menu consumers, and backend contracts are outside the presentation change.

## Technical approach

Use the [requirements](../../specs/ui/requirements/mobile-sidebar-task-actions.md) and [system design](../../specs/ui/system-design/mobile-sidebar-task-actions.md). Route the phone opener before it synthesizes a desktop context-menu event. Reuse the sidebar menu's action derivation and the fixed-header Drawer pattern from `TaskManagementSheet`. Scope drag activation to the row's DOM subtree so sheet events can reach native scrolling. Use one page stack instead of portaling each nested list.

## ASCII UI preview

**UI-01 — Phone, root.** Tap the task row's options button from either sidebar. The header is fixed. The actions scroll. The faint cue shows only while more rows are below.

```text
  Sidebar task row             [...]

  +---------------------------------+
  | Task actions            [Close] |
  | Review deployment notes        |
  +---------------------------------+
  | Pin                             |
  | Color                         > |
  | Priority                      > |
  | ------------------------------- |
  | Edit                            |
  | Rename                          |
  | ... other applicable actions    |
  |    [overflow fade if needed]    |
  +---------------------------------+
```

**UI-02 — Phone, child.** Select Priority. Back restores the previous list and option. Close dismisses the sheet. Longer Move to and Link pages use the same body.

```text
  +---------------------------------+
  | [Back] Priority         [Close] |
  | Review deployment notes        |
  +---------------------------------+
  | Critical                        |
  | High                   Selected |
  | Medium                          |
  | Low                             |
  +---------------------------------+
```

**UI-03 — Tablet and desktop, existing anchored menu.** The row opens the existing menu. Desktop hover and keyboard navigation can open a submenu alongside it.

```text
  Review deployment notes [...]
                           +-----------+
                           | Pin       |
                           | Priority >| +----------+
                           | Edit      | | Critical |
                           | ...       | | High     |
                           +-----------+ +----------+
```

The fixed controls, one scroll region, and single-sheet drill-in are structural requirements. The task title, spacing, and example action subset are illustrative. UI-01 maps to criteria 001.1 and 001.2. UI-02 maps to criteria 001.3 and 001.4. UI-03 covers compatibility in criteria 001.1 and 001.4.

## Tests

- Extend `task-switcher-context-menu.test.tsx` for opening and closing without mutation and for retained sidebar action eligibility where existing cases do not cover the presentation adapter.
- Run `task-management-drawer.test.tsx`. Its existing cases protect the other consumer's Move to navigation and step details if the shell is shared.

## E2E tests

- Extend `mobile-sidebar-task-actions.spec.ts` in `mobile-chrome`. Replace programmatic scrolling in the grouped-menu case with a Chromium touch gesture. Exercise the other sidebar entry point and widths of 667 and 767 CSS pixels. Cover 001.1–001.4 with containment, scroll isolation, Back, Close, focus return, and existing action handoffs.
- Run `mobile-subtask-reparent-drag-drop.spec.ts` and `mobile-sidebar-action-keyboard.spec.ts` to protect long-press cancellation and keyboard access. Run `task-menu-grouping.spec.ts` in `chromium` for the desktop menu.
- Audit the mobile E2E callers that target sidebar action menu roles. Migrate assertions to the phone sheet's semantic controls and run the affected scenarios. Review a short portrait and landscape capture, including the overflow cue and nested header.

## Work orders

- [x] [Task 01 — Ship the touch-scrollable sidebar action sheet](task-01-sidebar-action-sheet.md)

## Verification results

The investigation reproduced a zero-pixel swipe on both sidebar paths in Chromium at 393 × 480, 393 × 851, and 667 × 375. At 393 × 480, a browser-only touch handler bypass let the same swipe scroll 203–204 CSS pixels. The completed checks and caller reruns are recorded in [Task 01](task-01-sidebar-action-sheet.md#results).

## Risks

- Existing action items include nested provider choices, bulk actions, and confirmation handoffs. Preserve eligibility and event ordering as the rendering changes.
- Portal events can still reach a sortable ancestor in React. Test both a swipe and long-press with a draggable task.
- The completion gate uses Chromium touch input and the responsive checks in the work order. Physical-device and Safari checks are optional follow-ups for browser-specific behavior.
