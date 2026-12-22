---
created: 2026-11-30
status: complete
requirements:
  - REQ-CANVASES-KEYBOARD-001
  - REQ-CANVASES-KEYBOARD-002
system_design:
  - ../../specs/canvases/system-design/canvas-keyboard.md
legacy_specs: []
---

# Canvas shortcut parity

1. [Share native shortcut subscriptions](task-01-shared-subscriptions.md).
   Deliver a working vertical slice for the Command Panel, global actions and
   plugin bindings. Replace the narrow Search listener in the same change.
2. [Complete contextual shortcut coverage](task-02-contextual-shortcuts.md).
   Audit the remaining owners, migrate eligible listeners and verify press,
   release and focus behavior across both canvas routes.

The main risks are consuming local edits, double execution, and committing a
held action on an internal focus transfer. Compare native host and canvas
events under identical settings. Verify across desktop and phone with a
hardware keyboard. Both surfaces use the existing host panels and controls.

## Verification

The 225 shortcut and keyboard tests, 20 Plan panel tests, and user settings
service tests passed. Both desktop and mobile canvas suites passed. The
focused shortcut scenarios passed again on the final build. Web type checking,
targeted web lint, Go vet, and documentation validation passed.

The phone test uses Playwright Chromium mobile emulation with keyboard input.
Physical phone and hardware-keyboard validation was unavailable.
