---
status: active
system: tasks
created: 2026-12-30
owners:
  - kandev
---

# Medium priority icon Requirements

## Overview

Critical, high and low tasks show an icon, and `medium` shows nothing because it is
the default. This capability lets a person turn on an icon for `medium` too. It
extends [Task priority visibility](task-priority-visibility.md), which owns the
priority vocabulary, the other icons and the places where an icon appears.

## Terminology

- **Medium indicator preference:** the personal setting **Show icon for medium
  priority**, off by default.
- **Medium indicator:** the priority indicator shown for the `medium` token.

## Requirements

### REQ-TASKS-MEDIUM-PRIORITY-ICON-001: A person can turn on an indicator for medium

**Intent:** Let a person who triages by priority tell a task that was set to
`medium` from a row that shows nothing, without adding decoration for everyone
else.

**User story:** As someone who sorts and triages by priority, I want every task to
show its priority, so that I can read the order without remembering that no icon
means medium.

#### Acceptance criteria

- **AC-TASKS-MEDIUM-PRIORITY-ICON-001.1:** Task Behavior settings shall offer a
  **Show icon for medium priority** switch. It shall be off for new users and for
  settings saved before the preference existed. While it is off, no surface shall
  change.
- **AC-TASKS-MEDIUM-PRIORITY-ICON-001.2:** While the preference is on, a `medium`
  task shall show a priority indicator on its card, in the desktop, phone and
  tablet task switcher and in the task list view, in the same place as the other
  priorities.
- **AC-TASKS-MEDIUM-PRIORITY-ICON-001.3:** The medium indicator shall differ in
  shape from the `critical`, `high` and `low` indicators, and shall use a neutral
  color so that elevated priorities keep standing out.
- **AC-TASKS-MEDIUM-PRIORITY-ICON-001.4:** The medium indicator shall have an
  accessible name that includes the localized priority label.
- **AC-TASKS-MEDIUM-PRIORITY-ICON-001.5:** An absent, empty or unrecognized priority
  shall show no indicator while the preference is on. The system shall not present
  a value it does not hold as `medium`.
- **AC-TASKS-MEDIUM-PRIORITY-ICON-001.6:** The preference shall be saved for the
  user and shall apply to every open client after saving, without a page reload.

## Out of scope

- **A different default.** `medium` stays without an icon until a person asks for it.
- **The other icons, priority menus, sorting and filtering.** They do not change.
- **A setting for a workspace or for other people.** The preference is personal.
- **The Office task UI.** It has its own priority vocabulary and presentation.
