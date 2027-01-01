---
id: "02-kubernetes-refresh"
title: "Reserve time for verified Kubernetes reattachment"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-K8S-FAILURE-RECOVERY-002
acceptance_criteria:
  - AC-EXECUTORS-K8S-FAILURE-RECOVERY-002.1
  - AC-EXECUTORS-K8S-FAILURE-RECOVERY-002.2
  - AC-EXECUTORS-K8S-FAILURE-RECOVERY-002.3
system_design:
  - ../../specs/executors/system-design/kubernetes-failure-recovery.md
---

# Task 02 · Reserve time for Kubernetes reattachment

## Summary

A blocked cached health request can spend the entire refresh deadline before
session-auth exec begins. Bound this probe and preserve the original attempt
for reattaching to a verified running instance.

## In scope

1. Write `TestKubernetesRefreshCachedProbe` first. Use `newTaskPodFixture`
   with two sessions and replace only the first cached client with one
   targeting `httptest.NewServer`. Signal receipt of `/health`, then wait
   on request cancellation. Keep fresh routes healthy. Run
   `RefreshRemoteInstance` with `remoteStatusAttemptTimeout` and the original
   session metadata. Expect the current code to return a deadline error with
   no candidate. Use barriers and bounded cleanup, avoiding exact elapsed-time
   assertions or dependencies on Kubernetes error wording.
2. In `inspectKubernetesRefresh`, keep inspection and restart detection in
   place. For an unchanged process use a child context for the single cached
   `Health` call. Take half the remaining parent duration, capped at half
   the five-second attempt timeout. Use the cap when no deadline exists.
   Cancel the child immediately after the call. Propagate parent cancellation
   before probing or starting reconnect. A child timeout with a live parent
   follows the existing dead-client path with that parent.
3. Exercise the existing staged handoff through `applyTrackedRemoteRefresh`
   in `TestKubernetesRefreshRejectedCommit`. Reject commit after inventory
   preparation but before publication, using the existing commit callback
   boundary. Verify rollback, candidate cleanup and a successful later attempt.
   Retain the manager's bounded durable persistence and rollback behavior.

## Out of scope

No change to the poll period or overall attempt deadline, other providers,
launch, restart detection, authentication, cluster transport, resource
creation policy, agent process management or status UI. No duplicate probe
worker, background reconnect or extra retries.

## Acceptance

1. A stalled probe is canceled while the parent remains live. The fresh
   authenticated route reaches the same Pod UID, task, session, instance and
   workspace. Commit installs a healthy client and closes the old forward.
   Preserve sibling access and creation/handshake counts. A transport-only
   reattach must not reconfigure or start the agent.
2. A delayed 200 (exercise a one-second delay under the normal five-second
   budget) keeps the client and forward without reconnect work. Canceling the
   leader during the probe ends the request without opening a fresh forward.
   With a shorter parent, child expiry still leaves time for reconnect.
3. Foreign identity fails closed. Failed publication restores the previous
   client, URL and inventory, closes staged resources only and permits retry.
   A stale commit cannot overwrite a successor. Established restart and Stop
   serialization cases stay green.

## Verification

Run from the repository root. Run the first command before and after the fix.

```bash
set -e
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run '^TestKubernetesRefreshCachedProbe$' -count=1 -v)
(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle -run 'Test(KubernetesRefresh|KubernetesTaskPod|KubernetesPersistedInventory|PollOneRemoteStatus|PersistActiveKubernetesRefresh|StopAgentSerializesWithActiveKubernetesRefresh|GetRemoteStatusBySessionID|KubernetesCreateInstanceReachesAgentctlOverExecTransport|KubernetesExecTransport)' -count=1)
bash scripts/lint-go-changed apps/backend/internal/agent/runtime/lifecycle/{executor_kubernetes_refresh,executor_kubernetes_refresh_deadline_test,manager_kubernetes_refresh_failure_test}.go
git diff --check
```

## Files likely touched

Under `apps/backend/internal/agent/runtime/lifecycle/`:

- `executor_kubernetes_refresh.go`
- `executor_kubernetes_refresh_deadline_test.go` (new)
- `executor_kubernetes_refresh_stale_test.go` (new)
- `manager_kubernetes_refresh_failure_test.go` (new)

## Dependencies

None. Independent of task 01.

## Risks

The proposed split is a design choice without live latency data. A response
after the child deadline can cause unnecessary reattachment. A slow preflight
can still leave insufficient time. Keep parent cancellation distinct from
probe timeout, and retain all Pod, PVC, session and instance checks.

## Parallelism

Sequential.

## Inputs

[Recovery criteria](../../specs/executors/requirements/kubernetes-failure-recovery.md),
[refresh design](../../specs/executors/system-design/kubernetes-failure-recovery.md#active-tunnel-refresh),
`manager_remote_status.go`, `manager_kubernetes_refresh.go`,
`executor_kubernetes_shared_control.go`, `executor_kubernetes_restart_test.go`,
`executor_kubernetes_task_pod_fixture_test.go` and `manager_remote_status_test.go`.

## Results

Completed. `inspectKubernetesRefresh` now bounds only the cached health probe,
propagates parent cancellation and reuses the original parent for verified
reattachment. `TestKubernetesRefreshCachedProbe` covers the stalled probe,
delayed success, parent cancellation and a two-second parent. A separate
executor finalizer test stages competing candidates, commits one, refuses the
stale commit, aborts the loser and verifies only its resources close.
`TestKubernetesRefreshRejectedCommit` keeps the manager persistence rollback
coverage.

- `go test -trimpath ./internal/agent/runtime/lifecycle -run '^TestKubernetesRefreshCachedProbe$' -count=1` passed.
- `go test -trimpath -race ./internal/agent/runtime/lifecycle -run 'Test(KubernetesRefresh|KubernetesTaskPod|KubernetesPersistedInventory|PollOneRemoteStatus|PersistActiveKubernetesRefresh|StopAgentSerializesWithActiveKubernetesRefresh|GetRemoteStatusBySessionID|KubernetesCreateInstanceReachesAgentctlOverExecTransport|KubernetesExecTransport)' -count=1` passed.
- `bash scripts/lint-go-changed apps/backend/internal/agent/runtime/lifecycle/{executor_kubernetes_refresh,executor_kubernetes_refresh_deadline_test,executor_kubernetes_refresh_stale_test,manager_kubernetes_refresh_failure_test}.go` reported `0 issues`; `git diff --check` is clean.

## Scenario coverage

- 002.1 and 002.2 · `TestKubernetesRefreshCachedProbe` covers the stalled probe,
  delayed success, parent cancellation and a two-second parent. `TestPollOneRemoteStatusReattachesKubernetesClientWithoutRestartingAgent`
  covers agent continuity. Background and on-demand reads share the poll path
  exercised by `TestGetRemoteStatusBySessionIDRefreshesTrackedExecution`.
- 002.3 · `TestKubernetesRefreshCachedProbe` covers cancellation, and
  `TestKubernetesRefreshStaleCandidateCleanup` covers a stale commit against a
  committed successor plus loser-only resource cleanup.
  `TestKubernetesRefreshRejectedCommit` covers manager rollback, persistence
  restoration and retry. Retain
  `TestKubernetesRefreshRemoteInstanceRejectsFreshUnauthorizedOrForeignRuntime`,
  `TestStopAgentSerializesWithActiveKubernetesRefresh` and
  `TestPersistActiveKubernetesRefreshOutlivesCanceledPollContext`.
- 002.1 · `TestKubernetesTaskPodContainerRestartSharesRotatedControlToken`
  and `TestKubernetesTaskPodBackendRestartKeepsSessionInstances` guard restart
  behavior. Pause, explicit Resume and prompt replay are outside this active
  transport path, which neither schedules nor submits agent work.
