---
status: active
system: tasks
created: 2026-10-12
owners:
  - kandev
---

# Terminal target lifecycle requirements

## Overview

Task environments own ordinary shell terminal targets. A browser can retain a
terminal pane after missing the event that removed its task and environment.
That pane must distinguish a removed target from a temporarily unavailable one.

## Requirements

### REQ-TASKS-TERMINAL-TARGET-001: Stop reconnecting to removed environments

**Intent:** A removed task environment does not leave a retained terminal
connecting forever or repeatedly requesting an impossible shell.

**User story:** As a user, I want a retained terminal to explain that it ended
when its environment no longer exists.

#### Acceptance criteria

- **AC-TASKS-TERMINAL-TARGET-001.1:** When the backend confirms an environment is
  missing, its terminal connection shall stop automatic reconnection.
- **AC-TASKS-TERMINAL-TARGET-001.2:** Desktop and phone terminal panes shall show
  the existing ended state and remove connecting feedback for that target.
- **AC-TASKS-TERMINAL-TARGET-001.3:** A temporary lookup or runtime-readiness
  failure shall retain the existing retry behavior.
- **AC-TASKS-TERMINAL-TARGET-001.4:** An unavailable target shall not prevent
  connecting a different environment. Late callbacks shall not retire a
  replacement connection.
- **AC-TASKS-TERMINAL-TARGET-001.5:** Missing-target handling shall preserve
  authentication and origin checks and shall not recreate deleted resources.

### REQ-TASKS-TERMINAL-TARGET-002: Open shells where plugin executors run

**Intent:** A terminal for a session on a plugin executor opens in the
provider's runtime, where the agent and its workspace are, not on the Kandev
host.

**User story:** As a user of a plugin executor, I want a task terminal to open
in the same workspace the agent uses.

#### Acceptance criteria

- **AC-TASKS-TERMINAL-TARGET-002.1:** A session whose execution uses the plugin
  remote runtime shall be treated as remote and shall open ordinary and script
  terminals through that execution's agentctl.
- **AC-TASKS-TERMINAL-TARGET-002.2:** When the execution is not in memory, the
  stored runtime or executor type shall select the same remote terminal path.
- **AC-TASKS-TERMINAL-TARGET-002.3:** Launch, recovery, and every inventory
  checkpoint shall keep the execution's remote flag, including rows written
  before the flag existed.

### REQ-TASKS-TERMINAL-TARGET-003: Preserve remote shell lifecycle

**Intent:** Remote shells use the terminal's saved settings, report the state
of the shell in the remote execution, and stop when the terminal is destroyed.

**User story:** As a user of a remote executor, I want my terminal to keep its
command, working directory, and process state when I reconnect.

#### Acceptance criteria

- **AC-TASKS-TERMINAL-TARGET-003.1:** When a remote shell is created for a
  script terminal, its initial command shall be sent once. Reconnecting to the
  existing shell shall not send the command again.
- **AC-TASKS-TERMINAL-TARGET-003.2:** When a terminal has a saved working
  directory inside the remote workspace or one of its configured source roots,
  its shell shall start in that directory. An empty, invalid, or disallowed
  directory shall select the workspace default, as it does for a local shell.
- **AC-TASKS-TERMINAL-TARGET-003.3:** Terminal lists shall report the live state
  of ordinary, script, and fixed remote shells in their authorized scopes.
  When live state is unavailable, the list shall return known terminals as
  stopped within its status lookup budget. It shall not start an execution.
- **AC-TASKS-TERMINAL-TARGET-003.4:** When a user destroys an ordinary, script,
  or fixed remote terminal, the system shall stop the matching shell through
  its owning execution before removing the terminal from the list. The stop
  shall not create or restore an execution.
- **AC-TASKS-TERMINAL-TARGET-003.5:** Task cleanup shall stop ordinary shells
  owned by that task. Environment cleanup shall stop its script and fixed
  shells when it retires their environment or the instance that hosts them.
  Cleanup shall preserve sibling tasks' shells and shared environment shells
  that still have a live owner. It shall not create or restore an execution.
- **AC-TASKS-TERMINAL-TARGET-003.6:** A WebSocket disconnect, reconnect, or
  terminal park shall not stop the remote shell.
- **AC-TASKS-TERMINAL-TARGET-003.7:** When a retained runtime cannot apply the
  requested remote shell start settings, the terminal shall end the connection
  attempt without automatic retries. Plain shell starts shall remain available
  when the runtime can honor their settings and ownership.
- **AC-TASKS-TERMINAL-TARGET-003.8:** Cursor MCP authentication shall reuse a
  matching remote login terminal while its command is pending or its shell is
  live. After a confirmed failed launch or a stopped login shell, a new
  explicit authentication attempt shall be able to create a fresh terminal.

## Out of scope

- Changing agent prompt recovery, clearing uncertainty, or replaying prompts.
- Recreating deleted task environments or terminal processes.
- Changing terminal layout, touch controls, persistence, or task navigation.
