---
status: active
system: executors
created: 2026-09-21
owners:
  - kandev
---

# Kubernetes task pod requirements

## Overview

A task's additional Kubernetes sessions share its pod and workspace while
retaining independent agent conversations. Executors owns this contract because
it governs remote compute ownership. The task system continues to own canonical
workspace selection and session identity.

This contract replaces the session-per-pod rule and concurrent-sharing
exclusion in the [foundation](../../kubernetes-executor/spec.md).
It implements the user's explicit one-pod-per-task expectation.

## Requirements

### REQ-EXECUTORS-KUBERNETES-TASK-POD-001: Task-owned Kubernetes compute

**Intent:** Starting another agent session must not allocate another task pod.

#### Acceptance criteria

- **AC-EXECUTORS-KUBERNETES-TASK-POD-001.1:** When an additional session starts in a task with a ready
  Kubernetes environment, it shall use the same pod UID and workspace, with an
  independent agent instance and conversation. Session attachment shall preserve
  tracked and untracked files without rerunning workspace preparation.
- **AC-EXECUTORS-KUBERNETES-TASK-POD-001.2:** When sessions start concurrently, they shall not allocate
  duplicate task pods or managed workspace claims. An environment still being
  prepared shall return the existing recoverable preparation error.
- **AC-EXECUTORS-KUBERNETES-TASK-POD-001.3:** Stopping, deleting, or failing one session shall not interrupt
  a sibling's agent, pod, or workspace. A task with no remaining sessions shall
  retain its environment until task-level cleanup authorizes removal.
- **AC-EXECUTORS-KUBERNETES-TASK-POD-001.4:** Backend restart and session resume shall recover the shared
  recorded pod. Missing-pod recovery shall create at most one replacement for
  the task, preserve managed workspace data, and retain separate session state.
  Loss of ephemeral workspace data shall follow the existing explicit recovery
  failure contract, never silently become a fresh workspace.
- **AC-EXECUTORS-KUBERNETES-TASK-POD-001.5:** Final task resource cleanup shall remove only the exactly
  recorded owned pod and managed claim, after preventing concurrent attachment.
  Existing administrator-owned claims shall never be deleted.
- **AC-EXECUTORS-KUBERNETES-TASK-POD-001.6:** Incompatible executor selection, ambiguous legacy pod inventory,
  or ownership mismatch shall fail attachment with a recoverable error without
  creating another pod, adopting foreign resources, or deleting existing data.
  Existing legacy sessions shall remain resumable under their recorded identity;
  independent legacy workspaces shall not be merged automatically.
- **AC-EXECUTORS-KUBERNETES-TASK-POD-001.7:** Each authorized session's Kubernetes status shall identify its
  actual shared pod on desktop and mobile. Profile edits shall not mutate the
  retained task's workload; additional sessions shall use its recorded workload
  configuration while keeping independent agent-profile runtime settings.

- **AC-EXECUTORS-KUBERNETES-TASK-POD-001.8:** The task shall be one credential trust boundary.
  Sessions may use different agent profiles and credentials in the same pod.
  Per-session settings shall prevent accidental credential inheritance or overwrite,
  but shall not promise protection from sibling processes running as the same OS user.
  Operators shall trust every agent attached to a task and manage provider-side
  credential revocation after suspected exposure.

- **AC-EXECUTORS-KUBERNETES-TASK-POD-001.9:** With managed task Git access selected,
  each fresh or resumed agent session shall be able to read and fetch its authorized
  private repositories from its actual command subprocesses. Successful preparation
  alone is insufficient. Retained-pod Stop/Resume shall preserve pod and workspace
  identity while delivering the current session's credentials.
- **AC-EXECUTORS-KUBERNETES-TASK-POD-001.10:** Credential replacement, revocation,
  logout, or a switch away from managed access shall not retain stale managed
  credentials or generated credential routing in subsequently started processes.
  Managed access shall preserve repository-scoped redemption and verified TLS,
  without placing raw Git tokens in the agent environment, profile, or image.
- **AC-EXECUTORS-KUBERNETES-TASK-POD-001.11:** Package-manager and tool caches
  written by a session's agent or preparation processes shall default to
  disk-backed pod storage shared by the task's sessions, not to the
  memory-backed session home. Additional sessions shall reuse that cache rather
  than duplicating it. A cache location set in the executor profile
  environment shall take precedence. Session configuration and credential files shall keep their
  current location, so CLI login, credential refresh, and resume are unchanged.
- **AC-EXECUTORS-KUBERNETES-TASK-POD-001.12:** Newly created `managed_pvc` task
  environments shall use the `split-v1` storage layout on their single managed
  claim, mounting `subPath: workspace` at `/workspace` (for both the main
  container and any companion workspace grant) and `subPath: state` at
  `/var/lib/kandev` (for the main container only). Pod template validation and
  admission shall reserve `/var/lib/kandev` and enforce exact `subPath` mounts.
  Pre-existing managed claims without `split-v1`, `existing_claim`, and
  `empty_dir` environments shall preserve their existing root `/workspace` mount
  without `/var/lib/kandev`.
- **AC-EXECUTORS-KUBERNETES-TASK-POD-001.13:** When a task environment uses the
  `split-v1` layout, `agentctl` shall store durable delivery journals under
  `/var/lib/kandev/agentctl-journals/<ownerID>/delivery.bbolt` rather than
  inside `/workspace/.kandev/agentctl-journals/`.
- **AC-EXECUTORS-KUBERNETES-TASK-POD-001.14:** When a retained task Pod restarts
  without losing its managed workspace claim, session resume shall use a changed
  main-container restart count or a new worker's auth-wait marker as restart
  evidence. It shall restore a missing control credential and, when Kandev owns
  agent authentication, the session home before the worker starts. Executor-owned
  authentication shall keep the workload's own home. The worker shall wait for
  the credential rather than crash-loop while recovery is in progress. Recovery
  shall preserve an intact auth file and the recorded Pod, container, workspace,
  and agent state. If the credential cannot be reconstructed, attachment shall
  fail with a recoverable error and shall not present a fresh workspace or
  silently replace the Pod. A worker created before the wait marker was added
  cannot prove an in-place restart when Kubernetes reports the same restart
  count before and after the reboot; that worker must be replaced to gain this
  recovery case. Warm-pool validation may accept the previous bootstrap command
  for compatibility, but templates shall use the current command for new Pods
  to publish the marker.

## Implementation plans

- [Managed Git handoff repair](../../../plans/kubernetes-managed-git-handoff/plan.md).
- [Disk-backed session caches](../../../plans/kubernetes-session-cache-storage/plan.md).
- [Long-term remote auth and durable state](../../../plans/long-term-remote-auth/plan.md).

## Related contracts

- [Additional-session workspace reuse](../../tasks/requirements/additional-session-workspace-reuse.md).
- [Kubernetes retained compute](kubernetes-retained-compute.md).

## Out of scope

Cross-task pod pooling, changing workspace inheritance/group semantics,
automatically consolidating legacy pods, concurrent-edit conflict resolution,
and redesigning executor UI controls.
