package lifecycle

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/mcpconfig"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

// AC-WORKSPACES-SHARED-SECRETS-005.7: selected MCP inputs are independent from profile choices.
func TestAutomationMCPCredentialPreflight(t *testing.T) {
	manager := newTestManager(t)
	reader := &automationCredentialRepositoryReader{
		fakeExecutorProfileReader: &fakeExecutorProfileReader{profiles: map[string]*models.ExecutorProfile{
			"executor-profile": {ID: "executor-profile", ExecutorID: "selected-executor"},
		}}, executor: &models.Executor{ID: "selected-executor", Type: models.ExecutorTypeLocal},
	}
	manager.SetExecutorProfileReader(reader)
	definition := &mcpconfig.MCPServerDefinition{
		ID: "shared-mcp", WorkspaceID: "workspace", RuntimeName: "reports", NormalizedRuntimeName: "reports",
		Enabled: true, ExecutionMode: mcpconfig.ExecutionModeRemote, Transport: mcpconfig.ServerTypeHTTP,
		Configuration:  mcpconfig.MCPServerConfiguration{URL: "https://reports.example.test/mcp"},
		SecretBindings: []mcpconfig.MCPSecretBinding{{InputName: "Authorization", SecretID: "shared-secret"}},
	}
	resolver := mcpconfig.NewResolver(automationLaunchCatalog{definition: definition}, automationLaunchSelections{})
	manager.mcpResolver = resolver
	allowed := false
	var requests []mcpconfig.MCPSecretRequest
	resolver.SetSecretResolver(func(ctx context.Context, req mcpconfig.MCPSecretRequest) (string, error) {
		identity, ok := authn.IdentityFromContext(ctx)
		require.True(t, ok)
		require.Equal(t, "creator", identity.UserID)
		require.Equal(t, "shared-secret", req.SecretID)
		requests = append(requests, req)
		if !allowed {
			return "", errors.New("private backend details and secret-value")
		}
		return "", nil
	})
	ctx := authn.WithIdentity(t.Context(), authn.Identity{UserID: "creator"})
	req := AutomationCredentialRequest{AutomationID: "automation", AutomationRevision: 1, ExecutorProfileID: "executor-profile", WorkspaceID: "workspace", MCPDefinitionIDs: []string{"shared-mcp"}}
	configureAutomationMCPSameNamedProfileChoice(t, manager, ctx, &req)
	err := manager.ValidateAutomationCredentialEnvironment(ctx, req)
	var unavailable *AutomationCredentialEnvironmentError
	require.ErrorAs(t, err, &unavailable)
	require.Equal(t, "Authorization", unavailable.Field)
	require.Equal(t, "MCP reports", unavailable.Source)
	require.NotContains(t, err.Error(), "secret-value")
	require.Len(t, requests, 1)
	require.True(t, requests[0].ValidateOnly)
	require.Empty(t, requests[0].TaskID)
	require.Empty(t, requests[0].AutomationRunID)
	allowed = true
	require.NoError(t, manager.ValidateAutomationCredentialEnvironment(ctx, req))
	require.Len(t, requests, 2)
	// Unselected invalid catalog entries cannot block an automation.
	allowed = false
	req.MCPDefinitionIDs = nil
	require.NoError(t, manager.ValidateAutomationCredentialEnvironment(ctx, req))
	require.Len(t, requests, 2)
	// The selected executor's policy is used even when the default is local.
	reader.executor.Type = models.ExecutorTypeRemoteDocker
	req.MCPDefinitionIDs = []string{"shared-mcp"}
	require.NoError(t, manager.ValidateAutomationCredentialEnvironment(ctx, req))
	require.Len(t, requests, 2)
	// An explicit executor policy can enable the same remote transport.
	reader.profiles["executor-profile"].McpPolicy = `{"allow_http":true}`
	require.ErrorAs(t, manager.ValidateAutomationCredentialEnvironment(ctx, req), &unavailable)
	require.Len(t, requests, 3)
	manager.mcpResolver = nil
	require.ErrorIs(t, manager.ValidateAutomationCredentialEnvironment(ctx, req), ErrAutomationCredentialStorage)
}

func configureAutomationMCPSameNamedProfileChoice(t *testing.T, manager *Manager, ctx context.Context, req *AutomationCredentialRequest) {
	t.Helper()
	store := newInMemorySecretStore()
	require.NoError(t, store.Create(ctx, &secrets.SecretWithValue{
		Secret: secrets.Secret{ID: "personal-profile-secret", Scope: secrets.ScopeGlobal}, Value: "personal-profile-value",
	}))
	manager.SetSecretStore(store)
	manager.profileResolver = automationCredentialProfileResolver{info: &AgentProfileInfo{
		ProfileID: "agent-profile", EnvVars: []models.ProfileEnvVar{{Key: "Authorization", SecretID: "default-profile-secret"}},
	}}
	req.AgentProfileID = "agent-profile"
	req.CredentialBindings = []AutomationCredentialBinding{{Kind: "personal", ProfileID: "agent-profile", Key: "Authorization",
		SecretID: "personal-profile-secret", SourceSecretID: "default-profile-secret", State: "selected"}}
}
