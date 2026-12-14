package lifecycle

import (
	"context"
	"errors"

	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
)

// deleteAttemptCreatedAgentctlInstance removes one exact agentctl helper that
// this launch attempt created inside retained compute. Callers must supply the
// affirmative created-instance ID; an adopted or pre-existing helper has no
// such evidence and is never deleted here.
func (r *DockerExecutor) deleteAttemptCreatedAgentctlInstance(
	ctx context.Context,
	containerID, containerIP, instanceID, authToken string,
) error {
	if containerID == "" || instanceID == "" {
		return errors.New("attempt-created agentctl helper identity unavailable")
	}
	dockerClient, _, err := r.ensureClient()
	if err != nil {
		return err
	}
	host, port, err := r.resolveEndpoint(ctx, dockerClient, containerID, AgentCtlPort, containerIP)
	if err != nil {
		return err
	}
	control := agentctl.NewControlClient(host, port, r.logger, agentctl.WithControlAuthToken(authToken))
	defer control.Close()
	return control.DeleteInstance(ctx, instanceID)
}
