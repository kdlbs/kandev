---
status: draft
system: tasks
requirements:
  - REQ-TASKS-INTERACTION-LATENCY-001
  - REQ-TASKS-INTERACTION-LATENCY-002
  - REQ-TASKS-INTERACTION-LATENCY-003
  - REQ-TASKS-INTERACTION-LATENCY-004
---

# Task interaction latency design

## Purpose and boundaries

The task journey crosses list hydration, live delivery, database maintenance
and archive capture. This design limits work on that journey using existing
owners. It adds no stored fields, transport actions, settings, dependencies
or rendered elements.

| Requirement | Design section |
| --- | --- |
| REQ-TASKS-INTERACTION-LATENCY-001 | [List reads](#list-reads) |
| REQ-TASKS-INTERACTION-LATENCY-002 | [Delivery timing](#delivery-timing) and [Navigation reads](#navigation-reads) |
| REQ-TASKS-INTERACTION-LATENCY-003 | [Writer occupancy](#writer-occupancy) |
| REQ-TASKS-INTERACTION-LATENCY-004 | [Archive capture](#archive-capture) |

## List reads

The sidebar page and workflow snapshot both reach
`buildTaskDTOsWithSessionInfo`. Reconciliation reads every session after the
summary revision fence. Keep the existing batch and repair order. In
`ListSessionUnreadState`, ask `loadUnreadTails` for one newest SQL candidate
per session in the first batched read. Apply the full Go predicate. An empty
tail returns the existing cursor rank or zero. A rejected candidate resumes
`newestUnreadQualifyingRank` strictly below that row in regular 64-row pages,
retaining the lower cursor bound. Use the actual first-read limit for the
fallback condition. Keep bind chunking and the indexed normalized timestamp
plus ID order on both engines. Track fallback query counts for many excluded
heads. If they dominate, compare a small batched second read before adding it.

Retain [unread semantics](task-unread-dot.md), including deleted cursor
handling, absent sessions and last-known state on read failure. Compare full
rank maps under one frozen fixture. Do not skip sessions based on a local
display preference or cache a mutable unread result.

## Delivery timing

`Hub.sendToClients` logs queue admission. `Client.WritePump` serializes writes
and already prefers correlated replies between frames. A large write in
progress cannot be preempted by changing lane priority. Instrument the
isolated gateway and browser harness first. Mark request receipt, handler
return, enqueue, dequeue and write completion with monotonic deltas. Account
for all lanes, frame bytes, rejected admission, write errors and ping/pong or
close outcome. Preserve [lane semantics](../../../decisions/2026-08-02-isolate-replaceable-session-stream-traffic.md)
and [task versus session scope](../../../decisions/2026-08-01-separate-task-summary-session-stream-traffic.md).

At the browser record send, message callback entry, parse/dispatch completion,
long tasks and first visible current marker. Join request IDs in memory.
For unsolicited events use a numbered synthetic sequence in the fixture.
Record unknown or missing stages separately. Cross-host wall clocks cannot
establish one-way network latency. Compare client elapsed time with server
durations and use isolated network frame arrival observations to narrow the
residual. Reproduce with and without a throttled reader and with a busy browser.
Use existing debug facilities or test hooks, bounded samples, action classes
and no payloads, paths, credentials or identity labels. Keep diagnostic work
outside the hub lock and out of the production hot path when disabled.

## Navigation reads

Keep [entry history](../../ui/system-design/cached-task-reopen.md) independent
of optional activity. Compare the same mixed workload with individual sources
held back. For excess outbound bytes, admit visible content first and defer
inactive file, diff or review reads at their existing owner until needed.
For costly dispatch, suppress redundant publication of unchanged results at
the observed consumer. For a stalled handler, optimize the measured read
instead. Apply only the branch supported by the trace. If delays lie outside
the application, record the boundary and keep the affected performance
criterion open. No speculative keepalive, queue size or timeout change.

Reuse `SessionRead` for commits and diff, and the existing per-readiness
history flight. Keep cursor pagination, turn settlement and forced repair
distinct. Compare overlapping PR file reads at `usePRDiff` and
`useActiveTaskPRsWithFiles` by actual request and authority. The explicit
`expected_host` constraint must never be dropped to make keys match.
For proven equal reads, the first admitted request owns transport execution.
Share only within one store, connection generation, authorization, workspace,
resource identity, ref/revision and refresh generation. Detaching a reader
retires its publication rights only. Other waiters settle independently.
Release the flight on either outcome, fence late finalizers by flight identity,
and start fresh after reconnect or invalidation. Retain existing retry,
dirty-buffer, scroll and selection rules on desktop and phone.

## Writer occupancy

Follow the [retention contract](../../platform/system-design/backend-agent-delivery-retention.md)
and [worker schedule](../../platform/system-design/backend-agent-delivery-retention-throughput.md).
Measure preflight, writer acquisition, discovery, proof reload and commit
separately. Preflight already runs on the reader. A moving discovery cursor
can require a write even when no data is pruned. Zero deletions alone cannot
establish idleness.

Target repeated proof work on protected pages. Preserve the existing idle
return when all sources are exhausted at reset. For a page that must advance,
use the existing read-only eligibility checks to distinguish an entirely
protected page from actionable work. For a proven protected page, a short
writer transaction may persist discovery progress only. Recheck the locked
starting vector, phases and ordered page identities including wrap state.
Derive progress from the verified page using the existing transformation.
A changed, incomplete or uncertain observation takes the ordinary locked
path within the remaining budget or rolls back. A newly eligible row behind
an advanced cursor must be revisited on wrap. Never update replay checkpoints,
prune payloads, retire receipts or skip locked eligibility proofs for any
mutation on reader authority. If equal coverage cannot be shown, retain the
original transaction and optimize the measured query plan inside it.

Preserve prompt and event fairness, byte and row caps, cancellation,
maintenance priority, retry and productive continuation. Release the reader
before taking the writer. Publish progress only after commit. Restart from
persisted cursors. Use the [retirement decision](../../../decisions/2026-10-05-backend-delivery-retirement-checkpoints.md)
for replay and contiguous-prefix boundaries. Measure writer pool deltas per
fixed workload separately from wall time.

## Archive capture

The archive continuation in `HandoffService.captureArchiveSnapshots` owns the
authorized inventory, session order and deadlines. Two sessions sharing a
checkout can differ in base commit, branch or uncommitted content. Keep
session-specific evidence and avoid reuse across sessions. Preserve
`CaptureArchiveSnapshot`'s base resolution and commit log gate, including
the early return when no agent is running.

Within `captureArchiveDiff`, overlap only the independent cumulative diff
and detailed status reads for the same session if the runtime supports
concurrent observation. Start at most one extra read under the existing
per-session context. The diff remains required. On failure cancel and join
the status read without writing a snapshot. On success attach only compatible,
ready metadata, preserving the existing best-effort fallback for absent
status. Check repository, checkout and head evidence where available.
Serialize reads if identity cannot be established or if status depends on
the diff's side effects. Keep the existing per-session persistence call.
Do not infer snapshot equivalence from matching environment IDs.

Check the parent deadline before admission, retain the per-session timeout,
join all started work before cancellation of runs or archive mutation and
preserve error handling. Disconnect retains the existing continuation.
No detached capture or wider cleanup concurrency. Preserve
[worktree custody](dirty-worktree-archive.md) and [archive evidence](archive-source-manifest.md).
