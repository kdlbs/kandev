---
created: 2026-12-29
status: implemented
requirements:
  - REQ-UI-QUICK-TERMINAL-004
system_design:
  - ../../specs/ui/system-design/quick-terminal-shortcut.md
legacy_specs: []
---

# Implementation plan for the Quick Terminal shortcut

## Overview

[Issue #6407](https://github.com/kdlbs/kandev/issues/6407) needs one configurable
action. Deliver the [requirement](../../specs/ui/requirements/quick-terminal.md)
in one pass so a saved shortcut immediately has a working consumer.

## Scope

Include localized recording, persistent reset, keyboard opening, switching and
dismissal. Exclude new shell preferences, default key assignments, palette
commands and changes to agent or bottom terminal execution.
Publication is deferred to the assigned PR step.

## Technical approach

The current registry exposes Quick Chat and Bottom Terminal only.
Add an unbound entry in `apps/web/lib/keyboard/shortcut-overrides.ts` and
wire `GlobalCommands` in `apps/web/components/global-commands.tsx` to
`useQuickTerminalLauncher` in `apps/web/hooks/use-quick-terminal-launcher.ts`.
Follow the [dispatch design](../../specs/ui/system-design/quick-terminal-shortcut.md).
The existing recorder and host-shell path already handle storage and startup.

## ASCII UI preview

UI-01. Settings > Preferences > Keyboard Shortcuts, scrolling list (004.1).

```text
Quick Chat         [existing keys]
Quick Terminal     [Unbound]
Bottom Terminal    [existing keys]

Quick Terminal     [Press a key combo...]
Quick Terminal     [Ctrl+Shift+Y] [Reset]
                   [Save changes]
```

Show one Quick Terminal row in the illustrated order. Later lines show
successive states. The chord and spacing are examples. Retain the floating
save control, localized labels and phone row layout without horizontal overflow.
The existing terminal panel and phone controls keep their layout (004.2–3).

## Tests

- 004.1 extends `shortcut-overrides.test.ts` ("contains all expected shortcut IDs")
  and checks unbound resolution, override isolation and rejection of unsafe restored
  bindings. `keyboard-shortcuts-card.test.tsx` rejects bare and navigation keys.
  `use-keyboard-shortcut.test.ts` verifies that the recorder receives a matching
  chord unconsumed.
- 004.2 extends `global-commands.test.tsx` (“captures the saved terminal chord”)
  and `use-quick-terminal-launcher.test.ts` (“dismisses only the visible workspace terminal”).
  The launcher also checks dismissal during a delayed lookup and the original
  focus target. `use-quick-chat-modal.test.ts` resolves both ordinary and
  configuration starts after the terminal switch.
- 004.3 uses the real host-shell journey below and a settings readback.

## E2E tests

Under `apps/web/e2e/tests`, Chromium runs `settings/keyboard-shortcuts.spec.ts`
for UI-01 persistence (004.1) and `terminal/quick-terminal.spec.ts` for focused
toggle, shell identity and recovery (004.2–3). Mobile Chrome checks UI-01 in
`settings/mobile-keyboard-shortcuts-filter.spec.ts` and touch launch in
`terminal/mobile-quick-terminal.spec.ts`. All targeted proof stays local.

## Work orders

- [x] [Task 01: Bind and toggle Quick Terminal](task-01-toggle.md)

## Verification results

The work order records the exact commands and evidence. 110 focused Vitest
cases, typecheck, Prettier, Oxlint and i18n checks passed. Both documentation
validators passed. Mobile Chrome passed all three cases on an emulated phone.

After the review corrections, Chromium passed all 20 permanent cases and
the isolated shell comparison with a process-local Liberation Mono fallback.
Three new regressions first failed on recorder event consumption and late chat
activation. Both chat modes now preserve terminal selection. Recording a saved
chord and pressing replaced or reset bindings issued no terminal requests.
The delayed terminal lookup regression also failed before the launcher checked
whether the already-open dialog was still open. After the guard, the delayed
close case and its positive control passed, alongside all 20 Chromium cases.
The initial desktop run passed 19 cases including the new toggle. The existing
last-row check reported 37px overflow with Nimbus Mono PS. No font or sizing
changes were made. In the PR review fixup, the saved-binding safety rule passed
all 20 desktop cases using the work order's Liberation Mono configuration and
all three phone cases. Bare letters and Tab variants are rejected in the
recorder; invalid restored bindings resolve to unbound. In an isolated
comparison with Bash as the host shell and
Dash as the preference, launcher and shortcut shared one Bash PID and the
bottom terminal used Dash. An auxiliary Escape dismissal trial dropped the
initial character of the next command. The requested shortcut dismissal
preserved input. Escape behavior remains outside this change.

## Risks

A bubble listener can lose the second press to xterm. An unconditional
dialog toggle can close a chat when the user wants the terminal. A fresh
shell in the same tab can conceal lost state.
