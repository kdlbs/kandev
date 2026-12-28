---
status: draft
system: agents
requirements:
  - REQ-AGENTS-CURSOR-TODOS-001
---

# Cursor Todos System Design

## Purpose and boundaries

The ACP adapter turns Cursor's vendor todo request into the existing
`streams.EventTypePlan` event. Everything after that event is reused unchanged:
the session todo broadcast, the persisted `todo` message and the UI.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-AGENTS-CURSOR-TODOS-001` | [Data and contracts](#data-and-contracts), [Control flow](#control-flow) |

## Components and responsibilities

- `acp.Client.HandleExtensionMethod` (`internal/agentctl/server/acp/client.go`)
  adds `cursor/update_todos` to its explicit allowlist. Unknown methods still
  return method-not-found.
- `dialect_cursor.go` parses the params and merges items.
- `adapter_cursor.go` holds the current list for each session and emits the event.

## Data and contracts

Observed on 2026-12-27 with `acpdbg prompt cursor-acp`. It is a JSON-RPC request
with an `id`, so it needs a response:

```json
{"id":1,"method":"cursor/update_todos","params":{"toolCallId":"toolu_1","merge":true,"todos":[{"id":"a","content":"Alpha","status":"completed"}]}}
```

Statuses are `pending`, `in_progress`, `completed` and `cancelled`. The response
is an empty object. The params have no session ID, so the list belongs to the
adapter's active session, as with `cursor/task`.

The parallel `updateTodos` tool call is not the live source. Its `rawInput` omits
the merge flag, streams incomplete lists and uses `TODO_STATUS_*` names.

`PlanEntry.Status` gains `cancelled` as a documented value. The adapter keeps the
item ID privately, and `PlanEntry` does not gain a field.

## Control flow

1. The client passes the raw params to the adapter's todo handler.
2. The adapter validates the whole report. It is malformed when `todos` is not
   an array, when any item lacks an ID, content or a supported status, or when
   `merge` is present and is not a boolean. It then changes and emits nothing.
   An absent `merge` means a full update.
3. Under the adapter lock it replaces the list, or upserts by ID when `merge` is
   true, and copies the result. A full update with an empty array clears the
   list. A partial update with an empty array does nothing.
4. After releasing the lock it emits one plan event with the full list, which
   can be empty. The persisted `todo` message records the empty list, and the
   web treats an empty live list as cleared instead of using an older message.

During `session/load`, history is suppressed. At the point where the adapter
captures a replayed plan, it also upserts items from replayed `updateTodos` tool
calls into the session list, mapping `TODO_STATUS_*` names. It emits nothing, so
the persisted list stays on screen until the next live report.

## Failure and recovery

- A report that arrives while a session is loading is answered and ignored.
- A failed `session/load` keeps the lists that existed before the attempt.
- Merge and publication are serialized, so concurrent reports publish in merge order.
- Malformed params are logged at debug level without todo text and answered with success.
- Replay has no merge flag, so all replayed items are upserted. If Cursor replaced
  its list before the resume, old items can reappear on the first partial update.
  The next full update corrects this.
- If a resume sends no replay, a partial update shows only its own items.

## Persistence

The adapter list is in memory and is cleared when the session is reset or
changed. It must survive prompt end, unlike `cursor/task` metadata. The existing
`todo` message remains the durable record.

## Security

Todo text is untrusted agent output. It follows the same escaped rendering path
as other plan entries.

## Observability

The ACP debug log does not record vendor requests. `acpdbg` captures them.

## Related decisions

- [ADR: non-underscore extension methods](../../../decisions/2026-08-20-acp-client-non-underscore-extension-methods.md)
