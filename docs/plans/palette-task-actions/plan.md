---
created: 2026-12-17
status: in_progress
requirements:
  - REQ-TASKS-PALETTE-ACTIONS-001
  - REQ-TASKS-PALETTE-ACTIONS-002
system_design:
  - ../../specs/tasks/system-design/palette-task-actions.md
legacy_specs: []
---

# Implementation plan for task actions in the desktop command palette

## Overview

Find a task, open Actions and change it without leaving the current task.
First deliver the complete menu through right-click and a footer button. Then connect a configurable shortcut to the same entry point.
This order lets us verify the task identity and confirmation flow before changing keyboard dispatch.

[Requirements](../../specs/tasks/requirements/palette-task-actions.md) · [System design](../../specs/tasks/system-design/palette-task-actions.md)

## Example

1. While reviewing task A, press Cmd+K and search for task B.
2. Highlight B and press Cmd+K again, or right-click B.
3. Type "priority" and press Enter. Choose High.
4. The palette closes. B now has high priority. A remains open.

At step 3, Escape returns to the original results. A normal Enter on B opens it.

## Decisions

On 2026-12-17 the requester chose the full applicable sidebar menu, including plugins and existing confirmations.
The reference image informs the floating panel, title and grouped actions.
The proposal adds Open task first and uses the footer as the common anchor. The independent shortcut defaults to Mod+K.
Desktop covers the app and browser. Phones keep the task picker.

### 2026-12-17. Search above the actions

The requester moved search from the bottom of the panel to the top so users can search first.
Focus the field directly below the task title on entry. Keep it above the choices at every level.
For AC-TASKS-PALETTE-ACTIONS-001.4, AC-TASKS-PALETTE-ACTIONS-001.8 and AC-TASKS-PALETTE-ACTIONS-002.1,
check immediate typing and field position in `entry`, `navigate`, `layout` and `chord`.

## Scope

### In scope

- Commands previews and Tasks results, including archived and conversation matches.
- Searchable actions, nested choices, guarded execution and keyboard preferences.

### Out of scope

Bulk selection, action-specific key assignments, new task operations, a phone redesign and changes to search or native menus.

## Technical approach

- In `apps/web/components/command-panel-results.tsx`, use the shared `TaskResultItem` for context clicks. In `command-panel.tsx`, resolve the selected result and capture its identity. Add the anchor in `command-panel-footer.tsx`.
- Mount one local action host for a requested task. Reuse `buildSidebarTaskCommands`, `useTaskCommandChoices` and the row handlers. Follow the [inventory](../../specs/tasks/system-design/palette-task-actions.md#action-inventory) for missing actions and archived rules. Keep active-task registration separate.
- Keep the action list independent of the outer command list. Preserve the subject through form handoff. Use the existing API and stores. No schema changes.
- In `lib/keyboard/shortcut-overrides.ts` add the contextual binding. Coordinate local dispatch, the window toggle, conflict reporting and capture listeners. Update the [task how-to](../../public/tasks-and-workflows.md#task-actions-from-the-command-palette) with both entry paths and the target distinction.

## ASCII UI preview

### UI-01: Desktop result and Actions

From Commands or Tasks, right-click the second result or choose Actions. The empty search field has focus. Type immediately to filter the actions. The example shows part of the list.

```text
+----------------------------------------------------------+
| parser                      Commands  [Tasks]  Files     |
|   Parser test suite                                      |
| > Fix parser timeout                        In progress  |
|                         +------------------------------+ |
|   Parser docs           | Fix parser timeout  /  Core  | |
|                         | Search actions...            | |
|                         |------------------------------| |
|                         | > Open task            Enter | |
|                         |------------------------------| |
|                         |   Pin                        | |
|                         |   Color                    > | |
|                         |   Priority                 > | |
|                         |------------------------------| |
|                         |   Edit                       | |
|                         |   Rename                     | |
|                         |   Duplicate       (disabled) | |
|                         |   ...                        | |
|                         +------------------------------+ |
| Up/Down   Tab Scope   Enter Open   Esc Close   [Actions] |
+----------------------------------------------------------+
```

Keep the footer anchor and selected result visible. Fix search directly below the task title. Only the list below search scrolls.
Use the sidebar icons and dividers. Show only working key hints. Titles, spacing and choice samples are illustrative.
Check AC-TASKS-PALETTE-ACTIONS-001.1 through 001.4 and 001.8 in `entry`, `inventory` and `layout`.

### UI-02: Nested actions, recovery and confirmation

```text
[Back] Fix parser timeout / Priority      Fix parser timeout
       [ Search choices... ]              [ xyz                 ]
       > High                             No matching actions

Fix parser timeout                        Fix parser timeout
[ Search actions... ]                     [ Search actions... ]
Loading actions...                        Cannot load actions. [Retry]

Fix parser timeout                        Delete "Fix parser timeout"?
[ Search actions... ]                     Existing cleanup choices
  ...                                     [Cancel] [Delete]
  Archive
  Delete
```

These are separate states. Back and Escape return one level. A form or confirmation takes focus after the palette closes.
Check AC-TASKS-PALETTE-ACTIONS-001.4 through 001.7 in `navigate`, `execute`, `removal` and `stale`.

### UI-03: Existing phone paths

```text
Search tasks drawer          Task picker > Task actions
+------------------------+   +------------------------+
|                [Close] |   | Task actions   [Close] |
| parser                 |   | Fix parser timeout     |
| Commands  [Tasks]      |   | Pin                    |
| > Fix parser timeout   |   | Priority             > |
|   Parser docs          |   | ...                    |
+------------------------+   +------------------------+
```

These are separate inset drawers. Tapping the result opens it. The picker offers actions through its row overflow.
Each drawer keeps one contained scroller and bottom safe-area clearance. Check AC-TASKS-PALETTE-ACTIONS-001.8 in `phone`.

### UI-04: Shortcut hint and Preferences

```text
Desktop palette footer with a task selected
Enter Open    Esc Close                     [Actions  Cmd K]

Preferences > Keyboard Shortcuts
[ Filter shortcuts...                                  ]
Command Panel                                  [Cmd K]
Task actions in command panel                  [Cmd K] [Clear]
After recording                        [Alt J] [Clear] [Reset]
After clearing                                 [Record] [Reset]
Invalid entry                 Choose a modified shortcut.

Phone settings, same preference
Task actions in command panel
[Ctrl K]   [Clear]
```

Show only the current state. Use platform keycaps. Keep the existing settings Save control.
After clearing, the palette button still reads Actions. The phone setting configures desktop use.
Check AC-TASKS-PALETTE-ACTIONS-002.1 through 002.3 in `chord`, `preferences` and `conflicts`.

## Tests

Paths below start in `apps/web`. The browser tests cover focus, selection and nested navigation in the rendered palette.

| Criteria under AC-TASKS-PALETTE-ACTIONS | Test coverage |
| --- | --- |
| 001.1, 001.2, 001.4, 001.5 | `e2e/tests/task/command-palette-result-actions.spec.ts` covers right-click, immediate typing, nested search, focus and dismissal. `e2e/tests/task/conversation-search.spec.ts` checks the matched session. |
| 001.3, 001.6 | `components/task-commands.test.tsx`, `components/task-command-choices.test.tsx` and `components/task/task-switcher-context-menu.test.tsx` cover groups, handlers, restricted choices and plugin removal. Browser tests check confirmation targets, cancellation and move recovery. |
| 001.7 | `hooks/use-palette-task-actions.test.ts` covers stale responses, invalid subjects, access loss and rename. |
| 001.8 | Rendered layout and phone tests below. |
| 002.1, 002.3 | `hooks/use-command-panel-shortcuts.test.ts` and the result actions browser tests cover scope switching, repeated keys and composition. |
| 002.2 | `lib/keyboard/shortcut-overrides.test.ts` covers defaults and unsafe stored values. `components/settings/keyboard-shortcuts-card.test.tsx` covers recording. |
| 002.3 | `lib/keyboard/shortcut-conflicts.test.ts`, `hooks/use-plugin-shortcuts.test.ts` and `hooks/use-integration-shortcuts.test.ts` cover conflict warnings and key handling inside and outside Actions. |

## E2E tests

Under `apps/web/e2e/tests`, use the named scenario IDs in each order as test descriptions or pointers to existing cases.

- Chromium, 001.1 through 001.8. Extend `command-panel.spec.ts` for entry and navigation. Use `task/command-palette-result-actions.spec.ts` for result-specific effects, layout, late results and recovery. Retain the current-task cases in `task/command-palette-task-actions.spec.ts` and `task/command-palette-archive.spec.ts`.
- Chromium, 002.1 through 002.3. Extend the toggle case in `command-panel.spec.ts` and the save flow in `settings/keyboard-shortcuts.spec.ts`. Check the shell on macOS with real Command presses.
- Mobile Chrome, 001.8 and 002.2. Check `task/mobile-command-panel-task-navigation.spec.ts`, `task/mobile-sidebar-task-actions.spec.ts` and `settings/mobile-keyboard-shortcuts-filter.spec.ts`.

## Work orders

- [x] [01. Open and execute result actions](task-01-result-menu.md)
- [ ] [02. Configure the contextual shortcut](task-02-action-shortcut.md) depends on 01.

## Verification results

See [menu results](task-01-result-menu.md#results) and [shortcut results](task-02-action-shortcut.md#results).
The browser tests use disposable workspaces. Some source tasks have no runnable agent. Their session warning is independent of the action being tested.
The native macOS check requires a macOS host. The Linux browser tests can check Meta events and key labels only.

### PR review

The initial result menu read nesting candidates from loaded boards. A browser test reproduced the missing parent in an unopened workflow.
Opening Nest under now reads the active tasks in that workflow when the board lacks the subject. It applies the existing hierarchy rules. Closing the submenu cancels the read and clears the old choices. The regression test reads the saved parent ID and checks that the original task stays open.
The shortcut test also checks the scope marker on both focused fields. The opener and Actions remain independently configurable. Other conflicting shortcut pairs still warn.
The panel restores the saved scroll position after the list applies its filter. Archive, Move, Change workflow and the flag editor receive the original focus target. Browser tests cover a filtered branch and archive cancellation.
The guide identifies the default shortcuts. Phone tests check the full touch target height without rounding.

### CI verification

Two browser tests on the updated base missed short-lived agent states. The base now keeps the mock notification tool active until the test releases it.
For workflow promotion, the browser releases mock initialization after the reload and startup checks. The success case no longer depends on a 20-second delay.
These changes affect the test setup only. The product requirements and the state assertions stay the same.

## Risks

- The most serious error is applying Delete to the open task when the user chose another result. Check both records and the route after confirmation.
- Late results, plugin changes and focus restoration can move the selection. Exercise them while a nested choice is open.
- Global shortcut listeners can close the palette or suppress unrelated shortcuts. Test all three states with the same chord inside Actions, on a result and outside the palette.
