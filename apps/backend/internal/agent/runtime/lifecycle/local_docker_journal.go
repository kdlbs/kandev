package lifecycle

import (
	"context"
	"fmt"

	"github.com/kandev/kandev/internal/agent/docker"
	"github.com/kandev/kandev/internal/task/models"
)

func prepareLocalDockerReconnectJournal(ctx context.Context, client *docker.Client, req *ExecutorCreateRequest, containerID string) error {
	if req.ExecutorType == string(models.ExecutorTypeRemoteDocker) || req.DurableJournalInitialize != nil {
		return nil
	}
	createReq := buildReconnectCreateInstanceRequest(req, req.InstanceID)
	if createReq.DurableJournalInitialize == nil || !*createReq.DurableJournalInitialize {
		return nil
	}
	// A same-session replacement has no previous execution but retains its journal.
	retained, err := client.ContainerPathExists(ctx, containerID, createReq.DurableJournalPath)
	if err != nil {
		return fmt.Errorf("inspect retained Local Docker journal: %w", err)
	}
	req.DurableJournalInitialize = boolPtr(!retained)
	return nil
}
