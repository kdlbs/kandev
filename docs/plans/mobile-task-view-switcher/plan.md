---
created: 2026-12-10
status: done
requirements:
  - REQ-UI-TASK-VIEW-SWITCHER-001
system_design:
  - ../../specs/ui/system-design/mobile-task-view-switcher.md
legacy_specs: []
---

# Implementation Plan: Phone task view switcher

## Phone reproduction

On the isolated production web build at commit `df413f8c7`, open the task
from the app's Tasks list and leave it. Publish its Canvas while the task is
closed. Reopen the task from that list. Chromium with Pixel 5 touch emulation
opens the Canvas and shows Home, the app menu, and Canvas actions. None of
those controls offers a direct switch to Chat, Plan, or Terminal. Browser
Back returns to the task. After that Canvas has been presented, reopening the
task in the same tab returns to the task view. A direct Canvas link in a
fresh tab shows the same header and no direct task view control.

The task footer measured 54 CSS pixels in a 393 × 727 CSS-pixel viewport,
about 7.4% of its height. The emulated bottom safe-area inset was zero.
Chat, Plan, and Terminal were one tap away. Canvas was two taps away
through Panels, below Background Work and Port Forwarding. The footer fit
all six entries in this fixture at 393px and at 320px. This measurement
covers the six-entry configuration.

## Approved interaction

Replace the persistent phone task footer with **Views** in the existing header.
The same control on Canvas opens the same sheet. Keep the one-time automatic
Canvas presentation and let users choose a task view immediately from Canvas.

### ASCII UI preview

```text
Phone, task view                Phone, Canvas with Views open
+---------------------------+   +---------------------------+
| <  Task      Views v Menu |   | Home Canvas Views v ... =|
|                           |   | Canvas content            |
| Active task content       |   | +-----------------------+ |
|                           |   | | Task views            | |
|                           |   | | Chat                  | |
|                           |   | | Plan                  | |
|                           |   | | Terminal              | |
|                           |   | | Canvases              | |
|                           |   | | Canvas title    [x]   | |
|                           |   | | Changes               | |
|                           |   | | Files                 | |
|                           |   | +-----------------------+ |
+---------------------------+   +---------------------------+

Desktop reference
+-----------------------------------------------------------+
| Task header                                               |
| Tasks    | Chat                  | Plan / Canvas tabs      |
|          |                       | Active panel            |
+-----------------------------------------------------------+
```

The Canvas actions menu still holds Canvas actions. Additional rows scroll
inside the sheet. Use localized strings and existing mobile primitives.

## Work order

| Order | Work order | Status |
| --- | --- | --- |
| 1 | [Share the phone view switcher](task-01-share-phone-view-switcher.md) | Done |

The workbench and Canvas share the switcher. Switching among the three main
views takes two taps. Task Canvas
permissions, runtime, and desktop layout are outside this work package.
