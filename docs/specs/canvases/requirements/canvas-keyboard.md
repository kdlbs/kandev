---
status: draft
system: canvases
created: 2026-11-30
owners:
  - canvases
---

# Canvas keyboard access

## Requirements

### REQ-CANVASES-KEYBOARD-001: Host search from a canvas

**Intent:** Users can open the Command Panel while working inside a canvas.

#### Acceptance criteria

- **AC-CANVASES-KEYBOARD-001.1:** With focus inside the application
  in a standalone or embedded canvas, the configured Search shortcut (default
  Cmd+K on macOS or Ctrl+K on other platforms) shall open the host Command
  Panel and focus its search input. Ordinary typing shall stay in the canvas.

### REQ-CANVASES-KEYBOARD-002: Host shortcut parity

**Intent:** Moving focus into a canvas keeps Kandev keyboard actions reachable.

- **AC-CANVASES-KEYBOARD-002.1:** On standalone and embedded canvases, an
  enabled host shortcut shall produce the same action as on the surrounding
  route with an equivalent editable or noneditable target. Route, active task,
  panel, viewport, modal and feature conditions still determine eligibility.
- **AC-CANVASES-KEYBOARD-002.2:** Changes to bindings, including disabling a
  binding or enabling a plugin binding, shall take effect in open canvases
  at the same time as in the host. Core reservations and plugin conflict
  ordering shall produce the same invocations on both surfaces.
- **AC-CANVASES-KEYBOARD-002.3:** Canvas input shall retain ordinary typing,
  composition and locally handled editing keys. Keyboard actions scoped to a
  particular editor, terminal or control require focus in that surface.
  An unavailable action shall leave the event available to the canvas.
- **AC-CANVASES-KEYBOARD-002.4:** Shortcuts with distinct press and release
  behavior shall complete once across a focus transfer between canvas and
  host. Reloading, switching or closing a canvas shall retire its old listeners.
- **AC-CANVASES-KEYBOARD-002.5:** On a phone with a hardware keyboard, the
  same rules apply to actions available in the phone UI. Opening search
  from a canvas shall continue to focus its input.
