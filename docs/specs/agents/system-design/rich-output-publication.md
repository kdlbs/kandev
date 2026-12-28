---
status: draft
system: agents
requirements:
  - REQ-AGENTS-RICH-OUTPUT-PUBLICATION-001
---

# Durable rich output publication

## Boundary and mapping

[Publication decision](../../../decisions/2026-12-27-rich-output-publication.md).
REQ-AGENTS-RICH-OUTPUT-PUBLICATION-001 .1 and .2 govern admission and recovery,
.3 governs replay, .4 governs activity. Retain the [catalog contract](agent-rich-output.md)
including json-render, snapshot limits, provenance checks and file authorization.

## Execution binding and rollout (.6)

Negotiate a versioned publication capability during built-in attachment.
Enable only on fresh Task or Office executions where the backend supports
publication receipts and the authenticated agentctl advertises the publisher,
ordered durable journal and projection acknowledgement. Set the negotiated mode on the immutable instance
launch configuration beside the MCP profile. Persist the decision on each
publication and provider echo in the journal and transcript. Recovery uses
the original markers and never recomputes them from the current workflow. Absence, including old remote executors and pre-upgrade live
executions, means legacy echo mode until a new execution. Never infer support
from provider name, reconnect or backend upgrade. A publisher losing the
required capability fails closed. Probe the connected backend for receipt
support before admitting each card to the agentctl journal. Unknown,
unsupported or timed-out probes fail before publication, so an older backend
cannot accept and acknowledge a card event it cannot project. Never switch
modes within an execution.

Before a backend rollback, stop new rich-output calls on affected executions
and let in-flight publications finish. Confirm their receipts or replay pending
journal entries through a compatible backend before the rollback. The probe
protects calls made after an older backend is active; deployment ordering must
also protect a backend switch during an in-flight call.

The authenticated agentctl delivery protocol also carries
`X-Kandev-Rich-Output-Projection: 1` on WebSocket and durable HTTP delivery
requests. A publication-enabled agentctl rejects a missing or unsupported
projection version with HTTP 409 before reading or acknowledging journal
records. The backend client sends this marker on each supported delivery path.
An older agentctl ignores the unknown header, but the backend enables
publication only after the helper advertises the required capability. During a
backend rollback, the marker makes an older backend fail closed against an
already-enabled helper; journal entries remain pending for a compatible reader.
The mode is never downgraded automatically.

Keep the tool non-destructive. Set ReadOnlyHint false because publication
writes chat, and idempotent hint false because a second client invocation
is distinct. Check discovery and approval behavior on both bindings.

## Admission, ordering and recovery (.1, .2 and .5)

1. In showRichOutputHandler keep validation ahead of file reads. Derive task,
   session, execution, submission, generation and turn from authenticated
   binding, using workflowInvocationIDFromContext where available. Track a
   foreground submission only when dispatch runs. With no foreground submission,
   bind to the authenticated execution session and fence against intervening
   prompt starts or terminals. Project with no generation or submission so
   canonical delivery finds or creates a continuation turn. When the request
   carries an invocation, verify a direct match or a stored continuation
   in that same session before reporting success. Reject ambiguous, cancelled,
   stale or caller-selected authority before admission. Resolve bounded CSV
   once per invocation. Validate the envelope again at projection.
2. Mint an opaque server UUID once per accepted handler invocation, including
   stateless MCP requests (2026-07-28). Carry it and the frozen input/result
   through internal retries and durable replay. Scope the deterministic message
   ID to the bound session, execution, turn and UUID. Enforce unique insertion
   and check scope and canonical payload digest on conflicts. Concurrent retries
   return the stored winner. Never derive identity from RPC ID, connection,
   content or ACP call ID. A new client call is distinct even with reused IDs.
   After an ambiguous reply recover by reading history, never auto-resubmit.
3. Reuse the ordered agentctl journal path of Manager.PublishPostedMessage.
   Add a trusted publication event and serialize its admission with forwardUpdates
   for that generation. Drain already received chunks before appending the
   event, without requiring an echoed call. The journal sequence defines the
   cut. Text arriving later starts a new segment even if authored earlier.
   Freeze the character count per top-level protocol message at each card.
   A cumulative replacement updates only the suffix beyond that offset.
   If a shorter replacement is a real correction instead of a partial snapshot,
   the count-only boundary cannot distinguish it and may trim later new text
   until the original prefix length is reached.
   Keep the same split and echo marking while draining shutdown updates.
   Reject pre-admission cancellation. Once durably appended the journal owns
   recovery, independent of caller cancellation. Never append a second event
   for an uncertain write without checking its invocation ID.
4. Treat publication as a canonicalDeliverySegmentBoundary in
   agent_delivery_projection.go. Project earlier chunks before the card,
   rotating the message ID for later chunks. On the live path drain coalesced
   text and seal the matching turn buffer as at a top-level tool call.
   Reuse manager_streaming.go and the canonical transaction. Skip the
   legacy text-save path for previously projected rows. On failure retain the segment for retry and never acknowledge past
   it. Keep child streams isolated. Echoes cannot create another card boundary
   for an already projected publication. Retry projection in sequence.
5. The canonical writer inserts one completed agent tool_call with trusted
   provenance, arguments and snapshot through the existing conversation
   transaction and broadcast path on both databases. No new user turn or
   task effect. Fence the original binding at admission and preserve it on
   replay. Only server-created events may carry publication authority.
   Register an internal publication receipt action in pkg/websocket/actions.go
   and mcp/handlers/handlers.go. It confirms the committed message by verified
   scope and invocation, never inserts a second row. Query after projection
   acknowledgement, outside stream locks. Return normal MCP success only
   for a confirmed row. On timeout disclose uncertainty and direct the caller
   to history. Before admission, storage failure yields no card. After admission,
   pending projection resumes from the journal even after restart.
6. Reconcile missed broadcasts by sequence and transcript resync. Keep normal
   retention. Log opaque IDs, sequence, mode, outcome and latency only.

## One presentation per publication

Treat the durable row as a standalone transcript item using the existing
tool_call renderer and history API. In publication-enabled turns mark provider
reports of the bound rich-output tool as activity at ingestion, independent of
arrival order. Exclude these echoes from native composition dispatch, markdown
alias registration and duplicate completion cards, including on replay. Keep
pending activity and failed disclosure. Preserve unrelated tools. Trust only
server-assigned ownership fields. Unknown shapes stay ordinary activity.
Never deduplicate by title or content. Without an echo the publication alone
must render. A legacy turn has no new ownership marker and follows its current
renderer. Do not rewrite old rows or infer provenance from titles.

Reuse existing disclosure, accessible error details, viewer, sandbox alias
checks and session-scoped file reads. Task and Office use the same presentation.
On phones the Office task gives the transcript the full content width.
Place properties below the task in the same scrolling pane and retain access
to both advanced controls through compact labelled controls. Keep the desktop
properties column. Check the report bounds inside the phone viewport. Expired file references
degrade per card. No file bytes or raw CSV enter messages.

## Transport conformance

Expose a small verified interpreter from the existing acp package to ACP
v1 and its existing acpv2 importer before generic execute classification.
Keep provider-specific trust decisions at the adapter. Map native app-server
typed MCP items to the same streams.NewMCPTool representation. Merge only
matching live session, generation and call IDs, retaining complete arguments
when a result arrives alone. Retire on terminal status, cancellation or session
change. Do not revive retired calls. Invalid or foreign input cannot acquire
built-in authority. Reuse existing Codex marker, Antigravity session provenance
and provider-specific rules in the catalog design. Exercise both transport
versions with the same sanitized frames, including a real execute negative.
