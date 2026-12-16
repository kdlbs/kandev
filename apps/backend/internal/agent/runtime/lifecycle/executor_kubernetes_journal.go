package lifecycle

import (
	"errors"
	"fmt"
	"path"
	"strings"

	kubeexecutor "github.com/kandev/kandev/internal/agent/kubernetes"
	"github.com/kandev/kandev/internal/agentctl/journal"
)

func kubernetesWorkspaceMode(metadata map[string]interface{}) kubeexecutor.WorkspaceMode {
	mode := getMetadataString(metadata, MetadataKeyKubernetesRuntimeWorkspaceMode)
	if mode == "" {
		mode = getMetadataString(metadata, MetadataKeyKubernetesWorkspaceMode)
	}
	return kubeexecutor.WorkspaceMode(mode)
}

func kubernetesJournalPathFor(
	mode kubeexecutor.WorkspaceMode,
	layout kubeexecutor.StorageLayout,
	owner string,
) (string, error) {
	if mode != kubeexecutor.WorkspaceModeManagedPVC && mode != kubeexecutor.WorkspaceModeExistingClaim {
		return "", nil
	}
	if !journal.ValidOwnerID(owner) {
		return "", fmt.Errorf("kubernetes lifecycle: journal owner id is invalid")
	}
	root := path.Join(kubernetesWorkspacePath, ".kandev", "agentctl-journals")
	if layout == kubeexecutor.StorageLayoutSplitV1 {
		root = durableJournalContainerRoot
	}
	return path.Join(root, owner, "delivery.bbolt"), nil
}

func applyKubernetesJournalMetadata(
	metadata map[string]interface{},
	req *ExecutorCreateRequest,
	layout kubeexecutor.StorageLayout,
) {
	if metadata == nil || req == nil {
		return
	}
	mode := kubernetesWorkspaceMode(metadata)
	switch mode {
	case kubeexecutor.WorkspaceModeManagedPVC, kubeexecutor.WorkspaceModeExistingClaim:
		journalPath, err := kubernetesJournalPathFor(mode, layout, req.DurableJournalOwnerID)
		if err != nil || journalPath == "" {
			metadata[MetadataKeyDeliveryRetention] = DeliveryRetentionUnknown
			return
		}
		metadata[MetadataKeyDurableJournalPath] = journalPath
		metadata[MetadataKeyDurableJournalOwnerID] = req.DurableJournalOwnerID
		metadata[MetadataKeyDeliveryRetention] = DeliveryRetentionJournaled
		copyKubernetesJournalMetadata(req.Metadata, metadata)
	case kubeexecutor.WorkspaceModeEmptyDir:
		metadata[MetadataKeyDeliveryRetention] = DeliveryRetentionLimited
		delete(metadata, MetadataKeyDurableJournalPath)
		delete(metadata, MetadataKeyDurableJournalOwnerID)
	default:
		metadata[MetadataKeyDeliveryRetention] = DeliveryRetentionUnknown
	}
}

func copyKubernetesJournalMetadata(dst, src map[string]interface{}) {
	if dst == nil {
		return
	}
	for _, key := range []string{
		MetadataKeyDurableJournalPath, MetadataKeyDurableJournalOwnerID, MetadataKeyDeliveryRetention,
	} {
		if value, ok := src[key]; ok {
			dst[key] = value
		}
	}
}

func validateKubernetesJournalRequest(req *ExecutorCreateRequest) error {
	if req == nil {
		return nil
	}
	mode := kubernetesWorkspaceMode(req.Metadata)
	owner := strings.TrimSpace(req.DurableJournalOwnerID)
	if err := validateKubernetesJournalModeRequest(req, mode, owner); err != nil {
		return err
	}
	recordedPath := strings.TrimSpace(getMetadataString(req.Metadata, MetadataKeyDurableJournalPath))
	if recordedPath == "" && !strings.EqualFold(getMetadataString(req.Metadata, MetadataKeyDeliveryRetention), DeliveryRetentionJournaled) {
		return nil
	}
	return validateRecordedKubernetesJournalRequest(req, mode, owner, recordedPath)
}

func validateKubernetesJournalModeRequest(req *ExecutorCreateRequest, mode kubeexecutor.WorkspaceMode, owner string) error {
	switch mode {
	case kubeexecutor.WorkspaceModeManagedPVC, kubeexecutor.WorkspaceModeExistingClaim:
		if owner != "" && !journal.ValidOwnerID(owner) {
			return errors.New("kubernetes lifecycle: journal owner id is invalid")
		}
	case kubeexecutor.WorkspaceModeEmptyDir:
		if strings.EqualFold(getMetadataString(req.Metadata, MetadataKeyDeliveryRetention), DeliveryRetentionJournaled) ||
			getMetadataString(req.Metadata, MetadataKeyDurableJournalPath) != "" {
			return errors.New("kubernetes lifecycle: ephemeral workspace cannot retain a durable journal")
		}
	}
	return nil
}

func validateRecordedKubernetesJournalRequest(
	req *ExecutorCreateRequest,
	mode kubeexecutor.WorkspaceMode,
	owner, recordedPath string,
) error {
	recordedOwner := strings.TrimSpace(getMetadataString(req.Metadata, MetadataKeyDurableJournalOwnerID))
	if recordedOwner == "" {
		recordedOwner = owner
	}
	if !journal.ValidOwnerID(recordedOwner) {
		return errors.New("kubernetes lifecycle: recorded journal owner is invalid")
	}
	layout, err := kubeexecutor.ParseStorageLayout(getMetadataString(req.Metadata, MetadataKeyKubernetesStorageLayout))
	if err != nil {
		return err
	}
	expected, err := kubernetesJournalPathFor(mode, layout, recordedOwner)
	if err != nil {
		return err
	}
	if expected == "" || recordedPath != expected {
		return errors.New("kubernetes lifecycle: recorded journal path does not match retained storage owner")
	}
	if owner != "" && owner != recordedOwner {
		return errors.New("kubernetes lifecycle: request journal owner does not match recorded owner")
	}
	return nil
}

func validateKubernetesRecordedJournal(recorded kubernetesRecordedState) error {
	journaled := strings.EqualFold(recorded.deliveryRetention, DeliveryRetentionJournaled)
	if recorded.workspaceMode == kubeexecutor.WorkspaceModeEmptyDir {
		if journaled || recorded.journalPath != "" || recorded.journalOwner != "" {
			return errors.New("kubernetes lifecycle: ephemeral workspace cannot retain a durable journal")
		}
		return nil
	}
	if !journaled && recorded.journalPath == "" && recorded.journalOwner == "" {
		return nil
	}
	if !journal.ValidOwnerID(recorded.journalOwner) {
		return errors.New("kubernetes lifecycle: recorded journal owner is invalid")
	}
	expected, err := kubernetesJournalPathFor(recorded.workspaceMode, recorded.storageLayout, recorded.journalOwner)
	if err != nil {
		return err
	}
	if expected == "" || recorded.journalPath != expected {
		return errors.New("kubernetes lifecycle: recorded journal path does not match retained storage owner")
	}
	if journaled && recorded.journalPath == "" {
		return errors.New("kubernetes lifecycle: journaled workspace has no recorded journal path")
	}
	return nil
}
