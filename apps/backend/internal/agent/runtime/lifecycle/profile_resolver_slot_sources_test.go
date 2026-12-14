package lifecycle

import (
	"context"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/store"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/acpcompat"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"
)

type resolverSlotSourceRead struct {
	store.Repository
	afterRead func(context.Context) error
}

func (r *resolverSlotSourceRead) GetAgentProfile(ctx context.Context, id string) (*models.AgentProfile, error) {
	profile, err := r.Repository.GetAgentProfile(ctx, id)
	if err == nil && r.afterRead != nil {
		after := r.afterRead
		r.afterRead = nil
		err = after(ctx)
	}
	return profile, err
}

// @covers AC-WORKSPACES-PROFILE-SLOTS-001.3
func TestStoreProfileResolverMigrationKeepsCurrentSlotSources(t *testing.T) {
	for _, change := range []string{"env_removal", "provider_destination", "unrelated_name"} {
		t.Run(change, func(t *testing.T) { testResolverMigrationSlotSourceRace(t, change) })
	}
}

func testResolverMigrationSlotSourceRace(t *testing.T, change string) {
	t.Helper()
	database, err := sqlx.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, database.Close()) })
	repo, cleanup, err := store.Provide(database, database, newTestLogger())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, cleanup()) })
	agent := &models.Agent{Name: acpcompat.CursorAgentID}
	require.NoError(t, repo.CreateAgent(t.Context(), agent))
	profile := &models.AgentProfile{AgentID: agent.ID, Name: "Cursor", Model: "grok-4.5[effort=high]", EnvVars: []models.ProfileEnvVar{{Key: "TOKEN", WorkspaceSecretSlotID: "env-slot"}}, ProviderKind: models.ProviderKindOpenAICompatible, ProviderBaseURL: "https://original.example/v1", ProviderAPIKeyWorkspaceSlotID: "provider-slot"}
	require.NoError(t, repo.CreateAgentProfile(t.Context(), profile))
	delayed := &resolverSlotSourceRead{Repository: repo, afterRead: func(ctx context.Context) error {
		current, err := repo.GetAgentProfile(ctx, profile.ID)
		if err != nil {
			return err
		}
		switch change {
		case "env_removal":
			current.EnvVars = nil
		case "provider_destination":
			current.ProviderBaseURL = "https://replacement.example/v1"
			current.ProviderAPIKeyWorkspaceSlotID = "replacement-slot"
		case "unrelated_name":
			current.Name = "concurrent rename"
		}
		return repo.UpdateAgentProfile(ctx, current)
	}}
	_, err = NewStoreProfileResolver(delayed, nil).ResolveProfile(t.Context(), profile.ID)
	if change == "unrelated_name" {
		require.NoError(t, err)
	} else {
		require.ErrorIs(t, err, taskmodels.ErrProfileCredentialSourcesChanged)
	}
	saved, err := repo.GetAgentProfile(t.Context(), profile.ID)
	require.NoError(t, err)
	switch change {
	case "env_removal":
		require.Empty(t, saved.EnvVars)
	case "provider_destination":
		require.Equal(t, "replacement-slot", saved.ProviderAPIKeyWorkspaceSlotID)
		require.Equal(t, "https://replacement.example/v1", saved.ProviderBaseURL)
	case "unrelated_name":
		require.Equal(t, "grok-4.5", saved.Model)
	}
}
