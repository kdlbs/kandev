package lifecycle

import (
	"errors"

	"github.com/kandev/kandev/internal/agent/executor"
	"github.com/kandev/kandev/internal/agentruntime"
)

// StopReasonRecoverableAgentFailure stops a failed agent while retaining the
// task runtime and credentials needed to resume its session.
const StopReasonRecoverableAgentFailure = "recoverable agent failure"

// These stops replace an agent whose successor continues in the same workspace.
// A task container holds the only copy of uncommitted work, so the runtime must
// survive them.
const (
	StopReasonDynamicRouteFallback    = "dynamic route fallback"
	StopReasonTransientRetry          = "transient retry: relaunching agent"
	StopReasonPromptReadinessRecovery = "prompt readiness recovery"
	StopReasonCopilotGrantRejected    = "copilot grant authentication rejected"
	StopReasonCancelledResume         = "cancelled resume startup"
)

// continuesInSameWorkspace reports whether reason ends only the agent.
func continuesInSameWorkspace(reason string) bool {
	switch reason {
	case StopReasonRecoverableAgentFailure, StopReasonDynamicRouteFallback, StopReasonTransientRetry,
		StopReasonPromptReadinessRecovery, StopReasonCopilotGrantRejected:
		return true
	default:
		return false
	}
}

// rollsBackOwnAllocation reports whether reason undoes a launch. Compute that
// the launch attached to or already handed off stays.
func rollsBackOwnAllocation(reason string) bool {
	return reason == StopReasonAgentBootstrapFailed || reason == StopReasonCancelledResume
}

// errRecoverableStopUnconfirmed leaves a preserved runtime tracked after the
// agent process could not be confirmed stopped.
var errRecoverableStopUnconfirmed = errors.New("agent stop was not confirmed; runtime retained for retry")

// shouldPreserveRemoteDockerStopReason keeps an unconfirmed agent stop from
// stopping or removing a workspace that recovery still owns.
func shouldPreserveRemoteDockerStopReason(reason string) bool {
	return continuesInSameWorkspace(reason) || rollsBackOwnAllocation(reason)
}

// shouldPreserveKubernetesRuntime retains established Kubernetes resources for
// recovery while keeping fresh bootstrap rollback and explicit cleanup destructive.
func shouldPreserveKubernetesRuntime(execution *AgentExecution, reason string) bool {
	if execution == nil || execution.RuntimeName != executor.NameKubernetes {
		return false
	}
	return reason == StopReasonRecoverableAgentFailure ||
		(execution.isResumedSession && reason == StopReasonAgentBootstrapFailed)
}

// taskOwnsDockerContainer reports whether the container outlives this attempt.
func taskOwnsDockerContainer(execution *AgentExecution) bool {
	return execution.attachedExistingCompute || execution.workspaceHandedOff.Load()
}

// shouldPreserveRemoteDockerRuntime retains an established remote workspace.
// A fresh allocation that was never handed off still rolls back destructively.
func shouldPreserveRemoteDockerRuntime(execution *AgentExecution, reason string) bool {
	if execution == nil || execution.RuntimeName != executor.NameRemoteDocker {
		return false
	}
	if continuesInSameWorkspace(reason) {
		return true
	}
	return rollsBackOwnAllocation(reason) && taskOwnsDockerContainer(execution)
}

// shouldPreserveDockerRuntime retains an established Local Docker container.
// A fresh allocation that was never handed off still rolls back destructively.
func shouldPreserveDockerRuntime(execution *AgentExecution, reason string) bool {
	if execution == nil || execution.RuntimeName != executor.NameDocker {
		return false
	}
	if continuesInSameWorkspace(reason) {
		return true
	}
	return rollsBackOwnAllocation(reason) && taskOwnsDockerContainer(execution)
}

func shouldPreserveRecoverableRuntime(execution *AgentExecution, reason string) bool {
	if shouldPreserveKubernetesRuntime(execution, reason) {
		return true
	}
	if shouldPreserveRemoteDockerRuntime(execution, reason) {
		return true
	}
	return shouldPreserveDockerRuntime(execution, reason)
}

// retainsRuntimeOnLaunchRollback reports whether a failed registered launch
// must keep the runtime it attached to instead of rolling it back.
func retainsRuntimeOnLaunchRollback(execution *AgentExecution) bool {
	if execution == nil {
		return false
	}
	if execution.RuntimeName == agentruntime.RuntimeStandalone &&
		execution.startupDispositionSnapshot() == AgentStartupReattachedExisting {
		return true
	}
	if execution.RuntimeName == agentruntime.RuntimeKubernetes {
		return execution.isResumedSession || execution.attachedExistingCompute
	}
	return (execution.RuntimeName == agentruntime.RuntimeRemoteDocker ||
		execution.RuntimeName == agentruntime.RuntimeDocker) && execution.attachedExistingCompute
}
