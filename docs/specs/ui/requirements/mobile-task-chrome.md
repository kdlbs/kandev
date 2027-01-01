---
status: active
system: ui
created: 2026-08-24
updated: 2026-12-31
owners:
  - Kandev
---

# Mobile Task Chrome Requirements

## Overview

Phone users need a compact task header whose controls match the scope of the
surface. Desktop Dockview layout management does not apply to the dedicated
phone task composition, Git operations belong with Changes, and task-level
actions already have a discoverable entry through the task drawer. Optional
plugin status and actions belong in the shared phone menu so they cannot consume
the task identity region.

## Terminology

- **Phone task workbench:** The dedicated task composition used below the
  `md` breakpoint.
- **Task drawer:** The task navigator opened from the phone header. Each task
  row exposes its applicable task actions, including workflow movement.
- **Changes surface:** The phone task panel selected from **Views** that
  owns working-tree, commit, change-request, and remote-contribution controls.

## Requirements

### REQ-UI-MOBILE-TASK-CHROME-001: Contextual Phone Task Chrome

**Intent:** Keep the phone task header focused on task context and navigation,
without duplicating desktop layout management, Git operations, or task actions.

**User story:** As a phone user, I want controls to appear in the surface where
they apply, so that the task header stays understandable and usable on a narrow
viewport.

#### Acceptance criteria

- **AC-UI-MOBILE-TASK-CHROME-001.1:** When a phone task workbench renders, the system shall not expose a layout-profile or saved-layout control in its top bar.
- **AC-UI-MOBILE-TASK-CHROME-001.2:** When a phone task workbench renders Chat, Plan, Files, Changes, Review, Terminal, or a plugin panel, the system shall not expose a general Git-actions overflow in its top bar.
- **AC-UI-MOBILE-TASK-CHROME-001.3:** When a phone user needs task-level actions, the top bar shall retain one touch-reachable task-drawer entry, and the active task's row shall continue to expose applicable actions such as moving the task to another workflow step without a second top-bar task-actions menu.
- **AC-UI-MOBILE-TASK-CHROME-001.4:** When a phone user selects Changes, applicable commit, push, change-request creation, pull, rebase, merge, and remote-contribution recovery actions shall remain reachable through the existing Changes controls and safety flows. Standalone recovery controls and their confirmation actions shall retain at least a 44 CSS-pixel hit target throughout the phone breakpoint below `md`.
- **AC-UI-MOBILE-TASK-CHROME-001.5:** When the phone task title is long, the top bar shall keep its retained actions inside the viewport, avoid document-level horizontal overflow, and provide at least a 44-by-44 CSS-pixel hit target for the task-drawer entry.
- **AC-UI-MOBILE-TASK-CHROME-001.6:** When the same task renders on tablet or desktop, existing task-top-bar and Dockview layout-profile behavior shall remain unchanged.
- **AC-UI-MOBILE-TASK-CHROME-001.7:** When one or more plugins contribute session top-bar status or actions, the phone task header shall keep those contributions out of its persistent row and expose them in the shared phone menu's Plugins section. The menu shall preserve current task, workspace, active-session, and task-session context, identify its presentation as mobile, keep multiple or long contributions inside the menu viewport, and give controls created with `host.ui.Button` at least a 44 CSS-pixel active target. Tablet and desktop shall retain the inline top-bar presentation.

### REQ-UI-MOBILE-TASK-CHROME-002: Phone task and session context

A person opening List and continuing a conversation needs to identify the
task's workflow step, the selected session and which session needs attention.

#### Acceptance criteria

- **AC-UI-MOBILE-TASK-CHROME-002.1:** On phone List, workspace, active saved view, search and navigation shall remain sharp on an opaque background at rest and during scrolling. Saved views, temporary search and navigation shall retain separate actions. Closing search or a menu shall restore the sharp header.
- **AC-UI-MOBILE-TASK-CHROME-002.2:** Opening a task shall show its current workflow step by name below the title across panels. Moving it shall update that line without reloading. Missing step data shall leave the remaining context usable and shall never show the previous task's step. The name shall appear when available.
- **AC-UI-MOBILE-TASK-CHROME-002.3:** After a model or effort change the selected drawer row and any model-bearing session control shall agree with the composer, including after rejection, switching away and back, and reload. Preserve explicit names and show the model separately when named. Unknown models shall stay unknown. Other sessions shall keep their own labels.
- **AC-UI-MOBILE-TASK-CHROME-002.4:** While Sessions is open, each row shall show its own latest known activity in words and by icon. Distinguish requests for permission or input, background work, running, recovery and terminal outcomes. A delayed older snapshot shall never reverse a newer transition. Missing status shall remain neutral until resolved. Selection and primary ownership shall be distinguishable from activity.
- **AC-UI-MOBILE-TASK-CHROME-002.5:** On narrow phones, long labels shall leave status legible and actions reachable with 44 by 44 CSS pixel targets, without sideways page scrolling. Selecting a row shall open that session and close the drawer. Its menu shall leave selection unchanged. Tablet and desktop shall retain their existing layouts.
- **AC-UI-MOBILE-TASK-CHROME-002.6:** Phone List rows shall use the full available width between safe areas. The selected background shall reach both edges. A single inner gutter shall protect text and targets, including nested rows. Each row shall show the task title above its resolved workflow step and activity. While a task is running, its leading state spinner shall be yellow and keep an accessible running name, and the line under the title shall show the workflow step without a running icon or label. Question and approval indicators shall use distinct, non-warning labels and symbols. Completed work in a nonterminal step shall not imply task completion. A floating New task button shall stay at the lower right while scrolling. The final row and its actions shall scroll clear of it.
- **AC-UI-MOBILE-TASK-CHROME-002.7:** From every phone New task entry, the form shall occupy the visible screen edge to edge, including after rotation and keyboard changes. Close, the focused field and submit actions shall stay reachable. Returning from a picker or failed submission shall preserve the draft. The description shall fill the remaining height above two compact rows of choices on a standard portrait phone. Two equal framed choices shall sit above a full-width agent selector. Header Options shall reveal secondary settings without losing text or attachments. Existing cancellation and creation behavior shall remain intact.
- **AC-UI-MOBILE-TASK-CHROME-002.8:** For every enabled mobile selector combining labels, icons or values into one choice, tapping the leading content, intervening space, value or chevron shall open the same picker once. Dismissal shall preserve the value and return focus. Independent clear, refresh and remove actions shall retain their own behavior. Disabled selectors and scrolling shall never open a picker.
- **AC-UI-MOBILE-TASK-CHROME-002.9:** The phone task title and workflow step shall have a dedicated identity area without repository, branch, diff counts or repeated model metadata. Keep task switching, app navigation, the active session, Views and required alerts reachable. One bar shall show title, step and active session. Tapping the title area or a labeled pending question or approval shall reveal the workflow step, sessions, view shortcuts, task switching, app menu and permitted actions in one drawer. Git context shall remain available in Changes.
- **AC-UI-MOBILE-TASK-CHROME-002.10:** List, task header and Sessions shall show a request indicator only for a pending question or approval. Idle and generic waiting alone shall show no attention icon, warning, generic input label or waiting count. Show the kind of request and identify the owning session in the drawer. Clearing one request shall remove only that indication, including after reconnect. A stale or terminal session shall never restore a cleared request.

- **AC-UI-MOBILE-TASK-CHROME-002.11:** Phone chat shall hide user and agent message actions, timestamps and configuration by default without reserving a footer. Reveal on deliberate tap or accessible activation. Preserve selection, links, attachments, requests and desktop hover and focus.
- **AC-UI-MOBILE-TASK-CHROME-002.12:** On phones elapsed time shall sit beside Working in the left activity group, including during tool calls. Keep the timer readable without announcing each tick.
- **AC-UI-MOBILE-TASK-CHROME-002.13:** Wide phone landscape shall show a compact task sidebar on the left and the selected chat on the right on direct entry and rotation. Changing tasks shall update the right pane and selected row together, preserving independent scrolling, filters and per-session drafts. Portrait and constrained widths shall show one phone pane. Respect side and bottom safe areas. Preserve list position, session, reading position, draft and panel across rotation without modifying desktop preferences.

## Out of scope

- Redesigning task-drawer contents or adding a second task-actions overflow.
- Redesigning the phone Changes panel, its Git eligibility rules, or its
  confirmation semantics.
- Removing layout profiles from desktop Dockview or from Settings.
- Changing backend task movement, Git operations, APIs, persistence, or
  permissions.
- Removing or reorganizing first-party phone task-top-bar actions other than
  the plugin contribution placement defined above.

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

## Implementation plans

- [Phone task context](../../../plans/phone-task-context/plan.md)
- [Mobile task plugin menu](../../../plans/mobile-task-plugin-menu/plan.md)
