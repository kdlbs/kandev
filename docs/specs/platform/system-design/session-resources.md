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

Platform extends [selected execution metrics](remote-session-metrics.md) under [background collection](../../../decisions/2026-12-30-resource-history-cache.md). Keep [machine sampling](../../../decisions/0017-resource-metrics-sampling.md) and [status identity](../../../decisions/2026-12-18-selected-task-system-metrics.md) distinct from diagnostics. Never publish process data in system.metrics.updated or reuse the workload token and cost API.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| REQ-PLATFORM-RESOURCES-001 | Ownership, delivery and demand |
| REQ-PLATFORM-RESOURCES-002 | History |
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

Use authenticated WebSocket subscribe, replace and release with a connection generation, mode and at most 500 session IDs. The handler authorizes each ID before any lookup or read. authorizeAction in dispatch_scope.go inspects singular IDs only. Reject the entire mixed or malformed batch generically, invalidate previous interest and send no membership information. `detail_session_ids` is an optional subset of `session_ids` whose frames include process rows and masked command lines; sessions outside it receive totals only. Re-resolve task, session and live execution server-side, with a maximum of four concurrent reads. Never accept arbitrary PIDs. Send separate latest-only frames per session via sendBytesAuthorized and sessionAuthorizer. Validate generation, access and execution at send time. Extend pruneUnauthorizedSubscriptions to remove leases and queued frames on revocation.

Tasks obtains a fresh page of accessible running sessions from the backend using the viewer’s authorized task list and live session projection. This list read acquires no process leases. If a valid page replacement gets a generic access denial (including a deleted session), clear rejected rows and selection, invalidate that generation and refresh the authorized page once. Retry only the refreshed IDs with a new generation. Keep the retry budget tied to the original page request, not the generation. Never probe individual IDs. An empty page shows the empty state without subscribing. On refresh failure or second denial show a localized error and Retry. Explicit retry starts a new request. Close, page change, tab switch, loss of visibility or disconnect cancels recovery. Ignore stale refresh results and delayed frames. Malformed requests do not retry.

Return generation, task/session/execution IDs, observed time, interval, coverage, reason, memory_basis, totals, non-agent bytes and optional scoped pressure and capacity. Detail includes opaque process and parent keys, safe labels, verified work/run references, PID, elapsed time and metrics. No raw arguments, environments or remote errors. Detail rows may carry the masked command line, with its masked program and arguments split for display. Count active leases, latency, missed ticks and unavailable reasons without personal labels.

### Collection rates

One scheduler in internal/system/metrics owns all reads. The background rate is the Resource Metrics frequency (default 5 s, 1 to 300 s). It collects the host and each running session with a live execution that some user with access wants collected, asks for totals only, and never starts an executor. One pass shares a process table per agentctl process, runs at most four concurrent reads and skips a source whose previous read has not returned. A slow or unreachable executor cannot hold up others.

Viewer demand raises the rate to 2 s, or the background rate if that is faster, for the named sources only. Demand is leased, replaced by generation, bounded by heartbeat expiry and released on close, hidden tab or disconnect. The last release returns the source to the background rate.

| Visible state | Rate |
| --- | --- |
| Nothing open, or no browser connected | Background for the host and for sessions a user with access collects |
| Focused task, setting off | Background for that task's running sessions |
| Meters shown for the focused session | Background |
| Meters hovered, focused or details open | Fast for that session, with commands while details are open |
| Machine readings hovered, focused or open | Fast for that machine |
| Task Manager Tasks | Fast for the visible page |
| Task Manager Processes or Performance | Fast for the one selection |

Frames still go only to authorized viewers of a session. Background collection feeds history and publishes to current subscribers. The meters' activity rule uses these frames, so activity appears within one background interval. Keep the status settings and collect_execution behavior unchanged for remote machine readings.

The user setting `system_metrics_display.collect_all_sessions` defaults to true; absence means true. Persist and validate it with the other display preferences and apply changes without restart. The scheduler takes the union over users of the running sessions they can access with the setting on. A user with it off adds demand for the running sessions of the focused task, released when focus moves or the tab hides, unless their session display is Off. Frames and history stay authorized per viewer. Retained entries stay until they expire.

Data expires after two advertised intervals. Require fresh matching samples on reconnect.

## History

The backend is the source of retained history and holds it only in memory. [Retention decision](../../../decisions/2026-12-30-resource-history-cache.md).

A recorder in internal/system/metrics receives host, execution and session readings where they are already produced. It is fed by the collection scheduler. Each source holds a ring of 180 slots of 5 s: a time offset and four float32 values, keeping the highest reading of a slot. Keep the host plus 100 least recently used sources, under 400 KiB of sample data.

The cache is an in-process LRU with no database table and no file. Entries older than 15 minutes are dropped on read and when a source is added. Deleting a session evicts its entries. A restart starts empty.

The reply that adds interest (`system.metrics.subscribe` for the host, `system.resources.replace` for newly authorized sessions) carries the source's history once. Its interval is the widest expected spacing: the slowest sampling interval in the window, and at least one 5 s slot, so a faster rate while inspecting does not turn earlier samples into gaps. When merging, the browser keeps the gaps already decided between stored readings. Session history passes the same authorization as live frames. The browser seeds its typed arrays before live samples, drops duplicates by time and keeps gaps. Each source keeps 900 points, plus 120 detail points in total.

The browser keeps session history for exactly the sessions in its current resource demand, with no separate count limit. When a session leaves the demand, the browser drops its history; the reply that adds it again restores the retained window. Releasing and taking the same session within one demand update drops nothing. A disconnect alone drops nothing. The first live reading of a new execution drops that session's earlier executions. Machine readings of executions keep their own ten-source LRU, so they never displace session history.

A sample time that is zero or missing falls back to the snapshot time. Host sources carry a real observation time.

## Composer

Add session_visibility (active, always, off) to SystemMetricsDisplaySettings. Default absence to active. Validate PATCH, merge through applySystemMetricsDisplay, preserve siblings, persist in existing user JSON and map boot and SSR state. Off hides the meters. Background jobs retains Resources for explicit inspection.

The user setting `system_metrics_display.labels` holds the CPU, memory and disk letters; absence means C, M and D. `indicator` (`labels`, `icons`, `none`; default `labels`), `rings` (default true) and `values` (default true) replace `simplified`: a stored `simplified: true` without them reads as `icons`, no rings and values on, and the host marker stays hidden for it. Persist and validate `values` through the user model, DTO patch, service migration, boot mapper and SSR parsing; omitted means on. `values: false` hides percentages only where a ring is drawn in session meters, the top bar, status bar and phone Status drawer. Readings without a ring (no capacity, temperature, system load) keep their numbers, `aria-label` keeps the value, and hidden percentages expose the metric name and value through `title` or the existing tooltip without opening details. `session_details_trigger` (`click`, `hover`; default `click`) controls the composer control. `hover` opens after 300 ms and also on click, reusing useHoverPopover; touch always uses the drawer.

Appearance derives the selected preset from saved `indicator`, `rings` and `values`: Minimal (`none`, rings on, values off), Standard (`labels`, rings on, values on), Numbers (`icons`, rings off, values on), otherwise Custom. Selecting Custom without changing values keeps its controls expanded through local UI state; selecting a preset changes only those three fields and preserves custom letters. Custom shows Ring and Percentage checkboxes with at least one kept on, a Letters/Icons/Nothing choice and CPU/Memory/Disk letter inputs only for Letters. How meters look renders live samples from the meter primitives on each row and removes the separate preview block. Behaviour holds Show session meters (Always/When busy/Never), Open details on hover with help covering session details and machine readings, and Show this computer's usage. Advanced is expanded by default and collapsible, with Measure all running sessions for the user and an instance-wide group for What to measure, Measure every, Disk path and Measure remote environments. Controls use SettingsRow so they keep the group's padding. Place one accessible button beside BackgroundWorkChip independent of job count. Render muted CPU then ring and RAM then ring without border. Normalize by effective cores and memory capacity. Show absolute values for unknown denominators. Display totals include the agent. For automatic visibility measure only verified workload bytes excluding the agent, launch wrappers and adapter chain. Within proven ownership, reuse matchingMCPProcessIDs and processAndDescendantIDs in process/probe/groups.go on the shared inventory. Exclude exact configured MCP roots and their descendants from the memory trigger only. Treat uncertain roots and their descendants as unknown overhead for that trigger and mark classification partial until resolved. Never infer ownership or a confirmed MCP label from ambiguity. Preserve every owned process in displayed totals and CPU and disk triggers, including busy MCP servers. Unknown overhead stays out of the memory trigger. Show for 0.1 core, 1 MiB/s combined disk activity or 5% effective RAM in workloads (1 GiB if unknown). Sustained pressure lowers the memory trigger to the smaller of that threshold and 256 MiB. Pressure alone cannot reveal an idle agent. Hide after ten continuous seconds below half all applicable thresholds. Never use missing as zero. Keep keyboard focus during inspection. Always displays waiting or unavailable labels. Off and quiet states leave no gap.

## Inspection

The popover and the Processes tree share one frontend formatter for command lines. It works on the masked command that agentctl returns. The program is the file name of the first token, with the process name as the fallback when there is no command line. The process name alone can be a thread or a rewritten title. Path shortening changes displayed text only; titles and the Tasks search keep the command as received. Splitting is on whitespace, so an executable path that contains spaces shows its parts as arguments.

The Processes tree sorts siblings by subtree CPU and memory totals, counting each process once, including when parent links form a cycle. The popover list stays flat and ranks each process by its own usage.

Reuse StatusSurfaceMetrics, selectStatusMetrics and useSystemMetricsSubscription for existing display surfaces. Preserve source, density, order and compact remote cloud without executor text. Hover and focus show available trends, freshness and capacities. Touch opens the sheet. Use an explicit action to enter the manager. With `session_details_trigger` set to `hover`, machine readings open the popover on hover, while mouse click or keyboard activation closes the popover and opens the Task Manager Tasks view for the active session; touch keeps toggling the popover and closing the manager returns focus to the trigger without reopening the popover. Opening the manager clears any pending hover timer so the popover never flashes behind the dialog. With `session_details_trigger` set to `click`, pointer hover does not open the machine popover; click or keyboard opens it and the existing toggle behavior stays unchanged.

Use one native dialog with compact tabs, stable identity selection, sortable headers and a search button that reveals a filter field. Status opens Tasks and composer or Resources opens Processes. Keep Tasks, its search and its machine footer unchanged. For Processes and Performance, place a searchable Popover plus Command session picker at the right of the tab row, showing task title, executor label and session name, plus CPU cores and RAM when known, with no empty option; keep it keyboard accessible, close only the picker on Escape, and render it full width under the tabs with 44-pixel targets on phones. Show Executor in Tasks only as row context. Avoid summing percentages across machines. Processes keeps tree indentation, shows the program name first with dimmed arguments and the full command in the title, hides the Output column when no row has output, and uses a selected-session footer with process count, CPU of capacity, RAM of limit and Open task. Performance follows the selected source, places one segmented 1/5/15 minute range control left of the picker, removes the repeated task title header, and renders full-width stacked CPU, RAM and Disk cards with known limits, gridlines, N min ago and now labels, and read and write rates inside the Disk card; the three cards fit the dialog at 1440x900 without scrolling. Show task shares only where scope is proven and already available. Do not keep a second summary subscription. Use fixed tabs, one scroll body and stacked phone rows. Restore focus, honor reduced motion and provide text alternatives.

Register configurable native Mod+Shift+Escape using the existing shortcut constants and overrides. Effective core reservations win in use-plugin-shortcuts. On collision invoke native once, show the plugin conflict and preserve stored overrides. Distinct plugin remaps remain available. Moving or clearing the native combination frees the old combination. Do not add a competing native plugin chip, rewrite user bindings or disable the legacy plugin.
