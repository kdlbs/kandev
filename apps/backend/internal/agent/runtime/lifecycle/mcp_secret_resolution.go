package lifecycle

import (
	"context"
	"errors"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/mcpconfig"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
)

type backgroundMCPContextKey struct{}

// ResolveMCPSecret uses the task credential service, never the service-owned runtime vault context.
func (m *Manager) ResolveMCPSecret(ctx context.Context, request mcpconfig.MCPSecretRequest) (string, error) {
	if m.secretRuntimeResolver == nil {
		return "", errors.New("MCP credential resolver is unavailable")
	}
	if background, _ := ctx.Value(backgroundMCPContextKey{}).(bool); background {
		ctx = authn.WithIdentity(ctx, authn.Identity{})
	}
	return m.secretRuntimeResolver.ResolveWorkspaceValue(ctx, secrets.WorkspaceSecretUse{
		TaskID: request.TaskID, SessionID: request.SessionID, AutomationRunID: request.AutomationRunID,
		EnvKey: "mcp." + request.DefinitionID + "." + request.InputName, ActorUserID: launchActorUserID(ctx), ValidateOnly: request.ValidateOnly,
	}, request.SecretID, request.WorkspaceID)
}

func (m *Manager) requestBackgroundSessionMCPReconfiguration(ctx context.Context, sessionID string) {
	m.RequestSessionMCPReconfiguration(context.WithValue(ctx, backgroundMCPContextKey{}, true), sessionID)
}

func (m *Manager) preparePromptMCP(ctx context.Context, execution *AgentExecution) error {
	if m.mcpStateRepo == nil || execution.SessionID == "" {
		return nil
	}
	return m.applyPendingSessionMCP(ctx, execution.SessionID)
}
