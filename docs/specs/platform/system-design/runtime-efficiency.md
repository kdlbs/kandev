---
status: draft
system: platform
requirements:
  - REQ-PLATFORM-RUNTIME-EFFICIENCY-001
---

# Runtime efficiency under contention

## Purpose and boundaries

Platform coordinates demand on existing schedulers. Keep workspace identity, task deletion authority, delivery cursors, authorization and retention eligibility with their current owners. No new daemon, wire fields, feature toggle or host-wide scheduler.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| REQ-PLATFORM-RUNTIME-EFFICIENCY-001 | [Workspace demand](#workspace-demand) (.1–.2), [Writer lifetime](#writer-lifetime) (.3), [Agent enumeration](#agent-enumeration) (.4), [Maintenance](#maintenance) (.5), [Observability](#observability) (.6) |

## Workspace demand

Trace visible client count, effective gateway mode, workspace aggregation, push success and actual tracker mode separately. Multiple directories with short scan intervals alone cannot identify the cause. Include replaced executions and adopted repository trackers.

In useTaskFocus acquire one reference for a connected visible session, release on hide, session switch or unmount and reacquire on return. Use document visibility, preserving visible split windows. Balance duplicate transitions and reconnect replay through the existing WebSocket client. The hub aggregates all clients. The lifecycle workspacePollAggregator combines sibling sessions with runtime interest and retains debounce, retry and replacement handling. Active runtime alone contributes slow interest. Preserve the existing startup grace when no push arrives.

The manager applies the latest effective mode to root and repository trackers. RefreshWorkspace performs a one-shot access retry and scan without overwriting the manager's desired mode. Reconcile access denial with the latest authorized mode after success. A concurrent pause or replacement wins over completed old work. Explicit refresh and turn completion still scan even when periodic polling is paused.

Use existing monitor and Git poll timers and the shared untracked query. Merge overlapping identical background reads within one tracker and observation generation. The tracker owns execution and its timeout. Canceling one waiter only detaches it. Shutdown cancels work and joins publishers. Drop stale results after invalidation and schedule at most one trailing observation for changes during a scan. Keep index metadata, dirty file mtimes, upstream movement, rename and submodule handling. Never satisfy a checkpoint with a cached poll.

Treat repeated admission waits or ticks longer than their interval as local pressure. Advance slow backoff earlier after two consecutive overruns, within the existing five-minute ceiling. Reset on change, renewed interest or recovery. Stagger background wakeups within the current bounds. Use existing file change signals for invalidation where available. Always retain timer reconciliation for missed notifications and remote filesystems. Avoid installing recursive watchers per worktree without measured benefit. Keep focus and lifecycle requests independent of deferred timers and preserve [Git admission](../../../decisions/2026-08-02-class-aware-git-subprocess-admission.md) and [progressive refresh](../../../decisions/2026-09-30-progressive-workspace-git-refresh.md).

## Writer lifetime

Use the existing factory and [writer admission](../../../decisions/2026-10-05-sqlite-writer-transaction-admission.md). Time pool wait, transaction entry, guarded preparation, row deletion, usage and queue cleanup, commit and rollback separately where observable. Report combined entry where the driver cannot separate it. Distinguish external teardown from SQL. Compare scaled foreign-key plans and timings before selecting additive child-key indexes. Use the owning migration sequence, avoid duplicate prefixes and test existing databases. Measure migration duration, storage and write cost. Keep PostgreSQL behavior unchanged.

Retain hierarchy checks, usage settlement, authority and cascades in the same transaction. Move only proven independent preparation outside it. Use existing read pools for diagnostic snapshots. Never split atomic deletion, change busy limits or retry ambiguous commits. On failure roll back and use existing reconciliation. Verify both deleted and unrelated data via a fresh connection.

## Agent enumeration

Both catalog endpoints use discovery.Registry.Detect. Under the registry lock join or create a bounded in-flight sweep per generation. Run detectAll outside the lock with an owned timeout and shutdown cancellation, after local policy admission. Preserve admission for the full sweep and recheck caller policy before serving. A canceled first caller detaches without canceling a live follower. Release resources on every exit. Recheck generation on publication and return, discarding invalidated results. Copy results for each reader.

Retain the 30-second fresh window. For the display catalog only, serve a prior successful snapshot for up to one more window during refresh. Explicit discovery, installation changes and launch checks require current eligibility. Never use stale metadata as permission. Cold callers wait within their own deadlines. A failed or partial sweep cannot overwrite a successful snapshot or renew its age. Preserve existing failure reporting and allow retry. Measure tool detection and model enrichment separately before attributing endpoint time to enumeration.

## Maintenance

Reuse UsageHistoryWorker's single loop. After consecutive empty passes back off exponentially from one second to a maximum of 30 seconds. Coalesce committed work hints into a single buffered wake. Drain pending work immediately on startup, reset delay on productive work, and reconcile on a timer if a hint is lost. Stop cancels and joins outstanding work. Persisted pending work remains authoritative across restarts.

Use deliveryretention's existing batch budgets and continuation state. Under repeated writer delays yield between optional batches, keeping deadlines, protected candidates, cursor progress and mandatory recovery intact. Never defer acknowledgments or the durability barrier. Measure event fan-out at the producer and consumer. Combine only equivalent requests to reread the same authorized snapshot within the same revision. Preserve ordered semantic events, user scope, replay and distinct revisions. Skip deduplication where identity is incomplete.

## Observability

Keep debug level, event fields, sinks, retention and redaction unchanged. Do not sample or suppress logs. Fewer operations naturally emit fewer records. Attribute work using bounded operation, mode, reason and outcome labels. Record process and descendant CPU without double counting, memory, admission delays, Git starts, writer wait and hold, database and WAL growth, cache hit and sweep counts, task opening, delivery and checkpoint outcomes. Exclude paths, credentials, content and identifiers from metric labels. Treat missing measurements as unknown. Collect diagnostics only within existing access boundaries.
