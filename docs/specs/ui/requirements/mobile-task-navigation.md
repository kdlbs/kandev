---
status: active
system: ui
created: 2026-07-17
owners:
  - kandev
---
# Mobile Task Navigation Requirements

## Overview

Mobile users need the same task controls as desktop without relying on long press, clipped popovers, or boards that scroll in two directions. Moving a task, changing workflow context, and choosing a workflow step must remain comfortable with one hand on a narrow viewport.

## Requirements

### REQ-UI-MOBILE-TASK-NAVIGATION-001: Mobile Task Navigation

**Intent:** Mobile users need the same task controls as desktop without relying on long press, clipped popovers, or boards that scroll in two directions. Moving a task, changing workflow context, and choosing a workflow step must remain comfortable with one hand on a narrow viewport.

#### Acceptance criteria

- **AC-UI-MOBILE-TASK-NAVIGATION-001.1:** Task action controls are visible and touch-reachable on mobile.
- **AC-UI-MOBILE-TASK-NAVIGATION-001.2:** Mobile task actions preserve desktop capabilities, including **Move to** with same-workflow **Workflow step**, cross-workflow **Different workflow...**, and cross-workspace **Different workspace...**, linking, pinning, renaming, coloring, archiving, and deleting when those actions are available on desktop.
- **AC-UI-MOBILE-TASK-NAVIGATION-001.3:** Context and dropdown action menus below 640px stay within the viewport, use bottom-sheet presentation, contain their own vertical overflow, respect the bottom safe area, and provide touch targets at least 44px high.
- **AC-UI-MOBILE-TASK-NAVIGATION-001.4:** Mobile Kanban renders one focused workflow and one focused step at a time when the user has several workflows.
- **AC-UI-MOBILE-TASK-NAVIGATION-001.5:** Workflow is a primary mobile Kanban navigation dimension, not a setting hidden in the secondary display menu. The current workflow and step are always visible together in the board navigation control, including when only one workflow exists.
- **AC-UI-MOBILE-TASK-NAVIGATION-001.6:** Opening the board navigation control exposes available workflows and the focused workflow's steps in one bottom drawer. Choosing a workflow makes it the active workflow for the board, task creation, and multi-select actions through the existing saved workflow selection; previous/next step buttons and horizontal swipe remain equivalent transient step shortcuts.
- **AC-UI-MOBILE-TASK-NAVIGATION-001.7:** The task list is the primary vertical scroller. The document and workflow container do not require horizontal scrolling.
- **AC-UI-MOBILE-TASK-NAVIGATION-001.8:** Search and live workflow/task updates choose a deterministic visible fallback if the focused workflow disappears.
- **AC-UI-MOBILE-TASK-NAVIGATION-001.9:** When a dropdown or context action menu opens as a bottom sheet below 640px, its background shall be dimmed and lightly blurred using the same treatment as the existing mobile navigation drawers. The menu text and controls shall remain sharp. Browsers without background-blur support shall retain the dimming.
- **AC-UI-MOBILE-TASK-NAVIGATION-001.10:** When a user enters or leaves a submenu, the menu hierarchy shall retain one backdrop without adding another darkening or blur layer for each submenu. An enclosing drawer shall retain its own existing backdrop and remain usable after the menu closes.
- **AC-UI-MOBILE-TASK-NAVIGATION-001.11:** When the root menu closes, its backdrop shall fade with the sheet's exit motion and leave no visible layer afterward. Unmounting or leaving the bottom-sheet viewport range shall remove the backdrop immediately. Outside-tap dismissal, Escape, focus return, action selection, and any existing non-modal interaction shall retain their current behavior. Opening or dismissing the native Sessions row action menu shall perform no session lifecycle, primary-session, deletion, or handoff mutation. A separate explicit menu-item selection shall invoke the existing action for that row exactly once.
- **AC-UI-MOBILE-TASK-NAVIGATION-001.12:** The backdrop treatment shall apply consistently to task and non-task dropdown/context bottom sheets, including workspace selection, session options, file actions, and topbar overflow. At widths of 640px and above, those menus shall retain their existing anchored presentation without a new menu backdrop.

### REQ-UI-MOBILE-TASK-NAVIGATION-002: Back closes the open overlay

**Intent:** Let the browser Back gesture dismiss what is on screen before it
leaves the page.

#### Acceptance criteria

- **AC-UI-MOBILE-TASK-NAVIGATION-002.1:** On phone, with the task context
  drawer, task switcher, navigation menu or task creation dialog open, browser
  Back (including edge swipe) shall close the topmost one and keep the route.
- **AC-UI-MOBILE-TASK-NAVIGATION-002.2:** Closing an overlay by any other means,
  or navigating from inside it, shall leave no extra history step: one Back then
  goes to the previous page.

### REQ-UI-MOBILE-TASK-NAVIGATION-003: Show the created task on the board

**Intent:** Keep a newly started task visible.

#### Acceptance criteria

- **AC-UI-MOBILE-TASK-NAVIGATION-003.1:** When a task is created from the phone
  board, auto-focus is enabled and creation does not navigate elsewhere, the
  board shall show the step that holds the new task, including when the task
  moves to another step as its agent starts.
- **AC-UI-MOBILE-TASK-NAVIGATION-003.2:** With auto-focus disabled, or after the
  user changes step or workflow, the board shall not move on its own.

### REQ-UI-MOBILE-TASK-NAVIGATION-004: Readable state and touch targets

**Intent:** Make task state and controls legible and tappable on phone.

#### Acceptance criteria

- **AC-UI-MOBILE-TASK-NAVIGATION-004.1:** A session waiting for the next message
  with no pending approval or question shall be labelled "Ready" in the phone
  session list.
- **AC-UI-MOBILE-TASK-NAVIGATION-004.2:** When the phone creation dialog disables
  its primary action, the reason shall be visible as text without hover.
- **AC-UI-MOBILE-TASK-NAVIGATION-004.3:** The setup log's expand and details
  controls and the task overview button shall have touch targets of at least
  44px without drawing larger controls.

### REQ-UI-MOBILE-TASK-NAVIGATION-005: Compact, even phone controls

**Intent:** Keep phone screens calm and consistent while taps stay easy. Sizes
follow [control sizing](control-sizing.md).

#### Acceptance criteria

- **AC-UI-MOBILE-TASK-NAVIGATION-005.1:** On phone, the permission Approve and Deny actions, the turn card's
  Open diff action, the session list's New session action and the clarification
  header and Send actions shall draw faces no taller than 36px inside tap
  targets of at least 44px. Clarification header icons shall have no resting
  filled background.
- **AC-UI-MOBILE-TASK-NAVIGATION-005.2:** The phone board step navigator shall show workflow and step on one
  line, with the selector and both step arrows drawn at the same 36px height.
  Long names shall truncate without horizontal page scroll at 320px.
- **AC-UI-MOBILE-TASK-NAVIGATION-005.3:** The phone board's Select tasks control shall stay visible without a
  border or fill until selection is active.
- **AC-UI-MOBILE-TASK-NAVIGATION-005.4:** The phone navigation menu header shall give the workspace name the
  free width; sidebar customization shall be an icon button with the same
  accessible name.
- **AC-UI-MOBILE-TASK-NAVIGATION-005.5:** The phone Changes toolbar shall keep equal space on both sides, and
  no icon shall touch or cross the screen edge from 320px.

## Menu backdrop design

The shared backdrop contract in criteria 001.9 through 001.12 extends the
existing bottom-sheet presentation in criterion 001.3. Its technical source is
[Mobile Menu Backdrops](../system-design/mobile-menu-backdrops.md).

## Migrated source detail

> **Migration note:** Phone task-top-bar action placement is now authoritative
> in [Mobile Task Chrome Requirements](requirements/mobile-task-chrome.md) and
> [Mobile Task Chrome System Design](system-design/mobile-task-chrome.md). This
> legacy document remains authoritative for the other mobile navigation
> behavior below while the UI system migration continues.

## Why

Mobile users need the same task controls as desktop without relying on long press, clipped popovers, or boards that scroll in two directions. Moving a task, changing workflow context, and choosing a workflow step must remain comfortable with one hand on a narrow viewport.

## What

- Task action controls are visible and touch-reachable on mobile.
- Mobile task actions preserve desktop capabilities, including **Move to** with same-workflow **Workflow step**, cross-workflow **Different workflow...**, and cross-workspace **Different workspace...**, linking, pinning, renaming, coloring, archiving, and deleting when those actions are available on desktop.
- Context and dropdown action menus below 640px stay within the viewport, use bottom-sheet presentation, contain their own vertical overflow, respect the bottom safe area, and provide touch targets at least 44px high.
- Mobile Kanban renders one focused workflow and one focused step at a time when the user has several workflows.
- Workflow is a primary mobile Kanban navigation dimension, not a setting hidden in the secondary display menu. The current workflow and step are always visible together in the board navigation control, including when only one workflow exists.
- Opening the board navigation control exposes available workflows and the focused workflow's steps in one bottom drawer. Choosing a workflow makes it the active workflow for the board, task creation, and multi-select actions through the existing saved workflow selection; previous/next step buttons and horizontal swipe remain equivalent transient step shortcuts.
- The task list is the primary vertical scroller. The document and workflow container do not require horizontal scrolling.
- Search and live workflow/task updates choose a deterministic visible fallback if the focused workflow disappears.
- Pipeline is not offered or rendered on mobile. A saved desktop Pipeline preference falls back to Kanban on mobile without overwriting that preference.
- Tapping a mobile Home task opens that task directly. Task actions remain available from the card's explicit context menu; the intermediate task action sheet is absent.
- Opening a task route shows visible, accessible loading feedback while required task data loads. Optional route enrichment is bounded and may recover client-side; it cannot leave the task route blank indefinitely or mark unavailable data as authoritatively empty.
- Editing a task from a mobile context menu exposes its title even after work has started. The existing lock on a started task's prompt remains unchanged.
- The mobile Home menu and Dockview task switcher open as inset, card-style bottom surfaces with internal vertical scrolling and safe-area spacing, rather than edge-to-edge side sheets.
- Switching tasks from the mobile task switcher keeps the workbench usable while destination details hydrate. Transient placeholder data must not crash mobile chrome, and a remembered panel that is unavailable for the destination falls back to Chat.
- Mobile Dockview does not expose a repository switcher. The existing session picker owns active-session changes; choosing a session also changes repository context when that session belongs to another repository. When loaded sessions span repositories, the active-session pill and session rows identify each session's repository so otherwise-identical sessions remain distinguishable, even if optional workflow hydration is unavailable.
- The active-session control at the top of mobile Dockview shows the active agent's icon beside its session label.
- Desktop and tablet Kanban, context menus, drag/drop, and workflow filtering retain their existing behavior.

## Scenarios

- **GIVEN** a mobile task switcher with a task in a workflow containing multiple steps, **WHEN** the user opens Task actions, **THEN** Move to is visible and selecting another step moves the task there.
- **GIVEN** a mobile action menu with more items than fit on screen, **WHEN** it opens, **THEN** it is inset within the viewport and scrolls internally with touch-sized rows.
- **GIVEN** a mobile task action menu, **WHEN** the user chooses Move to or Link, **THEN** its choices remain in the same safe-area-aware sheet and are selectable without horizontal overflow. Choosing Change workflow... replaces the menu with the separate full-height form; its choices remain selectable without horizontal overflow and its fixed actions clear the safe area.
- **GIVEN** tasks in several workflows, **WHEN** mobile Kanban opens, **THEN** exactly one workflow board is mounted and the visible board control names both its workflow and active step.
- **GIVEN** a workflow with several steps, **WHEN** the user opens the board drawer, **THEN** workflow choices and the active workflow's step choices are reachable in that same surface.
- **GIVEN** several workflows, **WHEN** the user chooses one from the board drawer, **THEN** that workflow becomes the visible and active workflow for subsequent task creation and board actions.
- **GIVEN** a workflow with several steps, **WHEN** the user selects a step or uses previous/next, **THEN** only the chosen step's cards are presented as the active column and its count/WIP state remains visible.
- **GIVEN** the focused workflow no longer matches search/filter results, **WHEN** the visible workflow set updates, **THEN** mobile Kanban focuses the first visible workflow without leaving an empty stacked board.
- **GIVEN** Pipeline is saved as the user's desktop view, **WHEN** Home opens on mobile, **THEN** Kanban renders, Pipeline is absent from the mobile view choices, and the saved preference remains Pipeline.
- **GIVEN** a task card on mobile Home, **WHEN** the user taps the card body, **THEN** the task route opens immediately and no task action sheet appears.
- **GIVEN** a mobile task route whose optional hydration is delayed or fails, **WHEN** the user opens the task, **THEN** visible loading feedback appears and the core task remains recoverable without an indefinite blank screen.
- **GIVEN** a started task on mobile Home, **WHEN** the user chooses Edit from its context menu, **THEN** the title can be changed while the prompt remains locked.
- **GIVEN** the mobile Home menu or Dockview task switcher is opened, **WHEN** its content exceeds the viewport, **THEN** an inset bottom card remains within the safe area and scrolls internally.
- **GIVEN** two tasks with active sessions, **WHEN** the user selects the other task from the mobile task switcher, **THEN** the destination URL, title, and chat render without a blank screen or mobile-chrome crash.
- **GIVEN** a multi-repository task whose repository details or sessions are delayed or fail to load, **WHEN** the user opens the mobile task view, **THEN** the task remains usable, the session picker remains available, and no repository switcher is rendered.
- **GIVEN** a multi-repository task with sessions on different repositories, **WHEN** the user opens the mobile session picker and chooses another session, **THEN** each bound repository is identified and the active-session pill updates to the selected repository context.
- **GIVEN** a task page is already open, **WHEN** a live session event introduces a session bound to another repository, **THEN** the session picker hydrates its repository identity without a page refresh; if that hydration request fails, the existing and partial live rows remain available for a later refresh.
- **GIVEN** Review is remembered for a mobile session but its selected merge request is no longer available, **WHEN** the session becomes active, **THEN** Chat is rendered and selected instead of an empty center pane.
- **GIVEN** a mobile Dockview task with an active session, **WHEN** its chat panel is visible, **THEN** the active-session control shows the session agent's icon and label.
- **GIVEN** a desktop viewport, **WHEN** the same task menus and Kanban open, **THEN** their existing desktop interaction and layout remain unchanged.

## Out of scope

- Removing or redesigning Pipeline on desktop or tablet.
- Persisting the transient focused mobile step across reloads.
- Changing backend task-move contracts, workflow ordering, or task permissions.
- Unlocking or changing a started task's prompt.
- Changing repository selection during task creation, workspace-source attachment, file browsing, or desktop and tablet task interaction.
- Changing the backdrop of ordinary dialogs, full-height mobile Quick Chat,
  non-menu popovers, or existing Drawer and Sheet surfaces.

## Implementation plans

- [Mobile task navigation refinement](../../../plans/mobile-task-navigation-refinement/plan.md)
- [SPA blank-screen resilience](../../../plans/spa-blank-screen-resilience/plan.md)
- [Mobile repository switcher removal](../../../plans/mobile-repository-switcher-removal/plan.md)
- [Mobile menu backdrops](../../../plans/mobile-menu-backdrops/plan.md)
- [Session menu opening gesture](../../../plans/session-menu-opening-gesture/plan.md)
