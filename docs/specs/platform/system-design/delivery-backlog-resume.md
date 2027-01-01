---
status: draft
system: platform
created: 2026-12-29
requirements:
  - REQ-PLATFORM-BACKLOG-RESUME-001
  - REQ-PLATFORM-BACKLOG-RESUME-002
---

# Delivery backlog recovery design

Platform owns agentctl delivery, stream admission and deadline coordination.
The [requirement](../requirements/delivery-backlog-resume.md) extends
[durable delivery](durable-agent-delivery.md). Agents owns
[startup failure presentation](../../agents/system-design/session-startup-failure-explanations.md).

## Requirement mapping

| REQ-PLATFORM-BACKLOG-RESUME-001 | Responsibility |
| --- | --- |
| .1 | [Status reads](#status-reads) |
| .2 | [Acknowledgment](#acknowledgment) |
| .3 | [Startup](#startup) |
| .4 | [Failure and recovery](#failure-and-recovery) |
| .5, .6 | [Operation reads](#operation-reads) |
| .7 | [Stalled acknowledgment](#stalled-acknowledgment) |

REQ-PLATFORM-BACKLOG-RESUME-002.1 through .5 map to [Automatic startup retry](#automatic-startup-retry).
Criteria .6 through .8 and the visible states of .2 map to [Slim bar](#slim-bar).

## Operation reads

Pass the caller context through `RecoveryDescriptor`,
`recoveryScheduledOperationsTx`, `OpenOperations`, `OperationEvidence`
and `OperationEvents` into `mergeRetainedOperationRecords` where used and
`scanRetainedOperationEvents`. Check before decoding each event, after
expensive decoding and before returning success. Propagate the context error
without returning partial evidence or publishing partial cache state. Exit
the bbolt view and release the journal read lock normally. Cancellation does
not interrupt an individual decode or authorize closing a live handle.
Test actual cancellation inside the loop, including the HTTP request context.

### Proving coverage

Use the same decision in full scheduled summaries and `OpenOperations`.
Both require `Started`, set only by `turn_started`. Text or tool events
without a start cannot introduce a result. Keep the existing indexed lookup
and miss fallback for `OperationEvidence`, and the actual event read for
`OperationEvents`. Those APIs can require evidence without a start.

In one transaction load stored records, validating keys and IDs. A freshly
created or fully rebuilt index maintained by `updateOperationStateTx` covers
all starts until eviction. Only use the stored records alone below
`maxTrackedOperationsPerStream` (64) with proven coverage. At 64, after
eviction, on missing buckets with retained output or when proof is absent,
run the cancellable merge. Preserve the existing ordering, summary limit,
uncertainty, terminal and privacy rules. Empty retained ranges need no scan.
Never use a record count to infer that a scheduled operation has finished.

A version 2 journal can be reopened by a writer predating the operations
bucket. That writer can append a missing ID without changing the existing
bucket. `ensureOperationStateOnOpen` only rebuilds an absent root bucket.
For an existing index, verify coverage on the first full read that needs it
when the stream has retained events and fewer than 64 records. Walk from
the newest retained event back and stop at the first unverified sequence.
Read the bounded type field before the payload in the journal writer's
envelope. Decode a started event to check its operation ID and indexed
sequence, including the payload ID fallback. Treat unfamiliar envelopes as
unverified. Cache the boundary for the handle only after a successful check.
An older writer cannot append while this handle is open, and current appends
update the index in the event transaction. Recompute on reopen. A full
descriptor verifies required metadata, with retained event bodies checked
during replay or reconstruction. Measure open, first and repeated full reads
separately.

While any unproven prefix remains unacknowledged, preserve the reference
merge. This optimization must agree with the old merge, including its
precedence for already stored IDs. It does not repair conflicting historical
records. Current writes update index and event atomically. Rollover requires
a drained predecessor and moves the operation bucket to a zero-cursor
successor. Abandonment deletes events and operations together. Never transfer
a predecessor's coverage assumption or let a stale decision bless a reused
stream. A stale unproven boundary may only force extra verification. Include
read-only open, writable reopen, compaction and transaction rollback in tests.

## Status reads

The existing authenticated GET `/api/v1/agent/delivery` returns a recovery
descriptor. Building scheduled operation summaries merges stored records with
retained events. The operation bucket can evict entries, so its presence alone
cannot establish completeness.

Reserve the optional `view=cursor` query for the ACK worker and startup
preflight. They must progress even when the index is saturated or unproven. An absent or
unrecognized view retains full behavior. Share stream selection, authorization,
process identity, storage diagnostics and error mapping in
`handleDeliveryStatus` and `Manager.DeliveryRecoveryDescriptor`. Factor the
journal read so both views use the same consistent bbolt snapshot of stream
metadata and submission summaries, including counts, truncation and uncertainty.
Only the full view calls `recoveryScheduledOperationsTx`. The cursor view
neither walks retained events nor loads operation records. Its cost still
depends on submission metadata. Corrupt required metadata must fail, and
replay still checks the actual events it consumes.

### Failures and client state

For both views, keep the specific owner error and the unavailable-storage
response when opening fails. If the journal is open but the descriptor read
fails, explicitly write a typed non-2xx error through `writeDeliveryError`.
Do not return from `getDeliveryJournal` success without a response. Map
cancellation and expiry to distinct safe errors when the transport is still
writable. A disconnected caller may only observe its context error. Reject an
empty, whitespace-only, null or malformed successful status body before cache
mutation or legacy fallback. Scope body validation to status reads so intentional
204 responses to mutations keep working. Preserve explicit legacy capability
handling and existing authenticated route checks.

Give cursor consumers a dedicated client read. Older peers may ignore the query
and return a full report. Under the client mutex, keep a transport snapshot of
the producer ID, capability and replay budget from the latest valid status of
either view for this connection. Use that ID for `ProcessManagerID()`. Keep
explicit initialization capability first for `DurableDeliveryCapability()`
and its positive replay limit first for `DeliveryReplayPageLimit()`, then
the snapshot limit, then one event. Only the default full read can populate
`DeliveryRecoveryDescriptor()`. A same-owner cursor read preserves that full
snapshot. A changed manager or stream generation invalidates it before exposing
the new identity. A closed or replaced client discards both snapshots. Fence
late responses by connection and request generation to prevent regression.
Never use a cached value to authorize release. Verify managed exit filtering
against both producer IDs. No journal migration or negotiation is necessary.

### Consumer selection

| Consumer | View and reason | Effective bound |
| --- | --- | --- |
| `deliveryAckSender` | Cursor for owner, range and progress | Three seconds including barrier and release |
| `initialDeliveryReplayCursor` | Cursor for ownership, submission summaries and replay coverage | Startup preflight |
| Expired replay reconciliation, `validateStandaloneOwnerDelivery`, `validateReconnectDeliveryIdentity`, `withAgentProcessGroup`, `DurableDeliveryCapabilityForExecution` | Full by default, using the shared journal optimization | Current caller and HTTP limit |
| `discoverDeliveryStatus` then `restoreRecoveredDelivery` | Full for surviving standalone instance inventory and scheduled turn restoration | Configured discovery read, default two seconds and two retries |
| `acknowledgeNativeResumeDeliveryStrict` | Full before and after retirement, preserving the existing shared status helper | Native resume caller and HTTP limit per read |
| `nativeResumeDeliveryProof` and `nativeResumeStreamAdvanced` | Full pair because `sameDeliveryRecordDescriptor` compares scheduled evidence | Caller and HTTP limit initially. After verified lag or progress, the existing ten-second projection wait also applies |
| Adoption, record reconstruction, provider and scheduled reconciliation | Full whenever decisions require recovery evidence | Existing operation and transport limits |

The ordinary HTTP client caps each read at 60 seconds by default. Never extend
a shorter caller deadline. Prove surviving standalone discovery
with a large covered journal through the real full endpoint under
[executor survival](../../executors/requirements/agent-survival-across-restart.md)
AC-EXECUTORS-SURVIVAL-002.13. No deadline changes. Saturated or unproven
indexes and older helpers can still exceed that budget. Exhaustion retains
the existing refusal without takeover or missing scheduled evidence.
Keep [projection waiting](../requirements/durable-agent-delivery.md)
AC-PLATFORM-DURABLE-AGENT-DELIVERY-006.25 independent. Verify that changing
scheduled evidence invalidates proof. These full reads carry no cursor cost
guarantee.

## Acknowledgment

Use the cursor view in `deliveryAckSender`. Keep the three-second per-attempt
budget and the single worker per stream. Validate the pinned connection,
identity, replay range and current execution before release. A peer already at
or above the target completes an idempotent retry. Otherwise use only
`deliveryJournalReleaser` under the existing
[durability barrier](../../../decisions/2026-10-29-coalesced-delivery-durability-barrier.md).
A failed barrier sends nothing. Preserve the highest pending sequence across
timeout and concurrent arrivals, retry on the existing backoff without new
traffic, and stop stale workers on cancellation or owner mismatch. A replacement
waits for its predecessor and derives pending progress from durable state.
Recheck the journal watermark independently of the worker's local success.
Release through a verified cursor may delete events, so the no-scan guarantee
applies to status reads, not deletion or actual replay.

### Release under pressure

Measure status, barrier, bbolt update, compaction and response separately
before changing the release strategy. The three seconds cover the entire
attempt. Inject cancellation in `pruneSubmissionPayloadTx` after deleting
events with an eligible completed submission. A failed transaction rolls back
the watermark, event deletion and payload pruning together. A lost response
after commit requires a fresh authenticated read before retry.

Keep the existing atomic release and inline `CompactIfNeeded`. Measure the
healthy path with a prunable submission and concurrent readers. Capture lock
wait and copy time separately from the commit. If healthy attempts miss the
budget, keep the order open and revisit the measured stage before changing
release semantics. Injected cancellation is a correctness test only.

### Stalled acknowledgment

Use the existing worker clock and failure callback in `durable_delivery_ack.go`.
Start the no-progress interval on transition to pending. On the first retry
failure at or beyond five minutes emit one error for the owning stream,
then suppress repeated identical warnings for that stall. Include elapsed
duration, bounded reason, last successful cursor and pending target with
existing log correlation. Never include event contents, credentials or
identifier metric labels. New target arrivals, retry scheduling and failed
barriers do not reset the interval. Reset on a confirmed higher acknowledgment
(including recovery of a lost response), starting a fresh interval if more
remains. Clear on drain. Retired workers emit no alerts. Scope deduplication
to the owning worker lifetime, without persistent alert state or a new timer.
Record the signal in [operator guidance](../../../agent-observability.md).

## Startup

In `initialDeliveryReplayCursor`, use the cursor view and retain all descriptor,
checkpoint, inbox projection and gap checks. Preserve full reads wherever
operation evidence informs recovery. Follow
[ACP-first recovery](../../../decisions/2026-12-02-acp-first-delivery-recovery.md)
for incomplete records. Never infer native state loss from timing.

Use one attempt-aware wait helper for the following paths. Start each launch
phase with the derived `AgentLaunchTimeout` (ten minutes setup plus five
minutes by default) under [launch policy](../../../decisions/2026-08-12-setup-timeout-owns-launch-budget.md).
With no parent deadline the default cap is 15 minutes. An earlier parent wins.
Preflight and dial share the remaining phase time, with no reset on retries.
Start the ten-second socket allowance only at dial. Keep workspace attachment
concurrent. On every path check caller cancellation, the matching generation's
`deliveryStreamFailureSnapshot()` and actual attachment before proceeding.
Channel closure alone is insufficient. Preserve already-attached fast paths.

| Caller | Required behavior after successful attachment |
| --- | --- |
| `initializeACPConnection` | Initialize using the requested native identity or the existing new-session policy |
| `initializeACPSessionForRestart` | Use session/new only. Check cancellation and recorded failure before initialization |
| `resumeACPSessionAfterAgentStartedInterrupt` | Reload the retained native ID, never silently create a replacement |
| `attachExistingAgentStreams` | Replay the live owner's tail only after attachment |
| `restoreReboundACPSession` | Replace the combined rebound wait before restoring configuration |
| `ensureCursorMCPRecoveryAgentStream` | Keep its unavailable sentinel and preserve the underlying cause |
| `ReconnectAll` via `ConnectAllAndWait` | Remove the combined ten-second wrapper. Keep separate readiness and catalog bounds, remote Docker loss handling and existing ownership checks |

Keep the independent ten-second agentctl readiness probe. For its asynchronous
fallback, apply the same bounded attempt under the stream manager lifetime
without blocking the caller. Keep the catalog refresh separately bounded to ten
seconds after attachment. Passive reconnect errors stay on their existing
reconciliation path. Only failed user startup renders the startup card.

The startup caller owns cancellation of unfinished preflight and dial work.
Propagate it through SQL, HTTP and the pending socket. Use the existing
dial ownership checks at installation and retire only that attempt on timeout.
Once installed successfully, the reader and monitor keep their execution
lifetime. Releasing a startup context must leave them running. A superseded
attempt cannot signal success, close the successor or schedule a stale release.
Keep standalone reconnect and reattach ownership rules intact.

## Retry after a failed launch

For .3 the next Resume can encounter a workspace-only execution created
after the first attempt failed. Apply the existing [Agents cleanup contract](../../agents/requirements/agent-resume-runtime-recovery.md)
and [runtime recovery design](../../agents/system-design/agent-resume-runtime-recovery.md)
before launch. [Instance stop semantics](agentctl-instance-stop.md) govern
control responses, resource release and failed stops.

For terminal Resume only, carry the original cancellable attempt and captured
execution identity through `cleanupStaleExecutionBeforeResume` and
`cleanupTrackedExecution`. Scope reconciliation to a stale standalone
workspace owned by this attempt. Do not extend ordinary stops or idle reclaim.
Keep the session resume lock and execution lifecycle protections. The control
handler detaches teardown with a 15-second context. Writer drain and exclusive
journal close may outlive it. The 30-second DELETE client timeout establishes
no outcome. Never use a detached cleanup context as launch authority.

If that client timeout fires while the caller remains active, use
`GetInstanceExact` on the same authenticated control owner. Pin the runtime
epoch and captured instance, task, session and lease generation where available.
Bound each read by the remaining parent budget and existing control timeout.
Use cancellable backoff starting at 250 ms and capped at two seconds while
the same instance reports stopping. Stop waiting at the earlier of caller
expiry or 90 seconds from DELETE admission, within the derived launch cap.
This internal ceiling covers the observed 78-second stop without occupying
the session for the entire default launch allowance. Avoid sleeping under
a global lock or the shared retention mutation guard. Revalidate the guard,
execution identity, runtime epoch and resume authority before committing
cleanup or launching. The server owns the original stop even if the caller
leaves. A later caller must establish its own authority.

Only confirmed absence (`ErrInstanceNotFound` from the exact route on that
same owner) can recover a lost response. Preserve ordinary successful DELETE
handling. On explicit stop error, an ambiguous or unsupported response,
identity change, live target, cancellation or expiry, do not release
inventory, credentials or workspace, invoke the success callback or start a
replacement. Preserve existing cleanup feedback for unconfirmed stops and
cancellation semantics for cancelled calls. A late stop cannot itself launch
anything. When the exact instance is still present after the whole 90-second
window, running or stopping, the next Resume sends the stop again. The owner
serializes it with any teardown in progress.
Keep native identity and accept exactly one authorized retry. Time teardown
stages separately before choosing any stage-specific optimization.

## Automatic startup retry

### Admission and single ownership

Scope the round to interactive restoration of a saved ACP conversation.
At session admission in `LaunchSession` (task open) or `RecoverSession`
(manual Resume), capture session, task, profile, native ID, prior recoverable
state and the observed session revision. Serialize claims per session.
Use a stable intent ID for duplicate deliveries and a new round generation
for each accepted intent. Reject stale revisions. Concurrent opens join
the winner. A distinct manual Resume supersedes it after cancellation.
Acknowledge admission promptly within the web recovery RPC timeout.
Publish round ID, phase, ordinal and next wake time through session updates
and read-only status so a joining view needs no timer or launch request.

In `processResumeStatus`, retain the persisted bootstrap failure guard except
for a deliberate new task entry after typed transient exhaustion. Issue one
open intent per navigation, consuming it even on refusal. Rehydration, reload,
reconnect, focus and status polling only observe. Preserve the active-start
guard and disable silent fallback for round-owned intents. A disconnected
browser leaves the accepted backend work running.

Recheck launch policy before each try and again before dispatch. Preserve
prevent-auto-start for opens, capacity, archive, workflow parking, Office
and automation ownership. Pin `RequiredNativeConversationID` and
`NoInitialPrompt` through asynchronous startup. Permit only `session/load`
of that ID. Exclude prompt replay, continuation, queue drain, fresh fallback,
workspace auto-restore and alternate profile selection by the round.

### Failure routing and time

The agent-process bootstrap path calls `handleAgentStartFailed` before
`commitBootstrapFailure`. An ordinary deadline bypasses the agent and turn
event path to `handleTransientFailure`. The separate recorded-launch callback
requires a stamped failed primary and failed task on a different path.
Route owned failures to one disposition before bootstrap commit, synchronous
Resume rollback or asynchronous failure publication, including cleanup
before STARTING. Preserve existing cancellation and ownership checks first.
Consume each attempt outcome once. Exclude these attempts, including the
terminal result, from the recorded-launch retry and prompt retry workers.

Classify structured causes before sanitizing. Cancellation and permanent
or conflicting evidence win over a nested timeout. Allow only an expired
startup stage with a live round, SQLite BUSY or LOCKED including extended
codes, a typed agentctl transport timeout or the same verified instance
still stopping. Never infer eligibility from text. On ambiguous storage
writes reread the committed attempt before proceeding. Without confirmed
authority, refuse launch. Preserve the original safe cause on exhaustion.

Use the service worker lifetime and `RetryClock` for cancellable waits.
Start one absolute 180-second clock at admission. Count the initial attempt
as one and wait five then fifteen seconds after failed attempts. Each try
gets at most 90 seconds including cleanup and startup, clipped to remaining
round time and any shorter applicable parent or stage deadline. Preserve
the ten-second dial limit. The ordinary 15-minute phase cap cannot extend
this deadline, even across detached launch phases. Expiry ends the round
even during backoff. A slow try can leave fewer than three attempts.

Apply [stop confirmation](#retry-after-a-failed-launch) on every try.
Keep the original DELETE timestamp and owner across attempts. Never reset
its 90-second wait or repeat an ambiguous DELETE. If the previous try
expired with verified stopping, a later try may make a fresh bounded
identity check for absence before launch. Still stopping consumes a try.
Unknown, replaced or live owners block launch. Retain the cleanup cause
on refusal. Release locks during backoff and fence late results.

### State and interruption

Before side effects persist a conditional recovery marker with generation,
prior state and native identity. Keep cleanup eligibility based on the
captured state even when projecting STARTING. While waiting, show STARTING
with the current Slim bar phase. Keep earlier errors as history only.
Use a separate resume attempt ID per try under the round generation.
Reuse the cancel guard, attempt registry and tombstones. Invalidate the
generation before cancelling timers and in-flight work. Clean up only the
matching execution. Cancellation between tries also works without a live
attempt. Preserve the [Agents cancellation outcome](../../agents/requirements/session-recovery-failures.md)
and any newer state. A late success cannot change the active session.

On success clear the marker and notice with the matching ready transition.
On terminal failure commit one failure stamp and normal notification path.
Persist typed transient exhaustion for explicit reentry. Use a short
independent finalization context when the attempt deadline has expired.
Never persist runnable timers. At boot fence orphaned generations before
ordinary startup reconciliation, reconcile any surviving runtime under
existing ownership rules and return an interrupted session to its prior
recoverable state when safe. Keep unresolved owners blocked. Never enqueue
a retry at boot or on client resubscription.

## Slim bar

Use option A from the Session recovery mockups as a visual reference.
Reuse the application composer, buttons, menu, spinner and theme tokens.
Share one recovery decision between `task-chat-launch-error.tsx`,
`task-page-feedback.tsx` and `chat-input-container.tsx`. For an eligible
saved-session restore, bypass the launch-error input hiding and stopped
surface early returns. Render the row inside the normal composer border
above the editor. Suppress duplicate cards, banners and stale details in
both task views. Keep unrelated startup and delivery surfaces unchanged.

Keep the same editor instance and session draft key through every transition,
including cancellation and manual retry. Preserve selection, composition,
draft text and focus. Disable Send and guard Enter, shortcuts, queueing and
programmatic submission at the common submit boundary. Never buffer a send
for later. On confirmed readiness remove only the row, then apply ordinary
send eligibility. Require an explicit user action to submit the draft.

### Status and actions

Use the [approved wording and layout](../../../plans/delivery-backlog-resume/plan.md#ascii-ui-preview).
Project only the current generation. Attempt one has a spinner and no row
actions. Existing Stop and backend cancellation still apply. From the first
retry wait onward Cancel replaces the composer's Stop. Show Cancel and the next or running ordinal out of three.
Keep this state until cancellation settles. Details report actual attempts
started, even if the deadline cuts the round short. Reset expanded details
on a new result or round. A new accepted Resume clears the visible error.

After exhaustion use the typed terminal cause. Only a timeout gets “Startup
took too long.” Use the matching localized explanation for storage contention,
transport faults and other causes. Append “Your conversation is safe.” only
when the saved native ID is still verified and no missing-history evidence
contradicts it. Completed user cancellation uses “Couldn't resume the session”
and “You cancelled the resume.” with Resume and the menu. Keep this neutral
outcome separate from FAILED, notifications and automatic reentry. A failed
cancel retains its real cause. Sign in invokes the existing authentication
flow immediately when available. Preserve provider-specific instructions.
Resume stays beside Sign in, so the user can retry after signing in.

Derive actions from the existing recovery model, including permission,
inspection, busy and confirmation rules. Offer fresh and read-only options
only when permitted. Neither is automatic. Technical details toggle a
sanitized inline disclosure under the row with step, cause and actual tries.
Retain existing safe diagnostics and omit unavailable fields.

### Specialized recovery

Give a current specialized guard precedence over the generic row. Retain
its existing surface exclusively, with its draft saved under the same key.
Never turn an unavailable action into an enabled menu item.

| Condition | Existing behavior to preserve |
| --- | --- |
| Branch gone | Branch explanation, target information and Continue on new branch |
| Managed clone relocation | Relocate and resume, confirmation, progress and workspace status checks |
| Missing agent profile | Profile guidance, disabled Resume and permitted alternatives |
| Read-only workspace restored | Existing read-only outcome and next steps, no agent-ready signal or sending |
| Low disk | Storage warning, remediation instructions and guarded retry |
| Delivery recovery blocked | Existing evidence, reconciliation controls and dispatch restrictions |
| Cleanup unconfirmed | During verified retry show progress. On final refusal keep the previous-runtime explanation and guarded retry. Never offer a launch that bypasses stop confirmation |

### Accessibility and layout

Use a polite atomic status region for text changes only. Hide decorative
icons from assistive technology and respect reduced motion. Give the menu
an accessible name and expanded state. Support keyboard navigation, Escape
and focus return. Associate the details toggle and panel. Never move focus
on a passive update. If a focused action disappears, return focus to the
editor without interrupting an active draft. On phones wrap text above
the primary button and menu, keep Cancel inline, maintain 44 by 44 CSS px
targets around 36 px faces sized to their labels, and test long translations, safe areas and the software keyboard.

## Failure and recovery

Wrap genuine deadline expiry with `context.DeadlineExceeded` so
`bootstrapFailureFor` selects `AgentErrorCauseCodeTimeout`. Preserve the
typed cause through rollback, stored session state and reload. Keep caller
cancellation, peer refusal, storage errors and native load errors distinct.
Keep the existing typed timeout mapping for both layouts. The Slim bar
uses localized cause text for eligible restores. Clear
the active failure after successful retry. Preserve historical status.
Log phase (preflight, dial or acknowledgment), elapsed time and bounded
reason with existing execution correlation. Keep payloads, credentials,
URLs and paths out of the card and diagnostic fields. Add no identifier
metric labels.
