---
status: draft
system: tasks
created: 2027-01-01
owners:
  - kandev
---

# Terminal Output Delivery Requirements

## Overview

A program can print faster than a browser or network can receive. Today a remote agent
terminal disconnects in that case, and remote shells and Quick Terminals lose output
without a sign. Tasks owns delivery between a terminal process and its viewers, next to the
[terminal target lifecycle](terminal-target-lifecycle.md).

## Terminology

- **Viewer:** One open browser connection to a terminal.
- **Backlog:** Output that the process has printed and the viewer has not received.
- **Backlog limit:** 4 MiB for each viewer.

## Requirements

### REQ-TASKS-TERMINAL-OUTPUT-001: Output bursts do not break a terminal

**Intent:** Large output arrives completely where possible, and never costs the connection.

**User story:** As a user of a remote executor, I want a noisy build to keep running in my
terminal, so that I do not lose the connection or the end of the output.

#### Acceptance criteria

- **AC-TASKS-TERMINAL-OUTPUT-001.1:** While a viewer's backlog stays within the backlog
  limit, the viewer shall receive every byte once and in order.
- **AC-TASKS-TERMINAL-OUTPUT-001.2:** When a backlog exceeds the limit, the system shall
  keep the process and other viewers running, drop the oldest backlog, and deliver the newest
  2 MiB and all later output; an unresponsive viewer may still end due to the transport write
  deadline.
- **AC-TASKS-TERMINAL-OUTPUT-001.3:** After dropped output, the remaining output shall not
  start inside a character or continue an interrupted control sequence.
- **AC-TASKS-TERMINAL-OUTPUT-001.4:** A slow viewer shall not slow the process or another
  viewer of the same process.
- **AC-TASKS-TERMINAL-OUTPUT-001.5:** When the process ends, a connected viewer shall
  receive its remaining backlog before the end of the stream.
- **AC-TASKS-TERMINAL-OUTPUT-001.6:** A connecting viewer shall receive retained output and
  then live output, without a gap or a repeat between them, except that OSC 52 sequences and
  terminal query responses may be omitted from retained replay.
- **AC-TASKS-TERMINAL-OUTPUT-001.7:** These rules shall apply to remote agent terminals,
  remote shells, and Quick and login terminals.

## Out of scope

- Local task terminals, which write directly and slow the process instead.
- The amount of output retained for reconnection.
- Repainting a full-screen program after dropped output.
