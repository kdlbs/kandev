package lifecycle

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/executor"
	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/executors/authmode"
	"github.com/kandev/kandev/internal/secrets"
)

func selectedWorkspaceProviderSlot(req *LaunchRequest, profile *AgentProfileInfo) bool {
	return profile != nil && profile.ProviderKind == settingsmodels.ProviderKindOpenAICompatible && profile.ProviderAPIKeyWorkspaceSlotID != "" && req.AgentAuthMode != authmode.Executor && req.LLMProxy == nil
}

func (m *Manager) preflightWorkspaceProviderSlot(ctx context.Context, req *LaunchRequest, profile *AgentProfileInfo) error {
	if !selectedWorkspaceProviderSlot(req, profile) {
		return nil
	}
	if err := m.ValidateWorkspaceSlotReference(ctx, profile.ProviderAPIKeyWorkspaceSlotID, req.WorkspaceID); err != nil {
		return fmt.Errorf("%w: workspace provider credential unavailable: %w", ErrProviderMisconfigured, err)
	}
	return nil
}

const metadataPreparedWorkspaceHasSlots = "prepared_workspace_has_slots"

func workspacePromotionRequiresCreation(execution *AgentExecution, req *LaunchRequest, profile *AgentProfileInfo) bool {
	if (req.NativeWorkspacePath != "" && (filepath.Clean(execution.WorkspacePath) != req.NativeWorkspacePath || req.AllowBranchReplacement)) ||
		hasWorkspaceSlotDefinitions(req.EnvironmentDefinitions) ||
		execution.metadataBool(metadataPreparedWorkspaceHasSlots) ||
		selectedWorkspaceProviderSlot(req, profile) {
		return true
	}
	if profile != nil {
		for _, entry := range profile.EnvVars {
			if entry.WorkspaceSecretSlotID != "" {
				return true
			}
		}
	}
	return false
}

// joinedWorkspacePromotionRequiresCreation covers a launch that joined an
// EnsureWorkspace request and therefore has not entered launchInternal yet.
func (m *Manager) joinedWorkspacePromotionRequiresCreation(ctx context.Context, execution *AgentExecution, req *LaunchRequest) (bool, error) {
	if workspacePromotionRequiresCreation(execution, req, nil) {
		return true, nil
	}
	name, profile, err := m.resolveAgentProfile(ctx, req)
	if err != nil {
		return false, err
	}
	agent, err := m.resolveLaunchableAgent(name)
	if err != nil {
		return false, err
	}
	if err := m.resolveAgentAuthMode(req, agent, profile); err != nil {
		return false, err
	}
	if err := m.resolveConfiguredLLMProxyIntent(req, agent); err != nil {
		return false, err
	}
	return workspacePromotionRequiresCreation(execution, req, profile), nil
}

// preflightWorkspacePromotion checks current credential metadata before the
// terminal helper is stopped. Native creation supplies the complete new base
// environment and gateway authentication while preserving workspace files.
func (m *Manager) preflightWorkspacePromotion(ctx context.Context, execution *AgentExecution, req *LaunchRequest, agent agents.Agent, profile *AgentProfileInfo) error {
	if adoptionPreservesPeer(nil, execution) {
		return fmt.Errorf("%w: fresh workspace credentials require an owned runtime", ErrProfileSecretUnavailable)
	}
	ctx = m.launchSecretContext(ctx, req)
	definitions, err := m.strictEnvironmentDefinitions(ctx, execution.ID, req, agent, profile)
	if err != nil {
		return err
	}
	if _, err := runtimeenv.Preflight(ctx, definitions, func(ctx context.Context, definition runtimeenv.Definition) (string, bool, error) {
		return m.preflightEnvironmentDefinition(ctx, definition, secrets.NewUserVisibleStore(m.secretStore))
	}); err != nil {
		return err
	}
	if err := m.preflightWorkspaceProviderSlot(ctx, req, profile); err != nil {
		return err
	}
	return nil
}

const stopReasonWorkspacePromotion = "workspace helper promotion"

func (m *Manager) cleanupWorkspacePromotion(ctx context.Context, execution *AgentExecution) error {
	reason := stopReasonStaleExecutionCleanup
	if execution.RuntimeName == executor.NameDocker || execution.RuntimeName == executor.NameRemoteDocker {
		reason = stopReasonWorkspacePromotion
	}
	return m.cleanupTrackedExecution(ctx, execution, nil, reason)
}
