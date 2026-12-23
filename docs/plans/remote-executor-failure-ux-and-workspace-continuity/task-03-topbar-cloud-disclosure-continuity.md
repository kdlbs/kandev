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

```json
[
  {
    "id": "topbar-cloud-persists-when-session-status-null",
    "attempt": 1,
    "revision": "de3bedc9cb0afdfd35c791652fd76989b558c877",
    "digest": "bcb3a705ec6ddd6acf019bcc11943a0c033f955c9e1d53439256f03ee8e22ab1",
    "observed": "Vitest covers per-session cloud fallback and both task and mobile topbars; integrated desktop and phone captures keep the cloud disclosure visible on fresh failure views.",
    "evidence": [
      "apps/web/components/task/task-page-inner-helpers.test.ts",
      "apps/web/components/task/task-top-bar.test.tsx",
      "apps/web/components/task/executor-settings-button.test.tsx",
      "apps/web/components/task/mobile/session-mobile-top-bar.test.tsx",
      "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/fresh-remote-setup-failure-desktop.png",
      "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/fresh-remote-setup-failure-mobile.png"
    ],
    "verdict": "pass",
    "review": {
      "desktop/task-topbar": {
        "capture": "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/fresh-remote-setup-failure-desktop.png",
        "simplicity": "The task topbar keeps cloud disclosure beside the task title while per-session status is null.",
        "simplicity_verdict": "pass",
        "visual": "The desktop topbar shows the cloud control without clipping or layout shift above the session view.",
        "visual_verdict": "pass"
      },
      "phone/mobile-topbar": {
        "capture": "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/fresh-remote-setup-failure-mobile.png",
        "simplicity": "The phone topbar keeps the cloud disclosure trigger beside the task controls.",
        "simplicity_verdict": "pass",
        "visual": "The phone header shows the cloud icon with touch-sized spacing and no horizontal overflow.",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "apps/web/components/task/task-page-inner-helpers.test.ts": "c0d8dcfa2cd9db029efb7c00eca31db95482928d7e7abd86eecb1ec08ff14023",
      "apps/web/components/task/task-top-bar.test.tsx": "e5018e37e5ba9f563e5a189f38325aa660fbedd691b08658721f71930fa05d54",
      "apps/web/components/task/executor-settings-button.test.tsx": "b42cd30b9d92f5842b5ab8efcc6bf16c4a493f4466a2398bc64d68d11410b3aa",
      "apps/web/components/task/mobile/session-mobile-top-bar.test.tsx": "353988f392f9a34dea0c53339f655d9871375414467a5263e24febe7bd00b2e3",
      "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/fresh-remote-setup-failure-desktop.png": "16e7bf5758b8545e87a35df58b895230ef33413a0f293492f1d446dd73339e5a",
      "docs/plans/remote-executor-failure-ux-and-workspace-continuity/evidence/fresh-remote-setup-failure-mobile.png": "78de8c6cde3619622164dbb71d9c0dabfddf072d13ef1afff4140f8991335416"
    }
  }
]
```
