---
status: current
system: tasks
requirements:
  - REQ-TASKS-KEYBOARD-ACTIONS-001
  - REQ-TASKS-KEYBOARD-ACTIONS-002
  - REQ-TASKS-KEYBOARD-ACTIONS-003
  - REQ-TASKS-KEYBOARD-ACTIONS-004
---

# Task keyboard actions system design

## Boundaries and mapping

The task system owns action semantics. The command registry supplies presentation
and navigation, using existing task handlers rather than new mutation transports.
Existing user settings persist the Escape cancellation preference; no new endpoint is needed.

| Requirement                    | Design                              |
| ------------------------------ | ----------------------------------- |
| REQ-TASKS-KEYBOARD-ACTIONS-001 | Scoped move submission              |
| REQ-TASKS-KEYBOARD-ACTIONS-002 | Task commands and nested navigation |
| REQ-TASKS-KEYBOARD-ACTIONS-003 | Sidebar row keyboard ownership      |
| REQ-TASKS-KEYBOARD-ACTIONS-004 | Chat composer Escape cancellation   |

## Sidebar row keyboard ownership

`TaskRowItem` routes `TaskItem` selection to `dispatchSidebarRowClick`;
`SelectedTaskRow` wraps it in `TaskItemWithContextMenu`. `TaskItem` currently
prevents default on every bubbled Enter or Space before invoking the row
handler, including keydowns from its real nested `TaskMenuButton`. That blocks
native button activation and can navigate or alter selection. The button's
click already stops propagation and dispatches a bubbling contextmenu to the
existing menu. Leave that path intact.

At the row keydown boundary, before `preventDefault`, leave events originating
in a nested native button to that button, including events targeted at its
descendants. Restrict the check to buttons within this row. Keep row and
noninteractive descendant activation as it is; do not add a generic event
framework or change `defaultPrevented`, repeat, or modifier semantics for
row-owned events. The existing handler still prevents Enter/Space before its
pending-removal check, and passes the original event to the selection adapter.
The adapter retains archived navigation, Cmd/Ctrl toggle, Shift range, active
selection toggle, and plain navigation. `SubtaskToggle` already stops keydown
propagation. This boundary also covers the actual inline archive confirmation
buttons without changing the shared confirmation component.

The phone `MobileTaskList` uses the shared `TaskSwitcher` and row, inside the
existing task-picker surface. It omits multi-selection handlers and retains
navigation fallback. Its action menu uses the existing mobile sheet; phone
archive uses the dialog. On non-phone coarse pointers, a simple resolved archive
confirmation may instead be inline in the row; fine-pointer confirmation is
outside it. No responsive composition or action policy changes.

Rendered component regressions must use the real row and menu button with
providers, exercise both keys and check that default remains available and row
selection does not fire. An explicit button click must still produce the
bubbling contextmenu; it is a wiring control, not proof of native keyboard
activation. Preserve row-owned controls and cover actual inline confirmation
when mounted through the shipped adapter. Separate Chromium Playwright evidence
must use focused, reachable actual buttons and real keyboard presses on desktop
and the phone picker; HappyDOM alone cannot prove browser native activation.

## Scoped move submission

`WorkflowMoveOptionsForm` in `workflow-move-options.tsx` already owns a draft,
payload normalization, busy state, and a result contract where false preserves
input. Add a shared event predicate and submission guard near this form. Use
`formatShortcut` and existing platform helpers for the hint. The scoped key
handler consumes an accepted chord and calls the same guarded submit used by
the button. It must not be a document-level shortcut or change the base dialog's
plain-Enter contract. Use a synchronous in-flight ref as well as rendering busy
state so two events in one render interval cannot dispatch twice.

`StepMoveControls` in `workflow-stepper.tsx` and the options row in
`workflow-step-disclosure.tsx` compose `WorkflowMoveOptionsFields` directly.
Wire their local submission through the same guard and predicate inside the
existing key propagation boundaries; binding only the complete form misses
these surfaces. Keep move eligibility and current-step checks with their existing
owners. `workflow-move-proceed-button.tsx`, `WorkflowMoveDialog`, and
`MobileTaskMoveOptionsSurface` reuse the complete form.

On failure retain the draft and existing error feedback; always release the guard
in finally. On success retain current close/reset behavior. Move payloads continue
through `workflowMoveOptionsPayload`, `useTaskMoveOptions`, and existing move
hooks. Supplemental instructions never change durable workflow prompts.

## Chat composer Escape cancellation

`useChatPanelHandlers` in `components/task/chat/chat-input-area.tsx` owns the
existing `handleCancelTurn` action and resolves the current session before
sending `agent.cancel`. Add Escape handling to the focused chat composer using
the existing handler, guarded by cancellation eligibility and the user preference.
The account preference defaults to false and is edited in keyboard shortcut settings. Keep the
shortcut local to the composer: transcript focus, toolbar controls, dialogs,
menus, and IME composition do not cancel. Consume only an accepted Escape
keydown and leave unrelated Escape propagation and browser behavior unchanged.
Do not add a global shortcut, new transport, or cancellation
confirmation. Tests must cover the running and idle states, composer focus,
composition, other chat controls, the resolved-session payload, and one request
per keydown. Desktop and phone browser scenarios focus the composer and press
Escape; the phone scenario uses the existing chat layout with an attached
keyboard, without adding a touch control.

## Task commands and nested navigation

Add sidebar task command composition alongside `SessionCommands` in a task-scoped host,
mounted once for the active task on desktop and mobile, including session-less
tasks. Preserve existing session/git/panel commands and keep Archive and Create subtask in `SessionCommands` with their existing IDs and confirmations. Do not register one command set per sidebar row.

Use `task-switcher-context-menu-items.tsx` as the action inventory. Extract
reusable action descriptors and eligibility only where the palette and row menu
would otherwise duplicate policy. Descriptors identify actions by stable IDs,
not translated labels, and retain callbacks or nested choices. Keep task mutations
in `useTaskActions`, `useTaskMenuActions`, priority/color/pin hooks, existing link
handlers, and existing relationship dialogs. Extract reusable domain portions
from `useSidebarActions` rather than mounting the whole sidebar in the palette.
Sidebar layout switching stays in its existing wrapper.

Adapt `useTaskPluginPrimaryMenuEntries` and `useTaskPluginLinkActions` reactively,
retaining order, icon, enabled/visibility predicates, presentation context, and
callbacks. Do not widen the plugin SDK or include card-only Edit contributions.
Reuse Archive's `TaskArchiveConfirmation` with `forceDialog`, rendered outside the palette and Delete's existing confirmed
removal path. Duplicate is represented but disabled.

The current internal `CommandItem` has no disabled flag or nested command list.
Add optional disabled and children fields to that internal shape. Extend
`CommandPanel`, its results, and shortcut handling with a local navigation stack
of parent IDs. Resolve children from the latest registered descriptors each render
so stale closures do not survive registry/task changes. Nested mode filters only
its child commands, suppressing unrelated task/file search results. Disabled
entries can be displayed but cannot become the default actionable selection or
execute from Enter, pointer, or programmatic selection. Back restores the prior
search and selection; Escape pops one level, then closes at root. Empty/removed
branches show a localized empty state or return to their valid parent.

Move to expands into current-workflow step choices from the same eligibility
projection used by `TaskMoveContextMenuItems`. Choosing a step closes the palette
and opens `TaskMoveOptionsSurface` with the chosen task/workflow/step captured and
instructions focused. The captured IDs are checked against live active context
before dispatch; a context change dismisses the surface. Change workflow opens
the task's shared workflow-change form and uses its version-checked move
contract, including destination step and task-only agent mappings, as defined
in [Change workflow](../requirements/change-workflow.md). It does not use the
immediate-move shortcut. An optional `immediateAction` on destination commands handles
Mod+Enter, closes the palette and sends normal defaults. Ignore repeated and
composing modified Enter events. Guard both action variants against stale task
context. Color and step rows use existing color classes; destination rows show a
trailing arrow and the immediate-move shortcut. Phone rows retain 44px targets;
archive uses the existing responsive confirmation dialog as the only overlay.
Color, Priority, Link, and nesting expose equivalent searchable child choices or
reuse their existing form when input is needed. No parsing of rendered menu DOM.

### Independent task creation

For AC-TASKS-KEYBOARD-ACTIONS-002.6, register `task-create` once from
`TaskPageCommandSurfaces` in `TaskPageInner`. This shared parent covers Dockview
and phone task detail. Use the existing localized
label, search keywords, plus icon, Tasks group, and priority from
`HomepageCommands`. Keep Kanban's registration with its board-specific
creation handler. On task detail, use the active workspace's regular task
creation eligibility. A missing workspace or a special-purpose creation route
is outside this command's scope.

Selecting the entry uses the palette's normal close path, then calls
`requestNewTaskCreation` for the same form that the regular workspace's
sidebar launches. The sidebar retains a listener when the New Task row is
hidden, and its phone breakpoint hides the rail with CSS. Reuse its active
workspace and workflow defaults and the creation dialog's focus handling.
The form receives no parent task or source session. Check the focus handoff in
the browser, because the palette and creation dialog both manage focus.

On a phone, the navigation menu's **Search tasks** action opens the existing
palette. The user can select the **Commands** tab and tap the creation row.
The palette retains its shared internal result scroller and 48px coarse-pointer
row minimum. The existing full-height phone creation form owns its own scroll
and safe-area spacing after the palette closes.

## Responsive composition and focus

Nearest precedents: `CommandPanelDialog`, the mobile task-switcher sheet,
`MobileTaskMoveOptionsSurface`, and `WorkflowMoveOptions`.
Use the existing keyboard command entry point on phones; existing task overflow remains the touch entry for task actions. The palette shows a fixed search
and Back header with one scrolling list; nested choices replace list content.
Choosing a move transfers from the palette into the existing move drawer, rather
than stacking active focus traps. The drawer keeps its full-height editable form,
safe-area padding, and internal scroll. Desktop uses its existing dialog shell.
Touch action rows meet 44px; desktop density remains unchanged. Restore focus on
cancellation; when task removal unmounts the opener, use existing navigation
fallback. Closing or switching active context clears action-owned state.

## Failure, security, and verification

Missing/unresolved task data fails closed; never fall back to a recently hovered
or searched task. Task commands do not grant extra capabilities. Existing backend
authorization remains authoritative and failures use current feedback. Revalidate
stale destination choices before dispatch and refresh their projection on rejection.
No new logs contain user prompt text and no new metrics are required.

Tests cover action inventory parity, active-task changes, reactive plugin removal,
no-session operation, disabled Duplicate, confirmations, nested selection, focus,
and the full keyboard move payload. Desktop/mobile E2E completes real moves and
checks draft retry plus phone geometry. See the exact work-order commands.

## Related contracts

- [Task menu grouping](task-menu-grouping.md)
- [Task action menus](task-actions-menu.md)
- [Archive confirmation](archive-confirmation.md)
- [Move overrides](../../workflow-step-move-overrides/spec.md)
- [Implementation plan](../../../plans/task-keyboard-actions/plan.md)
- [Chat Escape cancellation plan](../../../plans/chat-escape-cancel/plan.md)
