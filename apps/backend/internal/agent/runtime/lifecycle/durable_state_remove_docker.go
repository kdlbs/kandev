package lifecycle

import (
	"context"
	"path"

	"github.com/kandev/kandev/internal/task/models"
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
	if !client.LocalDaemon() {
		return ErrDurableStateRemovalUnsupported
	}
	volume := getMetadataString(removal.RuntimeMetadata, MetadataKeyDockerStateVolume)
	if volume == "" {
		volume = dockerStateVolumeNameFor(removal.TaskEnvironmentID, removal.TaskID)
	}
	if containerID := getMetadataString(removal.RuntimeMetadata, MetadataKeyContainerID); containerID != "" {
		return client.RemovePathInContainer(ctx, containerID,
			path.Join(agentStateSessionsRoot, sessionStateHash(removal.SessionID)))
	}
	if !client.LocalDaemon() {
		return ErrDurableStateRemovalUnsupported
	}
	return client.RemoveVolumeSubdir(ctx, volume, sessionStateHash(removal.SessionID),
		dockerStateVolumeLabelsFor(removal.TaskEnvironmentID))
}
