package lifecycle

import (
	"context"
	"errors"
	"fmt"

	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"go.uber.org/zap"
)

func (r *RemoteDockerExecutor) stopWorkspaceHelper(ctx context.Context, instance *ExecutorInstance) error {
	if instance.ContainerID == "" || instance.AuthToken == "" {
		return errors.New("workspace helper identity unavailable")
	}
	session, closeSession, err := r.workspacePromotionSession(ctx, instance)
	if err != nil {
		return err
	}
	if closeSession != nil {
		defer closeSession()
	}
	if session.endpoints == nil {
		return errors.New("remote docker: helper control endpoint is unavailable")
	}
	host, port, err := session.endpoints.Resolve(ctx, instance.ContainerID, AgentCtlPort, instance.ContainerIP)
	if err != nil {
		return fmt.Errorf("remote docker: resolve helper control endpoint: %w", err)
	}
	control := agentctl.NewControlClient(host, port, r.logger, agentctl.WithControlAuthToken(instance.AuthToken))
	defer control.Close()
	instanceID := getMetadataString(instance.Metadata, MetadataKeyRemoteDockerAgentctlInstanceID)
	if instanceID == "" {
		instanceID = instance.InstanceID
	}
	return control.DeleteInstance(ctx, instanceID)
}

func (r *RemoteDockerExecutor) workspacePromotionSession(
	ctx context.Context, instance *ExecutorInstance,
) (*remoteDockerSession, func(), error) {
	r.mu.Lock()
	session := r.sessions[instance.InstanceID]
	r.mu.Unlock()
	if session != nil {
		return session, nil, nil
	}
	return r.reconnectWorkspacePromotionSession(ctx, instance)
}

func (r *RemoteDockerExecutor) reconnectWorkspacePromotionSession(
	ctx context.Context, instance *ExecutorInstance,
) (*remoteDockerSession, func(), error) {
	target, err := r.workspacePromotionTarget(instance)
	if err != nil {
		return nil, nil, err
	}
	if target == nil {
		return nil, nil, fmt.Errorf("remote docker: no target is available to stop helper %s", instance.InstanceID)
	}
	if r.connect == nil {
		return nil, nil, errors.New("remote docker: connection factory is unavailable")
	}
	target = cloneRemoteDockerTargetMetadata(target)
	target[MetadataKeyContainerID] = instance.ContainerID
	session, err := r.connect(ctx, &ExecutorCreateRequest{InstanceID: instance.InstanceID, Metadata: target})
	if err != nil {
		return nil, nil, fmt.Errorf("remote docker: reconnect to stop helper %s: %w", instance.InstanceID, err)
	}
	if session == nil {
		return nil, nil, fmt.Errorf("remote docker: reconnect returned no session for helper %s", instance.InstanceID)
	}
	closeSession := func() {
		if err := session.close(); err != nil {
			r.logger.Warn("failed to close the helper promotion connection",
				zap.String("instance_id", instance.InstanceID), zap.Error(err))
		}
	}
	return session, closeSession, nil
}

func (r *RemoteDockerExecutor) workspacePromotionTarget(instance *ExecutorInstance) (map[string]interface{}, error) {
	if target := r.target(instance.InstanceID); target != nil {
		return target, nil
	}
	return persistedRemoteDockerTarget(instance)
}
