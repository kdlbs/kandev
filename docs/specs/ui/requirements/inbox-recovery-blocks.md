---
status: draft
system: ui
created: 2026-12-01
owners:
  - kandev
---

# Inbox Recovery Blocks Requirements

## Overview

A session recovery block that waits on an operator decision is shown only on its
task's chat card. Someone watching many tasks, or a script doing it for them,
has no single read that finds the blocked sessions. This adds a read-only list
next to the other Needs-you Inbox reads. The decision itself stays on the chat
card.

## Requirements

### REQ-UI-INBOX-RECOVERY-BLOCKS-001: List open recovery blocks for a workspace

**Intent:** An operator can find every session waiting on a recovery decision in
a workspace without opening each task.

#### Acceptance criteria

- **AC-UI-INBOX-RECOVERY-BLOCKS-001.1:** `GET /api/v1/clarification-inbox/recovery-blocks`
  shall list the open recovery blocks of the requested workspace, each with its
  block, task and title, session and state, reason, consumer reference, and
  timestamps, and shall report `truncated` when more exist than the page holds.
- **AC-UI-INBOX-RECOVERY-BLOCKS-001.2:** Only blocks of each session's current
  incarnation and generation shall be listed, matching what the chat card shows.
- **AC-UI-INBOX-RECOVERY-BLOCKS-001.3:** The read shall use the same workspace
  read authorization, query parsing, and timeout as the other Inbox reads.
- **AC-UI-INBOX-RECOVERY-BLOCKS-001.4:** A store that cannot list recovery
  blocks shall answer 501. The read shall never change a block.

## Out of scope

- Deciding a block from the Inbox; the chat card remains the only decision path.
- A web surface for the list.
