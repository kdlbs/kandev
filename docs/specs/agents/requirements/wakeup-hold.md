---
status: active
system: agents
created: 2026-12-24
owners:
  - kandev
---

# Wakeup hold after Stop

## Overview

Agents can start a turn by themselves when background work finishes. After a
user selects Stop, that turn is unwanted. This contract keeps a stopped session
idle for every managed agent, including agents whose background work Kandev
cannot detect. Agents owns it because it governs agent execution, not one
provider or one view.

## Terms

- **Wakeup:** a turn that the agent or its scheduler starts without a prompt
  accepted by Kandev.
- **Hold:** the session state in which wakeups are not allowed.
- **Blocked wakeup:** a wakeup that Kandev stopped because of a hold.

## Requirements

### REQ-AGENTS-WAKEUP-HOLD-001: Hold after Stop

**Intent:** Stop means that the agent stays stopped until the user continues.

- **AC-AGENTS-WAKEUP-HOLD-001.1:** When a user successfully stops a running turn in a managed session, the system shall hold that session for any agent, whether or not background work was detected.
- **AC-AGENTS-WAKEUP-HOLD-001.2:** While a session is held, a background result or scheduled prompt shall not produce a turn, a workflow transition or a completion notification. Running jobs shall continue, and their state and results shall still be recorded.
- **AC-AGENTS-WAKEUP-HOLD-001.3:** When Kandev accepts a new prompt for the session, or the user selects Allow wakeups, the hold shall end. A new user message that Kandev queues while Auto-run is ON shall also end the hold that existed when the message arrived. Turning queue Auto-run ON shall also end the existing hold, even when the session cannot dispatch yet. An unattended queue drain shall not end it. A rejected prompt shall leave it in place.
- **AC-AGENTS-WAKEUP-HOLD-001.4:** The hold shall survive page reload, backend restart, runtime reconnection and idle suspension. Agent output retained during a disconnection shall not end it.
- **AC-AGENTS-WAKEUP-HOLD-001.5:** Natural completion, Send Now, internal interruptions and Stop on an idle session shall not create a hold. A hold shall not affect another session.
- **AC-AGENTS-WAKEUP-HOLD-001.6:** Late output from the stopped turn, and output attributed to a subagent that is still running, shall update history only. It shall not count as a wakeup.
- **AC-AGENTS-WAKEUP-HOLD-001.7:** When Stop fails, the system shall report the failure and shall not show the session as held.

### REQ-AGENTS-WAKEUP-HOLD-002: Blocked wakeups

**Intent:** Stop an unwanted wakeup, explain it and let the user continue.

- **AC-AGENTS-WAKEUP-HOLD-002.1:** When a held agent starts a wakeup, the system shall stop the agent process, keep the session idle and record one blocked wakeup.
- **AC-AGENTS-WAKEUP-HOLD-002.2:** When a prompt follows a blocked wakeup, the system shall resume the same agent conversation and deliver that prompt once.
- **AC-AGENTS-WAKEUP-HOLD-002.3:** After a blocked wakeup, the session shall show a neutral stopped-agent notice with expandable details. The details shall name the latest job that finished after Stop, or state that the cause is unknown. If the agent had already started a tool call, the alert shall name it, because its effects can remain.
- **AC-AGENTS-WAKEUP-HOLD-002.4:** When the user selects Resume agent, the system shall send one visible message that tells the agent what finished, and shall end the hold. Repeated selection shall not send a second message.
- **AC-AGENTS-WAKEUP-HOLD-002.5:** When the agent process cannot be confirmed as stopped, the system shall end the hold, show the agent as running with its output, state that the wakeup was not blocked and keep Stop available.
- **AC-AGENTS-WAKEUP-HOLD-002.6:** When the agent cannot resume a conversation, the alert shall state that the next message starts a new agent conversation. The Kandev transcript shall remain.

### REQ-AGENTS-WAKEUP-HOLD-003: Commands that survive Stop

**Intent:** Let the user see and end commands that Stop left running.

- **AC-AGENTS-WAKEUP-HOLD-003.1:** While a session is held, the background work view shall include running commands from the stopped turn that the agent did not report, when the runtime can identify them. When the runtime cannot inspect processes, the view shall say so and shall not claim that nothing is running.
- **AC-AGENTS-WAKEUP-HOLD-003.2:** When an authorized user selects Stop command, the system shall end only that command and its child processes. The agent, sibling commands, other sessions and the hold shall remain, and the exit shall not wake the agent.
- **AC-AGENTS-WAKEUP-HOLD-003.3:** Stop command shall be offered only for a command whose process ownership is verified, and ownership shall be verified again before the command is ended. The agent, its helpers and its MCP servers shall never be offered. An ambiguous match shall offer no control.
- **AC-AGENTS-WAKEUP-HOLD-003.4:** The system shall report a command as stopped only after its processes have exited. Otherwise it shall report uncertainty and allow a retry.

### REQ-AGENTS-WAKEUP-HOLD-004: Hold presentation

**Intent:** Make the hold clear without interrupting the conversation.

- **AC-AGENTS-WAKEUP-HOLD-004.1:** On desktop and phone, the composer status row shall show one Wakeups paused control only while the session is held after Stop and its background job count shows at least one running job. The control shall appear with the size and style of its neighboring status items. Opening it shall offer Allow wakeups. It shall look the same for every agent.
- **AC-AGENTS-WAKEUP-HOLD-004.2:** The explanation shall appear beside Allow wakeups when the control is opened by pointer, keyboard or touch. It shall say that jobs keep running and that a new message continues the agent.
- **AC-AGENTS-WAKEUP-HOLD-004.3:** A blocked-wakeup notice shall appear even with zero running jobs, take precedence over the paused control, be announced politely to assistive technology and offer Resume agent. It shall remain after reload until dismissed or the hold ends.
- **AC-AGENTS-WAKEUP-HOLD-004.4:** Hold changes shall preserve the draft and composer focus. On desktop, focus shall move to the composer when the hold ends while the control is open. When the last running job disappears in the active desktop session, focus shall return to the composer only if the paused control or its popover owned focus. Hiding a panel or switching sessions shall leave focus alone. Closing the control on touch devices shall not summon the keyboard. A pending or failed action shall keep the last confirmed state and allow a retry.
- **AC-AGENTS-WAKEUP-HOLD-004.5:** Desktop and phone shall offer the same actions. Phone targets shall be at least 44px. Copy shall use all supported locales.
- **AC-AGENTS-WAKEUP-HOLD-004.6:** When no running job is known, including after reload, the paused control shall be absent. When the last running job leaves the count, the control and any open explanation shall disappear without a refresh. This shall preserve the draft and the hold. A later running job in the same held session shall restore the control with its explanation closed.

- **AC-AGENTS-WAKEUP-HOLD-004.7:** The blocked notice shall use a compact neutral banner explaining that the agent remains stopped and cannot continue automatically. It shall occupy a dedicated full-width row above the composer status actions; loading or changing background counts and page reload shall not move it beside the background chip. Details shall preserve known job, unknown cause, scheduled wakeup, started tool and conversation-resume information without claiming a correlated job caused the wakeup.
- **AC-AGENTS-WAKEUP-HOLD-004.8:** Close shall dismiss only the current blocked incident in the current browser and survive reload when browser storage is available. It shall not release the hold, resume the agent, send a prompt or stop jobs. Another session or a new hold shall show its own notice. With storage unavailable, dismissal shall work for the mounted view without preventing resume.
- **AC-AGENTS-WAKEUP-HOLD-004.9:** After dismissal, a compact stopped-agent control shall keep Details and Resume accessible even with zero jobs. Dismissal shall preserve the draft and hand keyboard focus to that control without opening the phone keyboard. Pending resume shall prevent dismissal; failures and uncertain outcomes shall remain visible with retry controls.

## Exclusions

- Terminal passthrough sessions, where the user controls the agent directly.
- A guarantee that a blocked wakeup ran no tool. Without provider support,
  Kandev sees a wakeup only when its first output arrives.
- A guarantee that jobs survive a blocked wakeup. Stopping an agent process can
  also end its jobs.
- Automatic termination of background commands on Stop.
- A setting that disables the hold.

## Related contracts

- [Design](../system-design/wakeup-hold.md)
- [Agent background work](background-work.md) owns job identity, views and controls.
- [Turn settlement](../../tasks/requirements/session-turn-settlement.md) owns
  confirmed interruption of agent-started turns.
- [Copilot background events](copilot-background-events.md)
