---
status: draft
system: disambiguate-waiting
created: 2026-12-28
requirements:
  - REQ-DW-COMMAND-001
---

# Command wait projection

Disambiguate Waiting owns the reason an idle session shows to an operator.
Agents supplies the facts. Tasks owns admission, run history and workflow
entry identity. Keep [background evidence](background-evidence.md) and
[OpenCode continuity](../../agents/system-design/background-work-opencode.md)
as the shared paths. REQ-DW-COMMAND-001 maps to the sections below.

## Provider evidence (.1, .3)

The managed 2.6.7 [shell tool](https://github.com/anomalyco/opencode/blob/v2.6.7/packages/core/src/tool/plugin/shell.ts#L798-L836)
can return a running shell after timeout without a background input flag.
[ACP handoff](https://github.com/anomalyco/opencode/blob/v2.6.7/packages/cli/src/acp/turn.ts#L472-L495)
retains the subscription on normal completion. Its
[translator](https://github.com/anomalyco/opencode/blob/v2.6.7/packages/cli/src/acp/translate.ts#L472-L482)
tracks shell notices internally. These observations alone cannot prove
what reaches the plugin or the wire.

Extend the [private integration](../../../decisions/2026-10-28-opencode-integration-plugin.md)
with a negotiated, versioned shell lifecycle behavior. Preserve terminal-only
peers. Bind ACP 1 to the same root execute call and successful
structured running result with one unambiguous shell ID. Allow omitted or
false background input only on this qualified path with matching native shell
creation. Preserve the existing recognizer otherwise. Exclude child, worker,
foreground exit and unrelated tool results. Never parse banners.

Require a fresh bound native live observation for the claimed shell, ordered
exit/deletion coverage and an intact lease. Use experimental.idle background entries matching the root session and shell. Enable this on stable OpenCode 2.x starting with 2.6.7 when hook registration succeeds. Advertise the
capability in the private hello and release unsupported timeout candidates.
Last confirmation is the snapshot time or a subsequent confirmation from
the same uninterrupted subscription. The authenticated configuration long
poll renews a single lease. On a configuration response, at most once per
15 seconds per live fact, send typed confirmation of continued coverage.
A fresh plugin instance cannot renew a previous instance's snapshot.
A poll alone cannot restore liveness.
Two missed poll intervals (30 seconds) withdraw live status. Loss guidance
starts at detection. A wakeup hold overrides guidance. Keep claimed exits
for up to 30 minutes for delayed delivery, within the same count and byte caps. ACP 2 lacks claims and keeps existing behavior. A missing
exit alone cannot attest activity. Follow the [live evidence rule](../../../decisions/2026-12-07-background-work-running-evidence.md).
Withdraw certainty on gaps, eviction, stale lease or disconnect. No new
process scans, file reads, model calls or per-job polling.

For 2.6.7, only the serialized session runner promotes synthetic notices
(core session/runner/llm.ts and session/inbox.ts). Match synthetic enqueue
metadata (shellID and jobID) to delivery by exact root session and inbox ID.
Delivery proves consumption even within a manual turn or a shared drain.
It does not prove execution success. Preserve failure and hold handling.
Reject cancellation, conflicts, history, unrelated starts and enqueue alone.
Requalify on pin changes. Example order is creation, timeout, claim, idle
snapshot, exit, enqueue, delivery within the root execution, settlement.
Use the scheduled-turn observer's event stream without producing a second
turn or assistant message. Require packaged proof of these associations
before enabling this behavior. If missing, retain Unknown and existing
terminal handling. This does not qualify full ACP transcript continuity.

## Ordering and recovery (.3, .4, .5)

Send only typed facts over the authenticated plugin lease and ordered
agentctl journal. Keep creation until exit or deletion under count and byte caps. Keep unclaimed exits across deletion for 60 seconds. A claimed exit awaiting
notice delivery has a 30-minute bound. Evict finished unclaimed facts first
and live owned shells last. Eviction loses coverage.
Key by session, native generation, originating turn, call and shell run.
The workflow entry scopes finished advice. It can change during a build. Reject mismatched or ambiguous reuses. Deduplicate stable
event identities and compare current ownership and revision at commit.
Persist origin, last observation, terminal outcome, first idle-after-exit
time and consumed or retired marker with the existing background run
transaction. Add nullable command_wait_json TEXT to task_session_background_runs
on SQLite and PostgreSQL via the existing schema upgrade path. Version 1 stores generation, call, turn, step, entry, phase, outcome,
started, observed, last confirmed and deadline in milliseconds for time fields. Ignore
unsupported versions. Expose only opaque work IDs in the session summary for joining existing workload rows. Older rows lack eligibility. Keep
terminal and resume facts independent so either can arrive first. A
duplicate never changes time or emits a new revision.

- Compute the session reason from current eligible runs at turn settlement
  and after each change. Active runs take precedence. Show individual
  results in History. Each correlated resume consumes only its own notices.
- For remaining unconsumed results start a single 60-second grace period
  at the later of final exit observation and foreground settlement. Use a
  server deadline and one cancellable timer per session. Recheck ownership,
  remaining jobs, questions and revision at expiry. Rebuild from committed
  times on restart. Never renew a deadline on replay.
- Live jobs prevent idle suspension. Lost and awaiting jobs hold suspension
  only until the original grace deadline. Count other verified work independently.
  Keep the last projection on storage failures and retry from a fresh context
  with backoff capped at 16 seconds. Remove empty session entries and stop
  timers on deletion. Skip consumed and retired rows during startup.
- On lost coverage show unconfirmed status immediately. Reconcile from the
  next subscription confirmation or native snapshot. After 60 seconds without confirmation offer inspection
  guidance without claiming exit. Reconcile fresh evidence even after expiry.
  A browser reconnect reads current state. A backend restart requires fresh
  live confirmation and preserves recorded outcomes.
- Rebind live, lost and manual facts to the current step and entry on
  reconciliation. Preserve phase, timestamps and deadlines across moves.
  The Kanban workflow moves from In Progress to Review after the idle hook.
  A result may arrive on either side of that commit. Carry the originating
  turn's facts in the same transaction as its verified engine transition,
  matching the session, turn and immediately preceding entry. Other moves
  retire finished advice. Preserve historical outcomes.
- Retire advice and timer on accepted manual input, explicit stop or session
  replacement. An unfinished shell after manual input enters the manual
  phase. Only a newer native idle snapshot from the same call and generation
  reopens it, including after Review returns to In Progress and back.
  Lease loss still withdraws Running from History during a manual turn.
  An in-place ACP resume on the same bound OpenCode process and session keeps
  the shell claims and generation. Stop and native reset permanently retire the old generation's advice. Pending
  questions and permissions take priority. Recompute after resolution.
  Preserve the wakeup hold, queue order and explicit completion authority.

## Presentation and alerts (.2, .4, .5)

Carry an optional reason, active count, oldest active start, last provider
observation, outcome summary and deadline alongside the session parked
snapshot and updates. Apply epoch and revision atomically, including clears.
Use the existing task aggregate for activity and session-specific details
for the selected conversation. Only verified live activity spins. Keep
WAITING_FOR_INPUT for prompt admission. Do not generate any input-required
event, attention badge or sound from command waiting. Preserve genuine
permission and clarification events and the independent subscribed
session.turn_finished event under [AC-76](../spec.md).

Reuse the existing BackgroundWorkChip trigger and RunningWorkSummary
on desktop and phone. Project the live, finished and unconfirmed work IDs
in deterministic order, with aggregate counts for when rows have yet to
load. Join those IDs to the workload list and show each job once. Show
elapsed duration for active and completed jobs, a labelled outcome icon,
and the most recent confirmation time for unconfirmed work. View all and
the corresponding workload details remain available.

When no command is live, show the first present outcome count in this order:
unconfirmed, failed, interrupted, finished. Append this count to the normal
background count when other work is running. The single list footer describes
when OpenCode continues, whether it is still expected to continue, and what
the user can do after the deadline. Finished rows leave the summary on
consumption, retirement or clear. Keep one polite announcement on the chip,
44px phone targets, the existing close icon and focus return. Keep command
arguments, output and credentials out of the wait projection and summary.
