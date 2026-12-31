---
status: draft
system: platform
created: 2026-12-30
owners:
  - kandev
---

# Agent stream continuity requirements

## Overview

An agent can wake and work without a user prompt, for example when a background
command ends. Its output must reach the conversation while the user waits. Platform
owns this contract because it owns durable delivery and shared session recovery.

This extends
[retained agent recovery](durable-restart-reconciliation.md#req-platform-retained-agent-recovery-001-reuse-an-agent-after-stream-loss),
which covers transport errors, and
[durable agent delivery](durable-agent-delivery.md), which owns replay order.

## Terminology

- **Agent stream:** The durable connection that carries agent output to Kandev.
- **Idle session:** A session with a running agent and no active turn.
- **Delayed output:** Output that Kandev receives two seconds or more after agentctl
  recorded it.

## Requirements

### REQ-PLATFORM-AGENT-STREAM-CONTINUITY-001: Automatic stream recovery

**Intent:** A lost agent stream recovers without a user message.

**User story:** As a user, I want output from background work to appear when the
agent produces it, so that I can trust an idle conversation.

#### Acceptance criteria

- **AC-PLATFORM-AGENT-STREAM-CONTINUITY-001.1:** When the durable stream of a running
  agent closes for any recoverable reason, including a failure to process an event,
  Kandev shall reconnect and resume after the last projected event. This applies to
  idle sessions and to sessions with an active turn. It shall send no prompt.
- **AC-PLATFORM-AGENT-STREAM-CONTINUITY-001.2:** When a reply arrives after its request
  has ended, Kandev shall discard the reply. The stream shall stay connected, and later
  agent output shall still appear. An error reported by the agent shall still be shown.
- **AC-PLATFORM-AGENT-STREAM-CONTINUITY-001.3:** When the same event fails processing
  three times without progress, Kandev shall stop retrying that event and show the
  existing session recovery error, including in an idle session. It shall not skip the
  event or report the turn as complete.
- **AC-PLATFORM-AGENT-STREAM-CONTINUITY-001.4:** When a running agent has no stream and
  no recovery is in progress, Kandev shall start recovery within 60 seconds. This
  shall continue while the agent stays unreachable.
- **AC-PLATFORM-AGENT-STREAM-CONTINUITY-001.5:** Recovery shall not start for an agent
  that has stopped, was suspended, or is being stopped, launched or replaced. It shall
  not open a second stream or replace a live one.

### REQ-PLATFORM-AGENT-STREAM-CONTINUITY-002: Truthful history for delayed output

**Intent:** Delayed output reads as it happened, not as a reply to a later message.

#### Acceptance criteria

- **AC-PLATFORM-AGENT-STREAM-CONTINUITY-002.1:** Delayed messages, tool calls and turns
  shall show the time when the agent produced them. Clock differences between Kandev and
  a remote executor shall not change this time. Event order shall be preserved.
- **AC-PLATFORM-AGENT-STREAM-CONTINUITY-002.2:** Each delayed agent-started turn shall
  appear as its own completed turn, before any later user message. Reloading the page
  shall show the same order on desktop and phone.
- **AC-PLATFORM-AGENT-STREAM-CONTINUITY-002.3:** When a user sends a message while the
  stream is disconnected, Kandev shall first recover the delayed output for up to five
  seconds. After that limit it shall accept the message without waiting. The message
  shall be delivered once.
- **AC-PLATFORM-AGENT-STREAM-CONTINUITY-002.4:** When the time of an event is unknown,
  Kandev shall use the time of receipt. Existing history shall not change.

## Out of scope

- Legacy streams, which cannot replay output.
- Repair of conversations recorded before this change.
- Notifications, and new controls, copy or layouts.
- The causes of host overload.
