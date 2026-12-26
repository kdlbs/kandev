---
status: current
system: disambiguate-waiting
requirements:
  - REQ-DW-EVIDENCE-001
---

# Waiting activity evidence

## Authority and ordering

REQ-DW-EVIDENCE-001 extends the [legacy projection](../spec.md) for visual
activity. Keep the existing process predicate for fallback and preserve
[notification deferral](../../parked-notification-deferral/spec.md) separately.
The [workload model](../../agents/system-design/background-work.md) owns
job identities, output and controls.

For .1 and .2, inspect the root ACP v2 state in the same ordered batch as
projectBackgroundSnapshot. Carry an explicit empty indication on the owning
completion, including settleUnsolicitedNotification. A repeated empty list
can produce zero workload deltas. Preserve the indication through both ready
and stream paths before settlement. If a changed idle report has neither an
owning completion nor a workload delta, carry it on the background event
stream with no workload record. This includes loss of coverage after a
complete report. It updates session activity without opening or completing
a turn. Completion carries the latest evidence when its result is emitted.
Only trust a live complete snapshot from
a verified provider with tracking enabled, initially Claude ACP v2. Validate
presence, supported kinds and identity before filtering. Absence, partial
coverage, unresolved listed jobs, child state alone, disabled tracking and
replay cannot prove emptiness.

Use the current execution and ordered delivery position to reject stale
updates. Reset turn-local evidence and detached attestation on a new turn,
including an independently opened output turn without turn_started. Keep
session-owned jobs across turns. Apply subsequent authoritative changes
even while unparked. For a waiting session, confirmed active work wins over
an unavailable probe. A newer complete empty list clears activity immediately.
Reconcile terminal job updates with the same active set used for the chip.
Do not infer emptiness from missing rows. Discard old probe results and failed
lookups after a new observation, resume or replacement even if the boolean did
not change.
Preserve existing foreground, pending-input and task aggregation precedence.

## Process fallback and display

For .3 retain the bounded synchronous probe and periodic resampling only for
uncertain coverage with detached evidence. Unknown or failed probes do not
establish liveness. Log the first revalidated match locally at debug level
with session, PID, executable basename where available, start datum and
match method. Never send process metadata to the browser or use it as metric
labels. Avoid repeated logs for unchanged matches.

Expose the process source as an optional session field alongside the parked
flag in snapshots and activity changes. Advance the session revision on source
changes, clear the source on exit, and merge both atomically by epoch and
revision. Preserve the task boolean as the OR across sessions. Rehydrate
from current session data on reconnect. Older payloads convey no source.
Keep this projection transient. No new database or background polling client.

Use BackgroundWorkChip's existing status slot. Prefer actual active jobs.
For a process source alone, show a localized keyboard-accessible trigger
with a short explanation of the live process and unavailable job details.
Use the existing popover on desktop and bottom drawer on phone. Announce new
process activity in a polite live region. Keep history reachable, dismiss
on session change and restore composer focus if the disappearing indicator
or explanation owned it.
Verify mixed sessions, stale results and reconnect with the scripted probe.

## Workflow boundary

[Explicit completion](../../tasks/system-design/workflow-explicit-completion-signal.md#asynchronous-acp-turn-settlement)
owns moves. A spinner change cannot initiate one. Preserve the canonical
turn and entry checks from [ADR 0015](../../../decisions/0015-explicit-completion-signal-for-auto-advance.md)
and the owning design. Distinguish an expected no-action settlement from
an incomplete dispatched submission in diagnostics.
