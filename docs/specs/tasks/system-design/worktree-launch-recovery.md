---
status: current
system: tasks
requirements:
  - REQ-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-004
created: 2026-12-03
updated: 2026-12-03
owners:
  - kandev
---

# Worktree Launch Recovery System Design

## Purpose

This design covers abandoned materialization claims and interrupted Worktree
launches. It extends the [launch failure recovery design](task-launch-failure-recovery.md).

## Abandoned materialization recovery amendment (2026-10-12, draft)

REQ-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-004 maps to this section. Delivery:
[environment failure recovery package](../../../plans/upstream-environment-failure-recovery/plan.md).

### Problem

An early launch error once left an abandoned `creating` claim or a bare
`failed` environment. Starts returned `workspace_preparing` or
`workspace_reuse_unsafe` until a reset.

### Claim release by the owner

The owner releases its own claim when it gives up. Release uses one conditional
repository write, `FailTaskEnvironmentMaterialization(sessionID)`,
that changes the row to `failed` and clears the claim only while the row is
still `creating` and still owned by that session. The existing
`markTaskEnvironmentMaterializationFailed` path and the inline `LaunchAgent`
error branch use the same write, because a full-row update could otherwise
overwrite a claim that another session re-elected meanwhile.

Release points:

- `LaunchPreparedSession` releases the session's claim on error only after the
  session snapshot read under its launch lock proves membership in the supplied
  task. A failed initial lookup or foreign-task request has no release authority.
  Release remains inside that lock. `ErrExecutionAlreadyRunning` and a
  superseded cancellable resume preserve the current claim. A committed
  re-election followed by a failed environment reload still releases the claim
  after session ownership has been established.
- The `startTask` early-return helper releases the claim of a session that this
  start created, for ordinary and ephemeral tasks alike, unless the error is
  `ErrCeilingLaunchDeferred`. A session reused by the start keeps its claim.

Release never changes session state. Kanban sessions keep their current
`CREATED` behavior, and Quick Chat keeps its existing typed failure transition.

### Abandoned claims

The election treats a `creating` claim as abandoned when the owner session is
missing or terminal, which is the current rule, or when the environment row was
last updated before the launch budget and the owner is not live. Lifecycle
preparation and each launch phase have separate bounds, so the budget is
`constants.SetupScriptTimeout` plus `constants.AgentLaunchTimeout` plus the
five-minute allowance that the orphaned-session reconciliation already uses
(30 minutes with default settings). The sum saturates at the maximum duration
for accepted extreme preparation settings; arithmetic overflow must never
shorten the owner's budget. A live owner is a session in `STARTING` or
`RUNNING` with an `executors_running` row. A launch that is still preparing after
the budget is treated as abandoned; the race rules below keep it from
publishing over the new owner.

The predicate runs only inside a binding transaction. A process restart, a
start path that never reached a release point, and any other cause that leaves
the owner silent are all detected the next time a start needs the environment.
No background sweep or configuration setting is added.

### Re-election

`reelectTaskEnvironmentMaterializationTx` hands an environment to a new owner in
the caller's transaction. Its conditional update accepts exactly two rows:

- a `failed` row with an empty claim and no physical evidence; or
- a `creating` row whose claim is still the abandoned owner read by the same
  transaction.

Physical evidence includes a workspace path, a recorded Worktree preparation
root, a container ID, a sandbox ID, or a non-deleted repository row. Retained
Kubernetes metadata also counts without recorded control credentials. Only a bare Kubernetes row with
empty metadata is eligible. The update sets `creating`, stores the
new owner, clears container and sandbox handles and their secret references, and
updates `updated_at`. It keeps the environment ID, so the shared group pointer,
sessions that reference the row, and recovery claims keep their identity.

Callers:

- The task-local binding re-elects instead of returning `workspace_reuse_unsafe`
  for an abandoned `creating` row and for an eligible `failed` row. An abandoned
  row with physical evidence keeps the current behavior: it becomes `failed` and
  the binding returns `workspace_reuse_unsafe`.
- The shared-group binding applies the same rule to the group's environment.
  The group pointer keeps naming the row, so other members observe
  `workspace_preparing` while the new owner prepares it.
- `LaunchPreparedSession` re-elects an eligible `failed` environment of the same
  task for the session that it launches. It uses a standalone transaction that
  takes the task cleanup barrier and recovery-claim admission. A failed foreign
  environment (`inherit_parent` or `shared_group`) is never re-elected by the
  child. A launch meeting
  `AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-003.5` claims its own environment
  before allocation (see [additional-session workspace reuse](additional-session-workspace-reuse.md)).
  Other starts stay fail-closed.

Every caller runs after `taskCleanupBarrierLocked` and
`recoveryclaim.EnsureAvailableTx`, so a deleting task or a held recovery claim
still fails the binding.

### Races

PostgreSQL release, binding, launch re-election, and finalization share the
transaction advisory namespace `task-environment-materialization:<environmentID>`.
Identity-only queries discover the lock target; they do not authorize a mutable
state transition. Acquire the owning task row before the environment lock, then
read current status and materializer in a separate READ COMMITTED statement.
Shared bindings acquire requester, group-owner, and environment-owner task rows
in sorted order before any environment lock. Recheck identity after waiting and
fail closed if it changed rather than extending the task lock set out of order.
SQLite retains its existing single-writer serialization. Cleanup and recovery
admission remain mandatory before a binding, re-election, or publication write.

Exactly one conditional update wins. A binding that loses returns the current
state error: `workspace_preparing` while the winner prepares. A launch that loses
reloads the row: a `creating` row owned by another session is awaited with
`waitForTaskEnvironmentReady`, a `ready` or `stopped` row is adopted, and any
other state fails closed.

A former owner that was re-elected away cannot change the row. Its failure write
matches no row. Before publishing readiness, `persistTaskEnvironment` refuses a
launch that started as the initial materializer when the fresh row is no longer
claimed by that session. `FinalizeTaskEnvironmentMaterialization` already
requires the current claim. The refused launch fails through the normal launch
failure path, and its partial runtime is stopped by the existing cleanup.

### Boundary with explicit retry

Failures stay visible and the `session.ensure` latch is unchanged. Only Retry,
a new session, `spawn_session_kandev`, or a workflow or automation start can
re-elect. A task-local failed environment without consumers can be replaced.

### Retain and replace an unusable environment

Task-local worktree starts and terminal resumes can retire failed physical
environments and reserve replacements. Election binds the requester before
materialization and checks task/materialization locks, generation, session
state/binding, cleanup, and recovery claims. Materializers, live consumers,
inherited owners, and other executor types retain reset guidance.

Retirement preserves IDs, inventory, files, and historical bindings. Preflight
inspects only its selected successor. Canonical queries, uniqueness, and startup
healing exclude retired rows; by-ID reads retain history. Allocation excludes
recorded roots. Inventory and publication use saved roots and environment IDs.
Cached and explicit-ID checkouts must match the selected environment.

Retries settle abandoned claims. A fresh terminal owner's claim survives until
a later completion or launch-budget expiry. Failed successors retain consumer
guards. Every preflight exit, including errors and capacity deferral, releases
its captured unused claim after workspace admission. Release fences environment,
owner, generation, and timestamp, and locks the PostgreSQL owner row against
startup. Started sessions, live executions, and renewed claims remain untouched.
Post-commit reload errors use the same release. Cleanup never resets inventory,
mutates inherited owners, or settles historical outcomes.

### Interaction with workspace election waits

A binding that loses election can wait for the winner. If the winner becomes
failed, the wait ends with the existing refusal. The next start re-elects.

### Workspace requests during initial launch

For AC-004.12, `validateBoundWorkspaceEnvironment` marks a refusal for a
`creating` environment and retains `ErrSessionWorkspaceNotReady` for callers.
`coalesceSessionLaunch` re-enters the same session slot when it receives this
result from a workspace-only operation. The caller's context bounds its wait.
Creating-environment refusals do not consume the recovery-admission retry
budget. The next launch owner runs normal admission. Concurrent launches share
that result. A launch error follows the existing settlement rules.

### Bounded host Worktree submodule preparation

AC-004.13 uses a 90-second child context inside `worktree.initSubmodules`.
Start the budget before sparse submodule discovery and Git throttle admission.
Use the child context for both command construction and execution. Keep the
parent context for registration. Preserve the existing transport restrictions,
SSH credential scope, sparse selection, and git-crypt checkout order.

The managed Git runner terminates the owned Unix process group or Windows Job
Object and bounds output drain. The manager waits for that cleanup before it
leaves the Git step. Register one timeout warning through the existing log path.
An expired child deadline is non-fatal. Parent cancellation still follows the
existing operation failure and cleanup paths. The shared lifecycle context
keeps its caller-independent lifetime.

### Checkout registration interruption

AC-004.14 applies at the worktree store write and at initial environment
finalization. `ErrEnvironmentNotResolved` can defer canonical registration until
`persistTaskEnvironment`. A cache entry or creation callback alone gives no
durable registration authority.

For the worktree store path, keep the exact fresh checkout identity until the
write outcome is known. On interruption, use a short independent context for
readback and any compensation. Use the existing repository and target-path
lock order. Read the selected slot by environment, repository, and branch key. Compare
the stored worktree ID with the attempt ID. If the registration committed, preserve its checkout. If readback
cannot determine the outcome or finds a newer claim, preserve the checkout.

Compensate only a confirmed failed insert for a checkout that this attempt
created and still owns. Verify the pinned path, reciprocal Git metadata, ref,
and clean status, including untracked and ignored files. Use a removal path that refuses to discard changes. Preserve the checkout
when inspection or safe removal cannot complete. Keep the original error and report any cleanup
error. Evict only the compensated checkout's cache entries. Keep branch refs
and preserve conflicting or retained checkouts. Any later retry must still
pass the existing path and branch checks.

### First materialization across backend restart

AC-004.15 uses the task environment as the durable owner of a preparation root.
See [the decision](../../../decisions/2026-12-03-record-worktree-preparation-root.md).
Before any checkout mutation, save the validated, allocated task root in a
nullable `worktree_preparation_root` field. Limit the write to an elected
task-local host Worktree materializer. Recheck the environment ID, task,
owner generation, and current session claim under the existing task,
environment, cleanup, and recovery barriers. The same owner can retry the same
write. Conflicting claims or roots stop before filesystem mutation.

The field describes a possible filesystem effect. It grants no checkout or
runtime authority. Exclude it from working-directory and readiness projections.
Keep it separate from `workspace_path` and canonical repository inventory.
Clear it in the same transaction that publishes canonical inventory and
readiness. If preparation fails, clear it only after the current owner proves
that its operation ended and the root has no remaining checkout or user files.

On an uncertain outcome, retain the root as physical evidence. Apply the
existing abandonment rules and AC-004.11 replacement guards. A successor
reserves a different root under the current ownership transaction. The old
record retains the root across restart. Include that root in retained path
protection and in the allocation exclusion set. Keep tracked, untracked, and
ignored files and refs in place. A former owner cannot clear the evidence,
register a checkout, or publish readiness after replacement.

Use the existing session recovery actions and error projection. Legacy
checkouts without this evidence remain subject to guarded inventory repair.
A named branch and successful Git inspection alone grant no authority.

### Verification

- Repository tests cover release by the owner only, abandonment by terminal,
  missing, and stale owners, protection of live and young owners, re-election
  of eligible `failed` rows, fail-closed rows with physical evidence, shared
  groups, the cleanup barrier and recovery claims, and single-winner races.
- Executor tests cover release on early launch errors, preservation on
  `ErrExecutionAlreadyRunning`, launch-time re-election, the lost-race outcomes,
  the `inherit_parent` refusal, and the refused publication by a former owner.
- Orchestrator tests cover release by `startTask` for created sessions and
  preservation on `ErrCeilingLaunchDeferred` and for reused sessions.
- MCP handler tests cover the reset guidance for a `failed` environment with
  physical evidence.
- PostgreSQL 16 and 18 run actual multi-connection lock-wait tests for release,
  local/shared binding, launch re-election, and finalization. State and owner
  replacements while blocked must be observed after admission. A refused former
  owner's finalization must roll back its inventory deletion and replacement.
  Shared-group ownership round trips through the real INTEGER schema on both
  versions. CI guards against skipped or unmatched PostgreSQL 18 tests.
