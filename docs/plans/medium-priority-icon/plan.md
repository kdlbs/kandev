---
created: 2026-12-30
status: implemented
requirements:
  - REQ-TASKS-MEDIUM-PRIORITY-ICON-001
system_design:
  - ../../specs/tasks/system-design/task-priority-visibility.md
legacy_specs: []
---

# Implementation Plan: Icon for medium priority

## Overview

Add [#6505](https://github.com/kdlbs/kandev/issues/6505). Critical, high and low
tasks show an icon, medium shows nothing. Someone who triages by priority cannot
tell at a glance that a row without an icon is medium. Add an optional
[medium indicator](../../specs/tasks/requirements/medium-priority-icon.md#req-tasks-medium-priority-icon-001-a-person-can-turn-on-an-indicator-for-medium),
off by default, in one vertical change.

## Scope

### In scope

- The user setting `show_medium_priority_icon`, stored, sent and shown in Task Behavior.
- The medium icon on the board, in the desktop, phone and tablet task switcher, and in the task list.
- Its texts in every supported locale and a paragraph in the public docs.

### Out of scope

- The default. Boards look the same until someone turns the setting on.
- The other three icons, priority menus, sorting and the Office task surface.
- Schema and migration changes. The setting is part of the user settings JSON.

## Technical approach

**Server.** Add the boolean to the user settings model, request, response, event,
boot payload and settings catalog, the same way as the unread dot. A missing value
reads as `false`.

**Web.** `TaskPriorityIndicator` already draws every surface. For a medium task it
now reads the setting and draws Tabler `IconEqual` in the muted color, or nothing.
Other priorities never read the store, so callers and their props stay the same.

**Setting.** `MediumPriorityIconSettings` adds one row below the unread dot on the
Conversation tab and saves through the shared save bar.

## ASCII UI preview

UI-01. Task titles on the board, in the task switcher and in the task list, desktop
and phone. Covers AC-TASKS-MEDIUM-PRIORITY-ICON-001.2 and
AC-TASKS-MEDIUM-PRIORITY-ICON-001.3.

```text
Off (default)                On
  Fix the payment outage ^^    Fix the payment outage ^^
  Speed up the search    ^     Speed up the search    ^
  Update the guide             Update the guide       =
  Rename a label         v     Rename a label         v
```

UI-02. The row in Settings > Preferences > Task Behavior > Conversation, desktop
and phone. Covers AC-TASKS-MEDIUM-PRIORITY-ICON-001.1.

```text
  Show icon for medium priority                         [ off ]
  Medium is the default priority, so it has no icon unless you turn this on.
```

Required: the medium icon keeps the place and size of the other icons, has its own
shape and is quieter than they are.

## Tests

| Criterion | Evidence |
| --- | --- |
| 001.1 | `medium_priority_icon_preference_test.go`, `medium-priority-icon-user-settings.test.ts`, `medium-priority-icon-settings.test.tsx` |
| 001.2 | `kanban-card-content.test.tsx`, `task-item-priority.test.tsx`, `rich-task-list-row.test.tsx` |
| 001.3, 001.4, 001.5 | `task-priority-indicator.test.tsx` |
| 001.6 | `medium_priority_icon_test.go` for the event, `boot_state_routes_test.go`, `users.test.ts` for the open client |

## E2E tests

| Criterion | Test |
| --- | --- |
| 001.1, 001.2, 001.3, 001.4 | `medium-priority-icon.spec.ts` (`chromium`) |
| 001.2, 001.4 | `mobile-medium-priority-icon.spec.ts` (`mobile-chrome`) |

The existing priority tests for the board, the sidebar, the phone and the task list
run with the default setting and stay as controls.

## Work orders

- [x] [Task 01: Add the optional medium icon](task-01-medium-icon.md)

## Verification results

- 37,737 web tests passed, with typecheck, lint and locale checks. 24 more failed on this
  machine the same way as on the base commit.
- The Go tests for the user, settings catalog and boot packages passed, except two usage
  history tests in the boot package that fail the same way on the base commit. The
  PostgreSQL variants did not run.
- Two new browser tests passed, one on desktop and one on the emulated phone. The existing
  priority, task list, sidebar and Task Behavior tests passed as controls: 33 on desktop
  and 19 on the emulated phone.

## Risks

- With the setting on, most cards carry an icon. That is why it is optional, and why
  the medium icon uses the muted color.
