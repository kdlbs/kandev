package lifecycle

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/executor"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/retention"
)

type workspaceRetentionReader interface {
	HasRetainedTaskWorkspace(context.Context, string) (bool, error)
}

// Provider stops can destroy the only copy of a workspace. Standalone stops
// terminate local processes without removing the checkout.
func (m *Manager) stopWorkspaceRuntime(ctx context.Context, backend ExecutorBackend, instance *ExecutorInstance, force bool) error {
	if standalone, ok := backend.(*StandaloneExecutor); ok && instance.resumeWorkspaceStop != nil {
		return standalone.stopWorkspaceForResume(ctx, instance)
	}
	// An admitted stop must finish disposal even after the requesting client leaves.
	if ctx.Err() != nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
	}
	ctx, releaseRetention, retentionErr := retention.AcquireMutation(ctx)
	if retentionErr != nil {
		return retentionErr
	}
	defer releaseRetention()

	if backend.Name() != executor.NameStandalone {
		sandboxID, _ := instance.Metadata[MetadataKeySpriteName].(string)
		if err := m.checkRetainedWorkspaceResource(ctx, instance.TaskID, instance.InstanceID, instance.ContainerID, sandboxID); err != nil {
			return err
		}
	}

	return backend.StopInstance(ctx, instance, force)
}

func (m *Manager) stopWorkspaceRuntimeAndRelease(ctx context.Context, backend ExecutorBackend, instance *ExecutorInstance, force bool) error {
	if backend == nil || instance == nil {
		return nil
	}
	if instance.StopReason == "" {
		instance.StopReason = StopReasonLaunchRollback
	}
	if err := m.stopWorkspaceRuntime(ctx, backend, instance, force); err != nil {
		return err
	}
	return releaseExecutorInstanceRuntimeInventory(ctx, instance)
}

// rollbackPreservesRuntime reports whether a failed launch attempt attached to
// existing compute and therefore must not destroy it. Before an AgentExecution
// exists, ExecutorInstance.ReusedWorkspace is the only provenance; afterwards
// the execution's immutable attachment record is authoritative, with the
// instance field retaining its value as a defensive fallback.
func rollbackPreservesRuntime(execInstance *ExecutorInstance, execution *AgentExecution) bool {
	if execution != nil && retainsRuntimeOnLaunchRollback(execution) {
		return true
	}
	if adoptionPreservesPeer(execInstance, execution) {
		return true
	}
	if execInstance == nil || !execInstance.ReusedWorkspace {
		return false
	}
	switch execInstance.RuntimeName {
	case agentruntime.RuntimeDocker, agentruntime.RuntimeRemoteDocker, agentruntime.RuntimeKubernetes:
		return true
	default:
		return false
	}
}

// stopLaunchRuntimeOnRollback routes every post-attachment launch failure
// through one retention policy. A retained runtime releases only attempt-local
// transport; fresh allocations and explicit cleanup keep destructive authority.
func (m *Manager) stopLaunchRuntimeOnRollback(
	ctx context.Context,
	backend ExecutorBackend,
	instance *ExecutorInstance,
	execution *AgentExecution,
) error {
	if backend == nil || instance == nil {
		return nil
	}
	if !rollbackPreservesRuntime(instance, execution) {
		return m.stopWorkspaceRuntimeAndRelease(ctx, backend, instance, true)
	}
	if adoptionPreservesPeer(instance, execution) {
		// A failed adoption owns only the transport client it opened. Keep the
		// selected peer process, journal handle, and MCP claims for retry and
		// explicit Stop.
		return nil
	}
	if instance.RuntimeName == agentruntime.RuntimeRemoteDocker ||
		instance.RuntimeName == agentruntime.RuntimeDocker {
		// Preserve the retained container even if an earlier stop attempt was
		// unconfirmed, and overwrite a destructive preset reason. This reason is
		// also what a later retry expects.
		instance.StopReason = StopReasonAgentBootstrapFailed
	}
	m.cleanupAttemptCreatedLocalDockerHelper(ctx, backend, instance, execution)
	return m.stopWorkspaceRuntime(ctx, backend, instance, false)
}

// cleanupAttemptCreatedLocalDockerHelper removes only the exact helper this
// attempt created inside a retained container. An adopted helper has no
// affirmative creation evidence and is left untouched.
func (m *Manager) cleanupAttemptCreatedLocalDockerHelper(
	ctx context.Context, backend ExecutorBackend, instance *ExecutorInstance, execution *AgentExecution,
) {
	docker, ok := backend.(*DockerExecutor)
	if !ok {
		return
	}
	helperID := ""
	if instance != nil {
		helperID = instance.CreatedAgentctlInstanceID
	}
	if helperID == "" && execution != nil {
		helperID = execution.attemptCreatedAgentctlInstanceID
	}
	if helperID == "" {
		return
	}
	containerID, containerIP, token := "", "", ""
	if instance != nil {
		containerID, containerIP = instance.ContainerID, instance.ContainerIP
		token = instance.ControlAuthToken
		if token == "" {
			token = instance.AuthToken
		}
	}
	if execution != nil {
		if containerID == "" {
			containerID, containerIP = execution.ContainerID, execution.ContainerIP
		}
		if token == "" {
			token = execution.agentctlControlToken
		}
	}
	if err := docker.deleteAttemptCreatedAgentctlInstance(ctx, containerID, containerIP, helperID, token); err != nil {
		executionID := ""
		if execution != nil {
			executionID = execution.ID
		}
		m.logger.Warn("failed to remove attempt-created agentctl helper during launch rollback",
			zap.String("execution_id", executionID),
			zap.String("helper_id", helperID),
			zap.Error(err))
	}
}

func (m *Manager) checkRetainedWorkspaceResource(ctx context.Context, taskID string, resourceIDs ...string) error {
	var retained bool
	var err error
	if reader, ok := m.runningWriter.(interface {
		HasRetainedWorkspaceResource(context.Context, string, ...string) (bool, error)
	}); ok {
		retained, err = reader.HasRetainedWorkspaceResource(ctx, taskID, resourceIDs...)
	} else if reader, ok := m.runningWriter.(workspaceRetentionReader); ok {
		retained, err = reader.HasRetainedTaskWorkspace(ctx, taskID)
	}
	if err != nil {
		return fmt.Errorf("check workspace retention: %w", err)
	}
	if retained {
		return fmt.Errorf("workspace retained; destructive runtime stop is disabled")
	}
	return nil
}
