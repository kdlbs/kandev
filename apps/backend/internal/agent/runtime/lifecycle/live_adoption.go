package lifecycle

import (
	"context"
	"fmt"
	"time"

	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/journal"
)

const (
	agentProcessStatusRunning = "running"
	agentProcessStatusStopped = "stopped"
)

func (m *Manager) adoptExistingAgentSession(
	ctx context.Context,
	execution *AgentExecution,
	client *agentctl.Client,
) error {
	if m.streamManager == nil || execution == nil || client == nil {
		return fmt.Errorf("existing agent recovery dependencies are unavailable")
	}
	recovered := &ExecutorInstance{
		InstanceID:               execution.ID,
		SessionID:                execution.SessionID,
		RuntimeName:              execution.RuntimeName,
		ProviderSessionID:        execution.ACPSessionID,
		Client:                   client,
		Metadata:                 execution.MetadataSnapshot(),
		expectedDeliveryStreamID: execution.DeliveryStreamID,
	}
	if err := m.captureAuthenticatedAgentSessionEvidence(ctx, recovered); err != nil {
		return fmt.Errorf("capture authenticated existing-agent evidence: %w", err)
	}
	if recovered.agentSessionAssociation == nil {
		return fmt.Errorf("authenticated existing-agent association is unavailable")
	}
	if err := validateExistingAgentAssociation(execution, recovered.agentSessionAssociation); err != nil {
		return err
	}
	if recovered.DeliveryStatus != nil {
		if err := validateExistingDeliveryAssociation(execution, recovered.agentSessionAssociation, recovered.DeliveryStatus); err != nil {
			return err
		}
	} else if !recovered.DeliveryLegacyEvidence {
		return fmt.Errorf("authenticated existing-agent delivery evidence is unavailable")
	}
	if err := m.restoreExistingAgentDelivery(ctx, execution, recovered.agentSessionAssociation, recovered.DeliveryStatus, recovered); err != nil {
		return err
	}
	execution.ACPSessionID = recovered.agentSessionAssociation.NativeSessionID
	if execution.LLMProxy == nil {
		execution.LLMProxy = restoreLLMProxyIntent(execution.MetadataSnapshot())
	}
	if err := m.reconcileLLMProxyBinding(ctx, execution, client); err != nil {
		return err
	}
	if err := m.attachExistingAgentStreams(ctx, execution, client); err != nil {
		return err
	}
	execution.setSessionInitialized(true)
	return nil
}

func validateExistingAgentAssociation(
	execution *AgentExecution,
	association *agentctl.AgentSessionAssociation,
) error {
	if association == nil || association.AgentStatus != agentProcessStatusRunning {
		return fmt.Errorf("existing agent is not running")
	}
	if err := validateExistingAgentIdentity(execution, association); err != nil {
		return err
	}
	return validateExistingAgentGeneration(execution, association)
}

func validateExistingAgentIdentity(
	execution *AgentExecution,
	association *agentctl.AgentSessionAssociation,
) error {
	expectedID, err := recordedAgentctlInstanceID(execution.RuntimeName, execution.ID, execution.MetadataSnapshot())
	if err != nil || association.InstanceID == "" || association.InstanceID != expectedID {
		return fmt.Errorf("existing agent instance identity does not match execution")
	}
	if association.SessionID == "" || association.SessionID != execution.SessionID {
		return fmt.Errorf("existing agent Kandev session does not match execution")
	}
	if association.NativeSessionID == "" {
		return fmt.Errorf("existing agent has no initialized native session")
	}
	if execution.ACPSessionID != "" && execution.ACPSessionID != association.NativeSessionID {
		return fmt.Errorf("existing native session does not match the recorded conversation")
	}
	return nil
}

func validateExistingAgentGeneration(
	execution *AgentExecution,
	association *agentctl.AgentSessionAssociation,
) error {
	if association.IncarnationID == "" || association.HarnessGeneration == 0 {
		return fmt.Errorf("existing agent does not expose a supported session generation")
	}
	if execution.DeliveryIncarnationID != "" && execution.DeliveryIncarnationID != association.IncarnationID {
		return fmt.Errorf("existing agent session incarnation does not match execution")
	}
	if execution.DeliveryHarnessGeneration > 0 && execution.DeliveryHarnessGeneration != association.HarnessGeneration {
		return fmt.Errorf("existing agent harness generation does not match execution")
	}
	return nil
}

func validateExistingDeliveryAssociation(
	execution *AgentExecution,
	association *agentctl.AgentSessionAssociation,
	status *agentctl.DeliveryStatus,
) error {
	if status == nil || status.SessionID != association.SessionID ||
		status.IncarnationID != association.IncarnationID || status.HarnessGeneration != association.HarnessGeneration {
		return fmt.Errorf("existing agent delivery owner does not match live session association")
	}
	if execution.DeliveryStreamID != "" && status.StreamID != execution.DeliveryStreamID {
		return fmt.Errorf("existing agent delivery stream does not match execution")
	}
	return nil
}

func (m *Manager) restoreExistingAgentDelivery(
	ctx context.Context,
	execution *AgentExecution,
	association *agentctl.AgentSessionAssociation,
	status *agentctl.DeliveryStatus,
	recovered *ExecutorInstance,
) error {
	if status == nil {
		if recovered != nil && recovered.DeliveryLegacyEvidence {
			return m.restoreLegacyAgentDelivery(ctx, execution, association)
		}
		return fmt.Errorf("existing agent delivery evidence is unavailable")
	}
	if status.Durable && journal.SupportsDeliveryVersion(status.Version) {
		recovered.DeliveryStatus = status
		if err := m.restoreRecoveredDelivery(ctx, execution, recovered); err != nil {
			return fmt.Errorf("restore existing agent delivery state: %w", err)
		}
		return nil
	}
	return m.restoreLegacyAgentDelivery(ctx, execution, association)
}

func (m *Manager) restoreLegacyAgentDelivery(
	ctx context.Context,
	execution *AgentExecution,
	association *agentctl.AgentSessionAssociation,
) error {
	generation, err := loadRecoveredHarnessGeneration(
		ctx,
		m.streamManager.deliveryRepository(),
		association.SessionID,
		association.IncarnationID,
	)
	if err != nil {
		return fmt.Errorf("verify legacy agent session generation: %w", err)
	}
	if generation == nil || generation.Generation <= 0 || uint64(generation.Generation) != association.HarnessGeneration ||
		generation.NativeSessionID == "" || generation.NativeSessionID != association.NativeSessionID {
		return fmt.Errorf("legacy agent session identity does not match the current SQL generation")
	}
	if err := m.restoreLegacyDelivery(ctx, execution); err != nil {
		return fmt.Errorf("restore legacy agent delivery state: %w", err)
	}
	execution.DeliveryIncarnationID = association.IncarnationID
	execution.DeliveryHarnessGeneration = association.HarnessGeneration
	execution.DeliveryMode = DurableDeliveryLegacy
	return nil
}

func (m *Manager) attachExistingAgentStreams(
	ctx context.Context,
	execution *AgentExecution,
	client *agentctl.Client,
) error {
	if client.HasAgentStream() {
		m.streamManager.ConnectWorkspaceStream(execution, nil)
	} else {
		updatesReady := make(chan struct{})
		m.streamManager.ConnectAll(execution, updatesReady)
		select {
		case <-updatesReady:
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Second):
			return fmt.Errorf("timed out attaching to existing agent stream")
		}
	}
	if err := m.streamManager.ReplayRecoveredDelivery(ctx, execution); err != nil {
		return fmt.Errorf("replay existing agent delivery tail: %w", err)
	}
	return nil
}
