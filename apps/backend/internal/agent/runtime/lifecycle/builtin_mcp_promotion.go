package lifecycle

import (
	"context"
	"errors"

	"go.uber.org/zap"

	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	p "github.com/kdlbs/kandev/apps/backend/internal/mcp/profile"
)

func (m *Manager) prepareBuiltinWorkspaceExecution(ctx context.Context, execution *AgentExecution, req *LaunchRequest) error {
	if adoptionPreservesPeer(nil, execution) {
		// A retained helper already owns its binding. Verify the persisted
		// profile instead of running fresh-helper preparation, which rejects a
		// configured or started helper.
		if _, bound := execution.metadataValue(p.BuiltinBindingMetadataKey); bound {
			return m.verifyBuiltinExecution(ctx, execution)
		}
		if req.McpProfile != nil && req.McpProfile.BuiltinPackages != nil {
			return errors.New("retained agent has no persisted built-in MCP binding for the requested workspace")
		}
		return nil
	}
	if req.McpProfile == nil || req.McpProfile.BuiltinPackages == nil {
		if _, bound := execution.metadataValue(p.BuiltinBindingMetadataKey); bound {
			return errors.New("cannot discard a prepared built-in MCP binding")
		}
		return nil
	}
	// A restored execution keeps its original authority, even if desired policy changed.
	if _, bound := execution.metadataValue(p.BuiltinBindingMetadataKey); bound {
		return m.verifyBuiltinExecution(ctx, execution)
	}
	profile := p.Normalize(*req.McpProfile)
	encoded, err := p.MarshalBuiltinBinding(profile)
	if err != nil {
		return err
	}
	if profile.BuiltinPackages.TaskID != execution.TaskID || profile.BuiltinPackages.WorkspaceID != execution.WorkspaceID {
		return errors.New("built-in MCP binding belongs to another workspace or task")
	}
	client, release := execution.AcquireAgentCtlClient()
	defer release()
	if client == nil {
		return errors.New("workspace helper is unavailable for built-in MCP preparation")
	}
	execution.builtinMCPMu.Lock()
	defer execution.builtinMCPMu.Unlock()
	execution.setMetadataValue(p.BuiltinBindingMetadataKey, map[string]any{"preparation_incomplete": true})
	if err := m.persistBuiltinMCPBinding(ctx, execution); err != nil {
		return err
	}
	if err := client.PrepareBuiltinMCP(ctx, profile); err != nil {
		if !m.retainedHelperHoldsBinding(ctx, execution, client, profile, err) {
			return err
		}
	}
	execution.setMetadataValue(p.BuiltinBindingMetadataKey, encoded)
	if err := m.persistBuiltinMCPBinding(ctx, execution); err != nil {
		execution.setMetadataValue(p.BuiltinBindingMetadataKey, map[string]any{"preparation_incomplete": true})
		return err
	}
	return nil
}

// PrepareBuiltinWorkspace covers prepared-workspace starts that reuse the
// execution without passing through Launch again.
func (m *Manager) PrepareBuiltinWorkspace(ctx context.Context, executionID string, profile p.Context) error {
	execution, exists := m.executionStore.Get(executionID)
	if !exists {
		return ErrExecutionNotFound
	}
	_, err := m.doSerializedExecution(ctx, execution.SessionID, func(sharedCtx context.Context) (interface{}, error) {
		if err := m.ensureLaunchSessionStillActive(sharedCtx, execution.SessionID, executionAdmissionAgent); err != nil {
			return nil, err
		}
		current, exists := m.executionStore.GetBySessionID(execution.SessionID)
		if !exists || current != execution {
			return nil, errors.New("workspace execution changed before built-in MCP preparation")
		}
		if err := m.validateBuiltinOwner(sharedCtx, execution.TaskID, execution.SessionID, execution.WorkspaceID, &profile); err != nil {
			return nil, err
		}
		return nil, m.prepareBuiltinWorkspaceExecution(sharedCtx, execution, &LaunchRequest{McpProfile: &profile})
	})
	return err
}

// retainedHelperHoldsBinding reports whether a refused preparation is only
// because the helper already carries exactly this binding, as when a resume
// creates a new execution on a helper an earlier execution of the same session
// configured and bound. The helper never rebinds, so the binding is adopted
// after the helper itself confirms it matches; a different binding, or any
// other failure, keeps the original refusal.
func (m *Manager) retainedHelperHoldsBinding(
	ctx context.Context,
	execution *AgentExecution,
	client *agentctl.Client,
	profile p.Context,
	prepareErr error,
) bool {
	var conflict *agentctl.BuiltinMCPConflictError
	if !errors.As(prepareErr, &conflict) {
		return false
	}
	if err := client.VerifyBuiltinMCP(ctx, profile); err != nil {
		return false
	}
	m.logger.Info("adopted built-in MCP binding already held by the retained helper",
		zap.String("execution_id", execution.ID), zap.String("session_id", execution.SessionID))
	return true
}
