---
status: active
system: platform
created: 2026-10-01
owners:
  - kandev
---

# Windows Background Process Console Requirements

## Overview

On Windows, a console program attaches to the console of the process that
starts it. When that process has no console, Windows creates a new console
with a visible window for the child. Kandev can run without a console, for
example when a test harness starts it as a detached process. Every console
helper that it then starts opens a console window that the user did not ask
for.

Platform owns this contract because the helpers belong to several systems
(managed Git, agentctl process management, agent launch, and ACP utilities)
and share one Windows console behavior. HideWindow-only helpers retain console
attachment. The four conditional CREATE_NO_WINDOW paths suppress helper windows
without promising a console handle or console inheritance to descendants.

## Terminology

- **Managed helper process:** A console process that Kandev starts in the
  background and stops together with its owner: a managed Git command,
  agentctl, an agent, script, utility, or code-server editor process started
  by agentctl, a Cursor native MCP command, or the agent process tree of the
  ACP and Codex debug tools.
- **Console window:** A terminal window that Windows shows on the desktop for
  a console process.

## Requirements

### REQ-PLATFORM-WINDOWS-BACKGROUND-CONSOLE-001: Control managed helper console windows

**Intent:** Background work must not open unrequested console windows over the
user's work. Some helpers keep a console for their descendants. Criterion
AC-PLATFORM-WINDOWS-BACKGROUND-CONSOLE-001.5 defines which paths suppress
Windows Terminal windows when `HideWindow` does not hide them.

**User story:** As a Windows user, I want Kandev's background Git, agent, and
helper processes to stay off the screen, so that running tasks does not open
console windows over my work.

#### Acceptance criteria

- **AC-PLATFORM-WINDOWS-BACKGROUND-CONSOLE-001.1:** When Kandev starts a
  managed helper under a Windows console host, the system shall hide a new
  console window. This criterion does not cover a separate Windows Terminal
  window. Criterion AC-PLATFORM-WINDOWS-BACKGROUND-CONSOLE-001.5 defines which
  helper paths suppress those Windows Terminal windows.
- **AC-PLATFORM-WINDOWS-BACKGROUND-CONSOLE-001.2:** When a caller requests a
  new console for a managed Git command or a Cursor native MCP command, the
  system shall reject the command before it starts.
- **AC-PLATFORM-WINDOWS-BACKGROUND-CONSOLE-001.3:** When a managed helper
  process runs without a console window, the system shall still pass its input,
  capture its output, and stop it together with its owner.
- **AC-PLATFORM-WINDOWS-BACKGROUND-CONSOLE-001.4:** When a managed console
  helper uses HideWindow without CREATE_NO_WINDOW, it shall keep its console
  attachment so that default console descendants inherit that console. This
  does not promise a console handle for CREATE_NO_WINDOW helpers.
- **AC-PLATFORM-WINDOWS-BACKGROUND-CONSOLE-001.5:** When the process that starts
  agentctl, an agentctl-managed process, an ACP utility command, or a Cursor
  native MCP command has no console window to share and Windows Terminal is the
  default terminal application, the system shall still start the helper without
  a visible terminal window. When a console window exists, the helper shall keep
  attaching to it as before.

## Out of scope

- Interactive terminals that run on a pseudo console.
- Processes that the CLI launcher supervises. They keep the launcher's console.
- Other commands that Kandev starts outside the managed helper lifecycle,
  such as the `gh` and `glab` helpers, external editor launches, and plugin
  processes.
- The desktop shell's own console and how the desktop shell starts the
  launcher.
