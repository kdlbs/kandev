---
id: "01-share-phone-view-switcher"
title: "Share the phone view switcher"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-UI-TASK-VIEW-SWITCHER-001
acceptance_criteria:
  - AC-UI-TASK-VIEW-SWITCHER-001.1
  - AC-UI-TASK-VIEW-SWITCHER-001.2
  - AC-UI-TASK-VIEW-SWITCHER-001.3
  - AC-UI-TASK-VIEW-SWITCHER-001.4
  - AC-UI-TASK-VIEW-SWITCHER-001.5
system_design:
  - ../../specs/ui/system-design/mobile-task-view-switcher.md
---

# Task 01: Share the phone view switcher

## Scope

Add a failing phone test for automatic Canvas entry and returning to Plan
without browser Back. Extend the existing direct Canvas test for the case
without task history. Reuse the Panels sheet, wire both hosts, and remove
the task footer and its offsets in the same change.

Likely owners are `components/task/mobile/`, `components/task/task-layout.tsx`,
`components/task/dockview-canvas-activation.ts`, the Canvas host components,
and their current selectors, tests, and locale catalogs. Update affected phone
page-object selectors and the public mobile Canvas and task navigation guidance.

## ASCII UI preview

```text
Phone, Canvas                   Phone, Plan selected
[Home Canvas Views v ... =]    [<  Task title  Views v =]
Tap Views                       Plan content
  Task views
  Chat
  Plan       --> Tap Plan
  Terminal
  Canvases
  Canvas title [x]

Desktop reference
[Task header]
[Tasks | Chat | Plan / Canvas tabs]
```

## Acceptance and risks

1. Reopen through the task list, reach Canvas, and switch to Chat, Plan, and
   Terminal from Views. Verify a direct link and a second eligible Canvas.
2. Check 44px targets, no navigation footer or horizontal overflow, and sheet
   dismissal/focus at 393px and throughout the phone breakpoint. Check keyboard,
   safe area, content scrolling, and the terminal keybar.
3. Verify current view and status feedback, conditional destinations, and the
   existing desktop Canvas presentation.

Check loading metadata, session handoff, and stale intents before removing the
footer. Keep the keyboard and safe-area offsets independent of task navigation.

## Verification

Run the focused phone suites after implementation from `apps/web`:

```sh
pnpm e2e:run --host --shards 1 --project mobile-chrome tests/canvas/mobile-plugin-canvas.spec.ts tests/canvas/mobile-canvas-host-rename.spec.ts tests/mobile-panel-toolbars.spec.ts tests/terminal/mobile-terminal-task-ownership.spec.ts
pnpm e2e:run --host --shards 1 --project chromium tests/canvas/plugin-canvas.spec.ts
```

Public Canvas routes, release permissions, and backend changes are outside scope.


## Results

- The restored-Canvas regression failed before implementation because Canvas
  lacked the Views button. The final Chromium run passed at 393px and 320px.
  It covered task-list reopening, Plan selection, focus return on dismissal,
  browser Back, direct Canvas entry, a second unseen Canvas, and switching to
  Terminal, Chat, and the second Canvas.
- Twelve focused phone scenarios passed across the work-order files and the
  terminal keybar and Port Forwarding suites. Two desktop Canvas scenarios
  passed. The browser runs used the local Chromium executable and the isolated
  Playwright backend with the current production web build. Chromium crashes
  and a mock-agent setup timeout required reruns.
- The six focused unit suites passed all 93 tests. Type checking, focused
  Oxlint, localization checks, and specification validation passed.
- Review follow-up verified that a direct Canvas link shows an unread agent
  plan until the user opens Plan. It also verified that Port Forwarding opens
  from Canvas and stays closed after the user dismisses it and reloads the task.
- CI follow-up exercised Views in the fine-pointer phone layout, checked the
  actual header hit targets at 320px, and verified that tapping a file or merge
  request menu opens it before selecting a row.
- Heavy verification ran in systemd services with an 8 GB memory limit.
