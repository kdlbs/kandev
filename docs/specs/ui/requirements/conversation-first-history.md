---
status: draft
system: ui
created: 2026-12-23
owners:
  - kandev
---

# Conversation-first history requirements

## Overview

Opening a running conversation should cost the reader one visible row for a
collapsed run of tools, whether it contains three operations or three hundred.
UI owns the shared native Task Chat and Quick Chat transcript projection, not
the underlying session records. A run is a contiguous group under the existing
[compact activity rules](compact-chat-activity.md), not an entire turn.

## Requirements

### REQ-UI-CONVERSATION-FIRST-001: Stable conversation entry and inspection

#### Acceptance criteria

- **AC-UI-CONVERSATION-FIRST-001.1:** A timeline reader shall receive complete
  collapsed summaries in conversation order, without member lists, member IDs
  proportional to run length, or tool bodies. Paging shall not split a run or
  combine separate runs across prose, independent work or turn boundaries.
  Replacements shall not inflate operation counts. Existing raw consumers
  shall retain their previous history and ordering.
- **AC-UI-CONVERSATION-FIRST-001.2:** An authorized reader shall be able to
  page just one group's operations and locate an original message within it.
  Paging shall continue across live appends and status changes. Structural
  changes shall not mix incompatible pages or lose a surviving selected member.
  Unavailable or unrelated targets shall not disclose another session's data.
- **AC-UI-CONVERSATION-FIRST-001.3:** On reload or switch on desktop and phone,
  the first visible conversation shall show its intended latest, saved, unread
  or explicit target, never a succession of older fragments.
- **AC-UI-CONVERSATION-FIRST-001.4:** During live activity, reconnect and
  settlement, the summary shall reflect the latest action, distinct count and
  outcome without duplicate groups or lost prose. During continuous healthy
  delivery, updates shall be visible within one second of receipt.
- **AC-UI-CONVERSATION-FIRST-001.5:** On either viewport, expanding by keyboard
  or touch shall load the selected history inline, support more operations
  and local retry, and leave output closed until requested. Collapse or task
  change shall prevent stale results from reopening or replacing content.
- **AC-UI-CONVERSATION-FIRST-001.6:** While a reading anchor or followed
  bottom remains reachable, passive history changes, including prepends and
  settlement, shall keep it within one CSS pixel of its original screen
  position on every painted frame until reader input, navigation or resize.
  A paused reader shall not be pulled to the latest message.
- **AC-UI-CONVERSATION-FIRST-001.7:** Opening, refreshing or switching a
  compact conversation shall not request closed members or automatically
  drain raw history, even when the newest run fills many raw pages.
- **AC-UI-CONVERSATION-FIRST-001.8:** Without usable history, entry shall show
  loading then content, confirmed empty or retry. A failed refresh shall
  retain usable same-session content and indicate the failure.
- **AC-UI-CONVERSATION-FIRST-001.9:** Search, links and unread navigation
  shall reveal the original member through any enclosing disclosures or show
  unavailability, without downloading unrelated groups. Jump to start shall
  reach the first prompt rather than a partial page boundary.
- **AC-UI-CONVERSATION-FIRST-001.10:** A closed subagent shall show its
  identity, child count, status and latest known safe child action. Inspection
  shall expose its own children in order, including nested subagents, without
  duplicating them at the top level.
- **AC-UI-CONVERSATION-FIRST-001.11:** A partial turn or one containing
  protected work shall remain unfolded. Once complete, summaries shall
  preserve [completed-turn eligibility](compact-chat-activity.md#req-ui-compact-activity-005-completed-turn-summary)
  without opening the underlying operations.
- **AC-UI-CONVERSATION-FIRST-001.12:** Pending permissions and clarifications
  shall remain actionable exactly once outside closed groups, including
  when unrelated live activity arrives before history or after reconnect.
- **AC-UI-CONVERSATION-FIRST-001.13:** Composer recall and reverse search
  shall retain prior prompts, original duplicate semantics, draft and focus.
  Session and subtask dialogs shall retain the initial prompt, and suggestions
  shall remain scoped to the correct turn without loading tool history.
- **AC-UI-CONVERSATION-FIRST-001.14:** With only summaries loaded, todo,
  setup, recovery and agent status surfaces shall reflect the same current
  progress and outcomes as with their underlying history available.

## Out of scope

No changes to agent execution, message retention, tool permissions, plugin
history, noncompact presentation, or shell polling. Existing
[scroll ownership](transcript-auto-scroll.md) and [upward text batching](task-prompt-transcript-visibility.md)
remain in force; entering a session is not an upward reader gesture.
