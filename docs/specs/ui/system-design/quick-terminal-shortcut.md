---
status: current
system: ui
requirements:
  - REQ-UI-QUICK-TERMINAL-004
created: 2026-12-29
updated: 2026-12-29
owners:
  - kandev
---

# Quick Terminal shortcut

UI owns the shared dialog's launcher interaction and keyboard preferences.
[Terminal lifecycle](quick-terminal.md) retains tab and shell ownership.
The following sections implement [REQ-UI-QUICK-TERMINAL-004](../requirements/quick-terminal.md).

## Binding and persistence (004.1)

Add `QUICK_TERMINAL` to `ConfigurableShortcutId` and `CONFIGURABLE_SHORTCUTS`
between Quick Chat and Bottom Terminal. Use `settings:shortcutQuickTerminal`
and `UNBOUND_SHORTCUT`. The responsive Keyboard Shortcuts card derives its rows,
conflicts, draft, reset and save behavior from this registry. Missing overrides
remain inert for existing users. Keep the existing keyboard_shortcuts payload.

During shortcut recording, capture listeners in `useKeyboardShortcut` leave
matching chords to the active recorder before preventing the event. Rebinding
an existing chord cannot start a terminal behind the settings page. Quick
Terminal accepts only `validActionShortcut` bindings: Ctrl, Command or Alt with
a regular key. The recorder rejects unsafe keys, and runtime resolution treats
invalid stored values as unbound, so ordinary text entry and focus navigation
cannot toggle the terminal.

## Dispatch and dismissal (004.2)

In `GlobalCommands`, resolve the saved binding with `getShortcut`. Register
`useKeyboardShortcut` after core and Quick Chat handlers and before integrations
and plugins. Enable only with a workspace and a bound key. Use capture and
stopPropagation so xterm receives no matching input. Retain the hook's
composition and defaultPrevented guards. Ignore repeated keydowns.

Use an opt-in toggle option on `useQuickTerminalLauncher` for keyboard calls.
If the dialog is open and the selected terminal belongs to the active workspace,
call `requestQuickChatClose()` with the existing `closeQuickChat` fallback.
Do this before capturing focus. On closed-to-open transitions capture the
keyboard origin without silent return. Switching from conversation or setup
must retain the original return target. Before looking up terminals, use
`supersedeQuickChatStarts` to invoke the mounted modal's `resetPendingStarts`.
This invalidates ordinary and configuration setup requests without closing
the dialog or discarding the draft. Late responses follow the same cleanup
paths as a tab switch. Leave pointer callers unchanged.

Use the existing list, hydrate and `reuseOrCreateQuickTerminal` path for opens.
A list failure retains local fallback. Recheck workspace identity after an
asynchronous lookup before activating a tab. If the dialog was already open
when lookup began, discard the result when the user closes it while waiting.
An exited tab keeps its
[explicit recovery](quick-terminal-recovery.md) flow.

## Shell isolation (004.3)

`QuickTerminalTabView` continues through `startHostShell` and loginpty's
`httpStartHostShell`. Host execution policy still applies. On Unix,
`detectShell` prefers an existing executable path from the backend environment's
SHELL with platform fallbacks. The shortcut supplies no shell override and
does not invoke bottom terminal or agent commands. Denial or startup failure
stays visible in the terminal without redirecting to another executor.
