---
status: draft
system: office
requirements:
  - REQ-OFFICE-RUN-SETTLE-001
  - REQ-OFFICE-RUN-SETTLE-002
  - REQ-OFFICE-RUN-SETTLE-003
---

# Office Run Settlement Integrity System Design

## Purpose and boundaries

Office owns run settlement: when a claimed run finishes, fails, or escalates.
The orchestrator owns session states and workspace inheritance; Office reads
them through the `task_session.state_changed` event and the session row. Dynamic
routing owns its failover decision; this design only waits for its outcome.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-OFFICE-RUN-SETTLE-001` | [Parked-session settlement](#parked-session-settlement) |
| `REQ-OFFICE-RUN-SETTLE-002` | [Inheritance resolution](#inheritance-resolution) |
| `REQ-OFFICE-RUN-SETTLE-003` | [Session verdict guard](#session-verdict-guard) |

## Components and responsibilities

- `office/service/run_session_park_settlement.go` subscribes to
  `task_session.state_changed` and the internal `office.turn_settled` event,
  resolves deferred failures, and settles the matching launched-session run.
- The Office task-starter adapter binds the prepared task session to its run
  before the orchestrator delivers the first prompt. Direct and routed task
  launches use the same callback.
- `office/service/event_subscribers.go` shares one completion body
  (`completeClaimedTaskRun`) between lifecycle completion events and park
  settlement, and one failure body (`failClaimedTaskRun`) between immediate and
  deferred failures.
- `office/service/agent_error_session_verdict.go` holds the always-on Office
  verdict guard and startup reconciliation; it is subscribed only by Office
  startup (not the disabled-Office global scheduler). Deferred and superseded
  marker writes serialize through one lock, and a pending entry records whether
  its durable deferred marker has been persisted.
- `office/service/retry.go` classifies launch failures for retry or escalation.
- `orchestrator/handoff_inheritance.go` resolves the inherited environment.

## Data and contracts

- Park settlement reads `task_id`, `session_id`, `old_state`, `new_state`,
  `error_message`, `agent_profile_id`, and the committed `updated_at` from
  `task_session.state_changed`.
- A prepared task session is written to `runs.session_id` before its first
  prompt. Park settlement finds the claimed run by task and session. The
  session's execution profile can differ from the Office agent profile after a
  workflow-step or provider-route override, so it is not used to select the run.
- The run must already be claimed when the park was recorded
  (`runs.claimed_at` is not after the park's `updated_at`). A run claimed after
  the park belongs to the next turn on the reused session and must not be
  finished by the previous turn's park.
- Failed terminal events use their retained causing-run identity. A legacy
  task-and-agent lookup is accepted only when its session also matches the
  claimed run.
- The guard reads `task_sessions.state` and `task_sessions.error_message`
  through `GetTaskSessionState`.
- The run-event log records `agent_error.deferred` when a failure is parked
  and `agent_error.superseded` when it is discarded as a predecessor. Startup
  reconciliation and late session-state events use this durable marker to
  distinguish a genuine pending failure from unrelated terminal session
  activity.
- The retired `features.officeAgentErrorSessionVerdict` identity stays in the
  runtime registry's appendix of retired identities; no config field or profile
  value remains.
- Office teardown and session launch/resume/stop serialize on the executor's
  per-session lock (`Executor.WithSessionOwnership`).

## Control flow

### Parked-session settlement

A successful turn on the per-launch session model publishes
`RUNNING -> WAITING_FOR_INPUT` with an empty error. The task starter binds the
prepared session to the claimed run before delivering the first prompt. Office
then finds the claimed run by that session and runs the AgentCompleted
completion body: finish, routing success, output summary, checkout release, and
runtime stamp. Office task sessions park at `IDLE` and keep their teardown path.

The canonical `IsFromOffice` projection separates Office from per-launch
settlement. A user-owned Routine workflow remains outside Office and settles at
the early park. A system-owned built-in Routine workflow in the same workspace
as the configured Office workflow is Office-owned and keeps its teardown path.
An Office park retains its claim while the existing process can still be alive,
so a queued comment cannot claim a successor and configure that same process
before teardown.

The orchestrator publishes `office.turn_settled` only after a successful stop
or a completion-owned no-stop path (cancelled, no execution, or superseded
teardown). A failed stop publishes no success confirmation. The original
completion snapshot and, when available, the completing turn's start are kept
across teardown. The receiver rejects a claim newer than that start and a
failed current session. The existing park timestamp fence remains; a legacy
completion older than the current claim is also ignored. Normal AgentStopped
and explicit confirmation may both arrive: the existing atomic finish and
identity checks keep their side effects once-only.

AgentStopped on a session recorded FAILED follows the existing failure body,
so failed bootstrap cleanup cannot be labelled processed. It resolves the run
with the event's exact run identity when available. Legacy task-and-agent
fallback also requires the event session to match the run's bound session. A
delayed stop for a terminal predecessor therefore cannot fail a successor.
Automatic runtime state projection and its existing transactional task-state guard preserve a
COMPLETED task against late IN_PROGRESS or FAILED writes. Session failure
evidence and direct/manual task-state APIs are unchanged. This preserves the
[task and conversation separation](../../tasks/requirements/task-completion.md).

`handleOfficeTurnComplete` decides ownership and runs the IDLE flip and
`StopAgent` while holding the executor's per-session launch/stop lock, the same
lock `LaunchPreparedSession`, resume, and session stop take. A successor
relaunch therefore cannot start between the ownership read and the stop; if it
already owns the lock, the completion waits, then observes the successor and
returns without touching its execution. The guard skips both actions, and still
claims the completion, when the session is `STARTING`, is `RUNNING` while the
completion snapshot was not, holds an agent execution other than the snapshot's,
or is running a turn other than the one that just completed. A relaunch that
reuses the live execution keeps the execution id and can leave the session
`RUNNING`, so its new turn is the signal that the session moved on. The IDLE
flip remains a compare-and-set against the completion snapshot's state.

### Inheritance resolution

`resolveInheritedEnvironmentChecked` rejects an archived parent first, then
tries, in order: the parent's primary session environment; the one environment
all parent sessions hold when no primary exists; the parent-owned task
environment; the workspace group environment. Each candidate passes the existing
existence and owner check. Sessions bound to different environments yield no
session candidate. No valid candidate keeps the unsafe-reuse refusal.

When nothing resolves, the refusal is marked `ErrInheritedWorkspacePending`
(still wrapped with `ErrWorkspaceReuseUnsafe`) only if the parent is live and no
source names any environment: no parent session holds one, the parent owns
none, and the workspace group has none. Only confirmed permanent conditions,
such as an archived or missing parent, a dangling environment, a foreign owner,
or conflicting session environments, carry the permanent-refusal marker.
Database read failures and inconclusive ownership races fail the launch closed
but remain retryable. The same rule applies to environment and owner reads.

`HandleRunFailure` escalates only a marked permanent workspace refusal like a
launch-validation error: the run fails and `escalateFailure` records the
`agent.error` activity and queues the coordinator escalation. A pending
refusal keeps the existing backoff; on `retry_count = 0` it appends a warn
`workspace.inheritance_pending` run event and a `run.workspace_pending`
activity entry carrying the reason.

### Session verdict guard

`handleAgentFailed` keeps its run event, working-state clear, and post-start
fallback, then parks the failure keyed by session ID. A parked
entry has one taker: the state handler, the bounded re-check timer, a later
AgentCompleted for the same run, or the immediate path when the session already
records a verdict. Only the event's own run identity may consume an entry: a
completion without a run identity (legacy task-and-agent fallback) or one
naming another run leaves it parked. While an entry is parked, a completion
without a run identity is ignored entirely: the fallback cannot identify the
completing run, so the run it resolves is settled only by the session verdict.
`sync.Map.CompareAndDelete` decides the taker. A state event carries the
committed session timestamp. A `STARTING` event supersedes the failure only
when it was recorded after the failed lifecycle event; an older or un-timestamped
event cannot consume the pending failure.

| Session state | Verdict |
| --- | --- |
| `FAILED`, `CANCELLED`, errored `WAITING_FOR_INPUT` | failure: apply `failClaimedTaskRun` |
| `STARTING` recorded after the failure, clean `WAITING_FOR_INPUT`, `IDLE`, `COMPLETED` | superseded: discard |
| `STARTING` recorded before the failure, or without a timestamp | ignore event: keep pending |
| `CREATED`, `STARTING` or `RUNNING` read at failure time | pending: park |
session read error at failure time | pending: park and retry |
session missing at failure time | failure: apply `failClaimedTaskRun` |

### Restart reconciliation

The in-memory pending entry does not survive a restart. Office startup calls
`ReconcileAgentErrorSessionVerdicts` after registering subscribers and before
scheduling starts. It lists claimed runs, filters task-bound runs with a bound
session, then scans each run's events and acts only when the latest deferred/
superseded marker is `agent_error.deferred`. It verifies the current claimed
owner via `GetClaimedRunByTaskAndSession` and reads the persisted session state.
A terminal failure verdict settles through `failClaimedTaskRun` (conditional
`MarkRunFailed` before dispatch); a successor or live state keeps the claim; a
claim lookup read error or session read error parks the failure for bounded
retry. A late terminal failure state event with no in-memory entry acts only
when the current claimed run carries the durable deferred marker, and performs
the same persisted-state and ownership check before acting. Duplicate events
and the timeout race share `sync.Map.CompareAndDelete`, and the conditional
claim transition makes the replacement dispatch at-most-once.

## Failure and recovery

- A missing session at failure time applies the failure at once. A session
  read error at failure time is not a verdict: the run stays claimed and the
  failure is parked with a durable deferred marker for bounded retry.
- The re-check (default two minutes) applies only a recorded failure verdict; a
  live session keeps the run claimed for its current execution. A re-check
  read error is not a verdict: the parked failure and its run identity stay in
  place and a new bounded re-check is scheduled, so neither a failure nor a
  successor is inferred from an unreadable session. A claimed-run lookup error
  while consuming a parked failure also keeps the entry parked and reschedules.
- A deferred marker write failure keeps the entry parked and retries on the
  next bounded re-check. Marker writes share a lock and skip writing a deferred
  marker once another taker consumed the entry, so a superseded transition
  cannot be overtaken by a late deferred marker. Startup reconciliation only
  acts while the entry still owns its marker state.
- Across restart, startup reconciliation runs after the workflow engine
  dispatcher is wired and before scheduling workers start, so a restored
  permanent failure can dispatch its configured `on_agent_error` trigger. It
  settles a persisted terminal failure only for a genuinely pending marked run,
  a successor keeps the claim, and a claim or session read error stays pending
  for retry. A pending-marker read
  error returns from reconciliation so startup fails and retries on the next
  launch instead of abandoning the run. A terminal failure transition error
  returns from reconciliation so startup retries, and an in-process failure
  application error re-parks the pending entry for bounded retry. No duplicate
  dispatch occurs when reconciliation runs again or a late duplicate event
  arrives.

## Persistence

No schema change. Parked failures live in memory while a process runs; the
existing run-event log stores `agent_error.deferred` / `agent_error.superseded`
markers so restart reconciliation and late session events can identify genuine
pending failures before reading the persisted session and claimed run.

## Security

No new trust boundary. Events and rows are internal.

## Observability

- Park settlement logs `settling Office run after its launched session parked`.
- A park older than the claimed run logs
  `ignoring park event for a run claimed after it was recorded`.
- A skipped late teardown logs
  `office turn complete — session relaunched, skipping stale teardown`.
- The guard appends `agent_error.deferred` and `agent_error.superseded` run
  events and logs both transitions.
- Unsafe workspace reuse appears as the run's `error` event, the `agent.error`
  activity, and the coordinator escalation.

## Related decisions

- [Runtime settings overrides](../../../decisions/0018-runtime-settings-overrides.md)
