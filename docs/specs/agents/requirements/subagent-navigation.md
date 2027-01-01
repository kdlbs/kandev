---
status: active
system: agents
created: 2026-12-30
owners:
  - kandev
---

# Subagent Navigation Requirements

## Overview

An agent can start other agents. Today their work looks like another tool call
in the middle of the chat, so users lose track of what is running and must
scroll back to read it. Users need to see running agents above the composer,
open one agent's messages in its own tab, and keep a list of agents beside the
chat. This applies to every connected agent that reports subagents.

## Terms

- **Agent:** A subagent started by the session's main agent or by another subagent.
- **Background job:** Any other [background workload](background-work.md),
  such as a shell or monitor. An agent is never also a background job.
- **Recent:** Finished after the latest user message in the session.
- **Details:** At least one child message, a prompt or a result that Kandev holds.

## Requirements

### REQ-AGENTS-SUBAGENT-NAVIGATION-001: Combined activity chip

**Intent:** As a user, I want one place above the composer that says what is
running, so that I do not have to search the chat.

#### Acceptance criteria

- **AC-AGENTS-SUBAGENT-NAVIGATION-001.1:** While agents or background jobs run, one chip above the composer shall show the running agent count and the running background job count as separate segments, for example "2 agents · 2 background". A segment with a zero count shall be absent. Foreground and background agents both count, and so does an agent that waits for the user.
- **AC-AGENTS-SUBAGENT-NAVIGATION-001.3:** Activating the chip shall open one summary with an Agents section and a Background jobs section. Agents shall list running agents first, then recent ones, each with its state, title, latest known step or result, and elapsed time. A section without entries shall be absent.
- **AC-AGENTS-SUBAGENT-NAVIGATION-001.4:** Choosing an agent shall open its details. Each section shall offer an action that opens its full list. Background job rows, controls and command-wait text shall keep their existing behavior.
- **AC-AGENTS-SUBAGENT-NAVIGATION-001.5:** On a phone or coarse pointer the summary shall be a bottom drawer with a visible Close control, one vertical scroll owner, safe-area clearance and targets at least 44 CSS pixels high. Dismissal shall return focus to the chip, or to the composer when the chip is gone.
- **AC-AGENTS-SUBAGENT-NAVIGATION-001.6:** The chip shall not count or announce a failed agent or background job, because the main agent normally handles it. The chip shall be absent when nothing runs and no command wait is present. The failure shall remain visible in the agent's chat row, the Agents list or background job history. Indicators for a failed session, a pending permission or a pending question shall not change.
- **AC-AGENTS-SUBAGENT-NAVIGATION-001.7:** While the session holds a command wait with no live work, the chip shall state the wait's result, for example "1 failed", and the summary shall list the finished work that Kandev holds. Unconfirmed work shall take precedence over a failed result. The result shall clear with the wait.

Retired ID: `AC-AGENTS-SUBAGENT-NAVIGATION-001.2` (failed count), replaced by
`AC-AGENTS-SUBAGENT-NAVIGATION-001.6`.

### REQ-AGENTS-SUBAGENT-NAVIGATION-002: One-line chat row

**Intent:** The chat shows that an agent was started without giving it more space than its importance in the conversation.

#### Acceptance criteria

- **AC-AGENTS-SUBAGENT-NAVIGATION-002.1:** Each agent shall occupy one line at its launch position with its state, title, latest known step while running or first result line when finished, elapsed time, and an Open action. Long text shall truncate without hiding the state or the Open action.
- **AC-AGENTS-SUBAGENT-NAVIGATION-002.2:** Activating the row by pointer, touch or keyboard shall open the agent's details. The row shall not expand in place. When Kandev holds no details, the row shall show its state without an Open action.
- **AC-AGENTS-SUBAGENT-NAVIGATION-002.3:** A pending permission or question from an agent shall remain visible and actionable in the chat, directly below that agent's row, until it is settled. The agent shall be shown as waiting for the user meanwhile. A nested agent's request shall appear below the outermost agent's row.
- **AC-AGENTS-SUBAGENT-NAVIGATION-002.4:** Updates to a row shall not change its height or move the reading position. Navigation to a message owned by an agent shall lead to that agent's row.

### REQ-AGENTS-SUBAGENT-NAVIGATION-003: Agent details

**Intent:** As a user, I want to read one agent's work on its own, so that it is not mixed with the main conversation.

#### Acceptance criteria

- **AC-AGENTS-SUBAGENT-NAVIGATION-003.1:** On desktop, opening an agent shall add a tab beside the chat, or focus that agent's existing tab. The tab shall show the agent's state, title and reported metadata, then its prompt, messages and result in chronological order. Closing the tab shall not stop the agent.
- **AC-AGENTS-SUBAGENT-NAVIGATION-003.2:** New messages shall appear while the agent runs. The view shall follow them only while the reader is at the end. Older messages shall load on demand, including for an agent whose launch is outside the loaded chat history.
- **AC-AGENTS-SUBAGENT-NAVIGATION-003.3:** Details shall offer an action that shows the launch position in the chat. A Stop action shall appear only while the agent runs and its provider supports stopping it.
- **AC-AGENTS-SUBAGENT-NAVIGATION-003.4:** On a phone or coarse-pointer tablet layout, details shall use the full height with a visible Back control that returns to the originating view. An agent started by another agent shall open from its parent's messages in the same way.
- **AC-AGENTS-SUBAGENT-NAVIGATION-003.5:** Loading, disconnected and failed states shall be distinguishable without color. A failed load shall keep the messages already shown and offer Retry. A restored tab whose agent no longer exists shall say so.

### REQ-AGENTS-SUBAGENT-NAVIGATION-004: Agents panel

**Intent:** Users who run several agents can keep them in view beside the chat.

#### Acceptance criteria

- **AC-AGENTS-SUBAGENT-NAVIGATION-004.1:** On desktop, when the active session has a running agent, an Agents tab shall appear in the right panel without taking focus or changing the selected tab. It shall not appear automatically while the right panel is hidden or absent, a panel is maximized, or the layout is being restored.
- **AC-AGENTS-SUBAGENT-NAVIGATION-004.2:** The panel shall list the active session's agents with running agents first and then newest first. Agents started by another agent shall be shown under it. Choosing one shall open its details.
- **AC-AGENTS-SUBAGENT-NAVIGATION-004.3:** The tab shall remain after agents finish so that results stay readable. After the user closes it, it shall not reappear automatically for that session. The chip's Agents list action and the add-panel menu shall reopen it.
- **AC-AGENTS-SUBAGENT-NAVIGATION-004.4:** Switching to a session without agents shall remove a tab that appeared automatically. A tab that the user opened shall remain with an empty state.
- **AC-AGENTS-SUBAGENT-NAVIGATION-004.5:** Phone layouts shall provide the same list from the chip and the Views menu instead of a side panel.

### REQ-AGENTS-SUBAGENT-NAVIGATION-005: Provider coverage and truthful state

**Intent:** The same views work for every provider and never claim more than the provider reported.

#### Acceptance criteria

- **AC-AGENTS-SUBAGENT-NAVIGATION-005.1:** Every subagent that a connected provider identifies shall appear once in the chat, chip and panel with the same state in each, whether it reports through ACP v1, ACP v2 or a supported provider extension.
- **AC-AGENTS-SUBAGENT-NAVIGATION-005.2:** Missing model, usage, step, result or messages shall be omitted without a placeholder value. Details shall state when a provider shares no messages.
- **AC-AGENTS-SUBAGENT-NAVIGATION-005.3:** Kandev shall show an agent as completed, failed or stopped only when that outcome was reported. If the main agent ends without an outcome for a subagent, the state shall be unknown. If the provider confirmed only a detached launch, the state shall be started. Neither shall count as running.
- **AC-AGENTS-SUBAGENT-NAVIGATION-005.4:** Reload, reconnect and session resume shall restore the same agents, states and available messages without duplicates.
- **AC-AGENTS-SUBAGENT-NAVIGATION-005.5:** Messages from an agent shall never appear as text of the main conversation. Support for a new provider shall rely on recorded wire evidence, and other providers shall keep their current behavior.
- **AC-AGENTS-SUBAGENT-NAVIGATION-005.6:** Labels, counts, states and accessible names shall use all supported locales with correct pluralization.

## Exclusions and related contracts

- Sending messages to a subagent, and promoting a subagent to a Kandev task.
- Board and thread subagent counts, which keep their existing contracts.
- A preference that turns the Agents panel off.
- New token accounting. Existing reported usage is displayed when present.

[Background work](background-work.md) owns background jobs.
[Subagent observability](../../ui/requirements/subagent-observability.md) owns
result capture. [Compact chat activity](../../ui/requirements/compact-chat-activity.md)
owns the surrounding transcript behavior.

## System design

[Subagent navigation](../system-design/subagent-navigation.md)
