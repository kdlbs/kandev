---
created: 2026-11-30
status: superseded
requirements:
  - REQ-CANVASES-KEYBOARD-001
system_design:
  - ../../specs/canvases/system-design/canvas-host-chrome.md
legacy_specs: []
---

# Command Panel shortcut in canvases

Delivery continued in the [canvas shortcut parity package](../canvas-shortcut-parity/plan.md). The scope and results below record the initial Search fix.


The app shell mounts the Command Panel. Its Search shortcut listens on the
host window. Focus moves into a separate window when the user clicks a canvas.

[Work order 01](task-01-canvas-shortcut.md) covers standalone and embedded
canvases in one change. Verify the existing desktop and phone layouts with
keyboard input inside the guest. The fix changes keyboard routing only.
The main regression risks are stale listeners after reload and interception
of ordinary typing. Desktop and mobile canvas browser suites passed.
