---
id: "05-labels-and-reset-relaunch"
title: "Group kind labels, profile env, and reset relaunch"
status: done
wave: 3
depends_on: ["02-no-environment-state"]
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-002
  - REQ-WORKSPACES-TASK-ENV-MANAGER-003
  - REQ-WORKSPACES-TASK-ENV-MANAGER-004
acceptance_criteria:
  - AC-WORKSPACES-TASK-ENV-MANAGER-002.1
  - AC-WORKSPACES-TASK-ENV-MANAGER-004.2
  - AC-WORKSPACES-TASK-ENV-MANAGER-004.9
system_design:
  - ../../specs/workspaces/system-design/task-environment-manager.md
---

# Task 05: Group kind labels, profile env, and reset relaunch

## Summary

Second test round fixes. Agent profile variables never showed because the
panel read `env_vars` from profiles that `listAgents` had normalized to
`envVars`. Executor and agent profile groups were told apart only by icon and
shared one info text. Reset deleted the environment while the idle agent kept
running in it, so the next message failed with "task environment not found"
and the panel's "next message starts a new environment" line was false.
Design: [Reset-needed check](../../specs/workspaces/system-design/task-environment-manager.md#reset-needed-check),
[Frontend panel](../../specs/workspaces/system-design/task-environment-manager.md#frontend-panel).
Preview: [UI-03](plan.md#ui-03-kind-labels-and-notice-action).

## In scope

- Read agent profile env from `envVars`; the agent group opens by default.
- Dimmed kind label before each Launch environment group name; per-kind info
  text for executor and agent profiles, in every locale.
- **Reset environment** in its own right-aligned row at the notice's bottom.
- `ResetTaskEnvironment` stops the task's executions before teardown and fails
  closed when a stop is unconfirmed; after deleting the row it detaches the
  sessions that referenced it.
- Prompt authorization accepts a session whose environment row is gone.
- A resume of a detached session assigns the new environment's ID before
  launch, so the terminal binds to it. Reopening the task page also resumes the
  session, so the post-reset line says the session restarts in a new
  environment rather than naming the next message.
- Reset publishes `session.environment.reset` for the detached sessions; open
  Terminal and Files panes show **Environment reset** until the session maps
  to its new environment.

## Out of scope

Changing which session states block a reset; resetting while a turn runs.

## Acceptance

1. After a reset, the next chat message in the same session gets a response
   and the panel leaves the no-environment state.
2. Between the reset and that launch, the Terminal and Files panes show
   **Environment reset**; afterwards the terminal connects.
3. Agent profile variables appear in their group and are marked when added
   after launch.
4. Group headers show Repository, Executor profile, and Agent profile labels.

## Verification

```bash
cd apps/backend && go test -trimpath ./internal/task/service -run 'TestPromptAccessAfterEnvironmentReset|TestResetEnvironment' -count=1
cd apps/backend && go test -trimpath ./internal/gateway/websocket -run TestSessionStreamBroadcaster_BroadcastsMultiSessionEventsToAllSessions -count=1
cd apps/web && pnpm exec vitest run lib/state/slices/session-runtime/environment-reset.test.ts lib/ws/handlers/session-environment-reset.test.ts
cd apps/backend && go test -trimpath ./internal/orchestrator/executor -run 'TestResumeSession_DetachedSession|TestResumeSessionPersistsMaterializedWorkspaceBinding' -count=1
cd apps/web && pnpm exec vitest run components/task/environment
cd apps/web && pnpm e2e:run tests/task/task-environment-panel.spec.ts
cd apps/web && pnpm e2e:run --no-build --project mobile-chrome tests/task/mobile-task-environment-panel.spec.ts
```

## Likely files

- `apps/backend/internal/task/service/service_task_environments.go`
- `apps/backend/internal/task/service/executor_ownership.go`
- `apps/backend/internal/orchestrator/executor/executor_resume.go`
- `apps/backend/internal/task/repository/sqlite/session_environment_detach.go`
- `apps/backend/internal/task/service/session_environment_reset_event.go`
- `apps/backend/internal/gateway/websocket/session_notifications.go`
- `apps/web/lib/state/slices/session-runtime/environment-reset.ts`
- `apps/web/lib/ws/handlers/session-environment-reset.ts`
- `apps/web/components/task/{environment-reset-notice,terminal-panel,file-browser}.tsx`
- `apps/web/components/task/environment/environment-{group,profile-group,binding-group,apply-notice}.tsx`
- `apps/web/components/task/environment/environment-profiles.ts`
- `apps/web/src/locales/*/task.json`

## Risks

Reset now stops live agent processes; a stop that hangs blocks the reset
request until the stop times out.
