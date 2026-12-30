---
status: draft
system: agents
created: 2026-12-26
owners:
  - kandev
---

# ACP Prompt Cancellation Requirements

## Overview

A user can stop an ACP agent while it works. Stop must reach the agent, release
the session, and leave tool cards that show what happened. The agents system
owns this contract because it interprets ACP cancellation and tool results.
Task storage and chat consume the result.

## Terminology

- **Open call:** A tool call without a final status.
- **Abandoned prompt:** A cancelled prompt that Kandev stops waiting for because
  the agent did not end it within the cancel timeout.
- **Unsent prompt:** A prompt that Kandev accepted from the user but has not yet
  handed to the agent runtime.
- **Late turn end:** The end that an agent reports for a prompt after Kandev
  already settled that prompt as cancelled.
- **Preserved work:** Monitors, subagents, verified background shells, and work
  handed to a later prompt. These outlive a prompt under their own contracts.

## Requirements

### REQ-AGENTS-ACP-PROMPT-CANCELLATION-001: Dependable prompt cancellation

**Intent:** Cancellation works when requests overlap or output is delayed.

**User story:** As a user, I want Stop to work while an agent is busy, so that I
can continue the session.

#### Acceptance criteria

- **AC-AGENTS-ACP-PROMPT-CANCELLATION-001.1:** When several cancel requests reach
  one prompt at the same time, each request shall report whether the agent
  acknowledged it, and the agent runtime shall keep running.
- **AC-AGENTS-ACP-PROMPT-CANCELLATION-001.2:** When agent output is not being
  read, a cancel shall still reach the agent without waiting for that output.
- **AC-AGENTS-ACP-PROMPT-CANCELLATION-001.3:** When a prompt is abandoned while
  output is not being read, the next prompt shall reach the agent after a bounded
  delay. All earlier output shall be delivered in order when reading resumes.
- **AC-AGENTS-ACP-PROMPT-CANCELLATION-001.4:** When a tool result is received
  before a cancel, the call shall keep that result and shall not become
  cancelled, even when the update queue was full.
- **AC-AGENTS-ACP-PROMPT-CANCELLATION-001.5:** When a tool result is received
  before Kandev starts to load the session again, the call shall keep that
  result. History that the load replays shall stay suppressed.

### REQ-AGENTS-ACP-PROMPT-CANCELLATION-002: Truthful tool outcomes

**Intent:** A tool card shows the real outcome after a cancel or a failed prompt.

**User story:** As a user, I want stopped and failed tool calls to show their
outcome, so that I can decide what to do next.

#### Acceptance criteria

- **AC-AGENTS-ACP-PROMPT-CANCELLATION-002.1:** When a prompt is
  cancelled, fails, or is abandoned, each open call received for it shall become cancelled before cleanup
  ends. This includes a call opened after the cancel. Preserved work shall keep
  its state. This applies to ACP v1 and ACP v2 agents.
- **AC-AGENTS-ACP-PROMPT-CANCELLATION-002.2:** When a final result arrives after
  its call was cancelled, the card shall show the reported status, output, and
  error text. The result shall not start a turn or reopen the call.
- **AC-AGENTS-ACP-PROMPT-CANCELLATION-002.3:** When a turn ends, a stored
  cancelled call shall stay cancelled. A stored call with no final status shall
  still become complete. A call left open by a turn that the agent ends with
  `end_turn` shall also become complete.

### REQ-AGENTS-ACP-PROMPT-CANCELLATION-003: Stop at the edges of a prompt

**Intent:** Stop holds before the agent receives a prompt, and an agent that
finishes after Stop leaves a usable session.

**User story:** As a user, I want Stop to work at any moment, so that the agent
does not run a prompt I stopped and the session does not get stuck.

#### Acceptance criteria

- **AC-AGENTS-ACP-PROMPT-CANCELLATION-003.1:** When a user stops an unsent
  prompt, the agent shall never receive that prompt. Kandev shall not send it
  again.
- **AC-AGENTS-ACP-PROMPT-CANCELLATION-003.2:** When a user stops an unsent
  prompt, the session shall show the turn as cancelled and accept the next prompt.
  It shall not wait for the cancel timeout or show an uncertain delivery.
- **AC-AGENTS-ACP-PROMPT-CANCELLATION-003.3:** When Stop and the handover of a
  prompt overlap, exactly one outcome shall apply: the prompt is never sent, or
  the agent receives the prompt and then the cancel.
- **AC-AGENTS-ACP-PROMPT-CANCELLATION-003.4:** When a late turn end arrives and no
  newer prompt is active, a turn that late output reopened shall end as cancelled.
  The session shall accept the next prompt, and delivery shall not be reported as
  blocked. The cancelled outcome shall not change.
- **AC-AGENTS-ACP-PROMPT-CANCELLATION-003.5:** When a late turn end arrives while
  a newer prompt is active, the newer prompt shall keep running and keep its own
  outcome.

## Out of scope

- Stopping an agent process that ignores a cancel, and frames it sends after the
  cleanup ([issue 5784](https://github.com/kdlbs/kandev/issues/5784)).
- Releasing a prompt that the agent ended normally before its output is read. Its
  completion stays ordered after that output.
- Tool card icons, layout, and copy.
