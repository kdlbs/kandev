---
status: current
system: agents
requirements:
  - REQ-AGENTS-ACP-SESSION-EVENTS-012
  - REQ-AGENTS-ACP-SESSION-EVENTS-011
  - REQ-AGENTS-ACP-SESSION-EVENTS-010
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
- For an eligible root `managed_connectors_unavailable` warning, keep the
  original message as the notice title and retain its per-receipt identity.
  Pass the same unmodified message to the [startup binding and echo
  matcher](#startup-binding-and-echo-consumption) used for `skill_budget`.
  Only these two exact categories can arm the matcher, after the active
  session or pending binding buffer accepts the notice. All other categories
  leave subsequent assistant text untouched.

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
Build an occurrence key from the journal stream ID and a fixed-width sequence.
An unchanged condition advances its receipt without rewriting the row. A new
skill-budget description increments the revision and preserves the first
receipt time. The managed-plugin condition keeps its first value.

Update the notice, the projection effect, and the delivery cursor in one
transaction. Recheck session incarnation, harness generation, and execution
ownership using the existing warning projection locks. A stale receipt records
a skipped projection. Retention requires a projected effect and either its
session notice key or a skipped marker. Journal release follows the existing
[durability barrier](../../../decisions/2026-10-29-coalesced-delivery-durability-barrier.md).
Backfill the released managed-plugin warning timestamp. Map its retained event
tag to the same condition key during replay.

Publish a changed, committed row on the task-authorized session-detail
subscription as `session.notice_changed`. This publication carries only
presentation data and may follow a valid recovery projection even when recovery
suppresses lifecycle callbacks. Include the same rows in authorized session
detail reads and their ETag. Include the active session in task boot state and
the authorized sessions in the quick-chat boot and resync payloads. Reads
supply the committed values after a dropped publication, reconnect, or restart.

### Startup model warnings

For AC-AGENTS-ACP-SESSION-EVENTS-003.9 through 003.12, Agents owns provider
interpretation and settings settlement. Preserve [executor authority](../../../decisions/2026-08-15-executor-authoritative-model-selection.md)
and [explicit recovery](explicit-resume-settings.md).

#### Identify a candidate

Use [provider dialects](../../../decisions/0044-acp-agent-compatibility-dialects.md)
and carry optional internal evidence (recorded and provisional model IDs)
alongside the original validated notice through the journal. Keep the condition
empty for per-receipt identity. Invalid evidence leaves the notice intact.
Provider metadata cannot set visibility or ownership.

Prefer documented structured signals. For Codex ACP match the complete observed
warning title, with two distinct bounded IDs in backticks and a recommendation
repeating the recorded ID. Reject extra advice, a description, malformed IDs
or other severity. Keep that text rule local to Codex. Never infer a mismatch
from generic fallback text, assistant output or another dialect's wording.
Preserve binding, load replay exclusion and raw diagnostics.

Both ACP versions use the same Codex-specific title check. ACP v2 can
receive a plain warning without structured model metadata. Preserve valid
structured evidence and never use a text match to override conflicting or
malformed model evidence. Other providers retain their existing handling.

#### Decide once per occurrence

Open a configuration window before native start or restore, including automatic
and manual resume. Scope it to the session incarnation, execution, delivery
stream and startup attempt. Capture the effective request after runtime override
precedence and before fallback. Serialize admission and settlement per attempt.
Register pending work before projection, release the state lock before I/O
and recheck the decision after commit in case settlement raced the insert.
A late receipt may use the completed decision only with proof of the same
startup origin. Otherwise deliver immediately. Never block stream processing
on a future model event.

For notices staged during native start or resume, capture the operation ID and
binding phase when the notification enters the adapter queue. A notice queued
before a restore cannot acquire that restore's origin when the worker processes
it later. Use the host attachment attempt from the operation context and match
it to the accepted operation returned to the lifecycle window. Keep this ID
separate from the lifecycle attempt key. Carry it with recognized model
evidence through binding, normalization and the durable journal. Clear staging
identity on success, failure and replacement. Never derive it from provider
fields or assign it at processing or queue-drain time.

After readiness, a delayed live occurrence with this matching origin can use
the same settled decision as a timely occurrence. Preserve ordinary delivery
for later live notices even with identical text and session ID. Missing or
stale origin cannot authorize late suppression. A staged occurrence whose
origin names a replaced operation cannot enter a successor window, even before
that successor accepts its own operation. Keep the existing replay checks and
committed visibility. Arrival time at SQL cannot establish when the adapter
received the warning.

In ACP v2, the pending session attachment owns its staged live updates.
Associate its host attempt ID only with recognized root notices staged for
that attachment and released on successful commit. On resume this excludes
history before replay completion. Discard failed attachment state and never
stamp ordinary updates after commit, even for the same native thread.

Cover immediate `AgentExecution.SettleConfigOptions` in
`publishSettledConfigOptions` and deferred `SetModelStateApplyingSettlement`
in `manager_events.go`. Native resume success precedes configuration.
Require successful settings application and fresh provider evidence of the
final live model from this attempt. Use an authoritative config response or
current-model update tied to the applied selection. Exclude optimistic writes,
display-only values, catalogs, old snapshots and conflicting evidence.

Hide only when recorded, requested and confirmed IDs all agree. Preserve the
warning on fallback, skipped overrides, a different selection or failure.
Close admission by prompt dispatch or ready-for-input at the latest. If proof
still lags then, expose the warning and keep that decision. Close on error,
timeout, cancellation or replacement too. Add no timers or prompt gates.

#### Durable visibility

In `projectSessionNoticeTx` keep the existing receipt, effect and cursor
transaction. Add an internal visibility field to `task_session_notices`
defaulting to visible for existing and ordinary rows, plus a pending attempt
key. Pending and suppressed rows retain their occurrence keys as retention
proof. Exclude both from single and batch reads and changed callbacks.
This lets later events advance without losing an accepted warning on a crash.

Resolve only pending rows for the matching owner and attempt in an idempotent
transaction. Keep original text and receipt time. Publish newly visible rows
after commit through `session.notice_changed`. Both desktop and mobile reuse
existing rendering and hydration. Keep internal fields off the wire. Leave
prior visible history alone. Stale receipts still follow the skipped rule.

Recover abandoned pending rows as visible for surviving sessions before
hydration, without borrowing successor settings or reviving deleted sessions.
Retry failed writes through existing recovery. Log decision reasons without
copying provider text.

### Render the session view

Merge hydrated rows and live events by notice key and revision. Retain the
current collection when an older response omits it. Normalize a legacy managed
plugin timestamp to its condition key. Order the merged rows by first receipt
time and key. Use those rows in the shared transcript status placement helper.
Keep its key outside message read cursors and unread-divider selection.

Reuse the inline Copilot warnings and `StatusMessage` severity styles for one
shared renderer. Kandev labels use the locale catalog. Provider text renders as
plain text and wraps in the existing transcript scroller on desktop and phone.
Use that scroller as the only scroll owner for the row. Disclosing details
does not send an action to the agent.

For 003.14 and 003.15, `StatusMessage` passes the notice's `agent_type`
through to `SessionNoticeMessage`. The existing projection retains the
provider title but not the native warning type. Match only `copilot-acp`,
severity `warning`, empty or absent condition and description, and this exact
provider title (never translated or matched against assistant text):

> Connected Connectors could not be loaded; existing local and self-hosted MCP servers remain available.

Use the same predicate for live and hydrated notices. Fall back to ordinary
rendering on any mismatch so new provider details stay visible. Do not change
receipt identity, echo handling, storage, or severity.

Keep the triangle visible in muted foreground beside the localized summary.
Use a single full-row disclosure button with visible Show details / Hide
details text, focus styling and expanded state. Keep expansion local to the
notice row, initially closed. Indent the explanation below the button. On
phones let text wrap and keep a minimum 44px touch target without adding a
drawer or another scroll region.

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
an omitted `messageId`. Match the exact prefix
`Warning: Some plugins required by your organization admin could not be prepared`
at the start of the trimmed chunk. The prefix qualifies the entire chunk.
For earlier warning forms, match the fixed continuation wording and the
known marketplace failure shape.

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
Forward the notice capability through the executor launch paths.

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
method-not-found fallback, suppresses replay. Check the bound session before an
idle resume opens a binding window. Drain queued live notifications before
switching a resume fallback to replay suppression. Clear a failed resume at the
FIFO barrier.
Reject unqualified warnings before they occupy binding slots. On warning buffer
overflow, keep the ordinary chunk path. Reserve the compaction coverage marker
for dropped compaction or usage evidence, including buffer truncation.

Match the echo before interruption, continuation, and assistant activity
observers. Use the current live native identity for warnings after binding.
Session history replay follows the existing load suppression. Keep the last
committed status available throughout restore.

### Session projection and presentation

Use the [session notice path](#notices-as-status-messages) with replaceable
details and a localized skill-budget label.

## Capability advertisement

`clientCapabilitiesForAgent` sets `Session.Compaction` for interactive ACP
agents. It sets `Session.Notices` when the launch has a journal stream and the
backend can project and read notices. The optional launch capability defaults
to false on older backends and helpers.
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

Live ACP inputs use the existing raw and normalized event logs and traces.

## Related decisions

- [ACP compatibility dialects](../../../decisions/0044-acp-agent-compatibility-dialects.md)
- [agentclientprotocol codex-acp](../../../decisions/0034-agentclientprotocol-codex-acp.md)

## Keep session setup and names compatible

Delivered for REQ-AGENTS-ACP-SESSION-EVENTS-010 by the [delivery plan](../../../plans/acp-schema-upgrade/plan.md).

Use v1 session/options only for a configuration-only utility probe with advertised support, known config-based model discovery, no requested mode/model, no dependency on legacy setup fields and no ZCode credential check. Send cwd and supported additional directories, with sessionId only for an existing target. For missing required data or method-not-found use the existing setup probe. Propagate auth and transport failures. Preserve setup then mode/model selection for dependent probes. Utility discovery remains v1. The v2 SDK exposes options for callers without expanding utility negotiation.

The ordered setters after setup are the only path in use. Sending settings with setup is not built, because the extra options request [costs more than it saves](../../../plans/acp-schema-upgrade/task-08-settings.md#results). The rules below apply if it is added later.

Lifecycle owns ordered explicit choices for the current launch. Resolve only supported config IDs from the existing option mapping and deduplicate by ID before setup. Never translate an ambiguous legacy model or mode. On resume/load send only fresh explicit overrides, never replay defaults over restored values. Only send arrays to capable peers. Compare each requested value with the setup snapshot. Suppress later SetModel, SetMode and SetConfigOption for confirmed entries. Reconcile a mismatch against refreshed valid choices once, report unsupported choices, and read back uncertain outcomes before retry. Never blindly repeat setup. Preserve the old setter path for unsent choices. Speed uses the existing selector and provider labels.

After an authorized local RenameSession write and broadcast, forward the trimmed, 120-rune-limited nonempty label once over an existing capable connection for that native ID. An inactive target may share a live connection. Skip absent processes and local clears without queuing. Serialize by session and ignore stale acknowledgements. Keep session_info_update separate from explicit tab labels in both adapters. A live root update may also satisfy the [pending task-title contract](../../tasks/system-design/agent-generated-titles.md). Never write it back through RenameSession. Local labels win over normalized titles. A remote failure leaves local success intact with a sanitized diagnostic. Route explicit MCP spawn labels through the same path. Do not send generated labels.

## Route stable instructions separately

No client is qualified for REQ-AGENTS-ACP-SESSION-EVENTS-011, so every session uses the existing prompt path. See the [assessment](../../../plans/acp-schema-upgrade/task-16-context-routing.md#results). The rules below apply before any client is qualified.

Qualify separately by adapter version, protocol and operation. Check sessionCapabilities.systemPrompt in v1 and session.systemPrompt in v2. An empty capability supports append. Use append with text content only, never override. Split trusted application-owned instructions before rendering. Do not promote user, repository or tool text. Keep changing context, IDs, title eligibility, step rules and user messages scoped to each turn. Recheck title contamination even with the remaining dynamic envelope.

Negotiate on the actual connection. Send only to qualified peers. For new, resume and v1 load supply the same stable block for that native session when supported. Verify retained prompts cannot accumulate duplicates. Avoid replaying an uncertain setup request. If support is missing or unresolved, use the existing wrapped prompt. Recompute the route on v1 fallback. Preserve display stripping, history reconstruction, retries, tool availability and instruction adherence. Never put secrets in systemPrompt. Roll back per peer with a fresh attachment and check retained context before restoring inline instructions.

## Preserve legacy ACP behavior across SDK upgrades

The [recorded baseline](../../../plans/acp-schema-upgrade/compatibility.md#recorded-baseline) covers REQ-AGENTS-ACP-SESSION-EVENTS-012.

Capture deterministic adapter outputs on the pinned fork revision 6e5770a2bfe2. Reuse mock process and paired-stream tests. Compare ordered events and outbound frames with volatile identifiers mapped consistently. Preserve presence, nulls, error origins and correlations. Record each approved change by named fixture and work order. Never regenerate expectations wholesale in a version bump. Keep the compatibility tests in normal backend CI. The [fork checklist](../../../plans/acp-schema-upgrade/compatibility.md) defines the test boundaries. Inventory concrete registry entries separately from dynamic routing, user-defined ACP configurations and test doubles.
