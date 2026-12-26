---
status: active
system: tasks
created: 2026-12-21
owners:
  - kandev
---

# Why a new task cannot start

## Overview

The task system owns the rules for starting a new task. A person who opens
New Task needs to know what to change or what to wait for. The explanation
belongs with the action, even when the relevant field is outside the visible area.

## Terminology

The **primary action** is Start task or Start Plan Mode, depending on the draft.
A **blocker** is a condition that currently disables that action before submission.

## Requirements

### REQ-TASKS-CREATE-DISABLED-REASON-001: Visible guidance for a blocked start

#### Acceptance criteria

- **AC-TASKS-CREATE-DISABLED-REASON-001.1:** On desktop and phone, the dialog
  shall show one localized reason beside or immediately above the disabled
  primary action. Users shall see it on opening or editing the draft without
  hovering, tapping, focusing the button or opening another surface.
  When the missing field is the title or prompt, activating the message
  shall focus that field without submitting the draft.
- **AC-TASKS-CREATE-DISABLED-REASON-001.2:** The reason shall identify the first
  current blocker and give the next action or describe the pending operation.
  A preparation or policy restriction shall take priority over missing input.
  With manual titles, request a missing title. With automatic titles, request
  a missing prompt. Distinguish an unavailable repository provider from a
  missing branch. While remote branches load, explain the wait. If none are
  available or the request fails, identify the affected repository and offer
  a way to change or remove it, or retry a failed request.
  Preserve the [agent compatibility explanation](task-create-agent-executor-compatibility.md).
- **AC-TASKS-CREATE-DISABLED-REASON-001.3:** When input or readiness changes,
  the dialog shall replace the reason with the next applicable reason or
  remove it immediately when ready. It shall preserve focus and draft content.
  A late response shall apply the usual branch choice even with the repository
  sheet closed. Preserve a manual branch selection.
  While submitting, it shall show progress without obsolete instructions.
  Blocked activation by touch, mouse or keyboard shall create zero tasks.
  A valid start shall still create one task.
- **AC-TASKS-CREATE-DISABLED-REASON-001.4:** Assistive technology shall expose
  the reason as the primary action's description and announce changes politely
  without moving focus. The action shall retain its name and disabled state.
  Editing text that leaves the reason unchanged shall not repeat the announcement.
- **AC-TASKS-CREATE-DISABLED-REASON-001.5:** The reason shall remain legible
  when the form scrolls or a phone keyboard reduces the available height.
  Long text shall wrap without horizontal scrolling or obscuring fields,
  Cancel, the primary action or other creation options. Users shall retain
  access to existing recovery controls and the focused prompt. On phones, Cancel and the primary action shall share one row.

## Out of scope

Keep validation, start behavior, draft storage and alternative actions unchanged.
This feature excludes edit mode, additional sessions, Quick Chat and post-submit recovery.

## Related documents

- [System design](../system-design/task-create-disabled-reason.md)
- [Implementation plan](../../../plans/task-create-disabled-reason/plan.md)
