---
created: 2026-12-19
status: implemented
requirements:
  - REQ-UI-QUICK-TERMINAL-001
system_design:
  - ../../specs/ui/system-design/quick-terminal-render-lifecycle.md
  - ../../specs/ui/system-design/quick-terminal-recovery.md
legacy_specs: []
---

# Quick Terminal last row

## Overview

Keep the shell prompt or full-screen program's footer visible at the bottom of
Quick Terminal. UI owns the [responsive terminal layout](../../specs/ui/requirements/quick-terminal.md)
independently of the host shell's lifecycle. One work order covers the running
tab and its phone keyboard transitions.

## Evidence and scope

At `89cd8549f0`, open Quick Terminal, resize from 1280 by 720 to 1280 by 900,
and run `printf '\033[2J\033[999;1H%s%s' LAST _ROW && read marker` in Bash.
This places a marker on the last row until Enter. In the managed Chromium
fixture the terminal was 730 CSS pixels high. Its 56 rows used 728 pixels
starting 8 pixels below the top. The panel clipped the bottom 6 pixels.

On the Pixel 5 fixture, reducing the visual viewport from 727 to 427 pixels
left just one row. The dialog had already shrunk by 300 pixels when the panel
reserved the same 300 pixels again. The shortcut bar ended at y=128.

Browser-only styles tested both corrections with a real shell. The desktop
marker then cleared the panel bottom by 20 pixels. The phone showed 22 rows
with the shortcut bar ending at y=426. These measurements guide the
regression tests. Row counts depend on fonts and display scale.

## Technical approach

- In `apps/web/components/quick-chat/quick-terminal-tab-view.tsx`, let
  `flex-1 min-h-0` allocate the padded host and replace `h-full` with
  `box-content`. The installed xterm fitter reads the computed size of its
  parent but subtracts only xterm's own padding. This change excludes the
  host inset on both axes at startup and on subsequent resize callbacks.
- While the phone keyboard is open, `QuickChatModalShell` already uses the
  visual viewport. Keep the existing panel offset only for undocked phones.
  Preserve the dialog safe area, inline keybar, and [shell recovery controls](../../specs/ui/system-design/quick-terminal-recovery.md#responsive-presentation).
- Keep [render ownership](../../specs/ui/system-design/quick-terminal-render-lifecycle.md#desktop-and-phone-behavior),
  scrollback, input and resize transport unchanged. Exclude task terminals,
  Settings terminals, global CSS, new controls and changes to dialog size.

## ASCII UI preview

UI-01 covers the sidebar launcher with a running shell. UI-02 covers the
phone app menu with the keyboard open. Both map to AC-UI-QUICK-TERMINAL-001.23.

```text
UI-01 Desktop before     UI-01 Desktop after
| > input           |    | > input           |
+--footer cut off---+    | LAST_ROW          |
                         +-------------------+

UI-02 Phone before       UI-02 Phone after
| Terminal 1   +  X |    | Terminal 1   +  X |
| one row           |    | shell output      |
| Esc Up Down Tab   |    | > input           |
| unused space      |    | LAST_ROW          |
|                   |    | Esc Up Down Tab   |
+---- keyboard -----+    +---- keyboard -----+
```

The terminal scrolls vertically under fixed tabs. The existing task-terminal
keybar is the phone exemplar. Its touch controls scroll horizontally at the
safe bottom of the visible dialog. The full-height phone dialog keeps room
for dense output and typing. Labels and spacing are illustrative.

## Tests

Existing buffer checks cannot detect a partially hidden row. Extend the
running-shell browser tests with shared geometry assertions. Use the actual
last row, inset and visible dialog edge. No additional mocked component test
can establish layout.

## E2E tests

Under `apps/web/e2e/tests/terminal/`, cover AC-UI-QUICK-TERMINAL-001.23 in
`quick-terminal.spec.ts` (Chromium, UI-01) and `mobile-quick-terminal.spec.ts`
(mobile-chrome, UI-02). Retain the shortcut checks for .13 and the
`mobile-quick-terminal-recovery.spec.ts` keyboard check for .19.

## Work orders

- [x] [Task 01 — Fit the last terminal row](task-01-fit-terminal.md)

## Verification results

The original build reproduced the desktop overrun and the duplicate phone
inset. The corrected build passed both desktop and all three mobile browser
tests without retries. The last line cleared the resized desktop panel by
20 px. The simulated phone keyboard left 22 rows and the shortcuts touched
the dialog border. See the [work order results](task-01-fit-terminal.md#results)
for resize, focus and recovery evidence.

## Risks

Early font measurements can hide the defect until a resize. Exercise both
opening and resizing. A one-sided keyboard clearance check also passes with
a large blank area, so measure the gap in both directions.
