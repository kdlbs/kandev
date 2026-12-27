---
created: 2026-12-19
status: implemented
requirements:
  - REQ-EXECUTORS-SESSION-ENV-RELOAD-001
  - REQ-EXECUTORS-SESSION-ENV-RELOAD-002
  - REQ-EXECUTORS-SESSION-ENV-RELOAD-003
  - REQ-EXECUTORS-SESSION-ENV-RELOAD-004
  - REQ-WORKSPACES-TASK-ENV-MANAGER-010
system_design:
  - ../../specs/executors/system-design/session-environment-reload.md
  - ../../specs/workspaces/system-design/task-environment-focus.md
legacy_specs: []
---

# Implementation Plan: Reload a running session's environment

## Overview

Add a manual **Reload environment** action for Local and Worktree sessions whose agent can restore
its conversation. The work starts from `main` at `1e7ccc199f`, on branch
`feature/session-env-reload-restore`, and builds on the merged task Environment panel: its launch
record and shared freshness check stay the only freshness source.

Order: the lifecycle reload with complete key replacement and record writing comes first, because
it carries the highest risk (removed keys, conversation restore, and record identity). Admission,
the WebSocket action, and the reset interlock follow. The web action and the integrated desktop and
phone journey come last.

The earlier branch `feature/reload-running-task-268` holds a broader implementation. Port its
agentctl `unset_env`, terminal stripping, restart options, admission checks, and reset interlock.
Do not port its in-memory fingerprint, change log, change observers, `session.environment_status`
projection, reload queue, new-conversation mode, agent tool, or remote-executor support.

## Scope

### In scope

- Restore-only in-place reload for Local and Worktree executors.
- Complete removal of keys that selection no longer chooses, through agentctl `unset_env`.
- Launch record write on success, for the same execution.
- Eligibility on `task.environment.pending`, the `session.reload_environment` action, and the
  `session.environment_reload` result event.
- Reload and reset interlock.
- Reload action, progress, result, and failure in the chat warning and the Environment panel on
  desktop and phone.
- Public docs for the action.
- Reset from the warning: stop idle agents before teardown, a git-aware reset confirmation, and a
  removed-environment notice that replaces the composer.
- A chat warning that says why it appears, and **Keep old values**, which collapses it to a chat
  toolbar icon and is stored per session on the server.

### Out of scope

- Every [exclusion](../../specs/executors/requirements/session-environment-reload.md#exclusions)
  in the requirements, including other executors, new-conversation reload, agent-requested
  reload, automatic reload, and waiting for a busy session.

## Technical approach

### Lifecycle and agentctl

- `lifecycle/manager_environment_reload.go`: `Manager.ReloadAgentEnvironment(ctx, sessionID)` and
  `Manager.EnvironmentReloadEligibility(ctx, sessionID)`. Reload rebuilds the launch request's
  definitions for the execution, calls `resolveStrictEnvironment` under the execution's launch
  policy, computes the new snapshot and unset keys against the previous launch record, and calls
  `restartAgentProcess` with a restore option.
- `lifecycle/manager_interaction.go`: restart options for a replacement environment, `unset_env`,
  and restore-only initialization. `initializeACPSessionForRestart` loads the saved ACP session
  without a `session/new` fallback.
- `lifecycle/launch_environment_record.go`: reuse `newLaunchEnvironmentRecord` and
  `persistLaunchEnvironmentRecord`; report whether the conditional write succeeded.
- agentctl: `types/agent_unset_env.go`, configure `unset_env`, the `agent-unset-env-v1` capability,
  remembered unset keys in the process manager, and filtering in shells, the runner, and
  interactive shells. Local terminals from `gateway/websocket/terminal_handler.go` receive the
  unset keys as `StripEnv`.
- `agent/handlers/task_environment_handlers.go`: add `reload: {available, reason}` to the
  `task.environment.pending` response.

### Orchestrator

- `orchestrator/environment_reload.go`: `Service.RequestEnvironmentReload(ctx, sessionID,
  executionID)` with the per-session guard, settled checks, stale-view and pending checks, the
  `STARTING` claim, and the cleanup barrier read. It publishes `session.environment_reload`.
- `orchestrator/handlers/environment_reload.go` and `pkg/websocket/actions.go`: the
  `session.reload_environment` action.
- `task/service/service_task_environments.go`: reset rechecks session activity after it claims the
  barrier and cancels the claim when a session is `STARTING`.
- `internal/agent/runtime` facade: reload and eligibility entry points, so the orchestrator does
  not import `lifecycle` directly.

### Web

- `lib/types/task-environment.ts` and `lib/ws/task-environment.ts`: the `reload` field and a
  `requestEnvironmentReload` call.
- `lib/state/slices/ui/environment-reload.ts`: latest reload state per session from the event and
  the in-flight request.
- `lib/state/task-environment-refresh.ts`: force a freshness refresh on `succeeded` and `failed`.
- `components/task/environment/environment-reload-action.tsx`: the shared button, progress,
  and failure message; `hooks/domains/session/use-environment-reload.ts`.
- `composer-status-notices.tsx` and `environment-apply-notice.tsx`: render the action, reload
  copy, and unavailable reason.
- Locales: every `task.json`.

This is the simplest sufficient approach: it reuses the launch record, the comparison, the
freshness owner, the restart path, and the reset barrier. The only new persistent state is the
record that launch already writes.

## ASCII UI preview

Structural requirements: action order (Reload first), the action's presence only for a verified
pending change on an eligible session, the reason line for ineligible sessions, full-width phone
actions with 44px targets, and the success note about open terminals. Copy and spacing are
illustrative; final copy is localized.

### UI-01 · Chat warning, verified pending change, eligible session (desktop)

```text
+---------------------------------------------------------------------------------+
| Environment settings changed after this agent started. It still uses the old    |
| values. Reload restarts the agent and keeps the conversation.                   |
|              [Reload environment] [View environment] [Keep old values]          |
+---------------------------------------------------------------------------------+
| Message the agent...                                                            |
```

### UI-02 · Chat warning, phone

```text
+--------------------------------------+
| Environment settings changed after   |
| this agent started. It still uses    |
| the old values. Reload restarts the  |
| agent and keeps the conversation.    |
| [        Reload environment        ] |
| [         View environment         ] |
| [          Keep old values         ] |
+--------------------------------------+
```

### UI-03 · Environment panel apply notice (desktop; phone stacks the same content full width)

```text
+-----------------------------------------------------------+
| ~ The agent needs a fresh environment.                    |
|   This session started before these changes.              |
|   2 changes are not in this session:                      |
|   NPM_TOKEN (secret rotated), API_URL (definition changed)|
|                                    [Reload environment]   |
+-----------------------------------------------------------+
```

### UI-04 · Ineligible session (chat warning and panel show the reason and its fix)

```text
+-----------------------------------------------------------------------------+
| Environment settings changed after this agent started. It still uses the    |
| old values.                                                                 |
| ! MCP changes were applied live, so reload isn't available. Restart the     |
|   agent; the conversation is kept.                                          |
|                 [Restart agent] [View environment] [Keep old values]        |
+-----------------------------------------------------------------------------+
| Environment settings changed after this agent started. It still uses the    |
| old values.                                                                 |
| ! This agent can't keep its conversation through a reload. Reset, then      |
|   start a new session.                                                      |
|            [Reset environment…] [View environment] [Keep old values]        |
+-----------------------------------------------------------------------------+
```

The panel shows the same reason row and fix under the key list. Phone stacks the fix full width.

### UI-05 · Progress, failure, and success (both surfaces)

```text
In progress:  [ (spinner) Reloading environment ]   (disabled)
Failure:      Reload failed: NPM_TOKEN has two conflicting sources.  [Reload environment]
Success toast: Environment reloaded. Open terminals keep their old values;
               new terminals use the new ones.
```

### UI-08 · Old values kept (desktop; phone shows the same icon at 44px)

```text
| [Done ->]  (!)                                        [list] [download] |
+-------------------------------------------------------------------------+
| Message the agent...                                                    |
```

`(!)` is a warning icon named "The agent uses old environment values. Show the warning." Selecting
it brings back UI-01 or UI-04 on every device.

## Tests

| Criteria | Evidence |
| --- | --- |
| AC-001.1 | `agentctl/server/process/manager_unset_env_test.go`, `agentctl/server/api/agent_unset_env_test.go`, `lifecycle/manager_environment_reload_test.go` / `TestReloadRemovesUnselectedKeys`, `gateway/websocket/terminal_handler_test.go` / strip test |
| AC-001.3, AC-001.5 | `lifecycle/manager_environment_reload_test.go` / `TestReloadRestoreFailureKeepsResumeIdentity`, `TestReloadConflictStopsNothing` |
| AC-001.6 | `lifecycle/manager_environment_reload_test.go` / `TestReloadWritesRecordForSameExecution`, `TestReloadKeepsRotationDuringReloadPending` |
| AC-001.2, AC-001.4, AC-001.7, AC-001.8 | `orchestrator/environment_reload_test.go`, `orchestrator/environment_reload_reset_test.go`, `task/service/service_task_environment_reset_race_test.go` |
| AC-001.9 | `orchestrator/environment_reload_logging_test.go` |
| AC-002.1 to AC-002.3 | `composer-status-notices.test.tsx`, `environment-apply-notice.test.tsx`, `environment-reload-fix.test.tsx`, `environment-reload.test.ts` |
| AC-002.2 restart follow-up | `task-environment-freshness.test.ts` / restarted execution, `environment-live-refresh.test.ts` / agent restart |
| AC-003.1 | `task/service/service_task_environment_reset_stop_test.go` |
| AC-003.2 | `reset-env-git-summary.test.ts`, `task-reset-env-confirm-dialog.test.tsx`, `use-task-environment.test.tsx`, `task_environment_reset_errors_test.go` |
| AC-004.1 to AC-004.3 | `runtime/environment/pending_revision_test.go`, `lifecycle/environment_pending_revision_test.go`, `task/repository/sqlite/session_launch_environment_kept_test.go`, `task/service/service_session_environment_keep_test.go`, `agent/handlers/task_environment_keep_test.go`, `composer-status-notices.test.tsx`, `environment-kept-chip.test.tsx`, `task-environment-freshness.test.ts`, `lib/ws/task-environment.test.ts` |
| AC-003.3 | `task/service/service_task_environment_reset_stop_test.go` / `TestSessionEnvironmentRemovedOnlyWhenTheBoundRowIsGone`, `agent/handlers/task_environment_handlers_test.go` / removed environment, `orchestrator/task_session_environment_removed_status_test.go`, `task-environment-freshness.test.ts` / after a reset, `lib/ws/task-environment.test.ts` |

## E2E tests

| Flow | Criteria | Playwright |
| --- | --- | --- |
| Rotate and remove a binding, reload from chat, check the agent and a new terminal, the dirty worktree, and the conversation | AC-001.1, AC-001.2, AC-002.1, AC-002.3 | `apps/web/e2e/tests/task/task-environment-reload.spec.ts`, project `chromium` |
| Same from the phone panel, plus an ineligible session's reason, its Reset environment fix, and the removed-environment notice | AC-002.2, AC-002.4, AC-003.3, AC-003.4 | `apps/web/e2e/tests/task/mobile-task-environment-reload.spec.ts`, project `mobile-chrome` |
| Keep old values from the chat warning, see the toolbar icon after a reload of the page, and bring the warning back; phone shows the same icon at 44px | AC-004.1 to AC-004.4 | `apps/web/e2e/tests/task/task-environment-keep-old-values.spec.ts`, project `chromium`; `apps/web/e2e/tests/task/mobile-task-environment-keep-old-values.spec.ts`, project `mobile-chrome` |
| Reset an ineligible session with an uncommitted file from the chat warning; the confirmation names it and offers no push; the composer becomes the removed notice | AC-003.2, AC-003.3 | `apps/web/e2e/tests/task/task-environment-reset-session.spec.ts`, project `chromium` |

## Work orders

- [x] [Task 01: Reload the agent in place with the current environment](task-01-lifecycle-reload.md)
- [x] [Task 02: Admit one safe reload per session](task-02-admission.md)
- [x] [Task 03: Offer reload from the freshness warning](task-03-web-action.md)
- [x] [Task 04: Reset from the warning without stranding the session](task-04-reset-session.md)
- [x] [Task 05: Explain the warning and let the user keep old values](task-05-keep-old-values.md)
- [x] [Task 06: Record the values a resumed agent receives](task-06-resume-baseline.md)

## Verification results

Final integrated run on 2026-12-27 at `da5692f492`, after the PR review fixes, on `main` at `cfe6b9455b`:

- Go: the focused lifecycle, orchestrator, task, handler, SQLite, and environment tests pass, and the
  reload tests pass under the race detector. Changed-file lint reports 0 issues.
- Full lifecycle package, at `2fce0e0015` (unchanged since): all pass except `TestLaunch_PromotionPublishesPrepareCompletedAfterCursorMCPPreparation`
  and `TestPromoteWorkspaceExecutionUsesResolvedExecutionProfileForCursorAuth`. They need the Cursor CLI,
  which this host lacks, and fail on `main` here too.
- Go packages, at `2fce0e0015` except the task service, which was rerun (agentctl, agentctl client, agent handlers, gateway WebSocket, backend app, task service,
  orchestrator executor, task handlers, mock agent): all pass except `TestNewAgentProcessGenerationRejectsOldTurnProcessGroupHandles`, which
  fails intermittently on `main` too. This change does not touch it.
- Web, at `2fce0e0015` (no web change since): 3,990 tests in the affected chat, environment, reset, and state suites pass, with typecheck,
  lint, and `i18n:check`.
- E2E: the reload, reset, keep-old-values, and Environment panel specs pass on desktop (16 tests) and
  phone (15 tests).
- Public docs, specs, docs catalog, and architecture checks pass.
- Manual, at `f0023e049c`, before the review fixes, with a real Claude agent in a Worktree session: rotate, stop and resume, rotate, reload,
  rotate, and restart. Each start gave the agent the current value, and the conversation and an
  uncommitted file survived. The user repeated the resume and reload steps.

Not exercised live, covered by unit tests only:

- Reloading after the user stops an agent-started turn
  (`TestReloadOfRetiredAgentIsNotRelaunchedByTheNextPrompt`).
- Resetting an environment that another task inherited, and pushing several repositories before a
  reset.

## Decisions

- **2026-12-22, Reset from the warning (user, during Test).** Testing showed that after the
  warning's Reset the old session's message box still looked usable, a message failed with
  "Message send status unknown" because the idle agent kept running in the deleted worktree, the
  confirmation hid uncommitted work, and its push option failed on a repository without a remote.
  The user chose to make the old session honest in this PR (AC-003.1 to AC-003.4, task 04) and to
  leave continuing the same session to kdlbs/kandev#6102. AC-002.2 now states that a new session
  follows the reset. Repeat the task 04 checks and both reload E2E specs.

- **2026-12-22, Explain the warning and keep old values (user, during Test).** The user found that
  the warning never said why a reload or reset was needed, and asked for a way to accept the old
  values for the rest of the session. They approved one reason line on every warning, shorter fix
  lines, and **Keep old values**, stored on the server so every device agrees, collapsing to a chat
  toolbar icon. Telling the agent about the choice is a follow-up issue filed with the PR (task 05).
- **2026-12-23, Record the values a resumed agent receives (user, after Test).** The warm-resume
  journey failed after the web began following the live execution. A probe showed the resumed
  Worktree agent already had the rotated value: resumes never captured a record, so the panel was
  unknown and later changes went unnoticed, while the earlier passing test showed a stale warning.
  The user chose to fix it here: Local and Worktree resumes record the delivered values, a
  reattached process carries the previous record, and other runtimes stay unverified (task 06).

- **2026-12-27, Reset by environment (PR review).** Review found that Reset selected sessions by
  task while an environment can be shared with tasks that inherited it, that a session using another
  task's environment was offered a reset of a different one, and that the push covered only the first
  repository. Reset now stops and waits for every session of the environment, ignores sessions in other environments, a shared environment is
  reset from its owning task, and the push covers every repository with commits to push. Reload also
  checks the owning task's reset barrier (tasks 02 and 04).

## Risks

- The restore check depends on each provider's `session/load` or `session/resume` result. An agent
  that reports success but loses context passes the check. The E2E uses the mock agent's history
  echo to detect that.
- A Local agentctl instance that survived a backend upgrade can lack `agent-unset-env-v1`. Such a
  reload fails with `agentctl_upgrade_required` when keys must be removed.
- A success toast is the only notice for already-open terminals. The maintainer asked for a
  visible warning; a per-terminal marker is excluded and may be requested in review.
- `main` moves quickly in the lifecycle and Environment panel files. Rebase before each work order.
