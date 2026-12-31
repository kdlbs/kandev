---
status: current
system: platform
requirements:
  - REQ-PLATFORM-IDLE-LIVE-UPDATES-001
  - REQ-PLATFORM-IDLE-LIVE-UPDATES-002
  - REQ-PLATFORM-IDLE-LIVE-UPDATES-003
  - REQ-PLATFORM-IDLE-LIVE-UPDATES-004
  - REQ-PLATFORM-IDLE-LIVE-UPDATES-005
  - REQ-PLATFORM-IDLE-LIVE-UPDATES-006
created: 2026-12-30
owners:
  - kandev
---

# Idle Live Updates System Design

## Purpose and boundaries

One rule applies to every surface in this design, except the retained exceptions below:

1. An event starts a refresh.
2. A timer runs only while work is active or the last read failed, and only in a visible document.
3. A reconnect or a return to the foreground causes one recovery read.

Two retained exceptions do not follow rule 2. PR sync failure retries run without a
visibility guard or foreground listener, and system-job polling continues while the
document is hidden. Each keeps its own bounded retry or poll interval.

HTTP stays the source of truth. Events carry identifiers and tell the client to
read again. No snapshot-on-subscribe protocol or revision number is needed: the
gateway closes a connection that loses a semantic notification
([ADR](../../../decisions/2026-12-10-close-websocket-on-semantic-notification-loss.md)),
so loss always leads to a reconnect and its recovery read.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-PLATFORM-IDLE-LIVE-UPDATES-001` | [Refresh hooks](#refresh-hooks), [Navigation data owner](#navigation-data-owner) |
| `REQ-PLATFORM-IDLE-LIVE-UPDATES-002` | [Retained data](#retained-data) |
| `REQ-PLATFORM-IDLE-LIVE-UPDATES-003` | [Automation events](#automation-events), [Runs that follow their task](#runs-that-follow-their-task) |
| `REQ-PLATFORM-IDLE-LIVE-UPDATES-004` | [System jobs](#system-jobs), [Maintenance progress](#maintenance-progress) |
| `REQ-PLATFORM-IDLE-LIVE-UPDATES-005` | [Task page](#task-page), [Environment recheck](#environment-recheck) |
| `REQ-PLATFORM-IDLE-LIVE-UPDATES-006` | [Pull request discovery](#pull-request-discovery) |

## Refresh hooks

- `useLiveRefresh(active, refresh)` skips a tick while `document.visibilityState` is `"hidden"`. All its consumers get this rule.
- `useForegroundRefresh` is unchanged and supplies the read on return.
- A new `useReconnectRefresh(refresh, enabled)` reads `connection.status`. It calls `refresh` when the status becomes `connected` after the hook saw it not connected. A mount that already sees `connected` does not call it, because mounting reads. A mount made before the first connection calls it on that connection, because events published before the socket opened are not replayed.

## Navigation data owner

`useSidebarLayoutNavigation` is the one owner for a navigation surface. It
already loads automation definitions through `useSidebarShortcutCatalog` and
summaries through `useShortcutActivity`. It exposes definitions, summaries,
errors, and `refresh`. `AutomationsSection` and `MobileAutomationsSection` take
these as props and stop calling `useWorkspaceAutomations` and
`useAutomationSummaries`. Summaries load when the automations node is visible or
an automation is pinned, as they do today.

The run list and detail pages keep their own hooks because they are separate
routes. No global cache is added.

Canvases already have pushed lifecycle events through `useCanvasLifecycleRevision`.
`useSidebarCanvases` drops its interval and adds the reconnect read. It keeps the
timer only after a failed read.

## Retained data

`useSidebarCanvases`, `useWorkspaceAutomations`, and `useAutomationSummaries`
keep the last successful rows for the same workspace while a read is pending or
after it fails. `loading` is true only until the first read for that workspace
settles. Existing request ordering and workspace masking stay.

`useShortcutActivity` reports unknown for a first load or an error, not for a
background refresh. This keeps the rule that a failed read never claims idle
activity.

## Automation events

`automation.Service` publishes `events.AutomationChanged` (`automation.changed`)
with `workspace_id` and `automation_id` after a committed change:

| Source | Changes |
| --- | --- |
| Automation service | Create, update, enable, disable, delete, including deletes by workspace |
| Trigger service methods | Add, update, delete |
| Managed schedules | Create, update, enable or disable, delete |
| Agent profile removal | Automations disabled by `DisableByAgentProfile` |
| Run cleanup | `DeleteRun`, `DeleteAllRuns` |

The workspace is resolved before a delete. A publish error is logged and never
fails the write. `last_triggered_at` updates do not publish, because
`automation.run.created` already covers a started run. The gateway forwards the
two fields with `BroadcastToWorkspaceOrDrop`, next to
`subscribeAutomationRunCreated`.

The web handler ignores other workspaces and emits on a module channel like
`lib/automation-run-recorded.ts`. Consumers share its 300 ms trailing debounce.
Definitions and summaries both refresh.

The single-automation reads return `NOT_FOUND` for a missing automation. The detail
page treats that code as final: it drops the loaded data and stops its timer. Every
other failure is retried.

Other run status changes are not pushed. About 50 statements write
`automation_runs`, and run state also depends on task state. Instead, the timer
runs while a summary has `open_runs > 0`, has pending retries, or the last read
failed. `automation.run.created` starts it from idle.

### Runs that follow their task

A `task_created` run is open while its task exists, is not archived, and has a
primary session that is not cancelled. A change to one of these facts can reopen
or close a run without a write to `automation_runs`.

An automation-owned subscriber handles three bus events:

| Event | When it checks |
| --- | --- |
| `task_session.state_changed` | The old or new state is `CANCELLED` |
| `task.updated` | Always, because archive, restore, and primary-session changes use it |
| `task.deleted` | Always |

A check reads the task's `task_created` runs by `task_id` and their open state,
which uses the shared open-run predicate. It publishes `automation.changed` for
each affected automation only when the open state differs from the last observed
state. The last state is kept in a bounded in-memory map. An unknown last state
publishes once, which costs one harmless refresh after a restart. Tasks without
an automation run cost one indexed read and publish nothing. The subscriber
never writes and never starts a run.

## System jobs

`useSystemJob` reads once when it starts to track a job and once after each
reconnect. While the job is not terminal, it reads every 5 seconds when connected
and every 800 ms when not connected. `system.job.update` normally ends it first.

`upsertSystemJob` ignores a non-terminal update for a job that is already
terminal. Without this guard, a slow HTTP response could undo a pushed result,
and the slower timer would leave that error on screen for longer.

## Maintenance progress

This part extends the progress registry and `useMaintenanceProgress` from pull
request #6476. `Registry` gets an optional change callback. It fires when
`Start` begins a run and when `Finish` ends one, outside the registry mutex.
`Report` and `Wait` do not fire it.

`system.Provide` publishes `events.SystemDatabaseMaintenanceUpdated`
(`system.database.maintenance.updated`) with an empty payload. It is install-wide
and uses the existing `SystemEventBroadcaster`. The endpoint keeps its own access
rules.

The event invalidates the maintenance query. The query polls every 5 seconds
while an operation is not `idle` or after an error, and not at all when every
operation is `idle`. A run younger than 30 seconds reports `checking`, which is
not `idle`. Polling therefore starts at the start event, and a run that passes the
threshold is seen within 5 seconds. A reconnect also invalidates the query.

## Task page

`useRunningMessageBackfill` keeps its first read after 1.2 seconds and changes its
interval from 5 to 30 seconds. An open chat applies the revisioned
`session.conversation.changed` stream and ignores `session.message.updated`, so a
discarded replaceable frame cannot make it stale. The gateway checks the revision of
each subscribed session every 5 seconds, and a gap starts one recovery read
([design](../../plugins/system-design/conversation-source-reconciliation.md)). The
30-second read is only the bound for a failure of that recovery.

When a periodic read adds a message or replaces a stale one, the client writes one
debug diagnostic through `createDebugLogger`. It has the session ID, the number of
added and replaced messages, and no content. This gives evidence for a later
decision to remove the read.

`environment-live-resource.ts` changes its background interval from 7 to 30
seconds. Its timer skips hidden documents, and it reads mounted entries when the
document becomes visible. The active interval stays 3 seconds.

`useExecutorEnvironmentAvailability` always requests the active interval today,
so every open chat reads the environment every 3 seconds. It will request it only
while the resolved status is starting or unavailable, so the composer still
recovers quickly. A running, neutral, or absent environment uses the background
interval. `useTaskEnvironment` keeps its rule: active while its popover is open or
the environment is preparing.

`session-state-reconciler.ts` replaces the fixed 750 ms delay with a delay that
doubles from 750 ms. Reads happen at about 0, 0.75, 2.25, 5.25, 11.25, and 23.25
seconds. The 30-second window, ETag handling, and reset for a new connection
generation stay.

### Environment recheck

`environmentLiveResource.refresh` runs once when `session.agentctl_error` arrives
for the open session and once when the composer submits a prompt. It joins a read
that is already active. Submission does not wait for it. An environment that stops
while no agent stream is connected is found by the submit read or the 30-second
read.

## Pull request discovery

`task-pr-sync-resource.ts` starts its retry schedule only after a failed request.
A successful response, empty or not, ends the schedule. The first read on open, the
read on reconnect, and the manual refresh stay.

The server poller searches for a missing pull request as often as once a minute for
an active task. Each association publishes `github.task_pr.updated`, which the web
handler writes to the store. The passive client reads could not search more often,
because the server applies the same watch schedule to them. A pull request that
opens just before the chat can therefore appear up to one poll interval later.

## Failure and recovery

| Situation | Behavior |
| --- | --- |
| Connection lost | Events stop. The reconnect read repairs each mounted resource. |
| Refresh fails while connected | Lists stay. The visible timer retries every ten seconds until success. |
| Event publish fails | The write succeeds. The next event, foreground return, or navigation repairs the view. |
| Chat change lost on an open connection | The 5-second revision check starts one recovery read. |
| Document hidden | Events still update state. Timers send nothing, except the retained exceptions under Purpose and boundaries. |

## Security

`automation.changed` carries two identifiers and fails closed without a
workspace. The maintenance event has no payload.

## Related documents

- [Requirements](../requirements/idle-live-updates.md)
- [Automation run-recorded events](../../office/system-design/automation-run-recorded-events.md)
- [Session refresh efficiency](../../ui/system-design/session-refresh-efficiency.md)
- [Implementation plan](../../../plans/idle-live-updates/plan.md)
