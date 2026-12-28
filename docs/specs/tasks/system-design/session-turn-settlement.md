---
status: current
system: tasks
requirements:
  - REQ-TASKS-SESSION-TURN-SETTLEMENT-001
  - REQ-TASKS-SESSION-TURN-SETTLEMENT-002
---

# Session turn settlement design

## Ownership and requirement mapping

Tasks owns session execution lifecycle. The lifecycle manager implements this
contract under `apps/backend/internal/agent/runtime/lifecycle/`.

| Requirement | Design boundary |
| --- | --- |
| REQ-TASKS-SESSION-TURN-SETTLEMENT-001 | Callback lease, completion flow, and regression coverage below |
| REQ-TASKS-SESSION-TURN-SETTLEMENT-002 | [Agent-started turn finalization](#agent-started-turn-finalization) and [MCP startup reports](#mcp-startup-reports) |

## Callback lease

`AgentExecution.withStartupAttempt` holds `startupCallbackMu.RLock` across
generation validation, callback mutation, and event publication. It captures
the attempt ID while that lease protects the startup identity.

`BindResumeAttempt` takes the exclusive lock before the execution-store lock.
Startup replacement also takes the exclusive lock. Retain this ordering and
the outer lease throughout completion processing.

Code inside a leased callback must use helpers that do not acquire another
startup callback lease. A second read lock can deadlock when an exclusive
writer waits for the first read lock. A generation check without a lease does
not protect subsequent mutation or publication.

## Completion flow

`handleAgentEventWithStartupGeneration`, `handleAgentEvent`, and
`handleAgentEventAfterContextReset` acquire the outer lease. Direct completion
callers use `handleCompleteEvent`, which also acquires it. These entry points
pass the captured attempt ID into `handleCompleteEventLeased`.

`claimPromptCompletion` retains its current admission rules. For an eligible
generation-zero success, `finishPromptCompletion` signals the completion
channel before `handleCompleteEventMarkState` publishes readiness.

The state helper calls `markReadyEventForExecution` with the leased execution,
`events.AgentReady`, synchronous publication, and `event.AttemptID`. It must
not call the public `MarkReady` wrapper from inside the lease. Document that
the internal state helper requires a held lease; direct tests must establish
that precondition or enter through `handleCompleteEvent`.

The existing Ready-to-Running fallback for an empty synthetic turn remains.
It publishes Running before Ready. The readiness helper retains status
persistence and captures the event payload before publication.

Numbered completions retain their prompt-generation claim and captured payload.
Errors retain `markCompletedWithTurnIDAndAttempt`; foreground-idle and stream
disconnect paths retain their leased completion-signal helper.

## Compatibility and failure behavior

The callback lease applies to all providers. It rejects callbacks from obsolete
startup generations before state changes. The `dispatchedPromptPending` guard
still governs unnumbered completions.

Ordinary public `MarkReady` and `MarkBootReady` callers retain their lease
acquisition. Ordinary turn-end publication remains synchronous, as specified
by [ADR 0035](../../../decisions/0035-version-agent-ready-events-by-prompt-generation.md).

The correction prevents new deadlocks at this boundary. It does not release
locks in an already-deadlocked backend. Existing workspace-refresh latency and
idle-reaper policy remain separate concerns.

## Verification boundary

Exercise the actual dispatcher and completion helper with a pending
`BindResumeAttempt` writer. Prove writer contention before releasing the
completion barrier; elapsed sleep alone does not establish contention.

Use a child test process with a bounded timeout for the deadlock regression.
This allows the parent test to terminate the faulty process without leaking
blocked goroutines. On success, join all goroutines before reading shared
state. Assert Ready publication, originating attempt identity, writer progress,
and subsequent prompt admission.

Cover both Running and already-Ready synthetic completions. Retain stale
startup, stale prompt, pending-dispatch, error, and foreground-idle cases.

## Agent-started turn finalization

`acp/adapter_async_complete.go` owns the idle finalizer for ACP updates that
arrive with no prompt turn. It synthesizes the completion that
`REQ-TASKS-SESSION-TURN-SETTLEMENT-001` then settles.

`asyncTurnFinalizer.activeTools` holds only tools with evidence of foreground
activity. A tool enters it only from an update with a non-empty status. A
status-less update can reach the finalizer for a tool the adapter has already
retired, because Claude's PostToolUse hook publishes a metadata-only
`tool_call_update`. That update has no later terminal frame, so tracking it
would suspend the idle timer permanently. It neither enters `activeTools` nor
creates a finalizer. It also does not count as turn content, so it cannot
synthesize a completion for a turn that never started.

A `usage_update` whose `_claude/origin` identifies a human or task-notification
turn is the provider's end-of-turn boundary. When no prompt turn owns the
session, that boundary clears `activeTools` and arms the normal idle timer. The
timer stays because trailing frames can follow the boundary. Silence alone still
does not end a turn with an active foreground tool.

### Missed notification completion (002.8)

Trace a Claude task notification through the adapter, ordered delivery, lifecycle
claim and durable turn settlement. A job exit can start the follow-up. It cannot
finish it. Keep [shell identity](../../agents/system-design/claude-background-shell-terminal-evidence.md)
independent from foreground readiness.

Use the existing finalizer and delivery reconciliation paths. For an eligible
generation-zero turn, recheck once at the next idle deadline if the ordinary
completion was missed. Revalidate native binding, prompt epoch, sequence,
execution attempt and turn ownership at the owning boundary. Require the same
provider boundary or idle eligibility as normal completion. Discard a superseded
check, cancel it on teardown and never let it close a pending numbered prompt.
Replay an already accepted terminal event through the existing idempotent path
before considering synthesis. After restart use durable ownership and terminal
proof only. If proof is missing, keep the turn open and record the reason.
No transcript scraping, global timeout or direct session-state rewrite.

Publish readiness only through normal settlement. Verify the stored turn,
queue claim and fresh session view after replay, including the no-queue case.

Apply the same ownership in the ACP v2 preview adapter. Only live
agent-started foreground activity followed by an explicit idle terminal state
may synthesize completion. Turn content or a tool update that reports an active
status may arm activity; status-free tool patches and tools whose merged
projection retains a terminal reference do not arm foreground activity. An explicit idle error state settles one failure
with sequence, native-session, pending-successor and terminal-state safeguards,
and clears live activity so later stale idle frames cannot synthesize success.
Replayed, idle-only or stale frames never settle a turn; frames staged after
`replay_complete` settle only a fresh complete post-marker running-to-idle cycle
once, while stale replayed idle boundaries stay suppressed. A pending successor
owns its own completion; reconnect clears pending activity and preserves settled
history; and terminal or background shell updates alone never prove foreground
completion.

### Refused agent-started turns (002.8)

A provider can report `running` and then an idle error without any content, for
example when a usage limit refuses the first request. No update arms activity.
In `settleUnsolicitedNotification`, an idle with the error stop reason settles
one failure when this live connection observed `running` for the agent-started
cycle, even without armed activity. Settlement clears that running state, so a
repeated or stale idle error settles nothing. A non-error idle still requires
armed activity. A refusal is never `maintenance_only`: the marker would hide the
failure. Prompt ownership, replay suppression and pending-successor checks keep
their order before this rule. The process manager never attributes an
agent-started settlement, completed or failed, to a pending user submission.

### Compaction-only turns (002.11)

The Claude bridge compacts an idle session shortly before its prompt cache
expires. It reports `running`, compaction updates and `idle` without a prompt.
The first compaction update is projected as a `tool_call`, so `recordActivity`
starts a turn. The v2 adapter must arm activity from the same evidence.

In `acpv2/updates.go`, a live root compaction update arms activity when it
projects a `tool_call` or reports an in-progress status. A terminal update for a
known compaction does not arm it. Replayed and child compactions never arm it.
Explicit idle then settles through `settleUnsolicitedNotification`.

The adapter tracks whether the cycle had any other foreground work separately
from the narrower predicate that arms settlement. New tool calls (including a
tool first reported completed), projected active or status-less shell updates,
root plan content, messages and dispatched permissions or forms count as other
work; stale terminal updates, compaction updates and background-work updates do
not. Other-work classification belongs to one live provider cycle: unarmed
classification clears at each idle boundary even when nothing settles, and an
update received while already idle cannot leak into the next idle-to-running
cycle, while repeated live state frames keep the current cycle's classification.
Armed activity survives frame reordering until an explicit idle settles it. If
none occurred, it adds a `maintenance_only` marker to the synthetic completion
data. The synthetic completion carries an excluded reply disposition,
so maintenance-only settlement persists `reply_outcome=none` and shows no
empty-turn notice live or after reload. A provisional dispatch turn closed by
rollback or cleanup also records `reply_outcome=none`, so an undelivered retry
cannot render an empty-reply notice. The lifecycle ready payload carries the
marker. `handleAgentReady` closes the turn, drains the queue and makes the
session ready through the existing completion follow-up branch, which skips
`on_turn_complete`. Mixed cycles and a missing marker keep current behavior.
The turn ownership checks are unchanged.

An already open turn has no later idle event to settle it. Stop is its recovery:
the adapter has no prompt or scope to interrupt, and the orchestrator closes the
turn. Stop keeps its existing workflow rules. Startup reconciliation already
closes the turn when the agent did not survive the restart. Do not add a timer or
an automatic sweep, because elapsed time cannot prove that a turn ended.

### Backend turn start

The lifecycle manager's `recordActivity` (`manager_events.go`) flips a Ready
execution back to Running when an agent-started turn begins. It must use the
same evidence as the finalizer: a `tool_update` with an empty `ToolStatus`
does not flip the execution. Otherwise the backend marks the session busy for a
turn the finalizer will never close, because the finalizer ignores that update.

The adapter can synthesize `in_progress` for a status-less update that carries
a title, input, content, or locations. The stream carries `ToolStatusMissing`
so both consumers can recognize these updates. A status-less update can
refresh activity timestamps while the execution stays Ready.

### Late command output (002.9, 002.10)

A shell output patch describes an existing command. In the durable path,
`committedShellProjectionEvent` resolves that command before converting
`shell_output_update` to `tool_update`. Preserve the distinction through
the lifecycle callback. Use the existing patch payload if it survives
projection, otherwise retain its provenance locally at conversion. Keep the
actual status and output for transcript consumers. A running snapshot of
existing output alone cannot establish new foreground work.

Apply that distinction before `recordActivity` can wake an idle execution
or refresh a successor. Keep normal current-command activity and terminal
cleanup scoped to their owner. Ordinary tool updates with explicit activity
remain eligible unless positively attributed to settled work. Use the
original canonical message and turn within the same session and delivery
binding. Never infer ownership from a command string, ID suffix, elapsed
time or the currently selected prompt. Preserve unresolved projection and
replay rules. Keep the wire transport receipt identity and admitted payload
stable across turn settlement, including turn attribution derived when the
wire event omits it, while historical attribution and live submission
ownership remain separate. Do not start a fallback turn for historical output.

The adapter must not start a synthetic finalizer solely for old output.
Check the incoming event before conversion when tracing that boundary.
A real foreground call, message or new active tool retains ordinary
eligibility. Preserve ADR 0035 generation checks throughout replacement.

A healthy execution stays available to `IsAgentReadyForPrompt`.
`prepareExistingSessionForResume` retains its existing recovery and
readiness gates for disconnected or indeterminate delivery. A historical
update is neither a readiness acknowledgement nor permission to retry a
submission. Verify admission with dispatch and recovery call counts.

### Interrupting agent-started turns (002.12, 002.13)

`cancelAgentWhileUnlocked` serves both Stop and silent queue replacement.
For every managed agent, distinguish a running agent-started turn from an idle
execution or a numbered prompt before issuing cancellation. Use the captured
execution, attempt and activity ownership, `captureCancelPromptSnapshot`
and `promptBarrierOpen`. A closed waiter can survive an earlier prompt.
Neither generation zero nor a missing waiter alone proves activity.

`Adapter.Cancel` sends a notification. `waitForPromptRPCAfterCancel` has
nothing to join without a prompt RPC. A successful write, local tool cleanup
or an already closed prompt barrier does not prove the agent stopped. Accept
the interruption without retirement only when the adapter reports native
confirmation, or the provider reports the end of that turn, within the existing
cancellation deadline. A turn end inferred from silence is not evidence.
Adapters mark only explicit terminal evidence with
`AgentEvent.ProviderTurnEndEvidence`: ACP v2 idle with a stop reason, a root
Codex app-server `turn/completed`, or Claude's usage-origin boundary. A
confirmed OpenCode native interrupt is returned separately from a successful
ordinary cancel write. Lifecycle accepts only evidence received after the
captured cancellation snapshot for the same execution and startup attempt;
synthetic completion after silence is never evidence by itself.
When an adapter cannot supply provider end evidence, retire immediately after
the cancel attempt rather than waiting for the full evidence deadline.
Otherwise use bounded, execution-owned agent process retirement under the
existing cancellation operation. Prefer `StopAgentProcess` to workspace
teardown. Confirm exit, retire the old stream owner and route the next
prompt through native session resume, not the stopped client's ready path.
Serialize retirement against new dispatch, recheck ownership before stopping
and never acquire a teardown writer while holding its client read lease.
Keep the event path free to drain. A caller disconnect only ends its wait.

Propagate unconfirmed exit, including permission errors, as a cancellation
failure, not local success via `ErrCancelEscalated`. Do not claim the queue
selection on failure. On success retain the existing [Send Now
handoff](../../ui/system-design/message-queue-send-now.md), including
restoration before acceptance and no resend on uncertain delivery.
Old callbacks cannot wake or settle a successor. Do not filter fresh calls
by tool name, delay or missing generation: genuine agent-started turns on a
live binding remain valid unless a [wakeup hold](../../agents/system-design/wakeup-hold.md)
applies. Numbered prompts retain their existing cancellation paths.

Turn-end publication runs subscribers synchronously, and the orchestrator's
ready subscriber waits for an in-flight cancellation. Lifecycle therefore
records end evidence before it publishes the completion. Retirement fences
the stopped process's callbacks with a bounded wait: when a leased callback does
not drain, it advances the startup generation and finishes the cancellation.

The retirement and resume path is provider-neutral. The wakeup hold uses the
same path. An agent without native session resume continues through the existing
new-conversation path.

### MCP startup reports

Codex ACP can report MCP startup failures after the session RPC succeeds. The
reporter sends a failed `tool_call` with kind `other`, a reserved `mcp_startup.`
ID, and a title of the form `mcp__<server>__startup`.
[Codex ACP 2.8.0 reporter](https://github.com/agentclientprotocol/codex-acp/blob/ad09e0ead18511a65a0761cac832aa3087219b10/src/tool-calls/reporters/McpStartupReporter.ts#L29-L38).

The ACP adapter recognizes that shape for Codex ACP and emits a
`mcp_startup_warning` with the report ID and sanitized provider text. It does
this before tracking tool or prompt activity. The lifecycle callback reuses
the same check for old agentctl events and publishes the warning before its
activity handler. The warning follows existing ownership and delivery checks
as session metadata.

The orchestrator uses the existing idempotent session message writer to store
one status warning for the report in an already-completed `lifecycle_only`
turn. The shared chat renders the warning. Boot readiness and real turn
completion drive queued prompt delivery. [Resume prompt queue design](resume-prompt-queue.md).

## Implementation plans

- [Wakeup hold after Stop](../../../plans/wakeup-hold/plan.md).
- [Copilot agent-started turn cancellation](../../../plans/copilot-async-cancel/plan.md).
- [Completion callback lease repair](../../../plans/completion-callback-lease/plan.md).
- [Stuck turn and queue delivery repair](../../../plans/stuck-turn-queue-delivery/plan.md).
- [Send Now claim loss repair](../../../plans/send-now-claim-loss/plan.md).
- [Codex ACP MCP startup warning repair](../../../plans/codex-acp-mcp-startup-warning/plan.md).
- [Claude notification recovery](../../../plans/acp-policy-warning/plan.md).
- [Late command updates after cancellation](../../../plans/cancelled-command-updates/plan.md).
- [Compaction-only turn settlement](../../../plans/claude-background-job-identity/plan.md).
