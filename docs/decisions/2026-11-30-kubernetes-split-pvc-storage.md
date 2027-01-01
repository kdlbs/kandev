# ADR-2026-11-30-kubernetes-split-pvc-storage: Split Managed PVC Storage Layout for Kubernetes Task Pods

**Status:** proposed
**Date:** 2026-11-30
**Area:** backend, infra, security

## Context

The [Kubernetes resource ownership decision](2026-08-24-kubernetes-executor-resource-ownership.md)
and [task pod ownership decision](2026-09-21-kubernetes-task-pod-ownership.md)
mount the managed workspace PVC directly at `/workspace`, mount `kandev-runtime`
at `/opt/kandev` as a disk-backed `emptyDir`, and mount `kandev-auth` at
`/run/kandev` as a memory-backed `emptyDir`. Each task-owned session places its
`HOME` under `/run/kandev/sessions/<hash>/home` so credentials never land on
persistent storage.

When a Kubernetes Pod is evicted, rescheduled, or replaced while its managed PVC
is retained (issue #5590), `/run/kandev` is recreated empty. Agents whose native
conversation stores live under `HOME` or a CLI home directory (such as Codex
sessions and SQLite state) lose native conversation state and fall back to
`native_state_missing`. Meanwhile, `agentctl`'s durable journal (`delivery.bbolt`)
currently sits at `/workspace/.kandev/agentctl-journals/<ownerID>/delivery.bbolt`,
which places Kandev-internal runtime files inside the user workspace visible to
Git, Docker builds, and companion containers.

## Decision

Amend `2026-08-24-kubernetes-executor-resource-ownership.md` for newly created
`managed_pvc` task environments by introducing a task-level storage layout
`kubernetes_storage_layout = "split-v1"`:

1. **Single managed PVC, two isolated `subPath` mounts:**
   - Main container mounts `kandev-workspace` with `subPath: workspace` at
     `/workspace` and `subPath: state` at `/var/lib/kandev`.
   - Companion container workspace grants (`workspace_grant.go`) mount
     `kandev-workspace` with `subPath: workspace` at `/workspace` (matching the
     main container) and never receive `subPath: state`.
   - `/var/lib/kandev` is reserved in Pod template validation and admission
     (`isReservedMountPath` / `ValidateAdmittedPod`) just like `/workspace`,
     `/opt/kandev`, and `/run/kandev`.
   - Kubernetes creates both subdirectories on a fresh claim; Kandev does not
     add a storage-init container.
2. **Durable journal relocation:**
   - For `split-v1` tasks, `agentctl` stores `delivery.bbolt` under
     `/var/lib/kandev/agentctl-journals/<ownerID>/delivery.bbolt` instead of
     `/workspace/.kandev/agentctl-journals/<ownerID>/delivery.bbolt`.
3. **Non-breaking compatibility for existing and external claims:**
   - Pre-existing `managed_pvc` task environments (no `split-v1` layout marker),
     administrator-owned `existing_claim` environments, and `empty_dir`
     environments keep mounting the PVC root at `/workspace` with no
     `/var/lib/kandev` mount.
   - Sessions without a durable state plane remain `ephemeral_home_only`.
4. **Zero master credentials on `subPath: state`:**
   - Durable agent state directories under `/var/lib/kandev/sessions/<hash>/<agent>`
     are enabled only for `(Agent, AuthMode, Delivery)` combinations qualified
     not to persist upstream master credentials to that directory.

## Consequences

- No additional PVC per task is allocated, preserving storage quotas,
  `ReadWriteOnce` scheduling, and exact-UID cleanup of one managed PVC per task.
- Native agent conversation state and `agentctl` durable journals survive Pod
  replacement while staying completely outside `/workspace`, Git working trees,
  Docker build contexts, and DinD companion container mounts.
- `/var/lib/kandev` remains Tier 2 sensitive data (transcripts, SQLite indexes,
  portable configs, MCP metadata) and is deleted on task terminal cleanup and
  swept for orphaned sessions on Pod start/reconcile.
- Admission checks (`ComposePod`, `ValidateAdmittedPod`, `workspace_grant.go`)
  must verify exact `subPath` values for both `split-v1` and legacy layouts.
- AKS Kata (`kata-vm-isolation`, AKS Kubernetes v1.37.1, Azure Linux 3.0,
  `containerd 2.3.7`, `managed-csi` / Azure Disk `StandardSSD_LRS`, `virtiofs`,
  UID/GID 1000, `fsGroup: 1000`) was validated on a fresh PVC without any init
  container in [issue #5590](https://github.com/kdlbs/kandev/issues/5590#issuecomment-7304899061).
  Kubernetes auto-created `workspace` and `state` as `uid=0 gid=1000 mode=2775`;
  UID 1000 wrote to both mounts, companion isolation to `/workspace` held, and
  Pod replacement preserved both markers. Phase 1A therefore relies on bare
  `subPath` mounts and does not compose a storage-init container.

## Alternatives Considered

- **Store durable agent state under `/workspace/.kandev/`:** rejected because
  `/workspace` is visible to Git, build tools, Docker contexts, and companion
  containers, risking accidental commits or container-image leaks of session
  transcripts and metadata.
- **Allocate a second PVC per task (`kandev-state`):** rejected because it
  doubles PVC count against cluster quotas, complicates `WaitForFirstConsumer`
  scheduling and exact-UID cleanup, and adds unnecessary provisioning latency.
- **Move all of session `HOME` onto the PVC:** rejected because upstream CLIs
  write OAuth refresh tokens and API keys into `HOME` dotfiles, violating the
  no-credentials-on-PVC invariant.
- **Symlink agent `sessions/` directories from tmpfs onto the PVC:** rejected
  because upstream CLIs such as Codex fail path canonicalization checks in
  `state_*.sqlite` when rollout directories traverse symlinks.
