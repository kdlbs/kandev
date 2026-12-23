---
id: "03-topbar-cloud-disclosure-continuity"
specification_version: 1
title: "Preserve topbar cloud disclosure across session switches and new agent starts"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-005
  - REQ-EXECUTORS-TASK-STATUS-001
acceptance_criteria:
  - AC-PLATFORM-REMOTE-CONTINUITY-005.5
  - AC-EXECUTORS-TASK-STATUS-001.3
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
  - ../../specs/executors/system-design/task-status-indicators.md
---

# Task 03: Preserve topbar cloud disclosure across session switches and new agent starts

## Summary

Keep the task topbar cloud indicator (`ExecutorSettingsButton` on desktop and `RemoteCloudTooltip` on mobile) and `TaskCloudAvailabilityProvider` mounted when starting a new agent profile or switching between session tabs on a remote task.

## In scope

- Update `buildTaskTopBarProps` and `buildTaskLayoutProps` in `apps/web/components/task/task-page-inner-helpers.ts` so `remoteExecutorType` falls back to `taskProps.primaryExecutorType` (when `hasTaskCloudDisclosure(taskProps.primaryExecutorType)` is true) whenever per-session `resumption.sessionStatus?.executor_type` is null/loading during a session switch or new agent start.
- Ensure `ExecutorSettingsButton` (`apps/web/components/task/executor-settings-button.tsx`) passes the known `remoteExecutorType` fallback for its trigger icon so it renders the cloud icon (not a generic box icon or unmounted gap) while the newly selected session's environment query refreshes.
- Ensure mobile `SessionMobileTopBar` (`apps/web/components/task/mobile/session-mobile-top-bar.tsx`) receives the same non-flickering `remoteExecutorType` so the >=44px mobile cloud drawer trigger stays mounted across tab switches.

## Out of scope

- Backend remote executor status polling protocol changes.
- Non-remote executors (`local`, `worktree`), which must continue omitting the cloud disclosure.

## Acceptance

- Switching between sessions on a Sprites/Docker/SSH/K8s task or launching a new agent profile never unmounts `ExecutorSettingsButton` on desktop or `RemoteCloudTooltip` on phone while `resumption.sessionStatus` is null/loading.
- `TaskCloudAvailabilityProvider` remains `true` across session switches on remote tasks so the fallback `"Connected"` chat strip does not flash in and out.
- Local/worktree tasks continue hiding the cloud indicator (`hasTaskCloudDisclosure` remains `false`).

## ASCII UI preview

Relevant header region of `UI-01`, `UI-02`, and `UI-04` from [plan.md](plan.md#ascii-ui-preview) (`AC-PLATFORM-REMOTE-CONTINUITY-005.5`, `AC-EXECUTORS-TASK-STATUS-001.3`):

```text
Desktop topbar (while new profile is starting or switching tabs):
kandev > Discuss work  [Cloud (dot)]     (Analysis 2/7)   ...
                       ^ stays mounted; never vanishes on tab switch

Phone topbar (<768px):
[<] Discuss work       [Cloud (44px)]    [More]
                       ^ stays mounted; opens bottom Drawer on tap
```

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/task/task-page-inner-helpers.ts","apps/web/components/task/task-page-inner-helpers.test.ts","apps/web/components/task/task-page-inner.tsx","apps/web/components/task/task-top-bar.tsx","apps/web/components/task/task-top-bar.test.tsx","apps/web/components/task/executor-settings-button.tsx","apps/web/components/task/executor-settings-button.test.tsx","apps/web/components/task/mobile/session-mobile-top-bar.tsx","apps/web/components/task/mobile/session-mobile-top-bar.test.tsx"],"scenarios":[{"id":"topbar-cloud-persists-when-session-status-null","ac":["AC-PLATFORM-REMOTE-CONTINUITY-005.5","AC-EXECUTORS-TASK-STATUS-001.3"],"owner":"03-topbar-cloud-disclosure-continuity","setup":"remote Sprites task whose taskProps.primaryExecutorType is sprites while active session resumption.sessionStatus is null during session switch or fresh start","action":"derive topbar and layout props and render TaskTopBar and SessionMobileTopBar","expected":"remoteExecutorType resolves to sprites, ExecutorSettingsButton and mobile RemoteCloudTooltip remain mounted with cloud icon, and worktree/local tasks still omit the button","check":"Vitest unit/component tests","surfaces":["desktop/task-topbar","phone/mobile-topbar"]}]}
```

## Verification

- `topbar-cloud-persists-when-session-status-null`: Vitest regression proving `buildTaskTopBarProps` / `buildTaskLayoutProps`, `TaskTopBar`, `ExecutorSettingsButton`, and `SessionMobileTopBar` retain the cloud disclosure when per-session `sessionStatus` is null/loading on a remote task, while keeping it hidden for local/worktree tasks.

```bash
(cd apps && pnpm --filter @kandev/web exec vitest run \
  components/task/task-page-inner-helpers.test.ts \
  components/task/task-top-bar.test.tsx \
  components/task/executor-settings-button.test.tsx \
  components/task/mobile/session-mobile-top-bar.test.tsx)
```

## Files likely touched

- `apps/web/components/task/task-page-inner-helpers.ts`
- `apps/web/components/task/task-page-inner-helpers.test.ts` (new or extended)
- `apps/web/components/task/task-top-bar.tsx`
- `apps/web/components/task/task-top-bar.test.tsx`
- `apps/web/components/task/executor-settings-button.tsx`
- `apps/web/components/task/executor-settings-button.test.tsx`
- `apps/web/components/task/mobile/session-mobile-top-bar.test.tsx`

## Dependencies

None.

## Risks

- A task that transitioned from a remote executor to a local executor should respect an explicit non-null `resumption.sessionStatus.executor_type` (only fall back when session status is null/missing).

## Parallelism

`sequential`

## Inputs

- `docs/specs/platform/requirements/remote-executor-continuity.md` (`AC-PLATFORM-REMOTE-CONTINUITY-005.5`)
- `docs/specs/executors/requirements/task-status-indicators.md` (`AC-EXECUTORS-TASK-STATUS-001.3`)
- `apps/web/components/task/task-page-inner.tsx`
- `apps/web/components/task/task-page-inner-helpers.ts`
- `apps/web/components/task/task-top-bar.tsx`
- `apps/web/components/task/executor-settings-button.tsx`

## Results

Implemented.

- `task-page-inner-helpers.ts` resolves `remoteExecutorType` to per-session status first and falls back to `taskProps.primaryExecutorType` when it is a cloud-disclosure executor; `buildTaskLayoutProps` also derives `isRemoteExecutor` from either source.
- Desktop `TaskTopBar` and mobile `SessionMobileTopBar` pass the resolved fallback into `ExecutorSettingsButton`, whose trigger uses `env?.executor_type || remoteExecutorType` while environment queries refresh. `TaskCloudAvailabilityProvider` stays available across switches.
- Added/updated Vitest coverage in `task-page-inner-helpers.test.ts`, `executor-settings-button.test.tsx`, `task-top-bar.test.tsx`, and `session-mobile-top-bar.test.tsx`.
- Desktop and mobile Playwright checks confirm the cloud control remains visible across sibling session switches and fresh failure views.

Verification:

- `(cd apps && pnpm --filter @kandev/web exec vitest run components/task/task-page-inner-helpers.test.ts components/task/executor-settings-button.test.tsx components/task/task-top-bar.test.tsx components/task/mobile/session-mobile-top-bar.test.tsx)` -> passed.
- `(cd apps/web && pnpm exec tsrs --noEmit --fast)` and touched-file `oxlint --deny-warnings` -> passed.
