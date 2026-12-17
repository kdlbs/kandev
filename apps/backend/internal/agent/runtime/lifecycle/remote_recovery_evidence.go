package lifecycle

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentruntime"
)

func recordedAgentctlInstanceID(runtime agentruntime.Runtime, backendExecutionID string, metadata map[string]interface{}) (string, error) {
	switch runtime {
	case agentruntime.RuntimeSSH:
		if id := strings.TrimSpace(getMetadataString(metadata, MetadataKeySSHAgentctlInstanceID)); id != "" {
			return id, nil
		}
		return "", errors.New("ssh agentctl instance identity is missing")
	case agentruntime.RuntimeKubernetes:
		if id := strings.TrimSpace(getMetadataString(metadata, MetadataKeyKubernetesAgentctlInstanceID)); id != "" {
			return id, nil
		}
		return "", errors.New("kubernetes agentctl instance identity is missing")
	case agentruntime.RuntimeDocker, agentruntime.RuntimeRemoteDocker:
		// The shared Docker reconnect path can adopt a live agentctl process
		// whose instance ID predates the backend execution ID. The recorded
		// adopted identity is authoritative for both Docker runtimes.
		if id := strings.TrimSpace(getMetadataString(metadata, MetadataKeyRemoteDockerAgentctlInstanceID)); id != "" {
			return id, nil
		}
		if strings.TrimSpace(backendExecutionID) == "" {
			return "", errors.New("docker agentctl instance identity is missing")
		}
		return backendExecutionID, nil
	case agentruntime.RuntimePluginRemote:
		if _, present := metadata[MetadataKeyPluginExecutor]; present {
			inventory, err := decodePluginExecutorInventory(metadata)
			if err != nil {
				return "", fmt.Errorf("decode plugin agentctl identity: %w", err)
			}
			if id := strings.TrimSpace(inventory.RuntimeIdentity); id != "" {
				return id, nil
			}
		}
		if strings.TrimSpace(backendExecutionID) == "" {
			return "", errors.New("plugin agentctl instance identity is missing")
		}
		return backendExecutionID, nil
	default:
		if strings.TrimSpace(backendExecutionID) == "" {
			return "", errors.New("backend execution identity is missing")
		}
		return backendExecutionID, nil
	}
}

// captureAuthenticatedAgentSessionEvidence reads authenticated GET surfaces
// to prove the exact live native session and delivery owner. It never
// initializes an ACP session or loads a prompt.
func (m *Manager) captureAuthenticatedAgentSessionEvidence(ctx context.Context, instance *ExecutorInstance) error {
	if err := captureAuthenticatedRemoteAssociation(ctx, instance); err != nil {
		return err
	}
	return m.captureRemoteDeliveryEvidence(ctx, instance, instance.agentSessionAssociation)
}

func captureAuthenticatedRemoteAssociation(ctx context.Context, instance *ExecutorInstance) error {
	if instance == nil || instance.Client == nil || instance.SessionID == "" || instance.InstanceID == "" {
		return errors.New("remote recovery client identity is incomplete")
	}
	expectedID, err := recordedAgentctlInstanceID(instance.RuntimeName, instance.InstanceID, instance.Metadata)
	if err != nil {
		return err
	}
	association, err := instance.Client.GetAgentSessionAssociation(ctx)
	if err != nil {
		return fmt.Errorf("read authenticated remote session association: %w", err)
	}
	if err := validateRemoteSessionAssociation(instance, association, expectedID); err != nil {
		return err
	}
	if association.NativeSessionID != "" {
		instance.ProviderSessionID = association.NativeSessionID
	}
	instance.agentSessionAssociation = association
	return nil
}

func validateRemoteSessionAssociation(
	instance *ExecutorInstance,
	association *agentctl.AgentSessionAssociation,
	expectedID string,
) error {
	if association == nil || association.InstanceID != expectedID || association.SessionID != instance.SessionID ||
		association.IncarnationID == "" || association.HarnessGeneration == 0 {
		return fmt.Errorf("%w: authenticated remote session association does not match persisted owner", ErrDurableAdoptionIdentityMismatch)
	}
	switch association.AgentStatus {
	case agentProcessStatusRunning:
		if association.NativeSessionID == "" {
			return fmt.Errorf("%w: authenticated running session has no native session", ErrDurableAdoptionIdentityMismatch)
		}
	case agentProcessStatusStopped:
		if instance.RuntimeName != agentruntime.RuntimeRemoteDocker && instance.RuntimeName != agentruntime.RuntimePluginRemote {
			return fmt.Errorf("%w: authenticated stopped session is unsupported for this runtime", ErrDurableAdoptionIdentityMismatch)
		}
	default:
		return fmt.Errorf("%w: authenticated remote agent status is unsupported", ErrDurableAdoptionIdentityMismatch)
	}
	if instance.ProviderSessionID != "" && association.NativeSessionID != "" && instance.ProviderSessionID != association.NativeSessionID {
		return fmt.Errorf("%w: authenticated remote native session changed", ErrDurableAdoptionIdentityMismatch)
	}
	return nil
}

func (m *Manager) captureRemoteDeliveryEvidence(
	ctx context.Context,
	instance *ExecutorInstance,
	association *agentctl.AgentSessionAssociation,
) error {
	required, err := m.remoteDeliveryRequired(ctx, instance, association)
	if err != nil {
		return err
	}
	status, err := instance.Client.GetDeliveryStatus(ctx, "")
	if err != nil {
		if isUnsupportedRemoteDeliveryRoute(err) {
			if required {
				return fmt.Errorf("%w: %w: durable delivery route is unavailable for the recorded stream owner",
					ErrDurableAdoptionBlocked, ErrDurableAdoptionEvidenceUnavailable)
			}
			return m.acceptLegacyRemoteDelivery(ctx, instance, association)
		}
		return fmt.Errorf("%w: %w: read authenticated remote delivery owner: %v",
			ErrDurableAdoptionBlocked, ErrDurableAdoptionEvidenceUnavailable, err)
	}
	if err := validateRemoteDeliveryOwner(status, association); err != nil {
		return err
	}
	if instance.expectedDeliveryStreamID != "" && status.StreamID != instance.expectedDeliveryStreamID {
		return fmt.Errorf("%w: authenticated remote delivery stream changed", ErrDurableAdoptionIdentityMismatch)
	}
	if status.Durable {
		if !journal.SupportsDeliveryVersion(status.Version) || status.StreamID == "" {
			return fmt.Errorf("%w: %w: remote agent advertises an unsupported durable delivery stream",
				ErrDurableAdoptionBlocked, ErrDurableAdoptionEvidenceUnavailable)
		}
		instance.DeliveryStatus = status
		instance.DeliveryLegacyEvidence = false
		return nil
	}
	if required || !journal.SupportsDeliveryVersion(status.Version) || status.Reason != durableDeliveryStorageNotDurable {
		return fmt.Errorf("%w: %w: remote retained delivery is unavailable: %s",
			ErrDurableAdoptionBlocked, ErrDurableAdoptionEvidenceUnavailable, status.Reason)
	}
	return m.acceptLegacyRemoteDelivery(ctx, instance, association)
}

// remoteDeliveryRequired reports whether this owner was previously journaled
// or was launched with a durable journal promise. Such an owner cannot fall
// through to legacy acceptance when its route or storage response changes.
func (m *Manager) remoteDeliveryRequired(
	ctx context.Context,
	instance *ExecutorInstance,
	association *agentctl.AgentSessionAssociation,
) (bool, error) {
	if instance == nil {
		return false, nil
	}
	if instance.expectedDeliveryStreamID != "" || recordRequiresDurableDelivery(instance.Metadata) {
		return true, nil
	}
	if m.streamManager == nil || association == nil {
		return false, nil
	}
	delivery := m.streamManager.deliveryRepository()
	if delivery == nil {
		return false, nil
	}
	found, err := deliverySubmissionExists(ctx, delivery, association)
	if err != nil || found {
		return found, err
	}
	streamID := associationStreamID(instance, association)
	if streamID == "" {
		return false, nil
	}
	return deliveryCursorExists(ctx, delivery, association, streamID)
}

func deliverySubmissionExists(
	ctx context.Context,
	delivery AgentDeliveryRepository,
	association *agentctl.AgentSessionAssociation,
) (bool, error) {
	lister, ok := delivery.(agentDeliverySubmissionLister)
	if !ok || association.SessionID == "" {
		return false, nil
	}
	submissions, err := lister.ListAgentDeliverySubmissions(ctx, association.SessionID)
	if err != nil {
		return false, fmt.Errorf("%w: %w: read SQL delivery history: %v",
			ErrDurableAdoptionBlocked, ErrDurableAdoptionEvidenceUnavailable, err)
	}
	for _, submission := range submissions {
		if submission != nil && submission.SessionID == association.SessionID &&
			submission.IncarnationID == association.IncarnationID &&
			submission.HarnessGeneration == int64(association.HarnessGeneration) {
			return true, nil
		}
	}
	return false, nil
}

func deliveryCursorExists(
	ctx context.Context,
	delivery AgentDeliveryRepository,
	association *agentctl.AgentSessionAssociation,
	streamID string,
) (bool, error) {
	cursor, err := delivery.GetAgentDeliveryCursor(ctx, streamID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, fmt.Errorf("%w: %w: read SQL delivery cursor: %v",
			ErrDurableAdoptionBlocked, ErrDurableAdoptionEvidenceUnavailable, err)
	}
	if err == nil && cursor != nil && cursor.SessionID == association.SessionID &&
		cursor.IncarnationID == association.IncarnationID &&
		cursor.HarnessGeneration == int64(association.HarnessGeneration) {
		return true, nil
	}
	return false, nil
}

func associationStreamID(instance *ExecutorInstance, association *agentctl.AgentSessionAssociation) string {
	if instance != nil && instance.expectedDeliveryStreamID != "" {
		return instance.expectedDeliveryStreamID
	}
	if association == nil || association.IncarnationID == "" || association.HarnessGeneration == 0 {
		return ""
	}
	return fmt.Sprintf("%s:g%d", association.IncarnationID, association.HarnessGeneration)
}

func validateRemoteDeliveryOwner(status *agentctl.DeliveryStatus, association *agentctl.AgentSessionAssociation) error {
	if status == nil || status.SessionID != association.SessionID || status.IncarnationID != association.IncarnationID ||
		status.HarnessGeneration != association.HarnessGeneration {
		return fmt.Errorf("%w: authenticated remote delivery owner does not match session association", ErrDurableAdoptionIdentityMismatch)
	}
	return nil
}

func isUnsupportedRemoteDeliveryRoute(err error) bool {
	var httpErr *agentctl.DeliveryHTTPError
	return errors.As(err, &httpErr) &&
		(httpErr.StatusCode == http.StatusNotFound || httpErr.StatusCode == http.StatusMethodNotAllowed)
}

func (m *Manager) acceptLegacyRemoteDelivery(
	ctx context.Context,
	instance *ExecutorInstance,
	association *agentctl.AgentSessionAssociation,
) error {
	if instance != nil && (instance.expectedDeliveryStreamID != "" || recordRequiresDurableDelivery(instance.Metadata)) {
		return fmt.Errorf("%w: %w: durable delivery cannot downgrade to legacy acceptance",
			ErrDurableAdoptionBlocked, ErrDurableAdoptionEvidenceUnavailable)
	}
	instance.DeliveryLegacyEvidence = true
	instance.DeliveryHistoryUnverified = true
	return m.validateLegacyRemoteGeneration(ctx, instance, association)
}

func (m *Manager) validateLegacyRemoteGeneration(
	ctx context.Context,
	instance *ExecutorInstance,
	association *agentctl.AgentSessionAssociation,
) error {
	if m.streamManager == nil {
		return fmt.Errorf("%w: %w: legacy remote recovery requires the backend delivery repository",
			ErrDurableAdoptionBlocked, ErrDurableAdoptionEvidenceUnavailable)
	}
	generation, err := loadRecoveredHarnessGeneration(
		ctx,
		m.streamManager.deliveryRepository(),
		association.SessionID,
		association.IncarnationID,
	)
	if err != nil {
		return fmt.Errorf("verify legacy remote harness generation: %w", err)
	}
	if generation == nil || generation.Generation <= 0 || uint64(generation.Generation) != association.HarnessGeneration ||
		association.NativeSessionID != "" && generation.NativeSessionID != association.NativeSessionID {
		return fmt.Errorf("%w: legacy remote agent session does not match current SQL generation", ErrDurableAdoptionIdentityMismatch)
	}
	// Legacy recovery records have no stream descriptor to carry these pins.
	// The association is retained on the recovery instance and applied to the
	// reconstructed execution after this SQL-generation check succeeds.
	instance.ProviderSessionID = generation.NativeSessionID
	return nil
}
