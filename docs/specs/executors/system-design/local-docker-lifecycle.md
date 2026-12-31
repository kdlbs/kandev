---
status: current
system: executors
requirements:
  - REQ-EXECUTORS-LOCAL-DOCKER-001
  - REQ-EXECUTORS-LOCAL-DOCKER-002
  - REQ-EXECUTORS-LOCAL-DOCKER-003
  - REQ-EXECUTORS-LOCAL-DOCKER-004
  - REQ-EXECUTORS-LOCAL-DOCKER-005
---

# Local Docker container lifecycle

The lifecycle manager in `apps/backend/internal/agent/runtime/lifecycle`
owns the decision to stop a container. Tasks selects the environment and
agentctl enforces project MCP ownership. Neither a conflict in those files
nor a new execution ID establishes ownership of the container.

## Launch rollback (REQ-EXECUTORS-LOCAL-DOCKER-001)

`DockerExecutor.reconnectToContainer` sets `ExecutorInstance.ReusedWorkspace`.
The execution constructor copies it to `AgentExecution.attachedExistingCompute`.
Use that evidence even when the session is new or agentctl created a new
instance inside an existing container. Conversely a resume can allocate fresh
compute. Process reuse and session history cannot decide container lifetime.

- Before construction, `rollbackPreservesRuntime` includes
  `agentruntime.RuntimeDocker` for reused instances. After construction
  `retainsRuntimeOnLaunchRollback` recognizes the immutable attachment flag.
  Keep the instance fallback for early and duplicate-registration failures.
- In `stopLaunchRuntimeOnRollback` and `stopRegisteredLaunchRuntime`, bypass
  container teardown and inventory release for attached Local Docker.
  The registered path must decide this before assigning
  `StopReasonLaunchRollback`, which is destructive even with force disabled.
  Keep attempt-local claim cleanup, client closure, trace completion and
  removal of the failed registration. `finishRegisteredLaunchRollback`
  preserves the durable recovery row. Leave other sessions' helpers and
  credentials alone. Never delete an agentctl instance based only on its
  presence in a shared container. Track helper creation ownership only from
  the reconnect create response. On a preserved rollback, delete that exact
  helper through the authenticated control endpoint. An adopted or pre-existing
  helper has no creation evidence and remains untouched; never infer ownership
  from `reusingProcess=false` or container reuse.
- For asynchronous `StopReasonAgentBootstrapFailed` after attachment,
  `shouldPreserveRecoverableRuntime` selects the bounded agent stop in
  `StopAgentWithReason`. An unconfirmed stop retains tracking for retry
  before the Docker fallback. A confirmed stop uses a preserving reason
  and no force. Keep the existing recoverable failure path.
- Handoff ends rollback ownership of a new container. The orchestrator
  publishes the environment with its container ID before it calls
  `Manager.StartAgentProcess`, and later launches may only attach to that
  container. For a session-owned execution, `StartAgentProcess` records the
  handoff on `AgentExecution` before its admission checks.
  `shouldPreserveDockerRuntime` then treats bootstrap failure and cancelled
  resume like an attached container. Keep `attachedExistingCompute` immutable:
  it describes how the attempt obtained its compute, not who owns it now.
- Allocations that fail before handoff still use destructive rollback.
  Archive, delete and reset continue through their own ownership and
  retention checks.

## Stale cleanup (REQ-EXECUTORS-LOCAL-DOCKER-002)

In `cleanupTrackedExecution`, handle a failed project MCP release only under
`stopReasonStaleExecutionCleanup` for the tracked Local Docker execution.
Under the existing lifecycle lock, use a bounded inspection of its exact
full container ID through the registered `DockerExecutor` and its configured
client. Use `GetContainerInfo` and `errdefs.IsNotFound` on the inspection
error, as in `stopPolicyDockerRecord`. Require a canonical 64-character
lowercase hex container ID; names and abbreviated or malformed references never
reach inspection. Never classify error text, a helper HTTP status, a name
lookup, client construction failure or daemon outage as proof of absence.

On confirmed absence skip the redundant provider stop. Continue through the
existing checkpoint, client detach, store removal and execution-specific
`deleteExecutorRunning` safeguards. A checkpoint failure still blocks removal.
Do not delete the task environment, release volumes, or bypass subsequent
workspace validation. Otherwise return the original cleanup failure with
the execution still tracked. Successful helper cleanup keeps its normal stop
path. If another tracked Local Docker execution still uses the same container,
return a retryable failure before the provider stop and keep both executions
tracked with the container running. Terminal reclaim and other backends keep
their existing behavior.

## Untracked execution (REQ-EXECUTORS-LOCAL-DOCKER-003)

`DockerExecutor.RecoverInstances` restores nothing. After an unclean backend
exit an active `executors_running` row can therefore name a container that no
tracked execution owns. `StopAgentWithReason` calls
`stopPersistedDockerExecution` after the other persisted-runtime fallbacks and
before `missingExecutionStopError`.

- Handle only a reason accepted by `removesOwnedTaskState` and exactly one
  matching `agentruntime.RuntimeDocker` row with an active status and a
  container ID. Every other case falls through to `missingExecutionStopError`.
  Multiple matching rows are an error.
- Read the environment ID from the row's `MetadataKeyTaskEnvironmentID` and
  load that environment. An environment owned by another task is borrowed, so
  the removed task has no authority over its container. A missing environment
  row means its owner is the task being removed, because the row cascades with
  the task. Then ask `HasActiveTaskSessionsByTaskEnvironmentExcludingTask`,
  which task cleanup also uses before it removes an environment.
- A borrowed environment, a missing environment ID, a store without these
  queries or a query error falls through to `missingExecutionStopError` before
  any provider call. Archive and delete end the task's own sessions first, so
  two removed tasks do not block each other.
- Otherwise pass the row's container and metadata to
  `DockerExecutor.StopInstance` through `stopWorkspaceRuntime`, which keeps the
  workspace retention check. Removing the container ends the agent inside it.
  Removal of an absent container or state volume already succeeds, so sibling
  sessions of the same task and repeated attempts converge.
- Task cleanup deletes the row after a successful stop. A failed stop keeps it
  for the next attempt.

## Helper architecture (REQ-EXECUTORS-LOCAL-DOCKER-004)

`ContainerManager` bind-mounts the `agentctl` helper while it builds the
container configuration. The local provider selects the helper per launch:

- Inspect the resolved image name, including a profile override, through the
  manager's `docker.Client`. Architecture `arm64` selects `linux/arm64`. Every
  other value selects `linux/amd64`. This includes the empty value that the
  containerd image store reports when a multi-platform image lacks the
  daemon's own variant.
- Do not use the daemon's architecture. An ARM64 daemon can run an amd64 image
  with emulation.
- Resolve the path with `AgentctlResolver.ResolveRemoteBinaryContext`. It keeps
  the launch cancellation, download progress, manifest verification and
  per-platform override variables. `KANDEV_AGENTCTL_LINUX_BINARY` remains an
  amd64 override.
- An inspection error ends the launch before helper resolution and container
  creation. Kandev does not pull the image.

Remote Docker supplies its own `ContainerHostFiles` and never reaches this
inspection. It keeps the helper for the remote host's platform. Reconnecting to
an existing container keeps the helper that the container was created with.

`build-agentctl-dev` builds the `linux/arm64` helper on ARM64 hosts in addition
to `linux/amd64`, because development builds have no release manifest to
download from.

## Orphaned processes (REQ-EXECUTORS-LOCAL-DOCKER-005)

`agentctl` replaces the bootstrap shell with `exec`. It only waits for processes
it started itself. As the container's first process it would also inherit every
orphan and leave each one behind as a zombie.

`buildHostConfig` therefore sets `HostConfig.Init`, which covers both create
methods on Local Docker and Remote Docker. The daemon starts its own init as the
first process. It forwards signals, returns the exit status of `agentctl`, and
reaps orphans. A general `wait4(-1)` loop inside `agentctl` is not an option,
because it can take the exit status away from Go's `os/exec`.

A daemon host without an init program rejects the container, and the launch
fails with the daemon's error. Kandev does not retry without an init, because
that would silently restore the leak. An existing container keeps the setting it
was created with until the environment is reset.

## Compatibility

No schema, protocol, UI, or authorization change. Retain the existing
execution and session identifiers in diagnostics and exclude credentials.

## Related decisions

- [Execution inventory ownership](../../../decisions/0003-executors-running-as-execution-id-source-of-truth.md)
- [Required runtime admission](../../../decisions/2026-11-08-required-executor-runtime.md)
