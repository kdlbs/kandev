package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"path"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/docker"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// RemoveSessionDurableState removes the exact session hash from a local
// daemon-owned state volume after the backend commits deletion. Remote daemons
// defer to the next authenticated reconcile sweep.
func (r *DockerExecutor) RemoveSessionDurableState(
	ctx context.Context,
	removal *SessionDurableStateRemoval,
) error {
	if removal == nil || removal.Layout != models.TaskSessionStateLayoutDurableStateV1 {
		return nil
	}
	client, _, err := r.ensureClient()
	if err != nil {
		return err
	}
	if containerID := getMetadataString(removal.RuntimeMetadata, MetadataKeyContainerID); containerID != "" {
		err := client.RemovePathInContainer(ctx, containerID,
			path.Join(agentStateSessionsRoot, sessionStateHash(removal.SessionID)))
		if errors.Is(err, docker.ErrContainerNotRunning) {
			return ErrDurableStateRemovalUnsupported
		}
		return err
	}
	// Without a reachable container the volume mountpoint may not be a
	// backend-host path. Leave removal to the next inventory-fenced sweep.
	return fmt.Errorf("%w: no reachable container for session %s", ErrDurableStateRemovalUnsupported, removal.SessionID)
}
