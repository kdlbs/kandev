---
status: active
system: agents
created: 2026-12-24
owners:
  - kandev
---

# Copilot background shells

## Overview

Copilot can post a final message and keep its turn open while a shell command
runs. Users need to see that command so that an open turn is explained.

## Terms

- **Background shell:** a command that Copilot reports as running after the tool
  call that launched it has returned.

## Requirements

### REQ-AGENTS-COPILOT-BACKGROUND-SHELLS-001: Copilot background shells

**Intent:** Show the command that keeps a Copilot turn open.

- **AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.1:** When Copilot reports that a shell command is still running after its launch tool returned, or that it started in the background, the system shall count one running shell with its original command and launch association.
- **AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.2:** When Copilot reports that the shell completed or was stopped, only that shell shall leave the running count, once. A reported exit code shall be retained in both background-work history and the original chat card. A stopped shell shall not be shown as successful.
- **AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.3:** When the result has no shell identity, conflicting identities, or an unrecognized status, the system shall not create or settle a shell. Command output that imitates a status line shall not count as evidence.
- **AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.4:** While Copilot keeps a prompt open for a background shell, the turn shall remain running and Kandev shall not complete it. Later output in that prompt shall belong to the same turn.

## Exclusions

- A Stop control for one shell. **Cancel turn** ends the turn and can leave the
  shell running.
- Streamed shell output.
- Shells started with `detach: true`, until their result shape is captured.

## Related contracts

- [Agent background work](background-work.md) owns shared identity, counts and views.
- [Agent stall recovery](agent-stall-recovery.md) owns the waiting notice.
- [Design](../system-design/copilot-background-shells.md)
