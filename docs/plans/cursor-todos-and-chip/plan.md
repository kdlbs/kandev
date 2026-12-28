---
created: 2026-12-27
status: implemented
requirements:
  - REQ-AGENTS-CURSOR-TODOS-001
  - REQ-UI-AGENT-TODO-LIST-PANEL-002
system_design:
  - ../../specs/agents/system-design/cursor-todos.md
  - ../../specs/ui/system-design/agent-todo-list-panel.md
legacy_specs: []
---

# Implementation Plan: Cursor todos and chip parity

## Overview

Show Cursor's todo list again and make the todo chip behave like the background
jobs and queue chips. Task 01 restores the data. Task 02 updates the chip, and can
be built independently because the mock agent already reports todos.

## Evidence and root cause

- Cursor sends `cursor/update_todos` for each todo change. `Client.HandleExtensionMethod`
  accepts only `cursor/task` and returns `-32601`. A live `acpdbg` run on
  2026-12-27 reproduced this three times out of three.
- The fallback, `planEntriesFromTodosResult`, reads `rawOutput`. Cursor sends none.
- Codex logs and saved sessions contain no todo data. Copilot sessions started
  after 2026-12-10 contain none either. This plan cannot restore those lists.
- The chip opens on hover on desktop, shows a bare count and has no active state.
  It opens at the bottom of the list rather than at the current item, and shows
  Cursor's `cancelled` status as pending.

## Scope

### In scope

- Accept full and partial Cursor todo reports, including after a resume.
- Click-to-toggle popover, touch drawer, labels, counts and open-panel action.

### Out of scope

- Todo support for other agents, transcript tool rows, and the todo panel preference.
- Publication is deferred to the assigned PR step.

## Technical approach

- **Backend:** extend the existing vendor-method allowlist and Cursor dialect, then
  emit the existing plan event. No schema, WebSocket or persistence change.
- **Web:** reuse the `BackgroundWorkChip` pattern inside `todo-indicator.tsx`. Remove
  its `HoverCard`. Keep `TodoIndicatorContent` shared with the Todos panel. Do not
  extract a generic chip component, because the three chips differ in content and actions.
- **Mobile:** the nearest exemplar is the background jobs summary drawer. A drawer
  suits this short, temporary list, and the list is its only scroll owner.
- New copy goes through i18next in every supported locale.

## ASCII UI preview

### UI-00: Current chip

```text
  [v 2/4]   [~ 1 background]   [= 1 queued]
    ^ hover card only on desktop, no noun, no active state
```

### UI-01: Desktop, checklist open

```text
+----------------------------------------------+
| Todos              2/4 completed    Open [^] |  fixed header
| [==========----------]                       |
|----------------------------------------------|
| [x] Verify PR and CI state        (struck)   |  scrolls
| [x] Refresh evidence              (struck)   |
| [>] Commit and push corrections              |  scrolled into view
| [ ] Check current-head CI                    |
| [-] Update screenshots  (muted, cancelled)   |
+----------------------------------------------+
  [v 2/4 todos]*  [~ 1 background]  [= 1 queued]
  * active fill while open
```

### UI-02: Phone or coarse pointer, checklist open

```text
+--------------------------------+
|             ----               |
| Todos      2/4 completed   [X] |  fixed, 44px close
| [==========----------]         |
|--------------------------------|
| [x] Verify PR and CI state     |  scrolls
| [>] Commit and push correct... |
| [ ] Check current-head CI      |
|         (safe area)            |
+--------------------------------+
```

Required: chip label, header order, click or tap behavior, a fixed header and one
scrolling list. Spacing and icons are illustrative. The open-panel action is
desktop only. UI-01 covers AC-002.3 and .5 to .8. UI-02 covers AC-002.1, .2, .6 and .7.

## Tests

- `cursor_todos_test.go`: `TestCursorTodos` cases for full, merge, malformed, replay and no-replay.
- `client_test.go`: extend the existing extension-method table.
- `todo-indicator.test.tsx`, `todo-indicator-touch.test.tsx`, `todo-message.test.tsx`:
  toggle, drawer, current item, cancelled counts, and empty and all-cancelled states.

## E2E tests

- `todo-indicator-touch.spec.ts` (chromium): fine-pointer toggle and wide-touch drawer.
- `mobile-todo-indicator-touch.spec.ts` (mobile-chrome): phone drawer.
- Update the hover step in `conversation-first-journeys.ts`, and recheck the two
  mobile specs that open the todo checklist.

## Work orders

- [x] [Task 01: Accept Cursor todo reports](task-01-accept-cursor-todos.md)
- [x] [Task 02: Align the todo chip](task-02-align-todo-chip.md)

## Verification results

Both work orders pass their implementation checks. See each Results section, including two
failures that already exist on the base commit. Publication is deferred.

## Risks

- `cursor/update_todos` is a vendor contract and can change without notice.
- Replayed calls carry no merge flag, so items from a replaced list can reappear
  after a resume until Cursor sends a full update.
- The request has no session ID. A Cursor subagent's report, if sent, would update
  the parent's list.
- The longer chip label uses more width in a crowded phone status row.
- Users who relied on hover now get a one-item preview and must click for the list.
