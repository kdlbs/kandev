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

## Out of scope

- Changing agent prompt recovery, clearing uncertainty, or replaying prompts.
- Recreating deleted task environments or terminal processes.
- Changing terminal layout, touch controls, persistence, or task navigation.
