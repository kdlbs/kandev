---
status: draft
system: ui
created: 2027-01-01
owners:
  - kandev
---

# Terminal Clipboard Requirements

## Overview

Programs such as tmux, Neovim, and agent CLIs copy text by sending an OSC 52 sequence to
the terminal. Kandev ignores it, so "copied" messages are wrong. UI owns this contract
because the browser clipboard belongs to the person at the screen.

## Terminology

- **Clipboard request:** An OSC 52 sequence that asks the terminal to set the clipboard.
- **Clipboard query:** An OSC 52 sequence that asks the terminal to return the clipboard.
- **Replayed output:** Earlier output that a terminal receives when it connects.

## Requirements

### REQ-UI-TERMINAL-CLIPBOARD-001: Programs can copy, never read

**Intent:** Copying in a terminal program works. The clipboard stays private and changes
only in response to what the user is doing now.

**User story:** As a user of terminal programs, I want their copy command to reach my
clipboard, so that I can paste elsewhere.

#### Acceptance criteria

- **AC-UI-TERMINAL-CLIPBOARD-001.1:** When a program in a focused task, agent, Quick, or
  login terminal sends a clipboard request with text, the system shall put that text on the
  browser clipboard, where the browser permits it.
- **AC-UI-TERMINAL-CLIPBOARD-001.2:** When a program sends a clipboard query, the system
  shall not disclose clipboard content.
- **AC-UI-TERMINAL-CLIPBOARD-001.3:** A terminal without keyboard focus shall not change the
  clipboard.
- **AC-UI-TERMINAL-CLIPBOARD-001.4:** Replayed output shall not change the clipboard, for
  local and remote terminals alike. A remote runtime that still runs an agentctl from before
  this feature is exempt until it is replaced.
- **AC-UI-TERMINAL-CLIPBOARD-001.5:** An empty clipboard request shall not clear the
  clipboard.
- **AC-UI-TERMINAL-CLIPBOARD-001.6:** When the browser refuses a clipboard write, the
  terminal shall keep showing output and accepting input.

## Out of scope

- Development-server output, which is read-only.
- Image or file clipboard content, and paste into the terminal.
- A setting or a prompt for clipboard access.
