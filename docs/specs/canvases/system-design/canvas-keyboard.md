---
status: draft
system: canvases
requirements:
  - REQ-CANVASES-KEYBOARD-001
  - REQ-CANVASES-KEYBOARD-002
---

# Keyboard event routing for canvas hosts

The canvas host registers each mounted, accessible same-origin canvas document
with a shared keyboard listener registry in the web keyboard layer. Include
the host window by default. A subscription specifies event type, capture or
bubble phase, and the owning callback. Attach native listeners in subscription
order to existing and newly registered targets. Unregister both ways when a
subscriber or a target leaves. Keep this state scoped to the application shell.

The user settings validator accepts the existing empty binding for an explicit
unbind and the browser’s literal Space key.

Use the document reported by WebAppFrame on load or detach. Handle replacement,
concurrent canvases and React effect cleanup. Keep explicit element targets
local. Deliver the original event synchronously. Its target identifies the
guest control, and cancellation applies to the actual keystroke. Use
owner-document-aware checks for editability, ancestry and focus restoration.
Apply shared composition checks before dispatch. Preserve the existing
capture/bubble precedence and each action's eligibility and cancellation rules.

Host shortcut owners subscribe once for the lifetime of their current UI
scope. Actions still resolve bindings through the existing settings and plugin
resolvers. A settings entry describes a binding but does not establish that
an action is available. This also applies to fixed shortcuts. The canvas host
owns document registration only. Remove its dedicated Search callback once
the Command Panel subscribes through the shared mechanism.

Include both keydown and keyup subscriptions for hold-to-cycle actions. Preserve
the owning hook's state as focus transfers between documents. Keep blur,
cancellation and modifier-release handling consistent with the action's host
behavior. Preserve plugin registration order, effective core reservations and
allow_in_editor behavior for the actual event target.

Widget-local listeners stay with the widget. For example, a focused canvas
input must retain text undo, and a focused task editor still owns its local
history. A dockview-wide command may run from an embedded canvas when its
workbench exists. A standalone canvas must not gain an action through stale
workbench state. The browser coverage spans both routes and the phone drawer.
