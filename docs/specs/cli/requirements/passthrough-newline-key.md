---
status: draft
system: cli
created: 2027-01-01
owners:
  - kandev
---

# Passthrough Newline Key Requirements

## Overview

Agent CLIs accept multi-line prompts. In a browser terminal Shift+Enter sends the
same byte as Enter, so an unfinished prompt is submitted. CLI owns this contract
because it defines what a key means to an agent CLI. The terminal only carries it.

## Terminology

- **Agent terminal:** A terminal that shows the native interface of an agent CLI.
- **Shell terminal:** A task shell, Quick Terminal, or login terminal.

## Requirements

### REQ-CLI-PASSTHROUGH-NEWLINE-001: Shift+Enter starts a new line

**Intent:** People write multi-line prompts in an agent CLI with the key they use elsewhere.

**User story:** As a user of an agent CLI, I want Shift+Enter to add a line, so that I do
not submit an unfinished prompt.

#### Acceptance criteria

- **AC-CLI-PASSTHROUGH-NEWLINE-001.1:** When a user presses Shift+Enter on a physical
  keyboard in an agent terminal, the system shall send ESC followed by carriage return
  (bytes 27 and 13) once, and no separate carriage return.
- **AC-CLI-PASSTHROUGH-NEWLINE-001.2:** Enter without modifiers, and Enter with Ctrl, Alt,
  or Meta, shall keep their existing behavior in an agent terminal.
- **AC-CLI-PASSTHROUGH-NEWLINE-001.3:** Shift+Enter shall keep its existing behavior in
  shell terminals.
- **AC-CLI-PASSTHROUGH-NEWLINE-001.4:** While an input method is composing text,
  Shift+Enter shall not send the newline sequence.

## Out of scope

- The on-screen key bar and its Shift modifier.
- Other modified keys and the Kitty keyboard protocol.
- Agent CLIs that do not treat ESC and carriage return as a newline.
