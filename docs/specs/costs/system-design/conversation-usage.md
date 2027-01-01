---
status: current
system: costs
requirements:
  - REQ-COSTS-CONVERSATION-USAGE-008
  - REQ-COSTS-CONVERSATION-USAGE-001
  - REQ-COSTS-CONVERSATION-USAGE-002
  - REQ-COSTS-CONVERSATION-USAGE-003
  - REQ-COSTS-CONVERSATION-USAGE-004
  - REQ-COSTS-CONVERSATION-USAGE-005
  - REQ-COSTS-CONVERSATION-USAGE-006
---

# Built-in conversation usage system design

## Boundary and existing implementation

The costs system owns accounting semantics and chat usage projections.
The [agent design](../../agents/system-design/codex-app-server.md) supplies normalized native observations.
Keep one task ledger writer in `internal/task/usage` and the existing shared pricing logic in `internal/common/costs`.
Do not depend on Office or a plugin for collection, pricing, or display.

Existing `task_usage_events` rows contain a Kandev turn ID, token components, pricing provenance, and a deduplication key.
Existing HTTP routes expose task and session totals, but not response-level detail.
`lib/ws/handlers/prompt-usage.ts` currently stores the latest prompt counts only.
`TokenUsageDisplay` shows context occupancy, not monetary spend.

This design extends the [legacy ledger contract](../../task-cost-ledger/spec.md).
Its original AC-23 arithmetic remains authoritative for existing token columns.
Native observations add a separate event admission path and optional attribution/breakdown columns.
No historical rows change meaning. The implementation must amend the legacy scope wording with a link to this extension.

## Requirement mapping

| Requirement | Sections |
| --- | --- |
| REQ-COSTS-CONVERSATION-USAGE-001 | Measurements, attribution, persistence |
| REQ-COSTS-CONVERSATION-USAGE-002 | Prices and estimates |
| REQ-COSTS-CONVERSATION-USAGE-003 | Read surface and presentation |
| REQ-COSTS-CONVERSATION-USAGE-004 | Persistence, compatibility, validation |
| REQ-COSTS-CONVERSATION-USAGE-005 | Live acceptance and recovery |
| REQ-COSTS-CONVERSATION-USAGE-006 | Historical reconciliation |

## Verified protocol surface

Local schema generation on Codex 0.154.0 established these shapes without a model turn:

| Surface | Scope and fields | Availability |
| --- | --- | --- |
| `thread/tokenUsage/updated` | `threadId`, `turnId`, `tokenUsage.total`, `tokenUsage.last`, `modelContextWindow` | Standard notification, including resume replay |
| `rawResponse/completed` | `threadId`, `turnId`, `responseId`, nullable `usage` and `usageMetadata` | Marked internal-only upstream; not a universal compatibility promise |
| `TokenUsageBreakdown` | `inputTokens`, `cachedInputTokens`, `cacheWriteInputTokens`, `outputTokens`, `reasoningOutputTokens`, `totalTokens` | Counts, not currency |
| `ResponseUsageMetadata` | Nullable string `amount`, nullable arbitrary `metadata` | Schema does not establish monetary units |
| `account/usage/read` with `threadId` | Optional `threadUsage`, including `estimatedUsageUsdMicros` and credit micros | Billing-route dependent, nullable thread USD estimate |

References: [native thread schema](https://github.com/openai/codex/blob/rust-v0.154.0/codex-rs/app-server-protocol/src/protocol/v2/thread.rs),
[response metadata](https://github.com/openai/codex/blob/rust-v0.154.0/codex-rs/protocol/src/response_usage.rs),
and [resume replay](https://github.com/openai/codex/blob/rust-v0.154.0/codex-rs/app-server/src/request_processors/token_usage_replay.rs).
The local generated schemas are investigation evidence in temporary storage, not checked-in product contracts yet.

## Measurements and normalized observations

Add a normalized `usage_observation` event rather than synthesizing `complete` events for accounting.
Proposed payload fields:

- Stable observation ID, source (`response` or `turn_fallback`), provider thread/turn/response IDs, and optional provider item ID.
- Kandev session and originating turn binding, parent native thread, and direct-versus-child scope.
- Observation schema version, token presence, measurement provenance, and completeness.
- Observed model/provider/service tier when available. Never infer a child's model from an unrelated parent profile.

Normalize native counts into the existing disjoint ledger components before publication.
Set `InputTokens` to native input minus cached input, and `CachedReadTokens` to native cached input.
Set `OutputTokens` to native output, which already includes reasoning, and leave native `ThoughtTokens` zero.
Add nullable `ReasoningOutputTokens` as an informational subset, excluded from the existing total and price sums.
Persist that subset in a new nullable ledger column. Existing `TokensThought` retains its existing meaning for other adapters.
The ledger total formula and contract version stay unchanged because existing columns keep their meaning.
Preserve a differing native reported total separately for diagnosis, not as a second authoritative aggregate.
Reject invalid negative values, overflow, and impossible subsets as unusable measurements.

Example: input 1,000, cached input 600, output 200, reasoning output 80 means 1,200 total tokens.
The price uses 400 uncached input, 600 cached input, and 200 output tokens.
Reasoning 80 is visible detail, not an additional price term.
For a nonzero native cache-write category, preserve it as optional `ReportedCacheWriteInputTokens` detail.
Do not populate the existing independently additive `CachedWriteTokens` until a reviewed source-specific rule establishes its meaning.
Until that rule exists, keep the price unavailable and mark the breakdown incomplete.
Do not silently discard that field or invent an additional input charge.

## Attribution and aggregation

Persist each attributable `rawResponse/completed` measurement once when it arrives.
Derive observation identity from Kandev session, native thread, and native response ID, excluding process execution ID.
This makes reconnect replay idempotent without suppressing a distinct later response.
Validate the native thread binding before the orchestrator publishes the accounting event.
Never trust a provider string as a Kandev task or session ID.

Prompt usage without native identity derives its observation identity from session, execution, prompt generation and the turn captured on the frame.
The generation restarts with the backend while an execution can survive it, so the generation alone does not identify a turn.
A frame without a captured turn keeps the identity without one, so a replay stays idempotent; such an identity can repeat after a restart.

Root native turns bind to the actual Kandev turn at dispatch.
Children inherit the original root-turn association at spawn and keep their own native turn IDs.
Unbound events remain pending in a bounded buffer. On expiry, record a diagnostic gap instead of guessing attribution.
Root-turn cost includes direct and attributable child observations, with separate subtotals.
Session cost sums each observation once. Descendant rollups are display projections, not additional ledger rows.

Capture the model and Kandev prompt generation when a provider turn is first bound.
Delayed response observations and fallback snapshots use that captured attribution even if a later prompt changes the selected model or active generation.
A response to a provider turn unknown to a replacement adapter carries its
native identity for durable lookup, with model and prompt generation supplied
only by established attribution. Unbound observations enter bounded recovery.
Child observations use the child binding's model and generation, while retaining the originating root Kandev turn.
Duplicate start notifications must not replace an established attribution.

`tokenUsage.total` is a cumulative snapshot, not an increment.
`tokenUsage.last` is last-response/context detail, not whole-turn work.
On resume or fork, use restored snapshots as baselines only.
When exact response observations exist, do not also record their cumulative totals or terminal prompt summary.

If no response observations arrive during a turn, a complete monotonic baseline-to-final delta can produce one `turn_fallback` row.
Use a deterministic scoped provider-thread/epoch/native-turn fallback key and label it estimated.
If boundaries are missing, counters reset, or history replays, leave the turn incomplete and do not invent a delta.
If response observations cover only part of a turn, retain them as partial. Do not add an unproven remainder.
Serialize fallback selection at terminal processing and persist the selected mode.
Late response frames cannot add a second accounting mode for the same finalized turn.
The inspection fixture must establish normal event ordering before exact completeness is advertised.

Persist in-flight response observations so interrupted or crashed turns retain known work.
A completion changes attribution/completeness state, not previously recorded token amounts.
A later child completion updates its originating turn projection without generating another root completion.

## Persistence and compatibility

Extend the ledger with nullable native thread/turn/response/item identities, scope, and measurement-source columns.
Add optional subset and attribution handling to the task writer and its mirrored wire decoder.
Keep the existing bounded queue, integer arithmetic, append-only rows, ownership validation, and transactional session rollup.
Preserve old columns and API fields for plugin compatibility.
Add a small attribution/completeness record keyed by scoped provider thread, epoch and native turn for baseline, mode, terminal status, and recovery gaps.
This record can change state; usage amounts remain immutable.

Introduce one usage-observation publisher in the orchestrator that reuses the existing usage bus subject with versioned payloads.
The existing `publishPromptUsage` path remains for ACP.
Suppress native terminal-summary publication when native observation accounting owns the turn.
For task-backed Office work consume the accepted projection described below. Keep the existing independent taskless path.
Keep shared token/price arithmetic in `internal/common/costs`; task code must not import Office.
Office deduplicates the same observation IDs and must not treat a child observation as a new agent run.
No second task-ledger writer or plugin-side cost calculator is introduced.

Schema changes support SQLite and PostgreSQL through the current repository migration patterns.
Existing rows remain immutable. New fields default absent, and unknown observation schemas fail visibly rather than guess their meaning.

## Prices and estimates

Keep existing provenance: `provider_reported`, `models_dev_list`, and `unpriced`.
Separate token completeness from cost provenance. Exact tokens can still have an estimated price.
Use the recorded actual model and service tier when a reviewed rate exists.
Missing model identity or an unpriced tier produces an unavailable cost, not a guessed default-model price.

Do not map `usageMetadata.amount` to `ProviderReportedCostSubcents` until currency and units have authoritative evidence.
The debugger can expose the raw field. Production only retains allow-listed typed metadata.
The first version can show per-response and per-turn calculated USD estimates using existing catalogue rates.
Subscription wording states that this is an API-equivalent estimate, not an additional subscription charge.

When available, `threadUsage.estimatedUsageUsdMicros` produces a separate provider-estimate snapshot.
Store amount, currency, thread scope, observed time, and stale/unavailable state without adding it to ledger totals.
Use int64 decimal parsing and decimal strings across browser boundaries when values exceed safe JSON integer precision.
Credit micros stay credits and never pass through a USD formatter.
Refresh on explicit detail requests and completed root turns with bounded coalescing, not per text delta.
Failure does not block chat or erase the last known snapshot.
Forked thread estimates can include inherited history, so label their native-thread scope explicitly and keep session recorded totals separate.

## Read surface and presentation

Keep existing task/session totals routes.
Add authorized `GET /tasks/:id/sessions/:sessionId/usage/turns` with cursor and limit.
Add `GET /tasks/:id/sessions/:sessionId/usage/turns/:turnId` for one Kandev turn and its bounded response detail.
Include counts, per-category presence, completeness, direct/child subtotals, price sources, and last-response detail.
Native thread IDs never replace Kandev route ownership.

Publish a small `session.usage_updated` invalidation after a committed ledger write.
Frontend reads the committed projection; it does not calculate USD from streamed tokens.
Coalesce invalidations and refresh on reconnect, session activation, and explicit detail opening.
Guard late fetches by task/session identity. A pricing delay shows pending state rather than zero.
Store a latest response summary without implying a one-to-one match to the last rendered message.
Show the latest turn's usage inside the unified disclosure, not on every text fragment.

For REQ-COSTS-CONVERSATION-USAGE-003, the [standard phone task header](../../ui/system-design/phone-composer-actions.md#task-header-and-status)
owns the labelled Usage trigger. Keep the existing usage hook and drawer
state above the navigation sheet so closing navigation preserves the
selected turn. Preserve the loading, failed and empty gates. Return focus
to the header menu after the drawer closes.

On other active layouts, the task/session-scoped `ConversationUsageDisplay` lives in `ChatStatusBar`'s right-hand controls above the composer, beside Threads, transcript navigation, and Share. `MessageListFooter` no longer mounts it. An archived transcript has no composer status row, so `ChatFooter` keeps the same control beside Jump to latest in the read-only archived banner. Both paths use the selected task/session identity, existing usage hook, committed projections, `conversation-usage-trigger` identity, and latest-turn/session breakdown. Render the active right-hand cluster when a task and session are present so pending and failed reads can surface, but leave no blank control or gap when the usage component returns nothing. Keep a proceed action right-aligned in the same action group even when Usage returns nothing. A session switch must replace the displayed usage with the newly selected session's data.

Desktop: a stats icon without visible text opens the existing usage popover. Give the icon the localized Usage accessible name and a hover/focus tooltip; keep its compact size aligned with adjacent status-row icons.
Phone and coarse pointers: the available trigger has a touch-sized target and opens the inset drawer when the mobile breakpoint is active or the shared `useTouchDrawer()` policy is true. This keeps narrow fine-pointer windows on the phone path as well as coarse-pointer devices. Reuse the `MobilePickerSheet` geometry pattern. The status row may wrap at narrow widths, but the controls remain reachable without horizontal page scrolling.
Order: this turn, last response, direct/child split, token breakdown, price provenance, then session totals.
A long response list uses one scrollable body with a fixed header and safe-area padding.
Use a 44px touch target and the adjacent status-row icon size on desktop, with localized labels, focus return, and no horizontal page overflow. Hide the desktop tooltip while its popover is open, including after keyboard activation.
Context occupancy stays in its existing control with corrected native provenance.

## Validation

Prove two responses within one turn, duplicate replay, resume baselines, interrupted turns, late child usage, and fork history exclusion.
Test 1,000/600/200/80 breakdown arithmetic and mixed ACP/native aggregates.
Test exact zero, missing counts, unavailable prices, unknown currency, unknown tiers, and integer overflow.
Test both Office and task consumers against the same observation, with the plugin absent and Office disabled in the UI scenario.
Test authorization and stale response guards for every read route.
Desktop and mobile E2E cover detail access, pending/error states, reload, background activity, and provenance labels.

## Live acceptance and recovery

REQ-COSTS-CONVERSATION-USAGE-005 extends the persistence contract under the
[accepted usage decision](../../../decisions/2026-12-19-accepted-usage.md).

### Observation and scope

Carry an additive versioned envelope through agentctl streams, lifecycle and the
task writer decoder. Tag each dimension independently with scope, presence, source,
increment or cumulative, currency, precision, transport and lifecycle evidence
(create, restore, live, terminal). Preserve old prompt deltas as increments. Never
infer cumulative semantics from a rising value. For OpenCode ACP retain the
original cumulative reading through prompt completion, bypass local cost
subtraction and keep typed prompt tokens separate. Context growth is a gauge,
never an input to token pricing. Codex ACP last-request counts remain estimates
with partial turn coverage. Do not mix the two Codex transports.

Use an opaque stable provider account namespace from verified connection identity,
provider, native thread, counter family, currency and proved epoch. Scope access
through server-authorized ownership. Store a unique counter across Kandev sessions,
with a separate permission fence on lookup, transfer and erasure. Never expose
another owner's totals. A profile name, mutable model, executor PID, new Kandev
session or adapter restart cannot identify a fresh counter. Where stable identity
or authorized continuity is unavailable, withhold ambiguous deltas and record a gap.
A proved new empty thread or explicit provider reset with a distinct generation
can start at zero. Fork inheritance requires a verified starting snapshot. A
counter sample without verified account and epoch identity records a
`missing_counter_identity` gap instead of borrowing a shared default counter.

Quantize each finite nonnegative USD sample once by truncating amount times 10000
with checked range before conversion, retaining existing ACP precision. Reject
invalid, overflowing or unrecognized units for USD accounting. Preserve presence
through common pricing, including explicit zero. Unsupported amounts never become
USD. Price independently measured tokens only when the monetary observation is
absent and the model and rate are known. Never substitute a list price for a
withheld cumulative interval. Retain the source and rate snapshot.

### Counter boundaries

Serialize each counter's dispatch and end observations by verified provider order.
Bind the start to a counter revision. A valid restored predecessor, verified
pre-prompt replay or contiguous accepted high water supplies the start. Historical
frames never emit spend. Recheck continuity across disconnects, missed prompts,
external activity and competing owners. A missing upgrade balance makes the first
trusted endpoint baseline-only with a gap. Never sum old deltas to manufacture
one. Replayed stale loads cannot replace a newer checkpoint.

For a matching start and final observation subtract quantized integers. Equal
observed readings produce present zero. An absent endpoint leaves the high water
unchanged and marks continuity unknown in the durable checkpoint. The next
monotonic endpoint establishes a new baseline without charging the unknown
interval. Keep independently measured tokens at both gap boundaries. Ignore proved
stale frames. Quarantine unexplained decreases, preserve the high water and mark
coverage incomplete. On rebound count at most proved growth above the high water.
A later epoch cannot be changed by earlier frames. Buffer an out-of-order successor
until its predecessor settles. If order or exclusive coverage cannot be proved,
report the interval unresolved and anchor the next trustworthy boundary without
charging the combined interval to the last turn.

### Native attribution and selection

At dispatch persist the execution, generation, immutable task/session/turn,
workflow run, step, usage binding, profile and actual model. Attach native thread
and turn on validated start. Capture child spawn with parent tool call, child
thread, model and originating root before binding child turns. Preserve the first
binding across repeat starts, interruption, terminal state and process restart.
In resolveNativeUsageObservation verify all supplied IDs against that mapping,
including task ownership. Never use an unrelated active turn. Hold unresolved
typed observations by scope with a per-scope count, byte cap and expiry. Retry
on binding and startup, expire to a reasoned gap and retain no raw frame.

For app-server keep snapshots by native turn and order. Only an eligible predecessor
can seed the next turn. Validate required field presence, subsets, totals,
overflow and component-wise monotonicity before selection. Do not let zero-value
decoding, stale totals or an invalid response claim a mode. Persist observations
in flight. Serialize selection under the same turn lock as insertion. A first
valid response commits response mode, deduplicated by native response identity.
Missing responses leave partial coverage. At completion with no accepted response
wait for a verified final same-turn snapshot and complete predecessor. A cached
prior total or intermediate update cannot prove finality. Require transport
ordering evidence or an authoritative final read. Timeout alone proves nothing.
For successor turns, the first same-turn snapshot must corroborate the
predecessor boundary. Subtract the validated `tokenUsage.last` from that
snapshot's cumulative total and require the result to match the predecessor's
completed total component by component. Use `last` only for this check.
A later increase attributed to a completed turn invalidates that turn's
boundary for subsequent accounting and records a sanitized adapter diagnostic.
Retry on delayed evidence. Persist one estimated fallback if verified, including
a genuinely measured zero. Ignore competing modes after commit and count conflicts.
Never charge terminal summaries again. Separate child counters from parent totals
and withhold ambiguous inclusive overlap.

### Commit and delivery

Add indexed counter, turn/binding, pending observation, acceptance receipt and
Office delivery records via additive SQLite and PostgreSQL migrations. Keep
legacy event IDs readable. Use a unique scoped contribution key independent of
Kandev session for cumulative and native replay, with a separate exclusive mode
per native turn. Bind ACP retries to the durable dispatch and endpoint revision.
Reject conflicting evidence under one key. No random ID fallback for these paths.

Keep the bounded writer queue as a wakeup. Stage validated typed work durably
before acknowledging admission through the orchestrator, using the existing bus
for notification. Preserve the original occurrence time and head-of-line order
across retries. Retry pending keys in bounded pages on restart or lost wakeup.
Cap outstanding bytes and age. Fail admission explicitly on exhaustion or storage
failure, retry from the producer where possible and fence continuity on loss.
Exhausted admission retries leave an admission-failure gap and preserve the
highest known cumulative endpoint without booking cost. A lower endpoint
cannot re-establish continuity. The first subsequent monotonic sample anchors
the counter before billing resumes. Notification failures after durable
admission leave the staged measurement available for recovery.
Record sanitized stage, transport, reason and opaque correlation ID for decode,
binding, publish, queue, shutdown, validation, duplicate, mode conflict, retention,
write and delivery outcomes. Expose these outcomes through structured backend logs. Extend the writer's
existing task_usage_events_dropped_total for actual drops with bounded reason
labels. Keep correlation IDs out of metrics. Emit pending and settled Office
delivery outcomes keyed by the same opaque receipt reference. The operator
audit reads outstanding obligations after restart. Existing chat loading and
partial pricing states remain separate from Office delivery. No payloads,
paths, credentials or raw provider IDs.

In insertUsageEventAndRollup acquire ownership and counter locks in stable order
(SQLite write transaction, PostgreSQL unique upsert and row lock). Recheck
revision, mode, session and erasure before applying. Never detach a mismatched
scoped event into task-only spend. Commit receipt, checkpoint, event, rollup,
native retention when enabled, pending disposition and eligible Office obligation
together. The orchestrator obtains durable staging acknowledgement before
publishing prompt usage notifications or deleting recovered observations.
An unresolved native observation stays in bounded recovery until admission or
expiry. Staging preserves the producing turn's occurrence time. Baseline-only
observations commit a gap receipt without a charged row.
Rollback all on failure and retry the entire decision on contention. Invalidate
reads only after commit.

Both engines use task/repository/sqlite and office/repository/sqlite. Extend
usage_events_migrations.go for task checkpoints, obligations and correction
receipts. Add the Office delivery receipt schema to base.go for fresh stores
and base_migrations.go for upgrades alongside migrateCostEventContract.
Use dialect-aware DDL and binding in both. Preserve office_budget_policies
and revision-fenced office_budget_claims. Period spend comes from windowed
office_cost_events sums in costs.go. Do not maintain a second period balance
or replay historical threshold actions during corrections.

Route task-backed Office consumption away from raw prompt pricing. Deliver the
accepted ID, original execution fields, occurrence period, token breakdown,
price and provenance through the existing Office service. Store the Office cost
event with its deduplication receipt. Settle the obligation after evaluating
the entire occurrence period through its exclusive end and completing any
required pause. Retry until acknowledged, including crash after commit.
Publish the existing cost notification on settlement, including when a retry
uses the receipt from an earlier attempt.
Mark pending delivery observable and drain in order
per budget. When the obligation table exists, route every task-backed frame
through obligations; stop at a blocked predecessor and schedule a bounded timer
retry. Cancel scheduled work and join active deliveries on shutdown.
Keep taskless handling separate and prevent
child run multiplication.
Use existing retention and erasure fences for all new records. Expired checkpoints
require fresh evidence. Preserve independent live recording and the
[history import contract](usage-history-import.md), including source selection,
[ownership publication](codex-usage-ownership.md) and independent flags.
For the Session Cost preview's trusted transcript aggregates, publish native
and imported usage under the same transcript selection work. Keep imported
segments distinct by their model, pricing and coverage dimensions so the
selector can choose a representation for each metric without summing overlap.
On the next authorized ownership publication the Host can update the retained
aggregate from accepted claims, including claims preserved by an incremental
pass. The native ledger and imported claim identities remain intact.

## Historical reconciliation

REQ-COSTS-CONVERSATION-USAGE-006 uses a source-built cmd/usage-reconcile.
The command wires internal/costs/reconcile to transaction-scoped interfaces
implemented by task, Office and analytics repositories. Only the coordinator
owns commit and rollback. Task code never imports Office. Use the same
database handle and pass one transaction through all helpers, including
analytics native retention and projection publication. Fail closed if stores
cannot share that transaction.

Require explicit
authorized workspace, task/session or time bounds and a read-only evidence
manifest. Audit and dry-run open read-only snapshots without service startup,
migration, collector, checkpoint writes or provider mutation. Keyset-page indexed
rows and stream allow-listed evidence within file, byte, row and deadline limits.
Use a fixed-size keyed-hash filter and evidence offsets rather than retaining raw
identity keys or unbounded seen lists. Return an opaque scope and revision-bound
cursor with incomplete counts. Do not follow arbitrary paths or rescan unchanged
payloads. Redact output to opaque references, provenance, before/after
components, coverage and reasons.

Compare by owner, epoch, currency, model, period and coverage. Trace native rows
to session counters, task and workflow reads, Office events and budgets. Compare
Office effects by day and workflow projections against turn metadata. Compare
optional retained native and imported winners separately using the existing
Stats selector. No history access with the flag off. A thread total, time match,
missing row alone or transcript aggregate cannot prove a turn. Require unique
binding, complete ordered boundaries or validated response IDs, matching pricing
evidence and complete affected dependencies. A proposed amount requires checked
derivation from `provider_reported` cumulative before/after evidence or
`models_dev_list` rate fields at a named pricing catalog version and a verified
turn binding; metadata alone is unproved. Attribution moves must carry the same
proof and unchanged amounts. Report definite aggregate errors separately from
repairable allocations. Missing, revoked, erased, overlapping, unproved or
conflicting evidence blocks that group.

Apply only an explicit reviewed digest after fresh evidence validation and backup.
The digest covers the exact typed correction entries. Apply replays the complete
evidence from the beginning and repeats the bounded materialized comparisons.
Reported comparisons can span multiple pages. Preserve earlier blocking
comparisons through continuation.
Lock the full connected correction group in deterministic order, recheck scope,
revisions, retention and current effective values. Abort stale or oversized groups.
Append a unique correction receipt with source digest, reason, previous version,
old and new contribution and attribution. Overlay effective versions on ledger
reads, including moves between owners and proved missing contributions. Never
edit raw rows. Update both sides of materialized rollups, applicable Office
events and budget periods and enabled native projections in one database
transaction via transaction-scoped repository helpers. Update projection
contribution metric totals, daily and lifetime summaries, and fail closed if an
installed projection lacks a bucket, fact or contribution or exceeds the bounded
fact limit. Fence pending deliveries and concurrent import publication. Leave
imported winners and collector state untouched. Refuse application if any
dependent effect cannot participate safely.
Verify readback, resume by receipt after interruption and skip completed digests.
Undo by reviewed inverse against the unchanged current version, never resurrect
erased evidence or repeat past routing actions. Apply existing cleanup to receipts.

## Account for ACP v2 spend once

[ACP v2 cost design](acp-v2-cost.md) defines the counter lifecycle and coverage rules for REQ-COSTS-CONVERSATION-USAGE-008.
