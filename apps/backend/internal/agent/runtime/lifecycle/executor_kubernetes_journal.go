package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	kubeexecutor "github.com/kandev/kandev/internal/agent/kubernetes"
	"github.com/kandev/kandev/internal/agentctl/journal"
	corev1 "k8s.io/api/core/v1"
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

// Suspension can retire a session's runtime row while its PVC retains the
// journal. Only an absent owner directory permits first use by a new sibling.
func prepareSharedKubernetesJournal(ctx context.Context, streams kubeexecutor.PodExecutor, req *ExecutorCreateRequest, pod *corev1.Pod, container string) error {
	if req.DurableJournalOwnerID == "" || getMetadataString(req.Metadata, MetadataKeyDurableJournalPath) != "" {
		return nil
	}
	layout, err := kubeexecutor.ParseStorageLayout(getMetadataString(req.Metadata, MetadataKeyKubernetesStorageLayout))
	if err != nil {
		return err
	}
	file, err := kubernetesJournalPathFor(kubernetesWorkspaceMode(req.Metadata), layout, req.DurableJournalOwnerID)
	if err != nil || file == "" {
		return err
	}
	const inspectOwner = `
owner="$1"
dir="$2"
if [ -L "$dir" ] || [ -L "$dir/.owner" ] || [ -L "$dir/.initialize" ] ||
   [ -L "$dir/.lost" ] || [ -L "$dir/delivery.bbolt" ]; then exit 1; fi
if [ ! -e "$dir" ]; then
  printf owner-absent
elif [ ! -e "$dir/delivery.bbolt" ] && [ ! -e "$dir/.lost" ] &&
     [ -f "$dir/.initialize" ] && [ "$(cat "$dir/.initialize")" = "$owner" ] &&
     { [ ! -e "$dir/.owner" ] || { [ -f "$dir/.owner" ] && [ "$(cat "$dir/.owner")" = "$owner" ]; }; }; then
  printf owner-prepared
else
  printf owner-present
fi`
	var output strings.Builder
	err = streams.Exec(ctx, kubeexecutor.ExecRequest{
		Namespace: pod.Namespace, Pod: pod.Name, PodUID: pod.UID, Container: container,
		Command: []string{"sh", "-c", inspectOwner, "sh", req.DurableJournalOwnerID, path.Dir(file)},
		Stdout:  &output, Stderr: io.Discard,
	})
	if err != nil {
		return fmt.Errorf("inspect Kubernetes journal owner: %w", err)
	}
	switch output.String() {
	case "owner-present":
		req.DurableJournalInitialize = boolPtr(false)
	case "owner-absent", "owner-prepared":
		req.DurableJournalInitialize = boolPtr(true)
	default:
		return errors.New("kubernetes journal owner state is unknown")
	}
	return nil
}
