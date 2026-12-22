---
status: draft
system: executors
specification_version: 1
migration: in_progress
owners:
  - kandev
---

# Executor system

## Purpose

The executor system owns the runtime environments that execute agent work,
including local, container, and SSH execution boundaries.

## Ownership

This system owns executor profiles, environment construction, SSH lifecycle,
runtime resource admission, plugin-provided remote environments, process and port safety, control-credential containment at executor proxies, agent process lifetime
across a backend restart, and executor-specific failure and recovery contracts.

Required runtime admission and observed execution identity belong here. The
[requirements](requirements/runtime-selection.md) and
[design](system-design/runtime-selection.md) distinguish configured selection
from actual execution, including retained workers and authorized Stop.

## Exclusions

- Agent identity and provider capabilities belong to the [agent
  system](../agents/README.md).
- Task ownership of worktrees belongs to the [task system](../tasks/README.md).
- Desktop process supervision belongs to the [desktop system](../desktop/README.md).

## Specification map

### Requirements



- [Remote executor plugins](requirements/remote-executor-plugins.md)
- [Remote executor plugins: native worker capabilities](requirements/remote-executor-plugin-native-workers.md)
- [Remote executor plugins: native worker recovery and proof](requirements/remote-executor-plugin-native-workers-recovery.md)
- [Remote executor plugins: drain receipt version 2](requirements/remote-executor-plugin-native-workers-drain-receipt-v2.md)
- [Remote executor plugins: capability negotiation and versioning](requirements/remote-executor-plugin-capability-versioning.md)
- [Remote executor plugins: admission and placement](requirements/remote-executor-plugin-admission.md)
- [Remote executor plugins: queued and pending placement](requirements/remote-executor-plugin-placement.md)
- [Remote executor plugins: operations, launch policy, preparation, and migration](requirements/remote-executor-plugin-operations-migration.md)
- [Remote executor plugins: profile schema, typed values, and secret references](requirements/remote-executor-plugin-profile-contract.md)
- [Agent survival across a backend restart](requirements/agent-survival-across-restart.md)
- [Survived session state and capability gating](requirements/agent-survival-session-state.md)
- [Standalone control-server ownership](requirements/standalone-control-server-ownership.md)
- [Standalone control-server single driver and unowned lifetime](requirements/standalone-control-server-single-driver.md)
- [Executor-Profile Environment Precedence](requirements/executor-profile-env-precedence.md)
- [Port collision and backend ownership safety](requirements/port-collision-safety.md)
- [SSH connection manager](requirements/ssh-connection-manager.md)
- [SSH Executor](requirements/ssh-executor.md)
- [SSH Executor Windows Remote Hosts](requirements/ssh-windows-remote.md)
- [Remote SSH task-directory reclamation](requirements/remote-task-directory-reclamation.md)
- [Kubernetes worker presets](requirements/kubernetes-worker-presets.md)
- [Kubernetes startup timing](requirements/kubernetes-startup-timing.md)
- [Kubernetes retained compute visibility](requirements/kubernetes-retained-compute.md)
- [SSH Session Transport Liveness](requirements/ssh-transport-liveness.md)
- [SSH Host Reachability](requirements/ssh-reachability.md)
- [Remote Docker Executor](requirements/remote-docker-executor.md)
- [Remote Docker container inputs](requirements/remote-docker-container-inputs.md)
- [Docker container network selection](requirements/docker-container-networks.md)
- [Docker server dependency extensions](requirements/docker-server-extensions.md)
- [Task MCP executor discovery](requirements/task-mcp-discovery.md)

### System design



- [Remote executor plugins](system-design/remote-executor-plugins.md)
- [Remote executor plugins: native worker capabilities](system-design/remote-executor-plugin-native-workers.md)
- [Remote executor plugins: capability negotiation and versioning](system-design/remote-executor-plugin-capability-versioning.md)
- [Remote executor plugins: admission and placement](system-design/remote-executor-plugin-admission.md)
- [Remote executor plugins: operations, launch policy, preparation, and migration](system-design/remote-executor-plugin-operations-migration.md)
- [Remote executor plugins: profile schema, typed values, and secret references](system-design/remote-executor-plugin-profile-contract.md)
- [Agent survival across a backend restart Part 1](system-design/agent-survival-across-restart-01.md)
- [Agent survival across a backend restart Part 2](system-design/agent-survival-across-restart-02.md)
- [Agent survival across a backend restart Part 3](system-design/agent-survival-across-restart-03.md)
- [Executor-Profile Environment Precedence System Design Part 1](system-design/executor-profile-env-precedence-01.md)
- [Executor-Profile Environment Precedence System Design Part 2](system-design/executor-profile-env-precedence-02.md)
- [Executor-Profile Environment Precedence System Design Part 3](system-design/executor-profile-env-precedence-03.md)
- [Executor-Profile Environment Precedence System Design Part 4](system-design/executor-profile-env-precedence-04.md)
- [Executor-Profile Environment Precedence System Design Part 5](system-design/executor-profile-env-precedence-05.md)
- [SSH connection manager](system-design/ssh-connection-manager.md)
- [SSH Executor](system-design/ssh-executor.md)
- [SSH Executor Windows Remote Hosts](system-design/ssh-windows-remote.md)
- [Remote SSH task-directory reclamation](system-design/remote-task-directory-reclamation.md)
- [Kubernetes worker presets](system-design/kubernetes-worker-presets.md)
- [Kubernetes startup timing](system-design/kubernetes-startup-timing.md)
- [Kubernetes retained compute visibility](system-design/kubernetes-retained-compute.md)
- [SSH Session Transport Liveness](system-design/ssh-transport-liveness.md)
- [SSH Host Reachability](system-design/ssh-reachability.md)
- [SSH Host Reachability Surfaces](system-design/ssh-reachability-surfaces.md)
- [Remote Docker Executor](system-design/remote-docker-executor.md)
- [Remote Docker container inputs](system-design/remote-docker-container-inputs.md)
- [Docker container network selection](system-design/docker-container-networks.md)
- [Docker server dependency extensions](system-design/docker-server-extensions.md)
- [Task MCP executor discovery](system-design/task-mcp-discovery.md)

## Migration record

Migration remains in progress while legacy source detail is extracted from the
canonical requirement and system-design documents. Use the catalog command to
find current sources.

The [Kubernetes executor foundation](../kubernetes-executor/spec.md) remains
the shipped lifecycle contract. Kubernetes capability pairs extend it. The
[task-pod requirements](requirements/kubernetes-task-pod.md) and
[design](system-design/kubernetes-task-pod.md) define task-owned compute and
replace session ownership. Other foundation
security, admission, and recovery guarantees remain applicable.

Optional per-user ownership of executor resources is defined by the draft
[ownership requirements](requirements/per-user-ownership.md) and
[design](system-design/per-user-ownership.md). The executor system owns this
compute-admission contract; auth continues to own identity and scopes.

## Related systems

- [Agents](../agents/README.md): supplies the agent command and profile.
- [Tasks](../tasks/README.md): owns task-scoped execution lifecycle.
- [Plugins](../plugins/README.md): owns package activation and dispatch. Executor
  providers follow the current [remote executor contract](system-design/remote-executor-plugins.md).

The compact task indicator contract is extracted into
[requirements](requirements/task-status-indicators.md) and
[design](system-design/task-status-indicators.md), including automatic freshness
and desktop/touch disclosure. The foundation retains task-page controls.

Executor proxies consume control credentials before forwarding to applications.
The contract is in [requirements](requirements/proxy-control-credential-containment.md)
and [design](system-design/proxy-control-credential-containment.md).

## Docker storage bounds

- [Requirements](requirements/docker-storage-bounds.md)
- [System design](system-design/docker-storage-bounds.md)

Control-plane execution admission has [requirements](requirements/control-plane-execution.md) and a [system design](system-design/control-plane-execution.md).
