---
status: current
system: office
created: 2026-12-02
owners:
  - kandev
requirements:
  - REQ-OFFICE-AGENT-CHAT-001
  - REQ-OFFICE-AGENT-CHAT-002
---

# Persistent Office agent chat

Office owns conversation identity, agent selection, and wakeup policy. The task system supplies the execution and transcript primitives. The browser and future connectors address an Office conversation.

| Requirement               | Design sections                                           |
| ------------------------- | --------------------------------------------------------- |
| REQ-OFFICE-AGENT-CHAT-001 | Identity and history, Authorization, Chat view            |
| REQ-OFFICE-AGENT-CHAT-002 | Send and execution, Authorization, Chat view              |

## Identity and history

Create a small Office conversation record with a server-issued ID, workspace ID, agent profile ID, backing task ID, and creation time. Enforce uniqueness on the workspace and profile pair, and on the backing task. Opening a chat with no earlier messages returns an empty view. The first accepted send creates the durable backing in a transaction. Concurrent requests converge on the same row. The profile ID remains stable when its display name changes.

Use a projectless task with an explicit Office chat origin such as `office_agent_chat`. This retains the Office run lifecycle and the existing task comment and runtime reply bridge. The conversation owns the task for its lifetime, independent of the current run or session. Exclude its origin from ordinary task lists, searches, board counts, workflow picks, and shortcut task history before pagination. Use the existing coordinator and automation-origin exclusions as precedents. Chat tasks stay outside the normal workflow and task reassignment UX.

Read transcript pages from the existing comment store in stable order by creation time and message ID. Return bounded pages plus an older-page cursor. The browser receives a conversation ID, comment projections with their author IDs, and a display-safe delivery state. A retry control is available only to the message author. Older comments and any running delivery remain readable after Kandev restarts. Additive persistence creates no rows for existing cards during migration.

The [Office channel design](assistant.md#channel-task) already uses a long-lived task, task comments, and an Office reply path. Reuse those primitives. Existing channel provisioning couples an external connector to one task. Keep that contract for configured channels. Dedicated agent chat identity allows several future connectors to address one conversation. The [Kanban coordinator](../../coordinator/system-design/copilot.md#conversation-task) and plugin-managed conversations prove that execution can sit behind a dedicated surface. Their ownership and agent configuration remain in their systems.

## Authorization

Expose a narrow authenticated read and send surface under `/api/v1/office/workspaces/:wsId/agents/:id/chat`. Resolve the agent's workspace through `officeWorkspaceScopeMiddleware`, require `ScopeWorkspaceManage`, and resolve the target and actor on the server. Authorize before querying history, creating backing state, or attempting a run. Recheck on retries and workspace changes. A client supplies the text, a submission ID and an optional project in that workspace. Store the selected project with the message so a retry uses the same scope.

Enforce access on the backing task, its comments, sessions, and runs as well as on the chat route. Extend the shared scope checks for the chat origin before reuse of any existing read path. Include Office dashboard routes, workspace-visible agent summaries, and live notification projections in the access audit. Reauthorize private run subscribers on each broadcast and remove subscribers whose workspace access has ended. Direct links and ordinary task actions must honor the same scope. Bind each signed project chat run to its saved message and recipient. Resolve up to 500 of that employee's most recently updated unfinished assignments within the project, including blocked cards and cards in review and apply the existing runtime capability checks, including delegation. Before an agent queues task-targeted work, recheck the target's project, assignment and nonterminal state. The hidden conversation task holds the transcript and Office owns its lifecycle; ordinary task deletion must not remove it. Workspace cleanup removes the conversation mapping and its transcript.

For the first visual slice, reconcile through the authorized chat read endpoint while a reply is outstanding and after reconnect. Keep initial delivery independent of a new WebSocket subscription contract. Reuse existing server events only where they are already scoped to authorized recipients. If a chat-related task event would expose content through a workspace-wide subscription, keep the payload out of that feed.

Project chat access is stored separately from agent-editable settings. Resolve the persisted chat project and active run on every evidence read or delegated action. Permit evidence reads on the current runner's own assignments or across the selected project with an explicit grant. Delegation requires that grant and the live Assign tasks permission. Target the existing runner of a nonterminal, ordinary task. Keep task mutations and workflow decisions under their existing authorization rules.

## Send and execution

On send, check that the execution profile can return durable text before storing the message. Structured reply profiles use the existing saved-turn bridge. A terminal-only profile reports an unsupported state and creates no message or wakeup. Do not select another provider automatically. Persist one comment for the authenticated actor and submission ID, scoped to the conversation. Reuse the stored comment ID as the Office wakeup deduplication key. When the same actor repeats a submission with the same text, return the recorded outcome or retry missing admission. A changed payload for that key conflicts. Validate text length through the existing Office limit or the existing channel ingress bound where the comment path has no limit.

Use `SchedulerService.QueueRunCtx` with that comment ID, the authorized recipient, and the actual actor. Use the existing `task_comment` prompt/reply path where it supports the projectless backing task. Avoid the ordinary dashboard comment mutation that also triggers workflow and mention fan-out. Confirm the whole path with a mock Office agent before wiring the UI. Kandev's scheduler and configured routing still determine pause, budget, provider, and execution outcomes.

The narrow response distinguishes saved from queued. If the process stops after the comment write and before queue admission, refresh shows a saved message with a retry affordance. A retry or repeated request converges on the same wakeup if admission already succeeded. When a workspace pause stops a run before launch, include its outcome in the chat delivery projection and show it as paused. After the workspace resumes, retry the same stored message with an idempotency key tied to the unlaunched run. Do not retry other terminal runs through this path. Accepted runs follow normal Office recovery. Terminal failure stays visible and routes execution retries through the existing Office mechanism. Agent replies go through the runtime comment bridge with the correct author. The chat action does not start another run when a reply arrives.

## Chat view

Add a separate, named Chat action to the agent sidebar row in `components/app-sidebar/sections/agents-section.tsx` and register the `/office/agents/:id/chat` route with the Office route resolver. The name still opens the profile. Keep the error and Live controls independently focusable.

Show the agent name, chronological message stream, and a single composer. Store unsent text in browser session storage under the account and conversation. Restore it on return or reload. Clear it on successful submission and retain it on failure. If the execution profile cannot return a durable reply, show why and disable the composer. Reuse Kandev typography, Markdown rendering, and localized UI primitives. Keep the composer available at phone widths with a full-width route and back action. Show waiting, paused, failure, and retry beside the affected message. Poll only while a send is pending or a confirmed run is nonterminal, with a refresh after reconnect and when returning to the route. Stop old requests on route or workspace changes. Append a new reply without jumping users who are reading earlier messages. Use a polite announcement for new reply or delivery-state changes.

## Future channel binding

A future connector maps a verified external account and thread to the stable conversation. It resolves a Kandev principal with current workspace permission, translates a provider message ID to a stable submission key, and calls the same admission path. The destination mapping and platform delivery status belong to the connector. Replies reuse stored conversation messages. Credentials, webhooks, provider SDKs, and an outbound relay are outside this slice. Linking Slack later does not require migrating browser messages into another transcript.

Persist the outbound comment and its authenticated chat return address in one transaction. Match the Office comment-triggered worker run by owner, card and message identity. Recovery admits a handoff-completed run with a stable key after both runs terminate. If a workspace pause prevents launch, recovery uses the blocked run ID to admit one successor after the workspace resumes. Recheck project access before reading evidence or returning a result. The ordinary chat reply bridge delivers the new turn.
