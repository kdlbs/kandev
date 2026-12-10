---
created: 2026-12-10
status: complete
requirements:
  - REQ-COORDINATOR-COPILOT-EVERYWHERE-001
  - REQ-COORDINATOR-COPILOT-EVERYWHERE-002
system_design:
  - ../../specs/coordinator/system-design/copilot-everywhere.md
legacy_specs: []
---

# Fix plan for mobile task chat Send

## Overview

Move the workspace copilot launcher into the phone task header. A manager can
send task chat messages and open the copilot sheet from the same task page.
One work order covers the placement and the browser regression. See
[GitHub issue #5803](https://github.com/kdlbs/kandev/issues/5803).

## Reproduction and root cause

Enable Coordinator and Coordinator Phase 2. Add one coordinator to a Kanban
workspace and open a task with an editable chat as a workspace manager. Use a
390 by 667 CSS-pixel viewport, type a message, and tap the center of **Send**.

An isolated `mobile-chrome` Playwright probe on `df413f8c7fa5` reproduced the
issue. Send covered `(325, 552)` to `(369, 596)` and the launcher covered
`(318, 547)` to `(366, 595)`. The hit test at `(347, 574)` returned the
launcher. A touch at that point opened the copilot panel.

`WorkspaceCopilotHost` allows the launcher on `taskDetail` routes.
`WorkspaceCopilotLauncher` uses the same fixed phone offset as on other
workspace pages. That offset clears `SessionMobileBottomNav` and puts the
launcher above the right side of the task composer. Its `z-[60]` wins the tap.

## Scope

### In scope

- Launcher placement on eligible phone task pages at `/t/:taskId` and
  `/tasks/:taskId`.
- Task chat Send, copilot sheet access, and focus return after Close.
- Compatibility for the existing floating launcher on other views.

### Out of scope

- Chat composer geometry and bottom navigation.
- Coordinator eligibility rules, conversation state, and feature flags.
- Walkthrough controls, backend APIs, and public documentation.

## Technical approach

`SessionMobileTopBar` provides a slot next to its existing app navigation
button. Add an optional registration callback to `workspace-copilot-context`.
Keep the slot in the header action row and collapse it when empty.

`WorkspaceCopilotHost` selects the slot when the route is `taskDetail`,
`useResponsiveBreakpoint().isMobile` is true, and the slot is mounted. Render
the single `WorkspaceCopilotLauncher` through a React portal in that case.
Use the existing floating placement when the phone task header is absent.
Keep the host and `RightSidePanel` mounted across route and viewport changes.

Use a 44 by 44 CSS-pixel icon button in the header. Reuse the translated
**Ask your coordinator** label, test ID, open handler, and focus ref. The
existing phone header supplies the top safe-area inset. The composer, its
scroll region, and the sheet keep their own layout and viewport handling.

`AppNavTrigger` and the phone task picker show how to place a touch target
in the existing header. Chat owns the primary Send action in the composer.
Copilot opens a focused sheet from the header and shares the existing host
state with the floating launcher. The task title can use its existing
truncation behavior to leave space for the new action.

The coordinator system owns launcher access and presentation. The phone
header follows the existing [task chrome design](../../specs/ui/system-design/mobile-task-chrome.md).
See the [coordinator requirements](../../specs/coordinator/requirements/copilot-everywhere.md#requirements)
and the [phone design](../../specs/coordinator/system-design/copilot-everywhere.md#phone).

## ASCII UI preview

### UI-01 Phone task chat

The manager opens a task with the copilot panel closed. The header and bottom
navigation are fixed. The task chat scrolls between them.

```text
Current phone                       Proposed phone
+--------------------------------+  +--------------------------------+
| < Task title            [Menu] |  | < Task title  [Copilot] [Menu] |
| Task chat                      |  | Task chat                      |
| Compose         [Copilot/Send] |  | Compose                 [Send] |
| Chat   Plan   Changes    Files |  | Chat   Plan   Changes    Files |
+--------------------------------+  +--------------------------------+
```

The header contains Copilot and the composer contains Send. The labels in
the drawing identify the controls. Header order and separation are required.
The spacing is illustrative. Opening Copilot brings up the existing full-screen
sheet with the task chip and Close. Closing it returns focus to Copilot.

### UI-02 Wider task page

A manager opens a task with a walkthrough at or above `md`. Both launchers
float in the same right corner.

```text
+-------------------------------------------+
| Task workbench                            |
|                                           |
|                                 [Copilot] |
|                             [Walkthrough] |
+-------------------------------------------+
```

These views cover `AC-COORDINATOR-COPILOT-EVERYWHERE-001.1`,
`AC-COORDINATOR-COPILOT-EVERYWHERE-001.7`, and
`AC-COORDINATOR-COPILOT-EVERYWHERE-002.1`.

## Tests

The reported regression depends on browser layout and pointer hit testing.
The existing workspace copilot tests open the phone sheet from the board.
Add task-specific phone tests for Send, the crowded 320px header, and the
inert outgoing header, then extend the Chromium case for the wider layout.

## E2E tests

| Criteria | Test and project | Observable result |
| --- | --- | --- |
| `AC-COORDINATOR-COPILOT-EVERYWHERE-001.1`, `AC-COORDINATOR-COPILOT-EVERYWHERE-001.7`, `AC-COORDINATOR-COPILOT-EVERYWHERE-002.1` | `mobile-chrome`, `mobile-workspace-copilot-task-send.spec.ts`, **taps task Send and opens Copilot from the phone header** | The Send tap reaches task chat and produces a new reply. The header action has a 44px touch target and opens the phone sheet with its composer. The identifier-less kanban task shows no page chip. Close returns focus. |
| `AC-COORDINATOR-COPILOT-EVERYWHERE-001.1`, `AC-COORDINATOR-COPILOT-EVERYWHERE-001.7` | `mobile-chrome`, `mobile-workspace-copilot-task-send.spec.ts`, **keeps the identity controls tappable in a crowded 320px header** | A 320px task header with a repository link, a linked MR, and an enabled port-forward preference compacts its optional actions, then expands again when the same header widens. The task picker, Copilot, and app navigation keep their own hit areas. The MR control moves into app navigation, where Review closes the sheet and the link dialog retains its draft across the compact transition; port forwarding keeps its Panels entry. |
| `AC-COORDINATOR-COPILOT-EVERYWHERE-001.7` | `mobile-chrome`, `mobile-workspace-copilot-task-send.spec.ts`, **keeps the launcher reachable while the previous task header is inert** | A deferred same-workspace task read leaves the outgoing header inert. Copilot falls back to the floating launcher above the loading overlay, takes focus, and returns to the new header after the read settles. |
| `AC-COORDINATOR-COPILOT-EVERYWHERE-001.1`, `AC-COORDINATOR-COPILOT-EVERYWHERE-001.7` | `chromium`, `copilot-everywhere.spec.ts`, **stacks above the walkthrough and moves between the header and the corner** | The wider task page stacks Copilot above Walkthrough. A fine pointer at 767px gets the header button. At 768px the launcher floats again. A simple phone task view uses the floating fallback. |

## Work orders

- [x] [Task 01 — Move the phone task launcher into the header](task-01-phone-task-launcher.md)

## Verification results

The temporary Playwright probe failed the Send hit-test assertion as expected.
It also recorded that the physical tap opened Copilot. See
[Reproduction and root cause](#reproduction-and-root-cause).

The existing four Chromium workspace copilot cases passed on the same
baseline build.

Implementation checks passed on the final build. All three phone regressions
(`mobile-chrome`) passed, as did all five `chromium` workspace copilot cases,
`pnpm --dir apps/web run typecheck`, `python3 scripts/list-docs.py validate`,
`python3 scripts/lint-spec-files.py --all`, and `git diff --check`. The
[work order](task-01-phone-task-launcher.md#results) records the details.

## Risks

- The phone header has limited space. Check the action row and the task
  picker at a narrow viewport with a long title.
- The slot can unmount on route and breakpoint changes. The host must clear
  the target so the floating launcher and focus return use the current view.
