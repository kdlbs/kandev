package lifecycle

import (
	"context"
	"errors"

	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
)

// stopWorkspaceHelper owns one session's agentctl instance, not its shared container.
func (r *DockerExecutor) stopWorkspaceHelper(ctx context.Context, instance *ExecutorInstance) error {
	if instance.ContainerID == "" || instance.AuthToken == "" {
		return errors.New("workspace helper identity unavailable")
	}
	dockerClient, _, err := r.ensureClient()
	if err != nil {
		return err
	}
	host, port, err := r.resolveEndpoint(ctx, dockerClient, instance.ContainerID, AgentCtlPort, instance.ContainerIP)
	if err != nil {
		return err
	}
	control := agentctl.NewControlClient(host, port, r.logger, agentctl.WithControlAuthToken(instance.AuthToken))
	defer control.Close()
	id := getMetadataString(instance.Metadata, MetadataKeyRemoteDockerAgentctlInstanceID)
	if id == "" {
		id = instance.InstanceID
	}
	return control.DeleteInstance(ctx, id)
}
