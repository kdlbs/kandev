package backendapp

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/mcpconfig"
	settingsstore "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/store"
	"github.com/kdlbs/kandev/apps/backend/internal/automation"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	"github.com/stretchr/testify/require"
)

type secretMCPCatalogFixture struct{ fail bool }

func (f secretMCPCatalogFixture) ListMCPServerDefinitions(_ context.Context, workspaceID string) ([]*mcpconfig.MCPServerDefinition, error) {
	if f.fail {
		return nil, errReferenceRead
	}
	return []*mcpconfig.MCPServerDefinition{{ID: "mcp-" + workspaceID, WorkspaceID: workspaceID, DisplayName: "Tools " + workspaceID, SecretBindings: []mcpconfig.MCPSecretBinding{{InputName: "Authorization", SecretID: "secret"}, {InputName: "Other", SecretID: "other"}}}}, nil
}

// @covers AC-WORKSPACES-SHARED-SECRETS-005.10
func TestSecretReferenceMCPDiscoveryRedactionAndFailure(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "redaction", true: "storage failure"}[fail], func(t *testing.T) {
			fixture := newSecretReferenceFixture()
			checker := secretReferenceChecker{agents: fixture, tasks: fixture, automations: fixture, mcpCatalog: secretMCPCatalogFixture{fail: fail}, authorizeWorkspace: func(_ context.Context, id string) error {
				if id == "private" {
					return repoerrors.ErrWorkspaceNotFound
				}
				return nil
			}}
			refs, err := checker.list(context.Background(), "secret")
			if fail {
				require.ErrorIs(t, err, errReferenceRead)
				require.Nil(t, refs)
				return
			}
			require.NoError(t, err)
			require.Contains(t, refs, secrets.Reference{Kind: "mcp_server_definition", ID: "mcp-visible", Name: "Tools visible", Key: "Authorization"})
			require.Contains(t, refs, secrets.Reference{Kind: "mcp_server_definition"})
			for _, ref := range refs {
				require.NotEqual(t, "mcp-private", ref.ID)
				require.NotEqual(t, "Other", ref.Key)
			}
		})
	}
}

// @covers AC-WORKSPACES-SHARED-SECRETS-005.10
func TestSecretReferenceMCPBindingPreventsOrdinaryDeletion(t *testing.T) {
	h := newBootStateTestHarness(t)
	ctx := context.Background()
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	require.NoError(t, err)
	agents, closeAgents, err := settingsstore.Provide(h.db, h.db, log)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, closeAgents()) })
	crypto, err := secrets.NewMasterKeyProvider(t.TempDir())
	require.NoError(t, err)
	store, closeSecrets, err := secrets.Provide(h.db, h.db, crypto)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, closeSecrets()) })
	automations, err := automation.NewStore(h.db, h.db)
	require.NoError(t, err)
	service := secrets.NewService(secrets.NewUserVisibleStore(store), log)
	service.SetReferenceChecker(secretReferenceChecker{agents: agents, tasks: h.taskRepo, automations: automations, mcpCatalog: agents, authorizeWorkspace: h.taskSvc.AuthorizeWorkspaceAccess}.list)
	secret, err := service.Create(ctx, &secrets.CreateSecretRequest{Name: "MCP_TOKEN", Value: "private-value"})
	require.NoError(t, err)
	require.NoError(t, h.taskRepo.CreateWorkspace(ctx, &models.Workspace{ID: "mcp-workspace", Name: "MCP workspace"}))
	catalog := mcpconfig.NewCatalogService(agents)
	definition, err := catalog.Create(ctx, mcpconfig.CreateDefinitionInput{WorkspaceID: "mcp-workspace", RuntimeName: "tools", DisplayName: "Tools", ExecutionMode: mcpconfig.ExecutionModeRemote, Transport: mcpconfig.ServerTypeHTTP, Configuration: mcpconfig.MCPServerConfiguration{URL: "https://mcp.example.test"}, SecretBindings: []mcpconfig.MCPSecretBinding{{InputName: "Authorization", SecretID: secret.ID}}})
	require.NoError(t, err)
	err = service.Delete(ctx, secret.ID)
	var inUse *secrets.InUseError
	require.True(t, errors.As(err, &inUse), "Delete error = %v", err)
	require.Equal(t, []secrets.Reference{{Kind: "mcp_server_definition", ID: definition.ID, Name: "Tools", Key: "Authorization"}}, inUse.References)
}
