---
status: draft
system: tasks
created: 2026-12-30
requirements:
  - REQ-TASKS-RETAINED-DETAIL-STORAGE-001
  - REQ-TASKS-RETAINED-DETAIL-STORAGE-002
---

# Retained detail storage system design

The [storage decision](../../../decisions/2026-12-30-compress-quiet-task-detail.md)
records the format and downgrade choices.

## REQ-TASKS-RETAINED-DETAIL-STORAGE-001: Compressed history of quiet tasks

### Command output

Reuse `task_message_payloads`, its gzip format, its 4 KiB threshold and
`RehydrateMessagePayload`. Current and previous releases already read it.
Two older shapes move into it: inline `stdout` and `stderr` in message metadata,
and finished incremental output in `task_message_shell_output_chunks`.

One transaction per message rereads the row, writes the payload, stores the
projected metadata with its digest and size, and deletes the chunks. For an
incremental row it also removes `shell_output_storage`. The update keeps
`updated_at` and requires the metadata that was read, so a concurrent change
wins. Verify the decompressed bytes and digest before the commit. Skip a row
with a removal marker, a nonterminal tool status or a baseline error.

The metadata change advances the conversation source revision. Plugins then
refetch the session once. The projected message that they receive is the same.

### Saved diffs

Add the nullable column `files_packed` to `task_session_git_snapshots` through
`runMigrations`, and to the shadow table in the environment migration. It holds
the gzip of the original `files` JSON, prefixed by its SHA-256 digest and size.
`files` keeps the same object without each file's `diff` text. SQL that reads
paths, line counts or an empty-state check keeps working.

`scanGitSnapshot` is the only decoder. It uses `files_packed` when present and
fails on a digest or size mismatch. `content_digest` keeps its value, because it
describes the original content. The storage statistics and the duplicate-snapshot
estimate also count the packed column. Only `archive` snapshots are packed.

### Worker

`internal/task/detailpacking` runs one background worker on SQLite. It follows
the lifecycle, writer admission and shutdown order of `deliveryretention`,
including restore and reset. It starts after readiness.

`task_session_detail_packs` records `session_id`, the task activity time and a
completion time. The foreign key deletes it with the session. A session is due
when `HistoryTaskEligible` passes at now minus seven days and no record matches
its task activity. This avoids a full message scan on every start.

The full check reads every message timestamp of the task, so it runs once per
session outside a write transaction. Each write transaction then confirms that the
task, its sessions and its activity time did not change. A change ends the session,
and a later pass checks it again.

A batch holds at most 50 rows or 4 MiB and 250 ms. One oversized row is a batch
of its own, up to the 64 MiB read limit. The worker yields after each batch,
waits an hour when nothing is due, and backs off on errors. It pauses while the
cleanup service has an active operation or an unexpired estimate, because packing
changes the versions that an estimate records. Logs carry only counts and bytes.

### Removal of compressed detail

A cleanup row with a payload digest is a removal candidate. The estimate uses
the stored compressed size. Apply writes the removal marker, clears the digest
and size, and deletes the payload when no other message refers to it, all in one
transaction. Apply this to the unified cleanup and both legacy services.
Today those rows report `no_payload`, so this rule must ship with the worker.

## REQ-TASKS-RETAINED-DETAIL-STORAGE-002: Message index footprint

| Index | Change | Reason |
| --- | --- | --- |
| `idx_messages_turn` | Drop, and stop creating it in analytics | Same column as `idx_messages_turn_id` |
| `idx_messages_metadata_pending_id_lookup` | Drop | The ordered partial index serves the same lookup |
| `idx_messages_metadata_pending_id` | Replace with a partial index on non-null values | Few messages have a pending ID |
| `idx_messages_metadata_tool_call_id` | Replace with a partial index on non-null values | Half of the messages have no tool ID |
| `idx_messages_metadata_parent_tool_call_id` | Replace with a partial index on non-null values | Under 1% of messages belong to a subagent |
| `idx_messages_prompt_user_order` | Replace with a partial index for user messages | Under 1% of messages are from users |

Give replacements new names. A previous release then recreates its own indexes
after a downgrade, and the next upgrade drops them again. Create each replacement
before the drop. Use the literal `author_type = 'user'` in user-only queries, so
PostgreSQL can also use the partial index. Queries for agent messages use
`idx_messages_prompt_order`, because almost every row matches.

Keep `idx_messages_session_id`. Cleanup pages a session by `rowid`, and only this
index returns that order without a sort. Assert query plans for every changed
lookup on both engines, including joins on `pending_id`.

## Capacity and rollout

Freed pages stay in the file until the administrator runs Vacuum. The upgrade
builds four partial indexes before readiness, so measure that time on a large
copy. The upgrade snapshot is the rollback copy.
