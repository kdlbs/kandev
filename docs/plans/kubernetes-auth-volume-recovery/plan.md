---
created: 2026-12-04
status: draft
requirements:
  - REQ-EXECUTORS-KUBERNETES-TASK-POD-001
system_design:
  - ../../specs/executors/system-design/kubernetes-task-pod.md
legacy_specs: []
---

# Kubernetes auth volume recovery after host restart

## Overview

Sessions in retained Kubernetes task Pods fail to resume after a k3s host
restart. The managed workspace PVC and the disk-backed `kandev-runtime` volume
survive, but `/run/kandev` is a memory-backed `emptyDir`, so the control
credential file is gone. The worker entrypoint sources that file
unconditionally, crash-loops, and the backend reconnect paths never re-create
it because they treat a retained Pod as already bootstrapped.

The fix keeps credentials off disk. It restores the memory-backed credential
when the restart is observed, and makes the entrypoint wait for that recovery
instead of failing.

## Evidence and root cause

- `kubeexecutor.managedVolumes` (`apps/backend/internal/agent/kubernetes/compose.go`)
  mounts `kandev-auth` at `/run/kandev` as `emptyDir{medium: Memory}`.
- `WorkerBootstrapCommand`
  (`apps/backend/internal/agent/kubernetes/worker_bootstrap.go`) waits for
  `/opt/kandev/start` and then `. /run/kandev/auth.env`. The runtime volume at
  `/opt/kandev` survives a host restart, so the first file exists while the
  second does not; the shell exits with status 2 and the container restarts.
- `bootstrapPod` (`executor_kubernetes_bootstrap.go`) writes the auth file only
  during initial bootstrap. Reconnect, refresh, and recovery paths opened the
  existing control server without comparing the main container restart count
  for task-owned Pods, so nothing re-created the file.
- The same restart-count comparison already existed for legacy session-owned
  Pods, which is why the gap is limited to shared task Pods plus the recovery
  path.
- External report: a k3s host restart drops all memory storage. Kandev's
  sessions break even though the Pods' PVCs are retained.

Regression level: unit tests at the worker-command boundary and the lifecycle
attachment boundaries. The change does not alter Pod composition, so it needs
no Kind E2E; the existing lifecycle fake harness covers restart detection,
shared-control, refresh, and recovery.

## Requirement conformance

Classification 2, missing behavior. Recovery after a retained-Pod restart was
not specified. New criterion
`AC-EXECUTORS-KUBERNETES-TASK-POD-001.14` in
[the requirement](../../specs/executors/requirements/kubernetes-task-pod.md).
The design is the new "Auth volume recovery after Pod restart" section of
[the system design](../../specs/executors/system-design/kubernetes-task-pod.md).
No ADR: the credential trust boundary and memory-backed
`kandev-auth` decision are unchanged
(`2026-09-23-kubernetes-task-trust-boundary`,
`2026-11-30-kubernetes-split-pvc-storage`).

## Technical approach

1. Centralize the auth file contents in `kubernetesPodAuthEnvironment` so the
   initial bootstrap and the restore path cannot drift.
2. Add `restoreKubernetesAuthVolume` to write `/run/kandev/auth.env` with mode
   `0600` and re-create the session home with mode `0700`.
3. Compare `kubernetesMainContainerRestartCount` with the recorded count and
   restore before connecting on every path: shared task-Pod control, legacy
   session restart, refresh, and backend-restart recovery.
4. Make `WorkerBootstrapCommand` wait for the auth file when it is missing so a
   restarted container does not crash-loop while recovery runs.
5. Fail closed when the bootstrap nonce is unavailable: return a recoverable
   error and keep the recorded Pod and claim instead of creating a fresh
   workspace.

## Continuation context

A partial implementation already exists uncommitted on
`feature/when-my-k8s-k3s-host-acf7c2`. It was produced during the investigation
turn before the design package existed and has not been independently reviewed
or committed.

- New: `executor_kubernetes_auth_recovery.go` and
  `executor_kubernetes_auth_recovery_test.go`.
- Modified: `worker_bootstrap.go`, `worker_bootstrap_test.go`,
  `executor_kubernetes_bootstrap.go`, `executor_kubernetes_reconnect.go`,
  `executor_kubernetes_refresh.go`, `executor_kubernetes_recovery.go`,
  `executor_kubernetes_shared_control.go`, `executor_kubernetes_test.go`, and
  fixture metadata in `builtin_mcp_instance_recovery_test.go`.
- The partial implementation passed the focused lifecycle, Kubernetes, and
  changed-file lint commands during the investigation turn, but the results
  were not recorded against an approved work order.

The implementation work order starts by reviewing this partial diff against
the requirement and system design, keeping only what the design requires, and
re-running the RED/GREEN cycle where evidence is missing.

## Work orders

- [ ] [Task 01: Restore the memory-backed auth volume](task-01-restore-auth-volume.md)

## Risks

- The worker wait is unbounded while no backend can restore the file. A Pod
  whose task has no live backend stays in the wait instead of crash-looping,
  which is the intended trade-off; Pod lifecycle and task cleanup still bound
  it.
- Restoring on a stale restart count would rewrite a live credential. The
  comparison is against the recorded container restart count under the existing
  environment ownership lock, and the write is idempotent.
- A restored shared credential intentionally contains only the bootstrap nonce,
  not a session environment. A future change that expects the full environment
  in `auth.env` would break session isolation.
- Host-clock or kubelet restart-count resets are outside this change; the
  recorded count remains the source of truth for one environment generation.

## Verification strategy

- RED/GREEN on the worker command and each lifecycle attachment boundary.
- Full lifecycle and Kubernetes package tests, plus the Kubernetes race subset.
- Changed-Go lint and the specification linters.

Exact commands are in the work order.
