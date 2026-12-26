---
status: draft
system: agents
created: 2026-10-27
requirements:
  - REQ-AGENTS-OPENCODE-PLUGIN-005
  - REQ-AGENTS-BACKGROUND-WORK-007
  - REQ-AGENTS-BACKGROUND-WORK-008
  - REQ-AGENTS-BACKGROUND-WORK-009
---

# OpenCode background-work continuity

## Purpose and boundaries

Agents owns OpenCode workload identity and its protocol observations. This design
extends [shared background work](background-work.md) through its existing store,
runtime, and responsive viewer. It does not create another terminal service.

[Platform admission](../../platform/requirements/background-work-liveness.md)
retains coarse session and steering authority. The
[parked projection](../../disambiguate-waiting/spec.md) owns visible background
activity. Its verified-live rule remains in force. Workflow placement and goal
completion remain independent from inspection rows and background counts.

The scope covers ordinary OpenCode shell jobs that implement polling or
monitoring. Their command text does not turn them into Claude Monitor tools.
Their normalized kind remains shell. Native Codex steering and its pending work
orders are separate work.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| REQ-AGENTS-BACKGROUND-WORK-007 | Existing launch observations; Workload lifecycle; Recovery |
| REQ-AGENTS-BACKGROUND-WORK-008 | Producer prerequisite; Automatic foreground turns; Ownership and delivery |
| REQ-AGENTS-BACKGROUND-WORK-009 | Activity and input; Shared desktop and phone experience; Rollout |

## Evidence and delivery prerequisite

The investigation used OpenCode 2.2.0 and Kandev revision
0b1017d81547f44c6dddaf52ed1471767e499c1b on 2026-10-27. Three launches supplied
background=true, followed by shellID and status=running in result metadata.
Kandev retained the launch text but lost the structured background identity.

The native OpenCode database contained a later shell result and assistant
response. Neither appeared in the retained ACP notification log. All 762
captured notifications matched normalized events. These logs contain decoded
notifications, not a complete transport capture.

At OpenCode tag v2.2.0, commit
1097e2668b1e08ad63bdf0b1c4860b9bc01e420c,
[turn.ts](https://github.com/anomalyco/opencode/blob/1097e2668b1e08ad63bdf0b1c4860b9bc01e420c/packages/cli/src/acp/turn.ts#L295)
closes the prompt subscription when no child sessions remain. Parent-session
shell jobs do not retain it. Kandev cannot recover an event that this producer
does not publish.

Full continuity therefore depends on an upstream OpenCode producer change.
[Task 02](../../../plans/opencode-background-continuity/task-02-opencode-producer.md)
owns that external dependency and protocol proof. Existing 2.2.0 support remains
observation-only. No Kandev implementation or mock fixture can satisfy that
producer gate by itself.

The [Kandev integration plugin](opencode-kandev-plugin.md) adds a separate,
bounded compatibility path for supported v2 shell outcomes. It uses the new
[integration decision](../../../decisions/2026-10-28-opencode-integration-plugin.md).
That path can settle a known job after foreground completion. It does not
satisfy automatic-response delivery, active-background liveness, or this
design's upstream producer gate. Without the plugin, the legacy behavior below
remains authoritative.

## Existing launch observations

Add an OpenCode-specific recognizer beside
internal/agentctl/server/adapter/transport/acp/enricher_opencode.go. Keep pure
wire translation in proposed dialect_opencode.go and register it through
newACPDialect. The adapter continues to own serialization and event delivery.

The recognizer correlates two observations from the same session and tool call:

1. The execute/shell input contains the boolean background=true.
2. The result contains a nonempty metadata.shellID and metadata.status=running.

Do not parse the human-readable background banner. Reject conflicting IDs,
malformed booleans, missing shell identity, and metadata from another provider.
An ordinary completed shell with metadata.exit retains its existing behavior.

Retain `ShellExecPayload.Background` for presentation. Stamp the correlated
launch as `Unverified` when the runtime supplies launch evidence alone.
Register the OpenCode recognizer through `backgroundlaunch`. The plugin's ability
to report exit outcomes leaves the launch's liveness unverified.

Use the OpenCode shellID as opaque work_id and run_id within its owning session.
Use the original tool ID as source_call_id. Preserve the original turn link.
The launch tool can be complete while its workload remains running.

Keep the shell binding after the terminal launch result. A later job result
addresses the binding by native shell identity, even when the launch payload
has left activeToolCalls. Do not reuse the launch call as a foreground call or
attach its result to the most recent user turn.

## Producer prerequisite

The upstream gate below covers full background continuity. For scheduled
root executions only, the [plugin behavior](opencode-kandev-plugin.md#scheduled-turn-observations)
can supply equivalent scoped evidence over either ACP version. Shell outcomes
remain independent. Prefer a proven complete upstream source at session bind.
Never enable both producers for the same cycle or infer support from ACP v2.


The upstream work must preserve the ACP identity and use the existing stdio
connection. It must subscribe for the lifetime of an attached session. A prompt
response ends that prompt, not the session subscription. Close, reset, EOF, and
process shutdown drain the subscription and its permission handlers.

The upstream implementation translates native session.shell.started and
session.shell.ended events, plus automatic root-session execution and content.
The
[native schema](https://github.com/anomalyco/opencode/blob/1097e2668b1e08ad63bdf0b1c4860b9bc01e420c/packages/schema/src/session-event.ts#L285)
already distinguishes synthetic input, shell lifecycle, and root execution.
One producer owns each translation. Overlapping prompt and session subscribers
must not emit duplicate content or permission requests.

### Proposed negotiated wire contract

The following contract is a proposal for upstream implementation and proof.
OpenCode 2.2.0 does not advertise it. Its spelling is frozen only after upstream
acceptance and the recorded wire tests in Task 02. A changed proposal requires
this design and its consumer fixtures to change together.

- Client initialize metadata requests opencode/background-continuity version 1
  when the launch contract enables inspection.
- Agent capability metadata acknowledges that version and identifies the
  supported lifecycle, output, and attach-snapshot surfaces.
- Job changes use ordinary session/update tool notifications with the existing
  shellID/result shape. Completion includes actual state and available exit
  status. Snapshot items include stable job and original launch identities.
- Session-info update metadata under opencode/background-continuity carries
  version, event ID, session ID, event kind, and a native foreground-cycle ID.
  Foreground cycle kinds are started, completed, failed, and interrupted.
- Every automatic text, reasoning, tool, and permission event carries that
  cycle identity. Job-only updates carry job identity and no foreground cycle.
- Foreground start identifies its cause as a client prompt or native automatic
  input. It preserves the triggering native message ID when one exists.
- Foreground boundaries include a monotonic revision. An opted-in client prompt
  carries its expected idle revision. The producer atomically admits that input
  only while the same idle revision holds. A rejection explicitly states that
  input was not accepted and reports the replacement revision.
- Session attach/load produces a complete current workload snapshot or an
  explicit incomplete result. Snapshot absence is not an empty snapshot.

These are metadata on existing ACP messages, not a fabricated standard ACP
list/stop API. Kandev accepts the new semantics only after negotiation and a
recorded upstream producer proves them. Unknown versions remain unsupported.
Older clients keep prompt-scoped behavior unless they explicitly opt in.

Do not hardcode a future OpenCode release number. Record the exact upstream
commit, packaged binary version, wire contract, and replay fixture before full
support is enabled. A version string alone is not a capability advertisement.
Do not silently replace a user's selected managed or native runtime.

## Workload lifecycle

Translate identified launches, terminal outcomes, and fresh snapshots to existing
WorkloadRunObservation and WorkloadOutputChunk values. Use the shared background
provider interfaces for reads. All action capabilities initially report
supported=false. Observation support does not authorize Stop or process stdin.

Task service persists the shared workload/run projection before publication.
Reuse task_session_background_work, task_session_background_runs, and the
existing reducer. No feature-specific table or frontend state slice is needed.
Existing background action receipts remain unchanged.

Deduplicate provider event IDs within the connection and retain native
message/cycle identities before the existing agentctl journal boundary.
Journal replay retains the same normalized event identities. Apply terminal
state monotonically. A fresh running observation cannot reopen a completed job.
Malformed or contradictory terminal evidence leaves the prior state uncertain.

### Running evidence

The [running evidence decision](../../../decisions/2026-12-07-background-work-running-evidence.md)
applies when Kandev first projects an observation. A legacy launch confirms the
shell's identity and establishes a History entry.
`buildObservationFromNormalized` sets `State: unknown` and `LaunchOnly: true`
for a detached launch with `Unverified` and no job-end evidence. It sets
`LaunchOnly` after transport decoding. Replay reconstructs it from the
persisted `BackgroundWorkPayload.Unverified` marker. Use the normalized
shell description or command when the launch result has no title.

### Workload observation precedence

The task-service writer owns the transition. Verify workload, run, and owner
scope through the existing delivery fences before applying an observation.

| Accepted observation | Writer behavior |
| --- | --- |
| `LaunchOnly: true` | Create the Unknown pair if it is absent. Fill missing launch metadata on a matching record while preserving its state and outcome. |
| Explicit `BackgroundWorkUpdated` Unknown | Move the matching open run to Unknown when the owning adapter withdraws liveness or performs legacy launch cleanup. Preserve a final outcome. |
| Current verified live or waiting observation | Establish the reported active state for its own run. Preserve a final outcome for the same run. |
| Matched terminal outcome | Settle the original run and preserve its origin. Refine an outcome-unavailable record when the provider supplies an outcome. |
| Complete live-only snapshot removes an earlier live run | Record Ended with the outcome unavailable. |

This state decision applies equally to prompted and automatic launches and
to journal replay. `RecordBackgroundWorkloadObservationWithResult` returns the
committed observation and a change flag. An observation with the same state
and data preserves the workload revision. The publisher emits an update only
when the committed result changed. A same-state update with new accepted
metadata can still advance the revision.

### Legacy running rows

After executor recovery and end-of-process settlement, examine open shell rows
for retained runtimes in bounded batches.
Use the retained Kandev launch record by source message or source call.
Require a matching session, call, workload, and run and the typed detached
`Unverified` marker. The transcript command and the launch's displayed status
serve presentation. Check the owning runtime or generation when the stored
association supplies it. Missing normalized metadata, a missing marker, or
an ambiguous match leaves the row to normal provider reconciliation. Record
the skip reason. Without later evidence, such a legacy row can keep its
previous Running status. A runtime that was not retained follows the existing
end-of-process reconciliation.

Within the existing background-work transaction, compare the selected row
revision and run association again. Move the matched running pair to
`unknown` and advance the workload revision. Preserve timestamps, command,
origin, output, and identity. Fill an empty title from the matched launch.
Publish the committed change through the existing workload update path.
An exit or stronger live observation that wins the race
keeps precedence. A retry or restart leaves an already repaired row stable.
End-of-process settlement retains its separate execution and liveness fences.

The repair uses committed Kandev data and the existing projection. Automatic
turns, browser reloads, and quiet shells require no new polling path. The
[fix plan](../../../plans/background-work-running-evidence/plan.md) owns
the work orders and incident replay.

## Automatic foreground turns

For scheduled runs correlate native automation ID and run with the actual
root execution. Registration, timer expiry and inbox enqueue alone cannot
start a turn. Require an execution start and positive automation attribution.
Ignore child sessions and ordinary client runs. An inbox item consumed by an
existing execution cannot open a competing turn. Bind the source before
content delivery and suppress mirrored events by native message, part and
tool identity. Key durable replay by conversation, run and native event
identity across connection changes. Validate the live generation separately.

Use the same ordered turn and transcript projection on desktop and phone.
Serialize admission with the existing user queue. Preserve an already accepted
prompt and its terminal owner. Never send a synthetic prompt to OpenCode.
Settle after the last ordered part on explicit success, failure or interruption.
Do not infer success from idle or use completion as a workflow signal.
On disconnect retain committed history, expose uncertainty and reconcile
from authenticated replay or current provider state before releasing queued
work. After restart, replaying a committed open run restores its scoped owner
only with a verified live binding and durable open-run evidence; finished runs
stay terminal and a successor prompt keeps admission. When binding after loss,
reconcile committed open runs into a bounded ordering snapshot so matching
suffixes and terminals remain admissible without accepting terminals for unknown
runs. Retain bounded per-operation lifecycle and ordering evidence independently
of acknowledged event history, scoped to the owning stream and moved with idle
rollover; discarded successor streams remove their operation state. Record
deterministic uncertainty immediately from durable open-run evidence even when
no native event arrives, while leaving queued input parked. The plugin emits the
same scoped uncertainty for recovered config without assigning unverified native
executions to a run. If the open run's start cannot
be replayed, record explicit uncertainty before settling any suffix instead of
silently dropping or reopening it. If continuity cannot be proven, use existing
recovery controls and preserve unsent input. Never replay a model request to
reconstruct history.


The existing adapter_async_complete.go detects unowned content and uses an idle
timer for legacy asynchronous providers. Keep that behavior for existing peers.
Negotiated OpenCode cycles use explicit provider boundaries instead of silence.

### Retire unverified launch tracking

Keep the prompt-end and cancel calls to `settleUnverifiedOpenCodeBackgroundWork`
for adapter cleanup and compatibility. That helper retires the completed launch
call and its handoff tracking. It preserves a separate plugin outcome claim.
Its explicit Unknown notice becomes a no-op in the writer after the launch
already entered History. Older peers can still use the notice to reconcile
their launch projection.

Record each completed, unverified generation-zero launch in its automatic
finalizer with the exact native session, generation, call ID, and workload ID.
After the notification barrier, `emitCurrentAsyncTurnComplete` retires only
those launches under its current sequence and prompt epoch. Retire a superseded
finalizer's completed launches at prompt takeover. The successor owns the next
turn completion in that case. If a queued generation-zero launch completes
after takeover, retire that call after publishing its launch. These paths
preserve calls owned by a successor prompt and verified jobs. Publish notices
after releasing the adapter state lock. Keep the original launch identity and
send automatic cleanup before its accepted synthetic completion.

Preserve the current prompt's unresolved tool evidence for capacity retry.
Retirement also removes the old unverified work from cross-prompt tracking,
so it cannot fence a later prompt. Launch retirement grants no authority to
settle the shell or advance a workflow.

Orchestrator tool-call and tool-update paths require
`IsVerifiedBackgroundWork` before registering live work in `ta.background`.
A detached unverified launch keeps its transcript and call ownership. It adds
no parked attestation, background hold, or known-work guard for idle suspension.
An ordinary tool invocation and verified sibling workloads keep their own
activity tracking.

Add a provider-cycle owner beside the prompt owner. Resolve its identity on
notification admission, before queued conversion can observe a successor prompt.
The dialect parser returns typed lifecycle descriptions and never executes RPCs.
Only the adapter creates or settles normalized activity events.

For a client-origin cycle, bind the provider ID to the exact admitted prompt
generation. Its session/prompt response retains completion ownership. The native
terminal marker contributes evidence but does not emit a second completion.

For an automatic cycle, emit one existing turn-started event before its content.
Use stable OperationID/ProtocolMessageID values derived from native identity.
Emit one terminal event after the notification barrier. Feed usage through the
existing usage path once. A job-only outcome does not create a root turn.

An explicit automatic cycle is a real provider turn in the existing Kandev
session. It does not create a Kandev task or another session. Backend turn
records remain owned by the existing message/turn service.

Do not route negotiated OpenCode cycles through the five-second async idle
finalizer. Silence, a quiet poller, and job completion do not finish an automatic
agent response. Generation-zero job updates never inherit the current user
prompt merely because that prompt exists when conversion runs.

## Ownership and delivery

Serialize outgoing user prompts and automatic foreground ownership at the
adapter admission boundary. OpenCode's active ACP prompt remains non-steerable.
If automatic execution starts while a user send is being admitted, keep the
user message in the existing queue until foreground ownership is idle.
Preserve queue order and the submitted draft. Never retry a dispatched prompt
merely because a response was lost.

The producer's conditional idle-revision admission closes the race that a
Kandev mutex alone cannot close. A typed, definite not-accepted result can defer
the same user message through the existing queue. Preserve its message identity
and record a distinct immutable dispatch attempt if another attempt is needed.
Do not reuse a rejected journal submission as a different payload. Deferral is
not root completion or a failed user turn. An uncertain response retains existing
uncertain-delivery recovery and never triggers automatic redispatch.

Keep stable provider identities inside normalized events before durable
submission. Use the existing authenticated owner, SQL generation, active
submission, and projected cursor fences. Replayed terminal events cannot settle
a successor user turn. Reset/replacement invalidates the previous provider-cycle
map before accepting fresh notifications.

Add focused integration tests around the existing watcher, journal projection,
and orchestrator paths. Do not add a second transcript writer, usage accumulator,
or delivery inbox. If an existing DTO needs an additive lifecycle discriminator,
carry it end to end in the current event envelope and test older-peer omission.

## Activity and input

| Foreground | Workload evidence | Visible activity | Input |
| --- | --- | --- | --- |
| Generating | Any | Working | Queue for OpenCode |
| Idle | Verified active | Working in background | Ordinary immediate send |
| Idle | Unknown | Activity unavailable; inspectable history | Ordinary immediate send |
| Idle | All terminal | Ready; history remains | Ordinary immediate send |

Keep durable coarse session state truthful. An idle root remains
WAITING_FOR_INPUT. Background visibility does not hold a synthetic RUNNING
session or enable promptQueueing. Use the parked/background display projection
with fresh provider evidence. Clear the projection when automatic foreground
execution starts, then recompute it after that cycle ends.

Extend the existing parked-probe seam with a normalized, generation-fenced
provider sample for negotiated OpenCode. The adapter's retained live subscription
and current job evidence supply that sample. Connection loss, incomplete snapshot,
or unsupported provider reports unknown. Do not infer liveness from stored rows,
an empty output file, or a busy OpenCode helper process.

This provider sample belongs to the existing parked projection. It does not
change the legacy process-walk formula for Claude or invent another UI spinner
predicate. A new ordinary user prompt can coexist with earlier jobs; retain
their identities even when the parked display clears for foreground activity.

Workflow columns, on_turn_complete transitions, notifications, and goal success
retain their existing owners. The background display must not label an active
job as complete. It also must not move a task into or out of a workflow column.

## Shared desktop and phone experience

Reuse BackgroundWorkChip in chat-status-bar.tsx, useBackgroundWork, and the
existing normalized list/output subscriptions. No OpenCode branches belong in
React. The shared design owns running-only summaries and Active/History tabs.

Desktop uses the compact chip, its summary popover, and named central detail
tabs. Phone uses the existing chip drawer with a focused list and a full-height
detail surface. Back restores the originating list; dismissal returns focus
to the invoker, or the composer when its chip disappears. Keep one scroll owner
and respect keyboard and safe-area clearance.
Phone action targets are at least 44px.

For observation-only OpenCode, hide unsupported Stop, Interrupt, and stdin
controls. The command banner is not live command output. Show unavailable output
when the producer has no output capability. When final output arrives, show its
retained result with failure or exit status.

When the running count reaches zero, hide the composer chip. Keep history
reachable through the independent panel entry defined by the
[shared UX design](background-work.md#shared-client-and-responsive-ui).
Unknown launches remain unknown in History, without implying completion.
Localize status, accessibility names, counts, and unavailable-state messages.

## Recovery, security, and observability

Browser reconnect reads shared persisted history and follows accepted revisions.
Runtime/backend reconnect marks open rows unknown until a fresh negotiated
snapshot or event re-establishes ownership. Do not replay missed native automatic
responses unless the producer supplies a proven replay/history boundary.
The supported initial guarantee is continuous attached-session delivery and
existing durable agentctl replay, not lossless recovery across an upstream crash.

Session reset, close, and deletion invalidate retained bindings and stop owned
readers. Late notifications cannot recreate a removed session or another run.
Route every observation through its owning executor and authenticated session.
Never read OpenCode SQLite, output files, or another executor's host processes
as a production protocol substitute. The live investigation used these sources
only as explicitly authorized diagnostic evidence.

Keep raw frames behind the existing debug flag. Record negotiated contract,
connection generation, job/cycle identity, and rejected stale evidence in bounded
structured diagnostics. Identifiers stay in logs, never metric labels. Reuse
existing delivery, replay, and projection counters. Do not introduce a second
background poller in React or a timer that sends diagnostic user prompts.

## Rollout and compatibility

Managed launches enable inspection through the typed startup payload.
Older peers sending false or omitting the field retain ordinary ACP behavior.
Never read an ambient variable to override that contract. Producer continuity
still requires negotiated support. Steering, Claude background handoff and
native Codex settings remain independent.

| Provider | Scope in this package | Negative case |
| --- | --- | --- |
| OpenCode 2.2.0 | Confirmed launches and honest unknown state after prompt settlement | No continuous completion or steering claim |
| Negotiated OpenCode v1 contract | Jobs, automatic cycles, shared viewer, verified background activity | Malformed/missing capability remains legacy |
| OpenCode v1 family | Existing ACP behavior unless it proves the same contract | No version-name inference |
| Claude ACP | Existing monitor, wakeup, launch, and handoff contracts | No new admission or parsing behavior |
| Codex native / other ACP | Existing shared viewer and provider capabilities | No OpenCode metadata recognition |

## Related decisions and delivery

- [Provider-neutral ownership](../../../decisions/2026-09-27-provider-neutral-background-work.md).
- [Coarse prompt admission](../../../decisions/2026-07-28-coarse-running-busy-signal.md).
- [Implementation package](../../../plans/opencode-background-continuity/plan.md).

The existing ownership decisions cover full continuity. The separate
[plugin package](../../../plans/opencode-kandev-plugin/plan.md) owns the v2
compatibility module and its automatic launch integration. The upstream
producer proposal remains a dependency for automatic responses and verified
activity. Plugin conformance does not satisfy that producer gate.

## User stop during automatic execution

For REQ-AGENTS-BACKGROUND-WORK-008, distinguish the root automatic execution
from the prompt that launched the shell and from the job itself. Use the
[private integration](../../../decisions/2026-10-28-opencode-integration-plugin.md)
and existing ACP adapter. Prefer equivalent native ACP capabilities. Before
enabling the behavior, prove all of the following with the packaged runtime:

- Bind native start and terminal evidence to the current root session, launch
  generation and execution identity, including shell results without automation
  IDs. Keep scheduled transcript attribution unchanged. A shell exit or an
  inferred idle timer alone proves neither start nor interruption.
- Interrupt the current execution independently of opt-in wake suppression.
  Test the installed plugin against shell results and scheduled prompts.
  An automatic execution may start internally. No automatic model or tool
  request may escape once pause is acknowledged.

### Stop and eligibility

In runTurnCancellationOwned serialize with user admission. Capture turn,
execution, launch generation and activity epoch. Revalidate around I/O and
before finishSilentCancelledAgentTurn. Coalesce repeated clicks under the
existing operation. A departing waiter detaches. Preserve ordinary ACP cancel.
For automatic work without a prompt RPC, use the bound plugin session interrupt
and matching terminal evidence within the existing deadline. A nil waiter,
notification write or local escalation alone cannot prove termination. Preserve
natural completion and successor ownership. Report uncertain cancellation and
allow retry on timeout or lost binding.

Only a confirmed manual user Stop sets the session offer for the stopped turn.
Include foreground and automatic turns. Exclude queue interrupts, disconnects,
natural idle and other sessions. Stop leaves wakeups enabled. Require a live
control binding and at least one verified running job or positively identified
pending wake. Reuse shell claims and terminal facts. For schedules require
current root attribution and future delivery evidence. Unknown history,
command text and registration alone are insufficient. Clear the offer on new
input, superseding activity or verified exhaustion. Losing visibility cannot
establish exhaustion or silently clear an applied pause.

### Opt-in control and recovery

Expose session-scoped eligibility, confirmed mode and revision alongside the
background snapshot. Use a typed authenticated session action with the same
workspace authorization and live updates. Set a desired mode with expected
revision and stop identity, never toggle blindly. Check eligibility on the
server. Serialize with prompt admission. Persist pending and applied revisions
in session metadata via conditional updates. Use the existing private host
configuration and a static versioned behavior. Require explicit evidence from
the bound plugin that hooks cover this root before confirming pause. Never
infer application from polling. Ignore stale lease, session or revision.

Use session model.request and tool execute.before hooks in the Kandev plugin.
Bind to the exact root before replay. While paused, hold outgoing user sends
until explicit continuation is acknowledged. Reject automatic requests before
transport or tool effects. Keep shell outcomes. Correlate each rejection with
native execution evidence in the ordered journal. Suppress only identified
guard failures and their synthetic activity before turn creation, including
scheduled projections. Preserve unrelated errors and history. Verify native
failures do not trigger retries, workflow transitions or poison later context.
Do not enable on unproven versions or transports.

Restore the guard before replay and queue drain on reconnect or replacement.
If confirmation is lost, expose uncertainty and retry. Never promise coverage
on a disconnected uncontrolled runtime. Resume or a new explicit send advances
the revision. On verified exhaustion remove the guard before hiding it.
Deliver queued messages once in order, never replay suppressed wakes. Failed
resume retains the draft and pause. Log owner, revision and outcome only.

### Composer

Place a sibling after BackgroundWorkChip in ChatStatusBar. Keep count and
inspection independent. Render the action even for a verified pending wake
with no live count. Use localized compact pills with pause or play icon, amber
for confirmed pause. Use Tooltip on hover and keyboard focus, Escape to close,
and an accessible description. On touch use the AgentGoalChip drawer pattern
with the same explanation and a labeled action. Preserve drafts, focus and
44px touch targets. Disable while pending and announce failures with retry.
