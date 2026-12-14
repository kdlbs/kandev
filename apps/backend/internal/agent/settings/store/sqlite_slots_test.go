package store

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
)

// @covers AC-WORKSPACES-PROFILE-SLOTS-004.3
func TestWorkspaceSlotsSurviveLegacyRebuild(t *testing.T) {
	db := newLegacyDB(t)
	for _, column := range []string{"provider_kind", "provider_base_url", "provider_api_key_secret_id", "provider_api_key_workspace_slot_id", "env_vars"} {
		_, err := db.Exec("ALTER TABLE agent_profiles ADD COLUMN " + column + " TEXT NOT NULL DEFAULT ''")
		require.NoError(t, err)
	}
	_, err := db.Exec(`INSERT INTO agents (id,name,created_at,updated_at) VALUES ('a1','codex-acp','2026-01-02 03:04:05','2026-01-02 04:05:06')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO agent_profiles (id,agent_id,name,agent_display_name,model,provider_kind,provider_base_url,provider_api_key_workspace_slot_id,env_vars,created_at,updated_at) VALUES ('p1','a1','Slots','Codex','code','openai_compatible','https://example.test/v1','provider-slot','[{"key":"TOKEN","workspace_secret_slot_id":"env-slot"}]','2026-01-02 03:04:05','2026-01-02 04:05:06')`)
	require.NoError(t, err)
	repo, err := newSQLiteRepository(db, db, nil, false)
	require.NoError(t, err)
	saved, err := repo.GetAgentProfile(context.Background(), "p1")
	require.NoError(t, err)
	require.Equal(t, "provider-slot", saved.ProviderAPIKeyWorkspaceSlotID)
	require.Equal(t, "env-slot", saved.EnvVars[0].WorkspaceSecretSlotID)
	require.Equal(t, "2026-01-02T03:04:05Z", saved.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"))
	require.Equal(t, "2026-01-02T04:05:06Z", saved.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"))
	saved.ProviderAPIKeyWorkspaceSlotID = "replacement"
	saved.EnvVars = []models.ProfileEnvVar{{Key: "OTHER", WorkspaceSecretSlotID: "other-slot"}}
	require.NoError(t, repo.UpdateAgentProfile(context.Background(), saved))
	reread, err := repo.GetAgentProfile(context.Background(), "p1")
	require.NoError(t, err)
	require.Equal(t, "replacement", reread.ProviderAPIKeyWorkspaceSlotID)
	require.Equal(t, saved.EnvVars, reread.EnvVars)
}
