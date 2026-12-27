package lifecycle

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"strings"

	"github.com/containerd/errdefs"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/docker"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/common/logger"
)

const (
	MetadataKeyDockerJournalVolume = "docker_journal_volume"

	dockerJournalVolumeLabelManaged     = "kandev.managed"
	dockerJournalVolumeLabelJournalRoot = "kandev.journal_root"
	dockerJournalVolumeLabelEnvironment = "kandev.environment_id"
	dockerJournalVolumeLabelTask        = "kandev.task_id"
	dockerJournalVolumeLabelSession     = "kandev.session_id"
	dockerJournalVolumeNamePrefix       = "kandev-journal-"
)

func dockerJournalVolumeName(req *ExecutorCreateRequest) string {
	if req == nil {
		return ""
	}
	labels := dockerJournalVolumeLabels(req)
	owner := labels[dockerJournalVolumeLabelEnvironment]
	if owner == "" {
		owner = labels[dockerJournalVolumeLabelTask]
	}
	if owner == "" {
		owner = labels[dockerJournalVolumeLabelSession]
	}
	// A new container gets a separate volume. Siblings joining a verified
	// existing container inherit its volume, while retaining individual paths.
	sum := sha256.Sum256([]byte(owner + "\x00" + req.DurableJournalOwnerID))
	return dockerJournalVolumeNamePrefix + hex.EncodeToString(sum[:8])
}

func dockerJournalVolumeLabels(req *ExecutorCreateRequest) map[string]string {
	if req == nil {
		return dockerJournalVolumeLabelsForTask("", "", "")
	}
	return dockerJournalVolumeLabelsForTask(
		req.TaskID, req.TaskEnvironmentID, req.SessionID,
	)
}

func dockerJournalVolumeLabelsForTask(taskID, environmentID, sessionID string) map[string]string {
	labels := map[string]string{
		dockerJournalVolumeLabelManaged:     boolStringTrue,
		dockerJournalVolumeLabelJournalRoot: durableJournalContainerRoot,
	}
	switch {
	case strings.TrimSpace(environmentID) != "":
		labels[dockerJournalVolumeLabelEnvironment] = environmentID
	case strings.TrimSpace(taskID) != "":
		labels[dockerJournalVolumeLabelTask] = taskID
	case strings.TrimSpace(sessionID) != "":
		labels[dockerJournalVolumeLabelSession] = sessionID
	}
	return labels
}

func dockerJournalVolumeMount(config ContainerConfig) (docker.MountConfig, bool) {
	if config.JournalVolume == "" || config.DurableJournalContainerPath == "" {
		return docker.MountConfig{}, false
	}
	return docker.MountConfig{
		Source:   config.JournalVolume,
		Target:   durableJournalContainerRoot,
		Volume:   true,
		NoCopy:   true,
		ReadOnly: false,
	}, true
}

func prepareDockerJournalVolume(
	ctx context.Context,
	client *docker.Client,
	config ContainerConfig,
	req *ExecutorCreateRequest,
) (bool, error) {
	if config.JournalVolume == "" {
		return false, nil
	}
	if client == nil {
		return false, fmt.Errorf("remote docker journal volume requires a Docker daemon client")
	}
	if config.JournalVolumeRequireExisting {
		volume, found, err := client.InspectVolume(ctx, config.JournalVolume)
		if err != nil {
			return false, fmt.Errorf("verify retained Docker journal volume: %w", err)
		}
		if !found {
			return false, fmt.Errorf("retained Docker journal volume %s is missing", config.JournalVolume)
		}
		if err := verifyDockerJournalVolumeOwner(volume, req); err != nil {
			return false, err
		}
		return false, nil
	}
	_, existed, err := client.InspectVolume(ctx, config.JournalVolume)
	if err != nil {
		return false, fmt.Errorf("inspect Docker journal volume: %w", err)
	}
	if _, err := client.EnsureVolume(ctx, config.JournalVolume, dockerJournalVolumeLabels(req)); err != nil {
		return false, fmt.Errorf("prepare Docker journal volume: %w", err)
	}
	return !existed, nil
}

func recordDockerJournalMetadata(req *ExecutorCreateRequest, config ContainerConfig) {
	if req == nil || config.JournalVolume == "" {
		return
	}
	if req.Metadata == nil {
		req.Metadata = make(map[string]interface{})
	}
	req.Metadata[MetadataKeyDockerJournalVolume] = config.JournalVolume
	req.Metadata[MetadataKeyDurableJournalPath] = config.DurableJournalContainerPath
	req.Metadata[MetadataKeyDurableJournalOwnerID] = req.DurableJournalOwnerID
	req.Metadata[MetadataKeyDeliveryRetention] = DeliveryRetentionJournaled
}

func copyDockerJournalMetadata(dst map[string]interface{}, req *ExecutorCreateRequest) {
	if dst == nil || req == nil {
		return
	}
	src := req.Metadata
	// Retirement must verify the same environment label used when creating the volume.
	if req.TaskEnvironmentID != "" && getMetadataString(src, MetadataKeyDockerJournalVolume) != "" {
		dst[MetadataKeyTaskEnvironmentID] = req.TaskEnvironmentID
	}
	for _, key := range []string{
		MetadataKeyDockerJournalVolume, MetadataKeyDurableJournalPath,
		MetadataKeyDurableJournalOwnerID, MetadataKeyDeliveryRetention,
	} {
		if value, ok := src[key]; ok {
			dst[key] = value
		}
	}
}

func verifyDockerJournalVolumeOwner(volume docker.VolumeInfo, req *ExecutorCreateRequest) error {
	labels := dockerJournalVolumeLabels(req)
	for key, want := range labels {
		if volume.Labels[key] != want {
			return fmt.Errorf("docker journal volume %s has foreign owner label %s", volume.Name, key)
		}
	}
	return nil
}

func verifyRemoteDockerJournalStorage(
	ctx context.Context,
	client *docker.Client,
	req *ExecutorCreateRequest,
	containerID string,
) error {
	if req == nil || client == nil {
		return nil
	}
	volumeName := strings.TrimSpace(getMetadataString(req.Metadata, MetadataKeyDockerJournalVolume))
	if volumeName == "" {
		return nil
	}
	owner := strings.TrimSpace(getMetadataString(req.Metadata, MetadataKeyDurableJournalOwnerID))
	if !journal.ValidOwnerID(owner) {
		return fmt.Errorf("recorded remote Docker journal owner is invalid")
	}
	expectedPath := path.Join(durableJournalContainerRoot, owner, "delivery.bbolt")
	if getMetadataString(req.Metadata, MetadataKeyDurableJournalPath) != expectedPath {
		return fmt.Errorf("recorded remote Docker journal path does not match its retained owner")
	}
	info, err := client.GetContainerInfo(ctx, containerID)
	if err != nil {
		return fmt.Errorf("inspect retained Docker container mounts: %w", err)
	}
	if info == nil || info.ID != containerID {
		return fmt.Errorf("retained Docker container identity changed")
	}
	if err := verifyDockerJournalVolumeMount(info, volumeName); err != nil {
		return err
	}
	volume, found, err := client.InspectVolume(ctx, volumeName)
	if err != nil {
		return fmt.Errorf("inspect retained Docker journal volume: %w", err)
	}
	if !found {
		return fmt.Errorf("retained Docker journal volume %s is missing", volumeName)
	}
	return verifyDockerJournalVolumeOwner(volume, req)
}

func prepareRemoteDockerReconnectJournal(
	ctx context.Context,
	client *docker.Client,
	req *ExecutorCreateRequest,
	info *docker.ContainerInfo,
) error {
	if info == nil || info.ID == "" {
		return fmt.Errorf("retained Docker container identity is missing")
	}
	if getMetadataString(req.Metadata, MetadataKeyDockerJournalVolume) != "" {
		return verifyRemoteDockerJournalStorage(ctx, client, req, info.ID)
	}
	if req.PreviousExecutionID != "" || getMetadataString(req.Metadata, MetadataKeyDurableJournalPath) != "" ||
		!journal.ValidOwnerID(req.DurableJournalOwnerID) {
		return nil
	}
	for _, mount := range info.MountDetails {
		if mount.Destination != durableJournalContainerRoot {
			continue
		}
		if mount.Name == "" {
			return fmt.Errorf("retained Docker journal mount has no named volume")
		}
		binding := ContainerConfig{
			JournalVolume:               mount.Name,
			DurableJournalContainerPath: path.Join(durableJournalContainerRoot, req.DurableJournalOwnerID, "delivery.bbolt"),
		}
		candidate := *req
		candidate.Metadata = copyExecutionCreateMetadata(req.Metadata)
		recordDockerJournalMetadata(&candidate, binding)
		if err := verifyRemoteDockerJournalStorage(ctx, client, &candidate, info.ID); err != nil {
			return err
		}
		// A successor of this session, such as the next account of a dynamic
		// profile, starts without a previous execution but finds its journal.
		retained, err := client.ContainerPathExists(ctx, info.ID, binding.DurableJournalContainerPath)
		if err != nil {
			return err
		}
		recordDockerJournalMetadata(req, binding)
		req.DurableJournalInitialize = boolPtr(!retained)
		return nil
	}
	return nil
}

func verifyDockerJournalVolumeMount(info *docker.ContainerInfo, volumeName string) error {
	if info == nil {
		return fmt.Errorf("docker container info is unavailable")
	}
	matches := 0
	for _, mount := range info.MountDetails {
		if mount.Destination != durableJournalContainerRoot {
			continue
		}
		if mount.Type != "volume" || mount.Name != volumeName || !mount.ReadWrite {
			return fmt.Errorf("docker journal volume %s is not mounted writable at %s",
				volumeName, durableJournalContainerRoot)
		}
		matches++
	}
	if matches != 1 {
		return fmt.Errorf("docker journal volume %s is not mounted exactly once at %s",
			volumeName, durableJournalContainerRoot)
	}
	return nil
}

func cleanupDurableJournalVolume(
	ctx context.Context,
	client *docker.Client,
	instance *ExecutorInstance,
	log *logger.Logger,
) error {
	if instance == nil || client == nil {
		return nil
	}
	volumeName := strings.TrimSpace(getMetadataString(instance.Metadata, MetadataKeyDockerJournalVolume))
	if volumeName == "" || !removesOwnedTaskState(instance.StopReason) {
		return nil
	}
	volume, found, err := client.InspectVolume(ctx, volumeName)
	if err != nil {
		return fmt.Errorf("inspect Docker journal volume for retirement: %w", err)
	}
	if !found {
		delete(instance.Metadata, MetadataKeyDockerJournalVolume)
		return nil
	}
	expected := dockerJournalVolumeLabelsForTask(
		instance.TaskID, getMetadataString(instance.Metadata, MetadataKeyTaskEnvironmentID), instance.SessionID,
	)
	for key, want := range expected {
		if volume.Labels[key] != want {
			if log != nil {
				log.Warn("preserving Docker journal volume with foreign ownership labels",
					zap.String("volume", volumeName), zap.String("label", key))
			}
			return fmt.Errorf("docker journal volume %s has foreign owner label %s", volumeName, key)
		}
	}
	if err := client.RemoveVolume(ctx, volumeName); err != nil {
		if log != nil {
			log.Warn("failed to release Docker journal volume", zap.String("volume", volumeName), zap.Error(err))
		}
		return err
	}
	delete(instance.Metadata, MetadataKeyDockerJournalVolume)
	if log != nil {
		log.Info("released Docker journal volume after terminal retirement", zap.String("volume", volumeName))
	}
	return nil
}

func remoteDockerJournalReplacementAllowed(
	ctx context.Context,
	session *remoteDockerSession,
	req *ExecutorCreateRequest,
) error {
	if req == nil || session == nil || session.dockerClient == nil {
		return nil
	}
	if getMetadataString(req.Metadata, MetadataKeyDockerJournalVolume) == "" {
		return nil
	}
	ref, err := resolveReconnectContainerRef(req)
	if err != nil {
		return fmt.Errorf("remote Docker journaled session has no verifiable container identity: %w", err)
	}
	info, err := session.dockerClient.GetContainerInfo(ctx, ref)
	if err != nil {
		if errdefs.IsNotFound(err) {
			return nil
		}
		return fmt.Errorf("inspect remote Docker journaled container %s before replacement: %w", ref, err)
	}
	if info == nil {
		return fmt.Errorf("inspect remote Docker journaled container %s returned no identity", ref)
	}
	return fmt.Errorf("remote Docker journaled container %s still exists; refusing replacement over its journal",
		info.ID)
}
