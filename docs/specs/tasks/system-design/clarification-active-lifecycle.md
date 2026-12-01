---
status: current
system: tasks
requirements:
  - REQ-TASKS-CLARIFICATION-LIFECYCLE-001
  - REQ-TASKS-CLARIFICATION-SCENARIOS-001
  - REQ-TASKS-CLARIFICATION-UNANSWERED-001
---


# Active clarification lifecycle System Design



## Purpose and boundaries



The task system owns clarification bundle authority, turn scoping, response persistence, and detached-resume recovery. The UI and agent systems consume the resulting projections and events.



## Requirement mapping

| Requirement | Design source |
| --- | --- |
| `REQ-TASKS-CLARIFICATION-LIFECYCLE-001` | Data model, frontend clarification selection, API surface, and state machine. |
| `REQ-TASKS-CLARIFICATION-SCENARIOS-001` | Frontend clarification selection, failure modes, and persistence guarantees. |
| `REQ-TASKS-CLARIFICATION-UNANSWERED-001` | [Unanswered clarifications](#unanswered-clarifications). |


## Data model

No schema change for clarification bundles. The only schema change is the two workspace settings columns in Unanswered clarifications > Settings.

- Clarification questions remain `task_session_messages` rows with
  `type = "clarification_request"`.
- Rows in one bundle share `metadata.pending_id`; terminal status remains in `metadata.status`.
- `task_session_messages.turn_id` associates a question with its turn. The newest durable
  **conversational** `task_session_turns` record for the session identifies the current turn — a
  turn whose `metadata.lifecycle_only` flag is not set; a lifecycle turn (for example the
  agent-boot-on-resume record) is never current-turn authority, however recent. Ranking among
  conversational turns is: an open turn (`completed_at IS NULL`) before any completed turn regardless
  of timestamps, then `started_at`, `created_at`, and `id`, all descending. Deleting messages does not
  delete that parent turn or move ownership backward.
- A pre-acknowledgement successor carries `metadata.prompt_dispatch_pending=true` plus the source
  clarification turn, pending ID, and exact claimed message IDs. An empty row carrying only the pending
  marker is not turn authority. Immediately before external dispatch,
  `metadata.prompt_dispatch_attempted=true` records the at-most-once boundary and makes the successor
  authoritative if the process stops in the ambiguous window. A message referencing the successor is
  independent durable evidence of ambiguous acceptance.
- `metadata.agent_disconnected=true` records that no in-memory waiter owns an otherwise active bundle.
- A superseded row may retain `metadata.status = "pending"`. Pending metadata is historical evidence,
  not sufficient proof that the request is operational.
- A missing-status row in an older turn is superseded history. Turn ownership takes precedence over
  the legacy rule that missing status means pending.
- `TaskSession.pending_action` and `TaskStatusSummary.pending_action` remain bounded derived fields.
  They are reconstructable and never become independent clarification state.

## Frontend clarification selection

`apps/web/lib/utils/pending-clarification.ts` supplies the single-question,
bundle, and boolean selectors. Chat passes durable conversational-turn authority
and the session projection through `useProcessedMessages`. Pending-input hooks
reuse the same selectors.

The selector applies these rules in order:

1. An explicit `pendingAction` other than `clarification`, including null,
   suppresses active discovery. This signal can account for an attempted
   successor that visible turn history does not yet contain.
2. A null `currentTurnId` suppresses active discovery. It represents loaded
   history without an eligible turn, or a session that cannot accept input.
3. A string `currentTurnId` limits candidates to that exact turn. Detachment
   cannot broaden the candidate set, including after newer-turn messages disappear.
4. With undefined turn authority, an explicit `clarification` projection permits
   the existing message-based fallback. Other scoped inputs remain inert.
5. Legacy callers without a scope retain their existing newest-message-turn
   fallback. Detached metadata cannot cross that inferred boundary either.

Within eligible candidates, missing status retains its legacy pending meaning.
Bundle selection uses the selected row's exact `pending_id`. Arrival completeness
counts terminal siblings, but only pending siblings become response controls.
Resolving one bundle cannot reactivate a superseded bundle. Another pending
bundle in the same authoritative turn remains eligible when projection permits it.

`agent_disconnected` affects delivery and presentation after ownership is
established. A current detached bundle with a `clarification` projection remains
answerable even when its durable turn has completed. Turn completion alone is
distinct from a terminal session. An explicit clean projection still takes precedence.

Historical questions remain visible through `filterVisibleMessages`. Their
existing answer-as-new-message action uses ordinary admission, as specified by
the [late-answer decision](../../../decisions/2026-09-18-late-clarification-messages.md).
Desktop and phone consume the same selection result within their existing chat
surfaces. This correction introduces no presentation primitive or localized copy.

Verification covers a detached older bundle beside an answered or rejected
newer bundle while the newer turn remains open. It also covers empty newer-turn
message history, clean projection over a visible detached predecessor, hydration
fallbacks, current detached bundles, and mixed pending/terminal siblings.

## API surface

No new route. Task-session responses add `pending_action_revision` beside the existing
`pending_action` projection.

- `GET /api/v1/tasks/:taskId/task-sessions` continues to expose each session's current derived
  `pending_action`; task navigation uses this existing field.
- Semantic `session.message.added`, `session.message.updated`, and `session.message.deleted`
  notifications include the authoritative per-session `pending_action` after mutations that can
  change it. The field is explicit null when clean and omitted when projection fails or the event is
  a replaceable content-only update; clients preserve the prior value when it is omitted. Each
  projection includes a `pending_action_revision`, shared with REST task-session snapshots. Its
  decimal epoch is a database-backed, monotonically allocated backend generation; sequence orders
  reads within that generation. Clients compare both fields and reject any older result, including
  an unseen pre-restart epoch delivered after client state has been rebuilt.
- `GET /api/v1/task-sessions/:sessionId/turns` continues to expose durable turn history, including
  lifecycle turns and their `metadata.lifecycle_only` marker; unpublished reservations stay hidden
  until publication or durable message evidence, including while an attempt marker makes them internal
  current-turn authority. Attempted reservations are preserved across restart because their dispatch
  outcome is ambiguous. Visible history is ordered ascending by `started_at`, `created_at`, then `id`
  across every visible turn, lifecycle or conversational. That is the reverse of the tie-break keys
  used to select the current turn, but not the full current-turn ordering: current-turn selection also
  excludes lifecycle turns entirely and ranks an open turn ahead of any completed one regardless of
  timestamp, neither of which visible history does.
- Task list, workflow snapshot, and boot payloads continue to expose task-level `pending_action` in
  the status summary and legacy fallback fields.
- `POST /api/v1/clarification/:pendingId/respond` uses one state-based contract:
  - `active_live`: answer or rejection returns success and is delivered to the same-turn waiter.
  - `active_detached`: an answer returns success only after the orchestrator acknowledges one resume
    dispatch and durably publishes its successor within a bounded wait; it does not wait for the resumed
    turn to complete. Rejection returns success and persists without resuming the agent. If resume
    acceptance fails, an answer returns a server error and the still-current bundle remains answerable
    for retry. If acceptance succeeds but successor publication fails, the endpoint returns a
    non-retryable server error and keeps the bundle terminal.
  - `superseded_history` or `terminal`: answer or rejection returns conflict, performs no write, and
    initiates no agent resume.
  - `delivery_claimed`: a concurrent second response returns conflict, performs no write, and
    initiates no agent resume because the first response already claimed every pending row.
- `POST /api/v1/clarification/:pendingId/cancel` remains the low-level cancellation path for a request
  still owned by the in-memory clarification store. The chat Skip control uses `/respond` with
  `rejected=true`, including for detached requests.

## Late conversation replies

The tool-response contract above does not prohibit an ordinary user message
about an earlier question. See [late-answer delivery](clarification-response-reliability.md#inactive-response-reconciliation-and-late-answers)
for transcript actions and inactive-response fallback. That path does not claim
the historical bundle or revive its operational authority.

## Peer messages during a live question

`message_task_kandev` in queued mode checks `SessionHasLiveClarification` before
prompting a session that is not running. It repeats the check on the selected
session after workflow preparation, which can choose a different primary
session, and releases any start admission before queueing. While an `active_live` bundle owns the
turn, the message goes to the session queue rather than through `PromptTask`;
the queue drain already refuses to dispatch behind a live clarification and
delivers the message after the answer, or after the bundle detaches. Without
this check the peer prompt would become the newer turn that moves the bundle to
`superseded_history` before the user answers. Interrupt-mode messages from a
parent are unchanged. Launchers that do not implement the check keep the direct
prompt. A repository error during the live-clarification lookup fails closed:
the peer message is queued instead of risking a superseding prompt while the
question's ownership cannot be read. After a live answer, the agent finishes
its existing turn and the ready event drains the peer message; the answer alone
does not inject the peer message into a running turn.

## State machine

One clarification bundle has five operational states:

1. `active_live`: rows are pending in the current turn and an in-memory waiter exists.
2. `active_detached`: rows are pending in the current turn, no waiter exists, and
   `agent_disconnected=true` records deferred-answer behavior.
3. `delivery_claimed`: current-turn rows carry their provisional terminal answer plus a durable
   response-delivery intent, but no handoff boundary has been acknowledged yet.
4. `terminal`: every actionable row is answered, rejected, cancelled, expired, or deleted, with no
   outstanding delivery intent.
5. `superseded_history`: rows still carry pending history, but a newer turn is current.

Transitions:

- Request creation enters `active_live`.
- Wait timeout, disconnect, or turn teardown moves `active_live -> active_detached` once.
- A response first moves either active state to `delivery_claimed`. Successful answer delivery or Skip
  then moves that exact `pending_id` to `terminal`. For a live response, the waiter must durably confirm
  consumption before returning it to the agent. A backend restart before any handoff restores a
  still-current `delivery_claimed` bundle to its prior active state; if a newer turn or terminal session
  already superseded it, recovery retires the intent and preserves terminal history. Cancel, expiry,
  or deletion moves an active state directly to `terminal`. A failed detached resume acceptance returns to
  `active_detached` while the same turn remains current only when dispatch is known not to have been
  accepted and rollback succeeds. A post-attempt crash or post-acceptance publication failure remains
  terminal because the prompt may already be running.
- Acceptance of a newer turn moves any older pending bundle to `superseded_history` operationally;
  no history rewrite is required.
- Neither `terminal` nor `superseded_history` can become active again. Only the provisional
  `delivery_claimed` state is recoverable. A new request creates a new
  bundle identity; message deletion cannot reverse this transition.

## Primary-answer watchdog recovery

The primary path uses the live waiter's durable delivery-confirmation callback as the ordering
boundary between response persistence and ACP delivery. The resolver is constructed with a synchronous
local orchestrator notifier. After the claim is finalized, that notifier registers the watchdog for the
pending ID and clarification turn before the callback returns the response to the agent. The event-bus
publication remains fan-out for other consumers and carries an inline-handled marker so the local
subscription does not arm a duplicate watchdog. NATS publication is not used as the acknowledgement:
its publish call can return before subscribers run. The agent therefore cannot emit a tool-completion
acknowledgement before an armed watchdog can observe and cancel itself. Terminal clarification message
publication remains after successful delivery; watchdog registration does not publish those messages
early.

An exact MCP retry registers and pins its in-memory waiter before reading durable state. A
`response_delivery_pending` claim is provisional, so the retry joins live delivery instead of
returning that answer immediately. Clearing the durable marker alone does not permit an early
response while the same live confirmation callback is still arming the watchdog. Registered
waiters retain their original entry through map removal; session cancellation atomically preserves
an in-flight confirmation so a later retry can join it. Confirmation failure returns an error, and
detached-delivery ownership continues to prevent a second tool response. A finalized outcome with
no live confirmation can be replayed through its exact retry identity.

Each watchdog has an armed phase and a fallback-recovery phase. Independent live stream activity
cancels either phase, and service shutdown cancels all phases. Once fallback owns the per-session
cancel-and-handoff sequence, it marks the silent cancellation as recovery-owned. The cancellation
operation's captured execution and prompt-generation identity plus a cancellation-acknowledgement
frame type classifies frames caused by that cancellation. Only those exact frames are ignored; message,
thinking, and tool frames always cancel the recovery context, and a newer execution or prompt
generation cancels it even while cancellation is blocked. The marker is cleared when cancellation
settles, so later independent activity retains its normal cancellation authority.

Fallback uses one bounded context through turn-authority reads, silent cancellation, terminal-safe
session reconciliation, and replacement-answer queue handoff. The recovery-owned activity exception
does not weaken current-turn checks, prompt-generation checks, explicit user cancellation, coordinator
stop, or service-shutdown cancellation. Recovery checks turn authority before cancellation and again
after it settles. Because owned cancellation normally closes the captured turn, the post-cancel check
accepts only that exact turn's durable completion when no active turn remains; an active successor fails
closed. No watchdog or recovery phase is persisted.

## Permissions

No authorization change. A user can see, answer, or dismiss only clarification data for a task and
session they can already access. Session selection does not broaden task visibility.

## Failure modes

- Active-state repository read fails: workflow guarding fails closed, and projections keep the last
  known pending value. A later message event or list/boot read retries convergence.
- Terminal-session expiry persistence fails: the terminal session state still quarantines pending
  history from task/session projections and interactive overlays; a stale response claim remains
  rejected by the terminal-session predicate.
- A forced task-session list cannot project authoritative pending actions: fail the HTTP or WebSocket
  request instead of returning a successful list with empty pending ownership.
- Summary compare-and-set loses a race: reload the newer summary, reapply authoritative pending state,
  and retry within a bounded loop. Exhaustion is an error, so restored-state acknowledgement is withheld
  until the pending action is durably confirmed. Task-list and boot reads explicitly invalidate that
  task's stale summary on repair failure so an unchanged browser cache clears it and exposes the
  authoritative coarse pending action. Ordinary summary omission remains a partial-response no-op, and
  an invalidating response cannot erase a newer live summary received while that read was in flight.
  Never overwrite unrelated newer summary fields.
- Summary repair persists but its WebSocket publication fails: the initiating response carries the
  corrected summary; other clients converge on their next event or read.
- A stale browser submits an older-turn answer: return conflict, do not update runtime ownership, and
  do not dispatch a prompt.
- Detached resume context resolution or orchestrator acceptance fails: use a non-cancelled context with
  a finite deadline for acceptance and persistence, withhold terminal message events, restore the
  still-current bundle to pending, and return a retryable server error instead of reporting false
  success. Attempt to refresh and persist the task summary synchronously from authoritative pending
  rows, and publish the committed restored messages even if that acknowledgement fails. A later event
  or read repairs the summary cache; the response still reports that the durable answer can be retried.
- Persisting a successor turn or dispatch-attempt marker fails: use a fresh bounded context to roll back
  the session claim and any reserved successor before making an external executor call, restore the
  still-current bundle, and return a retryable server error.
- Reserved-successor rollback fails or has an ambiguous durable outcome: keep the live reservation
  unresolved so ready handling waits and later prompt admission remains blocked until restart recovery
  reconciles the row.
- Clarification detachment, expiry persistence, and terminal bundle publication ignore request
  cancellation but always use a fresh bounded context, so a database lock or synchronous summary
  refresh cannot hold the per-session pause or HTTP response indefinitely.
- Agentctl accepts a detached resume but durable successor publication fails: return a non-retryable
  server error, keep the claimed bundle terminal, and make later rollback fail closed so the accepted
  answer cannot be dispatched again in-process.
- Live waiter delivery fails unexpectedly: restore the durable claim only if its turn remains current,
  report whether retry state was recovered, and never restore it after a successor turn is accepted. A
  started confirmation may finish after the responder's bounded wait, but it cannot mutate the
  responder's claim snapshot and its durable finalization serializes against that restore.
- Live delivery acknowledgement races response finalization: invoke the resolver's construction-supplied
  local primary-answer watchdog notifier synchronously inside the finalized delivery-confirmation
  boundary before returning the response to the agent. Keep the event-bus publication as fan-out and
  mark the event as handled inline so the local subscriber does not register a duplicate watchdog. Do
  not rely on NATS or another asynchronous bus delivery to establish watchdog ordering.
- Primary-answer fallback cancellation produces its own stream activity: retain the bounded fallback
  context while that recovery-owned cancellation settles, then revalidate the captured turn's durable
  authority before the single replacement-answer handoff. Independent activity and service shutdown
  still cancel recovery; a successor turn prevents the stale handoff.
- Historical partial terminalization leaves pending and terminal siblings in one current-turn bundle:
  complete the pending siblings without rewriting terminal history or returning a permanent conflict.
- A malformed persisted pending row has no matching durable turn: drain any live in-memory waiter, but
  keep the row inert. If such pre-turn history is encountered, repair it through explicit data cleanup
  rather than treating it as current input authority.
- Session loading fails during task activation: retain existing navigation fallback instead of
  stranding the user in the task drawer or on an unchanged URL.
- A newer task-summary revision arrives while pending-owner loading is in flight: discard the delayed
  owner-session result, open the requested task through the task-only fallback, and let the current
  projection render the authoritative pending owner.
- Backend stops after reserving a detached-answer successor but before the attempt marker: startup
  restores only the clarification rows claimed for that dispatch and removes the empty reservation.
- Backend stops after the attempt marker but before dispatch acknowledgement: startup fails closed,
  preserves the successor as authoritative, and keeps its exact clarification claim terminal. Output
  referencing the reservation provides the same conservative authority even without the marker.
- A delayed predecessor ready event arrives between the attempt marker and agentctl acknowledgement:
  wait for the live reservation outcome, then reject the event if its prompt generation was superseded;
  never complete the reserved successor or evaluate predecessor workflow completion against it. If the
  reservation rolls back and the predecessor generation still owns the session, process the ready event
  normally instead of stranding the predecessor turn. Drop a generationless event after the wait because
  it cannot be correlated safely with the predecessor.
- Unpublished-reservation reconciliation fails during startup: fail startup before event processing or
  prompt admission begins so no new turn can supersede an unrecovered clarification claim.
- Response-delivery intent reconciliation fails during startup: fail startup before event processing or
  prompt admission begins. Never leave an unhanded terminal claim permanently unanswerable.
- Unpublished-reservation recovery metadata contains a non-string or empty claimed-message ID: fail the
  recovery transaction and startup, preserving the reservation and claimed rows for diagnosis and retry.

## Persistence guarantees

- Message history remains durable and is not destructively rewritten merely because a newer turn
  exists.
- Active clarification state is reconstructable after restart from message status plus the newest
  durable conversational turn (a lifecycle turn is never authoritative, however recent).
- Current-turn ownership is reconstructable from durable turn rows even when a turn has no remaining
  messages.
- Unpublished detached-answer reservations carry enough recovery identity to restore only their own
  claimed rows. A durable attempt marker separates safe rollback from ambiguous dispatch, and startup
  reconciliation runs even when no executor record remains.
- Provisional terminal response claims carry a durable delivery intent. Startup restores that exact
  current-turn claim when no live or detached handoff became authoritative, while prompt-reservation
  recovery owns any detached dispatch that reached its durable reservation boundary.
- Task summaries are caches. Boot and task-list reads correct a stale persisted `pending_action` with
  a monotonic revision while preserving all unrelated summary fields.
- No one-off mutation or backfill of an existing installation database is required. Deploying the
  corrected derivation makes historical older-turn pending rows inert and repairs their summaries on
  normal reads.

## Unanswered clarifications

An opt-in projection over `superseded_history`. It never adds an operational state: an unanswered
bundle cannot become active, claimed, or answerable through `/respond`.

### Settings

- `workspaces.clarification_unanswered_inbox_enabled BOOLEAN NOT NULL DEFAULT FALSE` and
  `workspaces.clarification_unanswered_retention_days INTEGER NOT NULL DEFAULT 14` with a 1 to 90
  check. Both dialects add them through the existing `ALTER TABLE` migration list and the base
  schema. The service rejects a retention outside the range; omitted fields keep stored values.
- The workspace DTO, HTTP and WebSocket update requests, `workspace.created`/`workspace.updated`
  events, and the boot workspace map carry both fields. Clients keep their current value when an
  older event omits a key.

### Selection

`clarification_unanswered_query.go` owns one derived table. A bundle qualifies when it has a pending
row, every row has a resolvable `question_id`, no row is an autopilot parent question, no row carries
`closed_reason` or `merged_into`, its task is unarchived, its workspace enables the setting, and its
asking turn differs from the session's current turn. The current turn comes from
`turnAuthorityCurrentTurnIDExpr` alone, as History does, so a superseded bundle stays unanswered after
its session ends while a terminal session's current-turn bundle keeps the lifecycle's `expired`
status. The read is separate from every pending-action sink and from the active bundle query, so the
projection, workflow guards, overlays, and `ListUnresolvedClarificationBundles` are unchanged.

### Writes

All writes are one conditional `UPDATE` of the bundle's rows whose filter re-runs the selection, so a
bundle that stopped qualifying (closed, merged, archived, setting off) is not written and the caller
sees zero rows. Values are bound; keys are package constants. Status and turn ownership are never
touched.

| Write | Metadata |
| --- | --- |
| Late answer admitted | `closed_reason=answered_late`, `closed_at`, `late_answered_at`, `late_answer_message_id`, `late_answer_session_id` |
| User close | `closed_reason=closed_by_user`, `closed_at` |
| Retention | `closed_reason=expired_unanswered`, `closed_at` |
| Duplicate | `merged_into=<new pending_id>` |

- **Late answer.** The browser sends the late answer through the unchanged ordinary-message path and,
  once admission returns sent or queued, posts the admitted client message identity to
  `POST /api/v1/clarification-inbox/unanswered/:pendingId/late-answer`. The server never infers the
  answered question from message text. A failed close leaves the question listed; the message stays
  delivered. An identified admission must be bound to that pending ID and follow the latest persisted
  question in the bundle. If a question total is declared, all declared distinct questions must be
  present before automatic close; older bundles without a declared total retain their legacy path.
  Queued admissions use their own durable admission time, not the timestamp of a merged queue row.
  A user close publishes the closed rows to bundle subscribers. Duplicate merges and retention expiry
  do not publish; clients see them on the next list read.
- **Send to task.** The late-answer body may name another `session_id` only when the asking session
  is terminal and the target belongs to the same task. The list offers the task's primary session in
  `send_to_task_session_id` under the same condition.
- **Duplicates.** After `CreateClarificationRequestMessages` persists a new bundle, the message
  creator asks the repository to merge older unanswered bundles of the same task whose every question
  matches the new bundle by agent-chosen `question_id` or normalized prompt. Positional `q<N>`
  identifiers are generated per call and are ignored as identity. The merge is best effort and runs
  after the new bundle is durable, so it cannot block or fail the question.
- **Retention.** Applied lazily inside `ListUnansweredClarificationBundles`: before selecting a page,
  it closes each enabled workspace's unanswered bundles whose creation time (the earliest row
  `created_at`) is older than its retention. The write applies only while the workspace still has the
  retention value the read used. Every observer of the
  unanswered state (the inbox endpoint and the MCP option) goes through that read, so a background
  sweep would add a goroutine and schedule without changing anything a caller can see.

### API surface

- `GET /api/v1/clarification-inbox/unanswered?workspace_id=` uses the Needs-you read's workspace
  authorization, cursor, limit, and per-user dismiss and snooze filter. It returns `enabled`,
  `retention_days`, and bundles shaped like Needs-you rows plus `original_session_terminal` and
  `send_to_task_session_id`. With the setting off it returns `enabled=false` and no rows.
- `POST .../unanswered/:pendingId/close` requires task write access; `.../late-answer` requires
  prompt access to the target task session. An unavailable authorizer fails closed. A bundle that is
  not unanswered returns `409` with `code=not_unanswered`. Late-answer also requires an existing
  user-message admission receipt for that task and session; an unknown receipt returns `409` and
  leaves the question unanswered. This establishes admission, not the identity of the sender: another
  authorized collaborator can associate a known receipt in the same task and session.
- `list_pending_questions_kandev` accepts `include_unanswered`. When true the handler merges the
  active page and the unanswered page by `(created_at, pending_id)`, keeps the shared cursor, and
  labels each bundle `state`. The automation self-filter applies to active bundles only, because an
  agent must be able to see its own earlier questions and cannot answer unanswered ones through
  `answer_question_kandev`.

### UI

Settings, Workspace adds a separately saved card with the toggle and retention. The Needs-you tab
renders the unanswered section only while the active workspace enables it, reloading whenever the
Needs-you list refreshes. Each row offers the late-answer form, Close, Open task, and, when offered,
an explicit original-session or task-session target. The late-answer hook records the close only
while the active workspace enables the setting, so transcript late answers close the same question.
