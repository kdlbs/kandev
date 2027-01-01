---
status: current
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

Resolve activity for the latest comment with a linked claimed run in simple
chat. Reuse the authorized run detail and `run.subscribe` paths for that run ID.
Office can claim work on a different task from the source comment. The
subscription stays available if the detail request fails, and the disclosure
offers a retry for the details. The same session can serve several runs, so session
state and transcript activity alone cannot identify the comment's invocation.
Register the live listener before sending `run.subscribe`. Fetch the run detail
snapshot after the matching successful subscription response. Repeat this after
each reconnect because the gateway does not replay events. Merge the snapshot
with events already received by the listener. Clean up the subscription when
that row settles, changes, or unmounts. Reuse the current reconnect and
deduplication machinery where it already covers the same contract. Do not fetch
a run for each historical comment.

Use the linked run status from the comment projection as the lifecycle
authority. Live events provide activity evidence. An error event can be a
diagnostic before recovery requeues the same run, so it does not by itself mark
the row failed. For turn activity, carry the producer's run ID, run-session ID,
attempt, and acting agent identity to the Office event subscriber. Append a
turn step only when these fields identify the currently claimed run and its
latest reserved session. Keep the comment bridge independent so a delayed turn
can still appear in chat without being assigned to a different run.

## Presentation

A claim starts the neutral **Waiting for agent activity** state. An agent
action or a recorded turn step can establish **Running**.
The age refers to the latest relevant server event, never to elapsed time
since the user sent the message. Use the latest claim initialization as the
activity boundary so an earlier attempt cannot make a requeued claim look
active. Session initialization and routing events may describe startup in
details. They do not prove execution. Questions and permissions remain in the
session view. A quiet or disconnected run keeps the last observed timestamp.
For unconfirmed or disconnected updates, describe the last observation as
historical. Terminal state from the run takes precedence over stale session
data. The active indicator follows the run through intermediate replies.

Use the existing comment-row position and disclosure primitive. Render at most
three recent milestones using an allowlist of event types and localized labels.
Show the session or run link only if its identity is known. Existing session
permissions and tool actions stay in their current UI. Use one announcement for
meaningful status changes and no recurring announcement for relative time.

The design adds no scheduler behavior, authoritative timeout, or new write
path. Missing signals fall back to what the comment's own run can prove.
