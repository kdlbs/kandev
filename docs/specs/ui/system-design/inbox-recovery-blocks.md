---
status: current
system: ui
requirements:
  - REQ-UI-INBOX-RECOVERY-BLOCKS-001
---

# Inbox recovery blocks system design

The [Inbox recovery blocks requirement](../requirements/inbox-recovery-blocks.md)
defines a workspace read for operators and scripts. The route is available when
the Needs-you Inbox feature flag is enabled.

## Request and response

The clarification handler registers
`GET /api/v1/clarification-inbox/recovery-blocks`. It reuses the Inbox query
parser and applies the shared read timeout to workspace authorization and the
repository query. It requires `workspace.read` for the requested workspace.
If the store does not support the recovery block read, the handler returns 501.

The handler maps each row to the Inbox response. The repository reads one extra
row to detect another page. The handler sets `truncated` and encodes the last
returned row's creation time and block ID as `next_cursor` when more rows exist.
On the next request, the query selects rows after that pair. The block ID
provides a stable order when blocks have the same creation time.

## State and ownership

The task repository owns the durable state in `session_recovery_blocks`.
The workspace query joins blocks to their sessions and tasks. A block qualifies
when it is open and matches the session's current queue incarnation and newest
committed harness generation. The session ID is the fallback for an empty queue
incarnation. Task archival and session state do not affect block eligibility.

The workspace endpoint only reads state. The task chat card uses the same
eligibility rules for its session projection and sends recovery decisions
through the existing session recovery service.

## Requirement mapping

| Criteria | Design |
|---|---|
| AC-UI-INBOX-RECOVERY-BLOCKS-001.1, AC-UI-INBOX-RECOVERY-BLOCKS-001.3, AC-UI-INBOX-RECOVERY-BLOCKS-001.4 | [Request and response](#request-and-response) |
| AC-UI-INBOX-RECOVERY-BLOCKS-001.2 | [State and ownership](#state-and-ownership) |
| AC-UI-INBOX-RECOVERY-BLOCKS-001.5 | [Request and response](#request-and-response), [State and ownership](#state-and-ownership) |
