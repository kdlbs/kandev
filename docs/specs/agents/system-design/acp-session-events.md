---
status: draft
system: agents
requirements:
  - REQ-AGENTS-ACP-SESSION-EVENTS-001
  - REQ-AGENTS-ACP-SESSION-EVENTS-002
  - REQ-AGENTS-ACP-SESSION-EVENTS-003
  - REQ-AGENTS-ACP-SESSION-EVENTS-004
  - REQ-AGENTS-ACP-SESSION-EVENTS-005
  - REQ-AGENTS-ACP-SESSION-EVENTS-006
  - REQ-AGENTS-ACP-SESSION-EVENTS-007
  - REQ-AGENTS-ACP-SESSION-EVENTS-008
  - REQ-AGENTS-ACP-SESSION-EVENTS-009
---

# ACP Session Events System Design

## Purpose and boundaries

The ACP adapter translates schema 1.28 compaction and notice updates into normalized
streams. Native adapters can also report session notices. The Agents system owns
normalization, Tasks owns storage, and chat consumes the committed view.
The usage-derived count in the
[context compaction count](../../ui/requirements/context-compaction-count.md)
contract does not change through standard timeline events.
The [Copilot native design](copilot-native-compaction.md) defines a separate evidence-driven counter path.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-AGENTS-ACP-SESSION-EVENTS-001` | [SDK pin](#sdk-pin) |
| `REQ-AGENTS-ACP-SESSION-EVENTS-002` | [Compaction as a tool-call stream](#compaction-as-a-tool-call-stream) |
| `REQ-AGENTS-ACP-SESSION-EVENTS-003` | [Notices as status messages](#notices-as-status-messages) |
| `REQ-AGENTS-ACP-SESSION-EVENTS-004` | [Capability advertisement](#capability-advertisement) |
| `REQ-AGENTS-ACP-SESSION-EVENTS-005` | [acpdbg](#acpdbg) |
| `REQ-AGENTS-ACP-SESSION-EVENTS-006` | [Copilot interrupted-call recovery](#copilot-interrupted-call-recovery) |
| `REQ-AGENTS-ACP-SESSION-EVENTS-007` | [Routine Copilot plugin notices](#routine-copilot-plugin-notices) |
| `REQ-AGENTS-ACP-SESSION-EVENTS-008` | [Copilot managed plugin refresh warnings](#copilot-managed-plugin-refresh-warnings) |
| `REQ-AGENTS-ACP-SESSION-EVENTS-009` | [Copilot skill prompt budget warnings](#copilot-skill-prompt-budget-warnings) |

## SDK pin

`apps/backend/go.mod` replaces `github.com/coder/acp-go-sdk` with
`github.com/kdlbs/acp-go-sdk v0.13.6-0.20261101161427-70cc752b95c6`. Fork PR #7 was
squash-merged, so the previous PR-head pin is not an ancestor of fork `main`.

## Compaction as a tool-call stream

Compaction uses the tool-call stream because that path already provides in-place
upsert, persistence, durable replay, retention, and end-of-turn settlement.

`streams.ToolKindContextCompaction` carries `ContextCompactionPayload`:

| Field | Source |
| --- | --- |
| `compaction_id` | `compactionId` |
| `status` | `in_progress`, `completed`, `failed`, `cancelled`; other values become `in_progress` |
| `summary` | `summary` text blocks, or accumulated `compaction_summary_chunk` text |
| `error` | `error` |
| `trigger`, `pre_tokens`, `post_tokens`, `duration_ms` | `_meta.contextCompaction`, read defensively |

`apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_events.go`
owns the conversion:

1. The first update for an unknown identity emits `EventTypeToolCall` with the tool
   call ID `compaction:<session>:<compactionId>`.
2. Later updates and chunks mutate the stored payload and emit `EventTypeToolUpdate`.
3. `Optional[T]` semantics apply: omit keeps, null clears, and a value replaces. An
   empty summary list also clears the summary.
4. The summary is capped at 64 KiB of retained text, and the payload uses the existing
   display-budget preparation. A chunk for an unknown identity is dropped.

Non-Claude dialects read only the standard fields. Reading `_meta.contextCompaction`
is safe for all agents because absent or invalid fields leave the values empty.

`handleACPUpdate` adds compaction and notice updates to its load-replay suppression
list. Compaction events do not touch `usageTracker` or context-window persistence.

### Web rendering

`message-renderer.tsx` matches `metadata.normalized.kind === "context_compaction"`
before the generic tool renderer and renders `ContextCompactionMessage`. The component
derives "active" from the payload status and containing turn, as
`isSubagentEffectivelyActive` does, so a stale in-progress row stops appearing active.
The summary renders through the existing bounded markdown preview. The turn group treats
the row like a subagent card, so it stays visible at the top level. Copy uses `t()` in
all seven locales.

## Notices as status messages

### Provider input and identity

`streams.EventTypeSessionNotice` carries a typed `SessionNotice` with severity,
title, optional description, and an optional recognized condition. The adapter
normalizes and bounds only user-facing fields. Unknown severities render as info.
The authenticated execution supplies the agent type and the session owner.
Provider metadata cannot supply a Kandev row key.

- Use the standard ACP `notice` shape for Claude model fallback, Codex ACP
  warnings, and other compatible ACP agents. Each advisory has an occurrence
  identity supplied by its durable delivery receipt.
- Native Codex `warning` notifications qualify with an explicit `threadId`
  matching the bound root thread. Handle them before updating turn state.
  Process-scoped warnings require a separate ownership contract.
- Route structured Copilot advisories through the Copilot dialect. Copilot
  provides a categorized, display-ready `message`. Require an eligible root
  `session.warning` with a nonblank `warningType` and bounded message. The two
  recognized conditions below use stable keys. Other advisory categories use
  occurrence keys and the shared warning label.

Use the ordered ACP worker and its binding barrier for notices received before
the native session is bound. Stage bounded data and release it only for the
bound owner. For native Codex, accept an explicitly identified warning
received during thread start or resume after the response confirms its thread.
Suppress provider history replay at session load. Live resume
uses the open binding window with the same ownership checks. Prompt responses
and explicit error, retry, and approval events own lifecycle decisions.
Copilot's `policy_blocked` category, request-linked warnings with
`originatingMessageId`, and warnings with a `remediation` action fall outside
the default advisory mapping. Use only display text from the eligible shape.
[Copilot warning schema](https://github.com/microsoft/copilot-sdk/blob/main/nodejs/src/generated/session-events.ts#L3652-L3716)

### Persist and publish the notice

Put session notices on the session-scoped delivery path before activity and
turn processing. Their turn, submission, prompt, and message identities are
empty. `task_session_messages` requires a turn foreign key. Use a session-owned
`task_session_notices` table with a key unique within the session and a foreign
key that follows session deletion. Store the agent type, condition if any,
severity, bounded title and description, first receipt time, and revision.

Build a recognized condition key from the verified agent type and condition.
Build an occurrence key from the journal stream ID and sequence. Equal text has
no identity authority. An unchanged condition advances its receipt without
rewriting the row. Changed advisory details increment the revision and preserve
the first receipt time. The managed-plugin condition keeps its first value.

Update the notice, the projection effect, and the delivery cursor in one
transaction. Recheck session incarnation, harness generation, and execution
ownership using the existing warning projection locks. A stale receipt records
a skipped projection. Retention requires a projected effect and either its
session notice key or a skipped marker. Journal release follows the existing
[durability barrier](../../../decisions/2026-10-29-coalesced-delivery-durability-barrier.md).
The repository backfills recognized legacy warning values and accepts old
warning event tags from retained journals. Its compatibility inputs share the
same condition keys.

Publish a changed, committed row on the task-authorized session-detail
subscription as `session.notice_changed`. This publication carries only
presentation data and may follow a valid recovery projection even when recovery
suppresses lifecycle callbacks. Include the same rows in authorized session
detail reads and their ETag. Reads supply the committed values after a dropped
publication, reconnect, or restart.

### Render the session view

Merge hydrated rows and live events by notice key and revision. An omitted
collection from an older response carries no notice authority. When an older
snapshot carries Copilot's previous warning fields, normalize them to the
same condition keys before merging. Insert each row
using the shared transcript status placement helper and its first receipt time.
Keep its key outside message read cursors and unread-divider selection.

Reuse the inline Copilot warnings and `StatusMessage` severity styles for one
shared renderer. Kandev labels use the locale catalog. Provider text renders as
plain text and wraps in the existing transcript scroller on desktop and phone.
Use that scroller as the only scroll owner for the row. The notice has no action
control, so the existing composer remains the task's action surface.

See the [session notice plan](../../../plans/provider-session-notices/plan.md)
for the provider compatibility matrix and verification.

## Copilot interrupted-call recovery

### Recognize the ACP sequence

Copilot CLI 1.0.114 replays a pending `tool_call` during `session/load`. On the
first `session/prompt` it sends a failed `tool_call_update` with
`rawOutput.code: interrupted`, then an ID-less warning `agent_message_chunk`.
The [fix plan](../../../plans/copilot-interrupted-tool-notice/plan.md#evidence)
records the captured order and the qualified warning text.

During load, the ACP notification worker keeps one possible pending question
ID for the loading session. The exact title is
`kandev-ask_user_question_kandev` with `kind: other`. Use the existing Core MCP
delivery evidence to confirm the server. A terminal replay update clears its ID.
Competing pending IDs make the question identity uncertain. Replay follows the
normal suppression path.

Use this evidence during the first sent prompt after a successful load, scoped
to the native session and prompt generation. Match the exact single-chunk
warning template and a preceding failed update with a call ID and
`rawOutput.code: interrupted`. Use the clarification classification only if
the warning covers one call and the single observed failed ID matches the question.
Use the generic classification for other or uncertain calls. One question ID,
one failed call ID, and ambiguity flags suffice.

The existing load and prompt boundaries own the lifetime of this state. A
replacement, failed load, or the end of the first prompt clears it. Unrelated
session updates do not clear interruption evidence. Assistant content or a new
tool start closes the matching window. The Copilot dialect owns the literal
checks. Unrecognized frames follow regular ACP conversion.

### Project the status before the reply

Keep the original warning in `Text` on the existing `message_chunk`. Mark it
with `AgentEvent.Data.copilot_interruption_notice` set to `clarification` or
`tool`. Existing stream publication forwards the map. A peer that ignores
the field still receives the full warning as text.

Use a separate kind in the existing canonical message ID builder so reply
chunks stay in their own row. The canonical message insert uses
`MessageTypeStatus` for the marked chunk and copies the same field into
message metadata. The existing write commits the row and cursor together.
Resolve the owner from the event's prompt generation. Use the owned prompt turn
for placement and retain the text fallback if turn ownership is unavailable.
An unowned notice keeps its original text as a regular message.

Publish the committed row through `publishCanonicalMessageEvent`. For legacy
streams, use the existing `CreateSessionMessageIdempotent` path with a key
derived from session, execution, and prompt generation. Route the marked chunk
before assistant text buffering and activity accounting. Skip and Send follow
the existing clarification and prompt paths.

### Render the notice inline

`StatusMessage` selects the notice using the stored classification. A localized
summary uses `text-muted-foreground` at full opacity on the transcript
background. A labeled inline Details control shows the original warning as
wrapping plain text.
The shared row follows the disclosure pattern in `ContextCompactionMessage`.
One short recovery paragraph fits the existing transcript scroller. The row
shares disclosure state and localization across viewports. On phone and coarse
pointers Details has a 44px or larger hit area and wraps below the summary when
needed. Desktop retains a compact control and a visible keyboard focus state.

Status persistence uses `task_session_messages`. Existing notification tracing
records the marked event on the same authorized session path. The marker and
status content carry the fixed warning and classification. Tool inputs, raw ACP
metadata, and raw provider output stay within the existing transport boundaries.

## Routine Copilot plugin notices

Register a notification predicate on the Copilot dialect. Match only text in an
`AgentMessageChunk` with a nil `MessageId`. Compare the original text against
the two case-sensitive patterns in requirement 007. Evaluate dialect suppression
once before the interruption observer. Skip the observer for suppressed frames.
Keep the existing replay fast path and live suppression path. For a live Copilot
match, record the notice at debug level and emit no message event.

## Copilot managed plugin refresh warnings

### Recognize the warning before prompt handling

Copilot reports this condition natively as `session.warning` with
`warningType: managed_plugins`. Its ACP fallback is a single text chunk with
an omitted `messageId`. Match the fixed continuation wording and marketplace
failure form from a sanitized frame in the Copilot dialect. Anchor the match to
the full warning shape. Treat the remote-specific details as opaque input.

The native event and the verified fallback normalize to the same
`managed_plugins` condition on the [session notice path](#notices-as-status-messages).
Use the localized label and first receipt time. Keep remote URLs and identifiers
inside the existing ACP diagnostic boundary. Translate the former
`copilot_managed_plugins_warning` event into the same key during delivery
replay, and backfill the condition from its existing session timestamp.

## Copilot skill prompt budget warnings

### Subscription and validation

Use the [Copilot vendor subscription](copilot-native-compaction.md#transport-prerequisite-and-negotiation).
Add `session.warning` to that subscription for task-session launches that
qualify for Copilot native events and negotiated session notice delivery.
Forward the notice capability through the executor launch paths. Translate the
old `copilot_skill_budget_warnings` opt-in into the legacy event shape when
an older backend requests it.

Accept a root `github.com/copilot/sessionEvent` notification of type
`session.warning` with `data.warningType` equal to `skill_budget`. Require a
nonblank `data.message` of at most 4 KiB. Use the existing native envelope size
and attribution rules. The provider sends the counts within that message.
Normalize the text to a session notice with condition `skill_budget`. Keep the
raw envelope within the existing ACP diagnostic boundary.

### Startup binding and echo consumption

The update worker owns one pending echo. Set it for an accepted warning and
compare it with the next provider notification in the shared adapter FIFO.
Consume that notification only if it is an `agent_message_chunk` for the
same native session, has no message ID, and contains one text block.
The text must equal `Warning: ` followed by the exact native message, including
provider whitespace. Clear the candidate after examining that notification,
including on mismatch. Process every unpaired chunk through the existing
notification path.

The pair can arrive before the `session/new` response. During creation, stage
the warning in the bounded native binding buffer and match its echo on receipt.
Publish buffered warnings at the binding barrier only for the native ID of
the successful response. Arm the candidate only if the buffer accepts the
warning. A barrier can carry an unconsumed candidate into the live session
only when it binds the same ID. Clear candidates on failed binding, native
session replacement, replay, and connection close. The buffer flush publishes
the warning without rearming its echo.
A session restore that uses `session/resume` has no history replay, so keep the
live binding window through its response. Only `session/load`, including the
method-not-found fallback, suppresses replay. Drain queued live notifications
before switching a resume fallback to replay suppression, and clear a failed
resume at the FIFO barrier.
Reject unqualified warnings before they occupy binding slots. On warning buffer
overflow, keep the ordinary chunk path. Reserve the compaction coverage marker
for dropped compaction or usage evidence, including buffer truncation.

Match the echo before interruption, continuation, and assistant activity
observers. Use the current live native identity for warnings after binding.
Session history replay follows the existing load suppression. Keep the last
committed status available throughout restore.

### Session projection and presentation

Use the [session notice path](#notices-as-status-messages) with replaceable
details and a localized skill-budget label. Backfill the existing warning
timestamp, text, and revision into the condition row. Translate former
`copilot_skill_budget_warning` events into the same condition during replay.

## Capability advertisement

`clientCapabilitiesForAgent` sets `Session.Compaction` for interactive ACP
agents. It sets `Session.Notices` when the launch has a journal stream and the
backend can project and read notices. The optional launch capability defaults
to false on older backends and helpers. Send the previous Copilot opt-in
alongside the new capability for helpers that support only the Copilot event.
Utility and probe capabilities omit both properties. Claude's fallback
depends on advertisement, so enable the capability with the persistence and
rendered view.

There is no release toggle. The events are additive, agents that ignore the capability
keep today's frames, and handling is per update. A failure in conversion logs and drops
that update without affecting the stream.

## acpdbg

`--client-capabilities '<json object>'` is parsed in `cmd/acpdbg/main.go` before spawn
and passed as `RunConfig.ClientCapabilities`. `initializeParams` shallow-merges it over
the defaults, then applies `--air-capabilities` under `_meta` without discarding other
`_meta` keys. `Prompt` selects a model through `session/set_config_option` when the
`session/new` response has a `model`-category select option, using the existing
`extractSelectConfigOption`. Otherwise it calls `sendSetModel`.

## Failure and recovery

Unknown severities and statuses degrade as defined above. Malformed updates decode to an
empty SDK union, reach `convertNotification` without a matching case, and keep today's
"unhandled ACP session notification" warning.

## Persistence

Compaction entries use existing tool-call messages. The session notice table
owns advisory rows, including backfilled Copilot warning values. Existing
assistant messages keep their history.

## Security

Provider text is untrusted display content. Titles and descriptions render as plain text.
Summaries use the same markdown sanitization as agent messages.

## Observability

Existing raw and normalized ACP event logging covers both flows. No new metrics.

## Related decisions

- [ACP compatibility dialects](../../../decisions/0044-acp-agent-compatibility-dialects.md)
- [agentclientprotocol codex-acp](../../../decisions/0034-agentclientprotocol-codex-acp.md)
