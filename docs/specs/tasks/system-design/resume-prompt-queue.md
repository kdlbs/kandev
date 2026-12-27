---
status: current
system: tasks
updated: 2026-12-26
requirements:
  - REQ-TASKS-RESUME-PROMPT-QUEUE-001
  - REQ-TASKS-RESUME-PROMPT-QUEUE-002
  - REQ-TASKS-RESUME-PROMPT-QUEUE-003
  - REQ-TASKS-RESUME-PROMPT-QUEUE-004
  - REQ-TASKS-RESUME-PROMPT-QUEUE-005
  - REQ-TASKS-RESUME-PROMPT-QUEUE-006
---

# Resume Prompt Queue System Design

## Boundary and requirement mapping

The task system owns deferred prompt admission and dispatch. This design uses
the current queue storage, session incarnation, and agent readiness events.

| Criteria | Design sections |
| --- | --- |
| `001.1`, `001.2`, `001.6`, `001.9` | Composer admission, Responsive behavior |
| `001.3`, `001.4`, `001.5` | Server dispatch |
| `001.7`, `001.8` | Failure and identity |
| `001.10`, `001.11` | Workflow transitions during resume |
| `002.1`, `002.2`, `002.3` | Expired runtime waits |
| `003.1`, `003.2`, `003.3` | Backend restart |
| `004.1`, `004.2`, `004.3` | Cancelled resume attempts |

Criterion suffixes `001.*` refer to `AC-TASKS-RESUME-PROMPT-QUEUE-001` and
`002.*` to `AC-TASKS-RESUME-PROMPT-QUEUE-002`, `003.*` to
`AC-TASKS-RESUME-PROMPT-QUEUE-003`, and `004.*` to
`AC-TASKS-RESUME-PROMPT-QUEUE-004`.

## Current behavior

`deriveSessionInputMode` already maps `STARTING` to `queue`.
`useMessageHandler` uses that mode to select `message.queue.add`.
`useChatInputContainer` independently disables regular submission during startup.

`useSessionState.isStarting` also includes environment preparation. That broad
presentation flag does not prove queue eligibility for the selected session.

`QueueHandlers.wsQueueMessage` persists an entry and publishes queue status.
`handleAgentBootReady` settles the session and attempts automatic dispatch.
The queue handler currently has no automatic dispatch check after admission.
Thus, readiness before insertion can leave the prompt without a later trigger.

`useQueueAdmissionAction` currently returns without error when identity or an
operation token is missing. A caller can interpret that return as success.
Startup submission must not clear a draft through this path.

## Composer admission

Use the selected session's input mode and complete queue identity to derive
startup queue eligibility. Thread that eligibility through the shared composer.
Do not infer eligibility from `isPreparingEnvironment` or `isAgentBusy` alone.

The submission gate permits startup only when queue admission is available.
Other gates retain their current precedence. Interactive clarification keeps
its existing exception. Button, keyboard, and plugin composer capability use
the same submission gate.

`useMessageHandler` re-reads selected-session state at submission. A session
that becomes ready before this read uses the existing direct path. A session
that remains in startup uses the existing queue payload and identity.

Preserve model, plan mode, attachments, entity references, and context metadata
through the existing payload builder. Clear the draft only after admission
succeeds. Missing identity and conflicting operation-token acquisition must
reject or return an explicit unsuccessful result that the composer preserves.
Use the established `MessageSendError` and localized error presentation.

Reuse the current queue tooltip and chip for accepted work. Keep startup status
visible. New copy, if necessary, uses locale catalogs and existing i18n checks.

## Server dispatch

After successful `wsQueueMessage` admission, request an automatic dispatch
check for the admitted task, session, and incarnation. Add a narrow internal
queue-handler collaborator backed by the orchestrator for this purpose.
This does not add a public WebSocket action.

Reuse existing guarded automatic reservation and dispatch. Revalidate identity,
session readiness, clarification ownership, cancellation, reset, active dispatch,
steering, and task admission before reservation. Retain the atomic Auto-run check.
The existing identity-aware drain and task-admission helpers supply these parts.
Keep identity validation and reservation within the existing guard boundary.

Do not call the manual `DrainQueuedMessage` operation. That operation explicitly
enables Auto-run and would change a user's paused queue policy.

The existing boot-ready handler remains the trigger when admission wins first.
The admission check covers readiness winning first. Concurrent checks use the
existing reservation and in-flight guards to dispatch one eligible head.
Later turn-ready events continue ordinary FIFO processing.

The admission response reports persistence success. A deferred dispatch or
dispatch-check failure does not report that a persisted prompt was rejected.
Use existing structured logs for dispatch errors and existing queue status events
for accepted, reserved, restored, and removed entries.

## Workflow transitions during resume

The task system owns this interaction because workflow transitions and prompt
admission share the task session state. This section also applies to a direct
`message.add` request that races with automatic resume after an idle suspension.
The browser can choose direct submission before it receives the startup event.

`MessageHandlers.wsAddMessage` evaluates `ProcessOnTurnStart` before prompt
composition and dispatch. The resulting workflow step and recipient remain
authoritative. Moving this evaluation after dispatch would select the wrong
workflow instructions and completion-signal policy.

`persistResumeStateWithOptions` claims `STARTING` before credential issuance.
`ResumeSessionWithOptions` then persists its credential snapshot against that
state and startup-attempt identity. These guards remain mandatory. The workflow
transition must not change startup state merely to make the session promptable.

### State preparation

Use one workflow-specific state-preparation helper after recipient selection.
Read the selected recipient's authoritative row instead of a pre-transition
snapshot. Validate its task ownership before any state change.

| Authoritative recipient state | Turn-start preparation |
| --- | --- |
| `STARTING` | Preserve the startup claim and its attempt metadata |
| `RUNNING` | Preserve the admitted turn and its runtime projection |
| `WAITING_FOR_INPUT` | Keep the existing ready state |
| `CREATED` or `IDLE` | Retain existing preparation through a conditional waiting-state transition |
| `FAILED`, `CANCELLED`, or `COMPLETED` | Preserve the terminal outcome and error |
| Missing, foreign, unreadable, or unknown state | Report preparation failure without a state write |

Use `transitionTaskSessionState` and its strict conditional persistence for an
eligible state change. Bind the write to the observed state. If the write loses
to startup, an admitted turn, or terminal settlement, preserve the winning row.
Do not retry by writing `WAITING_FOR_INPUT` over the new state.

Apply this rule to engine-backed `transitionLifecycleOnTurnStart`, the legacy
`executeStepTransition` turn-start branch, and the engine's WIP deferral branch
when its mode is turn-start. Keep actual turn-completion settlement unchanged.
The helper must not invoke the general waiting-state path for a working session.
That path also reconciles the task to Review and releases startup capacity.

Recipient selection still uses `maybySwitchSessionForProfile`. An unchanged
recipient retains its startup claim. A changed recipient uses its own current
state and existing routing, transfer, and retirement rules. No source snapshot
can authorize a waiting-state write to a different destination.

### Delivery and failure

After turn-start processing, ordinary prompt admission determines whether input
runs immediately or waits. Reuse the existing startup queue and
`MetaKeyTurnStartAlreadyProcessed` where direct-message fallback already
processed the transition. Queue delivery must not evaluate that trigger again.

Successful boot readiness remains the authority that ends startup. Preserve
Auto-run OFF and existing clarification, cancellation, reset, WIP, and identity
barriers. A genuine startup failure uses existing recovery feedback and prompt
retention. Do not catch the resume persistence error and treat it as success.

No database migration, wire change, new lock hierarchy, timer, runtime flag,
or provider-specific path is required. Existing guarded startup and queue
ownership contracts supply the boundary, so this correction needs no new ADR.
Existing correlated state and launch logs provide diagnostic evidence without
new prompt logging or metrics.

### Regression evidence

Backend tests place a barrier between the resume's early `STARTING` claim and
credential-snapshot persistence. Execute the real turn-start transition while
that barrier holds, then release persistence. Assert successful resume, retained
conversation identity, one workflow transition, and one eventual prompt dispatch.

Also cover a stale waiting snapshot followed by a concurrent startup claim.
Cover a lost conditional write, terminal settlement, a genuine launch failure,
legacy execution, WIP deferral, and an already-admitted `RUNNING` turn.

Desktop E2E uses the real `message.add` action during a delayed resume to model
the browser's stale direct-submission decision. Mobile E2E submits through the
existing startup composer and proves queue delivery with a turn-start transition.
A mock-agent resume delay occurs after credential-snapshot persistence. It
proves lifecycle preservation during startup, but cannot replace the backend
test of the credential boundary.

See the [resume transition repair plan](../../../plans/session-resume-turn-start-race/plan.md)
for exact tests and the incident trace. The earlier
[resume queue package](../../../plans/resume-prompt-queue/plan.md) retains its
completed delivery record.

## Failure and identity

The queue remains server-owned after navigation, reload, or a resume failure.
Failed resume shows existing recovery feedback and leaves pending entries intact.
Successful recovery resumes eligible dispatch. No new recovery loop is introduced.

Admission uses `task_id`, `session_id`, and `session_incarnation_id` from the
captured queue identity. Existing authorization and attachment-claim validation
remain mandatory. Stale identities cannot target replacement sessions.

Queue-full, unavailable identity, and rejected submissions preserve the draft.
Existing queue reconciliation handles transport errors. This change does not
introduce blind retries or promise provider-level exactly-once execution.
Concurrent readiness and admission must not create duplicate dispatches.

## Expired runtime waits

`handleQueuedMessageExecutionError` decides whether a failed queued dispatch
returns its entry to the queue or drops it. `ensureSessionRunning` bounds its
waits before a prompt can be sent. For example, a caller that joins another
caller's resume attempt waits at most `cancellationOperationTTL`. When such a
wait expires, the error reaches the classifier as
`failed to ensure session is running: context deadline exceeded`.
`ErrSessionRuntimeUnavailable` wraps only the not-yet-launched case, so this
error matched no retryable shape and the entry was dropped with a "message is
lost" warning.

The shared-resume wait and both readiness waits mark deadline errors only
when their own bounded wait context has expired. `isEnsureSessionRunningTimeout`
requires that private marker, the wrapped deadline, and the ensure-session
classifier boundary. A provider or RPC deadline is not marked merely because
the generic classifier wraps it; cancellation also retains its disposition.
The predicate joins the existing retryable cases beside
`ErrSessionRuntimeUnavailable`. The entry takes the existing requeue branch, so
a reserved entry returns to the head of its own session incarnation and keeps
its recorded-user-message marker. The next boot-ready or turn-ready trigger
dispatches it. No timer or resume attempt is added (`002.2`). Other failures,
including a provider rejection, keep the dropped branch (`002.3`).

## Cancelled resume attempts

`Service.Stop` cancels every in-flight resume attempt before it stops the
reserved-prompt callback owner. A queued dispatch that was waiting on such an
attempt fails with `ErrResumeAttemptCancelled`. That error is neither
`ErrSessionRecoveryRequired` nor one of the retryable shapes in
`handleQueuedMessageExecutionError`, so the entry used to reach the dropped
branch, which neither acknowledged nor restored it. Its dispatch claim stayed
behind, and the next boot parked it as `unknown_queue_dispatch_outcome` for a
manual `session.recover`.

`finishQueuedMessageExecution` now treats `ErrResumeAttemptCancelled` without
a delivery attempt like the recovery-required branch: it keeps the
recorded-user-message marker and restores the entry, through
`restoreQueuedMessageForSession` for an exact reservation and
`restoreQueuedMessage` otherwise. The restore settles the claim, so nothing is
left for the startup reconciler. A delivery attempt still settles through the
existing acknowledgement first (`004.2`). The dropped branch now says the
message was dropped rather than lost (`004.3`).

The restore runs on the reservation's recovery owner. If `Stop` reaches
`stopReservedPromptCallbacks` before the restore is launched, the restore is
refused and the claim stays for the existing startup reconciliation. That
reconciliation parks the session for explicit recovery with the
`unknown_queue_dispatch_outcome` reason instead of making the entry visible
immediately, and the entry returns to its queue when the operator completes
that recovery (`restorePendingQueueDispatchesForRecovery`). The entry is not
lost across the shutdown boundary.

A restored entry is ordinary queued work. The idle-session queue drain uses the
same Auto-run policy, promptability, recovery-block, clarification, and
in-flight guards as any other drain, so it may offer the restored entry when
those conditions hold. The cancelled-resume path adds no timer, retry loop, or
resume attempt of its own (`004.2`).

## Queued handoff delivery across restart

REQ-TASKS-RESUME-PROMPT-QUEUE-005 spans launch, settlement and the existing
session recovery surfaces. The task owns the queue reservation.

### Preserve the attempt (005.1)

In the orchestrator, `prepareAutoStartStepPrompt` removes the Auto-run head
via `takeAndMergeHandoffMessage`. Keep the returned `takenMsg` attached to
the dispatch even when step context changes the outgoing text. Reuse the
ordinary queue delivery options from `event_handlers_agent.go` for direct
prompt, created session and missing-execution fallback. Thread the existing
protocol, submission ID and claim updater through the composed launch helpers
in `task_operations.go` to `configureInitialDeliveryAdmission`. A launch with
no reservation keeps its generated identity. Preserve lifecycle ownership,
attachment validation, reference composition and workflow recipient guards.

Resolve the protocol at admission. Bind the exact claim to the final prepared
payload before native dispatch, using the existing attempt-scoped update.
Abort on stale ownership or failed persistence. Preserve the existing
pre-dispatch restore path and legacy acceptance callback. Only transfer to
a fresh launch before dispatch is known to have occurred. Never send a second
copy after an ambiguous attempt. Keep the existing special lifecycle and
plan-comment acknowledgements separate.

When initial admission rejects a handoff before sending it, restore the
reserved entry even if launch already returned. For a live session at
capacity, restore the merged workflow input at its original queue position
and register that entry with the capacity wait registry. Keep references
and step context separate until dispatch and preserve the recorded-message
flag so retry does not duplicate the chat message.

### Reconcile before blocking (005.1, 005.2)

Keep `reconcileAgentDeliverySettlements` ahead of
`reconcilePendingQueueDispatchesOnStartup`. Reuse durable delivery evidence
and the exact claim acknowledgement path. For a leftover claim, check the
stored submission by ID under its session, incarnation and applicable
generation. Require the matching dispatch attempt and prepared payload hash
with a validated completed outcome. Handle an already settled submission
whose cleanup was interrupted without repeating terminal effects. Recheck
ownership on deletion and treat repeated cleanup as idempotent. Preserve the
existing handling of accepted claims and entries already back in the queue.
Propagate storage errors without dropping claims.

An earlier startup may have parked the session before completion could
be verified. Resolve its queue dispatch block only when the matching
claim is the last unaccepted queue dispatch for that session. Resolve
before deleting the claim so a second restart can finish cleanup. Leave
other recovery reasons untouched.

Missing, conflicting or legacy evidence without acceptance keeps the
`unknown_queue_dispatch_outcome` block and retained claim. Never infer identity
from prompt text, transcript, timestamps or a later successful turn. Preserve
explicit recovery via `restorePendingQueueDispatchesForRecovery` and the
existing Auto-run policy. No data migration, background retry or runtime
launch during reconciliation. Use existing structured identifiers in logs
and omit prompt content.

### Present the active reason (005.3)

Read the active session's open queue block from `session_recovery_blocks`
in the shared recovery projection. Map its exact reason to localized task
copy for both the task warning and chat card. Respect higher priority errors,
existing authorized choices and pending states. Clear the explanation on
resolution or session switch. Preserve generic fallback for unknown codes.
Never expose queue payloads or internal identifiers. Test both layouts with
wrapping text and keyboard or touch activation.

## Backend restart

Lazy recovery leaves an idle session without a runtime until a user returns to
it, and that is the required behavior. Backend startup performs no queue drain.
Startup paths may restore or repair queue state, but they never start or resume
an agent to deliver it. Delivery resumes through the existing path: opening the
task resumes the session, and its readiness transition drains the queue.

## Responsive behavior

The entry point remains the task or Quick Chat composer. The nearest shipped
examples are `chat-input-toolbar-mobile.tsx` and `mobile-message-queue-management.spec.ts`.
`task-layout.tsx` supplies the dedicated phone composition.

The hierarchy remains startup status, pending queue, composer, then Send.
The inline queue fits this frequent, short interaction. No additional drawer
or navigation step is necessary. The queue keeps its internal scroll owner.
The existing task layout owns dynamic viewport and safe-area behavior.

Desktop and mobile share eligibility, mutation, and queue state. Mobile Send
retains its 44-pixel target. Fine-pointer controls retain compact sizing.
Keyboard submission and the accessible queue description remain available.
Mobile E2E uses a real tap and verifies dispatch after resume and no page overflow.

## Persistence and decisions

No schema, migration, setting, or event format changes are planned.
This design applies [server-owned Auto-run](../../../decisions/2026-08-16-server-owned-queue-auto-run.md)
and the current session-identity contract. No new architecture decision is required.

## Verification strategy

Backend tests control readiness and insertion ordering with barriers. They cover
both orders, concurrent notifications, Auto-run OFF, failed resume, and identity
rejection. Handler coverage proves the actual WebSocket admission calls the check.

Frontend tests cover startup gating, current-state routing, payload retention,
and unsuccessful admission. Desktop and mobile E2E hold an actual resume before
readiness, submit, observe the pending prompt, then verify one resulting turn.
An additional case reloads after admission. Initial-start coverage also changes
where the selected session already has queue capability.

## Deferred switch and queue ownership (006.1, 006.2, 006.3)

The orchestrator settles the old turn in `handlePendingMoveAtAgentReady`.
`applyPendingMove` consumes the pending row before starting asynchronous
step exit and entry. Absence of that row cannot prove that the source
still owns the queue. Returning from the READY handler alone also leaves
other automatic drains free to run.

Serialize the decision with existing queue admission for the source task,
session and incarnation before exposing waiting state. Record the move ID
under that guard and keep it through asynchronous recipient selection.
Check ownership inside the shared automatic reservation path, including
idle, enqueue and completion triggers. A drain that waited for admission
must revalidate before taking an entry. Skip without popping while the move
owns dispatch. Release locks before calling providers or starting a switch.
Pass the release responsibility to the asynchronous worker only on launch.

After queue transfer commits, recheck the selected recipient and apply its
existing step launch and Auto-run rules. Release only the matching move.
On same-session, rejected, superseded or failed moves, re-read persisted
ownership before waking an eligible queue. Preserve capacity waits and
transfer compensation. A failed read leaves work pending for reconciliation.
On startup resolve ownership from the persisted transition, session identity
and transfer state before draining. An absent in-memory guard proves nothing.

If reservation won first, check the exact attempt before stopping the
source or transferring claims. Wait for settlement outside admission locks.
Keep unresolved submissions with their original session and generation
under the existing recovery policy. Never derive acceptance from a missing
submission or a transferred queue entry. Use existing structured move,
session and attempt IDs for diagnostics and omit prompt content.
