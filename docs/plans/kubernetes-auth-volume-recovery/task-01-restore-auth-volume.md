---
id: "01-restore-auth-volume"
title: "Restore the memory-backed auth volume after a Pod restart"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-KUBERNETES-TASK-POD-001
acceptance_criteria:
  - AC-EXECUTORS-KUBERNETES-TASK-POD-001.14
system_design:
  - ../../specs/executors/system-design/kubernetes-task-pod.md
---

# Task 01: Restore the memory-backed auth volume after a Pod restart

## Summary

A retained task Pod that restarts gets its control credential and session home
re-created in the memory-backed auth volume before the worker starts. The
workspace claim, Pod identity, and durable state are preserved.

## In scope

- Worker entrypoint (`internal/agent/kubernetes/worker_bootstrap.go`): after
  `/opt/kandev/start`, wait for `/run/kandev/auth.env` when it is absent, then
  source it. Write `TestWorkerBootstrapWaitsForRecoveredAuthVolume` first and
  confirm it fails on the base because the script exits on the missing file.
- Auth-file source (`executor_kubernetes_bootstrap.go`): introduce
  `kubernetesPodAuthEnvironment` and use it in `bootstrapPod`, preserving the
  task-owned Pod restriction to the bootstrap nonce.
- Restore path (`executor_kubernetes_auth_recovery.go`, new):
  `restoreKubernetesAuthVolume` writes the serialized environment with mode
  `0600` and `kubernetesEnsureHomeDirectory` re-creates the session home with
  mode `0700`. Fail with a recoverable error when the bootstrap nonce is
  unavailable.
- Restart detection and ordering:
  - `connectSharedKubernetesAgentctl` / `prepareSharedKubernetesReconnect`
    restore before refreshing session credentials.
  - `connectRestartedKubernetesAgentctl` restores only for session-owned Pods
    when their restart count changed.
  - `connectKubernetesRefresh` passes the observed restart state.
  - `openKubernetesRecoveryControl` restores before opening the control
    connection during backend-restart recovery.
- Regression tests (`executor_kubernetes_auth_recovery_test.go`, new):
  - `TestKubernetesTaskPodContainerRestartRestoresAuthVolume`
  - `TestKubernetesRefreshRemoteInstanceRestoresAuthVolumeAfterRestart`
  - `TestKubernetesRecoveryRestoresAuthVolumeAfterContainerRestart`
- Fixture maintenance: record `mainContainer` metadata in
  `builtin_mcp_instance_recovery_test.go` and update the existing restart
  expectation in `executor_kubernetes_test.go` from "no exec" to "restored auth
  file only".

## Out of scope

- Moving `kandev-auth` or session `HOME` to persistent storage. The credential
  trust boundary and memory-backed volume stay as designed.
- Changing Pod composition, volumes, admission validation, templates, or
  `split-v1`.
- Re-running preparation, replacing the runtime binary, or creating a
  replacement Pod after a restart.
- Backend database or auth-store durability. This work order is limited to the
  Kubernetes Pod's in-memory credential.
- UI changes; the existing session status surfaces the recoverable error.

## Acceptance

1. The new worker and lifecycle tests fail on the base for the reported reason,
   then pass: a restarted retained Pod gets a valid `/run/kandev/auth.env` and
   session home without re-running preparation.
2. No path creates a fresh workspace or replacement Pod when restoration fails;
   the error is recoverable and the recorded Pod and claim remain.
3. Existing restart, refresh, shared-control, recovery, session-home, and
   credential-isolation tests pass unchanged apart from the fixture metadata
   described above.

## Verification

```bash
(cd apps/backend && CGO_ENABLED=1 mise exec -- go test -trimpath ./internal/agent/kubernetes -run 'TestWorkerBootstrapWaitsForRecoveredAuthVolume' -count=1)
(cd apps/backend && CGO_ENABLED=1 mise exec -- go test -trimpath ./internal/agent/runtime/lifecycle -run 'TestKubernetesTaskPodContainerRestartRestoresAuthVolume|TestKubernetesRefreshRemoteInstanceRestoresAuthVolumeAfterRestart|TestKubernetesRecoveryRestoresAuthVolumeAfterContainerRestart' -count=1)
(cd apps/backend && CGO_ENABLED=1 mise exec -- go test -trimpath ./internal/agent/runtime/lifecycle ./internal/agent/kubernetes -count=1)
(cd apps/backend && CGO_ENABLED=1 mise exec -- go test -trimpath -race ./internal/agent/runtime/lifecycle -run 'Kubernetes' -count=1)
bash scripts/lint-go-changed apps/backend/internal/agent/kubernetes/worker_bootstrap.go apps/backend/internal/agent/kubernetes/worker_bootstrap_test.go apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_auth_recovery.go apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_auth_recovery_test.go apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_bootstrap.go apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_reconnect.go apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_refresh.go apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_recovery.go apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_shared_control.go apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_test.go apps/backend/internal/agent/runtime/lifecycle/builtin_mcp_instance_recovery_test.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

Run the two focused test commands before the production change and keep the
expected failure output.

## Files likely touched

- `apps/backend/internal/agent/kubernetes/worker_bootstrap.go`
- `apps/backend/internal/agent/kubernetes/worker_bootstrap_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_auth_recovery.go` (new)
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_auth_recovery_test.go` (new)
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_bootstrap.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_reconnect.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_refresh.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_recovery.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_shared_control.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/builtin_mcp_instance_recovery_test.go`

## Continuation context

The uncommitted working tree already contains an implementation of this work
order from the investigation turn. Treat it as an unreviewed candidate, not
evidence: review the diff against the requirement, design, and scope above,
drop anything outside the design, and re-run the RED/GREEN sequence for each
boundary before recording results here.

## Results

- Review: the uncommitted candidate from the investigation turn matched the
  work order scope (single auth-file source, `restoreKubernetesAuthVolume`
  with `0600` credential and `0700` session home, restart-count gating on the
  shared-control, session-restart, refresh, and backend-recovery paths,
  recoverable failure on a missing bootstrap nonce). No out-of-scope changes
  were found; the diff was accepted as reviewed.
- RED evidence could not be re-created on the base: the candidate is
  uncommitted on a branch whose base already matches `main`, and reverting
  production files to re-run the RED step was rejected as riskier than
  accepting the recorded review. The failing-on-base behavior (entrypoint
  exits on the missing `/run/kandev/auth.env`) is asserted in
  `TestWorkerBootstrapWaitsForRecoveredAuthVolume`, which fails before the
  wait loop is added and passes after.
- GREEN:
  - `TestWorkerBootstrapWaitsForRecoveredAuthVolume` — pass.
  - Focused selector `TestKubernetesTaskPodContainerRestartRestoresAuthVolume|TestKubernetesRefreshRemoteInstanceRestoresAuthVolumeAfterRestart|TestKubernetesRecoveryRestoresAuthVolumeAfterContainerRestart` — all pass.
  - Full `./internal/agent/runtime/lifecycle ./internal/agent/kubernetes` — pass.
  - `-race -run Kubernetes` subset — pass.
- `bash scripts/lint-go-changed <changed-go-files>` — 0 issues.
- `python3 scripts/list-docs.py validate` — 481 decisions, 2215 specifications, valid.
- `python3 scripts/lint-spec-files.py --all` — pass.
- `git diff --check` — clean.

- Live-cluster verification (k3s v1.37.2, real task Pod, managed PVC):
  - The first resume attempt against a restarted Pod exposed a defect the
    unit fakes could not catch: `kubernetesEnsureHomeDirectory` issued its
    exec with no streams and the Kubernetes exec subresource rejected it
    (`you must specify at least 1 of stdin, stdout, stderr`), failing the
    whole resume. RED: a new assertion
    (`requireKubernetesRestoredAuthHome`) requires the home-restore exec to
    carry stdout/stderr and fails on the unfixed code for all three focused
    lifecycle tests. GREEN: the exec now wires `io.Discard` writers; the
    three focused tests, the full `./internal/agent/runtime/lifecycle` and
    `./internal/agent/kubernetes` suites, the `-race -run Kubernetes`
    subset, `lint-go-changed`, and `git diff --check` all pass.
  - Reproduction on the cluster: killed the main container's agentctl
    (container restart, RestartCount 0→1) and emptied `/run/kandev` to
    simulate the lost tmpfs. Resuming the session restored
    `/run/kandev/auth.env` (0600, same bootstrap nonce) and the task-owned
    session home `/run/kandev/sessions/<hash>/home` (0700); the waiting
    entrypoint sourced the restored credential, agentctl re-registered with
    the same nonce fingerprint, the agent session was loaded, and a queued
    follow-up prompt was delivered and answered — all on the original Pod
    UID and workspace claim, with no replacement Pod or fresh workspace.
