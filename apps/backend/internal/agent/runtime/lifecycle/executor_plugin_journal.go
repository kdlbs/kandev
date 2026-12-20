package lifecycle

import (
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kdlbs/kandev/pluginsdk"
)

const (
	pluginJournalStorageVersion = 1
	pluginJournalLifetime       = "resource"
)

type pluginJournalBinding struct {
	Path        string
	OwnerID     string
	Retention   string
	Capable     bool
	Unavailable bool
}

func resolvePluginJournalBinding(
	req *ExecutorCreateRequest,
	resource *pluginsdk.ExecutorResourceDescriptor,
) (pluginJournalBinding, error) {
	if resource == nil {
		return pluginJournalBinding{Retention: DeliveryRetentionLimited}, nil
	}
	storage := resource.GetJournalStorage()
	if storage == nil {
		return pluginJournalBinding{Retention: DeliveryRetentionLimited}, nil
	}
	if storage.GetVersion() != pluginJournalStorageVersion {
		// Unrecognized optional capability support is treated as unavailable
		// before launch rather than silently accepting an unknown contract.
		return pluginJournalBinding{Retention: DeliveryRetentionLimited, Unavailable: true}, nil
	}
	root := storage.GetRoot()
	if err := validatePluginJournalRoot(root); err != nil {
		return pluginJournalBinding{}, err
	}
	identity := strings.TrimSpace(storage.GetResourceIdentity())
	handle := strings.TrimSpace(resource.GetResourceHandle())
	if identity == "" || handle == "" || identity != handle {
		return pluginJournalBinding{}, errors.New("plugin journal resource identity conflicts with the retained resource")
	}
	lifetime := strings.ToLower(strings.TrimSpace(storage.GetLifetime()))
	if lifetime != pluginJournalLifetime {
		return pluginJournalBinding{}, fmt.Errorf("plugin journal lifetime %q is unsupported", storage.GetLifetime())
	}
	owner := ""
	if req != nil {
		owner = strings.TrimSpace(req.DurableJournalOwnerID)
		if owner == "" && req.Metadata != nil {
			owner = strings.TrimSpace(getMetadataString(req.Metadata, MetadataKeyDurableJournalOwnerID))
		}
	}
	if !journal.ValidOwnerID(owner) {
		return pluginJournalBinding{}, errors.New("plugin journal owner id is invalid")
	}
	return pluginJournalBinding{
		Path: path.Join(root, owner, "delivery.bbolt"), OwnerID: owner,
		Retention: DeliveryRetentionJournaled, Capable: true,
	}, nil
}

func validatePluginJournalRoot(root string) error {
	if root == "" || root != strings.TrimSpace(root) || strings.ContainsAny(root, "\x00\r\n\\") {
		return errors.New("plugin journal root is invalid")
	}
	if !path.IsAbs(root) || path.Clean(root) != root || root == "/" {
		return errors.New("plugin journal root must be a clean absolute path")
	}
	if root == pluginExecutorWorkspacePath || strings.HasPrefix(root, pluginExecutorWorkspacePath+"/") {
		return errors.New("plugin journal root must be private storage outside the workspace")
	}
	return nil
}

func applyPluginJournalMetadata(req *ExecutorCreateRequest, binding pluginJournalBinding) {
	if req == nil {
		return
	}
	if req.Metadata == nil {
		req.Metadata = make(map[string]interface{})
	}
	if binding.Capable && binding.Path != "" {
		req.Metadata[MetadataKeyDurableJournalPath] = binding.Path
		req.Metadata[MetadataKeyDurableJournalOwnerID] = binding.OwnerID
		req.Metadata[MetadataKeyDeliveryRetention] = DeliveryRetentionJournaled
		return
	}
	delete(req.Metadata, MetadataKeyDurableJournalPath)
	delete(req.Metadata, MetadataKeyDurableJournalOwnerID)
	req.Metadata[MetadataKeyDeliveryRetention] = DeliveryRetentionLimited
}

func pluginAgentctlJournalPath(req *ExecutorCreateRequest) (string, error) {
	if req == nil || req.Metadata == nil {
		return "", nil
	}
	journalPath := strings.TrimSpace(getMetadataString(req.Metadata, MetadataKeyDurableJournalPath))
	if journalPath == "" {
		if strings.EqualFold(getMetadataString(req.Metadata, MetadataKeyDeliveryRetention), DeliveryRetentionJournaled) {
			return "", errors.New("plugin journaled owner has no recorded journal path")
		}
		return "", nil
	}
	owner := strings.TrimSpace(getMetadataString(req.Metadata, MetadataKeyDurableJournalOwnerID))
	if !journal.ValidOwnerID(owner) {
		return "", errors.New("plugin journal owner id is invalid")
	}
	if !path.IsAbs(journalPath) || path.Clean(journalPath) != journalPath {
		return "", errors.New("plugin journal path is invalid")
	}
	return journalPath, nil
}

func validatePluginExecutorJournalBinding(
	metadata map[string]interface{},
	resource *pluginsdk.ExecutorResourceDescriptor,
) error {
	recordedPath := strings.TrimSpace(getMetadataString(metadata, MetadataKeyDurableJournalPath))
	recordedRetention := strings.TrimSpace(getMetadataString(metadata, MetadataKeyDeliveryRetention))
	recordedOwner := strings.TrimSpace(getMetadataString(metadata, MetadataKeyDurableJournalOwnerID))
	required := recordedPath != "" || strings.EqualFold(recordedRetention, DeliveryRetentionJournaled)
	if !required {
		return nil
	}
	req := &ExecutorCreateRequest{
		DurableJournalOwnerID: recordedOwner,
		Metadata:              metadata,
	}
	binding, err := resolvePluginJournalBinding(req, resource)
	if err != nil {
		return err
	}
	if !binding.Capable {
		return errors.New("plugin resource no longer exposes the required journal storage")
	}
	if recordedPath == "" {
		return errors.New("plugin journaled owner has no recorded journal path")
	}
	if !strings.EqualFold(recordedRetention, DeliveryRetentionJournaled) ||
		binding.OwnerID != recordedOwner || binding.Path != recordedPath {
		return errors.New("plugin journal storage changed from the recorded owner binding")
	}
	return nil
}

func copyPluginJournalMetadata(dst, src map[string]interface{}) {
	if dst == nil {
		return
	}
	for _, key := range []string{
		MetadataKeyDurableJournalPath, MetadataKeyDurableJournalOwnerID, MetadataKeyDeliveryRetention,
	} {
		if value, ok := src[key]; ok {
			if _, exists := dst[key]; !exists {
				dst[key] = value
			}
		}
	}
}
