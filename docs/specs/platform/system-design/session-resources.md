---
status: draft
system: platform
requirements:
  - REQ-PLATFORM-RESOURCES-001
  - REQ-PLATFORM-RESOURCES-002
  - REQ-PLATFORM-RESOURCES-003
  - REQ-PLATFORM-RESOURCES-004
---

# Session resources and Task Manager design

## Purpose and boundaries

Platform extends [selected execution metrics](remote-session-metrics.md) under [scoped collection](../../../decisions/2026-12-29-session-resource-interest.md). Keep [machine sampling](../../../decisions/0017-resource-metrics-sampling.md) and [status identity](../../../decisions/2026-12-18-selected-task-system-metrics.md) distinct from diagnostics. Never publish process data in system.metrics.updated or reuse the workload token and cost API.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| REQ-PLATFORM-RESOURCES-001 | Ownership, delivery and demand |
| REQ-PLATFORM-RESOURCES-002 | Browser history |
| REQ-PLATFORM-RESOURCES-003 | Composer |
| REQ-PLATFORM-RESOURCES-004 | Inspection |

## Ownership, delivery and demand

### Process inventory and labels

Add an authenticated read to the existing agentctl metrics routes. Share a timestamped probe process table and parent index across all instances in one agentctl process per sampling tick. Coalesce concurrent requests and stagger expensive checks, never share authorized result sets. Read counters only for candidate trees. Keep detached identity proofs separate from rate baselines. Expire baselines with demand. Avoid per-session scans and repeated environment walks.

1. Anchor ownership in the live manager's agent and verified shell roots. Accept live descendants and reparented descendants previously observed with the same execution, PID and StartTimeDatum. Revalidate before and after counter reads. Reject conflicting identities and recycled PIDs.
2. For unseen detached candidates reuse probe.go and turnProcessGroupCandidateOwned. Require a live execution binding, same OS security boundary, compatible start time and a provider workload ID uniquely bound to that execution. KANDEV_SESSION_ID is not proof, because the user's own terminals carry it. Re-read start identity after inspection. Tags alone cannot grant access. If unreadable, rely on live or previously proven ancestry. Restart discards remembered identities. Rebuild only from current proofs, exclude unresolved candidates and report partial coverage.
3. Within an owned tree use the nearest managed command root. For display only reuse the mutual uniqueness rule of matchTurnProcessGroups over current authorized workload candidates, exact command and compatible start time. Obtain candidates from the session projection independent of wakeup holds. Never invoke the restricted control endpoint for telemetry. A work ID is not a run ID. Unmatched, foreground or ambiguous commands use a safe executable basename and scoped process identity. A detail read also asks agentctl for command lines; agentctl masks likely secrets, shortens home paths and caps the length before returning them. Raw arguments never leave agentctl. Group remaining agent overhead separately. Count every member once.
4. View output requires a unique active work match plus revalidated task, session, work and current run identity and output capability at click. Resolve run identity from the workload projection or managed launch mapping. Without proof omit the link. A label match alone grants no control.

CPU uses differences in CPU seconds over monotonic elapsed seconds. Storage read and write rates use byte counter deltas. First or reset rates wait for two valid samples. Preserve measured zero. Report memory_basis as rss or working_set plus coverage. Summed resident pages can overcount shared memory. Prefer this labeled estimate to repeated smaps walks and a second slower PSS cache. Machine disk capacity and I/O pressure are distinct from throughput. Collect scoped device byte deltas on Linux where reliable without double counting partitions. On other platforms omit machine throughput until supported.

### Scoped transport

Use authenticated WebSocket subscribe, replace and release with a connection generation, mode and at most 50 session IDs. The handler authorizes each ID before any lookup or read. authorizeAction in dispatch_scope.go inspects singular IDs only. Reject the entire mixed or malformed batch generically, invalidate previous interest and send no membership information. Re-resolve task, session and live execution server-side, with a maximum of four concurrent reads and one detail target. Never accept arbitrary PIDs. Send separate latest-only frames per session via sendBytesAuthorized and sessionAuthorizer. Validate generation, access and execution at send time. Extend pruneUnauthorizedSubscriptions to remove leases and queued frames on revocation.

Tasks obtains a fresh page of accessible running sessions from the backend using the viewer’s authorized task list and live session projection. This list read acquires no process leases. If a valid page replacement gets a generic access denial (including a deleted session), clear rejected rows and selection, invalidate that generation and refresh the authorized page once. Retry only the refreshed IDs with a new generation. Keep the retry budget tied to the original page request, not the generation. Never probe individual IDs. An empty page shows the empty state without subscribing. On refresh failure or second denial show a localized error and Retry. Explicit retry starts a new request. Close, page change, tab switch, loss of visibility or disconnect cancels recovery. Ignore stale refresh results and delayed frames. Malformed requests do not retry.

Return generation, task/session/execution IDs, observed time, interval, coverage, reason, memory_basis, totals, non-agent bytes and optional scoped pressure and capacity. Detail includes opaque process and parent keys, safe labels, verified work/run references, PID, elapsed time and metrics. No raw arguments, environments or remote errors. Detail rows may carry the masked command line. Count active leases, latency, missed ticks and unavailable reasons without personal labels.

### Demand transitions

One browser owner replaces its demand on focus, tab, visibility, preference or dialog change. Increment generation before each replacement. Keep independent viewer leases on shared backend work. The sampling service owns reads. Cancelling one caller releases only that lease. Last release cancels in-flight calls and frees clients. Drop leases on socket loss and bound orphan lifetime with heartbeat expiry. Never start an executor. A failed remote read cannot hold up completed sources.

| Visible state | Diagnostic demand |
| --- | --- |
| No focused task, dialog closed | None. Only display-driven host interest remains |
| Focused live session, dialog closed | Only that session unless Off. Hover upgrades the same target |
| Tasks | Replace focus with the visible authorized running page, local and remote |
| Processes | Release summaries and read one chosen session |
| Performance | Release process demand and read only the chosen execution or host |
| Close | Recompute current visible focus and preference |
| Hidden or disconnected | Release all viewer subscriptions including status, reject delayed frames |

Keep any independently displayed status monitor under its existing policy. A hidden monitor never appears because of diagnostic demand. The existing global service can fan out when collect_execution is true, supplying remote machine readings to the status bar, task environment panel, plugins and other existing consumers. Do not call its broad subscribe path for diagnostics. With no focused task use host-only interest for status, avoiding remote fan-out from that viewer. Other existing global clients keep their own interest. Only the per-user Session resources mode controls passive focused process interest, including remote work with collect_execution false. Off releases this viewer’s passive lease. The dialog owns a temporary lease independent of both settings, subject to all access checks. Keep scoped frames out of the status cache. A status settings change invalidates only the affected machine display frames. No settings mutation. When off, remote status retains its cloud and dashes with a reason and a permitted route to Settings > Preferences > Appearance > Resource Metrics. Tasks and Performance show scoped readings or a specific missing-capability reason.

For local Performance take a scoped host collector lease. For the focused session acquire same-boundary pressure evidence only while needed by automatic mode, sharing fresh existing samples or a targeted pressure-only read with consecutive observations. Never activate global execution polling or reuse local pressure remotely. Release with focus or mode. Unknown pressure keeps ordinary thresholds.

Process intervals are independent of machine settings. Use 2s active and dialog, 10s quiet for the focused session only. Coalesce immediate probes on session.turn.started and session.background_work.updated entering running for a new run. Eventless detached work waits up to 10s for the next healthy probe plus transport, another active interval if a rate needs a baseline. Machine trends follow the configured 1–300s interval. On disconnect, identity change or revocation clear immediately. Expire stale data after two advertised intervals. Require fresh matching samples on reconnect.

## Browser history

Ingest once outside Immer from accepted browser events. Reject replays and mismatched generations. Partition by server, account, scope and exact execution. Preserve gaps, clear on revocation, sign-out or server change. No persisted samples or history fetch. Use one host plus ten LRU sources, five typed arrays each (Float64 timestamp and four Float32 readings with NaN for missing). Cap each at 900 points and 15 minutes. Share another 120 points across selected detail series and free on close. Total raw arrays at most 240,480 bytes. No histories for every task row. Draw mounted charts only, preserving extrema when bucketing by pixel width. Empty windows say No samples in range. One point shows a timestamped dot. Offer a longer range when cadence exceeds the window. Never invent zeroes or connect missed intervals.

## Composer

Add session_visibility (active, always, off) to SystemMetricsDisplaySettings. Default absence to active. Validate PATCH, merge through applySystemMetricsDisplay, preserve siblings, persist in existing user JSON and map boot and SSR state. Off releases passive interest. Background jobs retains Resources for explicit inspection.

The user setting `system_metrics_display.labels` holds the CPU, memory and disk labels; absence means C, M and D. Place one accessible button beside BackgroundWorkChip independent of job count. Render muted CPU then ring and RAM then ring without border. Normalize by effective cores and memory capacity. Show absolute values for unknown denominators. Display totals include the agent. For automatic visibility measure only verified workload bytes excluding the agent, launch wrappers and adapter chain. Within proven ownership, reuse matchingMCPProcessIDs and processAndDescendantIDs in process/probe/groups.go on the shared inventory. Exclude exact configured MCP roots and their descendants from the memory trigger only. Treat uncertain roots and their descendants as unknown overhead for that trigger and mark classification partial until resolved. Never infer ownership or a confirmed MCP label from ambiguity. Preserve every owned process in displayed totals and CPU and disk triggers, including busy MCP servers. Unknown overhead stays out of the memory trigger. Show for 0.1 core, 1 MiB/s combined disk activity or 5% effective RAM in workloads (1 GiB if unknown). Sustained pressure lowers the memory trigger to the smaller of that threshold and 256 MiB. Pressure alone cannot reveal an idle agent. Hide after ten continuous seconds below half all applicable thresholds. Never use missing as zero. Keep keyboard focus during inspection. Always displays waiting or unavailable labels. Off and quiet states leave no gap.

## Inspection

Reuse StatusSurfaceMetrics, selectStatusMetrics and useSystemMetricsSubscription for existing display surfaces. Preserve source, density, order and compact remote cloud without executor text. Hover and focus show available trends, freshness and capacities. Touch opens the sheet. Use an explicit action to enter the manager.

Use one native dialog with compact tabs, stable identity selection and sortable headers. Status opens Tasks and composer or Resources opens Processes. Choose a session for mixed executors. Show Executor in Tasks only as row context. Avoid summing percentages across machines. Performance follows the selected source. Show task shares only where scope is proven and already available. Do not keep a second summary subscription. Use fixed tabs, one scroll body and stacked phone rows. Restore focus, honor reduced motion and provide text alternatives.

Register configurable native Mod+Shift+Escape using the existing shortcut constants and overrides. Effective core reservations win in use-plugin-shortcuts. On collision invoke native once, show the plugin conflict and preserve stored overrides. Distinct plugin remaps remain available. Moving or clearing the native combination frees the old combination. Do not add a competing native plugin chip, rewrite user bindings or disable the legacy plugin.
