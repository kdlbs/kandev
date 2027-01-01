---
status: current
system: ui
requirements:
  - REQ-UI-TASK-AGENT-TAB-RECONCILIATION-001
  - REQ-UI-TASK-AGENT-TAB-RECONCILIATION-002
  - REQ-UI-TASK-AGENT-TAB-RECONCILIATION-003
---

# Task Agent Tab Reconciliation System Design

## Purpose and boundaries

This design makes desktop Agent-tab reconciliation depend on both task session
state and Dockview readiness. The task system remains authoritative for session
membership and the normal active-session fallback. The desktop workbench owns
the user's current Agent-tab selection and projects it into task state.

## Requirement mapping

| Requirement                                | Design section                                                                                                                                  |
| ------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| `REQ-UI-TASK-AGENT-TAB-RECONCILIATION-001` | [Components and responsibilities](#components-and-responsibilities), [Control flow](#control-flow), [Responsive behavior](#responsive-behavior) |
| `REQ-UI-TASK-AGENT-TAB-RECONCILIATION-002` | [Inline rename event boundary](#inline-rename-event-boundary), [Responsive behavior](#responsive-behavior), [Verification design](#verification-design) |
| `REQ-UI-TASK-AGENT-TAB-RECONCILIATION-003` | [Returning to a task](#returning-to-a-task) |

## Components and responsibilities

- `task-detail-route.tsx` loads the selected task and its session list for the
  first client render.
- `StateHydrator` merges that payload into the application store before the
  task workbench settles.
- `DockviewDesktopLayout` publishes the live `DockviewApi` through the Dockview
  store when `onReady` fires.
- `useAutoSessionTab` observes the effective session, current task session IDs,
  and Dockview API readiness. It invokes the existing reconciliation body when
  any of these inputs changes.
- `runAutoSessionTabEffect` reads the current application state, removes stale
  Agent panels, ensures the active session panel, and adds current sibling
  session panels without activating them.
- `setupReadyDockview` restores the environment layout before it registers the
  normal session-tab event listener. It calls `setupSessionTabSync`, which
  adopts one valid restored Agent selection initially and after a delayed
  environment layout restoration completes.
- `SessionTab` owns the fine-pointer Agent-tab context menu and attaches the
  shared Dockview maximize handler to the tab surface.
- `TabRenameInput` owns the inline editor's pointer and keyboard event boundary.
  It is shared with task terminal-tab rename mode.
- `useTabMaximizeOnDoubleClick` owns maximize-or-restore behavior outside an
  active inline editor.

## Inline rename event boundary

`SessionTab` renders `TabRenameInput` inside the same `ContextMenuTrigger` that
receives tab-level double-clicks. Browsers dispatch `dblclick` as a separate
bubbling event after the individual click events. Stopping only `mousedown` and
`click` therefore does not isolate the editor from the tab-level maximize
handler.

The shared rename editor stops propagation of `mousedown`, `click`, and
`dblclick`. Its `dblclick` boundary does not prevent the default browser action,
so native input text selection remains available. The parent tab maximize
handler remains unchanged and continues to own double-clicks that originate
outside the editor. This boundary also protects the shared task terminal rename
editor without changing terminal naming behavior.

The shared `SessionContextMenuItems` records a pending Rename selection and
starts the inline editor after the menu's close-autofocus boundary. It prevents
focus restoration for that handoff and queues the rename callback after the
menu scope closes. This keeps restored menu focus from blurring and immediately
committing the new editor. Ordinary menu dismissal retains normal focus return.
The same boundary serves task Agent tabs and kanban preview session tabs;
terminal tabs retain their equivalent existing handoff.

## Session rename length boundary

The backend `orchestrator.Service.RenameSession` remains authoritative: trim
whitespace and cap names at 120 Go runes. Session-tab editing counts Unicode
code points, preserving non-BMP characters without redefining the limit as
user-perceived grapheme clusters. `use-session-rename.ts` owns a session-only
code-point limiter. The committer trims, applies that limiter, then compares
with the current name before calling the real session API and updating the
existing store entry with the same value.

Both `SessionTab` and `PreviewSessionTabs` pass the limiter to
`TabRenameInput` instead of a DOM `maxLength`, which counts UTF-16 code units.
The shared input accepts an optional value limiter on change; its ordinary
`maxLength` and unbounded defaults remain intact for terminal/custom consumers.
Loaded legal names remain intact at edit entry. Length limiting does not trim
the editing draft. At the limit, inserted text is constrained without removing
the existing prefix or suffix outside the edit. Existing focus classification, Enter/blur completion,
Escape cancellation, and error handling remain as defined in
[inline edit focus continuity](inline-edit-focus-continuity.md).

Phone and coarse-pointer tablet task layouts use `MobileSessionsPicker`, not
these desktop rename controls. Its current session actions do not expose
rename. They continue to display canonical session names and select sessions;
this repair adds no mobile rename entry point or new composition.

## Data and contracts

No new API or store field is required. The only new persisted value is the
browser-local last focused session described in
[Returning to a task](#returning-to-a-task). The existing
`taskSessionsByTask.itemsByTaskId` collection is the session-membership source.
The existing Dockview store `api` value is the readiness source.

The environment-scoped Dockview layout already stores the selected panel for
each group in browser `sessionStorage`. A restored `session:<id>` value is a
selection hint. It is not session-membership authority. The UI accepts the hint
only when the session belongs to the active task and current environment.

## Control flow

1. Route loading and application-store hydration can finish before or after
   Dockview calls `onReady`.
2. `useAutoSessionTab` subscribes to both sources instead of reading Dockview
   readiness only inside an effect triggered by session changes.
3. The effect does nothing while no Dockview API exists.
4. When the API becomes available, the readiness subscription triggers the
   effect with the latest active task, effective session, and session list.
5. Existing reconciliation creates the active session panel first, preserves
   valid non-Agent focus, and adds all sibling session panels as inactive tabs.
6. Later membership or active-session changes use the same path.

During a full reload, the boot payload supplies the normal primary-session
fallback. The workbench then restores the environment-scoped Dockview layout.
Before normal tab-event synchronization starts, the UI resolves the selected
Agent panel from the restored group state. It validates that panel against the
active task, current session list, and current environment.

If session-to-environment metadata arrives after Dockview is ready, the
environment switch restores that saved layout later. Session-tab
synchronization repeats the same adoption when the restore flag clears. Stale
and unrelated selected panels are filtered before the UI decides whether the
remaining valid selection is ambiguous.

When one valid restored Agent selection exists, the UI applies it with
`setActiveSessionAuto`. This action aligns the application store with the
restored layout without creating a user pin. The existing explicit-intent guard
continues to reject unrelated Dockview activation events.

The readiness change is an event source, not a second copy of session state.
The effect always reads current application state when it runs.

## Returning to a task

### Tab order

The environment's saved Dockview layout is the only source of tab order and
split placement. No separate order list is stored.

`replaceStaleSessionPanels` in `dockview-env-switch.ts` closes only panels that
do not belong to the incoming task. A visible session in `currentSessionIds` is
never stale, even when it is not the active session. Hidden sessions and proven
foreign sessions are still removed. `addCurrentSessionSiblings` then only
appends sessions that the saved layout did not contain.

The fast environment switch does not call `fromJSON`, and its structural match
compares component names rather than panel IDs. It therefore cannot reproduce
order or placement for several sessions. A saved layout with more than one
session panel uses the existing `fromJSON` path. Tasks with one Agent tab keep
the fast path.

`buildSwitchToSession` passes the same `sessionListRestoreState` as
`handOffLayout`. An unloaded session list must not be read as an empty one, or
valid saved tabs would be closed.

### Last focused session

`tasks.lastSessionByTaskId` stays the in-memory record. `setActiveSession` and an
admitted workflow focus request also write the session ID to `localStorage`
under a per-task key. `setActiveSessionAuto` does not write it, so a primary
session chosen at page load cannot replace the user's choice. Storage failures
are ignored. `cleanupTaskStorage` removes the key with the task's other local
state. The in-memory record takes precedence, so a live page is not changed by
another tab. Values left in `sessionStorage` by earlier builds are not migrated.

#### No remembered session

The session summary gains a read-only `last_activity_at`: the latest turn start,
turn completion or user message of that session. It reuses the sources and the
lifecycle-only turn exclusion of `LoadTaskLastActivity`.
`task_sessions.updated_at` is not used because metadata, rename and state-reset
writes move it (AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.6).

One web resolver and the Go boot selection (`resolveTaskDetailSessionID`) apply
the same order: working session, latest `last_activity_at`, primary, first
listed. Entry paths without a usable remembered session wait for the task's
session list instead of switching to the primary from cached state. The server
cannot read the device's remembered value, so the client still applies that
value over the boot selection.

A shared reader returns the in-memory record, then the stored one. Every task
entry path uses it:

- `resolvePreferredSessionId` serves the sidebar and phone switcher. After a
  reload the remembered session may have no loaded environment. The session
  list is then loaded first, and the remembered ID is checked against that list
  before the primary fallback.
- `useTaskEntrySession` and `useTaskRouteProjection` serve board, command panel
  and link navigation. An explicit route session still wins. The stored ID is a
  preference: it is used only when the task's session list contains it.
- `usePreviewSessionDiscovery` serves the board preview. The preview records the
  session it opens, so it prefers the remembered session over the primary.

`resolveDefaultSessionId` still redirects a dead session to its healthy
replacement. Active-view restoration already maps a saved Agent selection to
the resolved session and leaves a selected non-Agent panel alone.

The sidebar puts the restored session in the URL. It marks that history entry as
restored, so route admission selects the session without raising its panel over
Plan. Links, conversation hits and pending actions still raise it. Built-in
layout changes, such as entering Plan mode, keep the selected Agent tab.

## Failure and recovery

A null Dockview API is a temporary no-op. API readiness causes deterministic
reconciliation, so recovery does not depend on a timer, route retry, or page
reload. A session that disappears before readiness is not materialized because
the effect reads the latest session list.

The UI ignores a restored Agent selection when it is stale, cross-task,
cross-environment, or ambiguous. The boot-selected active session remains the
fallback. This rule prevents saved layout data from overriding current task
membership.

## Responsive behavior

Desktop uses Dockview Agent tabs. Phone and tablet layouts do not mount the
desktop Dockview workbench. Their existing session controls continue to read
the same application-store membership. No mobile composition or touch target
changes. Inline rename event isolation applies only where the desktop Dockview
tab and editor are mounted.

## Verification design

A React hook regression test hydrates a multi-session task while the Dockview
API is null. The test publishes the API later and verifies reconciliation.
Existing pure reconciliation tests continue to cover active-tab and sibling
behavior. A Playwright scenario opens a multi-session task from Cmd+K and
verifies that every Agent tab appears without a reload. A focused desktop
Playwright regression enters Agent-tab rename mode, double-clicks the input,
and verifies that native text selection remains active while the Dockview group
stays unmaximized. Mobile coverage is unchanged because phone and tablet do not
mount the affected Dockview tab surface.

A component regression uses the real menu and rename editor, drains the menu
focus-restoration timers, and requires focused rename without a premature blur
commit. A separate dismissal case requires ordinary focus return without rename.
The preview session-tab component suite covers the shared menu consumer.

A restoration unit test covers a valid secondary Agent selection, invalid
saved selections, mixed stale and valid selections, and delayed environment
layout restoration. A desktop Playwright regression selects the secondary
Agent tab, reloads the task, and verifies that the same session remains active.

The Unicode rename regression exercises the real input, committer, API wrapper,
and store with only the transport mocked: unchanged legal Unicode names,
edited overlong names, trimming/reset, blur/Enter, cancel and failed writes.
Desktop browser coverage uses the shipped SessionTab context menu and input,
checks persisted names after reload, and observes rename payloads. Phone
coverage verifies canonical Unicode labels and native session selection in the
existing picker, without claiming a mobile rename flow.

Returning to a task is covered at three levels. Real-Dockview tests switch
environments with equal and different Agent tab counts and compare order,
placement and selection. Selection tests cover remembered, missing and
overridden sessions. Chromium and phone journeys leave a task, reload elsewhere
and return.
