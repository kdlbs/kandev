---
status: current
system: tasks
requirements:
  - REQ-TASKS-SESSION-SHUTDOWN-RECOVERY-001
created: 2026-12-15
owners:
  - kandev
---

# Session shutdown recovery design

The [requirements](../requirements/session-shutdown-recovery.md) belong to Tasks because the final outcome is a retained or removed conversation. Agentctl supplies shutdown evidence. The orchestrator owns the decision to remove a session.

## Bounded cleanup (.1, .4)

The observed OpenCode stop issued SIGKILL, then SIGTERM after the initial grace period. The failure is consistent with the missing-group branch of agentctl's process.Manager.waitForProcessExit. There, verifyMainReaped samples the wait channel immediately. A finished OS process can still have pending stderr drain or exit handling. The logs do not identify the outstanding routine.

In apps/backend/internal/agentctl/server/process/manager.go, reuse the existing done channel and processGroupTerminateGrace (two seconds) when termination reports the group missing. Check completion immediately, then wait for notification and recheck pending observations with short backoff (50, 100, then at most 200 ms) under one absolute deadline bounded by the caller. Reuse existing wait helpers and group probes. Never sleep after confirmed completion or signal a vanished group again. Never wait on a worker that needs the held manager mutex. Preserve existing mandatory force-kill cleanup on cancellation.

Require worker completion, group absence and successful auxiliary cleanup before releasing private runtime owners. Preserve mainReapPending on unresolved main cleanup and the existing retry path for stopped managers. Never override joined cleanup errors. Retry local observations only. Replaying a whole stop, agent launch or delete could target a replacement. No new daemon, configuration, migration or provider RPC.

A process-group signal error is not evidence of live work. On macOS, signaling a group whose only remaining members are already exiting returns EPERM until they are reaped. Every auxiliary owner that signals a group, including embedded and terminal shells and owned interactive processes, must observe group absence within its existing bounded grace after a signal error. Confirmed absence is success. If the group remains present at the deadline, fail and preserve the signal error as the cause.

## Identity and concurrency (.2, .3, .4)

1. Authorize every request. In orchestrator/task_operations.go retain DeleteSession's existing cancel guard, reset check and running/starting refusal. Coordinate a short-lived per-session deletion claim with launch admission before taking the execution snapshot. Use the same synchronization for checking and reserving admission. A launch already admitted wins and deletion must revalidate or refuse. Do not hold a global lock through I/O.
2. Check this exclusion at LaunchSession, cold and automatic resume, queued dispatch and recovery publication, including attempts admitted before the claim. Invalidate stale callbacks by session incarnation and execution identity. Interactive stop and eligible delete requests capture both queue incarnation and execution identity; reject a mismatch with the current target under the admission claim, including when a replacement appeared after client-side validation. Preserve lifecycle.StopAgentWithReason's pending recovery cancellation. Reject duplicate or conflicting requests as busy without starting another operation. The first caller owns cleanup. Release its claim on every exit after cleanup or commit. Disconnected clients reconcile on return. A cancelled request before commit leaves the session intact. A committed deletion stands even if its acknowledgement is lost.
3. In quiesceSessionExecutionBeforeDeletion reconcile GetExecutionIDForSession with the persisted inventory already read by DeleteSession per [ADR 0003](../../../decisions/0003-executors-running-as-execution-id-source-of-truth.md). An empty registry after a restart cannot disprove persisted work. Require consistent ownership or a verified absent target. Fail closed on ambiguous inventory, lookup failure, connection refusal or timeout. Recheck ownership under admission protection before settlement and deletion. Keep existing session removal, queue purge, selection and workspace semantics. No durable pending delete or automatic replay after a backend restart.
4. In executor.StopExecution preserve the cause of ordinary stop failures without wrapping ErrExecutionNotFound. Distinguish a missing registry entry from explicit runtime absence before mapping errors. Only confirmed absence of the captured execution can substitute for successful cleanup. Audit other callers for sentinel assumptions. An empty runtime registry never authorizes execution-less stop settlement by itself: verify persisted runtime inventory is absent or ended under admission protection and fail closed on active rows or inventory read errors. Direct StopSession keeps [execution-less settlement](session-stop-settlement.md) and never deletes history. Apply the same target checks to delayed settlement. Preserve authorized manual resume after resolution.
5. Log action, session and execution IDs, elapsed time, last observation and underlying error once at the owning boundary. Use existing WebSocket error codes or a specific recoverable shutdown code in wsStopSession and wsDeleteSession. Keep denied, ineligible and uncertain responses distinct. Never parse strings to decide success or retry.

## Interaction (.5)

Use shared per-session pending state in useSessionActions, including the ordinary session branch of SessionsDropdown. Keep Quick Chat task deletion separate. Preserve prepareSessionRemoval and selection updates only on confirmed removal. Respect restart exclusion and both inline and toast feedback. Announce progress through a polite status, disable competing controls for that target only while a request is pending or reconciliation is checking, and update the same feedback on failure. A finished failure is advisory and does not lock the target: dismissing or auto-expiring its toast clears that failed entry, and a fresh eligible action after refusal, dismissal or expiry captures current identity and eligibility instead of replaying a stale retry. Retry must recheck membership, permissions, action eligibility and original identity. If the target changed, refresh and require a new selection. Keep raw causes in logs. Use i18next in every locale.

Retain the 15-second request timeout. On timeout or reconnect refresh authoritative membership and execution status before changing selection or enabling retry. A missing session after a successful authorized list refresh confirms deletion. A waiting session alone cannot prove stop. While uncertain, show checking status and offer a read-only refresh when offline. Never replay a mutation on reconnect. Keep the error reachable after menus close, with keyboard focus and a touch-sized phone action. Toast dismissal or expiry must not leave pending/checking ownership unreachable: while checking, dismissing the toast keeps ownership and the session action menus (desktop context/preview/dropdown and mobile row menu) offer an enabled read-only Refresh with competing lifecycle actions disabled; a toast action that dismisses itself must present fresh reachable feedback when Refresh stays unresolved (checking, offline or changed), and inline Refresh updates in place. See the [previews](../../../plans/session-shutdown-recovery/plan.md#ascii-ui-preview).

## Stop acknowledgement (.2, .4, .5)

Executor.scheduleStop runs asynchronously and logs late errors. A CANCELLED row or an accepted request does not prove process exit. For the interactive session.stop handler, add an authorized completion-aware service path sharing StopSession preconditions and execution-less settlement. Return the result of the single scheduled StopAgentWithReason through a buffered completion channel after releasing the session lock. Register ownership before cancellation as today. Propagate persistence failures and settle only the observed execution. Do not call the authorization-skipping internal cleanup method. Keep legacy noninteractive callers asynchronous.

A disconnected waiter must not block completion or start another stop. Keep the existing detached cleanup owner until completion and bound the request wait. On timeout, report unknown and reconcile with fresh runtime inventory. Never infer absence solely from a terminal row. Expose a narrow authorized status read for the original target if existing session status lacks pending ownership or shutdown evidence. Do not expose private process details. Check restart callers that also send session.stop for timeout and ordering regressions.

## Desktop tab deletion (.6)

When the tab offers delete-on-close, pass a tab feedback preference from both confirmation paths in useSessionTabDelete. Use the existing per-session shutdown entry to drive SessionTabCloseAction for pending deletion, including retries. Keep that button mounted while pending even though shouldShowSessionTabCloseAction normally hides blocked actions. Preserve the underlying guard against competing mutations. Reuse its fixed dimensions, busy attribute, localized status and inactive-tab visibility. Remove the redundant local pending flag.

In session-shutdown-feedback suppress only the pending deletion toast for this preference. Keep failure and uncertain-result handling on the existing toast path, including dismissal, retry and read-only refresh. Clear stale retry notifications when a new attempt starts. Retain the current behavior for stop, phone, dropdown and hide-panel flows. No wire or persistence changes.
