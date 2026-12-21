package process

import (
	"context"

	"github.com/kandev/kandev/internal/agentctl/journal"
	p "github.com/kandev/kandev/internal/mcp/profile"
)

// A normal Resume keeps the conversation stream. Only a completed replacement
// can leave that stream available to a new execution with a fresh binding.
func (m *Manager) restoreProviderReplacementAdmission(ctx context.Context) error {
	state, err := m.deliveryJournal.ProviderReplacementRecovery(ctx)
	if err != nil {
		return err
	}
	if state.Required {
		m.requireProviderMCPProtocol()
	}
	receipt := state.Latest
	if state.Active.OperationID != "" {
		receipt = state.Active
	}
	if receipt.OperationID == "" {
		return nil
	}
	if m.freshProviderRecoveryOwner(receipt, state.Latest) || m.resumesAcceptedProvider(state) {
		return nil
	}
	m.providerAdmission.mu.Lock()
	defer m.providerAdmission.mu.Unlock()
	m.providerAdmission.operationID = receipt.OperationID
	return nil
}

func (m *Manager) freshProviderRecoveryOwner(receipt, latest journal.ProviderReplacementReceipt) bool {
	high := max(receipt.SourceHarnessGeneration, receipt.TargetScope.HarnessGeneration, latest.SourceHarnessGeneration, latest.TargetScope.HarnessGeneration)
	if m.cfg.DeliveryHarnessGeneration <= high || m.cfg.DeliveryStreamID == "" || m.cfg.DeliveryStreamID == receipt.SourceStreamID || m.cfg.DeliveryStreamID == receipt.TargetStreamID {
		return false
	}
	if m.cfg.SessionID != receipt.SessionID || m.cfg.TaskID != receipt.SourceTaskID || m.cfg.ProviderMCP != nil || m.cfg.McpProfile == nil {
		return false
	}
	_, err := p.MarshalBuiltinBinding(*m.cfg.McpProfile)
	return err == nil && m.cfg.McpProfile.BuiltinPackages.TaskID == receipt.SourceTaskID
}

func (m *Manager) resumesAcceptedProvider(state journal.ProviderReplacementRecovery) bool {
	r, cfg := state.Latest, m.cfg
	if state.Active.OperationID != "" || r.Phase != journal.ProviderReplacementAccepted ||
		cfg.InstanceID == "" || cfg.InstanceID == r.ExecutionID || cfg.ProviderMCP != nil ||
		cfg.SessionID != r.SessionID || cfg.TaskID != r.SourceTaskID || cfg.McpProfile == nil {
		return false
	}
	if cfg.DeliveryIncarnationID == "" || cfg.DeliveryIncarnationID != r.SourceIncarnationID ||
		cfg.DeliveryStreamID != r.TargetStreamID || cfg.DeliveryHarnessGeneration != r.TargetScope.HarnessGeneration {
		return false
	}
	// The new selection can differ from the accepted one. Never restore the old
	// scope or its credential from the journal.
	return m.matchesAcceptedWorkspace(r.TargetProfile)
}

func (m *Manager) matchesAcceptedWorkspace(encoded string) bool {
	cfg := m.cfg
	prior, err := p.ParseBuiltinBindingMetadata(encoded)
	if err != nil || prior.BuiltinPackages == nil || prior.BuiltinPackages.TaskID != cfg.TaskID {
		return false
	}
	_, err = p.MarshalBuiltinBinding(*cfg.McpProfile)
	return err == nil && cfg.McpProfile.Surface == prior.Surface &&
		cfg.McpProfile.BuiltinPackages.TaskID == cfg.TaskID &&
		cfg.McpProfile.BuiltinPackages.WorkspaceID == prior.BuiltinPackages.WorkspaceID
}
