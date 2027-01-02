---
status: current
system: ui
created: 2026-09-16
requirements:
  - REQ-UI-EMPTY-TURN-NOTICE-001
---

# Empty-turn notice

## Purpose and boundaries

The UI system owns the empty-turn notice: the inline chat feedback shown when an
agent turn completes without producing user-visible output. This design covers
the backend `had_output` signal that the notice depends on, the frontend
decision and rendering, and the recoverable-failure exception. Turn lifecycle
and message persistence stay with the task system. The recoverable-failure
mechanism that marks a failed turn as error-terminated is owned by the
[session-recovery-failures design](../../agents/system-design/session-recovery-failures.md);
this design consumes that outcome and does not define recovery behavior.

## Requirement mapping

| Criteria under REQ-UI-EMPTY-TURN-NOTICE-001 | Design section |
| --- | --- |
| AC-UI-EMPTY-TURN-NOTICE-001.1, .2 | Backend output signal |
| AC-UI-EMPTY-TURN-NOTICE-001.3 | Durable completion and replay |
| AC-UI-EMPTY-TURN-NOTICE-001.4 through .8 | Frontend notice |
| AC-UI-EMPTY-TURN-NOTICE-001.9, .10 | Recoverable-failure exception |
| AC-UI-EMPTY-TURN-NOTICE-001.11 | Passthrough exclusion |
| AC-UI-EMPTY-TURN-NOTICE-001.12, .13 | Configuration-command result |
| AC-UI-EMPTY-TURN-NOTICE-001.14, .17 | Provider evidence |
| AC-UI-EMPTY-TURN-NOTICE-001.15, .16 | Durable completion and replay |
| AC-UI-EMPTY-TURN-NOTICE-001.18 through .20 | Unanswered question link |

## Provider evidence

Normalize evidence where each transport still knows the terminal status.
Carry a typed optional reply disposition on the matching `streams.AgentEvent`
through lifecycle, watcher and orchestrator to task completion. Its values
are `completed`, `content_filtered` and `excluded`. This is presentation
evidence only. Preserve the existing stop reason, failure and cancellation
paths. Bind evidence to the session, root turn and prompt generation.
Duplicate or stale terminal events and child turns cannot supply evidence
for another prompt.

- ACP in `adapter_prompt.go` and ACP v2 in `prompt.go` map successful
  end_turn to completed across dialects including Claude, Codex and Copilot.
  Cancellation, generic refusal, limits and unknown reasons are excluded.
- Codex App Server in `codexappserver/adapter.go` must preserve the root
  turn status on both the immediate start response and turn/completed
  notification before emitTerminal discards it. Only completed establishes
  ordinary success. An interrupted or failed turn can have no error text.
- Any adapter can emit content_filtered on explicit structured evidence of
  a content filter. Decode a provider extension only within its verified
  protocol scope. Do not require a separate end_turn token for a dedicated
  block signal. Preserve existing error or recovery feedback if present.
  Missing evidence on a known success means ordinary completion. For older
  events honor a known clean stop reason, and never assume success from
  absence of an error or infer a filter from refusal, text or token counts.

Use the mock dialect for simulated block evidence. No production wire field
is established by the incident. Keep provider metadata, local logs, identity
checks and model names out of the shared classifier, storage and rendering.
A new adapter supplying the same disposition needs no UI or schema change.

## Durable completion and replay

Use the existing turn metadata JSON. For new agent completions record
`reply_outcome` as `empty`, `content_filtered` or `none`. The last value
suppresses fallback on replay, including after a configuration result is stripped.
For a completed or content_filtered disposition require an initiating prompt,
no visible output and no validated configuration receipt. Map completed to
empty and preserve content_filtered. Map excluded to none. Explicit
evidence takes precedence over slash hints. Cancellation, recovery, cleanup
and lifecycle-only completion suppress both. A message-read failure aborts the
completion transaction so no outcome is recorded and the caller can retry. Keep
session surface and passthrough guards at render time.

In the task repository completion transaction, after tool settlement, use the
same indexed turn facts as the service. Share the output predicate and receipt
validation. Merge the outcome with existing metadata in the completion update
before reading the turn for the Core receipt. Preserve the first terminal
decision on retries. Apply equivalent semantics to the non-receipt writer.
Publish the committed metadata and consistent had_output on both delivery paths.
A failed transaction exposes no completed marker. No extra message, turn,
migration, provider context or workflow transition is needed.

Project completed turns from session-scoped turn state beside loaded prompts in
`use-processed-messages.ts`. Recompute when turns or messages hydrate in either
order. Join by session and turn, never by the latest prompt. Omit unanchored
rows until their page loads. Use the same deterministic id and notice builder
as live delivery. Prefer committed outcomes over synthetic fallback, keep live
configuration feedback first, and suppress both empty variants on any later
qualifying result for that turn. Never infer emptiness from a partial history.
Older servers retain live behavior when metadata is absent. Leave pending
input, loading, focus and scroll management on the normal completion path.

## Backend output signal

The `session.turn.completed` event carries a transient `had_output` boolean.
`Service.turnHadOutput` (`apps/backend/internal/task/service/service_turns.go`)
computes it at completion time and `publishTurnEvent` attaches it to the
`events.TurnCompleted` payload. The boolean remains transient. History uses the committed outcome.

`turnHadAgentOutput` is an allowlist over the turn's own persisted messages,
read via `ListMessagesByTurnID` (indexed by `turn_id`). A message counts as
output only when it is agent-authored and is a tool call, a native plan or todo,
a permission or clarification prompt, or a non-empty text response. Incidental
per-turn messages (lifecycle `status` and `script_execution` notices, `log`,
`progress`, and `thinking`) never count. A message read failure defaults to
`true`, so a transient database error cannot produce a spurious notice. Orphan
turns swept on session resume report `had_output=true` and never trigger the
notice.

## Frontend notice

`maybeEmitEmptyTurnNotice` and `computeEmptyTurnNotice`
(`apps/web/lib/ws/handlers/empty-turn-notice.ts`) decide whether to inject the
notice. It fires only when the completed turn reports `had_output=false`, on the
main task chat surface (quick-chat and config-chat are excluded), and when no
notice already exists for the turn. The notice is a synthetic status message
keyed by the deterministic id `empty-turn-${turn_id}`, so the store merges it
once per turn.

`emptyTurnNoticeText` tailors the copy to the triggering user message.
`parseSlashCommand` strips a leading `/` and takes the first whitespace-delimited
word; `isKnownCommand` matches it case-insensitively against the agent's
advertised commands (`availableCommands.bySessionId`, whose names carry no
leading slash). An explicit block uses one provider-independent localized warning. Otherwise a plain message yields the no-output text; an unrecognized
`/command` yields the unknown-command hint; an advertised but empty `/command`
yields the ran-but-empty hint.

The notice renders through the shared `StatusMessage` component
(`apps/web/components/task/chat/messages/status-message.tsx`) as a compact localized
`type:"status"` row with neutral plain text or warning styling for a block, so it appears identically on desktop and mobile with
no layout change. `filterVisibleMessages`
(`apps/web/hooks/processed-message-filtering.ts`) hides the notice if later output
arrives for the same turn.

## Unanswered question link

After `projectTurnReplyOutcomes` places the notices, a pure projection in the
same memoized step finds the notice whose turn owns the newest loaded user
message. If its outcome is `empty` and an unanswered question exists in an
earlier turn, the projection adds `unanswered_question_message_id` to that row's
client-side metadata. Nothing is persisted and no backend field is added.

A question qualifies under the same rule that offers answer-as-new-message:
`clarification_request`, no response, and status `expired` or a pending status
outside the current turn. One shared predicate serves both surfaces. Rows with
`closed_reason` or `merged_into` are excluded, and so is a bundle that already
has a user message whose ID starts with `late:<pending_id>:`, the identity that
`useLateClarificationMessage` assigns. The newest qualifying bundle wins and its
first question is the target.

`StatusMessage` renders the extra line and a button. The button calls the
`onScrollToMessage` callback that `MessageRenderer` already receives, so desktop
and phone share one path. The [clarification lifecycle](../../tasks/system-design/clarification-active-lifecycle.md)
keeps ownership of question state and late answers.

The lookup reads loaded messages only. A question outside the loaded window
leaves the ordinary notice, which avoids a request on every empty reply.

## Configuration-command result

When a silent completion includes `configuration_result`, the same turn notice
path creates a command-specific status message instead of the generic hint. The
task service includes the result only when its read for that turn finds the
initiating user slash command. The live completion and its Core conversation
receipt carry the result; buffered or recovered Core playback strips it before
the completion handler. Both live events use `empty-turn-${turn_id}`, so clients
that receive both update one synthetic row. The row is not persisted and does
not return after reload.

The completed-turn identity is recorded independently from the notice state.
Dismissal or expiry removes the row but does not make a duplicate completion
eligible to recreate it.

Confirmed outcomes expire after five visible seconds. Unconfirmed outcomes
remain dismissible. The row is inserted without changing focus or forcing a
scroll to the latest message. Provider text remains in ordinary agent rows.

## Recoverable-failure exception

A turn that ends in a recoverable agent failure is not empty: its recovery or
error entry is the turn's outcome. `handleRecoverableFailureLockedState`
(`apps/backend/internal/orchestrator/event_handlers_agent.go`) attaches the
recovery status message to the turn that failed and marks that turn with
`models.TurnMetaKeyErrorTerminated`. `turnHadOutput` returns `true` for an
error-terminated turn even though the recovery status message is not itself in
the output allowlist. Because the recovery entry attaches to the failed turn, no
second synthetic turn is opened whose only content is the recovery message, so at
most one turn completes for the failure and no empty-turn notice appears. The
sanitized provider detail is surfaced separately in the recovery entry's
`error_output` disclosure, per the
[session-recovery-failures design](../../agents/system-design/session-recovery-failures.md).

## Passthrough exclusion

`had_output` measures stored messages. PTY output can exist while this field is
false. The frontend must not interpret that combination as an empty agent turn.

`maybeEmitEmptyTurnNotice` resolves the event's own session from
`taskSessions.items[payload.session_id]`. It uses `isPassthroughSession`, which
honors explicit `is_passthrough=false` before the legacy profile snapshot.
Pass that result as an `isPassthrough` input to `computeEmptyTurnNotice`.
The pure decision excludes passthrough before it constructs notice text.
Do not use the globally active session or the profile's current settings.

Hydration can follow completion. The rendering filter must therefore also
exclude messages with `metadata.empty_turn === true` for a known passthrough
session. Carry the mode through `useChatPanelState`, `ProcessedMessagesOptions`,
and `useVisibleMessages` into `filterVisibleMessages`. Retain normal messages,
errors, permission handling, and existing structured-session notice rules.
The filter changes presentation without deleting messages from the store.

Session identity and mode changes must invalidate the filtered result even
when the message array has not changed. A warning created before hydration
then disappears on the next render. Unknown mode retains the existing notice
behavior until authoritative session data arrives.

The [Office design](../../office/system-design/automation-run-output.md) owns
the explanation shown on automation runs. No backend signal or persistence
change is required for this reusable notice exclusion.

## Compatibility and verification

No backfill or runtime flag changes: `had_output` and
`configuration_result` are transient event fields. Backend coverage asserts the output allowlist, the
error-terminated exception in the task service and orchestrator packages, and
the atomic reply-outcome metadata in the repository. Frontend coverage in
`empty-turn-notice.test.ts` and `empty-turn-notice-reply-outcome.test.ts`
asserts the notice variants, explicit-filter precedence, the `none`
suppression, the once-per-turn keying, and the ephemeral-surface exclusion.
`use-processed-messages-reply-outcome.test.ts` covers one restored row under
its loaded prompt in either hydration order, live-row dedupe, late-output
supersession and unanchored rows. Configuration-command tests assert result
projection, notice precedence, visibility-based expiry, and dismissal.
Passthrough cases cover the pure decision, real-store event handling, explicit
false precedence, and late hydration. Filtering tests preserve errors and
ordinary messages while hiding only synthetic empty-turn notices.
