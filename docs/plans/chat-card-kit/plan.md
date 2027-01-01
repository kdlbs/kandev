---
created: 2026-12-31
status: done
requirements:
  - REQ-PLUGINS-CARDKIT-001
  - REQ-PLUGINS-CARDKIT-002
  - REQ-PLUGINS-CARDKIT-003
system_design:
  - ../../specs/plugins/system-design/chat-home-card-kit.md
legacy_specs: []
---

# Implementation plan · Card building blocks

## Overview

Read the [requirements](../../specs/plugins/requirements/chat-home-card-kit.md) and [design](../../specs/plugins/system-design/chat-home-card-kit.md). Two work orders run at the same time and meet at the design's contract. Neither needs a foundation commit first.

## Work orders

- [x] [Task 01 · Server, checker and agent text](task-01-server.md) (Go checkout)
- [x] [Task 02 · Web controls, actions, saved state and Allow](task-02-web.md) (web checkout)

Task 02 merges task 01 before its browser journeys. The two ship together.

## Risks

- A name or prop that differs from the contract compiles but fails in the browser. The starter journeys cover it; change the design first if it must differ.
- Allow is a description of a checked card, not a sandbox.

## Screens to approve

At 1440 and 390, light and dark: Allow with both lines; to-do card empty, filled and save error; board on an empty workspace, with tasks, while adding and after a failed move; notes; summary.

## ASCII UI preview

Existing card frame and menu. Order is required; spacing is illustrative. Desktop and phone share the composition; phone controls are 44px and rows wrap.

### UI-01: Allow

```text
| Board                                          ... |
| This card can:                                     |
|  - Read your tasks and workflows in this workspace |
|  - Create and move tasks. Moving a task can start  |
|    its agent if that step is set up to do so.      |
| [Allow] [Not now]                                  |
```

### UI-02: Board with add and move

```text
| New task label                                       |
| [ New task title                    ] [Add]          |
| Fix login                              [Next step]  |
| Could not move the task. Open it to change its step.|
| (empty: "No open tasks" / "Add one above.")         |
```

### UI-03: To-do

```text
| [ Add an item                 ] [Add]              |
| [x] Buy milk                                       |
| [ ] Call Sam                                       |
| [=====-----] 1 of 2 done (half the track is filled) |
| (empty: "Nothing to do yet")                       |
```
