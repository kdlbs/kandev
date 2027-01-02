---
created: 2027-01-01
status: done
requirements:
  - REQ-UI-TERMINAL-RENDERING-001
  - REQ-UI-TERMINAL-RENDERING-002
  - REQ-UI-TERMINAL-FONT-DELIVERY-002
  - REQ-UI-QUICK-TERMINAL-001
  - REQ-CLI-MOBILE-PASSTHROUGH-NAV-001
  - REQ-CLI-PASSTHROUGH-NEWLINE-001
  - REQ-TASKS-TERMINAL-OUTPUT-001
  - REQ-UI-TERMINAL-CLIPBOARD-001
system_design:
  - ../../specs/ui/system-design/terminal-rendering.md
  - ../../specs/ui/system-design/terminal-font-delivery.md
  - ../../specs/ui/system-design/quick-terminal.md
  - ../../specs/cli/system-design/mobile-passthrough-navigation.md
  - ../../specs/cli/system-design/passthrough-newline-key.md
  - ../../specs/ui/system-design/terminal-clipboard.md
  - ../../specs/tasks/system-design/terminal-output-delivery.md
legacy_specs: []
---

# Implementation Plan: Improve the xterm terminals

## Overview

Kandev keeps xterm.js. This package fixes the faults found while comparing it with
Ghostty-based terminals and ships them in one pull request.

## Scope

### In scope

| Improvement                                  | Order |
| -------------------------------------------- | ----- |
| Light terminals go blank on block characters | 01    |
| One terminal constructor                     | 01    |
| Search addon made for xterm 6                | 01    |
| Quick Terminal overflows when its app font loads late | 01 |
| Development-server output stops at 2 MiB     | 02    |
| Unused interactive code in `ShellTerminal`   | 02    |
| Font changes need a reload or lose state     | 03    |
| The phone key bar focuses a hidden terminal  | 04    |
| Shift+Enter submits in agent CLIs            | 05    |
| Output bursts disconnect or lose bytes       | 06    |
| Programs cannot copy to the clipboard        | 07    |

### Out of scope

- Another terminal library, a prerelease xterm, and the Kitty keyboard protocol.
- New settings, palettes, or layout changes.
- Local task terminals under load. They already slow the process instead.

## Technical approach

The designs own the details. Two choices shape the order. The shared constructor comes
first, because Tasks 02, 03, 05, and 07 edit the same constructors. The output queue comes
before the clipboard, because both change how replay starts and share
`internal/common/ptyoutput`.

## UI mocks

UI-01 shows the light desktop task terminal before and after, for AC-UI-TERMINAL-RENDERING-001.7. The mock is kept out of the repository.

The terminal keeps its bounds, text, and controls. Visible output on the light background is required. The sample output is illustrative. The phone terminal has the same composition and uses the plain renderer, which does not have this fault.

Before follows a screenshot of xterm 6.0.0 with the current light theme and WebGL. The
other orders change behavior, not layout.

## Tests

Each order lists its focused unit, component, or Go tests. Task 06 runs its queue check
early, because Task 07 and the remote streams rely on it.

## E2E tests

Task 08 owns the desktop and phone journeys. A pixel check covers block characters.

## Work orders

- [x] [Task 01: Create terminals in one place with drawable colors](task-01-shared-terminal-colors.md)
- [x] [Task 02: Keep development-server output moving](task-02-continuous-dev-output.md)
- [x] [Task 03: Apply font changes to open terminals](task-03-live-font-changes.md)
- [x] [Task 04: Focus the visible phone terminal](task-04-key-bar-focus.md)
- [x] [Task 05: Send a newline for Shift+Enter in agent terminals](task-05-agent-newline-key.md)
- [x] [Task 06: Deliver output bursts without disconnects](task-06-remote-output-delivery.md)
- [x] [Task 07: Let terminal programs copy](task-07-terminal-clipboard.md)
- [x] [Task 08: Prove the improvements in the browser](task-08-browser-journeys.md)

Tasks 04 and 06 do not depend on other orders. One session implements all orders in
sequence.

## Verification

```bash
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
python3 scripts/plan.py validate docs/plans/xterm-terminal-improvements
```

Each order lists its own commands. CI covers the broad suites.

## Risks

- The pull request touches the web terminals and three backend output paths. Keep one
  commit per order so that a review can follow it.
- After more than 4 MiB of unread output, a full-screen program can look wrong until it
  redraws.
- Terminal programs gain clipboard writes without a prompt. Reads stay blocked.
- Retained remote runtimes keep the old output and replay behavior until they are replaced.

## Decisions

### 2027-01-02: Clipboard replay compatibility

At the user's direction to ask the initial reviewer to unblock the delivery issue, the
reviewer applied the recommended compatibility scope: a remote runtime with an agentctl from
before the clipboard replay filter is exempt from AC-UI-TERMINAL-CLIPBOARD-001.4 until it is
replaced. An OSC 52 request completed by live output after the replay boundary counts as live.
This records the delegated scope decision and does not state that the user approved the exact
requirement wording.
