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

The ACP adapter translates schema 1.28 compaction and notice updates into existing
normalized streams. Message persistence, durable delivery, and turn lifecycle keep
their current owners. The usage-derived count in the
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

The [standard notice work order](../../../plans/acp-schema-1-28-adoption/task-04-provider-notices.md)
records the prerequisite for committing a notice with its delivery cursor.

`EventTypeSessionNotice` carries `SessionNotice{Severity, Title, Description}` through
`AgentStreamEventPayload` to `handleSessionNoticeEvent`. The handler creates one
`MessageTypeStatus` row with metadata `{variant, notice: true, text}`:

- `variant` is `info`, `warning`, or `error`; unknown values become `info`.
- `content` is the title and `text` is the description. `StatusMessage` already renders
  variant styling, plain text, and expandable details.
- The handler does not change session state, publish a failure, or enter
  `transient_retry` paths. `notice: true` excludes the row from failure-specific
  handling such as `isRetainedTurnFailure` and running-notice activity.

The notice has no provider identity. Exactly-once behavior therefore relies on the
durable delivery cursor. `agent_delivery_retention_proof.go` classifies the event as
projected state so its row remains recoverable. A test replays one delivered notice
across a reconnect and asserts one row. If the cursor does not provide that guarantee,
implementation stops and reports the gap instead of hashing notice text.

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

Emit `EventTypeCopilotManagedPluginsWarning` for a match from the bound live
session. Apply the existing load-replay suppression before publication. Route
the event before interruption, continuation, and assistant activity observers.
Its only attribution is the owning session. The agentctl journal records it
with an empty submission ID, and the backend assigns an empty turn ID.

This path handles one verified condition. A typed provider event can use it
when provider evidence identifies the same condition. Standard ACP `notice`
handling follows requirement 003 and the [ACP notice contract](https://agentclientprotocol.com/protocol/v1/prompt-turn#session-notices).

### Commit the first occurrence on the session

`task_session_messages` requires a turn foreign key. Store the warning on
`task_sessions` in the nullable `copilot_managed_plugins_warning_at` column.
The timestamp belongs to the Kandev session across executions and harness
generations. A backend-owned column keeps the value safe from full metadata
replacement. Existing sessions start with a null value.

Project the event through the canonical delivery transaction. Update the column
only where it is null and use the first event's receipt time. The update leaves
the activity timestamp alone. Commit the session value and inbox cursor together.
Repeats advance their own cursor and skip publication. Keep the retained event
eligible for pruning only after the existing projected-effect proof applies and
the stored session marker covers the event. The established [durability barrier](../../../decisions/2026-10-29-coalesced-delivery-durability-barrier.md)
still governs acknowledgements. A legacy stream uses the same conditional write
after the existing execution guards accept the event.

### Show the committed row

Publish the session ID and timestamp on the existing session-detail subscription
path after the first write commits. Include the optional timestamp in session
detail hydration for reconnects and restarts. Preserve it when an older snapshot
omits it. Scope both reads and broadcasts to the existing task authorization.

Render one local status row at the first occurrence using the transcript status
placement helper. Use a stable ID derived from the session and warning type.
When the first occurrence precedes the loaded history, place the row at the
start of the loaded transcript. Exclude that ID from divider placement. Read
cursors and unread badges continue to use persisted messages. User notifications
continue to follow turn completion, pending input, and failure events.

The row uses the inline Copilot interruption status as its visual precedent.
Use localized text, full-opacity `text-muted-foreground`, and a decorative icon.
Share the row across viewports and let the text wrap in the existing transcript
scroller. The composer stays available under the usual session rules.

Only the timestamp and warning type leave the runtime. Use the existing ACP
debug boundary for raw frames. Provider error details can contain remote URLs
or identifiers.

## Copilot skill prompt budget warnings

### Subscription and validation

Use the [Copilot vendor subscription](copilot-native-compaction.md#transport-prerequisite-and-negotiation).
Extend the launch request with the optional `copilot_skill_budget_warnings` bit.
Set it for task-session launches that qualify for Copilot native events and
have the warning projector. Forward it through the same executor paths as
`CopilotNativeSessionEvents`. The ACP adapter adds `session.warning` to that
subscription only when the bit is set. Older helpers ignore the bit. Older
backends omit it, so their launches keep the existing subscription.
The vendor path uses the current standard ACP capability set.

Accept a root `github.com/copilot/sessionEvent` notification of type
`session.warning` with `data.warningType` equal to `skill_budget`. Require a
nonblank `data.message` of at most 4 KiB. Use the existing native envelope size
and attribution rules. The provider sends the counts within that message.
Carry only its text in the typed `copilot_skill_budget_warning` stream event.
Keep the raw envelope within the existing ACP diagnostic boundary.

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

Use the session-scoped delivery path from requirement 008. The warning has
an empty turn ID, submission ID, prompt generation, and canonical message ID.
Process it before lifecycle activity and conversation projection.

On `task_sessions`, add `copilot_skill_budget_warning_at`,
`copilot_skill_budget_warning_text`, and `copilot_skill_budget_warning_revision`.
The conditional write sets the first receipt time once. When the text changes,
it replaces the text and increments the warning revision. Existing sessions
start with null warning data and revision zero. Preserve regular session
activity timestamps. Commit the warning and the delivery cursor in one
transaction. Identical reports advance only the cursor and delivery effects.
Recheck the session incarnation and active runtime execution under the warning
projection transaction. A delayed receipt from a superseded execution must not
change the session value, but it still projects so recovery does not replay it.
Mark that skipped receipt so retention can retire it without a session warning
value. Require the projected effect and either the session warning marker or the
skipped-receipt marker before pruning or retiring a warning receipt.
If a typed warning reaches the legacy stream, use the same conditional write
after the existing execution-owner guard and publish only a committed change.

Publish the committed `{first_at, text, revision}` through the session-detail
subscription. Include it in session detail hydration. Use the higher revision
when live and hydrated values overlap. A missing field from an older response
keeps the existing value. Scope reads and broadcasts through the owning task.

Render the status with the inline layout used for the managed plugin warning.
Use one row ID per session and condition. Use the transcript placement helper
with the first receipt time and exclude the row from unread calculations.
Render a localized label and plain-text provider details. The row stays
inside the transcript scroller on desktop and phone, with the composer in its
existing position. A narrow viewport wraps the details in the same row.

## Capability advertisement

`clientCapabilitiesForAgent` sets `Session.Notices` and `Session.Compaction` for every
agent. `clientCapabilitiesForInference` remains unchanged. Neither sets `Subagents` nor
`_meta.jetbrains.air`. Compaction and notice handling ship in the same change as
advertisement, because Claude replaces its tool-call and transcript fallbacks once it
sees the capability.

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

No schema change. Compaction entries are tool-call messages and notices are status
messages, both in existing tables. Rows created before this change keep their rendering.

## Security

Provider text is untrusted display content. Titles and descriptions render as plain text.
Summaries use the same markdown sanitization as agent messages.

## Observability

Existing raw and normalized ACP event logging covers both flows. No new metrics.

## Related decisions

- [ACP compatibility dialects](../../../decisions/0044-acp-agent-compatibility-dialects.md)
- [agentclientprotocol codex-acp](../../../decisions/0034-agentclientprotocol-codex-acp.md)
