package lifecycle

import (
	"context"
	"errors"
	"strings"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/mcpconfig"
	mcpprofile "github.com/kdlbs/kandev/apps/backend/internal/mcp/profile"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// validateAutomationMCPCredentials uses the runtime selection traversal without
// revealing values or recording a runtime use before an execution exists.
func (m *Manager) validateAutomationMCPCredentials(ctx context.Context, req AutomationCredentialRequest, profile *models.ExecutorProfile) error {
	if m.mcpResolver == nil || req.WorkspaceID == "" {
		if len(req.MCPDefinitionIDs) > 0 {
			return ErrAutomationCredentialStorage
		}
		return nil
	}
	policy, err := m.automationMCPPolicy(ctx, profile)
	if err != nil {
		return err
	}
	rc := mcpconfig.ResolutionContext{
		WorkspaceID: req.WorkspaceID, RepositoryIDs: req.RepositoryIDs, ProfileID: req.AgentProfileID,
		TaskID: req.TaskID, SessionID: req.SessionID, ValidateOnly: true,
	}
	if req.SessionID != "" {
		if raw, ok := m.retainedExecutionMetadataForSession(ctx, req.SessionID, mcpprofile.BuiltinBindingMetadataKey); ok {
			if binding, parseErr := mcpprofile.ParseBuiltinBindingMetadata(raw); parseErr == nil && binding.BuiltinPackages != nil && binding.BuiltinPackages.AutomationID != "" {
				manifest := binding.BuiltinPackages
				rc.Automation = &mcpconfig.AutomationMCPContribution{
					AutomationID:  manifest.AutomationID,
					WorkspaceID:   manifest.WorkspaceID,
					TaskID:        manifest.TaskID,
					Revision:      manifest.AutomationRevision,
					DefinitionIDs: append([]string(nil), manifest.AutomationDefinitionIDs...),
				}
			}
		}
	}
	if rc.Automation == nil && len(req.MCPDefinitionIDs) > 0 {
		rc.Automation = &mcpconfig.AutomationMCPContribution{
			AutomationID: req.AutomationID, WorkspaceID: req.WorkspaceID, TaskID: req.TaskID,
			Revision: req.AutomationRevision, DefinitionIDs: append([]string(nil), req.MCPDefinitionIDs...),
		}
	}
	_, err = m.mcpResolver.Resolve(ctx, rc, policy)
	if err == nil {
		return nil
	}
	if isCredentialCancellation(err) {
		return err
	}
	var inputErr *mcpconfig.MCPSecretResolutionError
	if errors.As(err, &inputErr) {
		return &AutomationCredentialEnvironmentError{Field: inputErr.InputName, Source: "MCP " + inputErr.RuntimeName, err: ErrAutomationCredentialUnavailable}
	}
	return ErrAutomationCredentialStorage
}

func (m *Manager) automationMCPPolicy(ctx context.Context, profile *models.ExecutorProfile) (mcpconfig.Policy, error) {
	defaultRT, _ := m.getDefaultExecutorBackend()
	selected := runtimeName(defaultRT)
	if profile == nil {
		return mcpconfig.DefaultPolicyForRuntime(selected), nil
	}
	metadata := map[string]interface{}{}
	if profile.ExecutorID != "" {
		reader, ok := m.executorProfileReader.(automationCredentialExecutorReader)
		if !ok {
			return mcpconfig.Policy{}, ErrAutomationCredentialStorage
		}
		executor, err := reader.GetExecutor(ctx, profile.ExecutorID)
		if isCredentialCancellation(err) {
			return mcpconfig.Policy{}, err
		}
		if err != nil || executor == nil {
			return mcpconfig.Policy{}, ErrAutomationCredentialStorage
		}
		selected = executor.Type.Runtime()
	}
	if policy := strings.TrimSpace(profile.McpPolicy); policy != "" {
		metadata["executor_mcp_policy"] = policy
	}
	policy, _, err := m.applyExecutorMcpPolicy("", "", metadata, mcpconfig.DefaultPolicyForRuntime(selected))
	if err != nil {
		return mcpconfig.Policy{}, ErrAutomationCredentialStorage
	}
	return policy, nil
}
