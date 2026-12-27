---
status: current
system: executors
requirements:
  - REQ-EXECUTORS-LOCAL-DOCKER-001
  - REQ-EXECUTORS-LOCAL-DOCKER-002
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

No schema, protocol, UI, or authorization change. Retain the existing
execution and session identifiers in diagnostics and exclude credentials.

## Related decisions

- [Execution inventory ownership](../../../decisions/0003-executors-running-as-execution-id-source-of-truth.md)
- [Required runtime admission](../../../decisions/2026-11-08-required-executor-runtime.md)
