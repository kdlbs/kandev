---
title: "WebSocket API"
description: "Reference for Kandev WebSocket requests, notifications, delivery, and connection behavior."
---

# Kandev WebSocket API

Kandev's web application uses one persistent WebSocket connection for most interactive requests and live notifications. This is an internal application protocol, not a versioned public SDK: action payloads can change with the backend and web client. For supported use, prefer the Kandev UI, CLI, MCP tools, and documented HTTP routes. Use this page when integrating a local client, reverse proxy, or diagnostic tool with the current implementation.

The normal local endpoint is:

```text
ws://localhost:38429/ws
```

Use `wss://` when the page is served over HTTPS. Workflow import/export, workflow sync, downloads, and several administrative operations remain HTTP APIs; a WebSocket action does not exist for every backend route.

The source of truth is the combination of:

- [`message.go`](../../apps/backend/pkg/websocket/message.go) for the envelope.
- [`actions.go`](../../apps/backend/pkg/websocket/actions.go) for names and standard error codes.
- Handler registration in [`gateway.go`](../../apps/backend/internal/backendapp/gateway.go) and each domain's `handlers` package for actions clients can actually request.
- The concrete request structs and validation in those handlers for payload fields.
- [`client.ts`](../../apps/web/lib/ws/client.ts) for the first-party web client's timeout, reconnect, and resubscription behavior.

An action constant alone is not evidence that an action is registered or emitted. The request catalog below was checked against non-test `RegisterFunc` calls and the gateway's special subscription dispatch, not just the constant list.

## Quick path

1. Prefer the UI, CLI, MCP tools, or documented HTTP routes for supported integrations.
2. If you need the WebSocket, connect to `/ws` and send one JSON request per frame.
3. Correlate responses by `id`, refetch after reconnects, and treat notifications as invalidation hints.
4. Protect the endpoint. Authentication is experimental and disabled by default, so an ordinary install has no client authentication boundary.

## Security and network boundary

The experimental [Authentication & Users](authentication.md) feature is disabled by default. In that mode, `/ws` gives every client the synthetic single-user administrator identity. When authentication is enabled, the upgrade requires a valid browser session, bearer token, or `?token=<PAT>` fallback for clients that cannot send headers. Standalone launches listen on `127.0.0.1` by default. The official container and Kandev-managed services listen on every interface unless you configure a bind address.

The raw gateway rejects every action whose name starts with `mcp.` using a `FORBIDDEN` error before the shared dispatcher runs. This prevents raw clients from forging task or session identity that trusted MCP adapters inject; it is not user authentication. Internal MCP actions remain available through their mode-scoped MCP adapters and trusted in-process dispatch paths.

With authentication disabled, treat every client that can reach the backend as fully trusted. Actions can create and delete data, start agents and shells, read and change files, run Git operations, reveal stored secrets, and invoke configured integrations. Authentication does not replace TLS or isolate shared executors, agent credentials, and the host filesystem. Do not expose port `38429` directly to an untrusted LAN or the internet. Bind to loopback, firewall the port, or put Kandev behind an authenticated reverse proxy that terminates TLS and restricts access. See [Configuration](configuration.md) and [Run as a Service](run-as-a-service.md).

The upgrade does enforce an origin policy for browser clients:

- A missing `Origin` header is accepted for non-browser clients. This is why origin checks are not authentication.
- A browser origin is accepted when its hostname exactly matches the request hostname; ports are intentionally ignored.
- Different loopback names or addresses are accepted when both origin and request hosts are loopback, such as `localhost` and `127.0.0.1` on different ports.
- Origins must be well-formed `http` or `https` origins with no path, query, fragment, or user information. Other cross-site origins are rejected.

When proxying, preserve a request host that matches the public page's origin and forward WebSocket upgrades. The origin policy ignores `?token=` when deciding whether to accept an origin, but the authentication layer still accepts it as a PAT fallback when authentication is enabled. Prefer the bearer header where the client supports it, and do not treat a query PAT as a substitute for TLS or the origin policy.

## Wire envelope

Send one JSON object in each WebSocket text frame. The server writes each response or notification as one text frame. Its reader currently ignores whether an inbound frame was text or binary, but text JSON is the protocol contract.

### Request

```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "type": "request",
  "action": "workflow.list",
  "payload": {
    "workspace_id": "workspace-uuid"
  }
}
```

### Response

```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "type": "response",
  "action": "workflow.list",
  "payload": {
    "workflows": [],
    "total": 0
  },
  "timestamp": "2026-07-16T09:00:00Z"
}
```

### Notification

```json
{
  "type": "notification",
  "action": "task.updated",
  "payload": {
    "id": "task-uuid",
    "title": "Update authentication"
  },
  "timestamp": "2026-07-16T09:00:01Z"
}
```

### Error

```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "type": "error",
  "action": "task.get",
  "payload": {
    "code": "NOT_FOUND",
    "message": "Task not found"
  },
  "timestamp": "2026-07-16T09:00:01Z"
}
```

| Field       | Type            | Current contract                                                                                                                                                                                                              |
| ----------- | --------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `id`        | string          | Required for a useful request. Generate a unique value and correlate the response or error with it. Notifications omit it.                                                                                                    |
| `type`      | string          | Send `request`. Server output uses `response`, `notification`, or `error`. The current dispatcher does not reject an inbound frame solely because `type` is missing or wrong, so do not treat it as an authorization control. |
| `action`    | string          | Exact registered action name; names are case-sensitive.                                                                                                                                                                       |
| `payload`   | JSON            | Action-specific data. Most handlers expect an object and validate required fields themselves.                                                                                                                                 |
| `timestamp` | RFC 3339 string | Included by the server. Optional and ignored on client requests.                                                                                                                                                              |
| `metadata`  | object          | Optional string-to-string metadata used by selected internal flows. It is not a general request-header mechanism.                                                                                                             |

Malformed JSON produces a `BAD_REQUEST` error with empty `id` and `action`, because correlation fields could not be parsed. An unregistered action produces `UNKNOWN_ACTION`. Standard codes are `BAD_REQUEST`, `NOT_FOUND`, `INTERNAL_ERROR`, `UNAUTHORIZED`, `FORBIDDEN`, `VALIDATION_ERROR`, `CONFLICT`, and `UNKNOWN_ACTION`; individual handlers may add codes or return an ordinary response with `success:false` instead. Always inspect both envelope type and response payload.

## Transport, concurrency, and loss behavior

| Behavior                  | Current value                     | Client consequence                                                                                                                                                                             |
| ------------------------- | --------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Maximum inbound message   | 32 MiB                            | A larger request closes/fails the connection. Current file-backed attachments use HTTP staging and send only descriptors over this socket; legacy inline base64 data still consumes the limit. |
| Write deadline            | 10 seconds                        | A peer that cannot accept a frame in time is disconnected.                                                                                                                                     |
| Pong deadline             | 60 seconds                        | The connection closes if the peer stops answering pings.                                                                                                                                       |
| Server ping interval      | 54 seconds                        | WebSocket libraries must process ping/pong control frames. Browsers do this automatically.                                                                                                     |
| Per-client outbound queue | 256 frames                        | When full, the new frame is dropped and the connection stays open. Responses and notifications can therefore be lost under backpressure.                                                       |
| Hub-wide broadcast queue  | 256 messages                      | Global publishers block when this internal queue is saturated; delivery to each client can still drop at that client's queue.                                                                  |
| Request dispatch          | One goroutine per inbound message | Handlers execute concurrently and responses can arrive out of request order. Correlate only by `id`.                                                                                           |

Ordinary notifications have no sequence number, durable replay,
acknowledgement, or exactly-once guarantee. They are invalidation hints: after
a reconnect, gap, or dropped frame, refetch authoritative state through the
appropriate list/get request or HTTP route. The Host-owned prompt-history
conversation stream is a separate ordered internal exception documented in
the plugin contract below.

### Prompt attachments

The web client uploads prompt files with authenticated multipart HTTP at
`POST /api/v1/attachments` before sending `task.create`, `session.launch`,
`message.add`, or `message.queue.*`. Those WebSocket payloads carry an opaque
`attachment_id` plus `name`, `mime_type`, `type`, `delivery_mode`, and raw
`size_bytes`; they do not carry file bytes or host paths. A submission may
contain up to ten files and up to 100 MiB in raw bytes per file and in total.

Older clients may still send inline `data` descriptors during the compatibility
window, but they must stay within the existing lower inline-data validation and
the 32 MiB frame limit. Inline data is not a way to bypass the 100 MiB staged
upload contract.

Request handlers use the server hub's lifetime context, not the socket's lifetime. If a client disconnects after sending a mutation, Git command, or `session.launch`, that work normally continues until completion even though its response cannot reach the old socket. Do not blindly retry an uncertain mutation. First reconcile state with a get/list/status request; use application-level idempotency only where the specific handler provides it.

## Subscriptions and routing

Subscription actions are handled by the gateway before the normal dispatcher:

| Action                                                    | Payload                              | Result                                                                                                                                                                                                |
| --------------------------------------------------------- | ------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `task.subscribe` / `task.unsubscribe`                     | `{"task_id":"..."}`                  | Records or removes task interest. Current ordinary task/workflow lifecycle broadcasters are global, so this subscription is not a filter for `task.updated`.                                          |
| `session.subscribe` / `session.unsubscribe`               | `{"session_id":"..."}`               | Routes session-scoped traffic. Subscribe also pushes currently available initial session data, such as Git status.                                                                                    |
| `session.focus` / `session.unfocus`                       | `{"session_id":"..."}`               | Marks an actively viewed session, changes its backend polling tier, and on focus pushes fresh session data. Focused clients receive session-scoped traffic even during a transient subscribe handoff. |
| `user.subscribe` / `user.unsubscribe`                     | `{}` or `{"user_id":"default-user"}` | Empty uses Kandev's default user. Any other user is rejected with `FORBIDDEN`.                                                                                                                        |
| `run.subscribe` / `run.unsubscribe`                       | `{"run_id":"..."}`                   | Routes future `run.event.appended` messages for one Office run. No snapshot is replayed.                                                                                                              |
| `system.metrics.subscribe` / `system.metrics.unsubscribe` | `{}`                                 | Starts/stops delivery of live `system.metrics.updated` snapshots and contributes to metrics collection interest.                                                                                      |

All ordinary subscriptions are connection-local and are removed on
disconnect. Ordinary `session.subscribe` and `session.focus` can send an
initial live snapshot, but other ordinary subscriptions do not replay missed
notifications. For an Office run, fetch the REST snapshot before subscribing
and reconcile again after a gap.

The first-party web client reconnects by default: at most 10 attempts, starting at 1 second, multiplying delay by 1.5, capped at 30 seconds. On open it flushes frames queued while disconnected, then resubscribes to tasks, sessions, focus state, runs, the default user, and metrics. Its ordinary request timeout defaults to 5 seconds; selected Git and PR requests use longer timeouts. A custom client must implement its own backoff, resubscription, refetch, and timeout policy.

### Host-only prompt-history conversation stream

The browser `host.conversation` facade uses an internal ordered session stream
that is not a caller-visible WebSocket API. It has Host-minted per-consumer
identities, monotonic sequence numbers, durable cursors, subscribe readiness,
ACKs, reconnect replay, and terminal session-removal barriers. Its migrated
event names are `message.added`, `message.updated`, `message.deleted`,
`session.turn.started`, `session.turn.completed`, and `session.removed`.
The authoritative request, ACK, result, event, and compatibility rules are in
the Host-only conversation wire contract in
`docs/plans/plugins/PLUGIN-API.md`; ordinary subscription behavior above does
not override that internal contract.

## Core task and session requests

The typical product flow is workspace → workflow → task → session → messages. IDs are opaque strings; do not derive one resource ID from another.

### Create a task

`task.create` requires `workspace_id`, `workflow_id`, and `title`; the handler rejects an empty string, and first-party clients trim it. Normal clients also provide `workflow_step_id`. Optional fields include `description`, `priority`, `state`, `position`, `metadata`, `parent_id`, `plan_mode`, and `repositories`. Each repository entry must provide at least one of `repository_id`, `local_path`, or `github_url`; supported repository fields also include `base_branch`, `checkout_branch`, `pr_number`, `name`, and `default_branch`.

Set `start_agent:true` to start immediately; that requires `agent_profile_id`. `executor_id`, `executor_profile_id`, and `attachments` affect that initial launch. The response embeds the task and, when launch succeeds, adds `session_id` and `agent_execution_id`.

Creation and immediate launch are not one rollback boundary. If the task is created but agent launch fails, the request returns an error while the task can remain in the workspace. List tasks before retrying creation.

```json
{
  "id": "create-task-1",
  "type": "request",
  "action": "task.create",
  "payload": {
    "workspace_id": "workspace-uuid",
    "workflow_id": "workflow-uuid",
    "workflow_step_id": "step-uuid",
    "title": "Implement feature X",
    "description": "Implement it and add focused tests",
    "priority": "high",
    "repositories": [
      {
        "repository_id": "repository-uuid",
        "base_branch": "main"
      }
    ]
  }
}
```

Task states on the wire are `TODO`, `CREATED`, `SCHEDULING`, `IN_PROGRESS`, `REVIEW`, `BLOCKED`, `WAITING_FOR_INPUT`, `COMPLETED`, `FAILED`, and `CANCELLED`. Use `task.move` to change the workflow step and `task.state` to change runtime state; these are separate operations.

`task.move` accepts an optional one-shot `entry_options` object:

- Normalized fields are `reset_context`, `instructions`, and `skip_step_prompt`. Empty optional strings are omitted, and the values never mutate workflow defaults.
- Reset is additive. Instructions are appended after the destination step's normal prompt.
- `skip_step_prompt` suppresses the destination prompt and task-description fallback for this entry. With instructions, the agent starts a turn carrying only those instructions. Without instructions, no turn starts and the task lands idle.
- A successful response includes the normalized options when supplied, plus a `move_id` correlating options retained for a deferred move.
- HTTP and WebSocket moves keep the session-or-auto-start acceptance rule.

The agent tool has additional rules:

- `move_task_kandev` accepts the same options. Its legacy `prompt` aliases `entry_options.instructions`; conflicting non-empty values are rejected.
- Manual targets reject agent prompts and options, even when the task has a session. See [agent move guidance](agent-communication.md#move-a-task-with-entry-options) for recipient semantics and the workaround.
- A step change requested by a `RUNNING` or `STARTING` session uses the deferred MCP path. Complete options persist through turn completion, WIP promotion, and restart.
- A same-step request without options returns `disposition: "applied"` with the stored task; no retry is needed.

```json
{
  "id": "move-1",
  "type": "request",
  "action": "task.move",
  "payload": {
    "id": "task-uuid",
    "workflow_id": "workflow-uuid",
    "workflow_step_id": "qa-step-uuid",
    "position": 0,
    "entry_options": {
      "reset_context": true,
      "instructions": "Run the checkout regression first.",
      "skip_step_prompt": true
    }
  }
}
```

### Launch a session

`session.launch` always requires `task_id`. Explicit `intent` values are `prepare`, `start`, `start_created`, `resume`, `workflow_step`, and `restore_workspace`. Other fields are `session_id`, `agent_profile_id`, `executor_id`, `executor_profile_id`, `prompt`, `plan_mode`, `workflow_step_id`, `priority`, `launch_workspace`, `skip_message_record`, `auto_start`, and `attachments`.

If `intent` is omitted, the backend infers it from those fields. That inference exists for first-party compatibility; an external client should send an explicit intent so a later field change does not select a different path.

Use `ad_hoc: true` with `start` or `prepare` to open a separate conversation like **New session**. It keeps your prompt, attachments and selected profile without applying workflow instructions or taking over a step. Omit `session_id`, `workflow_step_id`, `recovery_action` and `auto_start`. Only explicit user activation is supported. A prepared conversation remembers this choice when you send its first message. Existing workflow completion permissions still apply.

For an ordinary `start` on an existing task, `workflow_step_id` is optional. If it is omitted, Kandev uses the task's current workflow step to build the first prompt. A supplied ID selects the step for that start. This fallback does not move the task or run the step's entry actions again.

For ordinary task sessions with `intent: "start_created"`, Kandev trims leading and trailing whitespace from `prompt`. A prompt that is empty after trimming uses the normal empty-prompt fallback. A non-empty trimmed prompt is an explicit launch instruction. Kandev preserves it in the first stored and agent-bound message even when the destination step prompt has no `{{task_prompt}}` placeholder. A step prompt with the placeholder inserts the instruction there; a replacing step prompt runs before the retained instruction. When `skip_message_record` is true, no history message is created, so the caller must store the prompt itself if needed. Task creation and other internal callers can transport the task description in the same field. That input keeps the step template's normal replacement behavior, and the backend never infers its origin from text equality. Legacy queued `start_created` payloads created before this behavior was introduced may still replace an explicit brief with a destination step template; review pending launches before relying on the guarantee. Sending an instruction does not grant read-only or other provider permissions.

```json
{
  "id": "launch-session-1",
  "type": "request",
  "action": "session.launch",
  "payload": {
    "task_id": "task-uuid",
    "intent": "start",
    "agent_profile_id": "profile-uuid",
    "prompt": "Implement the task and run focused tests"
  }
}
```

A successful response contains `success`, `task_id`, `state`, and usually `session_id`; it can also contain `agent_execution_id`, `worktree_path`, and `worktree_branch`. Session states use uppercase values such as `CREATED`, `STARTING`, `RUNNING`, `WAITING_FOR_INPUT`, `COMPLETED`, `FAILED`, and `CANCELLED`.

A launch response can also include `accepted_launch_owner` with `execution_id`,
`attempt_id`, and `source_generation`. This identifies the launch accepted by
that request, not an execution inferred from a later session snapshot. It is not
proof of readiness or completed catalog discovery. An omitted owner or zero source
generation cannot establish a fresh provider result.

### Repair preserved workspace inventory

`session.recover` accepts the task-scoped `repair_workspace_inventory` action when a Worktree resume fails because the canonical environment inventory is missing or has a stale branch-slot identity. This is a preservation-only recovery action, not a general database editor. The server derives the workspace, repository, environment, row, path, and branch from the authorized task and session; clients provide only `task_id`, `session_id`, `action`, and a non-empty retry-stable `idempotency_key`. The key remains bound to the original session and derived checkout identity after repair; reusing it for another session conflicts. Active borrowers of the same environment block repair, and inherited resumes must pass the environment owner’s preservation attestation. Repositories with external Git clean/process filters require manual recovery.

```json
{
  "id": "repair-inventory-1",
  "type": "request",
  "action": "session.recover",
  "payload": {
    "task_id": "task-uuid",
    "session_id": "session-uuid",
    "action": "repair_workspace_inventory",
    "idempotency_key": "incident-2026-09-01-attempt-1"
  }
}
```

The action succeeds only when Kandev proves one unmatched canonical slot, one server-owned managed checkout, the exact registered Git worktree and branch, an unchanged HEAD plus dirty/untracked content, current database revisions, and no competing task session. It then inserts or corrects only that environment-repository row and appends an audit receipt in one transaction. The unchanged checkout is inspected again, and matching post-repair evidence must be durably recorded, before the resume proceeds through the normal fail-closed inventory validator.

The response can include `workspace_inventory_recovery_receipt`. Its `result_code` is `repaired` for the first successful write or `deduplicated` when the same task, idempotency key, and request identity were already recorded. The receipt contains hashes and server identifiers but no host checkout path. Reusing a key for a different derived request returns a conflict.

After a completed positive repair, ordinary Resume and additional-session launch allow a later branch switch or rename when the recorded current branch matches the same registered Git worktree. Later commits and file edits remain intact, and the original repair receipt remains unchanged. Existing receipts support this check without a migration.

Use ordinary Resume after a branch change. An explicit repair retry with the original key still requires the original request identity. Incomplete or failed repair evidence still blocks admission, and workspace recovery does not clear an independent `unknown_prompt_outcome` block or replay its prompt.

Invalid input returns a validation error. Ambiguous inventory, a path or branch mismatch, a symlinked checkout, a deleted or failed row, a user-owned local repository, a remote-only executor, revision drift, or a concurrent writer returns a conflict without rematerializing, resetting, cleaning, or deleting the workspace. Resolve those cases manually after preserving the checkout.

Every task-session response includes immutable `queue_incarnation_id`. Kandev generates a new value when a session is created, including when a deleted textual session ID is reused. Queue clients must retain this value with the task and session IDs rather than looking up a replacement after starting an operation.

### Reconnect delivery and foreground recovery

`session.recover` accepts `retry_connection` as an explicit inspect-only check for a retained remote session. The request still requires the authorized `task_id` and `session_id`. For a pending remote owner, an eligible foreground request may initiate one shared wake or attachment check before it returns a delivery recovery response with `task_id`, `session_id`, `outcome`, optional sanitized `reason`, and `recovery_revision`. It does not launch, resume, replace, or dispatch a prompt. Access, auto-start, queue destination, and workspace authorization rules still apply. Repeated requests coalesce with an in-flight check, and Stop continues to win over late results.

The recovery summary notification is `task_session.recovery_summary_changed`. Its payload uses the same revisioned session recovery summary returned in task-session snapshots. Connection state, history integrity, turn outcome, `send_blocked`, and `safe_action` remain independent. Optional foreground progress fields are:

| Field | Contract |
| --- | --- |
| `stage` | One of `checking`, `waking`, `attaching`, `verifying`, or `replaying`. |
| `reason` | One sanitized blocker value: `provider_asleep`, `provider_missing`, `controller_unavailable`, `provider_timeout`, `provider_auth`, `owner_mismatch`, `missing_submission`, `replay_gap`, `provider_unavailable`, or `recovery_blocked`. |
| `last_progress_at` | Strict RFC3339 timestamp for the last genuine stage or blocker change. Identical repeated snapshots keep the same time. |
| `recheck_allowed` | True only when a repeatable inspect-only check is safe. |

Older servers omit the optional progress fields, and those missing fields never authorize a new action. Apply existing generation and revision ordering, refresh the authorized session snapshot after a socket reconnect, and keep `send_blocked` and `safe_action` conservative when progress is absent. The server publishes meaningful transitions rather than repeated polling updates.

### Search work-item references over HTTP### Search work-item references over HTTP

The structured chat composer's `#` search calls `GET /api/v1/workspaces/:workspaceId/mentions/search?q=<plain-text>&limit=<per-source-limit>&exclude_task_id=<optional-task-id>`. `q` is required after trimming and accepts 1–200 Unicode characters. `limit` defaults to 5 and is clamped to 1–10. When supplied, `exclude_task_id` must belong to the requested workspace.

A successful response returns the normalized query and an ordered `groups` array. Each group includes `source`, `provider`, `kind`, `display_name`, `kind_label`, `status`, and `results`. One source can report `not_configured`, `unauthorized`, `rate_limited`, `timeout`, `upstream_error`, or `unsupported_scope` while the request remains HTTP 200 and other groups remain usable. Each result is a versioned `EntityReference` with the fields described below; raw provider errors and credentials are not returned.

### Workflow snapshot coverage

Workflow and workspace snapshot responses can include `task_coverage` alongside
`tasks`: `workspace_id`, `workflow_id`, `membership: "active"`, `total`, `complete`,
and `ordering_profile`. The total describes the collection before `task_limit`
truncation. Boot snapshots use `taskCoverage` for the same metadata and mark
omitted rows incomplete. Missing metadata never establishes completeness.

The workflow list with `include_hidden=true` can also include
`task_workflow_coverage`, containing `workspace_id`, `workflow_ids`, and `complete`.
It identifies every scope containing eligible active tasks, including hidden
workflows and the empty identifier for unassigned tasks. Empty scopes need no task
fetch. The boot workflow state carries this as `taskWorkflowCoverage`.

The web client evaluates complete resident views with the verified
`sqlite_nocase_v1` ordering profile. `server_only` and unknown profiles retain
server evaluation. Complete active coverage cannot satisfy archived views.
WebSocket updates maintain shared task records; a reconnect gap invalidates
coverage until an authoritative snapshot recovers it.

### Query sidebar tasks over HTTP

When a view is not covered by current workspace data, the web sidebar reads one bounded page through `POST /api/v1/workspaces/:workspaceId/sidebar/query`. The route uses the normal workspace authorization boundary and the authenticated user's saved pin and ordering preferences.

```json
{
  "filters": [{ "dimension": "archived", "op": "is", "value": false }],
  "sort": { "key": "lastActivityAt", "direction": "desc" },
  "group": "none",
  "collapsed_group_keys": [],
  "collapsed_task_ids": [],
  "page": 1,
  "page_size": 100,
  "locale": "en"
}
```

`page` is one-based. `page_size` defaults to 100 and cannot exceed 100. The server filters and orders the complete view before selecting the page. It clamps a page that is beyond the current result and returns `query_key`, `page`, `page_size`, `total_tasks`, `total_visible_tasks`, `has_previous`, `has_next`, and ordered `entries`. Entries can be group headings, task rows, or continuation context for a task whose parent is on another page. Group headings and continuation entries are not included in `total_visible_tasks`.

The route is read-only. It rejects unknown request fields and limits the request body to 256 KiB. Clients must not send pin, manual ordering, or subtask-order preferences in the query; the server reads those from the authenticated user's settings. The existing workspace task-list route remains available for its other callers.

Complete plugin groupings also return their `grouping_revision`,
`grouping_generation` and complete `grouping_keys`. With empty inline collapse
keys, `disclosure_view_id` resolves disclosure from that authenticated user's
saved view in the requested workspace. The server intersects it with the full
provider snapshot, not the current page. This supports recovery of retired
disclosure without increasing the request cap. The web client reconciles those
keys through its saved-view journal before admitting a bounded successor page.

Saved-view edits use scoped `sidebar_view_state` on
`PATCH /api/v1/user/settings`. `views_create` inserts absent IDs only.
`views_update` carries sparse changed fields for existing IDs and never
recreates a deleted view. Its optional `disclosure` has a `group` owner and
`add`/`remove` key arrays; `replace` is reserved for an explicit grouping change.
An insert-only creation and a later sparse update may share an ID in one request.
`views_upsert` intentionally creates/replaces whole views for explicit imports.
`view_ids_delete` removes IDs. Survivors retain order and new IDs append; send
complete `view_order` only for explicit reorder. These mutate one `workspace_id`
under the normal settings CAS. Do not mix view deltas with `views` replacement.
The 50-view and 2 MiB request limits remain.

`draft_update` carries sparse presentation fields under `base_view_id` and
`expected_group`; `clear: true` discards only that matching draft.
Do not mix it with full `draft` replacement. `select_plugin_grouping` supplies a
generated-default view candidate: the CAS reuses a latest unchanged matching
view or creates it with a unique name, protecting custom views, drafts and the
view limit. Use the returned active ID, not the candidate ID, as authoritative.

For a draft whose grouping differs from its base view, optional draft
`collapsed_groups` stores that preview's disclosure independently. Omitting it
starts the different grouping expanded; a same-group draft uses its base view.
Saved-disclosure recovery also resolves the matching draft. The client checks
the captured workspace, provider identity, owner and expected disclosure again
when queued compaction is admitted. Draft edits merge only changed fields and
disclosure intent onto the latest acknowledged state. A failed cleanup write
retains saved preferences and offers manual Retry; the metadata-read deadline
does not retry an admitted settings write. The probe page is never task data.
Compaction also disables automatic network retries. Skipped compaction does not
acknowledge failed predecessor edits that still have an ordinary successor.


Complete plugin groupings use `group: "plugin:<plugin-id>:<grouping-id>"`.
These always use the server query, even when the browser has complete resident
task coverage. The server authorizes before saved-preference lookup and provider
execution, then renews workspace authorization after the RPC before reading
tasks. Missing personal preferences cannot mask a workspace-access denial.
Classification is joined to filtered roots before pagination and never grants
access to another workspace's tasks.

Successful plugin pages add `grouping_revision` and `grouping_generation`;
clients can send their previous values on a later-page request. A changed source
resets that request to page one. `query_key` includes both source identities.
Entries can add `group_color`. `total_tasks` counts unique matching tasks;
`total_visible_tasks` and page bounds count visible occurrences, including roots
and descendants repeated across groups.

A missing, disabled, failed, timed-out, malformed, oversized, or incomplete
provider returns HTTP 503 with `error_code: "sidebar_grouping_unavailable"`.
This is not a successful empty snapshot. Workspace authorization failures remain
separate and clear previously retained results.
The complete-snapshot wire format rejects duplicate recognized fields and
case-folded aliases before interpreting classification or raw array limits.
Such ambiguous replies cannot become successful **Untagged** pages.

`GET /api/plugins/sidebar-groupings` returns active compatible provider metadata,
also supplied as boot `sidebarGroupings`. The
`plugin.sidebar-grouping.updated` WebSocket notification carries either
`{plugin_id, workspace_id}`, install-wide `{plugin_id}`, or
`{catalog: true, plugin_id?}`. Workspace notifications use workspace authorization;
global notifications contain identity only, never classification/state values.
Catalog events with a plugin identity fence only that provider before metadata
refresh. A catalog refresh preserves unchanged provider generations and pages;
store/account/workspace changes and reconnect retain their broader fences.

A query accepts up to 20 filter clauses. Each `in` or `not_in` membership filter
accepts up to 1,000 values, including an empty list. Each decoded string is
limited to 256 UTF-8 bytes; JSON escaping does not consume that decoded limit.
Repository values are repository names, while workflow values are workflow IDs.

Invalid queries return HTTP 400 with the existing `error` string and an additive
`error_code: "sidebar_query_invalid"`. The `details` object includes a stable
`reason` and, where relevant, a zero-based `filter_index` and numeric `limit`.
Reasons include `list_count`, `scalar_length`, `clause_count`, `invalid_clause`,
`malformed_query`, `page_bounds`, `sorting`, `grouping`, `collapsed_count`, and
`locale`. Clients should render their own localized recovery message and treat
unknown reasons as invalid input. Authorization failures remain separate from
query validation.

### Send a user turn

`message.add` requires `task_id`, `session_id`, and either non-whitespace `content` or at least one attachment. Optional fields are `author_id`, `model`, `plan_mode`, `has_review_comments`, `attachments`, `context_files`, and `entity_references`.

```json
{
  "id": "message-1",
  "type": "request",
  "action": "message.add",
  "payload": {
    "task_id": "task-uuid",
    "session_id": "session-uuid",
    "content": "Also add regression coverage"
  }
}
```

When **Limit automatic sessions** is enabled and the instance has no turn
capacity, Kandev still accepts an ordinary message. It persists the visible
message and a durable queue receipt in one transaction before responding, then
dispatches one new turn after capacity is released. The success response keeps
the existing message shape; clients observe the pending input through
`message.queue.get` and `message.queue.status_changed`. On each visible entry,
the optional `admission_reason` value `session_capacity` indicates that the
session limit delayed admission to a turn. Auto-run OFF leaves the
entry pending. Explicit `message.queue.send_now` keeps its override. A failed
queue or transcript write returns the existing error instead of a false
success.

`entity_references` is the structured companion to work-item Markdown links inserted by the `#` composer. Each version-1 entry carries `ref`, `provider`, `kind`, immutable `id`, optional display `key`, title snapshot, canonical `url`, and provider-connection `scope`. The backend derives the workspace from the persisted session, validates canonical identity and destination through the registered provider, deduplicates by `ref`, and rejects the request when a supplied reference is invalid or unauthorized. CLI-passthrough sessions do not accept structured references.

`message.queue.add` accepts the same optional array. `message.queue.update` also accepts it and treats the array as a replacement: send `[]` after removing every generated reference link so stale metadata is cleared. Queue status and message responses return validated entries under `metadata.entity_references`.

Every browser queue read or mutation requires the exact `task_id`, `session_id`, and `session_incarnation_id` triplet. This applies to `message.queue.get`, `message.queue.add`, `message.queue.append`, `message.queue.cancel`, `message.queue.drain`, `message.queue.update`, `message.queue.remove`, `message.queue.merge`, `message.queue.reorder`, `message.queue.send_now`, `message.queue.auto_run.set`, and `message.queue.auto_merge.set`. The gateway authorizes the task/session pair and the queue layer compares the supplied incarnation before acting. A deleted or replaced session returns the same non-enumerating not-found response as an inaccessible session; the request is not redirected to a new session with the same textual ID and clients must not retry it against a freshly looked-up identity.

Ordinary `message.queue.add` admissions capture Auto-merge from one global value/revision snapshot and resolve its session override. An untouched session inherits the current install-wide value, ON by default. `message.queue.auto_merge.set` accepts required `enabled` and creates a persistent explicit override; later global changes no longer affect that session. Auto-merge includes both adjacent folding and sorted same-sender agent folding. There is no separate sorting action or policy tuple.

With effective Auto-merge ON, an agent row with a non-empty sender task first tries the latest pending row from that sender across ordinary intervening rows. An incompatible or leased latest target does not permit searching older targets; protected lifecycle, workflow, server, and move-task rows bound the search. Every eligible source retains immediate-predecessor folding as the fallback, and user messages never move. Both paths use unchanged strict-source compatibility checks for task, model, plan mode, metadata, attachments, context files, and entity references; the context-file union is capped at 200 descriptors. A direct fold can succeed at or above capacity because it adds no row. Staged attachments at capacity are rejected before folding or claiming. A fold returns the surviving target's `entry_id`; a separate admission returns the new row's ID. OFF disables both paths.

The Auto-merge mutation returns its policy tuple plus `compacted_count` (source rows removed) and publishes authoritative queue status. A session write changing effective Auto-merge from OFF to ON atomically compacts pending rows with the policy write, using sorted agent folds and compatible adjacent folds. Global changes, ON-to-ON writes, and OFF writes never compact; OFF never splits content. Compaction preserves Auto-run and does not dispatch. Explicit append/coalesce/restore/retry/send-now operations and manual merging retain their contracts.

`message.queue.get` and `message.queue.status_changed` expose `task_id`, `session_id`, `session_incarnation_id`, `status_epoch`, `status_generation`, and the Auto-merge policy tuple with queue entries and the existing Auto-run/manual-merge fields:

- `auto_merge_available`, `auto_merge_enabled`, `auto_merge_source`, `auto_merge_revision`

`status_epoch` identifies the backend process lifetime, while `session_incarnation_id` identifies the immutable session row. Within an epoch and incarnation, clients apply only increasing status generations. Unavailable Auto-merge reports `auto_merge_available: false` and omits its enabled/source/revision tuple; preserve the last authoritative tuple and disable the control rather than treating this as OFF. A `session` source is an explicit override; a `global` source remains inherited. Revisions are monotonic within their source, and a session tuple cannot regress to global. Mutation responses are not ordered status: refetch authoritative status rather than applying their tuples directly. Internal task-only recount events have explicit task scope and are not session status.

`message.queue.merge` folds a queued entry into the entry directly above it. In addition to the required identity triplet, its payload requires `entry_id` (the source entry being merged away); `user_id` is optional and defaults to `user`. On success the response carries the surviving merged entry's `entry_id` (the target's ID) and the server broadcasts an updated `message.queue.status_changed`. The request is rejected with `entry_not_found` when the entry was already drained or is not owned by the caller, with a validation error when no mergeable entry exists above it, and with `merge_reference_overflow` when the combined entity-reference lists would exceed the per-message cap. The overflow rejection is atomic; neither row changes.

If the agent is busy, use the `message.queue.*` operations rather than retrying `message.add`. Permission prompts are represented in persisted/session message data; answer one with `permission.respond`. Its payload requires `session_id` and `pending_id`, plus `option_id` unless `cancelled:true`; optional `rejected:true` distinguishes an explicit denial from dismissing the prompt.

For a raw diagnostic session, install a WebSocket client such as `websocat`, connect, then paste one request object per line:

```bash
websocat ws://127.0.0.1:38429/ws
```

```json
{ "id": "health-1", "type": "request", "action": "health.check", "payload": {} }
```

`websocat` is a third-party diagnostic dependency, not bundled with Kandev. Remember that an originless tool is accepted only because the current endpoint trusts its network boundary.

<details>
<summary>Registered actions and emitted notifications</summary>

## Registered request action catalog

The following 281 unique action names have concrete dispatcher registrations in the current backend. The 12 subscription/focus actions in the previous table are additional gateway-handled requests. Availability can still depend on a configured integration, handler mode, or service; registration does not supply credentials, provider installation, a running executor, or permission to external systems.

Payloads are not uniform. Read the corresponding handler request struct before building a non-first-party client. Names below are exact, including `vscode.openFile` and underscore-separated `user_shell.*` actions.

### Workspaces, workflows, and tasks

```text
health.check

workspace.create
workspace.delete
workspace.get
workspace.list
workspace.update

workflow.create
workflow.delete
workflow.get
workflow.history.list
workflow.list
workflow.reorder
workflow.step.create
workflow.step.get
workflow.step.list
workflow.template.get
workflow.template.list
workflow.update

task.archive
task.create
task.delete
task.get
task.list
task.move
task.plan.create
task.plan.delete
task.plan.get
task.plan.implementation_started
task.plan.revert
task.plan.revision.get
task.plan.revisions.list
task.plan.update
task.repository.update
task.session.list
task.session.status
task.state
task.update
task.walkthrough.delete
task.walkthrough.get
```

There are no ordinary dispatcher registrations for direct workflow-step update, delete, or reorder requests. Those operations are available through the workflow HTTP/configuration surfaces and relevant MCP tools.

### Session list projection

`task.session.list` and `GET /api/v1/tasks/{id}/sessions` return compact membership and status rows. The caller must have access to the task. Rows retain session and repository identity, pending actions, runtime activity, cancellation revisions, and parked-work revisions.

Metadata includes the latest agent error and, when available, the current model ID and display name. It excludes other model choices, configuration options, preparation records, and delivery-recovery state. Use `GET /api/v1/task-sessions/{id}` when full session details are needed. An explicit `last_agent_error: null` clears a retained error.

### Partial workflow updates

`workflow.update` and REST `PATCH /api/v1/workflows/:id` change only supplied
`name`, `description`, `prompt`, and `agent_profile_id` fields. Omitted fields
and JSON `null` retain stored values; explicit empty strings clear them. Concurrent
updates to different fields retain both edits across backend services. Supplying
all four fields, as the workflow editor does, replaces all four values.

Responses and `workflow.updated` events describe the row observed by each write.
Concurrent events may arrive in a different order from writes. Reconcile with
`workflow.get` after a gap or an uncertain request outcome.

### Partial task updates

`task.update` and REST `PATCH /api/v1/tasks/:id` change only supplied fields. Concurrent
ordinary updates to different fields retain both edits, including requests handled by
separate backend services. Omitted fields and JSON `null` retain current values; explicit
empty strings keep the field's existing clear behavior, and `repositories: []` clears
repository associations.

Supply `flag_note` to set the plain-text note on the sidebar flag. The server trims outer whitespace. An empty string removes the flag.

A supplied `metadata` object retains the existing replacement or pending-title merge
behavior. It does not merge arbitrary keys from competing requests. Server-owned
lifecycle and handoff records remain protected, and an explicit title resolves pending
agent naming.

The REST `PATCH /api/v1/tasks/:id/port-forwarding` preference uses the explicit
metadata merge path. Concurrent admitted merges preserve different ordinary top-level
keys and omitted task fields across backend services. Supplying the same key uses the
last committed value. This does not extend ordinary metadata replacement or later
full-snapshot writes into per-key merges, and nested/null behavior keeps the current
pending-title database semantics.

GitHub issue linking and unlinking preserve unrelated metadata and omitted task fields,
including concurrent port-forwarding preference changes. A link replaces the complete
issue identity together; unlink removes its five issue keys. Legacy issue-watch metadata
remains separate. These operations retain the ordinary task update notification path.

This guarantee covers ordinary partial updates and participating field-scoped writes.
Internal full-snapshot and exact/versioned commands retain their own contracts. Responses
and notifications may observe a later commit; they do not establish a total event order
or an exact mutation receipt.

### Sessions, messages, agents, and orchestration

```text
session.commit_diff
session.cumulative_diff
session.delete
session.ensure
session.file_review.get
session.file_review.reset
session.file_review.update
session.git.commits
session.git.snapshots
session.launch
session.recover
session.rename
session.reset_context
session.set_plan_mode
session.set_primary
session.shell.status
session.stop

message.add
message.list
message.queue.add
message.queue.append
message.queue.auto_merge.set
message.queue.auto_run.set
message.queue.cancel
message.queue.drain
message.queue.get
message.queue.merge
message.queue.remove
message.queue.reorder
message.queue.send_now
message.queue.update
message.search

agent.cancel
agent.cancel_turn
agent.launch
agent.list
agent.logs
agent.resize
agent.status
agent.stdin
agent.stop
agent.types

orchestrator.queue
orchestrator.status
orchestrator.stop

permission.respond
```

`agent.launch`, `agent.stdin`, and related calls are lower-level agent controls. Task clients should normally use `session.launch`, `message.add`, and `session.stop`. Constants such as `agent.prompt`, `message.get`, and `session.set_mode` currently have no dispatcher registration and are deliberately absent.

`agent.cancel_turn` takes `session_id` and `expected_turn_id` and requires
session-control permission. It stops the specified active turn without posting a
message or completing the workflow. A stale turn or another cancellation in
progress returns `CONFLICT`.

`message.list` accepts `session_id`, `limit`, `before`, `after`, and `sort`. Set `include_turns: true` to receive `turns` and `turn_coverage` with the message page. The equivalent HTTP option is `GET /api/v1/task-sessions/{id}/messages?include_turns=true`. Turn context comes from the same reader snapshot as the messages and contains only turns referenced by those messages plus the current active turn. The response has at most one turn per distinct message turn ID and one additional active turn. `turn_coverage.message_ids` lists the returned messages covered by the read; `turn_coverage.active_turn_id` is the active turn observed by that snapshot, or `null` when none was active. Without `include_turns`, the response keeps its message-only shape.

### Repositories, executors, files, Git, and terminals

```text
repository.create
repository.delete
repository.get
repository.list
repository.script.create
repository.script.delete
repository.script.get
repository.script.list
repository.script.update
repository.remote_url.validate
repository.update
repository_set.create
repository_set.delete
repository_set.get
repository_set.list
repository_set.update

executor.create
executor.delete
executor.get
executor.list
executor.profile.create
executor.profile.delete
executor.profile.get
executor.profile.list
executor.profile.list_all
executor.profile.update
executor.update

environment.create
environment.delete
environment.get
environment.list
environment.update

ssh.sessions.list
ssh.test

workspace.file.create
workspace.file.delete
workspace.file.get
workspace.file.get_at_ref
workspace.file.rename
workspace.file.update
workspace.files.search
workspace.tree.get

worktree.abort
worktree.commit
worktree.create_pr
worktree.discard
worktree.merge
worktree.pull
worktree.push
worktree.rebase
worktree.rename_branch
worktree.reset
worktree.revert_commit
worktree.stage
worktree.unstage

shell.input
shell.subscribe

user_shell.create
user_shell.destroy
user_shell.list
user_shell.park
user_shell.rename
user_shell.resume
user_shell.stop

port.list
port.tunnel.list
port.tunnel.start
port.tunnel.stop

vscode.openFile
vscode.start
vscode.status
vscode.stop
```

`worktree.create_pr` is a provider-neutral compatibility action despite its name. For a successful GitLab remote it returns `success:true`, `provider:"gitlab"`, and the merge-request URL in `pr_url`; successful GitHub and Azure responses use the same URL field. See [Git Operations](git-operations.md#create-a-pull-request-or-merge-request) for provider detection, authentication, and partial-failure behavior.

`ssh.test` checks an SSH profile and `ssh.sessions.list` reads the backend's active SSH-session view; both are registered with literal action names rather than `actions.go` constants. `user_shell.stop` is a compatibility alias for destroy. Port-tunnel handlers require the tunnel service to be wired. Git semantics and destructive behavior are documented in [Git Operations](git-operations.md); executor-specific filesystem and credential boundaries are documented in [Executors](executors.md).

#### Repository clone URL validation

`repository.remote_url.validate` accepts `id` and `remote_url`. It performs the
same authorization, read-only, and provider identity checks as
`repository.update`, but writes nothing and publishes no event. The response is
the bounded preview described in
[Repair a registered clone URL](git-operations.md#repair-a-registered-clone-url):
saved and effective URLs, provider identity, `validation_scope`, and `changed`.
`repository.update` accepts an optional `remote_url` with the same validation.
`repository.get` returns the committed value.

HTTP equivalents are `POST /api/v1/repositories/{id}/remote-url/validate` and
`PATCH /api/v1/repositories/{id}`. An omitted or JSON `null` `remote_url` keeps
the stored value. Invalid or mismatched locators return a validation error,
a changed saved identity returns a conflict, and the read-only Improve Kandev
workspace returns a conflict. `repository.updated` includes the committed
`remote_url` when the stored value is safe to publish.

When a new `message.add` request is rejected by prompt authorization before acceptance, its `FORBIDDEN` response includes `details.code: "message_not_accepted"`. The client can then keep the draft as unsent. An unmarked `FORBIDDEN` does not establish non-acceptance: a retry for an already-persisted message can be denied after access changes. Transport timeouts and ambiguous retries retain their uncertain-delivery handling.

### Settings, secrets, and automations

```text
user.get
user.settings.update

secrets.create
secrets.delete
secrets.list
secrets.reveal
secrets.update

automation.create
automation.credential.grant_workspace
automation.credential.revoke_workspace
automation.delete
automation.disable
automation.enable
automation.get
automation.list
automation.run.delete
automation.run.stop
automation.runs.delete_all
automation.runs.list
automation.runs.list_workspace
automation.summaries
automation.summary
automation.trigger
automation.trigger.add
automation.trigger.delete
automation.trigger.update
automation.trigger_types
automation.update
automation.webhook.reveal_secret
```

These are trusted local-administration operations. In particular, `secrets.reveal` and `automation.webhook.reveal_secret` make the lack of WebSocket authentication security-critical.

Org-secret metadata extends the existing actions: create with `owner_kind: "org"` and `access_policy` (`admins_only` by default, `org`, or `selected_workspaces`). Supply `allowed_workspace_ids` only for `selected_workspaces`. Update uses the same policy fields; visible replacement selections preserve inaccessible saved selections. Org value and policy management requires `org.config.manage`.

`secrets.list` and `GET /api/v1/secrets` accept `owner_kind=org` for org metadata, or `include_org=true` to append eligible org choices to the existing list. Supply `workspace_id` for a workspace picker. Personal-only lists keep their existing defaults. `GET /api/v1/secrets/:id/uses` supports Org usage without an owning workspace, with private details redacted. Org CRUD, reveal, references, and deletion use the existing ID routes without `workspace_id`; eligibility does not grant management authority. See [Org secrets](team-access.md#org-secrets) for the policy and retained-task restrictions.

`secrets.delete` accepts `{ "id": "<secret-id>", "workspace_id": "<optional-workspace-id>", "force": false }`.
A Workspace secret requires its `workspace_id`. A referenced secret returns `CONFLICT` with `details.code: "secret_in_use"` and `details.references`.
References contain `kind` (`agent_profile`, `executor_profile`, or `repository`), `id`, `name`, and `key`.
An inaccessible workspace-scoped profile or repository exposes only its `kind`. Secret values and secret IDs never appear in conflict details.
The HTTP equivalent, `DELETE /api/v1/secrets/:id`, returns `409` with `code` and `references` at the top level.
`GET /api/v1/secrets/:id/references` performs the same authorized reference lookup without changing the secret and returns `{ "references": [...] }`. Add `?workspace_id=<workspace-id>` for a Workspace secret. Settings uses this endpoint before it enables deletion; the later `DELETE` still repeats the check.

With `force: true`, deletion preserves the broken bindings. Org references fail future launches until users repair them. A missing personal Global secret in an agent-profile environment field can instead be logged and omitted during ordinary session startup. Org exposure history remains restrictive for later prompts and shell commands, including after a binding is repaired; existing read/stop permissions stay independent.
The HTTP override is `?force=true`, combined with `workspace_id` for Workspace secrets.
Force does not bypass authorization. Reference lookup failures return `INTERNAL_ERROR` (HTTP `500`) and leave the secret intact.

`automation.run.stop` requires `automation_id` and `run_id`. It cancels the
selected open run's exact task/session/turn binding and returns `{run_id,
status}`. A stale or terminal binding returns not found; it never stops another
turn that happens to share the same task or session.

Automation payloads expose `task_mode` (`automation_run` or `normal_task`) and
`repository_mode` (`workspace_default`, `selected`, or `none`). Hidden runs may
omit workflow and repository data and use a Local scratch workspace. Normal
tasks require a workflow and remain visible in Kanban and the sidebar. A
repository-required provider trigger rejects `repository_mode=none` before it
creates an `AutomationRun`.

`automation.credential.grant_workspace` and
`automation.credential.revoke_workspace` manage an existing Workspace secret
binding for one saved automation. Both payloads include `id`, `repository_id`,
`key`, `expected_automation_revision`, and `expected_credential_revision` from
the current automation projection. Granting also includes
`expected_binding_updated_at` and `expected_workspace_owner_updated_at` so the
approval applies to the binding and ownership revision shown to the owner.
Granting requires the current workspace owner to own the bound Workspace
secret; revoking requires the current workspace owner. The response is the updated automation with its safe
`credential_choices` projection. Secret values and private grant identities are
not returned. These actions are unavailable to automation configuration MCP.

#### Workspace profile credential bindings over HTTP

The native Settings API uses `GET` and `PATCH /api/v1/workspaces/:id/profile-secret-bindings`. These routes add no WebSocket action or external-agent management capability. Native external profile management still excludes `env_vars` and the new top-level workspace-slot fields.

`GET` returns `{ "slots": [...] }`. Each row contains `slot_id`, `profile_kind` (`agent` or `executor`), `profile_id`, `profile_name`, `key`, `revision`, `state` (`bound`, `unbound`, or `unavailable`), and `can_manage`. An authorized manager can receive the eligible bound `secret_id`; ordinary callers receive safe availability information. Values are never returned. Reads require workspace access, and writes require workspace `secret.manage`.

Send only changed bindings, using the server-issued slot and profile identities and the last observed revision:

```json
{
  "bindings": [
    {
      "slot_id": "<server-slot-id>",
      "profile_kind": "executor",
      "profile_id": "<executor-profile-id>",
      "secret_id": "<eligible-shared-or-org-secret-id>",
      "expected_revision": 0
    }
  ]
}
```

The batch accepts at most 200 changes and commits atomically. A stale revision or changed declaration returns HTTP `409`; reload before retrying. Omitted entries remain unchanged. An empty `secret_id` unbinds an input. A never-bound input has revision `0`; unbinding a bound input retains its revision-bearing record and increments the revision, so an old first-bind request cannot restore it. A successful PATCH acknowledges only the changed inputs in `slots`, using each committed revision and binding state. Merge those rows into the current view, then refresh the list and secret catalog separately. A later refresh failure does not reject the committed save. Validation returns `400`, scope denial `403`, an unreadable workspace `404`, a stale binding `409`, and an unexpected storage failure `5xx`. A rejected authorized input can include its safe `slot_id`; the error never includes its secret ID, name, value, or policy details.

Native profile environment writes request a new input with `workspace_provided: true` and omit `workspace_secret_slot_id`. The response supplies the server-owned ID. To retain an existing input in a replacement environment list, send both that ID and explicit `workspace_provided: true`. To convert its source, remove the slot ID and send `workspace_provided: false` with the replacement literal or direct secret. To remove a saved slot row from a replacement environment list, include its prior opaque ID in the update request’s `removed_workspace_secret_slot_ids` array. Ordinary literal-row removal still uses omission. Omitting the entire environment field preserves it; an older marker-free replacement cannot silently clear a saved workspace source. Concurrent changes to workspace credential sources can reject a stale profile save with `409`; reload before reapplying the edit.

For a supported OpenAI-compatible Agent provider key, the corresponding fields are `provider_api_key_workspace_provided` and `provider_api_key_workspace_slot_id`. A slot and direct `provider_api_key_secret_id` are mutually exclusive. Intent fields are request-only; persisted identities are server-owned. Profile copies receive fresh IDs. Eligibility, runtime failures, and downgrade limits are described in [workspace-provided profile credentials](team-access.md#workspace-provided-profile-credentials).

### Refresh saved profile catalogs over HTTP

`POST /api/v1/agent-profiles/:id/model-catalog/refresh` forces discovery from the
saved concrete profile. Send no request body. The endpoint does not accept launch
overrides, client catalogs, or target-session lists, and it uses the existing
profile discovery/configuration authorization boundary.

The saved discovery only gates publication; its choices are never copied into
sessions. After it succeeds, each eligible, authorized, initialized Local or
Worktree session whose execution qualifies gets its own fresh task-side
catalog, read in that session's launch context and recorded with
`source: "task_probe_v1"`. Every other session gets a rediscovery notice instead:
isolated, remote, unverified, or unsupported executions, and failed reads. A
session whose instance is already running a catalog read keeps its current
record and makes the publication incomplete. A newer refresh or a saved profile
change stops an older refresh's remaining reads. The whole fan-out is bounded,
and the response can take longer than ordinary requests.

The normal model-discovery response includes a separate `publication` object:

- `status: "published"` means publication completed.
- `status: "not_published"` means discovery did not produce a publishable result.
- `status: "failed"` includes a sanitized `error`; successful discovery choices
  remain usable in the settings response even when publication is incomplete.

Publication does not restart sessions or change their effective configuration.
Inaccessible sessions and their counts are not disclosed. A later explicit
refresh can finish a partial batch.

Draft and automatic discovery continue to use the pure
`POST /api/v1/agent-models/:agentName/probe` operation. See
[refreshing an existing session](agents-and-profiles.md#refresh-choices-in-an-existing-session)
for the explicit consent and ordinary Stop/Resume flow.

### GitHub and GitLab

```text
github.action_presets.list
github.action_presets.reset
github.action_presets.update
github.check_session_pr
github.cleanup.issue_tasks
github.cleanup.review_tasks
github.issue_watches.create
github.issue_watches.delete
github.issue_watches.list
github.issue_watches.trigger
github.issue_watches.trigger_all
github.issue_watches.update
github.pr_commits.get
github.pr_feedback.get
github.pr_files.get
github.pr_watches.delete
github.pr_watches.list
github.review_watches.create
github.review_watches.delete
github.review_watches.list
github.review_watches.trigger
github.review_watches.trigger_all
github.review_watches.update
github.stats
github.status
github.task_pr.get
github.task_pr.sync
github.task_prs.list

gitlab.check_session_mr
```

Provider actions make outbound calls with the backend's configured GitHub or GitLab identity. Status and registration do not imply a provider is authenticated, reachable, or authorized for a repository.

GitLab UI queries and mutations use the authenticated `/api/v1/gitlab/...` HTTP routes. The only remaining GitLab WebSocket request action is `gitlab.check_session_mr`, which refreshes a session's linked merge request.

### Jira, Linear, and Sprites

```text
jira.config.delete
jira.config.get
jira.config.set
jira.config.test
jira.projects.list
jira.ticket.get
jira.ticket.transition

linear.config.delete
linear.config.get
linear.config.set
linear.config.test
linear.issue.get
linear.issue.transition
linear.teams.list

sprites.instances.destroy
sprites.instances.list
sprites.network_policy.get
sprites.network_policy.update
sprites.status
sprites.test
```

Configuration actions can persist or test credentials and can cause outbound network requests. Sprites actions can inspect or destroy remote instances and change their network policy.

### MCP transport actions

```text
mcp.add_branch_to_task
mcp.archive_task
mcp.ask_user_question
mcp.clarification_timeout
mcp.create_agent_profile
mcp.create_executor_profile
mcp.create_task
mcp.create_task_plan
mcp.create_workflow
mcp.create_workflow_step
mcp.delete_agent_profile
mcp.delete_executor_profile
mcp.delete_task
mcp.delete_task_plan
mcp.delete_walkthrough
mcp.delete_workflow
mcp.delete_workflow_step
mcp.get_mcp_config
mcp.get_task_conversation
mcp.get_task_document
mcp.get_task_plan
mcp.get_walkthrough
mcp.import_workflow
mcp.list_agent_profiles
mcp.list_agents
mcp.list_executor_profiles
mcp.list_executors
mcp.list_related_tasks
mcp.list_repositories
mcp.list_task_documents
mcp.list_tasks
mcp.list_workflow_steps
mcp.list_workflows
mcp.list_workspaces
mcp.message_task
mcp.move_task
mcp.reorder_workflow_steps
mcp.show_walkthrough
mcp.spawn_session
mcp.step_complete
mcp.stop_task
mcp.update_agent
mcp.update_agent_profile
mcp.update_executor_profile
mcp.update_mcp_config
mcp.update_repository_base_branch
mcp.update_task
mcp.update_task_plan
mcp.update_task_state
mcp.update_workflow
mcp.update_workflow_step
mcp.write_task_document
```

These registrations back Kandev's agent/MCP bridge. The subset registered in a process depends on its MCP handler mode and enabled capabilities. They are internal transport shims: raw `/ws` rejects every one of them before handler dispatch. Use the MCP tools exposed to the agent so tool schemas, task/session scoping, and compatibility handling remain intact. In particular, `mcp.stop_task` is the internal action behind task-mode `stop_task_kandev`; External MCP does not register that tool.

The `mcp.get_task_plan` shim accepts optional `offset`, `limit`, and
`expected_version` from the agent tool. Offset and limit count Unicode code
points. Supplying either selects an exact bounded fragment; omitting both
preserves the full read. Partial results include the snapshot version, whole
plan lengths, returned lengths, `has_more`, and `next_offset`; a stale expected
version returns a conflict without content. These fields do not change the
browser's `task.plan.get` contract. Use
[the MCP plan-read guide](automation-and-mcp.md#read-only-the-relevant-part-of-a-plan)
for defaults, bounds, and examples.

## Emitted notifications and recipients

Executor and executor-profile configuration notifications are sent only to
eligible recipients. Ownership changes also emit the payload-free
`executor.catalogue.invalidated` notification so clients discard cached
configuration and refetch their permitted catalogue, including when access was
revoked. Failed eligibility resolution does not broadcast private executor
configuration.

Office task status updates and tree cancellation or restoration publish
`task.state_changed` after the state commit. Unchanged states and rejected
writes do not publish a transition.

The following catalog lists actions with current non-test emission paths. It intentionally excludes constants for which no active emitter was found, including the old `acp.*` compatibility constants, `permission.requested`, `input.requested`, `agent.updated`, and `office.activity.created`. Permission and clarification state currently arrives through session message records instead.

### Shared broadcaster notifications

Their normal live event path uses a shared broadcaster. With authentication disabled, or when an event has no workspace context, it sends the event to every connected client. With authentication enabled and workspace reach resolves successfully, workspace-carrying events are narrowed to the permitted readers. The regular workspace broadcaster currently falls back to global delivery if both reach and owner resolution fail; only selected sensitive event paths use the fail-closed variant. Do not rely on notification fan-out as a tenant-isolation boundary while this experimental limitation remains. Session subscribe/focus hydration can also send selected state actions directly to the requesting client.

```text
workspace.created
workspace.updated
workspace.deleted
workflow.created
workflow.updated
workflow.deleted
workflow.step.created
workflow.step.updated
workflow.step.deleted
agent.profile.created
agent.profile.updated
agent.profile.mcp_config.updated
agent.profile.deleted
task.created
task.updated
task.deleted
task.state_changed
task.plan.created
task.plan.updated
task.plan.deleted
task.plan.revision.created
task.plan.reverted
task.walkthrough.created
task.walkthrough.updated
task.walkthrough.deleted
repository.created
repository.updated
repository.deleted
repository_set.created
repository_set.updated
repository_set.deleted
repository.script.created
repository.script.updated
repository.script.deleted
executor.created
executor.updated
executor.deleted
executor.profile.created
executor.profile.updated
executor.profile.deleted
executor.prepare.progress
executor.prepare.completed
environment.created
environment.updated
environment.deleted
session.state_changed
session.activity_changed
session.turn.started
session.turn.completed
session.poll_mode_changed
agent.available.updated
agent.install.started
agent.install.output
agent.install.finished
github.task_pr.updated
github.task_ci_options.updated
github.rate_limit.updated
gitlab.task_mr.updated
gitlab.task_mr_options.updated
system.job.update
```

Current lifecycle code broadcasts `session.turn.started` and `session.turn.completed` globally even though their payloads identify a session. `task.subscribe` does not change this global routing.

`session.activity_changed` carries `task_id`, `session_id`,
`foreground_activity`, and `active_subagent_count`. The activity is
`generating` while the session is `RUNNING` and otherwise clears with the
coarse lifecycle by default; background-work accounting does not expose a
separate activity tier. When
`KANDEV_FEATURES_CLAUDE_BACKGROUND_PROMPT_HANDOFF=true`, a persisted Claude
Code session may instead expose `background` while its foreground has yielded
and adapter-attested async subagent, background shell, or Monitor work remains
active. Other providers remain coarse. The count is always an integer and is
zero when no adapter-attested subagent is live for that session. Task lifecycle
notifications expose the same count aggregated across the task's sessions as
`active_subagent_count`. Count-only changes may emit
`session.activity_changed` and `task.updated` even when the coarse lifecycle
state does not change.

For a credential-protected automation run, the workspace-level
`session.state_changed` notification contains only `task_id`, `workspace_id`,
`old_state`, `new_state`, and `updated_at`. It omits session IDs, agent
summaries, metadata, and error details.

Office workspace notifications are also global; clients filter on `workspace_id`:

```text
office.task.updated
office.task.created
office.task.moved
office.task.status_changed
office.task.decision_recorded
office.task.review_requested
office.comment.created
office.agent.completed
office.agent.failed
office.agent.updated
office.approval.created
office.approval.resolved
office.cost.recorded
office.run.queued
office.run.processed
office.routine.triggered
office.provider.health_changed
office.route_attempt.appended
office.routing.settings_updated
```

### Session-scoped broadcasts

Clients subscribed to or focused on the matching `session_id` receive:

```text
session.message.added
session.message.updated
session.message.deleted
session.agentctl_starting
session.agentctl_ready
session.agentctl_error
message.queue.status_changed
session.git.event
session.workspace.file.changes
session.shell.output
session.process.output
session.process.status
session.available_commands
session.mode_changed
session.agent_capabilities
session.models_updated
session.catalog_refresh_updated
session.catalog_discovery_updated
session.info_updated
session.todos_updated
session.prompt_usage
```

Catalog notifications carry `task_id` and `session_id`. The
`session.catalog_refresh_updated` payload contains `record`, a version-1 host
observation with its own positive monotonic `revision`, concrete `profile_id`,
execution/attempt/source `owner`, and `disposition` (`host_candidates`,
`rediscovery_required`, or `cleared`) with a `reason`:

- `new_candidates` accompanies fresh task-owned candidates.
- `executor_scoped` marks isolated or remote executors.
- `context_unverified` marks launch contexts that cannot be proven compatible.
- `task_discovery_unsupported` and `task_discovery_failed` mark task-side reads
  that are not qualified or that failed.
- `discovery_complete`, `unsupported`, and `failed` settle a pending record
  once the session's own provider reports discovery. A `complete` report yields
  a `cleared` record with `discovery_complete`; an `unsupported` or `failed`
  report keeps `rediscovery_required` with that outcome as the reason.

Only `host_candidates` records from a session's own task read include
top-level candidate `models`, `modes`, or a structured `catalog`; they carry
`source: "task_probe_v1"` and a `probe` support summary. `probe` has the read's
`outcome`, optional `generation`, and `models` and `modes` surfaces with only
`present` and `supported`. Each candidate appears once, at the top level:
`probe` surfaces carry `choices: null` and no `catalog`, and clients read
candidates only from the top-level fields. The server does
not rewrite stored records, so clients must apply the same read rule: treat a
`host_candidates` record that lacks `source: "task_probe_v1"` or a `probe` with
`outcome: "complete"` as a same-revision `context_unverified` notice and ignore
its `models`, `modes`, and `catalog`. Also ignore candidates for any surface
whose `probe` surface is not both `present` and `supported`. Settled records
drop those candidates and instead carry `result`: the owner-correlated provider
discovery, with an `outcome` and `models` and `modes` surfaces that each have
`present`, `supported`, `choices`, and optional `catalog`. That `result` is the
provider's own evidence, not host candidates. A newer `cleared` record is an
explicit tombstone, not an absent field.

The independent `session.catalog_discovery_updated` payload contains `provider`
with its own positive monotonic `revision`, `profile_id`, `owner`, and explicit
`result`. Provider revisions do not reset when the execution or settings source
changes. `result.outcome` is `complete`, `unsupported`, or `failed`. Its independent
`models` and `modes` surfaces each carry `present`, `supported`, and `choices`,
plus optional structured `catalog` data. A supported empty list is terminal
evidence; an omitted ordinary model update is not.

Both notifications are emitted only after their guarded database writes commit.
Full session metadata carries the same projections at `profile_catalog_refresh`
and `acp_model_state.catalog_discovery`. Clients must retain independent revision
guards across live events and HTTP hydration, correlate provider evidence with
the current execution/attempt/source, and never treat host candidates as
provider-approved live configuration.

Semantic `session.message.added`, `session.message.updated`, and
`session.message.deleted` notifications can include `pending_action` with
`"clarification"`, `"permission"`, or explicit `null`. When present, it is the
authoritative per-session input projection after that message mutation and is
paired with `pending_action_revision` (`epoch` plus `sequence`). REST task-session
snapshots carry the same logical clock. Epoch is a decimal, database-backed backend
generation that increases across restarts; sequence increases within one generation.
Clients compare epoch numerically, then sequence. This keeps delayed snapshots from
an earlier generation from replacing current state when HTTP and WebSocket delivery
overlap, even after client state is rebuilt.
When both fields are absent, clients preserve their current projection and
reconcile through normal session refetch after a gap.

Session detail and compact session payloads carry `agent_workspace_path`, the confirmed native working directory of the current session incarnation. It is `null` when Kandev has no committed generation evidence. `workspace_path` remains the effective Files root, and `worktree_path` remains the primary checkout, so the three values can differ after a live repository attachment promotes the task root without restarting the agent. Ready and materialization events also publish `agent_workspace_path`; a client that receives a partial event without the field must preserve its current value, while an explicit `null` clears it.

File changes are batched for up to 100 ms and flushed immediately at 50 entries. `session.shell.output` also represents shell exit events through its payload. Treat all stream messages as lossy and refresh session/Git status after a gap.

### User-, run-, and metrics-scoped broadcasts

| Routing key         | Action                            | Notes                                                                                                                                                                                                                                                                        |
| ------------------- | --------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| subscribed user     | `user.settings.updated`           | Requires `user.subscribe`.                                                                                                                                                                                                                                                   |
| subscribed user     | `session.turn_finished`           | Local user notification for a completed agent turn, with task/session/occurrence/title/body fields; the turn ID is sent as both the envelope `id` and payload `occurrence_id`. It is not delivered by `session.subscribe`.                                                   |
| subscribed user     | `session.clarification_requested` | Local user notification for a structured agent question that needs an answer, with task/session/occurrence/title/body fields; the clarification pending ID is sent as both the envelope `id` and payload `occurrence_id`. It is not delivered by `session.subscribe`.        |
| subscribed user     | `system.update_available`         | Local user notification for a newer Kandev release. Its payload is `{ "version", "url"?, "title", "body", "occurrence_id" }`; `occurrence_id` is the normalized release version/tag and is also the envelope `id`. Subscribe with `user.subscribe`, not `session.subscribe`. |
| subscribed user     | `office.inbox_item`               | Local notification for a selected Office inbox event, with title/body fields.                                                                                                                                                                                                |
| subscribed run      | `run.event.appended`              | Future events only; there is no replay cursor.                                                                                                                                                                                                                               |
| metrics subscribers | `system.metrics.updated`          | Live resource snapshot; collection interest follows subscribers.                                                                                                                                                                                                             |

Routing is an efficiency mechanism, not the access-control boundary. With authentication enabled, the server resolves the caller's identity, checks workspace subscriptions, and normally filters workspace fan-out by reach; domain authorization still decides which actions the caller may perform. Because ordinary fan-out can fall back to global delivery on resolution errors as described above, use authorized read requests as the source of truth. With authentication disabled, the synthetic administrator retains the original single-user reach.

</details>

## Reconnect and troubleshooting

- **Upgrade returns 403:** inspect the browser `Origin` and proxy `Host`. The hostnames must match exactly or both be loopback; ports may differ. A scheme other than `http`/`https` or an origin containing a path is rejected.
- **Connection is reachable over the network with authentication disabled:** restrict the listener or network first. Use an authenticated TLS proxy or a private tunnel for remote access.
- **Request times out but the mutation happened:** the response may have been dropped or the socket may have closed while the server-side handler continued. Query current state before deciding whether to retry.
- **Notifications stop or state looks stale:** reconnect, resubscribe, and refetch. Check whether the client is consuming frames quickly enough to avoid the 256-frame drop-new queue.
- **Session stream is missing:** send `session.subscribe`; for an actively displayed session also send `session.focus`. Verify the payload's `session_id` matches exactly.
- **Unknown action:** confirm that the name appears in the registered catalog, not merely as a constant in `actions.go`, and check whether the required optional service was configured.
- **Large attachment disconnects:** keep the complete JSON frame under 32 MiB and obey the action's lower attachment-count and data-size validation too.
- **Responses arrive in the wrong order:** this is normal concurrent dispatch. Match by unique `id`, never arrival order.

Dedicated `/terminal/*target` and `/lsp/:sessionId` WebSockets, plus `/vscode/:sessionId/*path` and `/port-proxy/:sessionId/:port/*path` proxies, are separate protocols. They do not use this JSON envelope and should not be sent `/ws` actions.

Browser terminal streams at `/terminal/*target` and `/api/v1/agent-login/sessions/:sessionId/stream` use WebSocket control pings to stay active through idle proxies. Kandev sends a ping every 54 seconds and closes a connection if it receives no pong for 60 seconds. Configure proxy idle timeouts to at least 60 seconds. The socket continues reading pongs while it forwards terminal input and buffers up to 256 pending messages with a combined payload of 1 MiB. A single larger message can use an otherwise empty buffer. If the pending queue fills, Kandev closes the stream and the existing reconnect behavior applies. These control frames do not contain terminal data and do not change the `/ws` JSON envelope or its 32 MiB message limit.

The browser language-server socket at `/lsp/:sessionId?language=...` carries raw
LSP JSON-RPC and Kandev control frames. Closing the browser or losing its network
connection detaches the window from its task-host lease. The lease stays active
for up to one hour. Reopening the task within that hour can reattach to the lease
without a second `initialize`. Each window or duplicate tab has its own lease.

**Stop** releases the lease. Two minutes without an open editor, detached
expiry, capacity eviction, task-runtime shutdown, or backend shutdown also
releases it. Reattachment cancels the detached deadline. An attached lease has
no expiry deadline.

`KANDEV_LSP_MAX_CONNECTIONS` counts attached and detached leases. If the limit
is reached, Kandev evicts the lease that has been detached longest. If all
leases are attached, Kandev rejects the new request.

The browser shows **Reconnecting** for an uncertain transport loss and retries attachment. A browser-reported `1005` or `1006`, graceful backend restart close `1001`, or backend transport close `4009` does not confirm that the language-server process exited. Close `4006` means the task-host process exited; the editor clears that generation's providers and diagnostics and offers **Retry**. Close `4010` means the task runtime stopped, so the editor ends the lease without reconnecting it. A backend restart releases leases, so the next connection starts a fresh process and repeats project analysis.

Related guides: [Configuration](configuration.md), [Executors](executors.md), [Git Operations](git-operations.md), [Operations](operations.md), [Workflow Import / Export](workflow-import-export.md), and [Workflow Sync](workflow-sync.md).
