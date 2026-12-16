package mcpconfig

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func selectedSecretResolver(t *testing.T) *Resolver {
	t.Helper()
	catalogRepo := newCatalogRepositoryFake()
	definition, err := NewCatalogService(catalogRepo).Create(context.Background(), CreateDefinitionInput{
		WorkspaceID: "workspace-1", RuntimeName: "portal", DisplayName: "Portal",
		ExecutionMode: ExecutionModeRemote, Transport: ServerTypeHTTP,
		Configuration:  MCPServerConfiguration{URL: "https://portal.example.test/mcp"},
		SecretBindings: []MCPSecretBinding{{InputName: "Authorization", SecretID: "secret-1"}},
	})
	require.NoError(t, err)
	selections := newSelectionRepositoryFake()
	selections.values[selections.key(SelectionScopeTask, "workspace-1", "task-1")] = []string{definition.ID}
	return NewResolver(catalogRepo, selections)
}

// @covers AC-WORKSPACES-SHARED-SECRETS-005.4
func TestResolverDoesNotRevealTransportFilteredSecret(t *testing.T) {
	resolver := selectedSecretResolver(t)
	reads := 0
	resolver.SetSecretResolver(func(context.Context, MCPSecretRequest) (string, error) {
		reads++
		return "synthetic-token", nil
	})
	result, err := resolver.Resolve(context.Background(), ResolutionContext{WorkspaceID: "workspace-1", TaskID: "task-1"}, Policy{})
	require.NoError(t, err)
	require.Empty(t, result.Servers)
	require.Zero(t, reads, "transport policy must run before credential delivery")
	result, err = resolver.Resolve(context.Background(), ResolutionContext{WorkspaceID: "workspace-1", TaskID: "task-1"}, Policy{AllowHTTP: true})
	require.NoError(t, err)
	require.Len(t, result.Servers, 1)
	require.Equal(t, 1, reads, "control must reach credential delivery when permitted")
}

// @covers AC-WORKSPACES-SHARED-SECRETS-005.5
func TestResolverSelectedSecretFailureStopsOperation(t *testing.T) {
	resolver := selectedSecretResolver(t)
	resolver.SetSecretResolver(func(context.Context, MCPSecretRequest) (string, error) {
		return "", errors.New("store error containing synthetic-private-detail")
	})
	result, err := resolver.Resolve(context.Background(), ResolutionContext{WorkspaceID: "workspace-1", TaskID: "task-1"}, Policy{AllowHTTP: true})
	require.ErrorIs(t, err, ErrMCPSecretResolution)
	require.Nil(t, result)
	require.Contains(t, err.Error(), "portal")
	require.Contains(t, err.Error(), "Authorization")
	require.NotContains(t, err.Error(), "synthetic-private-detail")
}
