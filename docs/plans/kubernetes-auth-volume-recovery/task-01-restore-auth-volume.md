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

1. A changed restart count or a new worker's wait marker proves a worker restart.
   A healthy helper recreation does not restore or rewrite `auth.env`.
2. A restarted Pod gets a valid auth file before the worker starts. Kandev creates
   the managed session home first, except when `auth_mode=executor` owns the home.
3. Session B still receives its own auth file if Session A already advanced the
   shared Pod restart count. Recovery does not repeat the home `mkdir` for a
   healthy sibling.
4. Startup recovery persists a newly issued token before it checks for the old
   helper, restores provider secrets, and materializes legacy credential/config
   files before it creates a fresh helper.
5. Recovery preserves an intact auth file, selected-checkout Git credential
   scrubbing, Pod ownership, workspace state, and the recoverable failure
   contract. It does not create a replacement workspace when credentials are
   missing.
6. Warm-pool validation accepts both the current and previous bootstrap command.
   A previously created worker without the wait marker cannot detect an
   unchanged restart count such as `0` to `0`; replacing that worker adds the
   recovery evidence.

## Verification

```bash
(cd apps/backend && go test -trimpath -run 'Test(WorkerBootstrapWaitsForRecoveredAuthVolume|KubernetesTaskPodContainerRestartRestoresAuthVolume|KubernetesTaskPodWaitingMarkerRestoresAuthWhenRestartCountIsUnchanged|KubernetesAuthRecoverySkipsManagedHomeForExecutorAuth|KubernetesRecoveryRestoresAuthVolumeAfterContainerRestart|KubernetesRecoveryPersistsRotatedTokenBeforeResumeAndRestoresProviderEnv|KubernetesTaskPodContainerRestartSharesRotatedControlToken|KubernetesTaskPodSecondSessionAuthUploadCreatesHomeParents|ResolveSandboxPoolDiscoversPrivateAndColdWorkspace)' ./internal/agent/kubernetes ./internal/agent/runtime/lifecycle)
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

The focused Go selector covers the changed worker, task Pod, startup recovery,
executor-owned auth, and warm-pool behavior. The full backend and E2E suites run
in PR CI.

## Files likely touched

- `apps/backend/internal/agent/kubernetes/worker_bootstrap.go`
- `apps/backend/internal/agent/kubernetes/worker_bootstrap_test.go`
- `apps/backend/internal/agent/kubernetes/sandbox_pool.go`
- `apps/backend/internal/agent/kubernetes/sandbox_profile_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_auth_recovery.go` (new)
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_auth_recovery_test.go` (new)
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_bootstrap.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_control_recovery.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_reconnect.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_refresh.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_recovery.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_recovery_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_shared_control.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_task_pod_recovery_test.go`
- `docs/public/k8s.md`
- `docs/specs/executors/requirements/kubernetes-task-pod.md`
- `docs/specs/executors/system-design/kubernetes-task-pod.md`

## Results

- Focused worker, shared task-Pod, restart-marker, executor-auth, token-recovery,
  legacy-file, and warm-pool tests — pass.
- Public docs tests: 63 pass. Public docs validation: 57 pages pass.
- Specification inventory and lint pass; `git diff --check` is clean.
- Changed-Go lint is run by the commit hooks. The full backend and E2E suites
  remain part of the contributor PR CI.
- Earlier live-cluster verification on k3s v1.37.2 covered a `0` to `1` main
  container restart: recovery restored `/run/kandev/auth.env` and the managed
  session home on the original Pod UID and workspace claim. This check predates
  the marker and legacy-recovery hardening; it does not cover `0` to `0` or the
  old-worker limitation.
