---
status: draft
system: platform
requirements:
  - REQ-PLATFORM-RUNTIME-PROFILING-001
  - REQ-PLATFORM-RUNTIME-PROFILING-002
---

# Runtime profiling and performance design

## Ownership and mapping

Platform owns diagnostics and shared operational efficiency. Task, integration
and plugin code remains the source of truth for domain behavior.

| Requirement | Design section |
| --- | --- |
| REQ-PLATFORM-RUNTIME-PROFILING-001 | Profiling bridge |
| REQ-PLATFORM-RUNTIME-PROFILING-002 | Eliminate redundant work; Candidate experiments; Performance evidence |

## Profiling bridge

Add a debug-gated administrator route:
`GET /api/v1/debug/agentctl/sessions/:sessionID/:profile`.
The closed profile names are `heap`, `allocs`, and `memory`. Map them to existing
agentctl `/debug/pprof/heap`, `/debug/pprof/allocs`, and
`/api/v1/debug/memory` instance endpoints. Reject all query parameters in this
first slice, including `gc`, `seconds`, and `debug`. CPU and trace collection
remain future extensions; existing direct agentctl routes are unchanged.

Gate the new route specifically on `cfg.Debug.PprofEnabled`, passed explicitly
through backend route parameters. Do not copy the existing `p.devMode` gate:
that is `DevMode || PprofEnabled` and would enable this bridge too broadly.
Use `authn.RequireAdmin()` and existing task/session access resolution; debug
registration alone adds no administrator protection. Local no-auth mode follows
its existing local administrator policy, not a new auth exemption. Helper routes
separately require `KANDEV_DEBUG_PPROF_ENABLED=true` when the helper starts. Dev
mode, a later backend flag change or an explicit helper false override does not
make an already running helper expose profiles. Operators enable that setting
when launching their owned helper; any restart must be separately authorized and
scheduled around live sessions. The bridge never changes helper configuration.

Return `Cache-Control: no-store` and `X-Kandev-Profile-Scope: process`.
The selected session chooses the helper, not the scope of the returned memory.

### Capture lifetime and bounded staging

`AcquireAgentCtlClient` holds `agentctlLifecycleMu.RLock`; holding it through a
caller-paced download could block terminal stop, replacement and queued readers.
Do not reuse `ExportACPDebug`'s release-on-downstream-body-close contract here.
Add a nonblocking profile-only acquisition using the same lifecycle lock's
`TryRLock`; if replacement/stop is pending, return unavailable immediately. Reuse
the authenticated instance client and its transport while acquired. Never snapshot
and use an unleased client or bypass instance-bound credentials.

After authorization, admit at most one profile request per backend, with no wait
queue. Keep that slot until capture and serving finish; additional requests get
429. Create an owner-only temporary file (directory 0700, file 0600), then fetch
and copy the upstream body into it with a fixed 32 KiB buffer. Use a two-second
upstream deadline tied to caller cancellation, including body reads; enforce the
HTTP transport deadline and close the upstream body on every exit. The lease is
held only for upstream capture, never while serving the downstream reader. A
capture can therefore delay replacement only for its short bounded upstream
operation; it is not claimed to be zero-cost. No profile traffic exists unless an
administrator explicitly requests it. Test stalled upstream cancellation separately
from downstream slowness. OS scheduling or stalled filesystem calls cannot provide
a hard realtime guarantee; never extend the capture limit to hide that failure.

Bound heap/allocs at 64 MiB and memory JSON at 1 MiB, with one-byte overflow probes.
Reject oversized Content-Length before copying. Release the client lease and close
the upstream body before setting successful response headers. A fully captured
file is then served with exact Content-Length and a 30-second downstream deadline;
slow or disconnected readers cannot retain the client lock. Keep the concurrency
slot through this transfer so temporary disk usage is bounded. Delete the file on
success, disconnect, error and shutdown; no durable profile store is added.
Never force GC, restart a helper, rotate credentials or retry on another instance.
Disable redirects and caller-provided query/path forwarding. Avoid a second gzip
layer; forward only explicitly allowed content headers, never cookies or raw
upstream errors. The local file may still be interrupted during download; its
Content-Length permits detecting that incomplete client transfer.

### Errors and resource evidence

Before response publication: invalid profile/query -> 400; missing session -> 404;
backend profiling off -> no route/404; absent, busy, unreachable or replaced client
-> 503; helper profiling route 404 -> 503 with a sanitized profiling-unavailable
code; helper auth/protocol failure -> sanitized 502; upstream deadline -> 504;
oversized profile -> 502; temporary-file creation/write failure -> 503. Normal
backend authorization retains 401/403. Upstream errors never get passed through
as a misleading successful file. No headers are published until upstream capture
has finished, so size/read failures have clean status codes.

Use deterministic channels in tests to hold the downstream reader after capture,
then demonstrate stop/replacement and an unrelated client call complete before
that reader is released. Also hold upstream reads, verify deadline/cancellation
releases the lease, and verify capture cannot queue behind a lifecycle writer.
Exercise concurrent requests and all temp-file cleanup branches. Logs use bounded
profile/result categories, duration and bytes; no tokens or body contents.

Compatibility: local/worktree instances are the first live proof. Existing
SSH/Docker/Kubernetes clients are eligible only through their already configured
instance transport and lease; simulated scoped-auth and legacy-auth tests cover
both credential shapes. This package makes no new remote deployment claim.

## Eliminate redundant work

`internal/system/sleepinhibition.Service.hasWorkingSession` currently calls
`ListActiveTaskSessions` every 30 seconds; that path loads snapshots and worktrees.
Introduce a narrow repository existence operation for STARTING/RUNNING states.
Wire its minimal interface through the existing service and backend dependencies.
Preserve the query-error behavior that keeps an existing lease, startup checks,
shutdown release, and concurrent state-change reconciliation. The existence read
intentionally ignores malformed unrelated session snapshots: previously decoding one
could fail the entire check even when session states were readable. No polling change.
Use portable SQL and existing SQLite/PostgreSQL adapters; no migration is planned.

### Background read inventory

Order 03 owns the following explicit read changes. No partial `TaskSession` is
passed to a general consumer as though it were a full session.

| Consumer and current reads | Required data and replacement | Lifetime/failure boundary |
| --- | --- | --- |
| `resolveSessionWatchTargets`: both `targetsFromMultiBranchWorktrees` and `branchByRepoForSession` load the same full session | One typed session-worktree projection: session identity and ordered worktree `RepositoryID`, `WorktreeBranch`; pass it to both pure branch helpers | One watch-target resolution; failure retains current configured-branch fallback |
| Watch creation task/repository lookups | Task repository `RepositoryID`, `CheckoutBranch`, `Position`; repository ID, provider owner/name/provider and `LocalPath` for existing remote backfill | Read task repositories once per task operation; each repository once per operation, including multi-worktree cases; no cache across calls or changes to remote-provider backfill |
| `sweepTaskSessions`: full active sessions per task | Task-scoped projection with `ID`, `TaskID`, `State`, `UpdatedAt`, full `Metadata`; exclude profile/executor/environment/repository snapshots and worktrees | Preserve active-state selection/order and per-task isolation; malformed metadata fails only that task. Before a settlement retry, recovery, stalled notification or change to an existing stall episode, require a full task-session read so malformed unrelated snapshots still block those effects. |
| `excludeIdleWaitingSessions`: turn read per waiting session | One task-scoped query returning waiting session IDs with active turns using exactly the current active-turn eligibility predicate | Used for classification only; failed batch skips that task, never substitutes an empty result |
| `classifyOrphanedSessions`: batched latest message times | Keep the existing batched query and complete-error handling | Per task, not a sweep-wide stale activity cache |
| `retryPendingRecoverySettlements` | Projection metadata identifies a pending marker; reload the full session before effects and verify the same recovery marker, state and update identity | A missing/changed marker or reload error skips that retry. Recheck live execution and pending remote owner after reload. Pass the full row to `settleRecoveredSession` |

Only the candidate task inventory is sweep-wide. Do not batch session snapshots
across tasks: preserving one task's read-failure isolation is more valuable than
saving that query. Keep turn and executor snapshot reads at the healing boundary,
repeated pending-remote-owner/live-execution checks immediately before each write,
and `RecoverTaskSessionByCandidate` compare-and-set conditions. Waiting siblings
must still block whole-task healing. Partial settlement retry keeps the original
turn/executor identity rather than adopting the reloaded successor's identity.
A projection supplies classification data, never authority to settle a session.

The `internal/github/poller.go:refreshStaleBranches` path, including its possible
double resolution through `ResolveBranchesForRepository` and
`ResolveBranchForRepository`, is explicitly excluded from this slice. Keep its
existing behavior and regressions; list it as a future candidate, not claimed
savings. This limits order 03 to watch creation and stall sweep. All existing
full-session repository methods and other callers retain their contract.

## Measured hot paths

[Linux evidence](../../../plans/runtime-profiling-performance/evidence.md) adds these
targets. Each keeps its current contract and is retained only under the
measurement protocol.

- Turn checkpoint capture: allocation-free index parsing and path validation with
  identical decisions. A staged listing may be reused after clearing only
  assume-unchanged flags: their case changes do not affect staged metadata or
  missing-entry preservation. Clearing skip-worktree requires a fresh listing.
- Workspace file inventory: one immutable slice when nothing is excluded, without
  retaining the staged listing.
- Turn and stream events: narrow typed session reads after a caller and field
  inventory; full reads stay where lifecycle decisions need them.
- Login timing equalizer: a precomputed hash at current parameters, guarded
  against parameter drift.
- Database statements: evaluate a bounded per-connection statement cache with foreign keys enabled. It can reuse read-only statements; writes are
  not cached under that condition. Enable only configurations with measured
  benefit and no speed or memory regression; do not disable foreign keys. It is
  not an application data cache.
- Event queues: investigate pooled stream hand-off and an on-demand bounded ACP
  notification queue. Preserve admission accounting, limits, ordering and lifecycle
  behavior; neither prototype has established a comparable speed improvement.

## Candidate experiments

Compression already has per-level `sync.Pool` reuse in `httpmw/gzip.go`. Measure
pool misses and CPU/allocation behavior under realistic concurrency and GC before
changing anything. Do not introduce permanent unbounded pools, disable compression
wholesale, or trade network latency for lower CPU. A no-change result is valid.

Plugin downloads currently use `io.ReadAll`; `pkgtar` also retains extracted
entries as `map[string][]byte`. Trial bounded disk staging and streaming extraction
only against current installation behavior. Preserve size budgets, path checks,
duplicate rejection, executable modes, validation-before-publication, atomic rename,
and failed-install cleanup. Keep the current implementation if installation time or
concurrent agent throughput regresses. No new extraction library is required.

## Performance evidence

The December 29 snapshot showed backend allocated Go heap of 51–69 MiB versus
572 MiB macOS physical footprint. These are different measurements. Historical
allocation samples implicate sleep checks, JSON decoding, gzip and plugin installs;
they do not establish current CPU shares or a leak. Agentctl profiling remains
unavailable until the bridge is implemented. Do not claim its allocation owners.

The proposed comparison contract, prerequisites and verdict rules are in the
[measurement protocol](../../../plans/runtime-profiling-performance/measurement.md).
Consumer fixtures are opt-in, not timing-sensitive ordinary Go tests. Order 06 (a Linux comparison driver) was cancelled, so no comparison driver ships. The existing `runtime-efficiency.py` verdict is not used for this change's outcomes.
This Mac can run focused correctness and opt-in consumer fixtures but cannot close
the Linux integrated evidence. Orders 02/03 own PostgreSQL query parity explicitly.

The user requested a shorter comparison. The cancelled driver proposed recording one baseline pair and five alternating candidate pairs for a fixed workload, with a 30-minute
total cap. It reports workload completion, process CPU, peak and settled memory,
correctness and observed variability. The baseline pair is a noise indication,
not a calibration or proof of non-inferiority. The previous rate pilot, multi-cell
matrix and p99 target are dropped. A user-selected margin and sufficiently sensitive
evidence remain necessary for any formal non-inferiority claim; neither the former
1% proposal nor the short-run variation selects a margin. Consumer fixtures have
shorter bounded budgets. Tool development and correctness work can proceed while
the remaining evidence is unavailable.

Compression profiling is a discovery result first: no ungrounded candidate is
promised. Plugin staging is an actual baseline/candidate trial. Both can finish
with documented no-change results; neither needs agentctl proxy availability.
A failed or inconclusive candidate is not an implemented optimization. Query
optimization orders remain pending if their required speed benefit is unproven.

## Existing contracts

[Sleep inhibition](task-sleep-inhibition.md) remains authoritative for lease and UI
behavior. [Observability guidance](../../../agent-observability.md) governs metrics.
Public troubleshooting documentation is updated when the bridge ships, not during
this design-only turn. No global architecture decision or new subsystem is needed.
