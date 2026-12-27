---
status: current
system: executors
requirements:
  - REQ-EXECUTORS-SESSION-ENV-RELOAD-001
  - REQ-EXECUTORS-SESSION-ENV-RELOAD-002
  - REQ-EXECUTORS-SESSION-ENV-RELOAD-003
  - REQ-EXECUTORS-SESSION-ENV-RELOAD-004
created: 2026-12-19
owners:
  - kandev
---

# Session environment reload design

## Boundary and requirement mapping

Reload restarts only the ACP agent process inside the session's existing agentctl instance. It
resolves the current environment under launch rules, restores the same provider conversation, and
writes the session's launch record. The task Environment panel's launch record, comparison, and
shared freshness state stay the only source of freshness. Reload adds:

- an eligibility projection on the existing `task.environment.pending` response;
- a `session.reload_environment` action with server-side admission;
- an environment-replacing, restore-only variant of the in-place agent restart;
- key removal in agentctl configure;
- a reload result event and the actions in the chat warning and Environment panel.

The [decision](../../../decisions/2026-12-19-reload-session-environment-in-place.md) records why
reload restarts in place instead of suspending the runtime.

| Criteria | Design section |
| --- | --- |
| AC-001.1 | [Key replacement](#key-replacement) |
| AC-001.2, AC-001.3, AC-001.5 | [In-place reload](#in-place-reload) |
| AC-001.4, AC-001.7, AC-001.8 | [Eligibility](#eligibility), [Admission](#admission) |
| AC-001.6 | [Applied record](#applied-record) |
| AC-001.9 | [Security and observability](#security-and-observability) |
| AC-002.1 to AC-002.4 | [Web presentation](#web-presentation) |
| AC-004.1 to AC-004.4 | [Keep the old values](#keep-the-old-values) |

## Verified current behavior

Verified on `main` at `1e7ccc199f`.

- `Manager.resolveStrictEnvironment` (`lifecycle/environment_resolution.go`) builds the candidate
  launch record through `newLaunchEnvironmentRecord` before it reads secret values. The record
  holds per-key salted digests with and without secret value revisions, the execution and
  environment IDs, and the launch's `ProviderPolicy` (`launchProviderPolicy`). Launch persists it
  through `persistLaunchEnvironmentRecord` only for the execution that wins registration.
  `PutSessionLaunchEnvironment` writes only while `executors_running` still names that execution.
- `shouldCaptureLaunchEnvironmentRecord` skips recovery and candidate launches. It captures a
  resume only on Local and Worktree, where a new agent process receives the resolved values;
  other runtimes can resume inside a retained container and capture nothing.
  `persistStartedLaunchEnvironmentRecord` carries the previous record when the resume reattached
  the retained process, and otherwise stores the new capture.
- `Manager.TaskEnvironmentPending` (`lifecycle/environment_conflicts.go`) compares the record with
  current definitions after `runtimeenv.SelectSources` applies the same provider policy. A
  different provider policy, a missing record, or a different execution yields `recorded=false`.
- `wsTaskEnvironmentPending` (`agent/handlers/task_environment_handlers.go`) answers
  `task.environment.pending` with `environment`, `recorded`, and keys. The web keeps one
  session-scoped result in `environmentFreshnessBySession`, owned by
  `lib/state/task-environment-freshness.ts`. `task-environment-refresh.ts` refreshes it on
  repository, profile, and `secret.changed` events, and the identity
  `[session, environment, agent_execution_id]` refreshes it on execution replacement and
  reconnection.
- `TaskEnvironmentChatNotice` (`components/task/chat/composer-status-notices.tsx`) shows a generic
  warning with **View environment**. `EnvironmentApplyNotice`
  (`components/task/environment/environment-apply-notice.tsx`) lists keys. Neither has an action.
- `Manager.restartAgentProcess` (`lifecycle/manager_interaction.go`) keeps the agentctl instance,
  stops only the agent process, and starts a new one with the old environment snapshot. It forces
  `session/new` through `initializeACPSessionForRestart`. `SessionManager.loadSession` restores a
  saved conversation, and its callers can fall back to `session/new` when load fails.
- `environmentForPreparedLaunch` (`lifecycle/manager_launch.go`) composes the agent environment
  from the runtime snapshot and the per-run overlay. agentctl merges a configure overlay onto
  `cfg.AgentEnv`, so an overlay cannot remove a key.
- `Manager.SuspendIdle` deletes the standalone instance, which ends terminals and workspace
  processes on Local and Worktree executors.
- `Service.ResetTaskEnvironment` claims the task cleanup barrier through
  `ClaimTaskEnvironmentReset`. `HasActiveTaskResourceCleanupJob` reports a held barrier.

## Eligibility

Lifecycle `Manager.EnvironmentReloadEligibility(ctx, sessionID)` returns `available` or one reason:

| Reason | Condition |
| --- | --- |
| `not_running` | No live task execution for the session |
| `passthrough` | The execution runs a passthrough terminal agent |
| `unsupported_executor` | The executor type is not `local` or `worktree` |
| `cannot_restore` | The agent does not declare `NativeSessionResume` and `SupportsRecovery()`, or the running agent did not negotiate `session/load` or `session/resume` |
| `mcp_applied` | The execution carries a provider MCP binding, a pending provider MCP operation, or closed provider MCP effects. Applying saved MCP packages in place moves agentctl to the provider replacement protocol, which refuses a plain agent restart for the rest of the execution. Restart agent, Reset environment, or session recovery starts a new execution that can reload again |

`wsTaskEnvironmentPending` adds `reload: {available, reason}` to its response, computed with the
same session request. The web therefore reads eligibility from the shared freshness result, and
no second query or in-memory freshness flag exists. When the reason calls for a reset
(`cannot_restore`, `passthrough`, `unsupported_executor`) but the session runs in an environment that
its own task does not own, the response returns `shared_environment` instead, because Reset
environment acts on the task's own environment. Eligibility does not include settled state;
the web disables the action while the session is busy, and admission rejects it.

## Admission

`Service.RequestEnvironmentReload(ctx, sessionID, executionID)` in the orchestrator runs
synchronously for the WebSocket action `session.reload_environment`, which carries `session_id`
and the `agent_execution_id` the client displayed. It authorizes through
`authorizeSessionControl`, the boundary `session.stop` uses, and derives task, environment, and
execution from server records.

1. A per-session in-flight guard admits one reload. A second request returns `in_progress`.
2. Under the session lifecycle lock and prompt admission, the request requires
   `WAITING_FOR_INPUT`, no context reset, no pending clarification or permission request, no
   queued message, and no agent background work. It ports `sessionHasAgentWork` from the earlier
   reload branch for the last three checks. Otherwise it returns `busy`.
3. It requires the client's `agent_execution_id` to match the current execution (`stale_view`),
   eligibility `available`, and a `TaskEnvironmentPending` result with `recorded=true` and at
   least one key (`not_pending`). A double click or a second tab after a completed reload
   therefore stops nothing.
4. It moves the session from `WAITING_FOR_INPUT` to `STARTING`, so no prompt is admitted between
   the check and the restart. It then reads `HasActiveTaskResourceCleanupJob` for the session's task
   and, for an inherited environment, for the task that owns it. While Reset
   environment or another task cleanup holds the barrier, it returns the session to
   `WAITING_FOR_INPUT` and fails with `reset_active`. Reset environment checks session activity
   again after it claims the barrier and cancels its claim when a session is `STARTING`. Each side
   writes before it reads, so a reload and a reset never both proceed.
5. It runs the in-place reload behind the context-reset fence and returns the session to
   `WAITING_FOR_INPUT`, after success and after failure alike, as a manual context reset does.

Sibling sessions are untouched: the request, the restart, the record, and the published result
are keyed by this session and execution.

## In-place reload

`Manager.ReloadAgentEnvironment(ctx, sessionID)` follows `RestartAgentProcess`. It admits the
executor prompt, holds the execution's lifecycle lock, and holds `acquireContextResetExclusive`,
so boot and session events from the restarted agent do not trigger workflow or prompt handling.

1. **Preflight.** Rebuild the launch request's definitions for the execution and resolve them with
   `resolveStrictEnvironment` under the execution's original launch policy. This yields the new
   values and a candidate record for the same execution and environment IDs. When the current
   provider policy differs from the execution's launch policy, the reload fails with
   `auth_changed`. The new snapshot is the old snapshot, minus keys the previous record held that
   selection no longer chooses, plus the resolved values. Values that the launch supplied outside
   user-manageable definitions, such as managed runtime and credential broker entries, are kept.
   Removed keys become the unset list. When the list is not empty, the agentctl instance must
   report `agent-unset-env-v1`; otherwise the reload fails with `agentctl_upgrade_required`. Any
   failure returns before anything stops.
2. **Apply snapshot.** Replace the execution's runtime environment and record the unset keys, so
   the configure overlay and new local terminals read the new map. The retained per-run overlay
   drops unset keys and takes new values of keys it holds. Both are restored if the agent never
   stopped.
3. **Restart.** Reuse `restartAgentProcess` with a restore option. It stops only the agent
   process, configures agentctl with the new overlay and `unset_env`, starts the agent, and sets
   up MCP. `initializeACPSessionForRestart` loads the saved ACP session ID through
   `SessionManager.loadSession` and never falls back to `session/new`. The reload succeeds only
   when load or resume returns success for that same session ID. Model, mode, and configuration
   options are reapplied, and the runtime row is upserted when the agent is ready.
4. **Record.** Persist the candidate record (see [Applied record](#applied-record)) and publish the
   result.

If the restart fails before the agent stops, the previous snapshot is restored and the result is
`restart_failed` with the agent still running. A restore failure after the stop keeps the saved
ACP session ID on the execution, leaves the record unchanged, and returns `restore_failed`, so a
later resume can still restore the conversation. The workspace is never deleted.

## Key replacement

agentctl accepts `unset_env` on the configure request and advertises `agent-unset-env-v1`. The
process manager removes those keys from the instance's accumulated environment before it merges
the overlay and remembers them until a later overlay binds them again. New terminal shells, the
agent shell, and workspace and piped processes filter remembered keys from the inherited host
environment. A removed key is therefore absent even when the backend host environment has the
same name. Local user terminals that the backend starts directly receive the recorded unset keys
as `StripEnv`, unless the current snapshot binds them again.

Open terminal shells and running workspace processes keep their process environment.

## Applied record

The candidate record comes from the same `resolveStrictEnvironment` call that reads the values,
and its secret revisions are read before the values. A secret rotated during the reload therefore
leaves the record older than the agent's value, and the session stays pending.

After a successful restore, `persistLaunchEnvironmentRecord` writes the candidate. Its conditional
upsert succeeds only while `executors_running` still names the same execution, so a late write
from a replaced execution changes nothing. A failed write is logged, the reload result reports
`record_failed`, and the freshness check keeps reporting the previous record's difference. Reload
never deletes a record, never detaches the session, and never builds a record from settings read
after the restart. Session deletion still cascades.

## Events and refresh

The orchestrator publishes `session.environment_reload` to the session's subscribers with
`session_id`, `agent_execution_id`, `state` (`running`, `succeeded`, or `failed`), and on failure
a `code` and an optional `key`. The web keeps the latest event per session in the UI slice for
progress and failure display. `task-environment-refresh.ts` forces a freshness refresh for the
session on `succeeded` and `failed`. Reconnection and visibility return already refresh it, so a
lost response or a missed event ends in a verified state. The WebSocket response and the
`succeeded` event never clear the warning by themselves.

## Web presentation

Both surfaces read `environmentFreshnessBySession[sessionId]`, including `reload`.

- **Chat warning.** In `pending` mode the warning starts with one line that says why it appears:
  environment settings changed after the agent started, and the agent still uses the old values.
  When `chatFreshnessNoticeMode` is `pending` and `reload.available`, the warning then
  uses reload copy and offers **Reload environment** before **View environment**. When `pending`
  and reload is unavailable it replaces the copy with the reason row and its fix action. In
  `unverified` mode it keeps the existing copy and link.
- **Environment panel.** When the apply notice lists keys and `reload.available`, it offers
  **Reload environment**. Otherwise it shows the reason row and its fix action under the key list.
- **Unavailable reason.** The reason row uses foreground text with a warning icon so it reads with
  the same weight as the action it replaces. The fix action depends on `reload.reason`:

  | Reason | Fix action |
  | --- | --- |
  | `mcp_applied` | **Restart agent**: the existing session restart, which stops the execution and resumes the conversation in a new one with the saved values |
  | `cannot_restore`, `passthrough`, `unsupported_executor` | **Reset environment…**: opens the existing reset confirmation; the warning tells the user to start a new session afterwards, since Reset deletes the environment the old session is bound to and resume never creates a new one |
  | `shared_environment` | None; the warning tells the user to reset from the task that owns the environment, then start a new session |
  | `not_running` | None; the composer's start or resume action applies the new values |

- **Execution identity.** The freshness identity and the reload request use the live execution
  from `sessionAgentctl` (agentctl events), falling back to the session snapshot, because session
  state events do not carry `agent_execution_id`. A complete session snapshot that is newer than
  the agentctl observation replaces that observation's execution; a partial state event never does.
  A new execution therefore drops the previous execution's warning, and the freshness query runs
  again when the session leaves `STARTING`. The local save signal from the Environment panel is
  scoped to the task environment and execution it was saved under, so it does not survive a restart.
  A successful environment reset, from the warning or the executor popover, reruns the active
  session's freshness query.
  On Local and Worktree, **Restart agent** and a resume record the values the new process received,
  so the warning clears and a later change raises it again.

- **Progress and result.** While the latest event is `running` or the request is in flight, both
  actions show a spinner, read "Reloading environment", and are disabled. Both actions are
  disabled while the session state is not `WAITING_FOR_INPUT`. A failure shows a localized
  message for its code, naming the key when present, and the action stays enabled for a retry. A
  success shows a toast that open terminals keep their previous environment and new terminals use
  the reloaded values.
- **Phone.** The chat warning wraps its actions to full-width rows with 44px targets. The panel
  notice places the action or fix below the key list at full width.

Codes and their messages: `busy`, `in_progress`, `stale_view`, `not_pending`, `reset_active`,
`not_running`, `passthrough`, `unsupported_executor`, `cannot_restore`, `mcp_applied`, `conflict`,
`secret_unavailable`, `auth_changed`, `agentctl_upgrade_required`, `restart_failed`,
`restore_failed`, `record_failed`, and `reload_failed`.

## Reset from the warning

`REQ-EXECUTORS-SESSION-ENV-RELOAD-003` is served by the shared reset path.

- **Stop before teardown (AC-003.1).** `ResetTaskEnvironment` selects sessions by environment: the
  owning task's sessions that are not bound to another environment, and every other task's session
  bound to this one. It refuses while one of the selected sessions is `STARTING` or `RUNNING`; a
  session in another environment never blocks it. After the cleanup barrier it gathers the selected
  sessions' executions from `executors_running`, registers an explicit stop owner for each, and runs a
  waited stop before `teardownEnvironmentResources`. The orchestrator ignores an
  owner-stopped `agent.stopped`, so the session stays `WAITING_FOR_INPUT`. A failed stop releases
  the barrier as failed and keeps the environment row.
- **Removed environment (AC-003.3).** A session's environment is removed when
  `task_sessions.task_environment_id` names a row that no longer exists. The task service and the
  orchestrator check that row directly, not the task's current environment, because a later
  session may already have created a new one. `task.environment.pending` returns
  `environment_removed: true` without a key comparison, and the web freshness store keeps that
  flag while the same session identity is rechecked. `task.session.status` reports
  `auto_resume_allowed: false` with `auto_resume_blocked_reason: environment_removed` and no
  workspace restore, so session open stays idle. The chat replaces the composer with the removed
  notice, which opens the existing new-session dialog. A lookup failure blocks automatic resume
  with `ownership_unavailable`.
- **Reset confirmation (AC-003.2).** The confirmation receives a git summary from the session's
  existing git status: the number of files the Changes panel lists, and whether any repository has
  commits to push (`remote_ahead` with an upstream, otherwise `ahead`). Status still loading,
  incomplete, or without details counts as unknown and keeps the previous copy and push option.
  A requested push visits every worktree in the environment and pushes each branch that has commits
  its upstream lacks or, without an upstream, commits on no remote. A worktree with nothing to push
  is skipped, so it creates no remote branch.
  The first failed push returns `ErrBranchPushFailed` before teardown. The reset endpoint maps it to HTTP 409
  with `error_code: branch_push_failed`, keeps git output in the server log, and the web shows the
  localized push-failed toast instead of the generic reset failure.

## Keep the old values

- **Revision.** The pending comparison already fingerprints the current definitions with the
  launch record's salt. `revision` is a SHA-256 over the sorted current key digests, so it changes
  when any definition or secret value changes again. A new launch writes a new record with a new
  salt, so an older revision never matches it. `revision` carries no key names or values.
- **Storage.** `task_session_launch_environments` gains `kept_revision`, empty by default. A
  reload, restart, or fresh launch writes a record with a new salt, so the stored revision stops
  matching and the choice lapses. A warm resume that keeps the agent process carries the record
  with its salt, so the choice stays. Reset deletes the session's environment, and a removed
  environment reports no pending change.
- **Protocol.** `task.environment.pending` adds `revision` and `kept`, which is true when
  `kept_revision` equals the current revision. `task.environment.keep` takes `session_id`,
  `revision`, and `keep`. It requires task write access, stores the revision when `keep` is true,
  and clears it when false. A stale revision is stored but never matches, so the full warning
  stays.
- **Web.** A verified pending change offers **Keep old values** next to **View environment**.
  When `kept` is true the warning is hidden and the chat toolbar shows a warning icon. Selecting it
  sends `keep: false`. Both actions rerun the session's freshness query, which updates every
  device on its next check. The Environment panel ignores `kept`.

## Security and observability

- The request carries only `session_id` and `agent_execution_id`. Environment values, secret IDs,
  and environment IDs never come from the client.
- Results, events, and errors carry codes and key names only. Conflict and secret errors reuse the
  sanitized launch messages.
- Logs record session ID, execution ID, attempt outcome, code, and unset key count. They never
  record values, secret IDs, or the overlay.
- The reload span carries the same attributes as its log line.

## References

- [Session environment reload requirements](../requirements/session-environment-reload.md)
- [Task Environment panel design](../../workspaces/system-design/task-environment-focus.md)
- [Implementation plan](../../../plans/session-environment-reload/plan.md)
