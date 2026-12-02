---
status: draft
system: office
requirements:
  - REQ-OFFICE-CHAT-ACTIVITY-001
---

# Office chat run activity

## Read path

The Office comment response already pairs a comment with its exact `runId`,
`runStatus`, and `runError`. Keep that projection as the lifecycle authority.
Use the existing batched comment lookup to include the linked run's owning
agent ID if the existing detail lookup needs it. The current task assignee
can change and is not the historical run owner.

Resolve activity for the newest unresolved claimed comment displayed in simple
chat. Reuse the authorized run detail and `run.subscribe` paths for that run ID.
Use run-scoped events. The same session can serve several runs, so session
state and transcript activity alone cannot identify the comment's invocation.
Clean up the subscription when that row settles, changes, or unmounts. Reuse
the current reconnect and deduplication machinery where it already covers the
same contract. Do not fetch a run for each historical comment.

## Presentation

A claim starts the neutral **Waiting for agent activity** state. An agent
action or a recorded turn step can establish **Running**.
The age refers to the latest relevant server event, never to elapsed time
since the user sent the message. Session initialization and routing events
may describe startup in details. They do not prove execution. Questions and
permissions remain in the session view. A quiet run keeps the last observed
timestamp.
For unconfirmed or disconnected updates, describe the last observation as
historical. Terminal state from the run takes precedence over stale session
data. When the comment gets its reply, hide the active indicator.

Use the existing comment-row position and disclosure primitive. Render at most
three recent milestones using an allowlist of event types and localized labels.
Show the session or run link only if its identity is known. Existing session
permissions and tool actions stay in their current UI. Use one announcement for
meaningful status changes and no recurring announcement for relative time.

The design adds no scheduler behavior, authoritative timeout, or new write
path. Missing signals fall back to what the comment's own run can prove.
