---
status: current
system: platform
requirements:
  - REQ-PLATFORM-SHUTDOWN-TURN-FAILURE-SUPPRESSION-002
---

# Shutdown during agent startup

Platform owns service lifetime and recovery across backend restarts.
This design covers [interrupted startup](../requirements/shutdown-turn-failure-suppression.md)
under REQ-PLATFORM-SHUTDOWN-TURN-FAILURE-SUPPRESSION-002. The existing
`IsShuttingDown` checks for an in-flight turn remain separate. Only
`StopAllAgents` sets that flag. A direct `Manager.Stop` closes `stopCh`.

## Startup result (002.1 and 002.3)

The executor detaches ordinary startup from the request. Lifecycle shares
`StartAgentProcess` work by execution through `doCoalescedExecution`.
Individual waiters can leave without cancelling ordinary shared work.
The manager's stop channel cancels the shared operation, while tagged resume
startup also honors its owner. Keep these cancellation boundaries.

At the shared agent-start operation's return, identify manager cancellation
only when the error matches `context.Canceled` and this manager's `stopCh`
is closed. Carry a distinct internal error sentinel alongside the original
cause through `lifecycleAdapter.StartAgentProcess`. Check inside the shared
operation so all waiters receive the same evidence and a waiter leaving early
cannot manufacture it. Do not change cancellation for other coalesced work.

In `runAgentProcessAsyncWithObservation`, keep reattachment, native restore
and explicitly cancelled resume handling ahead of ordinary failure handling.
For an interrupted initial launch, return the cancellation to the result
waiter and bypass bootstrap failure projection and its failure callbacks.
Preserve existing error handling for timeouts, live-manager cancellation
and unrelated errors. A later manager stop cannot reclassify a completed result.

## Execution cleanup (002.2 and 002.3)

Use `bootstrapFailureOwnsSession` with the captured execution and start attempt.
Clean only the exact old execution when ownership or safe rotation is proven.
An ambiguous read or a different attempt reusing the ID grants no cleanup
authority. Respect existing cancellation claims and terminal state. Use the
existing forced bootstrap cleanup and its runtime retention rules. A failed
stop remains tracked and logged.

Mark only this cleanup call with a private typed context value set through a
lifecycle helper. In `StopAgentWithReason`, after successful teardown and
inventory reconciliation, omit the final `AgentStopped` publication only for
that marked bootstrap cleanup on a stopped manager. The ordinary task launch
has no resume attempt tag. Publishing its stop to the shared bus would give a
replacement service no way to distinguish it from a real stop before a new
execution registers. Suppression at the source also covers delivery before
resume begins. Other stops keep their notifications, including real startup
failures, user stops and shutdown of active agents.

Keep [execution identity](../../../decisions/0003-executors-running-as-execution-id-source-of-truth.md)
and [inventory cleanup](../../../decisions/0025-runtime-cleanup-uses-executors-running.md)
unchanged. No event schema, persistent generation, new shutdown wait or
exception to `validateLaunchSessionState` is needed.

## Verification

Let the cancelled start result reach its ownership check before the new service
claims a start attempt. Hold the authorized stop until replacement creation.
Finish old cleanup before registration and verify successful recovery
with no failure history or stop event from that cleanup. Also exercise an
independent waiter leaving, a real deadline, an explicit stop, and a successor
reusing the same execution ID.
