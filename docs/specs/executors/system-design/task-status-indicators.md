---
status: current
system: executors
requirements:
  - REQ-EXECUTORS-TASK-STATUS-001
---

# Task executor status indicators

## Boundaries and mapping

REQ-EXECUTORS-TASK-STATUS-001 maps to the shared resource lifecycle (AC .1/.2),
responsive disclosure (AC .3/.4), SSH startup and recovery (AC .5/.6), Remote
Docker container state (AC .7), and reads skipped before the connection opens
(AC .8). The existing
Kubernetes foundation retains API authorization and resource ownership.

## Shared resource lifecycle

Extend `apps/web/hooks/domains/session/remote-executor-status-resource.ts` and
`use-remote-executor-status.ts`. Keep the scope tuple of executor type, executor
ID, task ID and session ID, stable snapshots, in-flight deduplication, 90-second
reuse of confirmed results, and bounded eviction of unused entries.

The resource owns one refresh timer per actively subscribed valid scope, not one
per mounted icon. Start an eager read on subscription through the hook. Schedule
subsequent reads 90 seconds after settlement, except during bounded SSH recovery
below. An explicit disclosure refresh joins a pending request or starts a new
one and resets the schedule after settlement. Do not create overlapping reads.
On last unsubscribe cancel the timer. Late settlement may update its old cache
entry but must not resurrect polling. Hidden documents pause scheduled reads;
visibility restoration loads expired active scopes and reschedules fresh ones.
Manage the visibility listener only while active consumers exist. No new timer
for the authoritative external-status path or an invalid scope.

Retain `getKubernetesTaskSession` for Kubernetes and `task.session.status` for
other remote executors. A disconnected WebSocket is unavailable transport: skip
the read and publish sanitized unavailable status immediately.
No backend schema or persistence change is required.

### Reads skipped before the connection opens

A page can render its indicators before the WebSocket opens (AC .8). A client in
the `connecting` state has not failed: skip the read, keep any known facts and
mark the snapshot as loading.

The resource remembers each skipped scope that has a consumer, never a request.
Removing the last consumer forgets the scope, and forgetting the last scope
cancels the status observation. Skipped entries stay subject to the bounded
eviction of unused entries. On the next client
status other than `connecting`, it makes those scopes due at once through the
existing scheduler. `connected` starts the read. Any other status takes the
unavailable path above and remembers the scope again. The scheduler defers
hidden documents, so one opened connection causes at most one read per visible
scope. The 90-second schedule remains as a
fallback. Kubernetes reads use HTTP and are never skipped.

`lib/ws/connection.ts` owns the one-shot status observation and follows a
replaced client. The scheduled SSH retry budget is not replenished.

## SSH startup and recovery

`task.session.status` can return a session before the orchestrator has an
executor record for `applyRemoteRuntimeStatus`. The session field `state` and
`is_agent_running` describe the agent. Only the SSH runtime reports
`remote_state`, `remote_checked_at` and any `remote_status_error`.

For SSH, treat a `CREATED`, `STARTING` or `RUNNING` reply without those three
facts as pending while waiting for the first check. A shutdown or terminal
session ends startup retries. An explicit result or error takes precedence, including
`disconnected` and `agentctl-down`. Never derive a healthy executor from an
active agent. Keep incomplete replies out of the 90-second success cache.

Use the existing per-scope scheduler in `remote-executor-status-refresh.ts`.
Allow up to three follow-up reads at 1.5-second intervals after incomplete
replies, measured from settlement. A typed WebSocket timeout permits one
short retry if the budget allows. A second consecutive timeout ends short
retries. Other request failures and offline transport use the
normal schedule. A confirmed check resets the budget. Repeated incomplete
replies, new listeners and manual refreshes cannot replenish it. After
exhaustion use the normal schedule. Preserve the existing visibility rules.
The resource owns the request. Removing one listener leaves other listeners
and their retry intact. Removing the last listener cancels future reads.
Only the current request for that scope can schedule its next read.

Keep browser read failures distinct from backend errors in the live snapshot.
Use a neutral SSH glyph and localized loading text during startup. Show
`task:unknown` after exhaustion or a failed read. For read failures include
the existing sanitized error row and omit any client-generated check time.
Do not pass a client failure through the confirmed executor failure styling.
Treat a session lookup `error` in a successful response as a failed read.
Keep the error visible while another read is in flight. Replace the snapshot
when the next result arrives. A checked negative state such as
`disconnected` must never get the green glyph solely because its timestamp
is recent. Keep invalid scopes and externally supplied status on their
existing paths.

## Remote Docker container state

`RemoteDockerExecutor` implements the optional `RemoteStatusProvider`
capability. `GetRemoteStatus` reads the tracked session and target in one
critical section, releases the lock, then inspects the container through the
session's existing Docker client. It never dials SSH. The lifecycle poller
supplies the timeout and turns a returned error into a status error.

| Evidence | Result |
| --- | --- |
| Session present, inspect succeeds | Docker state and container name |
| Session present, container not found | `missing` |
| Session present, other inspect failure | Returned error |
| Session dropped, target retained | `disconnected` with an error |
| Neither tracked, or no container ID | No status |

The transport watchdog drops a lost session and keeps its target, while a stop
removes both. The retained target therefore separates a lost connection from
a container this backend never attached to.

The inspect runs outside the lock, so the background poll and an on-demand read
can overlap. The provider discards a success or an error when the instance no
longer holds the session it inspected. The manager numbers each observation
when it starts and never publishes one older than the cached result. Clearing a
session also rejects every observation that started before the clear. A running
result is checked again at publication, so a connection that ended after the
inspect cannot make it current.

In `getCloudState`, a Remote Docker state other than `running` maps to the
neutral glyph even when its check time is recent. A status error keeps the
error glyph. The tooltip and drawer show the reported state unchanged.

## Responsive disclosure

`RemoteCloudTooltip` retains the existing summary and `useTaskIconTooltipState`.
`StatusTrigger` must forward the DOM ref and all primitive-injected DOM props to
its span, preserving composed event handlers, aria attributes and positioning
attributes. Use the repository React version's supported ref pattern. Test the
real `@kandev/ui` Tooltip and Drawer rather than replacing them with fragments.
Keep Escape dismissal and hover/focus behavior consistent with task PR indicators.

Desktop retains the small glyph and bounded anchored summary. On coarse pointers,
`useTouchDrawer` selects the existing short, temporary bottom disclosure. The
nearest layout exemplar is `components/kanban/mobile-menu-sheet.tsx`: fixed header,
scrolling body, inset shape and safe-area clearance. Reuse shared facts and loading
state. Keep the compact visible glyph, but ensure its touch hit area does not
intercept adjacent task controls. The drawer owns vertical scrolling, uses dynamic
viewport bounds and restores focus; no document horizontal overflow is allowed.

## Failure and recovery

Retain old facts during refresh, publish sanitized read failures, and recover on
the next scheduled or explicit read. Unknown status must not imply ready. Existing
credential authorization and sanitization are unchanged. Do not log provider
credentials or raw errors. No new telemetry or persistence is needed.

## Verification

Use fake-clock resource tests for scheduling, duplicate consumers, hidden/visible
transitions, failure recovery, transport absence, unmount and late settlement.
Use actual primitive integration tests for DOM trigger linkage and focus/Escape.
Desktop and mobile Kubernetes E2E prove no-hover updates and real visible details.
Cover shared SSH startup reads, timeout recovery, exhausted retries, and a
confirmed disconnect with an active agent. Hold the tooltip or drawer open
across startup and compare its contents with the exact session's runtime check.
