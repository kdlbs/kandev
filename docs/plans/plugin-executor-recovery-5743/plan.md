---
created: 2026-12-05
status: implemented
requirements:
  - REQ-EXECUTORS-PLUGIN-002
  - REQ-EXECUTORS-PLUGIN-004
  - REQ-EXECUTORS-PLUGIN-005
  - REQ-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-002
  - REQ-PLATFORM-DURABLE-RESTART-RECONCILIATION-001
system_design:
  - ../../specs/executors/system-design/remote-executor-plugins.md
  - ../../specs/tasks/system-design/task-launch-failure-recovery.md
  - ../../specs/platform/system-design/durable-restart-reconciliation.md
legacy_specs: []
---

# Plugin executor recovery

## Overview

Resume sessions in their recorded plugin environments, preserve task state
when a secondary launch fails, and explain failed recovery attempts. Start
with the retained launch path, then fix synchronous failure projection and
the recovery refusal. Each work order can be verified on its own.

The report covers plugin boot failure, a guard that stays held, a refused
secondary launch, and a resume that fails with a missing clone URL. [Issue #5743](https://github.com/kdlbs/kandev/issues/5743)

## Scope

### In scope

- Resume into an authenticated retained plugin environment without another
  repository materialization.
- Apply the primary-session check when a synchronous launch records task failure.
- Report the latest failed plugin recovery attempt with a retryable session
  error and a warning that names the failing stage. This addresses the boot
  failure report through its requested provider-unavailable message.

### Out of scope

- Automatic retry of the initial plugin process activation.
- Operator guard inventory and per-session release. [Issue #5304](https://github.com/kdlbs/kandev/issues/5304)
- Checkout verification for a retained plugin environment and workspace sharing
  across plugin sessions.

## Investigation

The checkout at `2a4d40663ad3` includes the stopped-agent recovery from
[#5422](https://github.com/kdlbs/kandev/pull/5422) and the retryable refusal
handling from [#5740](https://github.com/kdlbs/kandev/pull/5740).

1. Task environment finalization clears the materializer session ID when the
   workspace is ready. `prepareResumeRepositorySettings` marks the request as
   requiring reuse. `applyResumeCloneURL` then skips clone URL lookup.
   `reconcileLaunchWorkspace` projects the primary repository after a successful
   plugin attach. Its missing URL error triggers rollback.
2. A new session has no previous execution of its own. The reported retained
   attach fails the identity check before it can borrow the primary session's
   resource. `handleLaunchFailure` records the failure and calls
   `updateTaskState` without testing primary ownership. Early launch failure
   already uses a primary-aware update.
3. `StartActivePlugins` records an initial spawn failure as `error`. The plugin
   runtime starts crash supervision after a successful initial handshake.
   An unavailable provider leaves the exact remote owner pending for the
   60-second retry loop. Once a provider returns an attachment, failures in
   authenticated proof or registration currently appear at debug level.
4. Production starts with deferred remote recovery. The synchronous startup
   count can be zero while live plugin owners remain queued for later retries.
   Guards exist in memory for one backend process. The issue's count and
   historical UI text leave the exact post-enable blocker unresolved. A fresh
   refusal and its session-scoped warning will identify that stage.

## Technical approach

- Gate repository projection in `retained_launch_workspace.go` on the same
  required-reuse flag that selects authenticated attach in `executor_plugin.go`.
- Use the task service's `UpdateTaskStateIfPrimarySessionState` for synchronous
  runtime launch failure. The service publishes `task.state_changed` when the
  state changes. The existing failure callback considers a later transient
  failure from the current primary even when the task was already FAILED.
- Use the existing single-record plugin recovery routine in the periodic retry
  so it can report the error directly. Keep one failed stage on the pending
  entry. Use it for the warning and the optional reason in the existing
  retryable guard response.

| Runtime and path | Evidence required | Result |
| --- | --- | --- |
| Plugin remote, retained reattach | Same session, recorded handle and execution, authenticated agentctl | Reuse the checkout. Apply the existing refusal when attachment cannot prove the identity. |
| Plugin remote, fresh launch | Admitted isolated environment and cloneable repository | Materialize the primary repository through agentctl. |
| Plugin remote, restart recovery | Exact current owner and authenticated proof or a supported settlement | Retry while evidence is incomplete. Report the latest failed stage. Release only after the existing disposition is proved. |
| Remote Docker, retained reattach | Its existing retained workspace and checkout proof | Verify and rescan through the current path. |

## ASCII UI preview

UI-01 is the message inside the existing session recovery card or stopped
banner after a refused Resume. Desktop and phone use the same order within
their own chat layout. The text is illustrative.

```text
Before, after any retryable refusal
  Kandev is checking the agent after a restart.
  Wait for this check to finish before resuming.
  [Resume]

After, recorded provider unavailable
  The executor plugin was unavailable during recovery.
  Kandev will retry.
  [Resume]

After, another recovery step failed
  The last recovery attempt failed.
  Kandev will retry.
  [Resume]
```

Keep the status above Resume. On phones, let it wrap in the existing single
chat scroll region and keep the current touch-sized Resume action. The existing
status announcement reads the localized message. This view covers
`AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.9`.

## Tests

| Criteria | Evidence planned |
| --- | --- |
| `AC-EXECUTORS-PLUGIN-002.3`, `AC-EXECUTORS-PLUGIN-004.1`, `AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.6` | Add `TestPluginRemoteLaunchReconcilesWorkspace`. Run existing retained attachment and Remote Docker verification tests as controls. |
| `AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-002.2`, `AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-002.9` | Add `TestExecuteWithProfile_LaunchFailureRequiresCurrentPrimary` and `TestLaunchSession_SecondaryRefusalPreservesPrimaryTask`. Extend the existing transient launch retry test with an already FAILED primary case. |
| `AC-EXECUTORS-PLUGIN-004.1`, `AC-EXECUTORS-PLUGIN-005.4`, `AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.7` through `.9` | Add `TestPluginRemoteRecoveryRefusalReportsLatestFailure` and `TestExecutorProviderProfileForRecovery_ReportsUnavailableInstallation`. Run existing Resume and peer queue regressions. |

## E2E tests

The existing startup guard case in `session-error-recovery-ui.spec.ts`
(`chromium`) and `mobile-session-error-recovery-ui.spec.ts` (`mobile-chrome`)
exercises both new refusal reasons and reload. Both cases passed. The Go tests
in work orders 01 and 02 cover the launch and task state behavior at the
backend entry points.

## Work orders

- [x] [Task 01. Reuse the retained plugin checkout](task-01-retained-plugin-checkout.md)
- [x] [Task 02. Preserve task state for a secondary launch failure](task-02-secondary-launch-failure.md)
- [x] [Task 03. Report failed plugin recovery attempts](task-03-plugin-recovery-diagnostics.md)

## Verification results

Temporary Go overlays on `2a4d40663ad3` reproduced three failures.

- `TestIssue5743PluginWorkspaceProjection` failed only for required reuse.
  Both fresh launch cases passed. The proposed reuse check passed all three
  cases in an overlay, along with three retained-workspace verification tests
  and the stopped-plugin startup control.
- `TestIssue5743SecondaryLaunchFailurePreservesPrimaryTask` received the
  reported refusal at the executor boundary. The primary stayed waiting and
  the task incorrectly changed from IN_PROGRESS to FAILED.
- `TestIssue5743PluginRecoveryWarnsForFailedProof` observed a retry for an
  exact plugin owner and a retained guard. It found no warning for that
  session at the default log level.

Existing tests passed for plugin boot failure reporting, retained checkpoint
retry, stopped plugin startup, and retryable WebSocket conflicts. The review
follow-up also passed the existing transient launch retry, Quick Chat failure,
primary task-state event, and superseded-primary repository tests.

The specification catalog, linter, and PR documentation coverage evaluator
validated this design package.

Implementation and review fixes are complete. The work-order verification
commands passed for the retained launch, primary-aware failure handling,
prepared secondary starts including completed-task refusal, task-state service
events, peer message queue fallback, and plugin recovery diagnostics (including
the race detector case).
Frontend recovery guard tests, the i18n check, chromium and mobile-chrome
startup-guard E2E cases, and documentation validators passed.

## Risks

- A reuse request relies on the existing authenticated attach. Its identity
  checks protect the recorded environment before repository projection runs.
- The task-state decision must be atomic against primary-session promotion.
  A callback that reads the primary flag before an unconditional write leaves a race.
- Retry diagnostics must use the current owner. Treat ambiguous provider
  evidence as unresolved and keep it outside any automatic release decision.
