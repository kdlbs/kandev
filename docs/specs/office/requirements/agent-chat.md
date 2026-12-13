---
status: active
system: office
created: 2026-12-02
owners:
  - kandev
---

# Persistent Office agent chat

An Office workspace manager can talk to an agent from the Agents sidebar, return to that chat later, and follow the outcome of each message.

## Requirements

### REQ-OFFICE-AGENT-CHAT-001: Reopen an agent conversation

- **AC-OFFICE-AGENT-CHAT-001.1:** Open Chat from an agent in the active Office workspace. Reopen or reload the route to see the same conversation and history. Viewing the chat shall leave the agent idle.
- **AC-OFFICE-AGENT-CHAT-001.2:** The conversation shall stay out of task boards, ordinary task search, delivery counts, and workspace-visible agent summaries. The agent's profile, error details, and run navigation shall stay available.
- **AC-OFFICE-AGENT-CHAT-001.3:** Only a manager of the agent's Office workspace may read or send in its chat. Removing access shall also close access to the transcript through direct links and established live subscriptions.
- **AC-OFFICE-AGENT-CHAT-001.4:** On desktop and phone, the Office top bar shall show an `Agents` link to `/office/agents`, and the agent name shall link to that agent's profile. Keyboard users shall be able to open, read, and send without losing focus behind the composer.
- **AC-OFFICE-AGENT-CHAT-001.5:** Each user message shall identify its author. Only the original author shall receive a retry action for that message.

### REQ-OFFICE-AGENT-CHAT-002: Send and follow a message

- **AC-OFFICE-AGENT-CHAT-002.1:** An explicit send shall address the selected agent through Office. Repeating the same submission shall produce one user message and at most one wakeup for that message.
- **AC-OFFICE-AGENT-CHAT-002.2:** Chat shall show the reply or a clear delivery state, including when a pause, disabled agent, or launch failure blocks a reply. A run stopped by a workspace pause before launch shall appear as paused, not completed, and the original message shall be retryable after the workspace resumes. A failed submission shall retain the text and show how to retry when eligible.
- **AC-OFFICE-AGENT-CHAT-002.3:** Reloading, navigating away, or restarting Kandev shall preserve recorded messages and their last known delivery state. A later successful retry shall use the already recorded message.
- **AC-OFFICE-AGENT-CHAT-002.4:** Actions requested in chat use the recipient's existing Office permissions and current assignments within the selected project. Recheck the target task's project and assignment before enqueueing delegated work.
- **AC-OFFICE-AGENT-CHAT-002.5:** Returning to a chat or reloading it in the same browser tab shall restore its unsent draft. Drafts are scoped to the current account and conversation. Sending successfully clears the draft.
- **AC-OFFICE-AGENT-CHAT-002.6:** Authorized delegation shall record the requesting agent as the caller.
- **AC-OFFICE-AGENT-CHAT-002.7:** A reply can link to the task affected by an allowed action.
- **AC-OFFICE-AGENT-CHAT-002.8:** The agent shall report a denied action as a blocker in the conversation.
- **AC-OFFICE-AGENT-CHAT-002.9:** A profile that cannot return a durable text reply shall show chat as unsupported. The server shall reject sends before it stores a message or queues a wakeup. Chat shall not select another provider as a fallback.
- **AC-OFFICE-AGENT-CHAT-002.10:** A workspace manager may grant or revoke an employee access to a project for chat. Read access covers ordinary tasks in the selected project, including completed tasks. Without a grant, a chat can read evidence on its own assignments.
- **AC-OFFICE-AGENT-CHAT-002.11:** With project chat access and Assign tasks, the employee may route an unfinished card to its current runner. Execution uses the assignee's ordinary permissions and scheduler admission.
- **AC-OFFICE-AGENT-CHAT-002.12:** A project-authorized agent that sends a task message to another card’s current runner can finish its chat turn. After both runs finish, Office must wake that agent once to report the result in the originating conversation, including when the card remains open. A different worker, card or ordinary comment cannot satisfy the handoff.

## First release

One conversation per Office agent per workspace, shared by that workspace's authorized managers. Existing task conversations remain available at their existing links. Connecting a messaging service, importing card history, changing delegation policy, and group chat are follow-up work.

[System design](../system-design/agent-chat.md) · [Issue #5655](https://github.com/kdlbs/kandev/issues/5655)
