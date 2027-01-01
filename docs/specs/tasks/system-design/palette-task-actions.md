---
status: draft
system: tasks
requirements:
  - REQ-TASKS-PALETTE-ACTIONS-001
  - REQ-TASKS-PALETTE-ACTIONS-002
---

# Task actions for command palette results

## Boundaries and mapping

Tasks owns the target and the action policy. The desktop app and browser share the web shell in `apps/web/src/app-shell.tsx`.
The shell mounts `CommandPanel` independently of task detail. Keep that boundary and the [navigation catalog](../../../decisions/2026-08-04-navigation-manifest-boundaries.md).

| Requirement | Design sections |
| --- | --- |
| REQ-TASKS-PALETTE-ACTIONS-001 | [Target](#target), [Action inventory](#action-inventory), [Presentation](#presentation), [Execution and recovery](#execution-and-recovery) |
| REQ-TASKS-PALETTE-ACTIONS-002 | [Shortcut routing](#shortcut-routing) |

## Target

1. In `TaskResultItem`, handle contextmenu on the entire result, including the excerpt. Pass the row object directly. Prevent the native menu and stop propagation for this interaction. Set the parent selection to that row before opening Actions.
2. For keyboard and footer entry, resolve exactly one rendered result by comparing `getTaskResultValue(task)` with `selectedValue`. Allow Commands and Tasks only. Reject a missing, ambiguous or stale match and any pending palette confirmation. Keep other command registrations intact.
3. Create one local owner in `CommandPanel` for the opening. Capture the workspace ID, task ID, matched session, source scope, query and scroll offset. Keep the parent list mounted. Use the ID for identity, since the current selection string includes the title. Do not parse it. Preserve the original session for Open task even if a later metadata match replaces the excerpt.
4. Reconcile by ID as `useInlineTaskSearchEffect` merges conversation and metadata batches. Refresh the selection string for a renamed task. Ignore incidental hover behind the panel. Invalidate the opening on result loss, workspace or source change, external mode request, palette close or loss of desktop layout. Clear it immediately, independent of the delayed parent reset. Allow an intentional form handoff to retain its captured subject.
5. Resolve action data from the same workspace's current task records and sidebar context. A missing board or sidebar page entry alone says nothing about access. For insufficient data use a hook with the existing `fetchTask` client for that ID on demand. Check both returned IDs. Abort on replacement and discard late completions, including a previous opening of the same ID. Do not load details for every row or activate a task to obtain data.

## Action inventory

Use [single-row grouping](../requirements/task-menu-grouping.md), `getContextMenuProps` in `task-switcher-row.tsx` and `SingleSelectionMenuGroups` as the reference. Reuse shared conditions and callbacks. Extract the needed decisions from the row code when they exist only in JSX. Do not derive commands from rendered text or DOM.

Use `CommandItem` locally. Share `buildSidebarTaskCommands`, `useTaskCommandChoices` and their choice builders where applicable. The [open-task command host](task-keyboard-actions.md) checks `activeTaskId` and lacks some row actions. Leave its guard and registry scope intact. Never register result commands globally or reuse an open-task callback for a different ID.

| Group | Subject-specific sources and behavior |
| --- | --- |
| Open | Pass the captured result to the existing task selection path and `useCommandPanelTaskNavigation`. |
| Mark | Use sidebar pins, color, priority and the failed-turn dismissal for the current error stamp. Retain automatic color context. |
| Edit | Include eligible native PR unlink choices from `useTaskPRUnlinkMenu`, edit, rename, flag actions and disabled Duplicate. Use `TaskFlagEditorProvider` at the local host since the sidebar provider is a sibling. |
| Relationships | Reuse Show in graph, Create subtask, Nest under, Link and Detach. Use the result as parent for creation. Use its workflow hierarchy for nesting and repository links for integrations. |
| Move | Use `taskMoveOptions` with the subject workflow. Exclude the current step. Retain step options, immediate Mod+Enter, `ChangeWorkflowDialog` and `requestTaskWorkspaceMove` with the source workspace. |
| Plugins | Use `useTaskPluginPrimaryMenuEntries` and `useTaskPluginLinkActions` with the result context. Preserve registration order, visibility, disabled states, child labels and parent context via `pluginCommandChoices`. Keep Link contributions under Link and card-only Edit entries out. |
| Removal | Use the existing Archive and Delete flows below. Separate nonempty groups once. Retain neutral Archive and destructive Delete. |

Apply the sidebar's archived handler exclusions before building choices. For example, an archived task loses Pin, Rename, Move and Archive but retains eligible Delete. Preserve Office move restrictions, pending removal guards and plugin predicates. Use `toKanbanTask` and `buildSidebarItem` for a detail fallback with the correct workflow, summary, flags and executor data. Pass the resolved task to `useTaskRowActions` as a lookup candidate. Otherwise `findSidebarTask` can miss results outside the loaded page. Keep target selection separate from workflow and nesting candidates.

## Presentation

Use `useResponsiveBreakpoint().usesDesktopWorkbench` for the new entry points. Add a trailing Actions button to `CommandPanelFooter` when a task is selected. Keep the button outside the listbox. Preserve Tab for scope changes. Use `@kandev/ui` Popover anchored above the footer at its trailing edge for all entry paths. Use viewport collision handling and available height. Leave the selected row visible where space permits.

Render the action `Command` as a sibling of the parent `Command` in the React tree. Portals alone still bubble events through React ancestors. Give the popover sole interaction while open. Use the existing dialog dismissal hooks to avoid click-through or double Escape. The parent stays visible with its selection. Set `vimBindings={false}` on both lists. Label the action list and combobox with localized text and the subject. The header shows the title once, with full accessible text and workflow context for duplicate names.

Place `CommandInput` directly below the title and before `CommandList` in visual and DOM order at every level.
Focus it on entry by right-click, footer button or shortcut. Keep it mounted while choices load, filter or change levels.
Apply the current query to late choices without moving focus. Only the list below the field scrolls.

Filter the current level using existing command search helpers. Maintain a local stack of parent IDs, filter, selection ID and scroll offset, following `useCommandChildren`. That hook currently writes the global panel mode and returns to Commands. Keep action navigation independent so Tasks stays in Tasks. Re-resolve IDs against live choices. If a branch disappears, return to its nearest valid parent. Select the first enabled match when needed. Never execute a fallback during reconciliation.

Keep arrows, Enter, Escape, Tab and input edits inside Actions. Enter on a branch drills down. Back and Escape pop one level. Escape at root, the repeated action chord or outside dismissal restores the parent. Restore focus without scrolling, then restore the offset within current bounds. On loss choose the usual valid first result or none. Preserve the original palette opener for final focus return.

Use shared tokens, Tabler icons with currentColor, visible focus and immediate selection feedback. Use one contained scrolling list, fixed heading and filter, and no movement under reduced motion. Keep ordinary controls at 28px on fine pointers and hit areas at least 44px on coarse pointers. Localize new strings through i18next across all catalogs.

Phones retain the `CommandPanelDialog` inset drawer for direct navigation and the task picker's visible overflow button for actions. `TaskActionSheet` keeps its fixed title, Back, Close, safe-area inset and one internal scroller. A layout change clears the desktop popover. Existing responsive forms own any draft already handed over.

## Execution and recovery

- Show localized loading and retry states. Allow navigation through Open task while details load for an otherwise valid result. Disable mutation until required data resolves. Access denial, ID mismatch or known removal invalidates the target. Announce unavailability and restore search. Never substitute the active task.
- Before activation check the captured workspace, live subject, branch, enabled state and action ID. Consume activation once, including repeat and overlapping input. Keep the owner above the closing palette until the action or form finishes. Transfer focus after close without arbitrary timers. For local effects use the existing handler and feedback. Do not reopen the palette on completion.
- Reuse `SidebarDialogs`, `useSidebarTaskLinking`, `TaskMoveOptionsSurface` and shared editors. Bind form submits to the captured IDs. Invalidate unsubmitted choices on known loss of identity or access. Submitted work keeps its original target. Ignore stale completion for subsequent forms. Existing errors and retry behavior remain with each action owner.
- Use `TaskArchiveConfirmation` with `forceDialog` and the existing preference, cascade, cleanup and in-flight rules. Send confirmed options once. Avoid a second confirmation. Delete retains `TaskDeleteConfirmDialog` and preflight. Use the [existing removal owner](removal-navigation.md) through `useTaskMenuActions`. Preserve the listing on listing routes and normal successor behavior for an affected active task. A rejected request uses existing rollback and error feedback.

## Shortcut routing

Add `PALETTE_TASK_ACTIONS` to `CONFIGURABLE_SHORTCUTS` with the same initial chord as `SHORTCUTS.SEARCH`. The two settings are independent. Reset returns to Mod+K even after the opener changes. Use the existing recorder, saved `keyboardShortcuts` overrides, `UNBOUND_SHORTCUT`, `getShortcut` and `formatShortcut`. Require a modified chord that preserves text editing and palette controls. Reject bare typing, Shift-only typing, traversal, Escape, Enter and arrow keys with localized feedback. Apply the same rule to restored values.

Handle the chord locally before the window toggle in `useCommandPanelShortcuts`. Use `matchesShortcut` and `isCompositionEvent`. Ignore previously consumed events. Consume a matched repeat without acting, including repeats after the initial palette open. The first eligible fresh press opens Actions. The next closes Actions from any depth. Stop propagation and prevent default on a handled chord. Outside this scope preserve existing behavior, including the alternate opener, file and content shortcuts, and current-task child commands.

The settings warning in `findShortcutConflicts` can skip only the core pair SEARCH and PALETTE_TASK_ACTIONS. Keep third-party and other overlaps visible. Both `usePluginShortcuts` and `useIntegrationShortcuts` enumerate core settings during capture. Share an eligibility check for this ID using the event target within the eligible palette or action surface. Reserve this chord only there. Preserve all other core reservations and earlier consumed events. Test a plugin with the same custom chord outside the palette.

No new native binding, persistence schema, plugin API, task transport or background polling. Existing server authorization remains authoritative.

[Implementation plan](../../../plans/palette-task-actions/plan.md)
