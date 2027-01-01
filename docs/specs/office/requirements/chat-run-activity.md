---
status: active
system: office
created: 2026-12-02
owners:
  - kandev
---

# Office chat run activity

## Requirements

### REQ-OFFICE-CHAT-ACTIVITY-001: Understand the state of a sent message

The person who sent an Office chat message can see whether the linked run is
queued, awaiting observable activity, running, or failed.

- **AC-OFFICE-CHAT-ACTIVITY-001.1:** The row uses the run linked to the message.
  A scheduler claim alone shall not indicate that the agent is running.
  Only activity from the linked run shall update the row, including when that
  run works on another task.
- **AC-OFFICE-CHAT-ACTIVITY-001.2:** Observed activity shows its time. Details
  start closed and show a small set of recent, human-readable milestones. Quiet
  time shall not be presented as a failure. Loss of live updates is distinguishable
  from observed activity. Existing reply, cancellation, and failure handling remain
  available.
- **AC-OFFICE-CHAT-ACTIVITY-001.3:** The disclosure works with keyboard and touch,
  uses localized labels, and fits the phone chat width. It shall not display raw
  command arguments, provider payloads, or private reasoning.

Automatic recovery, execution retries, and scheduling are separate from this change.

[System design](../system-design/chat-run-activity.md)
