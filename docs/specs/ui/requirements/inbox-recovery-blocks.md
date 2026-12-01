---
status: active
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
  shall list every current open recovery block for the requested workspace.
  Each row shall include the block ID, task ID and title, session ID and state,
  reason, consumer reference when present, and creation and update timestamps.
  The response shall include `count` and set `truncated` when another row exists
  beyond the page.
- **AC-UI-INBOX-RECOVERY-BLOCKS-001.2:** A listed block shall belong to the
  session's current queue incarnation and newest committed harness generation.
  The list shall match the open blocks projected on each task chat card. It
  shall include matching blocks for archived tasks and sessions in any state,
  including failed, completed, and cancelled sessions.
- **AC-UI-INBOX-RECOVERY-BLOCKS-001.3:** The read shall require a non-empty
  `workspace_id` and authorize it with `workspace.read`. It shall use a
  10-second read timeout. An absent `limit` shall use 50. A positive integer
  `limit` above 200 shall use 200; a non-integer, zero, or negative value shall
  return 400. A malformed `cursor` shall return 400 before the store read.
- **AC-UI-INBOX-RECOVERY-BLOCKS-001.4:** The optional opaque `cursor` shall
  identify the last returned row by creation time and block ID. Rows shall be
  ordered by creation time and then block ID, both ascending. When another row
  exists, the response shall include `next_cursor` for the last returned row;
  otherwise it shall omit `next_cursor`.
- **AC-UI-INBOX-RECOVERY-BLOCKS-001.5:** A store that cannot list recovery
  blocks shall answer 501. The read shall never change a block.

## Out of scope

- Deciding a block from the Inbox; the chat card remains the only decision path.
- A web surface for the list.
