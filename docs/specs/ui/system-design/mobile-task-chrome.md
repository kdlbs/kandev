---
status: current
system: ui
requirements:
  - REQ-UI-MOBILE-TASK-CHROME-001
  - REQ-UI-MOBILE-TASK-CHROME-002
created: 2026-08-24
updated: 2026-12-31
owners:
  - Kandev
---

# Mobile Task Chrome System Design

## Purpose and boundaries

This design removes two phone-only top-bar entry points whose scope is owned
elsewhere: saved desktop layouts and general Git operations. It keeps task
movement in the existing task drawer and Git operations in the existing Changes
surface. It also moves plugin-provided session status and actions from the fixed
phone header into the shared app menu while retaining their inline tablet and
desktop presentation. No backend, store, persistence, permission, or
responsive-routing contract changes.

## Requirement mapping

| Requirement                     | Design section                                                                                                                                                    |
| ------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `REQ-UI-MOBILE-TASK-CHROME-001` | [Components and responsibilities](#components-and-responsibilities), [Interaction flow](#interaction-flow), and [Mobile design contract](#mobile-design-contract) |

## Current mismatch

`SessionMobileTopBar` currently renders `LayoutPresetSelector` with a mobile
mode even though layout profiles configure desktop Dockview. That mode cannot
apply a layout; it only exposes saved-layout management from unrelated task
chrome.

The same top bar also renders `GitActionsDropdown` on every phone panel. Its
commit, change-request, pull, push, rebase, merge, and contribution-recovery
commands duplicate capabilities already owned by `MobileChangesPanel`. The
shared app menu and title-triggered task picker expose task-row actions,
including **Move to**, so replacing the Git ellipsis with another task menu
would create a second path to the same commands.

`SessionMobileTopBar` still renders every `chat-top-bar` plugin registration
inside a non-shrinking action cluster. The slot accepts an unbounded number of
opaque plugin components and does not tell them whether the host is the desktop
top bar or the phone surface. Multiple compact contributions can therefore
consume most of a phone header even without causing document overflow, leaving
the title and branch summary technically present but no longer useful. The
listing header already avoids this failure by putting `main-top-bar`
contributions in the shared phone menu and passing an explicit presentation.

## Components and responsibilities

- `apps/web/components/task/mobile/session-mobile-top-bar.tsx` keeps task title,
  repository/branch summary, applicable first-party status controls, approval,
  and the shared app-navigation trigger and title-triggered task picker. It does
  not mount layout, Git action, or plugin contribution surfaces inline. It passes
  the current task plugin contribution into the app menu instead. Phone triggers
  retain 44px touch targets.
- `apps/web/components/task/task-top-bar-plugin-actions.tsx` uses the public
  `ChatTopBarSlotProps` contract. It keeps desktop rendering unchanged and adds a
  mobile presentation that wraps contributions, constrains direct children to
  the available menu width, and applies the phone minimum target to host buttons.
  A reactive registration-presence hook prevents an empty Plugins section.
- `apps/web/components/navigation/app-nav-sheet.tsx` and
  `apps/web/components/navigation/app-nav-sections.tsx` accept optional
  page-scoped plugin content. `MobilePluginNavSection` renders that content and
  plugin navigation destinations under one localized **Plugins** heading after
  workspace actions and Automations and before Integrations. Arbitrary plugin
  interaction does not dismiss the menu; plugin links retain normal dismissal.
- `apps/packages/plugin-sdk/src/index.ts` exports `ChatTopBarSlotProps` with a
  `presentation: "desktop" | "mobile"` field. The mobile value means the
  contribution is mounted in the shared phone menu; the desktop value means the
  contribution remains inline in the task top bar. Existing task, workspace,
  active-session, and session-list fields remain unchanged.
- `apps/web/components/task/mobile/session-task-switcher-sheet.tsx` remains the
  shared task-list and row-action owner for embedded Tasks and the title picker.
- `apps/web/components/task/mobile/mobile-changes-panel.tsx` continues to
  compose the shared `ChangesPanelHeader` and `ChangesPanelBody`. Those shared
  components retain commit, push, change-request, pull, rebase, merge, and
  remote-contribution actions through the existing `VcsDialogsProvider` and
  Git handlers.
- `apps/web/components/task/layout-preset-selector.tsx` becomes explicitly
  desktop-only at its call boundary. Its unused mobile prop and conditional
  menu branches are removed while desktop preset, reset, save, apply, and
  delete behavior stays intact.
- Phone-top-bar-specific Git menu, dialog, push-submenu, and contribution-drawer
  modules are deleted after their only production consumer is removed. Shared
  Changes/VCS modules remain the capability owners.

The phone title's branch and diff summary still reads existing session Git
status and commits. Its small aggregation helper moves into the surviving
top-bar module or another existing shared utility; retaining summary data does
not retain action ownership.

## Interaction flow

### Task action

1. User taps the hamburger to open shared app navigation and its embedded Tasks
   section, or taps the task title to open the separate inset task picker.
2. The existing task list presents saved views, filters, and task rows.
3. User opens active task row's visible action menu.
4. Existing `TaskMoveContextMenuItems` moves the task to another permitted
   workflow step.

Both entries reuse the same task-row actions and mutation path.

### Plugin contribution

1. On tablet or desktop, `TaskTopBarPluginActions` passes
   `presentation: "desktop"` and renders each `chat-top-bar` registration in the
   existing inline cluster.
2. On a phone, the persistent header renders only its first-party controls and
   shared app-navigation trigger. The reactive slot-presence check supplies the
   plugin contribution to `AppNavSheet` only while registrations exist.
3. The user opens the hamburger menu and reaches the contribution in the shared
   **Plugins** section. `TaskTopBarPluginActions` passes
   `presentation: "mobile"` with the same task and session identity.
4. The menu's single vertical scroll owner contains wrapping contributions and
   plugin navigation rows. Plugin-owned controls keep their own interaction and
   disclosure state; selecting a plugin navigation link closes the menu.

### Git action

1. User selects **Changes** from **Views** in the phone header.
2. `MobileChangesPanel` renders shared Changes header and body controls.
3. User invokes the applicable Git or change-request action.
4. Existing shared hooks, dialogs, eligibility rules, feedback, and
   remote-contribution confirmation execute unchanged.

The global responsive treatment for Radix menus continues to contain phone
menus inside the viewport. Removing the top-bar duplicate does not change Git
state or operation semantics.

## Mobile design contract

- **Desktop outcome and mobile entry point:** Desktop and tablet top bars remain
  unchanged. Phone task and plugin contributions enter through the hamburger
  menu; Git actions enter through **Views > Changes**.
- **Nearest shipped exemplars:** `SessionTaskSwitcherSheet` contributes the
  inset task drawer and visible task-row actions. The listing
  `MainTopBarPluginActions` mobile presentation contributes menu placement,
  explicit presentation context, wrapping, and touch geometry. `MobileChangesPanel`
  contributes the focused, one-dimensional Git surface and its single internal
  scroll owner.
- **Information hierarchy and primary action:** Task identity remains first,
  followed by essential first-party status/actions and one app-navigation
  control. Optional plugin status/actions move into the existing Plugins group.
  Layout management and Git operations do not compete with the active panel.
- **Presentation choice and rationale:** No replacement surface is added. Task
  choices and optional plugin contributions share the existing drawer because
  they are temporary contextual navigation, status, and actions. Dense Git
  content remains in Changes because it needs repository, file, commit, and
  remote-state context.
- **Scroll, viewport, safe area, and touch:** Existing fixed top bar,
  `h-dvh` workbench, panel scroll owner, drawer safe area, and menu containment
  follow the shared phone task layout. See the [view switcher](mobile-task-view-switcher.md). Removing fixed plugin content protects the task
  identity width. The retained app-menu trigger has a 44-by-44 CSS-pixel hit
  target; plugin controls created with `host.ui.Button` have at least a 44
  CSS-pixel active target in the menu.
  Standalone Changes recovery controls and their dialog actions retain 44
  CSS-pixel touch targets through the full phone range below `md`.
- **Shared state and logic:** Phone and desktop share task, session, plugin, and
  Git state, mutations, eligibility, and feedback. Only the phone plugin
  presentation and placement differ.
- **Mobile Playwright proof:** Tests install a real fixture plugin, create a
  long-title task, and assert that plugin contributions are absent from the
  persistent header, present in the menu with mobile context and touch geometry,
  contained with multiple contributions, and leave no document horizontal
  overflow. Existing tests continue to prove the removed layout/Git triggers,
  task movement, Changes actions, and remote recovery at 700 CSS pixels.

## Failure and recovery

- Missing or loading session Git data leaves Changes controls in their existing
  loading/disabled state; it does not reintroduce a top-bar action.
- Archived tasks keep existing read-only presentation and task navigation.
- A plugin render failure remains isolated by `PluginErrorBoundary`; removing or
  disabling the last `chat-top-bar` registration removes the menu contribution
  and does not leave an empty Plugins section unless plugin navigation rows exist.
- Remote-contribution drift continues to fail closed through shared Changes
  action policy and exact confirmation/lease behavior.
- If optional task-list data is still hydrating, the existing task drawer owns
  its loading and recovery states.

## Workspace menu modal ownership

`WorkspaceSwitcher` in `apps/web/components/task/workspace-switcher.tsx` renders
inside the task picker's existing Sheet or Drawer. Its nested `DropdownMenu`
is non-modal; the enclosing picker owns the modal boundary. Workspace selection
retains the existing handler, access checks, and navigation policy. Closing both
surfaces during navigation must release outside-pointer blocking so users can
reopen the task picker. The shared-context mobile E2E scenario covers workspace
switching after reconnect, pointer unlock, and restored task coverage.

## Persistence and compatibility

No persisted layout, task, session, or user-setting value changes. Adding the
`presentation` field is backward compatible for existing structural slot
consumers. Removing the phone selector does not delete saved layouts or alter
desktop defaults. Existing phone panel preference and desktop/tablet layout
state remain unchanged.

## Related specifications and decisions

- [Mobile task navigation](../requirements/mobile-task-navigation.md)
- [Task layout profiles requirements](../requirements/task-layout-profiles.md)
- [Task layout profiles system design](task-layout-profiles.md)
- [Remote contribution tasks](../../tasks/system-design/remote-contribution-tasks.md)
- [Remote contribution head drift](../../../decisions/2026-08-10-remote-contribution-head-drift.md)
- [Local-first contribution replacement](../../../decisions/2026-08-12-local-first-contribution-replacement.md)

## Navigation entry points

The [unified phone navigation package](../../../plans/unified-mobile-navigation/plan.md)
changes the hamburger to app navigation and the task-title button to the existing
task picker. Its [design](../system-design/unified-mobile-navigation.md)
owns that entry-point change; existing task actions, saved-view controller
lifetime, history, and desktop/tablet guarantees here remain compatibility
requirements. Historical hamburger descriptions above describe the preceding composition;
the unified navigation design defines the current entry points.

The September 2026 revision embeds the collapsible Tasks sidebar directly in
the shared phone menu, replacing the Task views action and dedicated pinned
shortcuts. Kanban/Threads/List title dropdowns open display options; Threads
saved-view editing remains inside that surface. See REQ-UI-MOBILE-MENU-004/005
in the unified navigation requirements for the current composition.

## Phone task context

REQ-UI-MOBILE-TASK-CHROME-002 extends the persistent identity region and
temporary session picker. Existing task movement, session lifecycle, model
configuration and saved views remain authoritative.

### List and task header (.1 and .2)

Keep the phone branch of KanbanHeader and the
[sidebar view contract](../../../decisions/2026-10-26-phone-list-sidebar-views.md).
Give the List instance of PageTopbar a solid theme background through the
safe area. Align MobileListingContext on one line with the active saved view first, a chevron
and a quieter workspace that truncates first. Keep search and AppNavSheet
at the trailing edge. Keep saved-view tabs in the view chooser, including
Archived when available. Reuse the current order, filters and editor.
Inspect ancestor effects and closed overlay layers,
including after navigation. Scope fixes to List and retain open modal dimming.

In SessionMobileTopBar, resolve the displayed task's workflowStepId against
its own workflow steps using the existing reactive task data. Feed the name
to MobileTaskTitle independently of Git availability. For .9 keep back beside a single title button.
Its subtitle combines workflow step and active session with an activity
icon. A labeled question or approval opens the same context drawer.
Omit the trigger when no request exists. Keep Git details
in Changes. The drawer includes Chat, Changes, Files, Terminal, More views,
Switch task, Task actions and App menu. Reuse existing eligibility and
navigation handlers and retain approval, connection and pending plan alerts.
Back dismisses the drawer first. This proposed entry point changes the
[standalone Views button](../requirements/mobile-task-view-switcher.md)
and [title picker](../requirements/unified-mobile-navigation.md) contracts.
This supersedes the older phone Git summary placement above. Render
only resolved context during task changes. Never infer step from agent state.

### Phone row running state (.6)

`TaskItemMobileContext` renders nothing for a status with the `running` tone, including its separator. The status still resolves, so a running task never falls through to an idle or terminal label. `TaskItemStatusIcon` with `greenRunning` is the only running indicator. Request, background, wait and terminal labels are unchanged.

### Session identity (.3)

MobileSessionsPicker and MobileSessionsList already share useSessionRows.
Replace the profile-only default in buildSessionRows with the same pure
resolution used by ModelSelector (resolveModelSelectorInputs and the chat
variant of triggerLabel). Factor out the read-only portion if needed. Read
taskSessions.items, activeModel.bySessionId and sessionModels.bySessionId
for the exact row ID, validating task membership through useTaskSessions.
Use the same config, effort, fallback suffix and provider-restored unknown
policy as the composer. Subscribe to changes, including rollback. Avoid
mounting selectors, initiating settings reads per row or copying local state.
When no model selector applies, keep the agent/profile fallback. Treat a
nonempty session name as intentional. Keep it first and append a distinct
model summary unless identical. Retain the repository qualifier and full
accessible identity. Never persist a computed name or edit message history.

### Session activity and interaction (.4 and .5)

Trace the same session through taskSessionsByTask, the live session record,
useSessionPendingInput and the drawer. Reproduce disagreement with delayed
list hydration before correcting the first divergent projection. Preserve
existing hydration epochs at the merge boundary. Avoid a fixed preference
for either cache regardless of freshness. Do not copy task-wide activity or
the selected session's pending requests into sibling rows.

Drive StateBadge text and getSessionStateIcon from one consistent set of
inputs. Starting and terminal states ignore stale pending flags. For running
or waiting sessions, permission precedes clarification, then background or
parked work, then the lifecycle label. Preserve recovery feedback and keep
actionable requests visible during recovery. Unknown data cannot imply
running. Retain loading and empty states and expose existing load error and
retry through useTaskSessions when no rows can be shown.

Follow SessionTaskSwitcherSheet for an inset, safe-area-aware drawer because
switching is a temporary choice. In the existing Sessions drawer show the
full task title and workflow step with its permitted Move action, then a
Sessions heading with count and New. Follow the session rows with Changes
and task actions. Reuse existing permission checks and handlers. Use Switch task to reach the existing picker. Close on navigation and return focus
on dismissal. Keep long lists scrollable through the final actions. Use a stable leading column for session identity, a subtle selected
fill with an accessible current marker and a separate primary star. Place
status under the label with room to wrap and a separate trailing menu.
Keep one scrolling drawer body within dynamic viewport
bounds. Preserve keyboard dismissal and focus return. Use 36px toolbar faces
inside 44px phone targets, ordinary desktop sizing elsewhere. Reuse localized
labels and translate additions in every locale. No new routes or API changes.

### Phone List width and task creation (.6 and .7)

In mobile-tasks-page-client.tsx remove the scroll container's horizontal
padding and audit TaskSwitcher row wrappers. Scope edge-to-edge paint to
List, preserving one internal gutter, safe areas, accessible nesting,
pagination and the desktop sidebar. Show the task step and existing task
activity beneath each title. Omit unresolved metadata and separators.
Give wrapping titles equal vertical padding. Use green for running and neutral, distinct question and approval symbols. Show Done once for terminal tasks
and reserve Ready for review for reviewable results in nonterminal steps.
Do not infer task activity from a single session. Keep the existing floating
plus above the lower right safe area. Reserve trailing scroll space for
its height and inset so every row action can move clear of the button.

MobileTasksCreateDialog already delegates to TaskCreateDialog. Keep the
same modal, submission and discard owners. Check computed DialogContent
geometry including inherited max widths, translations, ancestor clipping
and keyboard offsets before choosing the correction. Use the existing
dynamic viewport and visual viewport hooks, remove any phone outer gaps
and put safe padding inside the surface. Keep heading and actions fixed
around one scrolling form. Preserve the short viewport path, WebKit
behavior, focus restoration, attachment and repository setup, optional
fields and all creation modes. Keep wide dialogs bounded.

In portrait give the description editor the remaining height, with Attach
inside its lower edge. Below it place repository/branch and workflow on one
line as equal framed triggers and use the full next row for agent/model.
Put Options beside the New task heading. Use an accessible hidden editor
label, preserve auto-title validation and show the effective Tools value.
On short keyboard viewports collapse setup to a single expandable summary. Use existing
pickers, preserving multi-repository selection and branch editing. Options
opens a temporary inset drawer with executor, priority, dependencies, tools
and other secondary fields bound to the same draft. Keep blocking validation
and any required choice discoverable on the main form. Preserve explicit
save and start actions. When the keyboard or larger text limits space, let
controls reflow and scroll into reach without shrinking touch targets.

### Complex selector activation (.8)

Inventory shared ComboboxTrigger, ModelConfigSelectorTrigger, creation
pills, workflow and specialized mobile triggers and their rendered labels
across creation, chat, session setup, filters and settings. Trace hit tests,
pointer cancellation, tooltip and drawer ownership on actual failing taps.
Both Combobox and ModelConfigSelector already render buttons. Fix the
first intercepting layer. Use one semantic trigger covering the painted
field, including gaps and icons. Keep display-only descendants passive,
separate actionable siblings, and avoid duplicate touch and click handlers.
Reuse existing selection, disabled, loading, search and focus behavior.
A drag scrolls without activation. Preserve the parent form beneath a
nested picker. Verify each distinct implementation with coordinate taps
and an actual open, selection and dismissal, including narrow fine pointer.

### Actionable requests (.10)

Use useTaskPendingInput for task scope and useSessionPendingInput for each
row. Respect current turn and session eligibility in aggregateTaskPendingInput.
Use the existing explicit pending action fallback while messages load.
Never turn WAITING_FOR_INPUT, a paused session, unread output or an idle
task into evidence of a request. Override any coarse waiting icon and
label together in the phone presentation. Retain the workflow step and
ordinary activity, background, recovery and real failure feedback.

Use localized Question and Approval text, with a speech bubble or approval
symbol. If both kinds exist, expose both in the drawer against their own
sessions. Prioritize approval in a constrained header and include both
types in the accessible name. Never attribute a task aggregate to the
selected session. Resolve, reject, dismiss or cancel using existing state
events. Re-evaluate the derived presentation after reconnect and navigation.
Do not persist a separate attention flag.

### Phone chat and landscape

For .11 reuse MessageActions in one revealed message keyed by session and
message ID. Tap plain content again or outside to dismiss. Keep real action
buttons accessible through an explicitly named keyboard and screen-reader
disclosure. Avoid wrapping rich content in a button. Ignore drags, selection
and interactive descendants. Preserve focus during metadata inspection and
return it on dismissal. Remove the hidden row from layout and tab order.

For .12 replace the phone TurnGroupHeader absolute right slot and reserved
padding with an inline nonshrinking timer beside the description. Shrink
detail text first. Keep the timer outside the live announcement and preserve
the full activity toggle. Check AgentStatus for the ungrouped case.

For .13 inspect the shared responsive snapshot and CSS gates together.
At 768px the current logic selects tablet or compact desktop. Reproduce
with actual pointer, hover and layout dimensions before choosing thresholds.
Proposed phone envelope includes landscape through 1023px with a short
side below 768px and primary coarse touch. Test fine-pointer reporting
on phones with a mobile browser signal before relying on pointer alone.
Keep genuine mouse windows and larger tablets on existing paths. Subscribe
to all classification boundaries and reconcile sidebar shortcuts, md styles,
List and TaskLayout with one shared decision. Avoid user-agent model checks
and keyboard-driven visual viewport changes to shell identity.

Use the current phone header and context drawer. Keep files, changes and
terminal one tap away inside the drawer. Let rows or transcript scroll.
Use a compact inline composer where space permits, grow for multiline
drafts and keep controls reachable above the keyboard. Apply safe-area
insets once including floating add and drawer. Preserve the active phone
tree and scroll anchor on resize. Never persist a fallback desktop layout.

#### Wide phone split view

Within the phone shell use available landscape width after safe areas.
Budget roughly 30% for the left pane (245 to 300 CSS pixels) and at least
480px for chat. Fall back to the current single pane if either cannot fit.
Use the same List data, saved view, search, hierarchy and request signals.
Keep the floating plus inside the sidebar with clearance after the last row.
Move workspace tools into Menu. Do not mount the desktop sidebar or Dockview.

Drive selection from task and session routing. Highlight the selected row
with aria-current and keep both panes independently scrollable. Search
never switches the open chat. On List with no selection show a selection
prompt. A valid deep link opens directly. For missing access or deletion,
clear stale content and disable sending until a valid selection loads.
Scope drafts and reading positions by session. On rapid switches discard
late results for the prior selection. Preserve the active task when narrowing
and restore List position on Back. Auxiliary views replace the right pane.
