---
status: current
system: executors
requirements:
  - REQ-EXECUTORS-K8S-FAILURE-RECOVERY-001
  - REQ-EXECUTORS-K8S-FAILURE-RECOVERY-002
---

# Kubernetes Failure Recovery Design

## Boundary

Implements [retained failure recovery](../requirements/kubernetes-failure-recovery.md)
within the existing [resource ownership decision](../../../decisions/2026-08-24-kubernetes-executor-resource-ownership.md).
No new storage, credential rotation, public endpoint, or resource ownership rule
is needed. The foundation's inventory and identity checks remain authoritative.

## Failure teardown

`handleRecoverableFailureLockedState` currently schedules
`cleanupAgentExecution`, which calls `StopExecution` with reason `agent completed`
and `force=true`. Kubernetes interprets force as destructive Pod/PVC teardown;
`StopAgentWithReason` subsequently deletes authentication and bootstrap secrets.
The recoverable task state and retained inventory then disagree with reality.

Use a distinct semantic reason for recoverable agent-failure teardown. Keep the
existing exact-execution ownership claim and activity retirement. Do not globally
change the shared cleanup helper's force setting: it also serves terminal,
orphan, and stale-resume callers.

At the lifecycle boundary, use the recorded execution runtime to make this
specific reason non-destructive for Kubernetes, whether the established
execution originated from a fresh launch or a resumed session. Stop the failed
agent through agentctl with a bounded cleanup context, close local connections,
and release the in-memory execution slot. Preserve authoritative runtime
inventory and both secret references and values. Other runtimes retain their
existing force behavior. Explicit destructive reasons retain priority.

The existing failed-resume-bootstrap retention path in
`manager_kubernetes_resume_bootstrap_cleanup_test.go` provides the nearest
pattern. Startup authentication and managed-NPM failures carry the bootstrap
stop reason, so resumed startup retains resources while fresh-launch rollback
remains destructive.

## Startup after recoverable teardown

For AC-EXECUTORS-K8S-FAILURE-RECOVERY-001.2, a verified Pod can retain its
workspace after the session agent has been removed. Query the recorded instance
through the authenticated controller with GetInstanceExact, including after
token refresh. Only an explicit instance-not-found response proves the instance
is gone. A generic HTTP 404, missing Pod or PVC, or failed request leaves the
recovery guard in place. For a waiting session with no delivery recovery
source or a settled delivery, use the existing owner-checked repair
before releasing the guard. Resume reuses the retained workspace.

## Concurrency and failure handling

Retain the exact `(session, execution)` teardown claim and stale-event guards.
Failure cleanup and a subsequent resume must be ordered so predecessor cleanup
cannot tear down the newly attached execution or its shared retained Pod. Cover
this ordering with a blocked-stop test, including synchronous `on_agent_error`
restart. Run cleanup and its subsequent workflow callback together after releasing
the session guard, on a service-owned worker: lifecycle failure publication can
hold the prompt lock until its subscribers return. Do not add a session-wide
lock across callbacks that reacquire it. A repeated recoverable stop for an
execution no longer tracked in memory must not enter destructive persisted
Kubernetes cleanup.

Keep secret lookup failures fail-closed in `resolveLaunchAuthToken`.
Regenerating a secret would not restore a deleted PVC or authenticate to an
already-running agentctl. Do not silently migrate broken historical sessions.
Cleanup errors release only the exact failed teardown claim so a later attempt
can retry; they suppress workflow dispatch. A successful teardown records
completion on its claim, allowing workflow redelivery without repeating cleanup.
An in-flight duplicate cannot dispatch ahead of the owning cleanup. An already
absent execution is a successful cleanup outcome.

Recovery workers share the dynamic-successor cancellation context and wait group.
Shutdown rejects new workers, cancels active work, and drains within the existing
shutdown bound. Workflow recovery checks cancellation after cleanup and receives
the worker context, so a stop finishing during shutdown cannot start Resume.

## Resume environment sources

Criteria .6-.8 use the authoritative `executors_running` profile identity.
`applyRecordedKubernetesExecutorConfigToResumeRequest` restores current executor
connection settings and immutable recorded workload metadata, then calls
`restoreKubernetesProfileEnvironment` to load `ProfileEnvVars` and the current
`remote_auth_secrets` selection from that recorded profile. The mutable session
profile selection and current profile workload configuration cannot replace the
recorded runtime snapshot. The remote-auth selection is set before persisted
running metadata is merged, so an empty current selection cannot restore an old
binding. See [remote credential resume](resume-remote-auth.md#current-kubernetes-profile-selection).
Resume also restores the session's `ExecutorProfileID` before the existing
guarded full-row persistence, so `configureExistingWorkspace` and the lifecycle
`ExecutorProfileEnvForSession` reader use the same profile on later starts.

The environment definitions flow through `resolveLaunchEnvironment` to the
existing lifecycle launch checkpoint. Literal and secret-reference definitions
remain distinct; this helper copies remote-auth selection IDs but does not
resolve secret values or change environment-definition precedence. Current
profile environment edits therefore apply to resumed processes.
`ErrExecutorProfileNotFound` or an absent profile returns no definitions;
other repository failures and executor ownership mismatches return an error.
No missing profile is replaced with a different profile.

## Active tunnel refresh

`REQ-EXECUTORS-K8S-FAILURE-RECOVERY-002` covers an execution still tracked
by the manager. Background polling and on-demand status reads enter
`pollOneRemoteStatus`. The first caller runs the per-execution refresh under
its five-second attempt context, bounded by its caller. Concurrent callers
share the result through `remoteRefreshGroup.Do`. Canceling a waiter does
not cancel the leader. A failed leader leaves a later poll free to retry.

After checking the recorded Pod, storage, restart count and auth-volume state,
`inspectKubernetesRefresh` probes the cached client only for an unchanged
process. Give that single `Health` call a child context with half the remaining
time, capped at half of `remoteStatusAttemptTimeout` (2.5 seconds, also the
default without a deadline). Cancel the child promptly. This split leaves a
comparable window for credential preparation and verification even when
inspection consumed part of the attempt. A delayed success within the window
retains the client and forward and permits the existing runtime credential
update. A response slower than the window can trigger reattachment.

Check the parent for cancellation before proceeding. On probe error or child
timeout with a live parent, use that original parent for
`connectKubernetesRefresh`, including session-auth exec, control connection,
instance validation and candidate health. Retain the selected transport,
[task-owned identity](../../../decisions/2026-09-21-kubernetes-task-pod-ownership.md)
and legacy checks. A timeout alone supplies no evidence of a process restart,
missing instance or permission to replace compute. Keep the restart and
missing-Pod paths independent.

Keep the candidate private until the existing manager persistence and
`Commit` sequence succeeds. A stale session fails the executor's identity
check. On failure before publication, restore prior inventory and URL as
applicable and `Abort` the candidate. Only a successful handoff retires the
previous forward. Preserve the existing durable persistence and rollback
contexts even when polling ends. Exercise a stalled request, a delayed 200,
leader cancellation and a rejected commit after staging.

## Validation

Map criteria .1-.3 to orchestrator failure-handler, teardown ownership, and
lifecycle tests. Verify .4 with existing exact Kubernetes cleanup tests plus
explicit destructive-stop controls. Verify .5 with secret-store missing/error
tests. A Kind scenario must write a workspace sentinel, inject an agent error,
resume, and prove unchanged Pod/PVC identity and sentinel contents. Repeat after
a backend restart; archive at the end to prove cleanup remains available.

No rendered interface changes are required. The existing Resume control is the
user-visible entry point. The separate error-UI task owns presentation changes.

`TestKubernetesResumeRestoresRecordedProfileEnvironment` covers .6 and .8,
including a conflicting session profile, unresolved secret references, and an
unchanged workload snapshot. `TestKubernetesResumeProfileEnvironmentFailures`
covers .7 with deleted, absent, lookup-error, and foreign-executor cases.

## Implementation plan

[Kubernetes recoverable failure cleanup](../../../plans/kubernetes-recoverable-failure-cleanup/plan.md)

[Resume profile environment repair](../../../plans/kubernetes-resume-profile-env/plan.md)
