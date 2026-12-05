---
created: 2026-12-04
status: complete
requirements:
  - REQ-EXECUTORS-KUBERNETES-TASK-POD-001
system_design:
  - ../../specs/executors/system-design/kubernetes-task-pod.md
legacy_specs: []
---

# Kubernetes auth volume recovery after host restart

## Overview

Sessions in retained Kubernetes task Pods can fail to resume after a node or
container restart. The workspace PVC and disk-backed `kandev-runtime` volume
survive, but `/run/kandev` is memory-backed and loses its auth file. The worker
now waits for auth recovery and publishes a marker while it waits. Reconnect,
refresh, and startup recovery restore a missing auth file after they detect a
changed restart count or that marker. Credentials remain on the memory-backed
volume.

## Evidence and root cause

- `kubeexecutor.managedVolumes` (`apps/backend/internal/agent/kubernetes/compose.go`)
  mounts `kandev-auth` at `/run/kandev` as `emptyDir{medium: Memory}`.
- `WorkerBootstrapCommand`
  (`apps/backend/internal/agent/kubernetes/worker_bootstrap.go`) waits for
  `/opt/kandev/start` and then `. /run/kandev/auth.env`. The runtime volume at
  `/opt/kandev` survives a host restart, so the first file exists while the
  second does not; the shell exits with status 2 and the container restarts.
- Restart-count-only detection can miss a node reboot when Kubernetes reports
  the same count before and after the reboot. Helper-only recreation must also
  not be treated as worker evidence, because it could overwrite intentionally
  scrubbed auth files.
- Startup recovery must retain a one-time handshake token before it checks for
  the old helper instance. The old instance can be missing after a control
  server restart. Legacy session recovery must also restore provider environment
  secrets and materialize credential/config files before it creates a helper.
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

1. Centralize the auth file contents in `kubernetesPodAuthEnvironment` so initial
   bootstrap and recovery use the same environment. Keep task-owned files free
   of a session's agent environment and retain durable-state control settings.
2. Detect worker restarts with a changed restart count or the new wait marker.
   Do not restore auth for helper-only recreation. Preserve the intact auth file
   and the selected-checkout Git credential scrub.
3. Before publishing a restored auth file, create the managed session home with
   mode `0700`; skip that step for `auth_mode=executor`. Keep the auth file on
   tmpfs with mode `0600` and retain safe path and symlink checks.
4. Persist a newly issued control token before checking whether the previous
   helper instance exists. Restore legacy provider secrets and credential/config
   files before creating a fresh helper instance.
5. Accept the old bootstrap command in warm-pool templates. Existing workers
   without the wait marker cannot detect an unchanged restart count such as
   `0` to `0`; replace those workers to add that evidence.
6. Fail closed when a required credential is unavailable. Keep the recorded Pod
   and claim instead of creating a fresh workspace.

## Work orders

- [x] [Task 01: Restore the memory-backed auth volume](task-01-restore-auth-volume.md)

## Risks

- The worker wait is unbounded while no backend can restore the file. A Pod
  whose task has no live backend stays in the wait instead of crash-looping.
  Pod lifecycle and task cleanup still bound it.
- Existing Pods started with the old worker command cannot report the marker.
  When Kubernetes resets their restart count to the same value, Kandev cannot
  detect that reboot in-place. A warm-pool template may keep the old command for
  compatibility, but new Pods from that template also lack the marker. Update
  the template command and replace its old workers to gain the marker.
- The restart check and marker probe run under the existing environment
  ownership lock. Recovery does not rewrite a healthy worker's auth file.
- A restored shared credential intentionally contains only the bootstrap nonce,
  not a session environment. A future change that expects the full environment
  in `auth.env` would break session isolation.
- `auth_mode=executor` continues to use the workload's own home. Creating the
  managed session home in that mode could change the worker's home behavior.

## Verification strategy

- Focused worker bootstrap, two-session task Pod, restart marker, auth-mode,
  token persistence, and legacy recovery tests.
- Changed-Go lint, public-doc validation, and specification linters when their
  inputs change.
- Full lifecycle, Kubernetes package, and race suites are CI responsibilities
  for the contributor PR.

Exact commands are in the work order.
