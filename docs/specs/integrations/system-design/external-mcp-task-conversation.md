---
status: current
system: integrations
created: 2026-12-03
requirements:
  - REQ-INTEGRATIONS-EXTERNAL-MCP-001
  - REQ-INTEGRATIONS-EXTERNAL-MCP-003
  - REQ-INTEGRATIONS-EXTERNAL-MCP-004
---

# External MCP task conversations

## Purpose and ownership

Integrations owns the External MCP catalog, request identity, and response
contract. Tasks owns queue admission and turn settlement. The external endpoint
adapts those services to a user's external client.
[Queue admission](../../tasks/system-design/queue-admission.md) · [Turn settlement](../../tasks/system-design/session-turn-settlement.md)

| Requirement | Design section |
| --- | --- |
| `REQ-INTEGRATIONS-EXTERNAL-MCP-001` | [External caller boundary](#external-caller-boundary) |
| `REQ-INTEGRATIONS-EXTERNAL-MCP-003` | [Send and status](#send-and-status) |
| `REQ-INTEGRATIONS-EXTERNAL-MCP-004` | [Turn control](#turn-control) |

## External caller boundary

Register the three conversation tools in the `SurfaceExternal` Core group.
`registerExternalMCP` already mounts the backend's Streamable HTTP and SSE
routes behind authentication. `NewExternalDispatcherBackendClient` preserves
the user context and attests the transport on each backend call.

Use dedicated `mcp.*` actions. Each handler requires both the external transport
attestation and the request's `authn.Identity`. The auth-disabled middleware
provides the existing synthetic single-user identity. Public schemas accept
only the fields below. The handler derives the queue owner and receipt scope
from the identity. The browser gateway rejects raw `mcp.*` actions.

Apply the current workspace and session checks before any receipt or turn
lookup. `AuthorizeTaskSessionPromptAccess` covers sends and receipt reads.
Turn control checks the exact pair and `session.control`. Interrupt also
requires prompt access. Verify `QueueIncarnationID` at admission or dispatch.
Map mismatched and invisible targets to the same not-found result as unknown
targets. A visible target with insufficient scope returns `FORBIDDEN`.

The session-bound peer catalog retains sender-task and parent-child authority.
Configuration, Office, automation, and coordinator catalogs lack the new tools.

## Public contract

`list_task_sessions_kandev` includes `session_incarnation_id` in each external
session summary. The external `get_task_conversation_kandev` accepts optional
`include_active_turn: true` for a named session. It returns `active_turn_id`
from the existing bounded message and turn snapshot when a turn is active.
Existing message filters and cursor pagination apply. A client refreshes these
IDs before it targets a successor session or turn.

The following tools require `task_id`, `session_id`, and `session_incarnation_id`.
These IDs address the exact session. Primary-session selection applies only to
existing read tools that already support it. For the two message tools, the
client message ID is scoped to the user and that session incarnation.

| Tool | Additional input | Result |
| --- | --- | --- |
| `send_task_message_kandev` | Nonblank `content`, `client_message_id` as a UUID, `delivery_mode` of `queued` by default or `interrupt`, and `expected_turn_id` for interrupt only | `status: accepted`, `client_message_id`, `queue_entry_id`, `replayed`. The first interrupt response also reports `dispatch_requested` or `deferred`. |
| `get_task_message_status_kandev` | `client_message_id` | `status: accepted` with `queue_entry_id`, or `status: not_found` when the caller's receipt is absent for the current identity. |
| `stop_task_session_kandev` | `expected_turn_id` | `success: true` and the task, session, and turn IDs. |

Validate field types and missing or unknown properties before dispatch. Apply
the normal user message byte limit. Reject invalid mode and turn combinations.
Use the existing typed MCP backend error formatter for errors. Use `CONFLICT`
for changed requests under the same client message ID and for stop requests with
a stale turn or overlapping cancellation. An interrupt send whose observed turn
changed is still accepted: it returns `status: accepted` with `deferred: true`
and leaves the entry to normal queue policy.

## Send and status

1. Normalize the text once. Check transport, caller scope, and session ownership.
   Derive a server queue ID from the caller, task, session, incarnation, and
   client message ID in a dedicated namespace. The ID stays stable across PAT
   rotation and differs across users and session incarnations. Reserve the
   namespace at public queue admission so a client cannot mint these receipts
   through the browser queue action.
2. Admit through the existing identified user queue path. Reuse
   `QueueMessageWithMetadataForSessionWithClientQueueID` and its atomic receipt.
   Include mode and expected turn in the admission fingerprint. Check the
   receipt before live promptability so a replay still succeeds after dispatch.
   Apply the existing task, session, and queue eligibility checks to first
   admission under the session admission guard. `WAITING_FOR_INPUT` and `IDLE`
   can accept direct follow-ups. `RUNNING` and `STARTING` can queue follow-ups
   when their existing admission rules allow it. Other states reject fresh sends.
3. Use the repository admission's `replay` result to decide whether to start
   dispatch. Publish a new admission to task chat through the existing queue
   status path. The delivery path records the message as user-authored text.
   Preserve the user queue owner from the request and avoid peer wrappers.
4. For a first send to an idle promptable session with an empty queue, offer
   the new entry to the existing single-entry dispatch path. Require the exact
   live incarnation, an empty active-turn observation, and the same new queue
   head under the dispatch guard. Use ordinary bounded turn admission for this
   user send. If admission must wait or a turn starts, retain the entry and
   use existing readiness triggers. The empty-turn path exits before the
   cancellation branch even when the runtime is busy without a turn row.
5. Busy and deferred sends use the existing FIFO reservation and readiness
   logic. Preserve Auto-run, Auto-merge, and workflow and capacity barriers.
   The initial idle dispatch can proceed when Auto-run is off. Auto-run still
   controls automatic delivery of pending entries.

Use a narrow read-only projection of the existing queue receipt for status.
Scope lookup to the same caller and incarnation as send. Return the recorded
admission and queue ID. Queue edits, merging, removal, and dispatch can change
the entry's current state. The receipt is evidence of acceptance at submission.
The transcript and existing queue presentation show later progress.

An exact retry can race an earlier HTTP request. The transaction settles both
through the same receipt. A missing receipt is an observation at read time.
If the client retries after a timeout, it resends the original arguments and
ID. It must discover a new identity before sending to a replacement session.
Retain receipts under the existing session cleanup and restart rules. Reuse
the current database tables and retention behavior.

## Turn control

**Stop.** After the pair and incarnation checks, call
`CancelAuthorizedTurn(sessionID, expectedTurnID)`. The orchestrator rechecks the
turn under its cancellation guard and binds cancellation to the observed prompt
activity. Return a conflict when the turn changes or another cancellation owns
the session. The scoped turn cancellation keeps the session available and
emits no workflow completion or new prompt.

**Interrupt with a follow-up.** Admit the text first. Use the returned first
admission result to offer that exact entry to the existing Send Now path.
Keep the interrupt entry independent of automatic merging. Match the accepted
entry's original content and session under the guard, so a concurrent edit or
manual merge cannot change the replacement text. The opt-in external path
passes the caller's expected turn into the same guard that fences Send Now's
cancel and dispatch. A stale turn, busy guard, or unavailable replacement leaves
the entry to the existing queue or claim recovery path. A live clarification
or permission barrier defers the replacement through the normal user flow.

The first tool result reports whether the dispatch was requested or deferred.
Receipt lookup and send replay confirm only message acceptance. A lost
response or backend restart never schedules a second interrupt. Existing Send
Now claim recovery governs work once that service claims the entry.

## Observability and compatibility

Use the current MCP action and error logs. Register send with
`wrapSensitiveHandler` to protect prompt content. Record bounded outcomes for
acceptance, replay, rejection, and deferred interruption.

Task and Office user messages use the same permission and lifecycle services as
their existing UI entry points. The existing provider and executor gates decide
whether to accept or deliver a prompt. Carry the expected turn through the
same cancellation path each runtime already uses. The feature adds text input
and turn control to the backend MCP surface. Client UI, streaming, provider
permissions, and task-wide lifecycle changes are separate capabilities.

## Related decisions

- [External MCP user session control](../../../decisions/2026-12-03-external-mcp-user-session-control.md)
- [Durable queue admission receipts](../../../decisions/2026-09-14-durable-queue-admission-receipts.md)
- [Built-in MCP tool policy](../../../decisions/2026-10-22-builtin-mcp-tool-policy.md)
