---
created: 2026-12-18
status: implemented
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-008
  - REQ-WORKSPACES-TASK-ENV-MANAGER-010
system_design:
  - ../../specs/workspaces/system-design/task-environment-focus.md
legacy_specs: []
---

# Implementation Plan: Resolve the untracked environment status

## Overview

Users get stuck on an "Environment status is unknown" panel state and an orange
chat banner they cannot act on or dismiss. Observed on task
`3b472beb-c38f-46cd-979d-0768956e3fb2`, session `05d81a65…` (inspected read-only).

Confirmed root causes:

1. **Missing record looks like a failed check.** The session started before the
   instance ran a build that writes launch records. It has no row in
   `task_session_launch_environments`, so `task.environment.pending` returns
   `environment=true, recorded=false`. `pendingPanelStatus`
   (`apps/web/components/task/environment/environment-pending.ts`) maps this to
   `unknown` and offers Retry. Retry repeats the same query and always gets the
   same answer. On the instance, 43 of 45 running sessions have no record.
2. **Warm resume discards the baseline.** `launchPrepareRequest` gives every
   resumed launch a new execution ID. `shouldCaptureLaunchEnvironmentRecord`
   skips resumes, and `pendingLaunchExecution` rejects a record whose
   `ExecutionID` no longer matches `executors_running.agent_execution_id`. So
   every session goes `recorded=false` after a warm resume, which violates
   AC-WORKSPACES-TASK-ENV-MANAGER-010.1. No backend test covers this.
3. **Save signal never clears.** Saving a binding calls
   `markEnvironmentApplyPending` (`use-binding-editor.ts`). The flag clears only
   on a verified empty diff or no environment, so with `recorded=false` the chat
   banner (`composer-status-notices.tsx`) stays until reload. It also uses the
   "last warning could not be verified" copy, which is wrong when there was only
   a save.
4. **Identical toolbar icons.** `EnvironmentToolbar` renders two icon-only
   `SettingsLink`s (Workspace secrets, Global secrets) with the same
   `IconExternalLink`. Only the tooltip tells them apart.

Order: Task 01 fixes the backend baseline so new sessions stay comparable.
Task 02 makes the remaining untracked cases (pre-feature sessions, failed
writes, resumes without a predecessor) understandable and dismissible, and
labels the toolbar links. The two tasks are independent.

## Scope

### In scope

- Carry the launch record forward on warm resume (AC-010.1).
- A distinct `untracked` panel state with explanation and reset pointer, no
  Retry (AC-010.5, AC-010.3).
- Accurate, dismissible saved-changes chat notice (AC-010.6).
- Visible text labels on the toolbar Settings links (AC-008.5).

### Out of scope

- Backfilling records for sessions launched before the feature. The fix is to
  reset their environment, which the new copy explains.
- A reset button in the panel or chat. The design forbids one-click reset.
- Carrying a baseline when a resume has no `PreviousExecutionID`.
- Changing the verified-pending warning, which stays non-dismissible (AC-010.2).

## Technical approach

### Backend: warm-resume baseline (Task 01)

In `apps/backend/internal/agent/runtime/lifecycle/launch_environment_record.go`,
extend `newLaunchEnvironmentRecord`. When `shouldCaptureLaunchEnvironmentRecord`
is false because the request is a warm resume (`PreviousExecutionID != ""`),
call `readLaunchEnvironmentRecord`. If the stored record is valid,
`record.ExecutionID == req.PreviousExecutionID` and
`record.EnvironmentID == req.TaskEnvironmentID`, return a copy with only
`ExecutionID` set to the new execution ID. The existing
`persistLaunchEnvironmentRecord` call in `manager_launch.go` then writes it
through the `executors_running`-guarded `PutSessionLaunchEnvironment`. Nothing
is re-fingerprinted, so a change made before the resume still reports as
pending. This adds no schema change and no new write path.

### Frontend: untracked state and saved-changes notice (Task 02)

- `environment-pending.ts`: add `"untracked"` to `PendingPanelStatus`.
  `status === "ready" && environment && !recorded` returns `untracked`.
  `status === "unavailable"` stays `unknown`. Split `ChatFreshnessNoticeMode`
  `"unverified"` into `"unverified"` (a prior verified warning that cannot be
  rechecked, `lastKnownPending`) and `"saved"` (save signal only).
- `environment-panel.tsx` `PanelNotices`: render the untracked copy with no
  `EnvironmentRetryAction`. Keep Retry for `unknown`.
- `composer-status-notices.tsx`: `saved` mode uses the new copy and adds a
  Dismiss button that calls the existing `clearEnvironmentApplyPending(sessionId)`.
  Keep View environment. `pending` and `unverified` modes are unchanged and
  have no Dismiss.
- `environment-toolbar.tsx`: replace the two icon-only `SettingsLink`s with
  labeled links (icon plus the existing `envPanelGroupWorkspaceSecrets` /
  `envPanelGroupGlobalSecrets` text). Use a small labeled variant of
  `SettingsLink` in `environment-group.tsx`. Group rows keep the icon-only
  form. Keep `pointer-coarse` touch sizes.
- Copy in `apps/web/src/locales/*/task.json` (all locales, no em dashes):
  - `envPanelPendingUntracked`: "Kandev can't compare this session's
    environment with your current settings, so it can't tell whether the agent
    has your latest changes. To track changes, start a new session. If Executor
    settings offers Reset environment, resetting also works but may discard
    uncommitted work."
  - `envPanelChatSavedNotice`: "You changed environment settings after this
    agent started. It may not have them until the environment is replaced.
    Replacing the environment may discard uncommitted work."
  - `envPanelDismiss`: "Dismiss".

This is the smallest change that resolves each cause. It reuses the existing
record write guard, the save-signal action and the existing labels.

### Review remediation

An independent review found that carrying the baseline on every resume with a
matching predecessor is unsafe: a reset deletes the environment row, and the
resume recreates it with the same ID, so the old baseline would describe a new
environment. It also found that the untracked copy pointed to a Reset control
that worktree and standalone executors do not offer.

- Task 01: claiming a reset deletes the launch records of the environment's
  sessions, and a resume into an environment the launch provisions captures a
  new baseline.
- Task 01 (QA): opening a stopped session's page starts a workspace-only
  execution that replaces the registered execution ID, which made the session
  untracked. That execution now carries the predecessor's record.
- Task 01 (rebase): upstream's workspace-slot freshness change carries the
  record only for a reattached agent process, because a replacement process
  gets current values merged over a possibly reused environment where removed
  keys can remain. A replacement, and a workspace-only execution, now carry the
  record as differences-only: a verified difference survives, but a match is
  never reported as current.
- Task 01/02 (rebase): upstream reports a still-declared unbound workspace slot
  as unknown with Retry. The pending response now marks untracked sessions
  explicitly, and the client shows untracked only for that flag.
- Adjacent fix: the phone sessions sheet's New session button, which the
  untracked copy points to, is now a 44px touch target.
- Task 02: the untracked copy says the session can't be compared, recommends a
  new session, and mentions Reset environment only where Executor settings
  offers it. A successful reset clears that environment's save signals and
  re-checks freshness. A save with no environment sets no signal. Toolbar links
  and notice actions get 44px targets on phone widths as well as coarse
  pointers. The E2E warm-resume step asserts a changed execution ID and a new
  recorded pending answer, and the Dismiss step verifies without a reload.

- Task 02 (test feedback): after a resume, undoing the change answers untracked,
  but the client kept the last known warning, so chat showed the unverified
  warning with no Dismiss until a reload. An untracked answer now clears it.
  Failed and inconclusive checks still keep it.

- Task 01 (PR review): claiming a reset deleted the records even when the reset
  then failed, so they are now deleted only after a reset that keeps the
  environment succeeds. A Kubernetes Sandbox reset keeps the environment row, so
  the next resume never captured a baseline; a replacement Pod now marks the
  launch as provisioned. Differences-only records get their own version so an
  older backend cannot report them as current, and an answer for an execution
  replaced mid-check is inconclusive.

## ASCII UI preview

Structural requirements: no Retry in untracked; Dismiss only in saved mode;
visible scope text on both Settings links. Spacing is illustrative.

UI-01: Environment panel, session without a usable record (desktop dock)

```text
Before
+------------------------------------------------------------------+
|                                                      [ext]  [ext]   |
| Environment status is unknown. Retry to check which ...  Retry   |
| Launch environment (i)                                           |

After
+------------------------------------------------------------------+
|                       [ext Workspace secrets]  [ext Global secrets]  |
| Kandev can't compare this session's environment with your       |
| current settings, so it can't tell whether the agent has your   |
| latest changes. To track changes, start a new session. If       |
| Executor settings offers Reset environment, resetting also works |
| but may discard uncommitted work.                                |
| Launch environment (i)                                           |
```

The failed-check state (`unknown`) keeps its current copy and Retry.

UI-02: Chat notice after saving a binding, no verified comparison (desktop)

```text
Before
| The agent may need a fresh environment. The last warning could |
| not be verified. Replacing ... uncommitted work.  View environment |

After
| You changed environment settings after this agent started. It    |
| may not have them until the environment is replaced. Replacing   |
| the environment may discard uncommitted work.                    |
|                                  [View environment]  [Dismiss]   |
```

Phone: same content. The toolbar links wrap below the chips if they do not
fit. Links and notice actions use 44px touch targets on phone widths and coarse
pointers (`max-md:` and `pointer-coarse:` minimum height and width).
The notice actions wrap under the text, as the existing notice already does.

## Tests

| AC | Evidence |
| --- | --- |
| AC-WORKSPACES-TASK-ENV-MANAGER-010.1 | `launch_environment_replacement_test.go` / `TestReplacementResumeKeepsVerifiedDifferenceWithoutCertifying`, `TestWorkspaceExecutionKeepsVerifiedDifferenceWithoutCertifying`; `launch_environment_resume_test.go` / `TestResumeIntoProvisionedEnvironmentCapturesCurrentBaseline`; executor resume provisioning test |
| AC-WORKSPACES-TASK-ENV-MANAGER-010.3 | `session_launch_environment_test.go` / `TestTaskEnvironmentResetClearsLaunchRecordsOnlyOnRequest`; `environment-apply-actions.test.ts` / reset clears save signals |
| AC-WORKSPACES-TASK-ENV-MANAGER-010.3, 010.5 | `environment-pending.test.ts` / untracked vs unknown; `environment-panel.test.tsx` / untracked has no Retry |
| AC-WORKSPACES-TASK-ENV-MANAGER-010.6 | `environment-pending.test.ts` / saved vs unverified mode; `composer-status-notices.test.tsx` / Dismiss clears save signal, no Dismiss for verified pending |
| AC-WORKSPACES-TASK-ENV-MANAGER-010.5, 010.6 | `task-environment-freshness.test.ts` / untracked drops an earlier warning; failed and inconclusive checks keep it |
| AC-WORKSPACES-TASK-ENV-MANAGER-008.5 | `environment-panel.test.tsx` / toolbar links have visible scope text |

## E2E tests

| Flow | AC | File / project |
| --- | --- | --- |
| Untracked state without Retry, then failed check with Retry -> current | 010.3, 010.5 | `e2e/tests/task/task-environment-freshness-flows.ts` `runFreshnessIdentityJourney` via `task-environment-panel.spec.ts` (chromium) and `mobile-task-environment-panel.spec.ts` (mobile-chrome) |
| Save a binding with untracked status -> saved notice -> Dismiss | 010.6 | same flows file, new `runFreshnessSavedNoticeJourney`, both projects |
| Warm resume keeps the verified pending warning (`data-state="pending"`), with a changed execution ID and a new recorded pending answer | 010.1, 010.2 | existing `runFreshnessWarningJourney`, tightened assertion |
| Save a binding -> warm resume -> remove it -> saved notice -> Dismiss | 010.5, 010.6 | `runFreshnessRevertAfterResumeJourney`, both projects |
| Toolbar links show scope text | 008.5 | assertion inside the identity journey, both projects |

## Work orders

- [x] [Task 01: Carry the launch baseline across warm resume](task-01-warm-resume-baseline.md)
- [x] [Task 02: Explain untracked status and make the saved notice dismissible](task-02-untracked-status-ui.md)

## Verification results

- `go test ./internal/agent/runtime/lifecycle/ ./internal/task/repository/sqlite/ -count=1`: pass. `-trimpath` runs crash in cgo from a cached artifact; that is unrelated to this change.
- `go test ./internal/agent/handlers/ -count=1`: pass. `scripts/lint-go-changed`: 0 issues.
- `pnpm exec vitest run components/task/environment components/task/chat lib/state`: 450 files, 4841 tests pass.
- `pnpm run typecheck`, `pnpm run lint`, `pnpm run i18n:check`, `make fmt`: pass, no formatting changes.
- `pnpm e2e:run --project chromium tests/task/task-environment-panel.spec.ts`: 13 passed.
- `pnpm e2e:run --project mobile-chrome tests/task/mobile-task-environment-panel.spec.ts`: 13 passed.
- `node scripts/validate-public-docs.mjs`, `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`: pass.

## Risks

- A short window between execution registration and the record write can still
  answer `recorded=false` on a fresh launch. Untracked has no Retry, but
  identity-change, visibility and panel-activation refreshes re-query. Task 02
  verifies that untracked can become current through an automatic refresh.
- The previous package removed local dismissal on purpose. The new Dismiss
  applies only to the unverified save signal and never hides a verified
  difference (AC-010.2, AC-010.6).
- Existing E2E `runFreshnessIdentityJourney` encodes `recorded=false` -> unknown
  with Retry. Task 02 rewrites that expectation.
